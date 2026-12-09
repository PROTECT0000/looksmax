package agent

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// WebSearchLabel is the UI label of the provider-side web search tool.
const WebSearchLabel = "Searching the web"

func hasWebSearch(tools []llm.ServerTool) bool {
	for _, t := range tools {
		if t.Type == llm.ServerToolWebSearch {
			return true
		}
	}
	return false
}

// serverToolStarted surfaces a provider-side web search as a tool chip (tool_started).
func (r *runner) serverToolStarted(ctx context.Context, s *runState, ev *llm.ServerToolEvent) {
	if ev == nil || ev.Name != llm.ServerToolWebSearch {
		return
	}
	var in struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal(ev.Input, &in)
	s.mu.Lock()
	s.searchQueries[ev.ID] = in.Query
	s.mu.Unlock()
	s.emit(EvToolStarted, map[string]any{"tool_use_id": ev.ID, "name": llm.ServerToolWebSearch, "label": WebSearchLabel})
}

// serverToolFinished emits tool_finished with a web_search display ({query, results:[{title,url}]}).
// Search errors arrive as results with an error code; they are reported with status "error" and the
// model handles them itself.
func (r *runner) serverToolFinished(ctx context.Context, s *runState, ev *llm.ServerToolEvent) {
	if ev == nil || ev.Name != llm.ServerToolWebSearch {
		return
	}
	s.mu.Lock()
	query := s.searchQueries[ev.ID]
	s.mu.Unlock()
	status := ToolOK
	results := ev.Results
	if results == nil {
		results = []llm.WebResult{}
	}
	data := map[string]any{"query": query, "results": results}
	if ev.ErrorCode != "" {
		status = ToolError
		data["error_code"] = ev.ErrorCode
	}
	d := Display{Kind: "web_search", ToolName: llm.ServerToolWebSearch, ToolUseID: ev.ID, Data: data}
	s.addDisplay(Display{Kind: "tool_call", ToolName: llm.ServerToolWebSearch, ToolUseID: ev.ID, Data: map[string]any{"label": WebSearchLabel, "status": status}})
	s.addDisplay(d)
	s.emit(EvToolFinished, map[string]any{"tool_use_id": ev.ID, "name": llm.ServerToolWebSearch, "status": status, "display": d})
	metrics.AgentToolCalls.WithLabelValues(llm.ServerToolWebSearch, status).Inc()
	r.addStep(ctx, StepRecord{
		RunID: s.runID, UserID: s.in.UserID, Index: s.nextStep(), Kind: "tool", Name: llm.ServerToolWebSearch,
		Input: traceJSON(map[string]any{"query": query}), Output: traceJSON(data), Status: status, Error: ev.ErrorCode,
	})
}

// sealServerToolUses gives every unanswered web search in the final assistant message an error result,
// so stored history stays replayable when a run ends on a paused turn (cancel, limit). The result goes in
// a following assistant message, which providers merge into the same turn.
func (s *runState) sealServerToolUses() {
	if len(s.newMsgs) == 0 {
		return
	}
	last := s.newMsgs[len(s.newMsgs)-1]
	if last.Role != llm.RoleAssistant {
		return
	}
	pending := map[string]bool{}
	var order []string
	for _, b := range last.Blocks {
		if b.Type != llm.BlockOpaque {
			continue
		}
		sb, ok := llm.ParseServerBlock(b.Opaque)
		if !ok {
			continue
		}
		switch {
		case sb.Type == "server_tool_use" && sb.Name == llm.ServerToolWebSearch:
			pending[sb.ID] = true
			order = append(order, sb.ID)
		case sb.Type == "web_search_tool_result":
			delete(pending, sb.ID)
		}
	}
	var blocks []llm.Block
	for _, id := range order {
		if pending[id] {
			blocks = append(blocks, llm.WebSearchErrorResult(id))
		}
	}
	if len(blocks) > 0 {
		s.append(llm.Message{Role: llm.RoleAssistant, Blocks: blocks})
	}
}

// sourcesDisplay collects the URLs cited by this run's assistant messages (deduplicated, in order) as a
// Display{Kind: "sources", Data: [{title, url}]}.
func sourcesDisplay(msgs []llm.Message) *Display {
	seen := map[string]bool{}
	var out []llm.WebResult
	for _, m := range msgs {
		if m.Role != llm.RoleAssistant {
			continue
		}
		for _, b := range m.Blocks {
			for _, c := range b.Citations {
				if c.URL == "" || seen[c.URL] {
					continue
				}
				seen[c.URL] = true
				out = append(out, llm.WebResult{Title: c.Title, URL: c.URL})
			}
		}
	}
	if len(out) > 0 {
		return &Display{Kind: "sources", Data: out}
	}
	// No structured citations (e.g. dynamic filtering answers through code execution): fall back to the
	// top results of each search, labelled as search results rather than cited sources.
	if top := topSearchResults(msgs, 2, 8); len(top) > 0 {
		return &Display{Kind: "search_results", Data: top}
	}
	return nil
}

// topSearchResults takes up to perSearch results from each web search of the run (one per host), at most max in total.
func topSearchResults(msgs []llm.Message, perSearch, max int) []llm.WebResult {
	seenURL := map[string]bool{}
	seenHost := map[string]bool{}
	var out []llm.WebResult
	for _, m := range msgs {
		if m.Role != llm.RoleAssistant {
			continue
		}
		for _, b := range m.Blocks {
			if b.Type != llm.BlockOpaque {
				continue
			}
			sb, ok := llm.ParseServerBlock(b.Opaque)
			if !ok || sb.Type != "web_search_tool_result" {
				continue
			}
			taken := 0
			for _, r := range sb.Results {
				if taken >= perSearch || len(out) >= max {
					break
				}
				host := r.URL
				if u, err := url.Parse(r.URL); err == nil {
					host = strings.TrimPrefix(u.Hostname(), "www.")
				}
				if r.URL == "" || seenURL[r.URL] || seenHost[host] {
					continue
				}
				seenURL[r.URL], seenHost[host] = true, true
				out = append(out, r)
				taken++
			}
		}
	}
	return out
}
