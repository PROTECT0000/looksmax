// Package llmtest provides scripted, network-free fakes of llm.Client and llm.Embedder for unit tests.
//
//	f := llmtest.New(
//		llmtest.ToolCall(llmtest.Use("t1", "get_profile", map[string]any{})),
//		llmtest.Text("Here is your plan."),
//	)
//	f.PushTask("classifier", llmtest.JSON(map[string]any{"categories": []string{}}))
//
// Responses are consumed in order. Per-task queues (PushTask) take precedence over the default queue so
// side calls such as the risk classifier do not disturb the main script.
package llmtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"looksmax/internal/llm"
)

// Step is one scripted reply.
type Step struct {
	Response *llm.Response
	Err      error
	// Delay blocks before replying (honouring ctx cancellation); useful for timeout/cancel tests.
	Delay time.Duration
}

// ErrNoScript is returned when the fake runs out of scripted responses.
var ErrNoScript = errors.New("llmtest: no scripted response left")

// Fake is a scripted llm.Client. It is safe for concurrent use.
type Fake struct {
	mu       sync.Mutex
	queue    []Step
	byTask   map[string][]Step
	requests []llm.Request
	// Handler, when set, answers requests that have no scripted step left (instead of ErrNoScript).
	Handler func(req llm.Request) (*llm.Response, error)
	// ProviderName is returned by Provider(); default "fake".
	ProviderName string
	// ChunkSize splits streamed text into deltas of this many runes; default 8.
	ChunkSize int
}

var _ llm.Client = (*Fake)(nil)

// New returns a fake that replies with the given responses in order.
func New(responses ...*llm.Response) *Fake {
	f := &Fake{byTask: map[string][]Step{}}
	f.Push(responses...)
	return f
}

// Push appends responses to the default queue.
func (f *Fake) Push(responses ...*llm.Response) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range responses {
		f.queue = append(f.queue, Step{Response: r})
	}
	return f
}

// PushStep appends a fully specified step to the default queue.
func (f *Fake) PushStep(s Step) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queue = append(f.queue, s)
	return f
}

// PushError appends an error reply to the default queue.
func (f *Fake) PushError(err error) *Fake { return f.PushStep(Step{Err: err}) }

// PushTask appends responses to the queue used for requests whose Task equals task.
func (f *Fake) PushTask(task string, responses ...*llm.Response) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byTask == nil {
		f.byTask = map[string][]Step{}
	}
	for _, r := range responses {
		f.byTask[task] = append(f.byTask[task], Step{Response: r})
	}
	return f
}

// PushTaskStep appends a fully specified step to a task queue.
func (f *Fake) PushTaskStep(task string, s Step) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byTask == nil {
		f.byTask = map[string][]Step{}
	}
	f.byTask[task] = append(f.byTask[task], s)
	return f
}

// Requests returns a copy of every request received, in order.
func (f *Fake) Requests() []llm.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]llm.Request(nil), f.requests...)
}

// RequestsFor returns the requests received for one task.
func (f *Fake) RequestsFor(task string) []llm.Request {
	var out []llm.Request
	for _, r := range f.Requests() {
		if r.Task == task {
			out = append(out, r)
		}
	}
	return out
}

// Remaining reports how many scripted steps are left (all queues).
func (f *Fake) Remaining() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := len(f.queue)
	for _, q := range f.byTask {
		n += len(q)
	}
	return n
}

func (f *Fake) Provider() string {
	if f.ProviderName != "" {
		return f.ProviderName
	}
	return "fake"
}

func (f *Fake) next(req llm.Request) (Step, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, cloneRequest(req))
	if q := f.byTask[req.Task]; len(q) > 0 {
		f.byTask[req.Task] = q[1:]
		return q[0], true
	}
	if len(f.queue) > 0 {
		s := f.queue[0]
		f.queue = f.queue[1:]
		return s, true
	}
	return Step{}, false
}

func (f *Fake) reply(ctx context.Context, req llm.Request) (*llm.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, ok := f.next(req)
	if !ok {
		if f.Handler != nil {
			return f.Handler(req)
		}
		return nil, fmt.Errorf("%w (task %q)", ErrNoScript, req.Task)
	}
	if s.Delay > 0 {
		t := time.NewTimer(s.Delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.C:
		}
	}
	if s.Err != nil {
		return s.Response, s.Err
	}
	if s.Response == nil {
		return nil, fmt.Errorf("llmtest: scripted step has neither response nor error")
	}
	resp := *s.Response
	resp.Message = cloneMessage(s.Response.Message)
	if resp.Provider == "" {
		resp.Provider = f.Provider()
	}
	if resp.Model == "" {
		if req.Model != "" {
			resp.Model = req.Model
		} else {
			resp.Model = "fake-model"
		}
	}
	if resp.StopReason == llm.StopRefusal && resp.Text() == "" {
		return &resp, llm.ErrRefusal
	}
	return &resp, nil
}

func (f *Fake) Generate(ctx context.Context, req llm.Request) (*llm.Response, error) {
	return f.reply(ctx, req)
}

// Stream replays the scripted response as events: text deltas in chunks, then tool_use start/stop per call.
func (f *Fake) Stream(ctx context.Context, req llm.Request, onEvent func(llm.StreamEvent)) (*llm.Response, error) {
	resp, err := f.reply(ctx, req)
	if resp == nil || onEvent == nil {
		return resp, err
	}
	size := f.ChunkSize
	if size <= 0 {
		size = 8
	}
	for _, b := range resp.Message.Blocks {
		switch b.Type {
		case llm.BlockText:
			r := []rune(b.Text)
			for i := 0; i < len(r); i += size {
				j := min(i+size, len(r))
				onEvent(llm.StreamEvent{Type: llm.EventTextDelta, Text: string(r[i:j])})
			}
		case llm.BlockToolUse:
			tu := *b.ToolUse
			onEvent(llm.StreamEvent{Type: llm.EventToolUseStart, ToolUse: &llm.ToolUse{ID: tu.ID, Name: tu.Name}})
			onEvent(llm.StreamEvent{Type: llm.EventToolUseStop, ToolUse: &tu})
		case llm.BlockOpaque:
			// Server tool blocks (web search) are reported like the Anthropic adapter does.
			if sb, ok := llm.ParseServerBlock(b.Opaque); ok {
				ev := &llm.ServerToolEvent{ID: sb.ID, Name: sb.Name, Input: sb.Input, Results: sb.Results, ErrorCode: sb.ErrorCode}
				typ := llm.EventServerToolResult
				if sb.Type == "server_tool_use" {
					typ = llm.EventServerToolUse
				}
				onEvent(llm.StreamEvent{Type: typ, ServerTool: ev})
			}
		}
	}
	return resp, err
}

// ---- response builders ----

// Text is an end_turn reply with one text block.
func Text(s string) *llm.Response {
	return &llm.Response{Message: llm.AssistantText(s), StopReason: llm.StopEndTurn, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}
}

// JSON is an end_turn reply whose text is v marshalled as JSON.
func JSON(v any) *llm.Response {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Text(string(b))
}

// Use builds a tool call; input is marshalled to JSON (json.RawMessage and []byte are used as-is).
func Use(id, name string, input any) llm.ToolUse {
	var raw json.RawMessage
	switch v := input.(type) {
	case nil:
		raw = json.RawMessage("{}")
	case json.RawMessage:
		raw = v
	case []byte:
		raw = v
	case string:
		raw = json.RawMessage(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		raw = b
	}
	return llm.ToolUse{ID: id, Name: name, Input: raw}
}

// ToolCall is a tool_use reply carrying the given calls (optionally preceded by text via ToolCallWithText).
func ToolCall(calls ...llm.ToolUse) *llm.Response { return ToolCallWithText("", calls...) }

// ToolCallWithText is a tool_use reply with leading text.
func ToolCallWithText(text string, calls ...llm.ToolUse) *llm.Response {
	msg := llm.Message{Role: llm.RoleAssistant}
	if text != "" {
		msg.Blocks = append(msg.Blocks, llm.TextBlock(text))
	}
	for _, c := range calls {
		c := c
		msg.Blocks = append(msg.Blocks, llm.Block{Type: llm.BlockToolUse, ToolUse: &c})
	}
	return &llm.Response{Message: msg, StopReason: llm.StopToolUse, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}
}

// Refusal is a refusal reply with no text (the fake returns llm.ErrRefusal with it).
func Refusal() *llm.Response {
	return &llm.Response{Message: llm.Message{Role: llm.RoleAssistant}, StopReason: llm.StopRefusal}
}

// WithUsage sets usage on a response and returns it.
func WithUsage(r *llm.Response, u llm.Usage) *llm.Response { r.Usage = u; return r }

func cloneRequest(r llm.Request) llm.Request {
	c := r
	c.Messages = make([]llm.Message, len(r.Messages))
	for i, m := range r.Messages {
		c.Messages[i] = cloneMessage(m)
	}
	c.Tools = append([]llm.ToolDef(nil), r.Tools...)
	return c
}

func cloneMessage(m llm.Message) llm.Message {
	c := llm.Message{Role: m.Role, Blocks: make([]llm.Block, len(m.Blocks))}
	for i, b := range m.Blocks {
		nb := b
		if b.Image != nil {
			img := *b.Image
			nb.Image = &img
		}
		if b.ToolUse != nil {
			tu := *b.ToolUse
			nb.ToolUse = &tu
		}
		if b.ToolResult != nil {
			tr := *b.ToolResult
			nb.ToolResult = &tr
		}
		if b.Opaque != nil {
			op := *b.Opaque
			nb.Opaque = &op
		}
		nb.Citations = append([]llm.Citation(nil), b.Citations...)
		c.Blocks[i] = nb
	}
	return c
}

// Paused is a pause_turn reply carrying the given blocks (e.g. a trailing server_tool_use).
func Paused(blocks ...llm.Block) *llm.Response {
	return &llm.Response{Message: llm.Message{Role: llm.RoleAssistant, Blocks: blocks}, StopReason: llm.StopPauseTurn, Usage: llm.Usage{InputTokens: 10, OutputTokens: 5}}
}

// Opaque builds an Anthropic opaque block from raw JSON.
func Opaque(raw string) llm.Block {
	return llm.Block{Type: llm.BlockOpaque, Opaque: &llm.Opaque{Provider: llm.ProviderAnthropic, Raw: json.RawMessage(raw)}}
}
