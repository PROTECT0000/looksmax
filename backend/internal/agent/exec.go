package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// Tool call statuses (agent_steps.status, tool_finished.status, metrics).
const (
	ToolOK              = "ok"
	ToolError           = "error"
	ToolInvalidInput    = "invalid_input"
	ToolTimeout         = "timeout"
	ToolPendingApproval = "pending_approval"
)

type toolCall struct {
	use     llm.ToolUse
	tool    Tool
	ready   bool // validated and allowed to run
	content string
	isError bool
	status  string
	err     string
}

// runTools validates and executes one turn's tool calls and returns ONE user message with every
// tool_result (in call order), plus loop-detection notes. stop reports a repeated identical call
// (third occurrence), which ends the loop.
func (r *runner) runTools(ctx context.Context, s *runState, uses []llm.ToolUse) (llm.Message, bool) {
	calls := make([]*toolCall, len(uses))
	var notes []string
	stop := false
	for i, u := range uses {
		c := &toolCall{use: u}
		calls[i] = c
		key := u.Name + "\x00" + canonicalJSON(u.Input)
		s.seen[key]++
		n := s.seen[key]
		t, known := s.tools[u.Name]
		switch {
		case s.noTools:
			c.fail(ToolError, "Tools are disabled for this turn. Reply to the user directly without calling tools.")
		case !known:
			c.fail(ToolError, fmt.Sprintf("Unknown tool %q. Use only the tools you were given.", u.Name))
		case n >= 3:
			c.fail(ToolError, "Not executed: this exact call was already made twice in this run. Use the earlier results.")
			stop = true
		default:
			if err := validateInput(t, u.Input); err != nil {
				c.fail(ToolInvalidInput, "Invalid input for "+u.Name+": "+err.Error()+". Fix the arguments to match the tool's input schema and try again.")
			} else {
				c.tool, c.ready = t, true
			}
			if n == 2 {
				notes = append(notes, fmt.Sprintf("Note: you already called %s with exactly the same input earlier in this run. Reuse that result instead of calling it again.", u.Name))
			}
		}
		if !c.ready {
			r.finishCall(ctx, s, c, nil, 0)
		}
	}

	// Reads and computes run concurrently; writes run sequentially afterwards, in call order.
	var g errgroup.Group
	for _, c := range calls {
		if c.ready && c.tool.Kind != KindWrite {
			g.Go(func() error { r.execTool(ctx, s, c); return nil })
		}
	}
	_ = g.Wait()
	for _, c := range calls {
		if c.ready && c.tool.Kind == KindWrite {
			r.execTool(ctx, s, c)
		}
	}

	blocks := make([]llm.Block, 0, len(calls)+1)
	for _, c := range calls {
		blocks = append(blocks, llm.ToolResultBlock(llm.ToolResult{ToolUseID: c.use.ID, Content: c.content, IsError: c.isError}))
	}
	if len(notes) > 0 {
		blocks = append(blocks, llm.TextBlock(strings.Join(notes, "\n")))
	}
	return llm.UserBlocks(blocks...), stop
}

func (c *toolCall) fail(status, msg string) {
	c.status = status
	c.isError = true
	c.err = msg
	b, _ := json.Marshal(map[string]string{"error": msg})
	c.content = string(b)
}

func validateInput(t Tool, input json.RawMessage) error {
	raw := input
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	if len(t.InputSchema) == 0 {
		if !json.Valid(raw) {
			return errors.New("input is not valid JSON")
		}
		return nil
	}
	return llm.ValidateJSON(t.InputSchema, raw)
}

// execTool runs one validated call with its timeout and applies approval, undo and display handling.
func (r *runner) execTool(ctx context.Context, s *runState, c *toolCall) {
	s.emit(EvToolStarted, map[string]any{"tool_use_id": c.use.ID, "name": c.use.Name, "label": c.tool.Label})
	timeout := c.tool.Timeout
	if timeout <= 0 {
		timeout = defaultToolTimeout
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	env := ToolEnv{UserID: s.in.UserID, Locale: s.locale, RunID: s.runID, ConversationID: s.in.ConversationID, DB: r.deps.DB, Logger: r.log.With("tool", c.use.Name, "run_id", s.runID)}
	input := c.use.Input
	if len(input) == 0 {
		input = json.RawMessage("{}")
	}

	start := time.Now()
	res, err := callHandler(tctx, c.tool.Handler, env, input)
	latency := time.Since(start)

	var display *Display
	switch {
	case err != nil:
		switch {
		case errors.Is(err, ErrInvalidInput):
			c.fail(ToolInvalidInput, err.Error())
		case errors.Is(tctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil:
			c.fail(ToolTimeout, fmt.Sprintf("The tool timed out after %s.", timeout))
		default:
			c.fail(ToolError, "Tool failed: "+err.Error())
		}
	default:
		display = r.applyResult(ctx, s, c, res)
	}
	r.finishCall(ctx, s, c, display, latency)
}

// applyResult turns a successful handler result into tool_result content, pending actions, undo
// entries and UI displays. It returns the display attached to tool_finished, if any.
func (r *runner) applyResult(ctx context.Context, s *runState, c *toolCall, res ToolResult) *Display {
	c.status = ToolOK
	content := res.Content
	extra := map[string]any{}
	var finished *Display

	if res.Action != nil && c.tool.Approval == ApprovalConfirm {
		payload, err := json.Marshal(res.Action.Payload)
		if err != nil {
			c.fail(ToolError, "Could not encode the proposed change: "+err.Error())
			return nil
		}
		runID := s.runID
		id, err := r.store.CreatePendingAction(context.WithoutCancel(ctx), PendingAction{
			UserID: s.in.UserID, ConversationID: s.in.ConversationID, RunID: &runID,
			Kind: res.Action.Kind, Summary: res.Action.Summary, Payload: payload,
		})
		if err != nil {
			c.fail(ToolError, "Could not save the proposed change: "+err.Error())
			return nil
		}
		data := map[string]any{"action_id": id, "kind": res.Action.Kind, "summary": res.Action.Summary, "payload": json.RawMessage(payload)}
		d := Display{Kind: "action", ToolName: c.use.Name, ToolUseID: c.use.ID, Data: data}
		s.addDisplay(d)
		s.emit(EvActionProposed, data)
		finished = &d
		c.status = ToolPendingApproval
		extra["status"] = "pending_approval"
		extra["action_id"] = id
		extra["note"] = "The change was shown to the user as an approval card. Nothing has changed yet: tell the user it will be applied only after they approve it."
	}

	if res.Undo != nil {
		payload, _ := json.Marshal(map[string]any{"tool": c.use.Name, "tool_use_id": c.use.ID, "run_id": s.runID})
		undoID, err := r.store.CreateUndo(context.WithoutCancel(ctx), UndoEntry{UserID: s.in.UserID, Kind: res.Undo.Kind, TargetID: res.Undo.TargetID, Payload: payload})
		if err != nil {
			r.log.Warn("agent: create undo entry", "run_id", s.runID, "err", err)
		} else {
			d := Display{Kind: "undo", ToolName: c.use.Name, ToolUseID: c.use.ID, Data: map[string]any{"undo_id": undoID, "kind": res.Undo.Kind, "target_id": res.Undo.TargetID}}
			s.addDisplay(d)
			if finished == nil {
				finished = &d
			}
			extra["undo_available"] = true
		}
	}

	if res.Display != nil {
		kind, data := cardOf(res.Display, c.use.Name)
		card := map[string]any{"kind": kind, "data": data}
		d := Display{Kind: "card", ToolName: c.use.Name, ToolUseID: c.use.ID, Data: card}
		s.addDisplay(d)
		s.emit(EvCard, card)
		if finished == nil {
			finished = &d
		}
	}

	if len(extra) > 0 {
		if content != nil {
			extra["result"] = content
		}
		content = extra
	}
	if content == nil {
		content = map[string]any{"ok": true}
	}
	b, err := json.Marshal(content)
	if err != nil {
		c.fail(ToolError, "Could not encode the tool result: "+err.Error())
		return finished
	}
	if len(b) > toolResultMaxBytes {
		b, _ = json.Marshal(map[string]any{"truncated": true, "partial": truncate(string(b), toolResultMaxBytes-200)})
	}
	c.content = string(b)
	return finished
}

// finishCall records the tool_call display, the tool_finished event, metrics and the trace step.
func (r *runner) finishCall(ctx context.Context, s *runState, c *toolCall, display *Display, latency time.Duration) {
	s.addDisplay(Display{Kind: "tool_call", ToolName: c.use.Name, ToolUseID: c.use.ID, Data: map[string]any{"label": c.tool.Label, "status": c.status}})
	ev := map[string]any{"tool_use_id": c.use.ID, "name": c.use.Name, "status": c.status}
	if display != nil {
		ev["display"] = display
	}
	s.emit(EvToolFinished, ev)
	metrics.AgentToolCalls.WithLabelValues(c.use.Name, c.status).Inc()
	if c.ready {
		metrics.AgentToolDuration.WithLabelValues(c.use.Name).Observe(latency.Seconds())
	}
	input := c.use.Input
	if !json.Valid(input) {
		input, _ = json.Marshal(string(input))
	}
	r.addStep(ctx, StepRecord{
		RunID: s.runID, UserID: s.in.UserID, Index: s.nextStep(), Kind: "tool", Name: c.use.Name,
		Input: truncateJSON(input, traceMaxBytes), Output: truncateJSON([]byte(c.content), traceMaxBytes),
		Status: c.status, LatencyMS: int(latency.Milliseconds()), Error: c.err,
	})
}

// callHandler invokes a handler, converting panics into errors. The handler runs in its own goroutine so a
// handler that ignores ctx cannot stall the run past its timeout (its late result is discarded).
func callHandler(ctx context.Context, h HandlerFunc, env ToolEnv, input json.RawMessage) (ToolResult, error) {
	if h == nil {
		return ToolResult{}, errors.New("tool has no handler")
	}
	type outcome struct {
		res ToolResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				env.Logger.Error("agent: tool panicked", "panic", p, "stack", string(debug.Stack()))
				done <- outcome{err: errors.New("internal error")}
			}
		}()
		res, err := h(ctx, env, input)
		done <- outcome{res, err}
	}()
	select {
	case o := <-done:
		return o.res, o.err
	case <-ctx.Done():
		return ToolResult{}, ctx.Err()
	}
}

// cardOf extracts a card kind and data from a ToolResult.Display value.
func cardOf(display any, toolName string) (string, any) {
	switch v := display.(type) {
	case Card:
		return v.Kind, v.Data
	case *Card:
		return v.Kind, v.Data
	case map[string]any:
		if k, ok := v["kind"].(string); ok && k != "" {
			if d, ok := v["data"]; ok {
				return k, d
			}
		}
	}
	return toolName, display
}

// canonicalJSON normalizes JSON (sorted keys, no whitespace) for loop detection.
func canonicalJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(raw)
	}
	return string(b)
}
