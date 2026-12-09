// Package memory is the coach's long-term memory: save (dedupe/supersede by similarity), recall ranked by
// similarity × recency × importance, user-controlled edit/delete, and an extractor job for idle conversations.
package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/ai/pipelines"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/vectorsearch"
)

const (
	JobExtract    = "memory_extract"
	UndoMemory    = "memory"
	SupersedeSim  = 0.9
	IdleBeforeRun = 10 * time.Minute
)

var Kinds = []string{"preference", "constraint", "goal", "insight", "event"}

type Service struct {
	DB     *db.DB
	LLM    llm.Client
	Search *vectorsearch.Searcher
	Log    *slog.Logger
}

type Memory struct {
	ID         uuid.UUID       `json:"id"`
	Kind       string          `json:"kind"`
	Content    string          `json:"content"`
	Importance int             `json:"importance"`
	Source     json.RawMessage `json:"source"`
	CreatedAt  time.Time       `json:"created_at"`
}

const cols = `id, kind, content, importance, source, created_at`

func collect(rows pgx.Rows, err error) ([]Memory, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		var imp int16
		if err := rows.Scan(&m.ID, &m.Kind, &m.Content, &imp, &m.Source, &m.CreatedAt); err != nil {
			return nil, err
		}
		m.Importance = int(imp)
		out = append(out, m)
	}
	return out, rows.Err()
}

// ActiveTx lists non-deleted, non-superseded memories.
func ActiveTx(ctx context.Context, tx pgx.Tx, limit int) ([]Memory, error) {
	return collect(tx.Query(ctx, `SELECT `+cols+` FROM user_memories WHERE deleted_at IS NULL AND superseded_by IS NULL
		ORDER BY importance DESC, updated_at DESC LIMIT $1`, limit))
}

// RecallScore ranks a memory: similarity × recency decay (half-life 120 days, floor 0.35) × importance weight.
func RecallScore(similarity float64, age time.Duration, importance int) float64 {
	days := age.Hours() / 24
	recency := math.Max(0.35, math.Pow(0.5, days/120))
	imp := 0.6 + 0.1*float64(importance) // 0.7 .. 1.1
	return similarity * recency * imp
}

// Validate checks kind/content/importance.
func Validate(kind, content string, importance int) error {
	errs := kit.Errs{}
	errs.Check(kit.OneOf(kind, Kinds...), "kind", "must be preference, constraint, goal, insight or event")
	errs.Check(strings.TrimSpace(content) != "" && len([]rune(content)) <= 300, "content", "required, max 300 characters")
	errs.Check(importance >= 1 && importance <= 5, "importance", "must be 1-5")
	return errs.Err()
}

// SaveResult describes what Save did.
type SaveResult struct {
	ID           uuid.UUID  `json:"id"`
	Created      bool       `json:"created"`
	SupersededID *uuid.UUID `json:"superseded_id,omitempty"`
}

// SaveTx stores a memory. Identical normalized text refreshes the existing memory; a near-duplicate
// (similarity > 0.9) supersedes the older one.
func (s *Service) SaveTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, kind, content string, importance int, source map[string]any) (SaveResult, error) {
	content = strings.TrimSpace(content)
	if err := Validate(kind, content, importance); err != nil {
		return SaveResult{}, err
	}
	active, err := ActiveTx(ctx, tx, 500)
	if err != nil {
		return SaveResult{}, err
	}
	norm := kit.NormalizeText(content)
	for _, m := range active {
		if kit.NormalizeText(m.Content) == norm {
			_, err := tx.Exec(ctx, `UPDATE user_memories SET importance = greatest(importance, $2), updated_at = now() WHERE id = $1`, m.ID, importance)
			return SaveResult{ID: m.ID}, err
		}
	}
	emb, err := s.Search.EmbedQuery(ctx, MemoryEmbeddingText(kind, content))
	if err != nil {
		s.Log.Warn("embed memory", "err", err)
		emb = nil
	}
	var dup *uuid.UUID
	if emb != nil {
		var id uuid.UUID
		var sim float64
		err := tx.QueryRow(ctx, `SELECT id, 1 - (embedding <=> $1) FROM user_memories WHERE deleted_at IS NULL AND superseded_by IS NULL
			AND embedding IS NOT NULL ORDER BY embedding <=> $1 LIMIT 1`, *emb).Scan(&id, &sim)
		if err == nil && sim > SupersedeSim {
			dup = &id
		}
	} else {
		best, bestID := 0.0, uuid.Nil
		for _, m := range active {
			if sim := vectorsearch.TrigramSimilarity(content, m.Content); sim > best {
				best, bestID = sim, m.ID
			}
		}
		if best > SupersedeSim {
			dup = &bestID
		}
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO user_memories (user_id, kind, content, importance, source, embedding) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		uid, kind, content, importance, kit.JSONB(source), emb).Scan(&id); err != nil {
		return SaveResult{}, err
	}
	if dup != nil {
		if _, err := tx.Exec(ctx, `UPDATE user_memories SET superseded_by = $2, updated_at = now() WHERE id = $1`, *dup, id); err != nil {
			return SaveResult{}, err
		}
	}
	return SaveResult{ID: id, Created: true, SupersededID: dup}, nil
}

// MemoryEmbeddingText matches vectorsearch.MemoryText.
func MemoryEmbeddingText(kind, content string) string { return vectorsearch.MemoryText(kind, content) }

// Recalled is a memory with its ranking score.
type Recalled struct {
	Memory
	Score float64 `json:"score"`
}

// RecallTx returns memories relevant to query (or the most important ones when query is empty).
func (s *Service) RecallTx(ctx context.Context, tx pgx.Tx, query string, limit int) ([]Recalled, error) {
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	now := time.Now()
	if strings.TrimSpace(query) == "" {
		ms, err := ActiveTx(ctx, tx, limit)
		out := make([]Recalled, len(ms))
		for i, m := range ms {
			out[i] = Recalled{m, kit.Round2(RecallScore(1, now.Sub(m.CreatedAt), m.Importance))}
		}
		return out, err
	}
	hits, err := s.Search.Search(ctx, tx, vectorsearch.Memories, vectorsearch.Query{Text: query, Limit: limit * 3, MinTrigram: 0.2})
	if err != nil {
		return nil, err
	}
	ms, err := collect(tx.Query(ctx, `SELECT `+cols+` FROM user_memories WHERE id = ANY($1)`, vectorsearch.IDs(hits)))
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID]Memory{}
	for _, m := range ms {
		by[m.ID] = m
	}
	var out []Recalled
	for _, h := range hits {
		m, ok := by[h.ID]
		if !ok {
			continue
		}
		sim := h.Similarity()
		if sim == 0 {
			sim = 0.5 // matched by full-text only
		}
		out = append(out, Recalled{m, kit.Round2(RecallScore(sim, now.Sub(m.CreatedAt), m.Importance))})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []Recalled{}
	}
	return out, nil
}

// ForgetTx soft-deletes a memory and restores memories it had superseded.
func ForgetTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE user_memories SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	_, err = tx.Exec(ctx, `UPDATE user_memories SET superseded_by = NULL, updated_at = now() WHERE superseded_by = $1 AND deleted_at IS NULL`, id)
	return err
}

// ScheduleExtraction (re)schedules the extractor for a conversation IdleBeforeRun from now.
func ScheduleExtraction(ctx context.Context, tx pgx.Tx, uid, convID uuid.UUID) error {
	runAt := time.Now().Add(IdleBeforeRun)
	tag, err := tx.Exec(ctx, `UPDATE jobs SET run_at = $2, updated_at = now() WHERE kind = $1 AND status = 'queued' AND payload->>'conversation_id' = $3`,
		JobExtract, runAt, convID.String())
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO jobs (user_id, kind, payload, run_at) VALUES ($1, $2, $3, $4)`,
		uid, JobExtract, kit.JSONB(map[string]any{"conversation_id": convID}), runAt)
	return err
}

type extracted struct {
	Kind       string `json:"kind" jsonschema:"enum=preference,enum=constraint,enum=goal,enum=insight,enum=event"`
	Content    string `json:"content" jsonschema:"description=One durable fact in third person in the output language\\, max 200 characters"`
	Importance int    `json:"importance" jsonschema:"description=1-5"`
}

type extractOut struct {
	Memories []extracted `json:"memories"`
}

func validateExtract(o *extractOut) error {
	if len(o.Memories) > 10 {
		return errors.New("at most 10 memories")
	}
	for i, m := range o.Memories {
		if err := Validate(m.Kind, m.Content, m.Importance); err != nil {
			return fmt.Errorf("memory %d: %v", i, err)
		}
	}
	return nil
}

// Extract is the memory_extract job handler.
func (s *Service) Extract(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	var in struct {
		ConversationID uuid.UUID `json:"conversation_id"`
	}
	if err := job.Decode(&in); err != nil {
		return nil, err
	}
	uid := job.UserID
	var (
		updated  time.Time
		extFrom  *time.Time
		lines    []string
		existing []Memory
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT updated_at, memory_extracted_at FROM conversations WHERE id = $1`, in.ConversationID).Scan(&updated, &extFrom); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT role, content FROM messages WHERE conversation_id = $1 AND ($2::timestamptz IS NULL OR created_at > $2)
			ORDER BY seq DESC LIMIT 60`, in.ConversationID, extFrom)
		if err != nil {
			return err
		}
		for rows.Next() {
			var role string
			var raw []byte
			if err := rows.Scan(&role, &raw); err != nil {
				rows.Close()
				return err
			}
			var m llm.Message
			if json.Unmarshal(raw, &m) == nil {
				if t := strings.TrimSpace(m.Text()); t != "" && !strings.HasPrefix(t, "<user_context>") {
					lines = append([]string{role + ": " + kit.Truncate(stripContext(t), 800)}, lines...)
				}
			}
		}
		rows.Close()
		existing, err = ActiveTx(ctx, tx, 40)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]any{"skipped": "conversation deleted"}, nil
	}
	if err != nil {
		return nil, err
	}
	if time.Since(updated) < IdleBeforeRun-time.Minute {
		// Still active: ScheduleExtraction pushed a newer run; nothing to do now.
		return map[string]any{"skipped": "conversation active"}, nil
	}
	if len(lines) == 0 {
		return map[string]any{"saved": 0}, nil
	}
	var known []string
	for _, m := range existing {
		known = append(known, "- "+m.Kind+": "+m.Content)
	}
	var out extractOut
	_, err = pipelines.Structured(ctx, s.LLM, pipelines.Call{Task: "memory_extract", Prompt: "memory_extract", Locale: job.Locale,
		Data: map[string]any{"Known": strings.Join(known, "\n")},
		User: llm.UserText("<conversation>\n" + strings.Join(lines, "\n") + "\n</conversation>"), MaxTokens: 2000, Effort: llm.EffortLow,
	}, &out, validateExtract)
	if err != nil {
		return nil, err
	}
	saved := 0
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		for _, m := range out.Memories {
			r, err := s.SaveTx(ctx, tx, uid, m.Kind, m.Content, m.Importance, map[string]any{"type": "extractor", "conversation_id": in.ConversationID})
			if err != nil {
				return err
			}
			if r.Created {
				saved++
			}
		}
		_, err := tx.Exec(ctx, `UPDATE conversations SET memory_extracted_at = now() WHERE id = $1`, in.ConversationID)
		return err
	})
	return map[string]any{"saved": saved}, err
}

func stripContext(t string) string {
	if i := strings.Index(t, "</user_context>"); i >= 0 {
		return strings.TrimSpace(t[i+len("</user_context>"):])
	}
	return t
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

func (s *Service) Routes(r chi.Router) {
	r.Get("/memories", httpx.Handler(s.list))
	r.Patch("/memories/{id}", httpx.Handler(s.patch))
	r.Delete("/memories/{id}", httpx.Handler(s.delete))
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	var out []Memory
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = collect(tx.Query(r.Context(), `SELECT `+cols+` FROM user_memories WHERE deleted_at IS NULL AND superseded_by IS NULL ORDER BY created_at DESC`))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) patch(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Content    *string `json:"content"`
		Importance *int    `json:"importance"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	errs := kit.Errs{}
	if in.Content != nil {
		*in.Content = strings.TrimSpace(*in.Content)
		errs.Check(*in.Content != "" && len([]rune(*in.Content)) <= 300, "content", "required, max 300 characters")
	}
	errs.Check(in.Importance == nil || (*in.Importance >= 1 && *in.Importance <= 5), "importance", "must be 1-5")
	if err := errs.Err(); err != nil {
		return err
	}
	var m []Memory
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `UPDATE user_memories SET content = coalesce($2, content), importance = coalesce($3, importance),
			embedding = CASE WHEN $2::text IS NULL OR $2 = content THEN embedding END,
			source = CASE WHEN $2::text IS NULL THEN source ELSE source || '{"edited_by_user": true}'::jsonb END, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL`, id, in.Content, in.Importance)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		m, err = collect(tx.Query(r.Context(), `SELECT `+cols+` FROM user_memories WHERE id = $1`, id))
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, m[0])
	return nil
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error { return ForgetTx(r.Context(), tx, id) })
	if err != nil {
		return kit.NotFound(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------------------------------------------------------------------
// Tools
// ---------------------------------------------------------------------------

type recallIn struct {
	Query string `json:"query" jsonschema:"description=What to look for; empty returns the most important memories"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max results (default 8)"`
}

type saveIn struct {
	Kind       string `json:"kind" jsonschema:"enum=preference,enum=constraint,enum=goal,enum=insight,enum=event"`
	Content    string `json:"content" jsonschema:"description=One durable fact in third person in the user's language\\, max 200 characters\\, e.g. Is lactose intolerant"`
	Importance int    `json:"importance" jsonschema:"description=1-5\\, 5 = must always be considered"`
}

type forgetIn struct {
	MemoryID string `json:"memory_id,omitempty" jsonschema:"description=Id from recall_memories"`
	Query    string `json:"query,omitempty" jsonschema:"description=Description of the memory to forget when the id is unknown"`
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "recall_memories", Label: "Remembering what you told me", Kind: agent.KindRead,
			Description: "Recall long-term memories about the user (preferences, constraints, goals, insights, events), ranked by relevance, recency and importance."},
			func(ctx context.Context, env agent.ToolEnv, in recallIn) (agent.ToolResult, error) {
				var out []Recalled
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var err error
					out, err = s.RecallTx(ctx, tx, in.Query, in.Limit)
					return err
				})
				return agent.ToolResult{Content: map[string]any{"memories": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "save_memory", Label: "Saving to memory", Kind: agent.KindWrite, Approval: agent.ApprovalAuto,
			Description: "Save a durable fact about the user for future conversations. Near-duplicates replace older memories. The user can undo and manage memories in Settings."},
			func(ctx context.Context, env agent.ToolEnv, in saveIn) (agent.ToolResult, error) {
				if err := Validate(in.Kind, in.Content, in.Importance); err != nil {
					return agent.ToolResult{}, fmt.Errorf("%w: %v", agent.ErrInvalidInput, err)
				}
				var res SaveResult
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					src := map[string]any{"type": "chat"}
					if env.ConversationID != nil {
						src["conversation_id"] = *env.ConversationID
					}
					var err error
					res, err = s.SaveTx(ctx, tx, env.UserID, in.Kind, in.Content, in.Importance, src)
					return err
				})
				if err != nil {
					return agent.ToolResult{}, err
				}
				tr := agent.ToolResult{Content: res}
				if res.Created {
					tr.Undo = &agent.UndoRef{Kind: UndoMemory, TargetID: res.ID}
				}
				return tr, nil
			}),
		agent.NewTool(agent.Spec{Name: "forget_memory", Label: "Forgetting that", Kind: agent.KindWrite, Approval: agent.ApprovalAuto,
			Description: "Forget a memory when the user asks (by id, or by describing it)."},
			func(ctx context.Context, env agent.ToolEnv, in forgetIn) (agent.ToolResult, error) {
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var id uuid.UUID
					var content string
					if in.MemoryID != "" {
						var err error
						if id, err = uuid.Parse(in.MemoryID); err != nil {
							return fmt.Errorf("%w: memory_id must be a UUID", agent.ErrInvalidInput)
						}
					} else {
						rec, err := s.RecallTx(ctx, tx, in.Query, 1)
						if err != nil {
							return err
						}
						if len(rec) == 0 || strings.TrimSpace(in.Query) == "" {
							out = map[string]any{"forgotten": false, "reason": "no matching memory"}
							return nil
						}
						id, content = rec[0].ID, rec[0].Content
					}
					if err := ForgetTx(ctx, tx, id); err != nil {
						if errors.Is(err, pgx.ErrNoRows) {
							out = map[string]any{"forgotten": false, "reason": "memory not found"}
							return nil
						}
						return err
					}
					out = map[string]any{"forgotten": true, "memory_id": id, "content": content}
					return nil
				})
				return agent.ToolResult{Content: out}, err
			}),
	}
}

// Register adds memory tools and the memory undo executor.
func (s *Service) Register(reg *agent.Registry) {
	reg.Register(s.Tools()...)
	reg.RegisterUndo(UndoMemory, func(ctx context.Context, env agent.ToolEnv, id uuid.UUID) error {
		return env.Tx(ctx, func(tx pgx.Tx) error { return ForgetTx(ctx, tx, id) })
	})
}
