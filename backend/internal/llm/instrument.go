package llm

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openai/openai-go/v4"

	"looksmax/internal/db"
	"looksmax/internal/metrics"
)

// InstrumentOptions configures Instrument.
type InstrumentOptions struct {
	// DB enables per-user quotas and llm_calls rows (both inside db.WithUserTx). Nil disables both.
	DB *db.DB
	// DailyQuota caps LLM calls per user per UTC day; 0 = unlimited.
	DailyQuota int
	// Prices per million tokens, used for the cost metric and llm_calls.cost_usd.
	InputPricePerMTok  float64
	OutputPricePerMTok float64
	Logger             *slog.Logger
	// ModelFor resolves the routed model for metrics labels when a call fails before a response
	// (typically config.LLMConfig.ModelFor). Optional.
	ModelFor func(task string) string
	// BreakerThreshold consecutive failures open the circuit for BreakerCooldown (defaults 5 and 30s).
	BreakerThreshold int
	BreakerCooldown  time.Duration
}

// Instrument wraps a Client with, in order: a circuit breaker, the per-user daily quota
// (llm.CallerFrom(ctx); calls without a caller are not counted), Prometheus metrics and one llm_calls row
// per call written in the caller's user transaction.
//
// Retries are NOT done here: the provider SDKs are the single retry layer (max 2 retries with backoff on
// 429/5xx/connection errors), so a failed call seen here has already been retried.
func Instrument(c Client, opts InstrumentOptions) Client {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.BreakerThreshold <= 0 {
		opts.BreakerThreshold = 5
	}
	if opts.BreakerCooldown <= 0 {
		opts.BreakerCooldown = 30 * time.Second
	}
	return &instrumented{next: c, opts: opts, breaker: &breaker{threshold: opts.BreakerThreshold, cooldown: opts.BreakerCooldown}}
}

type instrumented struct {
	next    Client
	opts    InstrumentOptions
	breaker *breaker
}

func (i *instrumented) Provider() string { return i.next.Provider() }

func (i *instrumented) Generate(ctx context.Context, req Request) (*Response, error) {
	req = applyTuning(ctx, req)
	return i.do(ctx, req, false, func(ctx context.Context) (*Response, error) { return i.next.Generate(ctx, req) })
}

func (i *instrumented) Stream(ctx context.Context, req Request, onEvent func(StreamEvent)) (*Response, error) {
	req = applyTuning(ctx, req)
	return i.do(ctx, req, true, func(ctx context.Context) (*Response, error) {
		start := time.Now()
		var once sync.Once
		return i.next.Stream(ctx, req, func(ev StreamEvent) {
			if ev.Type == EventTextDelta || ev.Type == EventToolUseStart {
				once.Do(func() {
					metrics.LLMTimeToFirstToken.WithLabelValues(i.Provider(), i.model(req, nil), labelTask(req.Task)).Observe(time.Since(start).Seconds())
				})
			}
			if onEvent != nil {
				onEvent(ev)
			}
		})
	})
}

func (i *instrumented) do(ctx context.Context, req Request, stream bool, call func(context.Context) (*Response, error)) (*Response, error) {
	provider := i.Provider()
	task := labelTask(req.Task)
	if !i.breaker.allow(time.Now()) {
		metrics.LLMRequests.WithLabelValues(provider, i.model(req, nil), task, "error").Inc()
		return nil, ErrCircuitOpen
	}
	caller, hasCaller := CallerFrom(ctx)
	if hasCaller && i.opts.DB != nil && i.opts.DailyQuota > 0 {
		n, err := i.countToday(ctx, caller.UserID)
		if err != nil {
			i.opts.Logger.Warn("llm quota check failed", "err", err)
		} else if n >= i.opts.DailyQuota {
			return nil, ErrQuotaExceeded
		}
	}

	start := time.Now()
	resp, err := call(ctx)
	elapsed := time.Since(start)

	status := "ok"
	switch {
	case errors.Is(err, ErrRefusal) || (resp != nil && resp.StopReason == StopRefusal):
		status = "refusal"
	case err != nil:
		status = "error"
	}
	if countsAsFailure(ctx, err) {
		i.breaker.failure(time.Now())
	} else {
		i.breaker.success()
	}

	model := i.model(req, resp)
	var usage Usage
	if resp != nil {
		usage = resp.Usage
	}
	cost := EstimateCostUSD(usage, i.opts.InputPricePerMTok, i.opts.OutputPricePerMTok)
	metrics.LLMRequests.WithLabelValues(provider, model, task, status).Inc()
	metrics.LLMDuration.WithLabelValues(provider, model, task).Observe(elapsed.Seconds())
	for dir, n := range map[string]int{"input": usage.InputTokens, "output": usage.OutputTokens, "cache_read": usage.CacheReadTokens, "cache_write": usage.CacheWriteTokens} {
		if n > 0 {
			metrics.LLMTokens.WithLabelValues(provider, model, task, dir).Add(float64(n))
		}
	}
	if usage.WebSearchRequests > 0 {
		LLMWebSearches.WithLabelValues(model, task).Add(float64(usage.WebSearchRequests))
	}
	if cost > 0 {
		metrics.LLMCostUSD.WithLabelValues(provider, model, task).Add(cost)
	}
	if err != nil && status == "error" {
		i.opts.Logger.Warn("llm call failed", "provider", provider, "model", model, "task", task, "stream", stream, "err", err)
	}

	if hasCaller && i.opts.DB != nil {
		var errText *string
		if err != nil {
			s := truncateRunes(err.Error(), 1000)
			errText = &s
		}
		rec := callRecord{
			Task: task, Provider: provider, Model: model, Status: status,
			InputTokens:  usage.InputTokens + usage.CacheReadTokens + usage.CacheWriteTokens,
			OutputTokens: usage.OutputTokens, CostUSD: cost, LatencyMS: int(elapsed.Milliseconds()), Error: errText,
		}
		if rerr := i.record(context.WithoutCancel(ctx), caller.UserID, rec); rerr != nil {
			i.opts.Logger.Warn("record llm call failed", "err", rerr)
		}
	}
	return resp, err
}

func (i *instrumented) model(req Request, resp *Response) string {
	if resp != nil && resp.Model != "" {
		return resp.Model
	}
	if req.Model != "" {
		return req.Model
	}
	if i.opts.ModelFor != nil {
		if m := i.opts.ModelFor(req.Task); m != "" {
			return m
		}
	}
	return "default"
}

func labelTask(t string) string {
	if t == "" {
		return "unknown"
	}
	return t
}

type callRecord struct {
	Task, Provider, Model, Status string
	InputTokens, OutputTokens     int
	CostUSD                       float64
	LatencyMS                     int
	Error                         *string
}

func (i *instrumented) countToday(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := i.opts.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT count(*) FROM llm_calls WHERE user_id = $1 AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`,
			userID).Scan(&n)
	})
	return n, err
}

func (i *instrumented) record(ctx context.Context, userID uuid.UUID, r callRecord) error {
	return i.opts.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO llm_calls (user_id, task, provider, model, status, input_tokens, output_tokens, cost_usd, latency_ms, error)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			userID, r.Task, r.Provider, r.Model, r.Status, r.InputTokens, r.OutputTokens, r.CostUSD, r.LatencyMS, r.Error)
		return err
	})
}

// countsAsFailure reports whether an error should trip the breaker: provider/transport failures count;
// caller cancellations, refusals, quota errors and non-retryable 4xx request errors do not.
func countsAsFailure(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	if errors.Is(err, ErrRefusal) || errors.Is(err, ErrQuotaExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	if code := statusCode(err); code >= 400 && code < 500 && code != 408 && code != 429 {
		return false
	}
	return true
}

func statusCode(err error) int {
	var ae *anthropic.Error
	if errors.As(err, &ae) {
		return ae.StatusCode
	}
	var oe *openai.Error
	if errors.As(err, &oe) {
		return oe.StatusCode
	}
	return 0
}

// breaker is a minimal consecutive-failure circuit breaker. After threshold consecutive failures it
// rejects calls for cooldown, then lets calls through again (a failure re-opens it immediately).
type breaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	failures  int
	openUntil time.Time
}

func (b *breaker) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !now.Before(b.openUntil)
}

func (b *breaker) failure(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	if b.failures >= b.threshold {
		b.openUntil = now.Add(b.cooldown)
	}
}

func (b *breaker) success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
	b.openUntil = time.Time{}
}
