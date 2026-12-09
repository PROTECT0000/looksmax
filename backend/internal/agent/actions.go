package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"looksmax/internal/metrics"
)

const actionTimeout = 30 * time.Second

// DecideAction approves or rejects a pending action. The action is locked and moved out of "pending" in
// one user transaction (so it can be decided only once); on approval the registered ActionExecutor runs
// deterministically (never the LLM) and the outcome is stored as "applied" or "failed".
//
// Returns ErrActionNotFound / ErrActionNotPending for invalid transitions. An executor failure is not a Go
// error: it returns status "failed" with result {"error": ...}.
func (r *runner) DecideAction(ctx context.Context, userID uuid.UUID, actionID uuid.UUID, approve bool) (string, any, error) {
	decision := "rejected"
	if approve {
		decision = "approved"
	}
	a, err := r.store.ClaimPendingAction(ctx, userID, actionID, decision)
	if err != nil {
		return "", nil, err
	}
	if !approve {
		metrics.PendingActions.WithLabelValues(a.Kind, "rejected").Inc()
		return "rejected", nil, nil
	}

	exec, ok := r.deps.Registry.Action(a.Kind)
	if !ok {
		return r.completeAction(ctx, a, nil, fmt.Errorf("no executor registered for action kind %q", a.Kind))
	}
	env := ToolEnv{UserID: userID, ConversationID: a.ConversationID, DB: r.deps.DB, Logger: r.log.With("action_id", a.ID, "kind", a.Kind)}
	if a.RunID != nil {
		env.RunID = *a.RunID
	}
	ectx, cancel := context.WithTimeout(context.WithoutCancel(ctx), actionTimeout)
	defer cancel()
	result, err := runExecutor(ectx, exec, env, a.Payload)
	return r.completeAction(ctx, a, result, err)
}

func (r *runner) completeAction(ctx context.Context, a PendingAction, result any, execErr error) (string, any, error) {
	status := "applied"
	if execErr != nil {
		status = "failed"
		result = map[string]any{"error": execErr.Error()}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		raw, _ = json.Marshal(map[string]any{"error": "result not serializable: " + err.Error()})
	}
	if err := r.store.CompletePendingAction(context.WithoutCancel(ctx), a.UserID, a.ID, status, raw); err != nil {
		return "", nil, fmt.Errorf("agent: store action outcome: %w", err)
	}
	metrics.PendingActions.WithLabelValues(a.Kind, status).Inc()
	if execErr != nil {
		r.log.Warn("agent: action failed", "action_id", a.ID, "kind", a.Kind, "err", execErr)
	}
	return status, result, nil
}

func runExecutor(ctx context.Context, exec ActionExecutor, env ToolEnv, payload json.RawMessage) (result any, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error")
			env.Logger.Error("agent: action executor panicked", "panic", p)
		}
	}()
	return exec(ctx, env, payload)
}
