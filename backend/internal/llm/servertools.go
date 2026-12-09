package llm

import (
	"encoding/json"

	"github.com/prometheus/client_golang/prometheus"

	"looksmax/internal/metrics"
)

// ServerToolWebSearch is the ServerTool.Type for provider-side web search.
const ServerToolWebSearch = "web_search"

// WebSearchCostUSD is the price of one server-side web search ($10 per 1,000 searches).
const WebSearchCostUSD = 0.01

// ServerTool requests a provider-executed tool. Only Anthropic supports them today; other adapters ignore them.
type ServerTool struct {
	Type           string    `json:"type"` // ServerToolWebSearch
	MaxUses        int       `json:"max_uses,omitempty"`
	AllowedDomains []string  `json:"allowed_domains,omitempty"`
	BlockedDomains []string  `json:"blocked_domains,omitempty"`
	UserLocation   *Location `json:"user_location,omitempty"`
}

// Location localizes web search results (approximate user location).
type Location struct {
	City     string `json:"city,omitempty"`
	Region   string `json:"region,omitempty"`
	Country  string `json:"country,omitempty"` // ISO 3166-1 alpha-2, e.g. "ID"
	Timezone string `json:"timezone,omitempty"`
}

// Citation is a source cited by a text block.
type Citation struct {
	Type      string `json:"type"` // e.g. web_search_result_location
	URL       string `json:"url,omitempty"`
	Title     string `json:"title,omitempty"`
	CitedText string `json:"cited_text,omitempty"`
	// Raw is the provider's exact citation JSON (Anthropic), replayed unchanged on later turns.
	Raw json.RawMessage `json:"raw,omitempty"`
}

// WebResult is one web search hit.
type WebResult struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// ServerToolEvent describes a server tool call or result in a stream.
type ServerToolEvent struct {
	ID        string          `json:"id"` // tool use id
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input,omitempty"`
	Results   []WebResult     `json:"results,omitempty"`
	ErrorCode string          `json:"error_code,omitempty"`
}

// LLMWebSearches counts server-side web searches (looksmax_llm_web_searches_total).
var LLMWebSearches = prometheus.NewCounterVec(prometheus.CounterOpts{
	Namespace: "looksmax", Name: "llm_web_searches_total", Help: "Server-side web searches by model and task.",
}, []string{"model", "task"})

func init() { metrics.Registry.MustRegister(LLMWebSearches) }

// ServerBlock is the parsed view of an opaque server-tool block (server_tool_use or web_search_tool_result).
type ServerBlock struct {
	Type      string // server_tool_use | web_search_tool_result | other provider block types
	ID        string // server_tool_use id, or tool_use_id for results
	Name      string
	Input     json.RawMessage
	Results   []WebResult
	ErrorCode string
}

// ParseServerBlock inspects an opaque provider block. ok is false for blocks that are not server-tool blocks.
func ParseServerBlock(o *Opaque) (ServerBlock, bool) {
	if o == nil || len(o.Raw) == 0 {
		return ServerBlock{}, false
	}
	var head struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
		Content   json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(o.Raw, &head); err != nil {
		return ServerBlock{}, false
	}
	switch head.Type {
	case "server_tool_use":
		return ServerBlock{Type: head.Type, ID: head.ID, Name: head.Name, Input: head.Input}, true
	case "web_search_tool_result":
		b := ServerBlock{Type: head.Type, ID: head.ToolUseID, Name: ServerToolWebSearch}
		b.Results, b.ErrorCode = parseWebSearchContent(head.Content)
		return b, true
	}
	return ServerBlock{}, false
}

// parseWebSearchContent reads web_search_tool_result content: an array of results or an error object.
func parseWebSearchContent(raw json.RawMessage) ([]WebResult, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	if raw[0] == '[' {
		var items []struct {
			Type  string `json:"type"`
			Title string `json:"title"`
			URL   string `json:"url"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, "invalid_result"
		}
		out := make([]WebResult, 0, len(items))
		for _, it := range items {
			if it.URL != "" {
				out = append(out, WebResult{Title: it.Title, URL: it.URL})
			}
		}
		return out, ""
	}
	var e struct {
		Type      string `json:"type"`
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(raw, &e); err != nil || e.ErrorCode == "" {
		return nil, "unknown_error"
	}
	return nil, e.ErrorCode
}

// WebSearchErrorResult returns an Anthropic web_search_tool_result error block for a server tool use that
// never got a result (e.g. the run was cancelled mid-search), so stored history stays replayable.
func WebSearchErrorResult(toolUseID string) Block {
	raw, _ := json.Marshal(map[string]any{
		"type": "web_search_tool_result", "tool_use_id": toolUseID,
		"content": map[string]any{"type": "web_search_tool_result_error", "error_code": "unavailable"},
	})
	return Block{Type: BlockOpaque, Opaque: &Opaque{Provider: ProviderAnthropic, Raw: raw}}
}
