package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/shared"

	"looksmax/internal/config"
)

// openAIClient is the OpenAI-compatible chat completions adapter (OpenAI, OpenRouter, vLLM, Groq, ...).
// Retries are delegated to the SDK (maxSDKRetries); see client.go.
type openAIClient struct {
	cfg    config.LLMConfig
	client openai.Client
}

func newOpenAI(cfg config.LLMConfig) (Client, error) {
	opts := []option.RequestOption{
		option.WithAPIKey(cfg.APIKey),
		option.WithMaxRetries(maxSDKRetries),
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
		// The SDK refuses to send credentials over plain HTTP; it allows it only for loopback endpoints
		// (local vLLM / llama.cpp servers, tests) when explicitly opted in.
		if strings.HasPrefix(strings.ToLower(cfg.BaseURL), "http://") {
			opts = append(opts, option.WithUnsafeAllowHTTP())
		}
	}
	if cfg.StructuredMode == "" {
		cfg.StructuredMode = StructuredNative
	}
	return &openAIClient{cfg: cfg, client: openai.NewClient(opts...)}, nil
}

func (c *openAIClient) Provider() string { return ProviderOpenAI }

func (c *openAIClient) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if c.cfg.RequestTimeout > 0 {
		return context.WithTimeout(ctx, c.cfg.RequestTimeout)
	}
	return context.WithCancel(ctx)
}

func (c *openAIClient) Generate(ctx context.Context, req Request) (*Response, error) {
	req = applyTuning(ctx, req)
	params, model, err := c.buildParams(req)
	if err != nil {
		return nil, err
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()
	res, err := c.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("openai: chat completion: %w", err)
	}
	if len(res.Choices) == 0 {
		return nil, errors.New("openai: response has no choices")
	}
	ch := res.Choices[0]
	calls := make([]oaiToolCall, 0, len(ch.Message.ToolCalls))
	for _, tc := range ch.Message.ToolCalls {
		calls = append(calls, oaiToolCall{id: tc.ID, name: tc.Function.Name, args: tc.Function.Arguments})
	}
	resModel := res.Model
	if resModel == "" {
		resModel = model
	}
	return oaiBuildResponse(ch.Message.Content, ch.Message.Refusal, calls, ch.FinishReason, oaiUsage(res.Usage), resModel)
}

func (c *openAIClient) Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (*Response, error) {
	req = applyTuning(ctx, req)
	params, model, err := c.buildParams(req)
	if err != nil {
		return nil, err
	}
	params.StreamOptions = openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)}
	if onEvent == nil {
		onEvent = func(StreamEvent) {}
	}
	ctx, cancel := c.withTimeout(ctx)
	defer cancel()

	stream := c.client.Chat.Completions.NewStreaming(ctx, params)
	defer stream.Close()

	var (
		text, refusal strings.Builder
		finish        string
		usage         Usage
		resModel      string
		calls         = map[int64]*oaiToolCall{}
	)
	for stream.Next() {
		chunk := stream.Current()
		if chunk.Model != "" {
			resModel = chunk.Model
		}
		if chunk.JSON.Usage.Valid() {
			usage = oaiUsage(chunk.Usage)
		}
		for _, choice := range chunk.Choices {
			if choice.Index != 0 {
				continue
			}
			d := choice.Delta
			if d.Content != "" {
				text.WriteString(d.Content)
				onEvent(StreamEvent{Type: EventTextDelta, Text: d.Content})
			}
			if d.Refusal != "" {
				refusal.WriteString(d.Refusal)
			}
			for _, tc := range d.ToolCalls {
				acc, ok := calls[tc.Index]
				if !ok {
					acc = &oaiToolCall{}
					calls[tc.Index] = acc
				}
				if tc.ID != "" {
					acc.id = tc.ID
				}
				if tc.Function.Name != "" {
					acc.name += tc.Function.Name
				}
				acc.args += tc.Function.Arguments
				if !acc.started && acc.id != "" && acc.name != "" {
					acc.started = true
					onEvent(StreamEvent{Type: EventToolUseStart, ToolUse: &ToolUse{ID: acc.id, Name: acc.name}})
				}
			}
			if choice.FinishReason != "" {
				finish = choice.FinishReason
			}
		}
	}
	if err := stream.Err(); err != nil {
		return nil, fmt.Errorf("openai: chat completion stream: %w", err)
	}

	idx := make([]int64, 0, len(calls))
	for i := range calls {
		idx = append(idx, i)
	}
	sort.Slice(idx, func(a, b int) bool { return idx[a] < idx[b] })
	ordered := make([]oaiToolCall, 0, len(idx))
	for _, i := range idx {
		ordered = append(ordered, *calls[i])
	}
	if resModel == "" {
		resModel = model
	}
	resp, err := oaiBuildResponse(text.String(), refusal.String(), ordered, finish, usage, resModel)
	if resp == nil {
		return nil, err
	}
	// Tool calls are complete (and their arguments validated) only once the stream has ended.
	for i, tu := range resp.ToolUses() {
		if !ordered[i].started {
			onEvent(StreamEvent{Type: EventToolUseStart, ToolUse: &ToolUse{ID: tu.ID, Name: tu.Name}})
		}
		tu := tu
		onEvent(StreamEvent{Type: EventToolUseStop, ToolUse: &tu})
	}
	return resp, err
}

// ---- request building ----

// oaiServerToolsOnce logs (once) that server tools are not supported by this adapter.
var oaiServerToolsOnce sync.Once

func (c *openAIClient) buildParams(req Request) (openai.ChatCompletionNewParams, string, error) {
	model := modelFor(c.cfg, req)
	if len(req.ServerTools) > 0 {
		oaiServerToolsOnce.Do(func() {
			slog.Debug("llm: openai-compatible adapter ignores server tools (e.g. web_search)")
		})
	}
	params := openai.ChatCompletionNewParams{
		Model:               shared.ChatModel(model),
		MaxCompletionTokens: openai.Int(maxTokensFor(req)),
	}

	system := req.System
	if req.ResponseSchema != nil {
		if c.cfg.StructuredMode == StructuredPrompt {
			system = promptModeSystem(system, req.ResponseSchema)
		} else {
			var schema map[string]any
			if err := json.Unmarshal(req.ResponseSchema.Schema, &schema); err != nil {
				return params, model, fmt.Errorf("openai: response schema: %w", err)
			}
			js := shared.ResponseFormatJSONSchemaJSONSchemaParam{
				Name:   oaiSchemaName(req.ResponseSchema.Name),
				Schema: schema,
			}
			if oaiStrictCompatible(schema) {
				js.Strict = openai.Bool(true)
			}
			params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
				OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{JSONSchema: js},
			}
		}
	}

	msgs, err := oaiMessages(system, req.Messages)
	if err != nil {
		return params, model, err
	}
	params.Messages = msgs

	for _, t := range req.Tools {
		var schema map[string]any
		if len(t.InputSchema) > 0 {
			if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
				return params, model, fmt.Errorf("openai: tool %s schema: %w", t.Name, err)
			}
		}
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		fn := shared.FunctionDefinitionParam{
			Name:       t.Name,
			Parameters: shared.FunctionParameters(schema),
		}
		if t.Description != "" {
			fn.Description = openai.String(t.Description)
		}
		if oaiStrictCompatible(schema) {
			fn.Strict = openai.Bool(true)
		}
		params.Tools = append(params.Tools, openai.ChatCompletionFunctionTool(fn))
	}

	if eff, ok := oaiReasoningEffort(model, req.Effort); ok {
		params.ReasoningEffort = eff
	}
	return params, model, nil
}

func oaiMessages(system string, in []Message) ([]openai.ChatCompletionMessageParamUnion, error) {
	var out []openai.ChatCompletionMessageParamUnion
	if strings.TrimSpace(system) != "" {
		out = append(out, openai.SystemMessage(system))
	}
	for mi, m := range in {
		switch m.Role {
		case RoleUser:
			var parts []openai.ChatCompletionContentPartUnionParam
			var texts []string
			hasImage := false
			for _, b := range m.Blocks {
				switch b.Type {
				case BlockToolResult:
					if b.ToolResult == nil {
						continue
					}
					content := b.ToolResult.Content
					if b.ToolResult.IsError {
						content = "Error: " + content
					}
					out = append(out, openai.ToolMessage(content, b.ToolResult.ToolUseID))
				case BlockText:
					texts = append(texts, b.Text)
					parts = append(parts, openai.TextContentPart(b.Text))
				case BlockImage:
					if b.Image == nil || len(b.Image.Data) == 0 {
						return nil, fmt.Errorf("openai: message %d: image has no data (load it from storage first)", mi)
					}
					mt := b.Image.MediaType
					if mt == "" {
						mt = "image/jpeg"
					}
					url := "data:" + mt + ";base64," + base64.StdEncoding.EncodeToString(b.Image.Data)
					parts = append(parts, openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{URL: url}))
					hasImage = true
				case BlockOpaque, BlockToolUse:
					// Opaque blocks belong to other providers; tool uses never appear in user turns.
				}
			}
			switch {
			case hasImage:
				out = append(out, openai.UserMessage(parts))
			case len(texts) > 0:
				out = append(out, openai.UserMessage(strings.Join(texts, "\n\n")))
			}
		case RoleAssistant:
			var texts []string
			var calls []openai.ChatCompletionMessageToolCallUnionParam
			for _, b := range m.Blocks {
				switch b.Type {
				case BlockText:
					if b.Text != "" {
						texts = append(texts, b.Text)
					}
				case BlockToolUse:
					if b.ToolUse == nil {
						continue
					}
					args := string(b.ToolUse.Input)
					if strings.TrimSpace(args) == "" {
						args = "{}"
					}
					calls = append(calls, openai.ChatCompletionMessageToolCallUnionParam{
						OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
							ID:       b.ToolUse.ID,
							Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: b.ToolUse.Name, Arguments: args},
						},
					})
				}
			}
			if len(texts) == 0 && len(calls) == 0 {
				continue
			}
			am := openai.ChatCompletionAssistantMessageParam{ToolCalls: calls}
			if len(texts) > 0 {
				am.Content.OfString = param.NewOpt(strings.Join(texts, "\n\n"))
			}
			out = append(out, openai.ChatCompletionMessageParamUnion{OfAssistant: &am})
		default:
			return nil, fmt.Errorf("openai: unsupported role %q", m.Role)
		}
	}
	return out, nil
}

// ---- response mapping ----

type oaiToolCall struct {
	id, name, args string
	started        bool
}

func oaiBuildResponse(text, refusal string, calls []oaiToolCall, finish string, usage Usage, model string) (*Response, error) {
	resp := &Response{
		Message:  Message{Role: RoleAssistant},
		Usage:    usage,
		Provider: ProviderOpenAI,
		Model:    model,
	}
	if text != "" {
		resp.Message.Blocks = append(resp.Message.Blocks, TextBlock(text))
	}
	for i, tc := range calls {
		args := strings.TrimSpace(tc.args)
		if args == "" {
			args = "{}"
		}
		if !json.Valid([]byte(args)) {
			return nil, fmt.Errorf("openai: tool call %d (%s) has invalid JSON arguments: %q", i, tc.name, tc.args)
		}
		id := tc.id
		if id == "" {
			id = fmt.Sprintf("call_%d", i)
		}
		resp.Message.Blocks = append(resp.Message.Blocks, Block{Type: BlockToolUse, ToolUse: &ToolUse{ID: id, Name: tc.name, Input: json.RawMessage(args)}})
	}
	switch finish {
	case "stop":
		resp.StopReason = StopEndTurn
	case "tool_calls", "function_call":
		resp.StopReason = StopToolUse
	case "length":
		resp.StopReason = StopMaxTokens
	case "content_filter":
		resp.StopReason = StopRefusal
	default:
		resp.StopReason = StopOther
	}
	if len(calls) > 0 && resp.StopReason != StopRefusal {
		resp.StopReason = StopToolUse
	}
	if refusal != "" {
		resp.StopReason = StopRefusal
	}
	if resp.StopReason == StopRefusal && text == "" && len(calls) == 0 {
		return resp, ErrRefusal
	}
	return resp, nil
}

func oaiUsage(u openai.CompletionUsage) Usage {
	cached := int(u.PromptTokensDetails.CachedTokens)
	in := int(u.PromptTokens) - cached
	if in < 0 {
		in = 0
	}
	return Usage{
		InputTokens:      in,
		OutputTokens:     int(u.CompletionTokens),
		CacheReadTokens:  cached,
		CacheWriteTokens: int(u.PromptTokensDetails.CacheWriteTokens),
	}
}

// ---- helpers ----

// oaiReasoningEffort maps Effort to reasoning_effort for models known to accept it; otherwise it is omitted.
func oaiReasoningEffort(model string, e Effort) (shared.ReasoningEffort, bool) {
	if e == "" {
		return "", false
	}
	m := strings.ToLower(model)
	if i := strings.LastIndexByte(m, '/'); i >= 0 { // e.g. "openai/gpt-5" on routers
		m = m[i+1:]
	}
	reasoning := false
	for _, p := range []string{"o1", "o3", "o4", "gpt-5"} {
		if strings.HasPrefix(m, p) {
			reasoning = true
			break
		}
	}
	if !reasoning {
		return "", false
	}
	switch e {
	case EffortLow:
		return shared.ReasoningEffortLow, true
	case EffortMedium:
		return shared.ReasoningEffortMedium, true
	case EffortHigh, EffortXHigh, EffortMax:
		return shared.ReasoningEffortHigh, true
	}
	return "", false
}

// oaiSchemaName sanitizes a schema name to [a-zA-Z0-9_-] (max 64 chars).
func oaiSchemaName(name string) string {
	var sb strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			sb.WriteRune(r)
		} else {
			sb.WriteByte('_')
		}
	}
	s := sb.String()
	if strings.Trim(s, "_") == "" {
		return "response"
	}
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

// oaiStrictCompatible reports whether a schema satisfies OpenAI strict mode: every object has
// additionalProperties:false and lists all of its properties in required (checked recursively).
func oaiStrictCompatible(schema map[string]any) bool {
	return oaiStrictNode(schema)
}

func oaiStrictNode(n any) bool {
	m, ok := n.(map[string]any)
	if !ok {
		return true
	}
	isObject := m["type"] == "object"
	if t, ok := m["type"].([]any); ok {
		for _, x := range t {
			if x == "object" {
				isObject = true
			}
		}
	}
	if props, ok := m["properties"].(map[string]any); ok || isObject {
		if ap, ok := m["additionalProperties"].(bool); !ok || ap {
			return false
		}
		req := map[string]bool{}
		if rs, ok := m["required"].([]any); ok {
			for _, r := range rs {
				if s, ok := r.(string); ok {
					req[s] = true
				}
			}
		}
		for name, p := range props {
			if !req[name] || !oaiStrictNode(p) {
				return false
			}
		}
	}
	if items, ok := m["items"]; ok && !oaiStrictNode(items) {
		return false
	}
	for _, key := range []string{"anyOf", "oneOf", "allOf"} {
		if xs, ok := m[key].([]any); ok {
			for _, x := range xs {
				if !oaiStrictNode(x) {
					return false
				}
			}
		}
	}
	for _, key := range []string{"$defs", "definitions"} {
		if defs, ok := m[key].(map[string]any); ok {
			for _, d := range defs {
				if !oaiStrictNode(d) {
					return false
				}
			}
		}
	}
	return true
}
