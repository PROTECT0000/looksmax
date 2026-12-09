package llm

import (
	"context"

	"github.com/google/uuid"
)

type ctxKey int

const callerKey ctxKey = iota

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
