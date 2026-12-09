package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"looksmax/internal/config"
)

// Provider names reported by Client.Provider().
const (
	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
)

// Structured output modes (LLM_STRUCTURED_MODE).
const (
	// StructuredNative uses the provider's constrained decoding (Anthropic output_config.format,
	// OpenAI response_format json_schema).
	StructuredNative = "native"
	// StructuredPrompt appends the schema to the system prompt and asks for JSON only; for providers
	// without native structured output.
	StructuredPrompt = "prompt"
)

// ErrCircuitOpen is returned by the instrumented client while a provider's circuit breaker is open.
var ErrCircuitOpen = errors.New("llm: provider temporarily unavailable (circuit open)")

// defaultMaxTokens is used when Request.MaxTokens is 0.
const defaultMaxTokens = 8192

// maxSDKRetries is the single retry layer for chat calls: both official SDKs retry 429, 408/409, 5xx and
// connection errors with exponential backoff (honouring Retry-After). The instrumented client does not retry.
const maxSDKRetries = 2

// New builds the chat client for cfg.Provider. Wrap it with Instrument for quotas, metrics and usage rows.
func New(cfg config.LLMConfig) (Client, error) {
	if cfg.StructuredMode == "" {
		cfg.StructuredMode = StructuredNative
	}
	if cfg.StructuredMode != StructuredNative && cfg.StructuredMode != StructuredPrompt {
		return nil, fmt.Errorf("llm: LLM_STRUCTURED_MODE must be native or prompt, got %q", cfg.StructuredMode)
	}
	switch cfg.Provider {
	case ProviderAnthropic, "":
		return newAnthropic(cfg)
	case ProviderOpenAI:
		return newOpenAI(cfg)
	default:
		return nil, fmt.Errorf("llm: unknown provider %q", cfg.Provider)
	}
}

// modelFor resolves the model for a request: explicit Request.Model wins, then per-task overrides.
func modelFor(cfg config.LLMConfig, req Request) string {
	if req.Model != "" {
		return req.Model
	}
	return cfg.ModelFor(req.Task)
}

func maxTokensFor(req Request) int64 {
	if req.MaxTokens > 0 {
		return int64(req.MaxTokens)
	}
	return defaultMaxTokens
}

// promptModeSystem appends structured-output instructions to a system prompt ("prompt" mode).
func promptModeSystem(system string, s *Schema) string {
	if s == nil {
		return system
	}
	var sb strings.Builder
	sb.WriteString(strings.TrimSpace(system))
	if sb.Len() > 0 {
		sb.WriteString("\n\n")
	}
	sb.WriteString("Output format: your final answer must be a single JSON object that validates against the JSON Schema below")
	if s.Name != "" {
		sb.WriteString(" (\"" + s.Name + "\")")
	}
	sb.WriteString(". Reply with the JSON only: no prose before or after it and no Markdown code fences.\n<json_schema>\n")
	sb.Write(compactJSON(s.Schema))
	sb.WriteString("\n</json_schema>")
	return sb.String()
}

func compactJSON(raw json.RawMessage) []byte {
	var buf strings.Builder
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	buf.Write(b)
	return []byte(buf.String())
}

// StripCodeFences removes a surrounding Markdown code fence (```json ... ```) and any prose around a
// single top-level JSON object or array.
func StripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:] // drop the language tag line
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	if json.Valid([]byte(s)) {
		return s
	}
	// Fall back to the outermost {...} or [...] span.
	start := strings.IndexAny(s, "{[")
	if start < 0 {
		return s
	}
	closer := byte('}')
	if s[start] == '[' {
		closer = ']'
	}
	end := strings.LastIndexByte(s, closer)
	if end > start && json.Valid([]byte(s[start:end+1])) {
		return s[start : end+1]
	}
	return s
}

// isOfficialAnthropic reports whether baseURL points at the first-party Claude API.
func isOfficialAnthropic(baseURL string) bool {
	if baseURL == "" {
		return true
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), "api.anthropic.com")
}

// EstimateCostUSD estimates the cost of a call from per-million-token prices. Cache reads are billed at
// 10% and cache writes at 125% of the input price (Anthropic pricing; a fair approximation elsewhere).
// Server-side web searches add WebSearchCostUSD each.
func EstimateCostUSD(u Usage, inputPerMTok, outputPerMTok float64) float64 {
	in := float64(u.InputTokens) + 0.1*float64(u.CacheReadTokens) + 1.25*float64(u.CacheWriteTokens)
	return (in*inputPerMTok+float64(u.OutputTokens)*outputPerMTok)/1e6 + float64(u.WebSearchRequests)*WebSearchCostUSD
}

// splitDataURL is a tiny helper shared by tests: it returns the media type and base64 payload of a data URL.
func splitDataURL(s string) (mediaType, b64 string, ok bool) {
	rest, found := strings.CutPrefix(s, "data:")
	if !found {
		return "", "", false
	}
	meta, data, found := strings.Cut(rest, ",")
	if !found {
		return "", "", false
	}
	mt, isB64 := strings.CutSuffix(meta, ";base64")
	if !isB64 {
		return "", "", false
	}
	return mt, data, true
}
