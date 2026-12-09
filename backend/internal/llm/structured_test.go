package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"looksmax/internal/llm"
	"looksmax/internal/llm/llmtest"
)

type verdict struct {
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

var verdictSchema = llm.Schema{Name: "verdict", Schema: json.RawMessage(`{
	"type":"object",
	"properties":{"score":{"type":"integer","minimum":1,"maximum":5},"reason":{"type":"string"}},
	"required":["score","reason"],
	"additionalProperties":false}`)}

func TestGenerateJSONFirstTry(t *testing.T) {
	f := llmtest.New(llmtest.Text("```json\n{\"score\":4,\"reason\":\"good\"}\n```"))
	var out verdict
	resp, err := llm.GenerateJSON(context.Background(), f, llm.Request{Task: "judge", Messages: []llm.Message{llm.UserText("rate")}}, verdictSchema, &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Score != 4 || resp == nil {
		t.Fatalf("out %+v", out)
	}
	reqs := f.Requests()
	if len(reqs) != 1 || reqs[0].ResponseSchema == nil || reqs[0].ResponseSchema.Name != "verdict" {
		t.Fatalf("schema not set on request: %+v", reqs)
	}
}

func TestGenerateJSONRepair(t *testing.T) {
	f := llmtest.New(
		llmtest.Text(`{"score": 9, "reason": "too high"}`), // violates maximum
		llmtest.Text(`{"score": 5, "reason": "fixed"}`),
	)
	var out verdict
	resp, err := llm.GenerateJSON(context.Background(), f, llm.Request{Task: "judge", Messages: []llm.Message{llm.UserText("rate")}}, verdictSchema, &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Score != 5 || out.Reason != "fixed" {
		t.Fatalf("out %+v", out)
	}
	if resp.Usage.InputTokens != 20 {
		t.Fatalf("usage should be summed: %+v", resp.Usage)
	}
	reqs := f.Requests()
	if len(reqs) != 2 {
		t.Fatalf("want 2 calls, got %d", len(reqs))
	}
	repair := reqs[1].Messages
	if len(repair) != 3 || repair[1].Role != llm.RoleAssistant || repair[2].Role != llm.RoleUser {
		t.Fatalf("repair conversation %+v", repair)
	}
	if txt := repair[2].Text(); !strings.Contains(txt, "maximum") || !strings.Contains(txt, "<json_schema>") {
		t.Fatalf("repair message should carry the error and schema: %q", txt)
	}
}

func TestGenerateJSONCustomValidateThenGiveUp(t *testing.T) {
	f := llmtest.New(
		llmtest.Text(`{"score": 2, "reason": ""}`),
		llmtest.Text(`not json at all`),
	)
	var out verdict
	_, err := llm.GenerateJSON(context.Background(), f, llm.Request{Task: "judge"}, verdictSchema, &out, func(v *verdict) error {
		if v.Reason == "" {
			return errors.New("reason is required")
		}
		return nil
	})
	if !errors.Is(err, llm.ErrInvalidStructuredOutput) {
		t.Fatalf("want ErrInvalidStructuredOutput, got %v", err)
	}
	if f.Remaining() != 0 {
		t.Fatal("exactly one repair attempt expected")
	}
	if txt := f.Requests()[1].Messages[0].Text(); txt == "" {
		t.Fatal("previous assistant reply should be replayed")
	}
	if !strings.Contains(f.Requests()[1].Messages[1].Text(), "reason is required") {
		t.Fatal("custom validation error should be fed back")
	}
}

func TestGenerateJSONProviderError(t *testing.T) {
	boom := errors.New("boom")
	f := llmtest.New().PushError(boom)
	var out verdict
	if _, err := llm.GenerateJSON(context.Background(), f, llm.Request{}, verdictSchema, &out, nil); !errors.Is(err, boom) {
		t.Fatalf("want provider error, got %v", err)
	}
}

func TestInstrumentCircuitBreaker(t *testing.T) {
	f := llmtest.New()
	for range 5 {
		f.PushError(errors.New("upstream 503"))
	}
	c := llm.Instrument(f, llm.InstrumentOptions{BreakerThreshold: 5})
	for range 5 {
		if _, err := c.Generate(context.Background(), llm.Request{Task: "t"}); err == nil || errors.Is(err, llm.ErrCircuitOpen) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	}
	f.Push(llmtest.Text("ok"))
	if _, err := c.Generate(context.Background(), llm.Request{Task: "t"}); !errors.Is(err, llm.ErrCircuitOpen) {
		t.Fatalf("breaker should be open, got %v", err)
	}
	if f.Remaining() != 1 {
		t.Fatal("open breaker must not call the provider")
	}
}

func TestInstrumentPassesThroughStream(t *testing.T) {
	f := llmtest.New(llmtest.Text("hello world"))
	c := llm.Instrument(f, llm.InstrumentOptions{InputPricePerMTok: 4, OutputPricePerMTok: 20})
	var got strings.Builder
	resp, err := c.Stream(context.Background(), llm.Request{Task: "coach"}, func(ev llm.StreamEvent) { got.WriteString(ev.Text) })
	if err != nil || resp.Text() != "hello world" || got.String() != "hello world" {
		t.Fatalf("resp %v err %v streamed %q", resp, err, got.String())
	}
	if c.Provider() != "fake" {
		t.Fatal("provider")
	}
}

func TestEstimateCost(t *testing.T) {
	got := llm.EstimateCostUSD(llm.Usage{InputTokens: 1_000_000, OutputTokens: 1_000_000, CacheReadTokens: 1_000_000}, 4, 20)
	if got < 24.39 || got > 24.41 {
		t.Fatalf("cost %v", got)
	}
}

func TestFakeEmbedderDeterministic(t *testing.T) {
	e := llmtest.NewFakeEmbedder(64)
	v, err := e.Embed(context.Background(), []string{"oily skin acne", "oily skin acne", "deadlift form"})
	if err != nil {
		t.Fatal(err)
	}
	dot := func(a, b []float32) (s float32) {
		for i := range a {
			s += a[i] * b[i]
		}
		return
	}
	if d := dot(v[0], v[1]); d < 0.999 {
		t.Fatalf("same text should give the same unit vector, dot=%v", d)
	}
	if d := dot(v[0], v[2]); d > 0.9 {
		t.Fatalf("different texts too similar: %v", d)
	}
}

func TestInstrumentCountsWebSearches(t *testing.T) {
	resp := llmtest.Text("found it")
	resp.Usage.WebSearchRequests = 3
	resp.Model = "model-ws-test"
	c := llm.Instrument(llmtest.New(resp), llm.InstrumentOptions{})
	if _, err := c.Generate(context.Background(), llm.Request{Task: "ws_task"}); err != nil {
		t.Fatal(err)
	}
	var m dto.Metric
	if err := llm.LLMWebSearches.WithLabelValues("model-ws-test", "ws_task").Write(&m); err != nil {
		t.Fatal(err)
	}
	if m.GetCounter().GetValue() != 3 {
		t.Fatalf("web searches counter %v", m.GetCounter().GetValue())
	}
}
