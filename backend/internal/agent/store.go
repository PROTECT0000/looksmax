package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
)

// Store persists run traces, pending actions and undo entries. Every method is scoped to one user
// (the Postgres implementation runs each call in db.WithUserTx).
type Store interface {
	CreateRun(ctx context.Context, r RunRecord) error
	FinishRun(ctx context.Context, r RunRecord) error
	AddStep(ctx context.Context, s StepRecord) error
	CreatePendingAction(ctx context.Context, a PendingAction) (uuid.UUID, error)
	CreateUndo(ctx context.Context, u UndoEntry) (uuid.UUID, error)
	// ClaimPendingAction locks a pending action and moves it to decision ("approved" or "rejected").
	// It returns ErrActionNotFound or ErrActionNotPending when the transition is not allowed.
	ClaimPendingAction(ctx context.Context, userID, actionID uuid.UUID, decision string) (PendingAction, error)
	// CompletePendingAction stores the executor outcome ("applied" or "failed").
	CompletePendingAction(ctx context.Context, userID, actionID uuid.UUID, status string, result json.RawMessage) error
}

var (
	ErrActionNotFound   = errors.New("agent: pending action not found")
	ErrActionNotPending = errors.New("agent: action is not pending")
)

// RunRecord mirrors a row of agent_runs.
type RunRecord struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Profile        string
	ConversationID *uuid.UUID
	Status         string
	Model          string
	PromptVersion  string
	Steps          int
	InputTokens    int
	OutputTokens   int
	CostUSD        float64
	LatencyMS      int
	SafetyFlags    []string
	Error          string
}

// StepRecord mirrors a row of agent_steps. Input/Output are JSON, already truncated by the runner.
type StepRecord struct {
	RunID        uuid.UUID
	UserID       uuid.UUID
	Index        int
	Kind         string // llm | tool
	Name         string
	Input        json.RawMessage
	Output       json.RawMessage
	Status       string // ok | error | invalid_input | timeout | pending_approval
	LatencyMS    int
	InputTokens  int
	OutputTokens int
	Error        string
}

// PendingAction mirrors a row of pending_actions.
type PendingAction struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	ConversationID *uuid.UUID
	RunID          *uuid.UUID
	Kind           string
	Summary        string
	Payload        json.RawMessage
	Status         string
	Result         json.RawMessage
}

// UndoEntry mirrors a row of undo_entries.
type UndoEntry struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Kind     string
	TargetID uuid.UUID
	Payload  json.RawMessage
}

// ---- Postgres ----

type pgStore struct{ db *db.DB }

// NewPostgresStore returns the Store backed by agent_runs, agent_steps, pending_actions and undo_entries.
func NewPostgresStore(d *db.DB) Store { return &pgStore{db: d} }

func nullText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func jsonOrNil(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

func (s *pgStore) CreateRun(ctx context.Context, r RunRecord) error {
	return s.db.WithUserTx(ctx, r.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO agent_runs (id, user_id, profile, conversation_id, status, model, prompt_version)
			VALUES ($1, $2, $3, $4, 'running', $5, $6)`,
			r.ID, r.UserID, r.Profile, r.ConversationID, nullText(r.Model), nullText(r.PromptVersion))
		return err
	})
}

func (s *pgStore) FinishRun(ctx context.Context, r RunRecord) error {
	flags := r.SafetyFlags
	if flags == nil {
		flags = []string{}
	}
	return s.db.WithUserTx(ctx, r.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE agent_runs SET status = $2, model = COALESCE($3, model), prompt_version = COALESCE($4, prompt_version),
			steps = $5, input_tokens = $6, output_tokens = $7, cost_usd = $8, latency_ms = $9, safety_flags = $10, error = $11, finished_at = now()
			WHERE id = $1`,
			r.ID, r.Status, nullText(r.Model), nullText(r.PromptVersion), r.Steps, r.InputTokens, r.OutputTokens, r.CostUSD, r.LatencyMS, flags, nullText(r.Error))
		return err
	})
}

func (s *pgStore) AddStep(ctx context.Context, st StepRecord) error {
	return s.db.WithUserTx(ctx, st.UserID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO agent_steps (run_id, user_id, step_index, kind, name, input, output, status, latency_ms, input_tokens, output_tokens, error)
			VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10, $11, $12)`,
			st.RunID, st.UserID, st.Index, st.Kind, st.Name, jsonOrNil(st.Input), jsonOrNil(st.Output), st.Status, st.LatencyMS,
			st.InputTokens, st.OutputTokens, nullText(st.Error))
		return err
	})
}

func (s *pgStore) CreatePendingAction(ctx context.Context, a PendingAction) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.db.WithUserTx(ctx, a.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO pending_actions (user_id, conversation_id, run_id, kind, summary, payload)
			VALUES ($1, $2, $3, $4, $5, $6::jsonb) RETURNING id`,
			a.UserID, a.ConversationID, a.RunID, a.Kind, a.Summary, string(a.Payload)).Scan(&id)
	})
	return id, err
}

func (s *pgStore) CreateUndo(ctx context.Context, u UndoEntry) (uuid.UUID, error) {
	payload := u.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}
	var id uuid.UUID
	err := s.db.WithUserTx(ctx, u.UserID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO undo_entries (user_id, kind, target_id, payload) VALUES ($1, $2, $3, $4::jsonb) RETURNING id`,
			u.UserID, u.Kind, u.TargetID, string(payload)).Scan(&id)
	})
	return id, err
}

func (s *pgStore) ClaimPendingAction(ctx context.Context, userID, actionID uuid.UUID, decision string) (PendingAction, error) {
	var a PendingAction
	err := s.db.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		var payload []byte
		err := tx.QueryRow(ctx, `SELECT id, user_id, conversation_id, run_id, kind, summary, payload, status
			FROM pending_actions WHERE id = $1 FOR UPDATE`, actionID).
			Scan(&a.ID, &a.UserID, &a.ConversationID, &a.RunID, &a.Kind, &a.Summary, &payload, &a.Status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrActionNotFound
		}
		if err != nil {
			return err
		}
		a.Payload = payload
		if a.Status != "pending" {
			return fmt.Errorf("%w (status %s)", ErrActionNotPending, a.Status)
		}
		if _, err := tx.Exec(ctx, `UPDATE pending_actions SET status = $2, decided_at = now() WHERE id = $1`, actionID, decision); err != nil {
			return err
		}
		a.Status = decision
		return nil
	})
	return a, err
}

func (s *pgStore) CompletePendingAction(ctx context.Context, userID, actionID uuid.UUID, status string, result json.RawMessage) error {
	return s.db.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE pending_actions SET status = $2, result = $3::jsonb WHERE id = $1`, actionID, status, jsonOrNil(result))
		return err
	})
}

// ---- in-memory (tests, evals) ----

// MemStore is an in-memory Store for tests and the eval harness.
type MemStore struct {
	mu      sync.Mutex
	runs    map[uuid.UUID]RunRecord
	steps   []StepRecord
	actions map[uuid.UUID]PendingAction
	order   []uuid.UUID
	undos   []UndoEntry
}

func NewMemStore() *MemStore {
	return &MemStore{runs: map[uuid.UUID]RunRecord{}, actions: map[uuid.UUID]PendingAction{}}
}

func (m *MemStore) CreateRun(_ context.Context, r RunRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.Status = "running"
	m.runs[r.ID] = r
	return nil
}

func (m *MemStore) FinishRun(_ context.Context, r RunRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.runs[r.ID]; !ok {
		return fmt.Errorf("memstore: unknown run %s", r.ID)
	}
	m.runs[r.ID] = r
	return nil
}

func (m *MemStore) AddStep(_ context.Context, s StepRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.steps = append(m.steps, s)
	return nil
}

func (m *MemStore) CreatePendingAction(_ context.Context, a PendingAction) (uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a.ID = uuid.New()
	a.Status = "pending"
	m.actions[a.ID] = a
	m.order = append(m.order, a.ID)
	return a.ID, nil
}

func (m *MemStore) CreateUndo(_ context.Context, u UndoEntry) (uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u.ID = uuid.New()
	m.undos = append(m.undos, u)
	return u.ID, nil
}

func (m *MemStore) ClaimPendingAction(_ context.Context, userID, actionID uuid.UUID, decision string) (PendingAction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.actions[actionID]
	if !ok || a.UserID != userID {
		return PendingAction{}, ErrActionNotFound
	}
	if a.Status != "pending" {
		return a, fmt.Errorf("%w (status %s)", ErrActionNotPending, a.Status)
	}
	a.Status = decision
	m.actions[actionID] = a
	return a, nil
}

func (m *MemStore) CompletePendingAction(_ context.Context, userID, actionID uuid.UUID, status string, result json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.actions[actionID]
	if !ok || a.UserID != userID {
		return ErrActionNotFound
	}
	a.Status = status
	a.Result = result
	m.actions[actionID] = a
	return nil
}

// Run returns a stored run.
func (m *MemStore) Run(id uuid.UUID) (RunRecord, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	return r, ok
}

// Steps returns all stored steps in insertion order.
func (m *MemStore) Steps() []StepRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]StepRecord(nil), m.steps...)
}

// PendingActions returns all actions in creation order.
func (m *MemStore) PendingActions() []PendingAction {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PendingAction, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.actions[id])
	}
	return out
}

// Undos returns all undo entries.
func (m *MemStore) Undos() []UndoEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]UndoEntry(nil), m.undos...)
}
