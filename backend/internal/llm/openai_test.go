package llm

import (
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

	"looksmax/internal/config"
)

// oaiFakeServer records request bodies and replies with a fixed body (JSON or SSE).
type oaiFakeServer struct {
	t      *testing.T
	mu     sync.Mutex
	bodies []map[string]any
	reply  func(w http.ResponseWriter, body map[string]any)
	srv    *httptest.Server
}

func newOAIFakeServer(t *testing.T, reply func(w http.ResponseWriter, body map[string]any)) *oaiFakeServer {
	t.Helper()
	f := &oaiFakeServer{t: t, reply: reply}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.bodies = append(f.bodies, body)
		f.mu.Unlock()
		f.reply(w, body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *oaiFakeServer) lastBody() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bodies) == 0 {
		f.t.Fatal("no request received")
	}
	return f.bodies[len(f.bodies)-1]
}

func (f *oaiFakeServer) client(t *testing.T, mode, model string) Client {
	t.Helper()
	c, err := New(config.LLMConfig{
		Provider: ProviderOpenAI, BaseURL: f.srv.URL + "/v1", APIKey: "test-key", Model: model, StructuredMode: mode,
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func oaiJSONReply(payload string) func(w http.ResponseWriter, body map[string]any) {
	return func(w http.ResponseWriter, _ map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, payload)
	}
}

func oaiSSEReply(chunks ...string) func(w http.ResponseWriter, body map[string]any) {
	return func(w http.ResponseWriter, _ map[string]any) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range chunks {
			fmt.Fprintf(w, "data: %s\n\n", c)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}
}

func oaiCompletion(message string, finish string) string {
	return `{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"gpt-test","choices":[{"index":0,"finish_reason":"` + finish +
		`","message":` + message + `}],"usage":{"prompt_tokens":120,"completion_tokens":7,"total_tokens":127,"prompt_tokens_details":{"cached_tokens":100}}}`
}

func oaiChunk(delta string, finish string) string {
	f := "null"
	if finish != "" {
		f = `"` + finish + `"`
	}
	return `{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[{"index":0,"delta":` + delta + `,"finish_reason":` + f + `}]}`
}

func TestOpenAIGenerateText(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"Hello there"}`, "stop")))
	c := srv.client(t, StructuredNative, "gpt-test")
	resp, err := c.Generate(context.Background(), Request{
		Task: "coach", System: "You are a coach.", Messages: []Message{UserText("hi")}, MaxTokens: 256, Effort: EffortHigh,
		Tools: []ToolDef{{Name: "get_profile", Description: "Profile", InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text() != "Hello there" || resp.StopReason != StopEndTurn || resp.Provider != ProviderOpenAI || resp.Model != "gpt-test" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Usage.InputTokens != 20 || resp.Usage.CacheReadTokens != 100 || resp.Usage.OutputTokens != 7 {
		t.Fatalf("usage mapping: %+v", resp.Usage)
	}
	body := srv.lastBody()
	for _, k := range []string{"temperature", "top_p", "tool_choice", "reasoning_effort", "response_format"} {
		if _, ok := body[k]; ok {
			t.Errorf("request must not contain %q: %v", k, body[k])
		}
	}
	if body["max_completion_tokens"] != float64(256) {
		t.Errorf("max_completion_tokens = %v", body["max_completion_tokens"])
	}
	msgs := body["messages"].([]any)
	if first := msgs[0].(map[string]any); first["role"] != "system" || first["content"] != "You are a coach." {
		t.Errorf("first message should be the system prompt: %v", first)
	}
	tool := body["tools"].([]any)[0].(map[string]any)["function"].(map[string]any)
	if tool["name"] != "get_profile" || tool["strict"] != true {
		t.Errorf("tool definition: %v", tool)
	}
}

func TestOpenAIReasoningEffortOnlyForReasoningModels(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"ok"}`, "stop")))
	c := srv.client(t, StructuredNative, "gpt-5-mini")
	if _, err := c.Generate(context.Background(), Request{Task: "coach", Messages: []Message{UserText("hi")}, Effort: EffortMax}); err != nil {
		t.Fatal(err)
	}
	if got := srv.lastBody()["reasoning_effort"]; got != "high" {
		t.Fatalf("reasoning_effort = %v, want high", got)
	}
}

func TestOpenAIStreamText(t *testing.T) {
	srv := newOAIFakeServer(t, oaiSSEReply(
		oaiChunk(`{"role":"assistant","content":""}`, ""),
		oaiChunk(`{"content":"Hel"}`, ""),
		oaiChunk(`{"content":"lo"}`, ""),
		oaiChunk(`{}`, "stop"),
		`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"gpt-test","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`,
	))
	c := srv.client(t, StructuredNative, "gpt-test")
	var deltas []string
	resp, err := c.Stream(context.Background(), Request{Task: "coach", Messages: []Message{UserText("hi")}}, func(ev StreamEvent) {
		if ev.Type == EventTextDelta {
			deltas = append(deltas, ev.Text)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(deltas, "") != "Hello" || resp.Text() != "Hello" || resp.StopReason != StopEndTurn {
		t.Fatalf("deltas=%v resp=%+v", deltas, resp)
	}
	if resp.Usage.InputTokens != 10 || resp.Usage.OutputTokens != 2 {
		t.Fatalf("usage: %+v", resp.Usage)
	}
	so, _ := srv.lastBody()["stream_options"].(map[string]any)
	if so["include_usage"] != true {
		t.Fatalf("stream_options.include_usage not set: %v", srv.lastBody()["stream_options"])
	}
}

func TestOpenAIToolCalls(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(
		`{"role":"assistant","content":null,"tool_calls":[{"id":"call_a","type":"function","function":{"name":"get_recent_logs","arguments":"{\"kind\":\"food\",\"days\":1}"}},{"id":"call_b","type":"function","function":{"name":"get_profile","arguments":""}}]}`,
		"tool_calls")))
	c := srv.client(t, StructuredNative, "gpt-test")
	resp, err := c.Generate(context.Background(), Request{Task: "coach", Messages: []Message{UserText("what did I eat")}})
	if err != nil {
		t.Fatal(err)
	}
	uses := resp.ToolUses()
	if resp.StopReason != StopToolUse || len(uses) != 2 {
		t.Fatalf("resp: %+v", resp)
	}
	if uses[0].ID != "call_a" || uses[0].Name != "get_recent_logs" || string(uses[0].Input) != `{"kind":"food","days":1}` {
		t.Errorf("first call: %+v", uses[0])
	}
	if uses[1].Name != "get_profile" || string(uses[1].Input) != "{}" {
		t.Errorf("empty arguments should become {}: %+v", uses[1])
	}
}

func TestOpenAIToolCallInvalidArguments(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(
		`{"role":"assistant","tool_calls":[{"id":"c","type":"function","function":{"name":"x","arguments":"{\"a\":"}}]}`, "tool_calls")))
	c := srv.client(t, StructuredNative, "gpt-test")
	if _, err := c.Generate(context.Background(), Request{Messages: []Message{UserText("hi")}}); err == nil {
		t.Fatal("expected error for invalid tool arguments")
	}
}

func TestOpenAIStreamToolCallPartialJSON(t *testing.T) {
	srv := newOAIFakeServer(t, oaiSSEReply(
		oaiChunk(`{"role":"assistant","content":"Checking."}`, ""),
		oaiChunk(`{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"log_food","arguments":""}}]}`, ""),
		oaiChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"{\"items\":[{\"na"}}]}`, ""),
		oaiChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"me\":\"sate\",\"grams\":"}}]}`, ""),
		oaiChunk(`{"tool_calls":[{"index":0,"function":{"arguments":"120}]}"}}]}`, ""),
		oaiChunk(`{}`, "tool_calls"),
	))
	c := srv.client(t, StructuredNative, "gpt-test")
	var events []StreamEvent
	resp, err := c.Stream(context.Background(), Request{Messages: []Message{UserText("log 2 sate")}}, func(ev StreamEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatal(err)
	}
	var kinds []EventType
	var stop *ToolUse
	for _, ev := range events {
		kinds = append(kinds, ev.Type)
		if ev.Type == EventToolUseStop {
			stop = ev.ToolUse
		}
		if ev.Type == EventToolUseStart && (ev.ToolUse.ID != "call_1" || ev.ToolUse.Name != "log_food") {
			t.Errorf("start event: %+v", ev.ToolUse)
		}
	}
	want := []EventType{EventTextDelta, EventToolUseStart, EventToolUseStop}
	if fmt.Sprint(kinds) != fmt.Sprint(want) {
		t.Fatalf("event order = %v, want %v", kinds, want)
	}
	var in struct {
		Items []struct {
			Name  string `json:"name"`
			Grams int    `json:"grams"`
		} `json:"items"`
	}
	if err := json.Unmarshal(stop.Input, &in); err != nil || len(in.Items) != 1 || in.Items[0].Name != "sate" || in.Items[0].Grams != 120 {
		t.Fatalf("stop input = %s (%v)", stop.Input, err)
	}
	if uses := resp.ToolUses(); len(uses) != 1 || string(uses[0].Input) != string(stop.Input) || resp.StopReason != StopToolUse || resp.Text() != "Checking." {
		t.Fatalf("final response: %+v", resp)
	}
}

func TestOpenAIStructuredModes(t *testing.T) {
	schema := Schema{Name: "risk result", Schema: json.RawMessage(`{"type":"object","properties":{"categories":{"type":"array","items":{"type":"string"}}},"required":["categories"],"additionalProperties":false}`)}
	t.Run("native", func(t *testing.T) {
		srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"{\"categories\":[]}"}`, "stop")))
		c := srv.client(t, StructuredNative, "gpt-test")
		resp, err := c.Generate(context.Background(), Request{System: "Classify.", Messages: []Message{UserText("hi")}, ResponseSchema: &schema})
		if err != nil {
			t.Fatal(err)
		}
		if resp.Text() != `{"categories":[]}` {
			t.Fatalf("text: %q", resp.Text())
		}
		rf, _ := srv.lastBody()["response_format"].(map[string]any)
		if rf["type"] != "json_schema" {
			t.Fatalf("response_format: %v", srv.lastBody()["response_format"])
		}
		js := rf["json_schema"].(map[string]any)
		if js["name"] != "risk_result" || js["strict"] != true || js["schema"] == nil {
			t.Fatalf("json_schema: %v", js)
		}
	})
	t.Run("prompt", func(t *testing.T) {
		srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"{\"categories\":[]}"}`, "stop")))
		c := srv.client(t, StructuredPrompt, "gpt-test")
		if _, err := c.Generate(context.Background(), Request{System: "Classify.", Messages: []Message{UserText("hi")}, ResponseSchema: &schema}); err != nil {
			t.Fatal(err)
		}
		body := srv.lastBody()
		if _, ok := body["response_format"]; ok {
			t.Fatal("prompt mode must not send response_format")
		}
		sys := body["messages"].([]any)[0].(map[string]any)["content"].(string)
		if !strings.HasPrefix(sys, "Classify.") || !strings.Contains(sys, `"categories"`) || !strings.Contains(sys, "JSON") {
			t.Fatalf("system prompt lacks schema instructions: %q", sys)
		}
	})
}

func TestOpenAIRefusal(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":null,"refusal":"I can't help with that."}`, "stop")))
	c := srv.client(t, StructuredNative, "gpt-test")
	resp, err := c.Generate(context.Background(), Request{Messages: []Message{UserText("bad")}})
	if !errors.Is(err, ErrRefusal) {
		t.Fatalf("err = %v, want ErrRefusal", err)
	}
	if resp == nil || resp.StopReason != StopRefusal {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestOpenAIImagesToolResultsAndOpaque(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"Nice plate."}`, "stop")))
	c := srv.client(t, StructuredNative, "gpt-test")
	png := []byte("\x89PNG\r\n\x1a\nfake-image-bytes")
	_, err := c.Generate(context.Background(), Request{Messages: []Message{
		UserBlocks(TextBlock("what is this?"), ImageBlock(Image{MediaType: "image/png", Data: png})),
		{Role: RoleAssistant, Blocks: []Block{
			{Type: BlockOpaque, Opaque: &Opaque{Provider: "anthropic", Raw: json.RawMessage(`{"type":"thinking","thinking":"secret","signature":"sig"}`)}},
			TextBlock("Let me check."),
			{Type: BlockToolUse, ToolUse: &ToolUse{ID: "call_1", Name: "analyze_food_photo", Input: json.RawMessage(`{"photo_id":"p1"}`)}},
		}},
		UserBlocks(
			ToolResultBlock(ToolResult{ToolUseID: "call_1", Content: `{"items":2}`}),
			ToolResultBlock(ToolResult{ToolUseID: "call_2", Content: "boom", IsError: true}),
			TextBlock("thanks"),
		),
	}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(srv.lastBody())
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "thinking") {
		t.Fatalf("opaque block leaked into request: %s", raw)
	}
	msgs := srv.lastBody()["messages"].([]any)
	if len(msgs) != 5 {
		t.Fatalf("want 5 messages (user, assistant, tool, tool, user), got %d: %s", len(msgs), raw)
	}
	user := msgs[0].(map[string]any)
	parts := user["content"].([]any)
	img := parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(img, prefix) {
		t.Fatalf("image url = %q", img)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(img, prefix))
	if err != nil || string(decoded) != string(png) {
		t.Fatalf("image does not round-trip: %v", err)
	}
	asst := msgs[1].(map[string]any)
	if asst["content"] != "Let me check." || len(asst["tool_calls"].([]any)) != 1 {
		t.Fatalf("assistant message: %v", asst)
	}
	if tm := msgs[2].(map[string]any); tm["role"] != "tool" || tm["tool_call_id"] != "call_1" || tm["content"] != `{"items":2}` {
		t.Fatalf("tool message: %v", tm)
	}
	if tm := msgs[3].(map[string]any); !strings.HasPrefix(tm["content"].(string), "Error: ") {
		t.Fatalf("error tool message: %v", tm)
	}
	if um := msgs[4].(map[string]any); um["role"] != "user" || um["content"] != "thanks" {
		t.Fatalf("trailing user text: %v", um)
	}
}

func TestOpenAIImageWithoutData(t *testing.T) {
	srv := newOAIFakeServer(t, oaiJSONReply(oaiCompletion(`{"role":"assistant","content":"x"}`, "stop")))
	c := srv.client(t, StructuredNative, "gpt-test")
	_, err := c.Generate(context.Background(), Request{Messages: []Message{UserBlocks(ImageBlock(Image{MediaType: "image/png", StorageKey: "k"}))}})
	if err == nil {
		t.Fatal("expected error for image without data")
	}
}

func TestOpenAIStrictCompatible(t *testing.T) {
	cases := []struct {
		schema string
		want   bool
	}{
		{`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"additionalProperties":false}`, true},
		{`{"type":"object","properties":{"a":{"type":"string"}},"additionalProperties":false}`, false},
		{`{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}`, false},
		{`{"type":"object","properties":{"a":{"type":"array","items":{"type":"object","properties":{"b":{"type":"integer"}},"required":["b"]}}},"required":["a"],"additionalProperties":false}`, false},
	}
	for i, tc := range cases {
		var m map[string]any
		if err := json.Unmarshal([]byte(tc.schema), &m); err != nil {
			t.Fatal(err)
		}
		if got := oaiStrictCompatible(m); got != tc.want {
			t.Errorf("case %d: got %v want %v", i, got, tc.want)
		}
	}
}
