package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"looksmax/internal/config"
)

type embedFakeServer struct {
	mu       sync.Mutex
	requests []map[string]any
	auth     []string
	srv      *httptest.Server
}

// newEmbedFakeServer answers /embeddings with vectors of dim whose first component encodes the input
// position; indexes are returned in reverse order to exercise sorting. fail429 requests fail first.
func newEmbedFakeServer(t *testing.T, dim int, fail429 int) *embedFakeServer {
	t.Helper()
	f := &embedFakeServer{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			http.Error(w, "bad path "+r.URL.Path, http.StatusNotFound)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.requests = append(f.requests, body)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		n := len(f.requests)
		f.mu.Unlock()
		if n <= fail429 {
			w.Header().Set("Retry-After", "0")
			http.Error(w, `{"error":"rate limited"}`, http.StatusTooManyRequests)
			return
		}
		inputs := body["input"].([]any)
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(inputs))
		for i := len(inputs) - 1; i >= 0; i-- {
			v := make([]float32, dim)
			var pos float32
			if s, ok := inputs[i].(string); ok {
				var p int
				for _, c := range strings.TrimPrefix(s, "text-") {
					p = p*10 + int(c-'0')
				}
				pos = float32(p)
			}
			v[0] = pos
			data = append(data, item{Index: i, Embedding: v})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data, "model": body["model"]})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestEmbedderDisabled(t *testing.T) {
	e, err := NewEmbedder(config.EmbeddingConfig{BaseURL: "https://api.openai.com/v1", Model: "m", Dim: 1024})
	if err != nil || e != nil {
		t.Fatalf("disabled config: got (%v, %v), want (nil, nil)", e, err)
	}
}

func TestEmbedderBatchingAndOrder(t *testing.T) {
	srv := newEmbedFakeServer(t, 8, 0)
	e, err := NewEmbedder(config.EmbeddingConfig{BaseURL: srv.srv.URL + "/v1/", APIKey: "k", Model: "text-embedding-3-small", Dim: 8, SendDimensions: true})
	if err != nil {
		t.Fatal(err)
	}
	if e.Dim() != 8 || e.Model() != "text-embedding-3-small" {
		t.Fatalf("accessors: %d %s", e.Dim(), e.Model())
	}
	texts := make([]string, 130)
	for i := range texts {
		texts[i] = "text-" + itoa(i)
	}
	vecs, err := e.Embed(context.Background(), texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.requests) != 3 {
		t.Fatalf("want 3 batched requests, got %d", len(srv.requests))
	}
	for _, r := range srv.requests {
		if n := len(r["input"].([]any)); n > 64 {
			t.Fatalf("batch too large: %d", n)
		}
		if r["dimensions"] != float64(8) || r["encoding_format"] != "float" || r["model"] != "text-embedding-3-small" {
			t.Fatalf("request body: %v", r)
		}
	}
	if srv.auth[0] != "Bearer k" {
		t.Fatalf("auth header: %q", srv.auth[0])
	}
	for i, v := range vecs {
		if int(v[0]) != i {
			t.Fatalf("vector %d out of order (got marker %v)", i, v[0])
		}
	}
	if out, err := e.Embed(context.Background(), nil); err != nil || out != nil {
		t.Fatalf("empty input: %v %v", out, err)
	}
}

func TestEmbedderNoDimensionsField(t *testing.T) {
	srv := newEmbedFakeServer(t, 4, 0)
	e, _ := NewEmbedder(config.EmbeddingConfig{BaseURL: srv.srv.URL + "/v1", APIKey: "k", Model: "voyage-3.5", Dim: 4})
	if _, err := e.Embed(context.Background(), []string{"text-0"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := srv.requests[0]["dimensions"]; ok {
		t.Fatal("dimensions must not be sent when SendDimensions is false")
	}
}

func TestEmbedderDimensionMismatch(t *testing.T) {
	srv := newEmbedFakeServer(t, 3, 0)
	e, _ := NewEmbedder(config.EmbeddingConfig{BaseURL: srv.srv.URL + "/v1", APIKey: "k", Model: "m", Dim: 1024})
	_, err := e.Embed(context.Background(), []string{"text-0"})
	if err == nil || !strings.Contains(err.Error(), "1024") || !strings.Contains(err.Error(), "3") {
		t.Fatalf("want dimension mismatch error, got %v", err)
	}
}

func TestEmbedderRetries429(t *testing.T) {
	old := embedBackoffBase
	embedBackoffBase = time.Millisecond
	t.Cleanup(func() { embedBackoffBase = old })

	srv := newEmbedFakeServer(t, 4, 1)
	e, _ := NewEmbedder(config.EmbeddingConfig{BaseURL: srv.srv.URL + "/v1", APIKey: "k", Model: "m", Dim: 4})
	vecs, err := e.Embed(context.Background(), []string{"text-0", "text-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.requests) != 2 || len(vecs) != 2 {
		t.Fatalf("requests=%d vecs=%d", len(srv.requests), len(vecs))
	}

	srvFail := newEmbedFakeServer(t, 4, 10)
	e2, _ := NewEmbedder(config.EmbeddingConfig{BaseURL: srvFail.srv.URL + "/v1", APIKey: "k", Model: "m", Dim: 4})
	if _, err := e2.Embed(context.Background(), []string{"text-0"}); err == nil {
		t.Fatal("expected failure after max attempts")
	}
	if len(srvFail.requests) != embedMaxAttempts {
		t.Fatalf("attempts = %d, want %d", len(srvFail.requests), embedMaxAttempts)
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}
