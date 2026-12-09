package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"looksmax/internal/config"
)

type capturedRequest struct {
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

func (c capturedRequest) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(c.Body, &m); err != nil {
		t.Fatalf("request body is not JSON: %v\n%s", err, c.Body)
	}
	return m
}

type fakeServer struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []capturedRequest
}

func (f *fakeServer) requests() []capturedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]capturedRequest(nil), f.reqs...)
}

// newFakeAnthropic serves the given replies in order. A reply starting with "event:" is sent as SSE.
func newFakeAnthropic(t *testing.T, replies ...string) *fakeServer {
	t.Helper()
	fs := &fakeServer{}
	var n int
	fs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fs.mu.Lock()
		fs.reqs = append(fs.reqs, capturedRequest{Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: body})
		i := n
		n++
		fs.mu.Unlock()
		if i >= len(replies) {
			http.Error(w, `{"type":"error","error":{"type":"api_error","message":"no reply"}}`, 500)
			return
		}
		reply := replies[i]
		if strings.HasPrefix(reply, "event:") {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(200)
			io.WriteString(w, reply)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}))
	t.Cleanup(fs.Close)
	return fs
}

func testAnthropic(t *testing.T, url string, mutate ...func(*config.LLMConfig)) Client {
	t.Helper()
	cfg := config.LLMConfig{Provider: "anthropic", BaseURL: url, APIKey: "test-key", Model: "claude-opus-5-5",
		ModelOverrides: map[string]string{"classifier": "claude-haiku-5-5"}, StructuredMode: "native", RequestTimeout: 10 * time.Second}
	for _, m := range mutate {
		m(&cfg)
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func msgJSON(content string, stop string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":%s,"stop_reason":%q,"usage":{"input_tokens":12,"output_tokens":7,"cache_read_input_tokens":100,"cache_creation_input_tokens":50}}`, content, stop)
}

func sse(events ...string) string {
	var sb strings.Builder
	for _, e := range events {
		var probe struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal([]byte(e), &probe); err != nil {
			panic(err)
		}
		fmt.Fprintf(&sb, "event: %s\ndata: %s\n\n", probe.Type, e)
	}
	return sb.String()
}

const sseStart = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":20,"output_tokens":1}}}`

func TestAnthropicGenerateText(t *testing.T) {
	srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"Hello there"}]`, "end_turn"))
	c := testAnthropic(t, srv.URL)
	resp, err := c.Generate(context.Background(), Request{
		Task: "coach", System: "You are a coach.", Messages: []Message{UserText("hi")}, Effort: EffortLow, CacheSystem: true,
		Tools: []ToolDef{
			{Name: "a_tool", Description: "A", InputSchema: json.RawMessage(`{"type":"object","properties":{"x":{"type":"string"}},"required":["x"],"additionalProperties":false}`)},
			{Name: "b_tool", Description: "B", InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text() != "Hello there" || resp.StopReason != StopEndTurn || resp.Provider != "anthropic" || resp.Model != "claude-opus-5-5" {
		t.Fatalf("unexpected response %+v", resp)
	}
	if resp.Usage != (Usage{InputTokens: 12, OutputTokens: 7, CacheReadTokens: 100, CacheWriteTokens: 50}) {
		t.Fatalf("usage %+v", resp.Usage)
	}
	r := srv.requests()[0]
	if r.Path != "/v1/messages" || r.Query != "" {
		t.Fatalf("path %s?%s", r.Path, r.Query)
	}
	body := r.json(t)
	for _, forbidden := range []string{"temperature", "top_p", "top_k", "thinking", "tool_choice", "fallbacks"} {
		if _, ok := body[forbidden]; ok {
			t.Errorf("request must not contain %q", forbidden)
		}
	}
	if body["model"] != "claude-opus-5-5" {
		t.Errorf("model %v", body["model"])
	}
	oc, _ := body["output_config"].(map[string]any)
	if oc["effort"] != "low" {
		t.Errorf("effort not sent: %v", body["output_config"])
	}
	sys := body["system"].([]any)[0].(map[string]any)
	if sys["cache_control"].(map[string]any)["type"] != "ephemeral" {
		t.Errorf("system block not cached: %v", sys)
	}
	tools := body["tools"].([]any)
	if _, ok := tools[0].(map[string]any)["cache_control"]; ok {
		t.Errorf("only the last tool should carry cache_control")
	}
	if tools[1].(map[string]any)["cache_control"] == nil {
		t.Errorf("last tool not cached")
	}
	schema := tools[0].(map[string]any)["input_schema"].(map[string]any)
	if schema["additionalProperties"] != false {
		t.Errorf("tool schema not passed through: %v", schema)
	}
}

func TestAnthropicModelRouting(t *testing.T) {
	srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"{}"}]`, "end_turn"), msgJSON(`[{"type":"text","text":"x"}]`, "end_turn"))
	c := testAnthropic(t, srv.URL)
	if _, err := c.Generate(context.Background(), Request{Task: "classifier", Messages: []Message{UserText("x")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Generate(context.Background(), Request{Task: "classifier", Model: "explicit-model", Messages: []Message{UserText("x")}}); err != nil {
		t.Fatal(err)
	}
	reqs := srv.requests()
	if m := reqs[0].json(t)["model"]; m != "claude-haiku-5-5" {
		t.Errorf("override not applied: %v", m)
	}
	if m := reqs[1].json(t)["model"]; m != "explicit-model" {
		t.Errorf("explicit model not applied: %v", m)
	}
}

func TestAnthropicStreamText(t *testing.T) {
	srv := newFakeAnthropic(t, sse(
		sseStart,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo!"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":9}}`,
		`{"type":"message_stop"}`,
	))
	c := testAnthropic(t, srv.URL)
	var deltas []string
	resp, err := c.Stream(context.Background(), Request{Task: "coach", Messages: []Message{UserText("hi")}}, func(ev StreamEvent) {
		if ev.Type == EventTextDelta {
			deltas = append(deltas, ev.Text)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(deltas, "|") != "Hel|lo!" || resp.Text() != "Hello!" || resp.StopReason != StopEndTurn {
		t.Fatalf("deltas %v resp %+v", deltas, resp)
	}
	if resp.Usage.InputTokens != 20 || resp.Usage.OutputTokens != 9 {
		t.Fatalf("usage %+v", resp.Usage)
	}
	if body := srv.requests()[0].json(t); body["stream"] != true {
		t.Fatalf("stream flag missing")
	}
}

func TestAnthropicStreamToolUsePartialJSON(t *testing.T) {
	srv := newFakeAnthropic(t, sse(
		sseStart,
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Checking."}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_recent_logs","input":{}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":""}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"kind\": \"fo"}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"od\", \"days\": 1}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_2","name":"get_profile","input":{}}}`,
		`{"type":"content_block_stop","index":2}`,
		`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":30}}`,
		`{"type":"message_stop"}`,
	))
	c := testAnthropic(t, srv.URL)
	var events []string
	var stopped []ToolUse
	resp, err := c.Stream(context.Background(), Request{Task: "coach", Messages: []Message{UserText("what did I eat")}}, func(ev StreamEvent) {
		switch ev.Type {
		case EventToolUseStart:
			events = append(events, "start:"+ev.ToolUse.Name)
		case EventToolUseStop:
			events = append(events, "stop:"+ev.ToolUse.Name)
			stopped = append(stopped, *ev.ToolUse)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(events, ",") != "start:get_recent_logs,stop:get_recent_logs,start:get_profile,stop:get_profile" {
		t.Fatalf("events %v", events)
	}
	var in struct {
		Kind string `json:"kind"`
		Days int    `json:"days"`
	}
	if err := json.Unmarshal(stopped[0].Input, &in); err != nil || in.Kind != "food" || in.Days != 1 {
		t.Fatalf("stop input %s (%v)", stopped[0].Input, err)
	}
	if string(stopped[1].Input) != "{}" {
		t.Fatalf("empty input should be {}: %s", stopped[1].Input)
	}
	uses := resp.ToolUses()
	if resp.StopReason != StopToolUse || len(uses) != 2 || uses[0].ID != "toolu_1" {
		t.Fatalf("resp %+v", resp)
	}
	if err := json.Unmarshal(uses[0].Input, &in); err != nil || in.Kind != "food" {
		t.Fatalf("final input %s", uses[0].Input)
	}
}

func TestAnthropicStreamInvalidToolJSON(t *testing.T) {
	srv := newFakeAnthropic(t, sse(
		sseStart,
		`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_1","name":"x","input":{}}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"a\": "}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"message_stop"}`,
	))
	c := testAnthropic(t, srv.URL)
	if _, err := c.Stream(context.Background(), Request{Messages: []Message{UserText("x")}}, nil); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestAnthropicToolCallAndResultMapping(t *testing.T) {
	srv := newFakeAnthropic(t,
		msgJSON(`[{"type":"tool_use","id":"toolu_9","name":"get_profile","input":{"fields":["age"]}}]`, "tool_use"),
		msgJSON(`[{"type":"text","text":"done"}]`, "end_turn"),
	)
	c := testAnthropic(t, srv.URL)
	history := []Message{UserText("who am I")}
	resp, err := c.Generate(context.Background(), Request{Messages: history})
	if err != nil {
		t.Fatal(err)
	}
	uses := resp.ToolUses()
	if len(uses) != 1 || uses[0].Name != "get_profile" || string(uses[0].Input) != `{"fields":["age"]}` {
		t.Fatalf("tool uses %+v", uses)
	}
	history = append(history, resp.Message, UserBlocks(ToolResultBlock(ToolResult{ToolUseID: "toolu_9", Content: `{"age":30}`, IsError: true})))
	if _, err := c.Generate(context.Background(), Request{Messages: history}); err != nil {
		t.Fatal(err)
	}
	msgs := srv.requests()[1].json(t)["messages"].([]any)
	asst := msgs[1].(map[string]any)["content"].([]any)[0].(map[string]any)
	if asst["type"] != "tool_use" || asst["id"] != "toolu_9" {
		t.Fatalf("assistant replay %v", asst)
	}
	res := msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if res["type"] != "tool_result" || res["tool_use_id"] != "toolu_9" || res["is_error"] != true {
		t.Fatalf("tool result %v", res)
	}
}

func TestAnthropicStructuredModes(t *testing.T) {
	schema := &Schema{Name: "answer", Schema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)}

	t.Run("native", func(t *testing.T) {
		srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"{\"ok\":true}"}]`, "end_turn"))
		c := testAnthropic(t, srv.URL)
		if _, err := c.Generate(context.Background(), Request{System: "sys", Messages: []Message{UserText("x")}, ResponseSchema: schema}); err != nil {
			t.Fatal(err)
		}
		body := srv.requests()[0].json(t)
		format := body["output_config"].(map[string]any)["format"].(map[string]any)
		if format["type"] != "json_schema" || format["schema"].(map[string]any)["required"] == nil {
			t.Fatalf("format %v", format)
		}
		if strings.Contains(string(srv.requests()[0].Body), "<json_schema>") {
			t.Fatal("native mode must not inline the schema in the prompt")
		}
	})
	t.Run("prompt", func(t *testing.T) {
		srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"{\"ok\":true}"}]`, "end_turn"))
		c := testAnthropic(t, srv.URL, func(cfg *config.LLMConfig) { cfg.StructuredMode = "prompt" })
		if _, err := c.Generate(context.Background(), Request{System: "sys", Messages: []Message{UserText("x")}, ResponseSchema: schema}); err != nil {
			t.Fatal(err)
		}
		body := srv.requests()[0].json(t)
		if _, ok := body["output_config"]; ok {
			t.Fatalf("prompt mode must not send output_config: %v", body["output_config"])
		}
		sys := body["system"].([]any)[0].(map[string]any)["text"].(string)
		if !strings.HasPrefix(sys, "sys") || !strings.Contains(sys, "<json_schema>") || !strings.Contains(sys, `"additionalProperties":false`) {
			t.Fatalf("system %q", sys)
		}
	})
}

func TestAnthropicRefusal(t *testing.T) {
	srv := newFakeAnthropic(t, msgJSON(`[]`, "refusal"))
	c := testAnthropic(t, srv.URL)
	resp, err := c.Generate(context.Background(), Request{Messages: []Message{UserText("bad")}})
	if !errors.Is(err, ErrRefusal) {
		t.Fatalf("want ErrRefusal, got %v", err)
	}
	if resp == nil || resp.StopReason != StopRefusal {
		t.Fatalf("resp %+v", resp)
	}
}

func TestAnthropicImageEncoding(t *testing.T) {
	srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"nice"}]`, "end_turn"))
	c := testAnthropic(t, srv.URL)
	png := []byte{0x89, 'P', 'N', 'G', 1, 2, 3}
	_, err := c.Generate(context.Background(), Request{Messages: []Message{UserBlocks(ImageBlock(Image{MediaType: "image/png", Data: png}), TextBlock("what is this"))}})
	if err != nil {
		t.Fatal(err)
	}
	content := srv.requests()[0].json(t)["messages"].([]any)[0].(map[string]any)["content"].([]any)
	src := content[0].(map[string]any)["source"].(map[string]any)
	got, _ := base64.StdEncoding.DecodeString(src["data"].(string))
	if src["type"] != "base64" || src["media_type"] != "image/png" || !bytes.Equal(got, png) {
		t.Fatalf("image source %v", src)
	}
	// An image that was never loaded is an error, not a silent drop.
	if _, err := c.Generate(context.Background(), Request{Messages: []Message{UserBlocks(ImageBlock(Image{MediaType: "image/png", StorageKey: "k"}))}}); err == nil {
		t.Fatal("expected error for image without data")
	}
}

func TestAnthropicOpaqueThinkingRoundTrip(t *testing.T) {
	thinking := `{"type":"thinking","thinking":"The user wants a plan; check data first.","signature":"EqQBCkYIBxgCKkB+sig/abc=="}`
	redacted := `{"type":"redacted_thinking","data":"ZW5jcnlwdGVk"}`
	srv := newFakeAnthropic(t,
		msgJSON(`[`+thinking+`,`+redacted+`,{"type":"tool_use","id":"toolu_1","name":"get_profile","input":{}}]`, "tool_use"),
		msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"),
	)
	c := testAnthropic(t, srv.URL)
	history := []Message{UserText("plan please")}
	resp, err := c.Generate(context.Background(), Request{Messages: history})
	if err != nil {
		t.Fatal(err)
	}
	blocks := resp.Message.Blocks
	if len(blocks) != 3 || blocks[0].Type != BlockOpaque || blocks[1].Type != BlockOpaque || blocks[2].Type != BlockToolUse {
		t.Fatalf("blocks %+v", blocks)
	}
	if string(blocks[0].Opaque.Raw) != thinking || blocks[0].Opaque.Provider != "anthropic" {
		t.Fatalf("thinking raw %s", blocks[0].Opaque.Raw)
	}
	// Persist + reload (as the coach module does) and replay.
	stored, _ := json.Marshal(resp.Message)
	var reloaded Message
	if err := json.Unmarshal(stored, &reloaded); err != nil {
		t.Fatal(err)
	}
	history = append(history, reloaded, UserBlocks(ToolResultBlock(ToolResult{ToolUseID: "toolu_1", Content: "{}"})))
	// Opaque blocks from another provider are skipped.
	history[0].Blocks = append(history[0].Blocks, Block{Type: BlockOpaque, Opaque: &Opaque{Provider: "openai", Raw: json.RawMessage(`{"x":1}`)}})
	if _, err := c.Generate(context.Background(), Request{Messages: history}); err != nil {
		t.Fatal(err)
	}
	body := string(srv.requests()[1].Body)
	if !strings.Contains(body, thinking) || !strings.Contains(body, redacted) {
		t.Fatalf("thinking blocks not replayed byte-identically:\n%s", body)
	}
	if strings.Contains(body, `{"x":1}`) {
		t.Fatal("foreign opaque block must be skipped")
	}
}

func TestAnthropicStreamThinkingRoundTrip(t *testing.T) {
	srv := newFakeAnthropic(t, sse(
		sseStart,
		`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Let me "}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"think."}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"c2lnbmF0dXJl"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hi"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":9}}`,
		`{"type":"message_stop"}`,
	))
	c := testAnthropic(t, srv.URL)
	resp, err := c.Stream(context.Background(), Request{Messages: []Message{UserText("hi")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	op := resp.Message.Blocks[0]
	if op.Type != BlockOpaque {
		t.Fatalf("first block %+v", op)
	}
	var th struct{ Type, Thinking, Signature string }
	if err := json.Unmarshal(op.Opaque.Raw, &th); err != nil || th.Type != "thinking" || th.Thinking != "Let me think." || th.Signature != "c2lnbmF0dXJl" {
		t.Fatalf("accumulated thinking %s", op.Opaque.Raw)
	}
}

func TestAnthropicServerSideFallback(t *testing.T) {
	srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"), msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"))
	// A custom base URL never enables fallbacks, even when configured.
	c := testAnthropic(t, srv.URL, func(cfg *config.LLMConfig) { cfg.AnthropicFallback = true })
	if c.(*anthropicClient).fallbacks {
		t.Fatal("fallbacks must be disabled for non-official base URLs")
	}
	// Force the official-API behaviour against the fake server.
	c.(*anthropicClient).fallbacks = true
	if _, err := c.Generate(context.Background(), Request{Messages: []Message{UserText("x")}}); err != nil {
		t.Fatal(err)
	}
	r := srv.requests()[0]
	if r.Query != "beta=true" || !strings.Contains(r.Header.Get("anthropic-beta"), "server-side-fallback-2026-07-01") {
		t.Fatalf("query %q beta header %q", r.Query, r.Header.Get("anthropic-beta"))
	}
	if r.json(t)["fallbacks"] != "default" {
		t.Fatalf("fallbacks %v", r.json(t)["fallbacks"])
	}
	if !isOfficialAnthropic("") || !isOfficialAnthropic("https://api.anthropic.com") || isOfficialAnthropic("https://proxy.example.com") {
		t.Fatal("isOfficialAnthropic")
	}
}

func TestStripCodeFences(t *testing.T) {
	cases := map[string]string{
		"```json\n{\"a\":1}\n```":           `{"a":1}`,
		"```\n[1,2]\n```":                   `[1,2]`,
		`{"a":1}`:                           `{"a":1}`,
		"Here you go:\n{\"a\": {\"b\": 2}}": `{"a": {"b": 2}}`,
		"no json":                           "no json",
	}
	for in, want := range cases {
		if got := StripCodeFences(in); got != want {
			t.Errorf("StripCodeFences(%q) = %q, want %q", in, got, want)
		}
	}
}
