package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"looksmax/internal/config"
	"looksmax/internal/metrics"
)

const (
	embedBatchSize   = 64
	embedMaxAttempts = 3
	embedMaxBackoff  = 10 * time.Second
)

// embedBackoffBase is the first retry delay (doubled per attempt). A variable so tests can shrink it.
var embedBackoffBase = 500 * time.Millisecond

// httpEmbedder calls an OpenAI-compatible POST {base}/embeddings endpoint (OpenAI, Voyage, ...).
// It is the only retry layer for embeddings: 429, 5xx and connection errors are retried with backoff.
type httpEmbedder struct {
	baseURL        string
	apiKey         string
	model          string
	dim            int
	sendDimensions bool
	http           *http.Client
}

// NewEmbedder returns the hosted embedding client, or (nil, nil) when embeddings are disabled
// (callers then fall back to Postgres full-text + trigram search).
func NewEmbedder(cfg config.EmbeddingConfig) (Embedder, error) {
	if !cfg.Enabled() {
		return nil, nil
	}
	if cfg.Model == "" {
		return nil, errors.New("llm: EMBEDDING_MODEL is required")
	}
	if cfg.Dim <= 0 {
		return nil, fmt.Errorf("llm: invalid EMBEDDING_DIM %d", cfg.Dim)
	}
	return &httpEmbedder{
		baseURL:        strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:         cfg.APIKey,
		model:          cfg.Model,
		dim:            cfg.Dim,
		sendDimensions: cfg.SendDimensions,
		http:           &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (e *httpEmbedder) Dim() int      { return e.dim }
func (e *httpEmbedder) Model() string { return e.model }

func (e *httpEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatchSize {
		end := min(start+embedBatchSize, len(texts))
		vecs, err := e.embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

type embedRequest struct {
	Model          string   `json:"model"`
	Input          []string `json:"input"`
	EncodingFormat string   `json:"encoding_format"`
	Dimensions     *int     `json:"dimensions,omitempty"`
}

type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

func (e *httpEmbedder) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	body := embedRequest{Model: e.model, Input: texts, EncodingFormat: "float"}
	if e.sendDimensions {
		d := e.dim
		body.Dimensions = &d
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	var lastErr error
	for attempt := 0; attempt < embedMaxAttempts; attempt++ {
		if attempt > 0 {
			if err := embedSleep(ctx, embedBackoff(attempt, lastErr)); err != nil {
				return nil, err
			}
		}
		res, err := e.do(ctx, payload)
		if err == nil {
			return e.decode(res, len(texts))
		}
		lastErr = err
		var re *embedRetryable
		if !errors.As(err, &re) || ctx.Err() != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("llm: embeddings failed after %d attempts: %w", embedMaxAttempts, lastErr)
}

// embedRetryable marks a transient failure; retryAfter is the server's Retry-After hint, if any.
type embedRetryable struct {
	err        error
	retryAfter time.Duration
}

func (r *embedRetryable) Error() string { return r.err.Error() }
func (r *embedRetryable) Unwrap() error { return r.err }

func (e *httpEmbedder) do(ctx context.Context, payload []byte) (*embedResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.apiKey)

	start := time.Now()
	resp, err := e.http.Do(req)
	metrics.EmbeddingDuration.WithLabelValues(e.model).Observe(time.Since(start).Seconds())
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &embedRetryable{err: fmt.Errorf("llm: embeddings request: %w", err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, &embedRetryable{err: fmt.Errorf("llm: embeddings read body: %w", err)}
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, &embedRetryable{
			err:        fmt.Errorf("llm: embeddings HTTP %d: %s", resp.StatusCode, embedTruncate(data)),
			retryAfter: embedParseRetryAfter(resp.Header.Get("Retry-After")),
		}
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("llm: embeddings HTTP %d: %s", resp.StatusCode, embedTruncate(data))
	}
	var out embedResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("llm: embeddings decode: %w", err)
	}
	return &out, nil
}

func (e *httpEmbedder) decode(res *embedResponse, n int) ([][]float32, error) {
	if len(res.Data) != n {
		return nil, fmt.Errorf("llm: embeddings returned %d vectors for %d inputs", len(res.Data), n)
	}
	sort.Slice(res.Data, func(i, j int) bool { return res.Data[i].Index < res.Data[j].Index })
	out := make([][]float32, n)
	for i, d := range res.Data {
		if d.Index != i {
			return nil, fmt.Errorf("llm: embeddings returned unexpected index %d at position %d", d.Index, i)
		}
		if len(d.Embedding) != e.dim {
			return nil, fmt.Errorf("llm: embedding dimension mismatch: model %s returned %d dims, configured EMBEDDING_DIM is %d", e.model, len(d.Embedding), e.dim)
		}
		out[i] = d.Embedding
	}
	return out, nil
}

func embedBackoff(attempt int, lastErr error) time.Duration {
	var re *embedRetryable
	if errors.As(lastErr, &re) && re.retryAfter > 0 {
		return min(re.retryAfter, embedMaxBackoff)
	}
	d := embedBackoffBase << (attempt - 1)
	return min(d, embedMaxBackoff)
}

func embedParseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseFloat(v, 64); err == nil && secs > 0 {
		return time.Duration(secs * float64(time.Second))
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func embedSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func embedTruncate(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "..."
	}
	return s
}
