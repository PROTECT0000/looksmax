package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestApplyTuning(t *testing.T) {
	ctx := WithTuning(context.Background(), Tuning{Fast: true, MaxEffort: EffortLow})
	cases := []struct{ in, want Effort }{{"", EffortLow}, {EffortMedium, EffortLow}, {EffortHigh, EffortLow}, {EffortLow, EffortLow}}
	for _, c := range cases {
		got := applyTuning(ctx, Request{Effort: c.in})
		if got.Effort != c.want || !got.Fast {
			t.Errorf("effort %q: got %q fast=%v, want %q fast=true", c.in, got.Effort, got.Fast, c.want)
		}
	}
	if got := applyTuning(context.Background(), Request{Effort: EffortHigh}); got.Effort != EffortHigh || got.Fast {
		t.Errorf("no tuning must leave the request alone: %+v", got)
	}
	medium := WithTuning(context.Background(), Tuning{MaxEffort: EffortMedium})
	if got := applyTuning(medium, Request{Effort: EffortLow}); got.Effort != EffortLow {
		t.Errorf("a lower effort must not be raised: %q", got.Effort)
	}
}

// anthropicInner returns the adapter under the instrumentation wrapper so a test can mark it as the official API.
func anthropicInner(t *testing.T, c Client) *anthropicClient {
	t.Helper()
	for {
		switch v := c.(type) {
		case *anthropicClient:
			return v
		case *instrumented:
			c = v.next
		default:
			t.Fatalf("unexpected client type %T", c)
		}
	}
}

func TestAnthropicFastSpeed(t *testing.T) {
	ctx := WithTuning(context.Background(), Tuning{Fast: true, MaxEffort: EffortLow})
	req := Request{Task: "plan", Messages: []Message{UserText("hi")}, Effort: EffortMedium}

	t.Run("official API sends speed fast and low effort", func(t *testing.T) {
		srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"))
		c := testAnthropic(t, srv.URL)
		anthropicInner(t, c).official = true
		if _, err := c.Generate(ctx, req); err != nil {
			t.Fatal(err)
		}
		body := srv.requests()[0].json(t)
		if body["speed"] != "fast" {
			t.Errorf("speed = %v, want fast", body["speed"])
		}
		if oc, _ := body["output_config"].(map[string]any); oc["effort"] != "low" {
			t.Errorf("effort = %v, want low", body["output_config"])
		}
	})

	t.Run("compatible base URL omits speed", func(t *testing.T) {
		srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"))
		c := testAnthropic(t, srv.URL)
		if _, err := c.Generate(ctx, req); err != nil {
			t.Fatal(err)
		}
		if _, ok := srv.requests()[0].json(t)["speed"]; ok {
			t.Error("speed must not be sent to a non-official base URL")
		}
	})

	t.Run("unsupported model omits speed", func(t *testing.T) {
		srv := newFakeAnthropic(t, msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"))
		c := testAnthropic(t, srv.URL)
		anthropicInner(t, c).official = true
		r := req
		r.Task = "classifier" // routed to claude-haiku-5-5 in testAnthropic
		if _, err := c.Generate(ctx, r); err != nil {
			t.Fatal(err)
		}
		if _, ok := srv.requests()[0].json(t)["speed"]; ok {
			t.Error("speed must not be sent for a model without fast mode")
		}
	})

	t.Run("429 at fast speed falls back to standard", func(t *testing.T) {
		var mu sync.Mutex
		var speeds []any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			mu.Lock()
			speeds = append(speeds, m["speed"])
			n := len(speeds)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				io.WriteString(w, `{"type":"error","error":{"type":"rate_limit_error","message":"fast mode rate limited"}}`)
				return
			}
			io.WriteString(w, msgJSON(`[{"type":"text","text":"ok"}]`, "end_turn"))
		}))
		t.Cleanup(srv.Close)
		c := testAnthropic(t, srv.URL)
		anthropicInner(t, c).official = true
		resp, err := c.Generate(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.Text() != "ok" {
			t.Fatalf("text %q", resp.Text())
		}
		mu.Lock()
		defer mu.Unlock()
		if len(speeds) != 2 || speeds[0] != "fast" || speeds[1] != nil {
			t.Fatalf("speeds sent = %v, want [fast <nil>] (no SDK retry at fast speed, then standard)", speeds)
		}
	})
}
