package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/db"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// Run statuses (agent_runs.status).
const (
	StatusSucceeded = "succeeded"
	StatusLimited   = "limited"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

const (
	defaultMaxSteps     = 8
	defaultWallClock    = 3 * time.Minute
	defaultToolTimeout  = 20 * time.Second
	finalAnswerTimeout  = 45 * time.Second
	traceMaxBytes       = 8 << 10
	toolResultMaxBytes  = 32 << 10
	classifierMaxTokens = 2048
)

// RunnerDeps wires the runner. LLM, Registry and Profiles are required; Store defaults to the Postgres
// store over DB.
type RunnerDeps struct {
	LLM      llm.Client
	DB       *db.DB
	Registry *Registry
	Profiles map[string]Profile
	// LoadImage fetches image bytes for history images persisted with only a StorageKey.
	LoadImage func(ctx context.Context, storageKey string) (data []byte, mediaType string, err error)
	Logger    *slog.Logger

	// Optional.
	Store              Store         // default NewPostgresStore(DB)
	InputPricePerMTok  float64       // cost estimate for agent_runs.cost_usd
	OutputPricePerMTok float64       //
	WallClock          time.Duration // per run; default 3 minutes
}

type runner struct {
	deps  RunnerDeps
	store Store
	log   *slog.Logger
}

// NewRunner builds the agent runner.
func NewRunner(deps RunnerDeps) Runner {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.WallClock <= 0 {
		deps.WallClock = defaultWallClock
	}
	if deps.Registry == nil {
		deps.Registry = NewRegistry()
	}
	st := deps.Store
	if st == nil {
		st = NewPostgresStore(deps.DB)
	}
	return &runner{deps: deps, store: st, log: deps.Logger}
}

// runState is the mutable state of one run. Methods that may be called from tool goroutines lock mu.
type runState struct {
	r       *runner
	in      RunInput
	prof    Profile
	runID   uuid.UUID
	locale  string
	emitFn  func(Event)
	tools   map[string]Tool
	defs    []llm.ToolDef
	system  string
	version string

	mu        sync.Mutex
	stepIndex int
	displays  []Display
	seen      map[string]int

	usage    llm.Usage
	steps    int
	model    string
	flags    []string
	noTools  bool
	wire     []llm.Message // what is sent to the model (images loaded)
	newMsgs  []llm.Message // what the caller persists
	texts    []string
	status   string
	errText  string
	streamed bool

	container     string            // provider container id reused within the run (server tools)
	searchQueries map[string]string // server tool use id -> web search query
}

func (s *runState) emit(t EventType, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.emitFn != nil {
		s.emitFn(Event{Type: t, Data: data})
	}
}

func (s *runState) nextStep() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.stepIndex
	s.stepIndex++
	return i
}

func (s *runState) addDisplay(d Display) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.displays = append(s.displays, d)
}

func (s *runState) append(m llm.Message) {
	s.wire = append(s.wire, m)
	s.newMsgs = append(s.newMsgs, m)
}

// Run executes one agent turn: optional risk check, then the model/tool loop until the model ends its
// turn or a limit is hit. It never edits History; new messages (starting with the input) are returned.
func (r *runner) Run(ctx context.Context, in RunInput, emit func(Event)) (*RunResult, error) {
	prof, ok := r.deps.Profiles[in.Profile]
	if !ok {
		return nil, fmt.Errorf("agent: unknown profile %q", in.Profile)
	}
	if in.UserID == uuid.Nil {
		return nil, errors.New("agent: user id required")
	}
	if r.deps.LLM == nil {
		return nil, errors.New("agent: no LLM client configured")
	}
	if prof.MaxSteps <= 0 {
		prof.MaxSteps = defaultMaxSteps
	}
	if prof.Task == "" {
		prof.Task = prof.Name
	}
	if prof.Name == "" {
		prof.Name = in.Profile
	}
	locale := in.Locale
	if locale == "" {
		locale = "en"
	}

	data := map[string]any{}
	for k, v := range in.PromptData {
		data[k] = v
	}
	data["Locale"] = locale
	if in.Instant {
		prof.Effort = llm.EffortLow
		if prof.MaxTokens == 0 || prof.MaxTokens > 2000 {
			prof.MaxTokens = 2000
		}
		// No web search. The server tool definition is only kept when earlier turns already contain
		// web search blocks (the provider needs it to accept that history); the instruction forbids using it.
		if !historyHasServerBlocks(in.History) {
			prof.ServerTools = nil
		}
	}
	data["WebSearch"] = !in.Instant && hasWebSearch(prof.ServerTools) && r.deps.LLM.Provider() == llm.ProviderAnthropic
	system, version, err := prompts.Render(prof.Prompt, data)
	if err != nil {
		return nil, err
	}
	if in.Instant {
		system += instantInstruction
	}

	s := &runState{
		r: r, in: in, prof: prof, runID: uuid.New(), locale: locale, emitFn: emit,
		system: system, version: version, tools: map[string]Tool{}, seen: map[string]int{}, searchQueries: map[string]string{},
	}
	for _, t := range r.toolsFor(prof) {
		s.tools[t.Name] = t
		s.defs = append(s.defs, llm.ToolDef{Name: t.Name, Description: t.Description, InputSchema: t.InputSchema})
	}

	started := time.Now()
	if err := r.store.CreateRun(ctx, RunRecord{ID: s.runID, UserID: in.UserID, Profile: prof.Name, ConversationID: in.ConversationID, PromptVersion: version}); err != nil {
		return nil, fmt.Errorf("agent: create run: %w", err)
	}
	s.emit(EvRunStarted, map[string]any{"run_id": s.runID})

	callerCtx := llm.WithCaller(ctx, llm.Caller{UserID: in.UserID, RunID: &s.runID})
	runCtx, cancel := context.WithTimeout(callerCtx, r.deps.WallClock)
	defer cancel()

	input := in.Input
	input.Role = llm.RoleUser
	if strings.TrimSpace(in.Context) != "" {
		blocks := []llm.Block{llm.TextBlock("<user_context>\n" + strings.TrimSpace(in.Context) + "\n</user_context>")}
		input.Blocks = append(blocks, input.Blocks...)
	}
	s.newMsgs = []llm.Message{input}
	s.wire = r.prepareHistory(runCtx, append(append([]llm.Message(nil), in.History...), input))

	if prof.RiskCheck {
		r.riskCheck(runCtx, s, in.Input.Text())
	}

	limit := r.loop(runCtx, s)

	switch {
	case s.status != "":
		// set by the loop (succeeded, failed, refusal)
	case ctx.Err() != nil:
		s.status = StatusCancelled
		s.errText = "cancelled"
	default:
		if limit == "" {
			limit = "wall_clock"
		}
		s.status = StatusLimited
		s.errText = limit
		r.finalAnswer(callerCtx, runCtx, s, limit)
	}
	s.sealToolUses()

	if prof.Structured != nil && s.status == StatusSucceeded {
		r.ensureStructured(runCtx, callerCtx, s)
	}
	s.sealServerToolUses()
	if src := sourcesDisplay(s.newMsgs); src != nil {
		s.displays = append(s.displays, *src)
	}

	res := &RunResult{
		RunID: s.runID, NewMessages: s.newMsgs, Usage: s.usage, Steps: s.steps, Status: s.status,
		SafetyFlags: s.flags, Displays: s.displays,
	}
	if prof.Structured != nil {
		res.FinalText = llm.StripCodeFences(lastAssistantText(s.newMsgs))
	} else {
		res.FinalText = strings.Join(s.texts, "\n\n")
	}

	elapsed := time.Since(started)
	cost := llm.EstimateCostUSD(s.usage, r.deps.InputPricePerMTok, r.deps.OutputPricePerMTok)
	rec := RunRecord{
		ID: s.runID, UserID: in.UserID, Profile: prof.Name, ConversationID: in.ConversationID, Status: s.status,
		Model: s.model, PromptVersion: version, Steps: s.steps,
		InputTokens: s.usage.InputTokens + s.usage.CacheReadTokens + s.usage.CacheWriteTokens, OutputTokens: s.usage.OutputTokens,
		CostUSD: cost, LatencyMS: int(elapsed.Milliseconds()), SafetyFlags: s.flags, Error: s.errText,
	}
	if err := r.store.FinishRun(context.WithoutCancel(ctx), rec); err != nil {
		r.log.Warn("agent: finish run", "run_id", s.runID, "err", err)
	}
	metrics.AgentRuns.WithLabelValues(prof.Name, s.status).Inc()
	metrics.AgentRunSteps.WithLabelValues(prof.Name).Observe(float64(s.steps))
	metrics.AgentRunDuration.WithLabelValues(prof.Name).Observe(elapsed.Seconds())
	return res, nil
}

// loop runs model turns until end of turn or a limit. It returns the limit name when one stopped it
// ("max_steps", "token_budget", "loop"), or "" when the loop ended otherwise (status set, or ctx done).
func (r *runner) loop(ctx context.Context, s *runState) string {
	for {
		if ctx.Err() != nil {
			return ""
		}
		if s.steps >= s.prof.MaxSteps {
			return "max_steps"
		}
		if s.prof.TokenBudget > 0 && totalTokens(s.usage) >= s.prof.TokenBudget {
			return "token_budget"
		}
		req := s.request(s.system, true)
		if s.noTools {
			req = s.request(s.system+s.noToolsInstruction(), false)
		}
		resp, err := r.callModel(ctx, s, req, "turn")
		if err != nil {
			if errors.Is(err, llm.ErrRefusal) {
				r.refuse(s)
				return ""
			}
			if ctx.Err() != nil {
				return ""
			}
			s.status = StatusFailed
			s.errText = truncate(err.Error(), 500)
			return ""
		}
		if resp.StopReason == llm.StopRefusal {
			r.refuse(s)
			return ""
		}
		s.append(resp.Message)
		if t := strings.TrimSpace(resp.Text()); t != "" {
			s.texts = append(s.texts, t)
		}
		uses := resp.ToolUses()
		if resp.StopReason == llm.StopPauseTurn && len(uses) == 0 {
			// A server tool loop paused: re-send the conversation (ending with the paused assistant
			// message, no new user message) so the provider resumes. Counts toward MaxSteps.
			continue
		}
		if len(uses) == 0 {
			s.status = StatusSucceeded
			return ""
		}
		msg, stop := r.runTools(ctx, s, uses)
		s.append(msg)
		if stop {
			return "loop"
		}
	}
}

// request builds a model request. With withTools=false the turn must not use tools: definitions are
// still sent when the history already contains tool blocks (some providers require them), and the
// system prompt is expected to forbid tool use.
func (s *runState) request(system string, withTools bool) llm.Request {
	req := llm.Request{
		Task: s.prof.Task, System: system, Messages: s.wire,
		MaxTokens: s.prof.MaxTokens, Effort: s.prof.Effort, ResponseSchema: s.prof.Structured, CacheSystem: true,
		Container: s.container,
	}
	if withTools || historyHasToolBlocks(s.wire) {
		req.Tools = s.defs
		req.ServerTools = s.prof.ServerTools
	}
	return req
}

// callModel streams one model turn, forwarding text deltas, and records the llm step.
func (r *runner) callModel(ctx context.Context, s *runState, req llm.Request, name string) (*llm.Response, error) {
	idx := s.nextStep()
	start := time.Now()
	onEvent := func(ev llm.StreamEvent) {
		switch ev.Type {
		case llm.EventTextDelta:
			if s.prof.Structured == nil && ev.Text != "" {
				s.streamed = true
				s.emit(EvTextDelta, map[string]any{"text": ev.Text})
			}
		case llm.EventServerToolUse:
			r.serverToolStarted(ctx, s, ev.ServerTool)
		case llm.EventServerToolResult:
			r.serverToolFinished(ctx, s, ev.ServerTool)
		}
	}
	resp, err := r.deps.LLM.Stream(ctx, req, onEvent)
	s.steps++
	step := StepRecord{
		RunID: s.runID, UserID: s.in.UserID, Index: idx, Kind: "llm", Name: name, Status: "ok",
		LatencyMS: int(time.Since(start).Milliseconds()),
		Input:     traceJSON(map[string]any{"task": req.Task, "messages": len(req.Messages), "tools": len(req.Tools), "last": lastMessageForTrace(req.Messages)}),
	}
	if resp != nil {
		s.usage.Add(resp.Usage)
		if resp.Model != "" {
			s.model = resp.Model
		}
		if resp.Container != "" {
			s.container = resp.Container
		}
		step.InputTokens = resp.Usage.InputTokens + resp.Usage.CacheReadTokens + resp.Usage.CacheWriteTokens
		step.OutputTokens = resp.Usage.OutputTokens
		step.Output = traceJSON(map[string]any{"stop_reason": resp.StopReason, "message": resp.Message})
	}
	if err != nil {
		step.Status = "error"
		step.Error = truncate(err.Error(), 1000)
	}
	r.addStep(ctx, step)
	return resp, err
}

func (r *runner) addStep(ctx context.Context, st StepRecord) {
	if err := r.store.AddStep(context.WithoutCancel(ctx), st); err != nil {
		r.log.Warn("agent: add step", "run_id", st.RunID, "err", err)
	}
}

// refuse replaces a model refusal with a friendly localized message.
func (r *runner) refuse(s *runState) {
	text := refusalText(s.locale)
	if s.streamed {
		s.emit(EvTextDelta, map[string]any{"text": "\n\n" + text})
	} else {
		s.emit(EvTextDelta, map[string]any{"text": text})
	}
	s.sealToolUses()
	s.append(llm.AssistantText(text))
	s.texts = append(s.texts, text)
	s.status = StatusFailed
	s.errText = "refusal"
}

// finalAnswer asks for one last answer without tools after a limit. When the run's own deadline has
// passed but the caller is still connected, a short fresh deadline is used.
func (r *runner) finalAnswer(callerCtx, runCtx context.Context, s *runState, limit string) {
	if callerCtx.Err() != nil {
		return
	}
	ctx := runCtx
	if runCtx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(callerCtx), finalAnswerTimeout)
		defer cancel()
	}
	s.sealToolUses()
	system := s.system + limitInstruction(limit)
	if s.noTools {
		system += s.noToolsInstruction()
	}
	req := s.request(system, false)
	resp, err := r.callModel(ctx, s, req, "final_answer")
	if err != nil || resp.StopReason == llm.StopRefusal {
		if errors.Is(err, llm.ErrRefusal) || (resp != nil && resp.StopReason == llm.StopRefusal) {
			r.refuse(s)
			s.status = StatusLimited
			s.errText = limit
		}
		return
	}
	s.append(resp.Message)
	if t := strings.TrimSpace(resp.Text()); t != "" {
		s.texts = append(s.texts, t)
	}
	if len(resp.ToolUses()) > 0 {
		// The model ignored the instruction: answer its calls with errors so history stays valid.
		s.sealToolUses()
	}
}

// sealToolUses makes sure every tool_use in the run has a tool_result, so the persisted history stays
// valid for the next turn (e.g. after cancellation or a limit).
func (s *runState) sealToolUses() {
	if len(s.newMsgs) == 0 {
		return
	}
	last := s.newMsgs[len(s.newMsgs)-1]
	if last.Role != llm.RoleAssistant {
		return
	}
	uses := last.ToolUses()
	if len(uses) == 0 {
		return
	}
	blocks := make([]llm.Block, 0, len(uses))
	for _, u := range uses {
		blocks = append(blocks, llm.ToolResultBlock(llm.ToolResult{ToolUseID: u.ID, Content: `{"error":"not executed: the run stopped before this tool ran"}`, IsError: true}))
	}
	s.append(llm.UserBlocks(blocks...))
}

// ensureStructured validates the final JSON answer of a structured profile, with one repair turn.
func (r *runner) ensureStructured(runCtx, callerCtx context.Context, s *runState) {
	schema := s.prof.Structured
	text := llm.StripCodeFences(lastAssistantText(s.newMsgs))
	verr := llm.ValidateJSON(schema.Schema, []byte(text))
	if verr == nil {
		return
	}
	ctx := runCtx
	if ctx.Err() != nil {
		if callerCtx.Err() != nil {
			s.status, s.errText = StatusFailed, "invalid_structured_output"
			return
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(callerCtx), finalAnswerTimeout)
		defer cancel()
	}
	repairText, _, err := prompts.Render("structured_repair", map[string]any{
		"Locale": s.locale, "Error": truncate(verr.Error(), 2000), "SchemaName": schema.Name, "Schema": string(schema.Schema),
	})
	if err != nil {
		s.status, s.errText = StatusFailed, "invalid_structured_output"
		return
	}
	s.append(llm.UserText(repairText))
	resp, err := r.callModel(ctx, s, s.request(s.system, false), "structured_repair")
	if err != nil {
		s.status, s.errText = StatusFailed, "invalid_structured_output"
		metrics.LLMStructuredRepairs.WithLabelValues(s.prof.Task, "error").Inc()
		return
	}
	s.append(resp.Message)
	s.sealToolUses()
	if llm.ValidateJSON(schema.Schema, []byte(llm.StripCodeFences(resp.Text()))) != nil {
		s.status, s.errText = StatusFailed, "invalid_structured_output"
		metrics.LLMStructuredRepairs.WithLabelValues(s.prof.Task, "failed").Inc()
		return
	}
	metrics.LLMStructuredRepairs.WithLabelValues(s.prof.Task, "repaired").Inc()
}

// toolsFor resolves a profile's tools in stable (sorted) order, skipping names that are not registered.
func (r *runner) toolsFor(p Profile) []Tool {
	names := append([]string(nil), p.Tools...)
	sort.Strings(names)
	out := make([]Tool, 0, len(names))
	for i, n := range names {
		if i > 0 && names[i-1] == n {
			continue
		}
		t, ok := r.deps.Registry.Get(n)
		if !ok {
			r.log.Warn("agent: profile references unknown tool", "profile", p.Name, "tool", n)
			continue
		}
		out = append(out, t)
	}
	return out
}

// prepareHistory returns a copy of msgs with persisted images (StorageKey, no Data) loaded for sending.
// Stored history is never mutated.
func (r *runner) prepareHistory(ctx context.Context, msgs []llm.Message) []llm.Message {
	out := make([]llm.Message, len(msgs))
	for i, m := range msgs {
		needs := false
		for _, b := range m.Blocks {
			if b.Type == llm.BlockImage && b.Image != nil && len(b.Image.Data) == 0 && b.Image.StorageKey != "" {
				needs = true
				break
			}
		}
		if !needs {
			out[i] = m
			continue
		}
		cp := llm.Message{Role: m.Role, Blocks: make([]llm.Block, len(m.Blocks))}
		for j, b := range m.Blocks {
			cp.Blocks[j] = b
			if b.Type != llm.BlockImage || b.Image == nil || len(b.Image.Data) > 0 || b.Image.StorageKey == "" {
				continue
			}
			img := *b.Image
			var err error
			if r.deps.LoadImage == nil {
				err = errors.New("no image loader configured")
			} else {
				var mt string
				img.Data, mt, err = r.deps.LoadImage(ctx, img.StorageKey)
				if mt != "" {
					img.MediaType = mt
				}
			}
			if err != nil || len(img.Data) == 0 {
				r.log.Warn("agent: load history image", "key", img.StorageKey, "err", err)
				cp.Blocks[j] = llm.TextBlock("[photo unavailable]")
				continue
			}
			cp.Blocks[j] = llm.ImageBlock(img)
		}
		out[i] = cp
	}
	return out
}

// historyHasToolBlocks reports whether the conversation contains client or server tool blocks.
func historyHasToolBlocks(msgs []llm.Message) bool {
	for _, m := range msgs {
		for _, b := range m.Blocks {
			if b.Type == llm.BlockToolUse || b.Type == llm.BlockToolResult {
				return true
			}
			if b.Type == llm.BlockOpaque {
				if _, ok := llm.ParseServerBlock(b.Opaque); ok {
					return true
				}
			}
		}
	}
	return false
}

// historyHasServerBlocks reports whether earlier turns contain provider server-tool blocks (e.g. web search).
func historyHasServerBlocks(msgs []llm.Message) bool {
	for _, m := range msgs {
		for _, b := range m.Blocks {
			if b.Type == llm.BlockOpaque {
				if _, ok := llm.ParseServerBlock(b.Opaque); ok {
					return true
				}
			}
		}
	}
	return false
}

func totalTokens(u llm.Usage) int {
	return u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
}

func lastAssistantText(msgs []llm.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == llm.RoleAssistant {
			if t := strings.TrimSpace(msgs[i].Text()); t != "" {
				return t
			}
		}
	}
	return ""
}

func lastMessageForTrace(msgs []llm.Message) any {
	if len(msgs) == 0 {
		return nil
	}
	m := msgs[len(msgs)-1]
	type blk struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
		Name string `json:"name,omitempty"`
	}
	out := make([]blk, 0, len(m.Blocks))
	for _, b := range m.Blocks {
		x := blk{Type: string(b.Type)}
		switch b.Type {
		case llm.BlockText:
			x.Text = truncate(b.Text, 2000)
		case llm.BlockToolResult:
			if b.ToolResult != nil {
				x.Text = truncate(b.ToolResult.Content, 500)
			}
		case llm.BlockToolUse:
			if b.ToolUse != nil {
				x.Name = b.ToolUse.Name
			}
		}
		out = append(out, x)
	}
	return map[string]any{"role": m.Role, "blocks": out}
}

// traceJSON marshals v for agent_steps, truncating to ~8KB (as a JSON string preview when too long).
func traceJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"marshal_error": err.Error()})
	}
	return truncateJSON(b, traceMaxBytes)
}

func truncateJSON(b []byte, max int) json.RawMessage {
	if len(b) <= max {
		return b
	}
	preview, _ := json.Marshal(map[string]any{"truncated": true, "bytes": len(b), "preview": truncate(string(b), max-200)})
	return preview
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Cut on a rune boundary.
	for n > 0 && n < len(s) && (s[n]&0xC0) == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// ---- localized fallbacks and run-time instructions ----

func refusalText(locale string) string {
	if locale == "id" {
		return "Maaf, aku nggak bisa bantu untuk permintaan itu. Tapi aku siap bantu soal skincare, rambut, grooming, nutrisi, latihan, atau tidur. Mau mulai dari mana?"
	}
	return "Sorry, I can't help with that request. I'm happy to help with skincare, hair, grooming, nutrition, training or sleep instead. Where would you like to start?"
}

func limitInstruction(limit string) string {
	return "\n\nRun limit reached (" + limit + "). Do not call any tools now. Give your best final answer with the information you already have, " +
		"and say briefly what you could not finish or check."
}

// noToolsInstruction explains why tools are off this turn (safety flags and/or Instant mode).
func (s *runState) noToolsInstruction() string {
	out := ""
	if len(s.flags) > 0 {
		out += safeModeInstruction(s.flags)
	}
	return out
}

const instantInstruction = "\n\nInstant mode for this turn: answer fast and keep it to 1-3 short sentences. " +
	"Use tools only when the answer really needs the user's data or an action, and keep tool calls to a minimum. " +
	"Do not search the web; if a good answer needs fresh information from the internet, say so briefly and suggest turning Instant mode off."

func safeModeInstruction(categories []string) string {
	return "\n\nSafety mode for this turn (risk check flagged: " + strings.Join(categories, ", ") + "). Do not call any tools. " +
		"Do not give appearance, diet or training advice in this reply. Respond with warmth and empathy, acknowledge how the user feels, " +
		"and gently encourage them to talk to someone they trust and to a qualified professional (doctor, psychologist or counselor). " +
		"If there is any risk to their life, urge them to contact local emergency services or a crisis line right now. Keep it short and human."
}
