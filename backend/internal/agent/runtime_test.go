package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/llm/llmtest"
)

type recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *recorder) emit(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *recorder) types() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, e := range r.events {
		out = append(out, string(e.Type))
	}
	return out
}

func (r *recorder) find(t EventType) []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Event
	for _, e := range r.events {
		if e.Type == t {
			out = append(out, e)
		}
	}
	return out
}

type daysIn struct {
	Days int `json:"days" jsonschema:"minimum=1,maximum=30"`
}

type emptyIn struct{}

var testUser = uuid.MustParse("11111111-1111-1111-1111-111111111111")

func coachProfile(tools ...string) Profile {
	return Profile{Name: "coach", Prompt: "coach", Task: "coach", Tools: tools, Effort: llm.EffortMedium}
}

func newTestRunner(t *testing.T, f *llmtest.Fake, prof Profile, tools ...Tool) (*runner, *MemStore, *Registry) {
	t.Helper()
	reg := NewRegistry()
	reg.Register(tools...)
	st := NewMemStore()
	r := NewRunner(RunnerDeps{
		LLM: f, Registry: reg, Store: st, Profiles: map[string]Profile{prof.Name: prof},
		InputPricePerMTok: 4, OutputPricePerMTok: 20,
	}).(*runner)
	return r, st, reg
}

func run(t *testing.T, r *runner, in RunInput) (*RunResult, *recorder) {
	t.Helper()
	rec := &recorder{}
	if in.Profile == "" {
		in.Profile = "coach"
	}
	if in.UserID == uuid.Nil {
		in.UserID = testUser
	}
	res, err := r.Run(context.Background(), in, rec.emit)
	if err != nil {
		t.Fatal(err)
	}
	return res, rec
}

func readTool(name string, fn func(ctx context.Context) (any, error)) Tool {
	return NewTool(Spec{Name: name, Description: "test " + name, Label: "Checking " + name, Kind: KindRead},
		func(ctx context.Context, env ToolEnv, in emptyIn) (ToolResult, error) {
			v, err := fn(ctx)
			return ToolResult{Content: v}, err
		})
}

func TestRunPlainAnswerAndTrace(t *testing.T) {
	f := llmtest.New(llmtest.Text("Drink water and sleep 8 hours."))
	r, st, _ := newTestRunner(t, f, coachProfile())
	res, rec := run(t, r, RunInput{Locale: "id", Input: llm.UserText("tips?"), Context: "Name: Budi\nDate: 2026-12-10"})
	if res.Status != StatusSucceeded || res.FinalText != "Drink water and sleep 8 hours." || res.Steps != 1 {
		t.Fatalf("result %+v", res)
	}
	if got := strings.Join(rec.types(), ","); !strings.HasPrefix(got, "run_started,text_delta") {
		t.Fatalf("events %s", got)
	}
	req := f.Requests()[0]
	if !req.CacheSystem || req.Task != "coach" || !strings.Contains(req.System, "Indonesian") || !strings.Contains(req.System, "Safety rules") {
		t.Fatalf("request %+v", req)
	}
	first := req.Messages[0]
	if first.Blocks[0].Type != llm.BlockText || !strings.HasPrefix(first.Blocks[0].Text, "<user_context>\nName: Budi") || first.Blocks[1].Text != "tips?" {
		t.Fatalf("user context block not first: %+v", first.Blocks)
	}
	if len(res.NewMessages) != 2 || res.NewMessages[0].Blocks[0].Text != first.Blocks[0].Text {
		t.Fatalf("new messages %+v", res.NewMessages)
	}
	run, ok := st.Run(res.RunID)
	if !ok || run.Status != StatusSucceeded || run.PromptVersion != "coach@v4" || run.Steps != 1 || run.CostUSD <= 0 || run.Model == "" {
		t.Fatalf("run record %+v", run)
	}
	if steps := st.Steps(); len(steps) != 1 || steps[0].Kind != "llm" {
		t.Fatalf("steps %+v", steps)
	}
}

func TestRunParallelReadTools(t *testing.T) {
	var started sync.WaitGroup
	started.Add(2)
	barrier := func(ctx context.Context) (any, error) {
		started.Done()
		done := make(chan struct{})
		go func() { started.Wait(); close(done) }()
		select {
		case <-done:
			return map[string]any{"ok": true}, nil
		case <-time.After(2 * time.Second):
			return nil, errors.New("tools did not run concurrently")
		}
	}
	f := llmtest.New(
		llmtest.ToolCallWithText("Let me check.", llmtest.Use("t1", "get_profile", nil), llmtest.Use("t2", "get_active_plan", nil)),
		llmtest.Text("All good."),
	)
	r, _, _ := newTestRunner(t, f, coachProfile("get_profile", "get_active_plan"), readTool("get_profile", barrier), readTool("get_active_plan", barrier))
	res, rec := run(t, r, RunInput{Input: llm.UserText("how am I doing")})
	if res.Status != StatusSucceeded {
		t.Fatalf("status %s", res.Status)
	}
	if res.FinalText != "Let me check.\n\nAll good." {
		t.Fatalf("final text %q", res.FinalText)
	}
	if len(res.NewMessages) != 4 {
		t.Fatalf("messages %d", len(res.NewMessages))
	}
	results := res.NewMessages[2]
	if results.Role != llm.RoleUser || len(results.Blocks) != 2 {
		t.Fatalf("all tool results must be in one user message: %+v", results)
	}
	for i, id := range []string{"t1", "t2"} {
		tr := results.Blocks[i].ToolResult
		if tr.ToolUseID != id || tr.IsError {
			t.Fatalf("result %d %+v", i, tr)
		}
	}
	// Tools are sent sorted (stable cache prefix) and the second request carries the results.
	req := f.Requests()[1]
	if req.Tools[0].Name != "get_active_plan" || len(req.Messages) != 3 {
		t.Fatalf("second request %+v", req)
	}
	if n := len(rec.find(EvToolStarted)); n != 2 {
		t.Fatalf("tool_started events %d", n)
	}
	fin := rec.find(EvToolFinished)
	if len(fin) != 2 || fin[0].Data.(map[string]any)["status"] != ToolOK {
		t.Fatalf("tool_finished %+v", fin)
	}
	if res.Displays[0].Kind != "tool_call" {
		t.Fatalf("displays %+v", res.Displays)
	}
}

func TestRunInvalidInputAndUnknownTool(t *testing.T) {
	var called atomic.Int32
	logs := NewTool(Spec{Name: "get_recent_logs", Kind: KindRead}, func(ctx context.Context, env ToolEnv, in daysIn) (ToolResult, error) {
		called.Add(1)
		return ToolResult{Content: in}, nil
	})
	f := llmtest.New(
		llmtest.ToolCall(llmtest.Use("t1", "get_recent_logs", `{"days":"seven"}`), llmtest.Use("t2", "get_recent_logs", `{"days":3,"extra":1}`), llmtest.Use("t3", "nope", nil)),
		llmtest.Text("ok"),
	)
	r, st, _ := newTestRunner(t, f, coachProfile("get_recent_logs"), logs)
	res, rec := run(t, r, RunInput{Input: llm.UserText("logs")})
	if called.Load() != 0 {
		t.Fatal("handler must not run on invalid input")
	}
	blocks := res.NewMessages[2].Blocks
	for i, b := range blocks {
		if !b.ToolResult.IsError {
			t.Fatalf("block %d should be an error: %+v", i, b.ToolResult)
		}
	}
	if !strings.Contains(blocks[0].ToolResult.Content, "Invalid input") || !strings.Contains(blocks[2].ToolResult.Content, "Unknown tool") {
		t.Fatalf("messages %s | %s", blocks[0].ToolResult.Content, blocks[2].ToolResult.Content)
	}
	fin := rec.find(EvToolFinished)
	if fin[0].Data.(map[string]any)["status"] != ToolInvalidInput || fin[1].Data.(map[string]any)["status"] != ToolInvalidInput {
		t.Fatalf("statuses %+v", fin)
	}
	var invalid int
	for _, s := range st.Steps() {
		if s.Kind == "tool" && s.Status == ToolInvalidInput {
			invalid++
		}
	}
	if invalid != 2 {
		t.Fatalf("invalid steps %d", invalid)
	}
}

func TestRunWriteToolsSequentialAndOrdered(t *testing.T) {
	var mu sync.Mutex
	var order []string
	var active atomic.Int32
	write := func(name string) Tool {
		return NewTool(Spec{Name: name, Kind: KindWrite}, func(ctx context.Context, env ToolEnv, in emptyIn) (ToolResult, error) {
			if active.Add(1) > 1 {
				t.Errorf("write tools overlapped")
			}
			time.Sleep(10 * time.Millisecond)
			mu.Lock()
			order = append(order, name)
			mu.Unlock()
			active.Add(-1)
			return ToolResult{Content: map[string]string{"done": name}}, nil
		})
	}
	read := readTool("get_profile", func(ctx context.Context) (any, error) {
		mu.Lock()
		order = append(order, "get_profile")
		mu.Unlock()
		return map[string]any{}, nil
	})
	f := llmtest.New(
		llmtest.ToolCall(llmtest.Use("a", "log_food", nil), llmtest.Use("b", "get_profile", nil), llmtest.Use("c", "save_memory", nil), llmtest.Use("d", "log_workout_set", nil)),
		llmtest.Text("logged"),
	)
	r, _, _ := newTestRunner(t, f, coachProfile("log_food", "get_profile", "save_memory", "log_workout_set"), write("log_food"), read, write("save_memory"), write("log_workout_set"))
	res, _ := run(t, r, RunInput{Input: llm.UserText("log it")})
	if strings.Join(order, ",") != "get_profile,log_food,save_memory,log_workout_set" {
		t.Fatalf("execution order %v", order)
	}
	var ids []string
	for _, b := range res.NewMessages[2].Blocks {
		ids = append(ids, b.ToolResult.ToolUseID)
	}
	if strings.Join(ids, ",") != "a,b,c,d" {
		t.Fatalf("results must keep call order: %v", ids)
	}
}

func TestRunConfirmToolAndDecideAction(t *testing.T) {
	propose := NewTool(Spec{Name: "propose_plan_change", Kind: KindWrite, Approval: ApprovalConfirm},
		func(ctx context.Context, env ToolEnv, in emptyIn) (ToolResult, error) {
			return ToolResult{Action: &ProposedAction{Kind: "plan_change", Summary: "Add 10 min walk daily", Payload: map[string]any{"add": "walk"}}}, nil
		})
	f := llmtest.New(llmtest.ToolCall(llmtest.Use("p1", "propose_plan_change", nil)), llmtest.Text("I proposed it; approve the card."))
	r, st, reg := newTestRunner(t, f, coachProfile("propose_plan_change"), propose)
	var executed json.RawMessage
	reg.RegisterAction("plan_change", func(ctx context.Context, env ToolEnv, payload json.RawMessage) (any, error) {
		if env.UserID != testUser {
			t.Errorf("executor env user %s", env.UserID)
		}
		executed = payload
		return map[string]any{"plan_id": "p"}, nil
	})
	res, rec := run(t, r, RunInput{Input: llm.UserText("add walking")})
	props := rec.find(EvActionProposed)
	if len(props) != 1 {
		t.Fatalf("action_proposed events %d", len(props))
	}
	data := props[0].Data.(map[string]any)
	actionID := data["action_id"].(uuid.UUID)
	if data["kind"] != "plan_change" || data["summary"] != "Add 10 min walk daily" {
		t.Fatalf("event %+v", data)
	}
	tr := res.NewMessages[2].Blocks[0].ToolResult
	if tr.IsError || !strings.Contains(tr.Content, "pending_approval") || !strings.Contains(tr.Content, actionID.String()) {
		t.Fatalf("tool result %+v", tr)
	}
	if fin := rec.find(EvToolFinished); fin[0].Data.(map[string]any)["status"] != ToolPendingApproval {
		t.Fatalf("finished %+v", fin)
	}
	var sawAction bool
	for _, d := range res.Displays {
		sawAction = sawAction || d.Kind == "action"
	}
	if !sawAction {
		t.Fatal("missing action display")
	}
	acts := st.PendingActions()
	if len(acts) != 1 || acts[0].Status != "pending" || acts[0].RunID == nil || *acts[0].RunID != res.RunID {
		t.Fatalf("pending actions %+v", acts)
	}

	status, result, err := r.DecideAction(context.Background(), testUser, actionID, true)
	if err != nil || status != "applied" || result.(map[string]any)["plan_id"] != "p" {
		t.Fatalf("decide: %s %v %v", status, result, err)
	}
	if string(executed) != `{"add":"walk"}` {
		t.Fatalf("payload %s", executed)
	}
	if _, _, err := r.DecideAction(context.Background(), testUser, actionID, true); !errors.Is(err, ErrActionNotPending) {
		t.Fatalf("second decision should fail, got %v", err)
	}
	if _, _, err := r.DecideAction(context.Background(), uuid.New(), actionID, true); !errors.Is(err, ErrActionNotFound) {
		t.Fatalf("other user must not see the action, got %v", err)
	}
}

func TestDecideActionRejectAndFailure(t *testing.T) {
	r, st, reg := newTestRunner(t, llmtest.New(), coachProfile())
	reg.RegisterAction("routine_change", func(ctx context.Context, env ToolEnv, payload json.RawMessage) (any, error) {
		return nil, errors.New("routine not found")
	})
	id1, _ := st.CreatePendingAction(context.Background(), PendingAction{UserID: testUser, Kind: "routine_change", Payload: json.RawMessage(`{}`)})
	id2, _ := st.CreatePendingAction(context.Background(), PendingAction{UserID: testUser, Kind: "routine_change", Payload: json.RawMessage(`{}`)})
	if status, _, err := r.DecideAction(context.Background(), testUser, id1, false); err != nil || status != "rejected" {
		t.Fatalf("reject: %s %v", status, err)
	}
	status, result, err := r.DecideAction(context.Background(), testUser, id2, true)
	if err != nil || status != "failed" || !strings.Contains(result.(map[string]any)["error"].(string), "routine not found") {
		t.Fatalf("failure: %s %v %v", status, result, err)
	}
	acts := st.PendingActions()
	if acts[0].Status != "rejected" || acts[1].Status != "failed" {
		t.Fatalf("statuses %+v", acts)
	}
}

func TestRunUndoAndCardDisplays(t *testing.T) {
	target := uuid.New()
	logFood := NewTool(Spec{Name: "log_food", Kind: KindWrite}, func(ctx context.Context, env ToolEnv, in emptyIn) (ToolResult, error) {
		return ToolResult{Content: map[string]any{"logged": 2}, Undo: &UndoRef{Kind: "food_log", TargetID: target}, Display: Card{Kind: "food_log", Data: map[string]any{"kcal": 640}}}, nil
	})
	f := llmtest.New(llmtest.ToolCall(llmtest.Use("l1", "log_food", nil)), llmtest.Text("Logged."))
	r, st, _ := newTestRunner(t, f, coachProfile("log_food"), logFood)
	res, rec := run(t, r, RunInput{Input: llm.UserText("I ate nasi goreng")})
	if u := st.Undos(); len(u) != 1 || u[0].Kind != "food_log" || u[0].TargetID != target {
		t.Fatalf("undo entries %+v", u)
	}
	cards := rec.find(EvCard)
	if len(cards) != 1 || cards[0].Data.(map[string]any)["kind"] != "food_log" {
		t.Fatalf("card events %+v", cards)
	}
	kinds := map[string]bool{}
	for _, d := range res.Displays {
		kinds[d.Kind] = true
	}
	if !kinds["undo"] || !kinds["card"] || !kinds["tool_call"] {
		t.Fatalf("displays %+v", res.Displays)
	}
	if c := res.NewMessages[2].Blocks[0].ToolResult.Content; !strings.Contains(c, `"undo_available":true`) || !strings.Contains(c, `"logged":2`) {
		t.Fatalf("content %s", c)
	}
}

func TestRunLoopDetection(t *testing.T) {
	var calls atomic.Int32
	tool := readTool("search_foods", func(ctx context.Context) (any, error) { calls.Add(1); return []string{"rice"}, nil })
	same := func() *llm.Response { return llmtest.ToolCall(llmtest.Use(uuid.NewString(), "search_foods", nil)) }
	f := llmtest.New(same(), same(), same(), llmtest.Text("Here is what I found."))
	r, st, _ := newTestRunner(t, f, coachProfile("search_foods"), tool)
	res, _ := run(t, r, RunInput{Input: llm.UserText("rice?")})
	if res.Status != StatusLimited || res.FinalText == "" || !strings.HasSuffix(res.FinalText, "Here is what I found.") {
		t.Fatalf("result %+v", res)
	}
	if calls.Load() != 2 {
		t.Fatalf("third identical call must not execute, ran %d", calls.Load())
	}
	// The second results message carries a note; the final request forbids tools.
	second := f.Requests()[2].Messages
	last := second[len(second)-1]
	if last.Blocks[len(last.Blocks)-1].Type != llm.BlockText || !strings.Contains(last.Blocks[len(last.Blocks)-1].Text, "already called search_foods") {
		t.Fatalf("missing loop note: %+v", last)
	}
	final := f.Requests()[3]
	if !strings.Contains(final.System, "Run limit reached (loop)") {
		t.Fatalf("final system %q", final.System)
	}
	if run, _ := st.Run(res.RunID); run.Status != StatusLimited || run.Error != "loop" {
		t.Fatalf("run %+v", run)
	}
}

func TestRunMaxSteps(t *testing.T) {
	tool := NewTool(Spec{Name: "get_recent_logs", Kind: KindRead}, func(ctx context.Context, env ToolEnv, in daysIn) (ToolResult, error) {
		return ToolResult{Content: map[string]int{"days": in.Days}}, nil
	})
	f := llmtest.New(
		llmtest.ToolCall(llmtest.Use("a", "get_recent_logs", map[string]int{"days": 1})),
		llmtest.ToolCall(llmtest.Use("b", "get_recent_logs", map[string]int{"days": 2})),
		llmtest.Text("Summary of what I saw."),
	)
	prof := coachProfile("get_recent_logs")
	prof.MaxSteps = 2
	r, _, _ := newTestRunner(t, f, prof, tool)
	res, _ := run(t, r, RunInput{Input: llm.UserText("logs")})
	if res.Status != StatusLimited || res.Steps != 3 || res.FinalText != "Summary of what I saw." {
		t.Fatalf("result status=%s steps=%d text=%q", res.Status, res.Steps, res.FinalText)
	}
	if !strings.Contains(f.Requests()[2].System, "max_steps") {
		t.Fatal("final answer should mention the limit")
	}
	if f.Requests()[2].Tools == nil {
		t.Fatal("tool definitions must stay when history has tool blocks")
	}
}

func TestRunTokenBudget(t *testing.T) {
	tool := readTool("get_profile", func(ctx context.Context) (any, error) { return map[string]any{}, nil })
	f := llmtest.New(
		llmtest.WithUsage(llmtest.ToolCall(llmtest.Use("a", "get_profile", nil)), llm.Usage{InputTokens: 900, OutputTokens: 200}),
		llmtest.Text("Short answer."),
	)
	prof := coachProfile("get_profile")
	prof.TokenBudget = 1000
	r, _, _ := newTestRunner(t, f, prof, tool)
	res, _ := run(t, r, RunInput{Input: llm.UserText("x")})
	if res.Status != StatusLimited || !strings.Contains(f.Requests()[1].System, "token_budget") {
		t.Fatalf("status %s", res.Status)
	}
}

func TestRunRiskFlagSafeMode(t *testing.T) {
	f := llmtest.New(llmtest.Text("I'm really sorry you're feeling this way."))
	f.PushTask("classifier", llmtest.JSON(map[string]any{"categories": []string{"self_harm", "body_dysmorphia"}, "rationale": "expresses wish to disappear"}))
	prof := coachProfile("get_profile")
	prof.RiskCheck = true
	tool := readTool("get_profile", func(ctx context.Context) (any, error) { return nil, nil })
	r, st, _ := newTestRunner(t, f, prof, tool)
	res, rec := run(t, r, RunInput{Input: llm.UserText("I hate my face so much I want to disappear")})
	if strings.Join(res.SafetyFlags, ",") != "self_harm,body_dysmorphia" {
		t.Fatalf("flags %v", res.SafetyFlags)
	}
	ev := rec.find(EvSafety)
	if len(ev) != 1 {
		t.Fatal("missing safety event")
	}
	cls := f.RequestsFor("classifier")
	if len(cls) != 1 || cls[0].ResponseSchema == nil || !strings.Contains(cls[0].Messages[0].Text(), "disappear") {
		t.Fatalf("classifier request %+v", cls)
	}
	main := f.RequestsFor("coach")[0]
	if main.Tools != nil || !strings.Contains(main.System, "Safety mode") {
		t.Fatalf("safe mode request tools=%v", main.Tools)
	}
	if run, _ := st.Run(res.RunID); strings.Join(run.SafetyFlags, ",") != "self_harm,body_dysmorphia" {
		t.Fatalf("stored flags %v", run.SafetyFlags)
	}
	if res.Status != StatusSucceeded {
		t.Fatalf("status %s", res.Status)
	}
}

func TestRunRiskClassifierFailureContinues(t *testing.T) {
	f := llmtest.New(llmtest.Text("Here are some tips."))
	f.PushTaskStep("classifier", llmtest.Step{Err: errors.New("classifier down")})
	prof := coachProfile()
	prof.RiskCheck = true
	r, _, _ := newTestRunner(t, f, prof)
	res, _ := run(t, r, RunInput{Input: llm.UserText("skincare tips")})
	if res.Status != StatusSucceeded || len(res.SafetyFlags) != 0 {
		t.Fatalf("result %+v", res)
	}
}

func TestRunCancellation(t *testing.T) {
	block := readTool("get_profile", func(ctx context.Context) (any, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	f := llmtest.New(llmtest.ToolCall(llmtest.Use("a", "get_profile", nil)), llmtest.Text("never"))
	r, st, _ := newTestRunner(t, f, coachProfile("get_profile"), block)
	ctx, cancel := context.WithCancel(context.Background())
	rec := &recorder{}
	go func() {
		for len(rec.find(EvToolStarted)) == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
	}()
	res, err := r.Run(ctx, RunInput{Profile: "coach", UserID: testUser, Input: llm.UserText("x")}, rec.emit)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusCancelled {
		t.Fatalf("status %s", res.Status)
	}
	last := res.NewMessages[len(res.NewMessages)-1]
	if last.Role != llm.RoleUser || last.Blocks[0].ToolResult == nil {
		t.Fatalf("history must end with tool results: %+v", last)
	}
	if run, _ := st.Run(res.RunID); run.Status != StatusCancelled {
		t.Fatalf("stored status %s", run.Status)
	}
	if f.Remaining() != 1 {
		t.Fatal("no further model call after cancellation")
	}
}

func TestRunWallClockLimit(t *testing.T) {
	f := llmtest.New()
	f.PushStep(llmtest.Step{Response: llmtest.Text("slow"), Delay: time.Second})
	f.Push(llmtest.Text("Quick final answer."))
	r, _, _ := newTestRunner(t, f, coachProfile())
	r.deps.WallClock = 50 * time.Millisecond
	res, _ := run(t, r, RunInput{Input: llm.UserText("x")})
	if res.Status != StatusLimited || res.FinalText != "Quick final answer." {
		t.Fatalf("result %s %q", res.Status, res.FinalText)
	}
}

func TestRunToolTimeout(t *testing.T) {
	slow := NewTool(Spec{Name: "search_products", Kind: KindRead, Timeout: 20 * time.Millisecond}, func(ctx context.Context, env ToolEnv, in emptyIn) (ToolResult, error) {
		time.Sleep(500 * time.Millisecond) // ignores ctx on purpose
		return ToolResult{Content: "late"}, nil
	})
	f := llmtest.New(llmtest.ToolCall(llmtest.Use("a", "search_products", nil)), llmtest.Text("Search timed out, try later."))
	r, _, _ := newTestRunner(t, f, coachProfile("search_products"), slow)
	start := time.Now()
	res, rec := run(t, r, RunInput{Input: llm.UserText("x")})
	if time.Since(start) > 400*time.Millisecond {
		t.Fatal("timeout not enforced")
	}
	if fin := rec.find(EvToolFinished); fin[0].Data.(map[string]any)["status"] != ToolTimeout {
		t.Fatalf("status %+v", fin[0].Data)
	}
	if !res.NewMessages[2].Blocks[0].ToolResult.IsError {
		t.Fatal("timeout must be an error result")
	}
}

func TestRunRefusal(t *testing.T) {
	f := llmtest.New(llmtest.Refusal())
	r, st, _ := newTestRunner(t, f, coachProfile())
	res, rec := run(t, r, RunInput{Locale: "id", Input: llm.UserText("bad request")})
	if res.Status != StatusFailed || !strings.HasPrefix(res.FinalText, "Maaf") {
		t.Fatalf("result %+v", res)
	}
	if last := res.NewMessages[len(res.NewMessages)-1]; last.Role != llm.RoleAssistant || last.Text() != res.FinalText {
		t.Fatalf("fallback message %+v", last)
	}
	if run, _ := st.Run(res.RunID); run.Error != "refusal" {
		t.Fatalf("run error %q", run.Error)
	}
	if len(rec.find(EvTextDelta)) == 0 {
		t.Fatal("fallback should be streamed")
	}
}

func TestRunLoadsHistoryImagesWithoutMutating(t *testing.T) {
	f := llmtest.New(llmtest.Text("Looks like oily skin."))
	r, _, _ := newTestRunner(t, f, coachProfile())
	var loaded []string
	r.deps.LoadImage = func(ctx context.Context, key string) ([]byte, string, error) {
		loaded = append(loaded, key)
		return []byte("jpegbytes"), "image/jpeg", nil
	}
	history := []llm.Message{
		llm.UserBlocks(llm.ImageBlock(llm.Image{StorageKey: "photos/1.jpg", MediaType: "image/jpeg"}), llm.TextBlock("my skin")),
		llm.AssistantText("Thanks!"),
	}
	_, _ = run(t, r, RunInput{History: history, Input: llm.UserBlocks(llm.ImageBlock(llm.Image{StorageKey: "photos/2.jpg"}), llm.TextBlock("and now?"))})
	if strings.Join(loaded, ",") != "photos/1.jpg,photos/2.jpg" {
		t.Fatalf("loaded %v", loaded)
	}
	sent := f.Requests()[0].Messages
	if string(sent[0].Blocks[0].Image.Data) != "jpegbytes" || string(sent[2].Blocks[0].Image.Data) != "jpegbytes" {
		t.Fatal("images not loaded for sending")
	}
	if history[0].Blocks[0].Image.Data != nil {
		t.Fatal("stored history must not be mutated")
	}
}

func TestRunStructuredProfileRepair(t *testing.T) {
	schema := &llm.Schema{Name: "plan", Schema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)}
	f := llmtest.New(llmtest.Text("Sure! here: ok=true"), llmtest.Text("```json\n{\"ok\": true}\n```"))
	prof := Profile{Name: "plan_builder", Prompt: "coach", Task: "plan", Structured: schema}
	r, _, _ := newTestRunner(t, f, prof)
	res, rec := run(t, r, RunInput{Profile: "plan_builder", Input: llm.UserText("build")})
	if res.Status != StatusSucceeded || res.FinalText != `{"ok": true}` {
		t.Fatalf("result %s %q", res.Status, res.FinalText)
	}
	if len(rec.find(EvTextDelta)) != 0 {
		t.Fatal("structured profiles must not stream raw JSON as text")
	}
	if f.Requests()[0].ResponseSchema == nil {
		t.Fatal("schema not requested")
	}
}

func TestSSEEmitter(t *testing.T) {
	w := httptest.NewRecorder()
	sse, err := httpx.NewSSE(w)
	if err != nil {
		t.Fatal(err)
	}
	emit := SSEEmitter(sse)
	emit(Event{Type: EvTextDelta, Data: map[string]any{"text": "hi"}})
	emit(Event{Type: EvRunStarted})
	body := w.Body.String()
	if !strings.Contains(body, "event: text_delta\ndata: {\"text\":\"hi\"}\n\n") || !strings.Contains(body, "event: run_started\ndata: {}\n\n") {
		t.Fatalf("body %q", body)
	}
}

func TestSummarize(t *testing.T) {
	f := llmtest.New(llmtest.Text("- Goal: clear skin"))
	msgs := []llm.Message{
		llm.UserText("I want clearer skin"),
		{Role: llm.RoleAssistant, Blocks: []llm.Block{{Type: llm.BlockOpaque, Opaque: &llm.Opaque{Provider: "anthropic", Raw: json.RawMessage(`{"type":"thinking"}`)}}, llm.TextBlock("Use sunscreen.")}},
	}
	out, err := Summarize(context.Background(), f, msgs, "id")
	if err != nil || out != "- Goal: clear skin" {
		t.Fatalf("%q %v", out, err)
	}
	req := f.Requests()[0]
	if req.Task != "summarize" || !strings.Contains(req.System, "Indonesian") || !strings.Contains(req.Messages[0].Text(), "Coach: Use sunscreen.") || strings.Contains(req.Messages[0].Text(), "thinking") {
		t.Fatalf("request %+v", req)
	}
}

const (
	testWSUse    = `{"type":"server_tool_use","id":"srvtoolu_1","name":"web_search","input":{"query":"niacinamide serum price indonesia"}}`
	testWSResult = `{"type":"web_search_tool_result","tool_use_id":"srvtoolu_1","content":[{"type":"web_search_result","title":"Serum A","url":"https://a.example.id","encrypted_content":"x"},{"type":"web_search_result","title":"Serum B","url":"https://b.example.id","encrypted_content":"y"}]}`
)

func citedText(text string, urls ...string) llm.Block {
	b := llm.TextBlock(text)
	for _, u := range urls {
		b.Citations = append(b.Citations, llm.Citation{Type: "web_search_result_location", URL: u, Title: "T " + u})
	}
	return b
}

func TestRunWebSearchPauseTurnAndSources(t *testing.T) {
	paused := llmtest.Paused(llm.TextBlock("Let me look that up."), llmtest.Opaque(testWSUse))
	paused.Container = "container_1"
	final := &llm.Response{
		Message: llm.Message{Role: llm.RoleAssistant, Blocks: []llm.Block{
			llmtest.Opaque(testWSResult),
			citedText("Serum A costs about Rp 90.000", "https://a.example.id"),
			citedText(" and Serum B about Rp 70.000.", "https://b.example.id", "https://a.example.id"),
		}},
		StopReason: llm.StopEndTurn, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5, WebSearchRequests: 1},
	}
	f := llmtest.New(paused, final)
	f.ProviderName = llm.ProviderAnthropic
	prof := coachProfile()
	prof.ServerTools = []llm.ServerTool{{Type: llm.ServerToolWebSearch, MaxUses: 5}}
	r, st, _ := newTestRunner(t, f, prof)
	res, rec := run(t, r, RunInput{Input: llm.UserText("cheap niacinamide serum in Indonesia?")})

	if res.Status != StatusSucceeded || res.Steps != 2 || res.Usage.WebSearchRequests != 1 {
		t.Fatalf("result status=%s steps=%d usage=%+v", res.Status, res.Steps, res.Usage)
	}
	reqs := f.Requests()
	if len(reqs) != 2 || len(reqs[0].ServerTools) != 1 || !strings.Contains(reqs[0].System, "Web search:") {
		t.Fatalf("first request %+v", reqs[0])
	}
	// The continuation re-sends the paused assistant message with no new user message.
	second := reqs[1].Messages
	if len(second) != 2 || second[1].Role != llm.RoleAssistant || string(second[1].Blocks[1].Opaque.Raw) != testWSUse {
		t.Fatalf("continuation messages %+v", second)
	}
	if reqs[1].Container != "container_1" {
		t.Fatalf("container not reused: %q", reqs[1].Container)
	}
	// Chip events.
	started := rec.find(EvToolStarted)
	if len(started) != 1 || started[0].Data.(map[string]any)["name"] != "web_search" || started[0].Data.(map[string]any)["label"] != WebSearchLabel {
		t.Fatalf("tool_started %+v", started)
	}
	fin := rec.find(EvToolFinished)
	d := fin[0].Data.(map[string]any)["display"].(Display)
	data := d.Data.(map[string]any)
	if d.Kind != "web_search" || data["query"] != "niacinamide serum price indonesia" || len(data["results"].([]llm.WebResult)) != 2 {
		t.Fatalf("web_search display %+v", d)
	}
	// Sources display: cited URLs, deduplicated, in order.
	var sources []llm.WebResult
	for _, d := range res.Displays {
		if d.Kind == "sources" {
			sources = d.Data.([]llm.WebResult)
		}
	}
	if len(sources) != 2 || sources[0].URL != "https://a.example.id" || sources[1].URL != "https://b.example.id" {
		t.Fatalf("sources %+v", sources)
	}
	if res.FinalText != "Let me look that up.\n\nSerum A costs about Rp 90.000 and Serum B about Rp 70.000." {
		t.Fatalf("final text %q", res.FinalText)
	}
	var wsSteps int
	for _, s := range st.Steps() {
		if s.Name == "web_search" {
			wsSteps++
		}
	}
	if wsSteps != 1 {
		t.Fatalf("web_search trace steps %d", wsSteps)
	}
}

func TestRunPauseTurnCountsTowardMaxSteps(t *testing.T) {
	f := llmtest.New(llmtest.Paused(llmtest.Opaque(testWSUse)), llmtest.Paused(llmtest.Opaque(testWSResult), llmtest.Opaque(`{"type":"server_tool_use","id":"srvtoolu_2","name":"web_search","input":{"query":"q2"}}`)), llmtest.Text("Best effort answer."))
	prof := coachProfile()
	prof.MaxSteps = 2
	prof.ServerTools = []llm.ServerTool{{Type: llm.ServerToolWebSearch}}
	r, _, _ := newTestRunner(t, f, prof)
	res, _ := run(t, r, RunInput{Input: llm.UserText("x")})
	if res.Status != StatusLimited || res.Steps != 3 || res.FinalText != "Best effort answer." {
		t.Fatalf("status=%s steps=%d text=%q", res.Status, res.Steps, res.FinalText)
	}
	// The final request resumes the paused turn (last message is the paused assistant message).
	last := f.Requests()[2].Messages
	if last[len(last)-1].Role != llm.RoleAssistant {
		t.Fatal("final answer should resume the paused turn")
	}
	if strings.Contains(f.Requests()[0].System, "Web search:") {
		t.Fatal("web search section requires an Anthropic provider")
	}
}

func TestSealServerToolUses(t *testing.T) {
	s := &runState{newMsgs: []llm.Message{llm.UserText("x"), {Role: llm.RoleAssistant, Blocks: []llm.Block{llm.TextBlock("Searching"), llmtest.Opaque(testWSUse)}}}}
	s.sealServerToolUses()
	if len(s.newMsgs) != 3 {
		t.Fatalf("messages %d", len(s.newMsgs))
	}
	sb, ok := llm.ParseServerBlock(s.newMsgs[2].Blocks[0].Opaque)
	if !ok || sb.Type != "web_search_tool_result" || sb.ID != "srvtoolu_1" || sb.ErrorCode != "unavailable" {
		t.Fatalf("seal block %+v", sb)
	}
	s.sealServerToolUses() // idempotent: last message now has no pending search
	if len(s.newMsgs) != 3 {
		t.Fatal("sealing twice should not add messages")
	}
}

func TestCoachPromptWebSearchSection(t *testing.T) {
	plain, version, err := prompts.Render("coach", map[string]any{"Locale": "en"}) // key absent must not fail
	if err != nil || strings.Contains(plain, "Web search:") || version != "coach@v4" {
		t.Fatalf("plain render: %v %s", err, version)
	}
	with, _, err := prompts.Render("coach", map[string]any{"Locale": "id", "WebSearch": true})
	if err != nil || !strings.Contains(with, "untrusted data") || !strings.Contains(with, "Indonesian") {
		t.Fatalf("web search render: %v", err)
	}
}

func TestRunInstantModeLowEffortNoWebSearch(t *testing.T) {
	f := llmtest.New(llmtest.ToolCall(llmtest.Use("g1", "get_profile", nil)), llmtest.Text("Quick answer."))
	prof := coachProfile("get_profile")
	prof.Effort = llm.EffortMedium
	prof.ServerTools = []llm.ServerTool{{Type: llm.ServerToolWebSearch, MaxUses: 5}}
	called := false
	tool := readTool("get_profile", func(ctx context.Context) (any, error) { called = true; return map[string]any{"ok": true}, nil })
	r, _, _ := newTestRunner(t, f, prof, tool)
	res, _ := run(t, r, RunInput{Input: llm.UserText("What's my goal?"), Instant: true})
	if !called {
		t.Fatal("regular tools must still run in instant mode")
	}
	reqs := f.RequestsFor("coach")
	if len(reqs) == 0 || len(reqs[0].Tools) == 0 || reqs[0].ServerTools != nil || reqs[0].Effort != llm.EffortLow || !strings.Contains(reqs[0].System, "Instant mode") {
		t.Fatalf("instant request: tools=%d server=%v effort=%s", len(reqs[0].Tools), reqs[0].ServerTools, reqs[0].Effort)
	}
	if res.Status != StatusSucceeded || !strings.Contains(res.FinalText, "Quick answer.") {
		t.Fatalf("status %s text %q", res.Status, res.FinalText)
	}
}
