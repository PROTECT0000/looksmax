package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"looksmax/internal/config"
)

// anthropicClient is the Claude Messages API adapter (also works with Anthropic-compatible base URLs).
//
// Rules for current Claude models (default claude-opus-5-5):
//   - no temperature/top_p/top_k and no `thinking` field (adaptive thinking is the default);
//     depth is controlled with output_config.effort;
//   - tool_choice is never forced (auto);
//   - non-text, non-tool blocks (thinking, redacted_thinking, server tool blocks...) are kept as BlockOpaque
//     with their exact JSON and replayed unchanged on later turns (history is append-only);
//   - server-side refusal fallbacks ("fallbacks": "default" on the beta endpoint) only on the official API.
type anthropicClient struct {
	cfg          config.LLMConfig
	client       anthropic.Client
	fallbacks    bool
	dropMismatch bool
	official     bool // talking to api.anthropic.com (fast mode is offered there)
}

const opaqueAnthropic = ProviderAnthropic

func newAnthropic(cfg config.LLMConfig) (Client, error) {
	opts := []option.RequestOption{option.WithMaxRetries(maxSDKRetries)}
	if cfg.APIKey != "" {
		opts = append(opts, option.WithAPIKey(cfg.APIKey))
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	if cfg.RequestTimeout > 0 {
		opts = append(opts, option.WithRequestTimeout(cfg.RequestTimeout))
	}
	return &anthropicClient{
		cfg:       cfg,
		client:    anthropic.NewClient(opts...),
		fallbacks: cfg.AnthropicFallback && isOfficialAnthropic(cfg.BaseURL),
		// Preserved thinking: blocks are bound to the system prompt + tools they were produced with. The coach's
		// system prompt legitimately changes between turns (Instant/Standard, safety mode, prompt versions), so
		// ask the API to drop mismatched thinking blocks instead of failing the request with a 400.
		dropMismatch: isOfficialAnthropic(cfg.BaseURL),
		official:     isOfficialAnthropic(cfg.BaseURL),
	}, nil
}

func (a *anthropicClient) Provider() string { return ProviderAnthropic }

// callOpts switches to the beta messages endpoint with server-side fallbacks when enabled.
// The beta endpoint is POST /v1/messages?beta=true with the beta header; the response shape is the same.
func (a *anthropicClient) callOpts(model string, speed anthropic.MessageNewParamsSpeed) []option.RequestOption {
	var opts []option.RequestOption
	if speed == anthropic.MessageNewParamsSpeedFast {
		// No SDK retries at fast speed: a 429 or 5xx falls back to standard speed right away (see fastFallback).
		opts = append(opts, option.WithMaxRetries(0))
	}
	var betas []string
	if a.fallbacks {
		betas = append(betas, string(anthropic.AnthropicBetaServerSideFallback2026_07_01))
		opts = append(opts,
			option.WithQuery("beta", "true"),
			option.WithJSONSet("fallbacks", anthropic.BetaFallbacksParamOfDefault()),
		)
	}
	if a.dropMismatch && supportsBlockBinding(model) {
		betas = append(betas, thinkingBindingBeta)
		opts = append(opts, option.WithJSONSet("thinking", map[string]any{
			"type":          "adaptive",
			"block_binding": map[string]any{"prefix_mismatch_behavior": "drop_block"},
		}))
	}
	if len(betas) > 0 {
		opts = append(opts, option.WithHeader("anthropic-beta", strings.Join(betas, ",")))
	}
	return opts
}

const thinkingBindingBeta = "thinking-binding-controls-2026-08-01"

// supportsBlockBinding reports whether a model accepts thinking {type: adaptive, block_binding: ...}:
// the Claude 5 generation (Opus/Sonnet/Haiku 5.x, Fable, Mythos) and Opus 4.7/4.8.
func supportsBlockBinding(model string) bool {
	m := strings.ToLower(model)
	for _, p := range []string{"claude-opus-5", "claude-sonnet-5", "claude-haiku-5", "claude-fable", "claude-mythos", "claude-opus-4-7", "claude-opus-4-8"} {
		if strings.HasPrefix(m, p) {
			return true
		}
	}
	return false
}

func (a *anthropicClient) Generate(ctx context.Context, req Request) (*Response, error) {
	req = applyTuning(ctx, req)
	params, err := a.buildParams(req)
	if err != nil {
		return nil, err
	}
	msg, err := a.client.Messages.New(ctx, params, a.callOpts(string(params.Model), params.Speed)...)
	if err != nil && params.Speed == anthropic.MessageNewParamsSpeedFast && fastFallback(ctx, err) {
		// Fast mode has its own rate limit and capacity: fall back to standard speed instead of waiting.
		params.Speed = ""
		msg, err = a.client.Messages.New(ctx, params, a.callOpts(string(params.Model), params.Speed)...)
	}
	if err != nil {
		return nil, err
	}
	return a.toResponse(msg, string(params.Model))
}

// supportsFast reports whether a model accepts speed "fast" on the Claude API without a beta flag.
func supportsFast(model string) bool {
	return strings.HasPrefix(strings.ToLower(model), "claude-opus-5-5")
}

// fastFallback reports whether a failed fast-speed call should be retried at standard speed: rate limits,
// server errors and connection failures, but not client errors that would fail again or a cancelled context.
func fastFallback(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		return ae.StatusCode == http.StatusTooManyRequests || ae.StatusCode >= 500
	}
	return true
}

func (a *anthropicClient) Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (*Response, error) {
	req = applyTuning(ctx, req)
	params, err := a.buildParams(req)
	if err != nil {
		return nil, err
	}
	if onEvent == nil {
		onEvent = func(StreamEvent) {}
	}
	resp, err := a.streamOnce(ctx, params, onEvent)
	if err != nil && params.Speed == anthropic.MessageNewParamsSpeedFast && fastFallback(ctx, err) {
		// These errors arrive before any event, so retrying at standard speed cannot duplicate output.
		params.Speed = ""
		resp, err = a.streamOnce(ctx, params, onEvent)
	}
	return resp, err
}

func (a *anthropicClient) streamOnce(ctx context.Context, params anthropic.MessageNewParams, onEvent func(StreamEvent)) (*Response, error) {
	stream := a.client.Messages.NewStreaming(ctx, params, a.callOpts(string(params.Model), params.Speed)...)
	defer stream.Close()

	var msg anthropic.Message
	partial := map[int64]*strings.Builder{} // tool_use index -> accumulated input JSON
	toolMeta := map[int64]ToolUse{}
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return nil, fmt.Errorf("anthropic stream: %w", err)
		}
		switch ev.Type {
		case "content_block_start":
			if ev.ContentBlock.Type == "tool_use" {
				tu := ToolUse{ID: ev.ContentBlock.ID, Name: ev.ContentBlock.Name}
				toolMeta[ev.Index] = tu
				partial[ev.Index] = &strings.Builder{}
				onEvent(StreamEvent{Type: EventToolUseStart, ToolUse: &ToolUse{ID: tu.ID, Name: tu.Name}})
			}
		case "content_block_delta":
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					onEvent(StreamEvent{Type: EventTextDelta, Text: ev.Delta.Text})
				}
			case "input_json_delta":
				if b, ok := partial[ev.Index]; ok {
					b.WriteString(ev.Delta.PartialJSON)
				}
			}
		case "content_block_stop":
			if int(ev.Index) < len(msg.Content) {
				emitServerToolEvent(msg.Content[ev.Index], onEvent)
			}
			b, ok := partial[ev.Index]
			if !ok {
				continue
			}
			raw := strings.TrimSpace(b.String())
			if raw == "" {
				raw = "{}"
			}
			if !json.Valid([]byte(raw)) {
				return nil, fmt.Errorf("anthropic stream: tool %q input is not valid JSON", toolMeta[ev.Index].Name)
			}
			tu := toolMeta[ev.Index]
			tu.Input = json.RawMessage(raw)
			delete(partial, ev.Index)
			onEvent(StreamEvent{Type: EventToolUseStop, ToolUse: &tu})
		}
	}
	if err := stream.Err(); err != nil {
		return nil, err
	}
	return a.toResponse(&msg, string(params.Model))
}

// ---- request mapping ----

func (a *anthropicClient) buildParams(req Request) (anthropic.MessageNewParams, error) {
	p := anthropic.MessageNewParams{
		Model:     anthropic.Model(modelFor(a.cfg, req)),
		MaxTokens: maxTokensFor(req),
	}
	system := req.System
	if req.ResponseSchema != nil {
		if a.cfg.StructuredMode == StructuredPrompt {
			system = promptModeSystem(system, req.ResponseSchema)
		} else {
			var schema map[string]any
			if err := json.Unmarshal(req.ResponseSchema.Schema, &schema); err != nil {
				return p, fmt.Errorf("anthropic: response schema: %w", err)
			}
			p.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: schema}
		}
	}
	if req.Effort != "" {
		p.OutputConfig.Effort = anthropic.OutputConfigEffort(req.Effort)
	}
	if req.Fast && a.official && supportsFast(string(p.Model)) {
		p.Speed = anthropic.MessageNewParamsSpeedFast
	}
	if system != "" {
		blk := anthropic.TextBlockParam{Text: system}
		if req.CacheSystem {
			blk.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		p.System = []anthropic.TextBlockParam{blk}
	}
	// Server tools first, then client tools; the cache breakpoint goes on the very last tool so the whole
	// tool list (and the system prompt after it) is one cached prefix.
	for _, st := range req.ServerTools {
		if st.Type != ServerToolWebSearch {
			continue
		}
		ws := anthropic.WebSearchTool20260318Param{AllowedDomains: st.AllowedDomains, BlockedDomains: st.BlockedDomains}
		if st.MaxUses > 0 {
			ws.MaxUses = anthropic.Int(int64(st.MaxUses))
		}
		if loc := st.UserLocation; loc != nil {
			if loc.City != "" {
				ws.UserLocation.City = anthropic.String(loc.City)
			}
			if loc.Region != "" {
				ws.UserLocation.Region = anthropic.String(loc.Region)
			}
			if loc.Country != "" {
				ws.UserLocation.Country = anthropic.String(loc.Country)
			}
			if loc.Timezone != "" {
				ws.UserLocation.Timezone = anthropic.String(loc.Timezone)
			}
		}
		if req.CacheSystem && len(req.Tools) == 0 {
			ws.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfWebSearchTool20260318: &ws})
	}
	for i, t := range req.Tools {
		tp := anthropic.ToolParam{
			Name:        t.Name,
			InputSchema: param.Override[anthropic.ToolInputSchemaParam](schemaOrEmpty(t.InputSchema)),
		}
		if t.Description != "" {
			tp.Description = anthropic.String(t.Description)
		}
		if req.CacheSystem && i == len(req.Tools)-1 {
			tp.CacheControl = anthropic.NewCacheControlEphemeralParam()
		}
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	if req.Container != "" {
		p.Container = anthropic.MessageCreateParamsContainerUnion{OfString: anthropic.String(req.Container)}
	}
	for _, m := range req.Messages {
		blocks, err := toAnthropicBlocks(m)
		if err != nil {
			return p, err
		}
		if len(blocks) == 0 {
			continue
		}
		switch m.Role {
		case RoleAssistant:
			p.Messages = append(p.Messages, anthropic.NewAssistantMessage(blocks...))
		default:
			p.Messages = append(p.Messages, anthropic.NewUserMessage(blocks...))
		}
	}
	return p, nil
}

func schemaOrEmpty(s json.RawMessage) json.RawMessage {
	if len(s) == 0 {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return s
}

func toAnthropicBlocks(m Message) ([]anthropic.ContentBlockParamUnion, error) {
	out := make([]anthropic.ContentBlockParamUnion, 0, len(m.Blocks))
	for _, b := range m.Blocks {
		switch b.Type {
		case BlockText:
			if strings.TrimSpace(b.Text) == "" {
				continue // the API rejects empty text blocks
			}
			tb := anthropic.TextBlockParam{Text: b.Text}
			for _, c := range b.Citations {
				if len(c.Raw) > 0 { // replay the provider's citation (incl. encrypted index) unchanged
					tb.Citations = append(tb.Citations, param.Override[anthropic.TextCitationParamUnion](c.Raw))
				}
			}
			out = append(out, anthropic.ContentBlockParamUnion{OfText: &tb})
		case BlockImage:
			if b.Image == nil || len(b.Image.Data) == 0 {
				return nil, fmt.Errorf("anthropic: image block without data (storage key %q not loaded)", imageKey(b.Image))
			}
			out = append(out, anthropic.NewImageBlockBase64(b.Image.MediaType, base64.StdEncoding.EncodeToString(b.Image.Data)))
		case BlockToolUse:
			if b.ToolUse == nil {
				continue
			}
			input := b.ToolUse.Input
			if len(input) == 0 {
				input = json.RawMessage("{}")
			}
			out = append(out, anthropic.NewToolUseBlock(b.ToolUse.ID, input, b.ToolUse.Name))
		case BlockToolResult:
			if b.ToolResult == nil {
				continue
			}
			content := b.ToolResult.Content
			if content == "" {
				content = "{}"
			}
			out = append(out, anthropic.NewToolResultBlock(b.ToolResult.ToolUseID, content, b.ToolResult.IsError))
		case BlockOpaque:
			// Replay provider blocks (e.g. thinking + signature) exactly as received.
			if b.Opaque == nil || b.Opaque.Provider != opaqueAnthropic || len(b.Opaque.Raw) == 0 {
				continue
			}
			out = append(out, param.Override[anthropic.ContentBlockParamUnion](b.Opaque.Raw))
		}
	}
	return out, nil
}

func imageKey(img *Image) string {
	if img == nil {
		return ""
	}
	return img.StorageKey
}

// ---- response mapping ----

func (a *anthropicClient) toResponse(msg *anthropic.Message, requestedModel string) (*Response, error) {
	out := &Response{
		Message:  Message{Role: RoleAssistant},
		Provider: ProviderAnthropic,
		Model:    string(msg.Model),
		Usage: Usage{
			InputTokens:       int(msg.Usage.InputTokens),
			OutputTokens:      int(msg.Usage.OutputTokens),
			CacheReadTokens:   int(msg.Usage.CacheReadInputTokens),
			CacheWriteTokens:  int(msg.Usage.CacheCreationInputTokens),
			WebSearchRequests: int(msg.Usage.ServerToolUse.WebSearchRequests),
		},
		Container: msg.Container.ID,
	}
	if out.Model == "" {
		out.Model = requestedModel
	}
	for _, c := range msg.Content {
		switch c.Type {
		case "text":
			blk := TextBlock(c.Text)
			for _, cit := range c.Citations {
				blk.Citations = append(blk.Citations, Citation{
					Type: cit.Type, URL: cit.URL, Title: cit.Title, CitedText: cit.CitedText,
					Raw: json.RawMessage(cit.RawJSON()),
				})
			}
			out.Message.Blocks = append(out.Message.Blocks, blk)
		case "tool_use":
			input := json.RawMessage(c.Input)
			if len(strings.TrimSpace(string(input))) == 0 {
				input = json.RawMessage("{}")
			}
			if !json.Valid(input) {
				return nil, fmt.Errorf("anthropic: tool %q input is not valid JSON", c.Name)
			}
			out.Message.Blocks = append(out.Message.Blocks, Block{Type: BlockToolUse, ToolUse: &ToolUse{ID: c.ID, Name: c.Name, Input: append(json.RawMessage(nil), input...)}})
		default:
			raw := c.RawJSON()
			if raw == "" {
				continue
			}
			out.Message.Blocks = append(out.Message.Blocks, Block{Type: BlockOpaque, Opaque: &Opaque{Provider: opaqueAnthropic, Raw: json.RawMessage(raw)}})
		}
	}
	switch msg.StopReason {
	case anthropic.StopReasonEndTurn, anthropic.StopReasonStopSequence:
		out.StopReason = StopEndTurn
	case anthropic.StopReasonToolUse:
		out.StopReason = StopToolUse
	case anthropic.StopReasonMaxTokens:
		out.StopReason = StopMaxTokens
	case anthropic.StopReasonRefusal:
		out.StopReason = StopRefusal
	case anthropic.StopReasonPauseTurn:
		out.StopReason = StopPauseTurn
	default:
		out.StopReason = StopOther
	}
	if out.StopReason == StopRefusal && strings.TrimSpace(out.Text()) == "" {
		return out, ErrRefusal
	}
	return out, nil
}

// emitServerToolEvent reports completed server_tool_use and web_search_tool_result blocks of a stream.
func emitServerToolEvent(c anthropic.ContentBlockUnion, onEvent func(StreamEvent)) {
	switch c.Type {
	case "server_tool_use", "web_search_tool_result":
	default:
		return
	}
	sb, ok := ParseServerBlock(&Opaque{Provider: opaqueAnthropic, Raw: json.RawMessage(c.RawJSON())})
	if !ok {
		return
	}
	ev := &ServerToolEvent{ID: sb.ID, Name: sb.Name, Input: sb.Input, Results: sb.Results, ErrorCode: sb.ErrorCode}
	if sb.Type == "server_tool_use" {
		onEvent(StreamEvent{Type: EventServerToolUse, ServerTool: ev})
	} else {
		onEvent(StreamEvent{Type: EventServerToolResult, ServerTool: ev})
	}
}
