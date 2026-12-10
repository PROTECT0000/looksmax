package llm

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey int

const (
	callerKey ctxKey = iota
	tuningKey
)

// Caller identifies who an LLM call is made for; the instrumented client uses it for quota, usage and tracing.
type Caller struct {
	UserID uuid.UUID
	RunID  *uuid.UUID // set when the call belongs to an agent run
}

func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey, c)
}

func CallerFrom(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey).(Caller)
	return c, ok
}

// Tuning trades depth for speed for every LLM call made with the context (e.g. the onboarding baseline, where the
// user is waiting on a progress screen).
type Tuning struct {
	// Fast asks for faster output where the provider and model support it (Anthropic speed "fast", billed at a
	// higher rate). Unsupported providers and models ignore it.
	Fast bool
	// MaxEffort caps the effort of each request; a request without an explicit effort gets this value.
	MaxEffort Effort
}

func WithTuning(ctx context.Context, t Tuning) context.Context {
	return context.WithValue(ctx, tuningKey, t)
}

func TuningFrom(ctx context.Context) (Tuning, bool) {
	t, ok := ctx.Value(tuningKey).(Tuning)
	return t, ok
}

var effortRank = map[Effort]int{EffortLow: 1, EffortMedium: 2, EffortHigh: 3, EffortXHigh: 4, EffortMax: 5}

// applyTuning returns req adjusted by the context's Tuning, if any.
func applyTuning(ctx context.Context, req Request) Request {
	t, ok := TuningFrom(ctx)
	if !ok {
		return req
	}
	if t.Fast {
		req.Fast = true
	}
	if t.MaxEffort != "" && (req.Effort == "" || effortRank[req.Effort] > effortRank[t.MaxEffort]) {
		req.Effort = t.MaxEffort
	}
	return req
}
