// Package coach persists coach conversations and streams agent runs over SSE. History is append-only and
// replayed unchanged (opaque provider blocks included); long threads continue in a new conversation seeded
// with a summary.
package coach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/memory"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/plan"
	"looksmax/internal/vectorsearch"
)

const (
	MaxHistoryMessages = 60
	MaxHistoryTokens   = 60000
	MaxPhotos          = 4
)

type Service struct {
	DB       *db.DB
	LLM      llm.Client
	Media    *media.Service
	Registry *agent.Registry
	// Runner returns the agent runner (set by the integrator after agent.NewRunner).
	Runner  func() agent.Runner
	Tracker analytics.Tracker
	Log     *slog.Logger
	// Summarize condenses history for continuation threads (default agent.Summarize).
	Summarize func(ctx context.Context, c llm.Client, msgs []llm.Message, locale string) (string, error)
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) Routes(r chi.Router) {
	r.Get("/coach/conversations", httpx.Handler(s.listConversations))
	r.Post("/coach/conversations", httpx.Handler(s.createConversation))
	r.Delete("/coach/conversations/{id}", httpx.Handler(s.deleteConversation))
	r.Get("/coach/conversations/{id}/messages", httpx.Handler(s.listMessages))
	r.Post("/coach/conversations/{id}/messages", s.postMessage) // SSE
	r.Post("/coach/actions/{id}", httpx.Handler(s.decide))
	r.Post("/coach/undo", httpx.Handler(s.undo))
}

type Conversation struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Service) listConversations(w http.ResponseWriter, r *http.Request) error {
	out := []Conversation{}
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT id, title, updated_at FROM conversations WHERE status = 'open' ORDER BY updated_at DESC LIMIT 100`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Conversation
			if err := rows.Scan(&c.ID, &c.Title, &c.UpdatedAt); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) createConversation(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var id uuid.UUID
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `INSERT INTO conversations (user_id) VALUES ($1) RETURNING id`, uid).Scan(&id)
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
	return nil
}

// displayData is stored in messages.display.
type displayData struct {
	Text     string          `json:"text,omitempty"`
	PhotoIDs []uuid.UUID     `json:"photo_ids,omitempty"`
	Displays []agent.Display `json:"displays,omitempty"`
}

type MessageView struct {
	ID        uuid.UUID       `json:"id"`
	Role      string          `json:"role"`
	Text      string          `json:"text"`
	Photos    []media.Photo   `json:"photos,omitempty"`
	Displays  []agent.Display `json:"displays"`
	CreatedAt time.Time       `json:"created_at"`
}

type storedMessage struct {
	id        uuid.UUID
	role      string
	msg       llm.Message
	display   *displayData
	runID     *uuid.UUID
	createdAt time.Time
	size      int
}

func loadMessagesTx(ctx context.Context, tx pgx.Tx, convID uuid.UUID) ([]storedMessage, error) {
	rows, err := tx.Query(ctx, `SELECT id, role, content, display, run_id, created_at FROM messages WHERE conversation_id = $1 ORDER BY seq`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []storedMessage
	for rows.Next() {
		var m storedMessage
		var content, display []byte
		if err := rows.Scan(&m.id, &m.role, &content, &display, &m.runID, &m.createdAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(content, &m.msg); err != nil {
			return nil, fmt.Errorf("decode message %s: %w", m.id, err)
		}
		m.size = len(content)
		if len(display) > 0 && string(display) != "null" {
			var d displayData
			if json.Unmarshal(display, &d) == nil {
				m.display = &d
			}
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Views converts stored messages into chat bubbles: user messages with a display, and one assistant bubble per run.
func Views(msgs []storedMessage) []MessageView {
	out := []MessageView{}
	var cur *MessageView
	var curRun *uuid.UUID
	flush := func() {
		if cur != nil {
			cur.Text = strings.TrimSpace(cur.Text)
			out = append(out, *cur)
			cur, curRun = nil, nil
		}
	}
	for _, m := range msgs {
		if m.role == "user" {
			if m.display == nil {
				continue // tool results
			}
			flush()
			out = append(out, MessageView{ID: m.id, Role: "user", Text: m.display.Text, Displays: []agent.Display{}, CreatedAt: m.createdAt,
				Photos: photoStubs(m.display.PhotoIDs)})
			continue
		}
		sameRun := cur != nil && ((curRun == nil && m.runID == nil) || (curRun != nil && m.runID != nil && *curRun == *m.runID))
		if !sameRun {
			flush()
			cur = &MessageView{Role: "assistant", Displays: []agent.Display{}, CreatedAt: m.createdAt}
			curRun = m.runID
		}
		if t := m.msg.Text(); t != "" {
			if cur.Text != "" {
				cur.Text += "\n\n"
			}
			cur.Text += t
		}
		cur.ID = m.id
		if m.display != nil {
			cur.Displays = append(cur.Displays, m.display.Displays...)
		}
	}
	flush()
	return out
}

func photoStubs(ids []uuid.UUID) []media.Photo {
	if len(ids) == 0 {
		return nil
	}
	out := make([]media.Photo, len(ids))
	for i, id := range ids {
		out[i] = media.Photo{ID: id}
	}
	return out
}

func (s *Service) listMessages(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var msgs []storedMessage
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM conversations WHERE id = $1)`, id).Scan(&exists); err != nil || !exists {
			return pgx.ErrNoRows
		}
		var err error
		msgs, err = loadMessagesTx(r.Context(), tx, id)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	views := Views(msgs)
	for i := range views {
		for j, p := range views[i].Photos {
			if full, err := s.Media.Get(r.Context(), uid, p.ID); err == nil {
				views[i].Photos[j] = full
			}
		}
	}
	httpx.JSON(w, http.StatusOK, views)
	return nil
}

// EstimateTokens approximates history size (JSON bytes / 4; images are stored without data).
func EstimateTokens(msgs []storedMessage) int {
	n := 0
	for _, m := range msgs {
		n += m.size / 4
		for _, b := range m.msg.Blocks {
			if b.Type == llm.BlockImage {
				n += 1600
			}
		}
	}
	return n
}

// NeedsContinuation reports whether a thread is too long to replay.
func NeedsContinuation(count, tokens int) bool {
	return count > MaxHistoryMessages || tokens > MaxHistoryTokens
}

// stripImageData drops inline bytes so only StorageKey is persisted.
func stripImageData(m llm.Message) llm.Message {
	cp := llm.Message{Role: m.Role, Blocks: make([]llm.Block, len(m.Blocks))}
	for i, b := range m.Blocks {
		if b.Type == llm.BlockImage && b.Image != nil {
			img := *b.Image
			img.Data = nil
			b.Image = &img
		}
		cp.Blocks[i] = b
	}
	return cp
}

type postIn struct {
	// Mode is "instant" for a fast, tool-free answer; anything else is the normal coach.
	Mode string `json:"mode,omitempty"`
	Text     string      `json:"text"`
	PhotoIDs []uuid.UUID `json:"photo_ids"`
}

type convState struct {
	id      uuid.UUID
	title   string
	summary string
	history []llm.Message
	nextSeq int
}

func (s *Service) loadConv(ctx context.Context, tx pgx.Tx, id uuid.UUID) (convState, int, error) {
	st := convState{id: id}
	var summary *string
	var status string
	if err := tx.QueryRow(ctx, `SELECT title, summary, status FROM conversations WHERE id = $1 FOR UPDATE`, id).Scan(&st.title, &summary, &status); err != nil {
		return st, 0, err
	}
	if summary != nil {
		st.summary = *summary
	}
	msgs, err := loadMessagesTx(ctx, tx, id)
	if err != nil {
		return st, 0, err
	}
	for _, m := range msgs {
		st.history = append(st.history, m.msg)
	}
	st.nextSeq = len(msgs) + 1
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(seq), 0) + 1 FROM messages WHERE conversation_id = $1`, id).Scan(&st.nextSeq); err != nil {
		return st, 0, err
	}
	return st, EstimateTokens(msgs), nil
}

func (s *Service) postMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := httpx.UserID(ctx)
	locale := httpx.Locale(ctx)
	convID, err := kit.PathUUID(r, "id")
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var in postIn
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if (in.Text == "" && len(in.PhotoIDs) == 0) || len([]rune(in.Text)) > 4000 || len(in.PhotoIDs) > MaxPhotos {
		httpx.Error(w, r, httpx.Validation(map[string]string{"text": "text (max 4000 characters) or 1-4 photos required"}))
		return
	}
	if s.Runner == nil || s.Runner() == nil {
		httpx.Error(w, r, httpx.NewError(http.StatusServiceUnavailable, "coach_unavailable", "the coach is not configured"))
		return
	}

	// Load the conversation and attached photos before switching to SSE, so errors are plain JSON.
	var (
		st     convState
		tokens int
		rows   []media.Row
	)
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if st, tokens, err = s.loadConv(ctx, tx, convID); err != nil {
			return err
		}
		if len(in.PhotoIDs) > 0 {
			if rows, err = media.ListRowsTx(ctx, tx, in.PhotoIDs); err != nil {
				return err
			}
			if len(rows) != len(in.PhotoIDs) {
				return kit.Errs{"photo_ids": "unknown photo"}.Err()
			}
		}
		return nil
	})
	if err != nil {
		httpx.Error(w, r, kit.NotFound(err))
		return
	}
	blocks := []llm.Block{}
	if in.Text != "" {
		blocks = append(blocks, llm.TextBlock(in.Text))
	}
	var photoLines []string
	for _, row := range rows {
		img, err := s.Media.ImageForRow(ctx, row)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		blocks = append(blocks, llm.ImageBlock(img))
		photoLines = append(photoLines, fmt.Sprintf("photo_id=%s (kind %s)", row.ID, row.Kind))
	}
	input := llm.Message{Role: llm.RoleUser, Blocks: blocks}

	sse, err := httpx.NewSSE(w)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	emit := agent.SSEEmitter(sse)
	sendErr := func(code, msg string) {
		_ = sse.Send(string(agent.EvError), map[string]string{"code": code, "message": msg})
	}

	// Continue long threads in a new conversation seeded with a summary (history is never edited).
	if NeedsContinuation(len(st.history), tokens) {
		next, err := s.continueThread(llm.WithCaller(ctx, llm.Caller{UserID: uid}), uid, locale, st)
		if err != nil {
			s.Log.Error("coach continuation", "err", err)
			sendErr("internal", "could not continue the conversation")
			return
		}
		st = next
	}

	userCtx, err := s.buildContext(ctx, uid, st.summary, photoLines)
	if err != nil {
		s.Log.Warn("coach context", "err", err)
	}
	cid := st.id
	res, runErr := s.Runner().Run(ctx, agent.RunInput{
		Profile: "coach", UserID: uid, Locale: locale, ConversationID: &cid,
		History: st.history, Input: input, Context: userCtx, Instant: in.Mode == "instant",
	}, emit)
	if runErr != nil && res == nil {
		code, msg := "agent_failed", "the coach could not answer, please try again"
		var apiErr *httpx.APIError
		if errors.As(kit.LLMError(runErr), &apiErr) {
			code, msg = apiErr.Code, apiErr.Message
		}
		s.Log.Warn("coach run", "err", runErr)
		sendErr(code, msg)
		return
	}
	// Persist even if the client went away.
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	lastID, err := s.persist(pctx, uid, st, in, res)
	if err != nil {
		s.Log.Error("coach persist", "err", err)
		sendErr("internal", "could not save the conversation")
		return
	}
	s.Tracker.Track(pctx, &uid, analytics.EventCoachMessage, map[string]any{"status": res.Status, "count": res.Steps, "source": map[bool]string{true: "photo", false: "text"}[len(in.PhotoIDs) > 0]})
	if runErr != nil {
		s.Log.Warn("coach run finished with error", "err", runErr, "status", res.Status)
	}
	// Web sources cited in this run are only known once the run ends; stream them before message_done.
	for _, d := range res.Displays {
		if d.Kind == "sources" || d.Kind == "search_results" {
			_ = sse.Send(string(agent.EvCard), map[string]any{"kind": d.Kind, "data": d.Data})
		}
	}
	_ = sse.Send(string(agent.EvMessageDone), map[string]any{"message_id": lastID, "run_id": res.RunID, "status": res.Status, "conversation_id": st.id})
}

// persist appends the run's messages (input first) and display data, updates the title and indexes the user text.
func (s *Service) persist(ctx context.Context, uid uuid.UUID, st convState, in postIn, res *agent.RunResult) (uuid.UUID, error) {
	var lastID uuid.UUID
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		seq := st.nextSeq
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(seq), 0) + 1 FROM messages WHERE conversation_id = $1`, st.id).Scan(&seq); err != nil {
			return err
		}
		lastAssistant := -1
		for i, m := range res.NewMessages {
			if m.Role == llm.RoleAssistant {
				lastAssistant = i
			}
		}
		for i, m := range res.NewMessages {
			var display any
			switch {
			case i == 0:
				display = displayData{Text: in.Text, PhotoIDs: in.PhotoIDs}
			case i == lastAssistant:
				display = displayData{Displays: res.Displays}
			}
			var disp []byte
			if display != nil {
				disp = kit.JSONB(display)
			}
			var id uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO messages (conversation_id, user_id, seq, role, content, display, run_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
				st.id, uid, seq, string(m.Role), kit.JSONB(stripImageData(m)), disp, res.RunID).Scan(&id); err != nil {
				return err
			}
			seq++
			if i == 0 && in.Text != "" {
				if err := vectorsearch.UpsertDocument(ctx, tx, uid, "chat", id, "User asked the coach: "+in.Text, s.now()); err != nil {
					return err
				}
			}
			if m.Role == llm.RoleAssistant || lastID == uuid.Nil {
				lastID = id
			}
		}
		title := st.title
		if title == "" && in.Text != "" {
			title = kit.Truncate(strings.ReplaceAll(in.Text, "\n", " "), 60)
		}
		if _, err := tx.Exec(ctx, `UPDATE conversations SET title = $2, updated_at = now() WHERE id = $1`, st.id, title); err != nil {
			return err
		}
		return memory.ScheduleExtraction(ctx, tx, uid, st.id)
	})
	return lastID, err
}

// continueThread summarizes the current thread and opens a continuation conversation.
func (s *Service) continueThread(ctx context.Context, uid uuid.UUID, locale string, st convState) (convState, error) {
	summarize := s.Summarize
	if summarize == nil {
		summarize = agent.Summarize
	}
	summary, err := summarize(ctx, s.LLM, st.history, locale)
	if err != nil {
		return st, err
	}
	if st.summary != "" {
		summary = st.summary + "\n\n" + summary
	}
	next := convState{title: st.title, summary: summary, nextSeq: 1}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE conversations SET status = 'continued', updated_at = now() WHERE id = $1`, st.id); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO conversations (user_id, title, parent_id, summary) VALUES ($1, $2, $3, $4) RETURNING id`,
			uid, st.title, st.id, summary).Scan(&next.id)
	})
	return next, err
}

// buildContext renders the deterministic per-turn user context: local time, profile, targets, plan, program.
func (s *Service) buildContext(ctx context.Context, uid uuid.UUID, summary string, photoLines []string) (string, error) {
	var b strings.Builder
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		p, err := profile.Load(ctx, tx, uid)
		if err != nil {
			return err
		}
		now := s.now().In(kit.Location(p.Timezone))
		today := p.Today(s.now())
		fmt.Fprintf(&b, "Local date and time: %s %s (%s)\n", now.Format("Monday 2006-01-02"), now.Format("15:04"), p.Timezone)
		if p.DisplayName != "" {
			fmt.Fprintf(&b, "Name: %s\n", p.DisplayName)
		}
		b.WriteString(p.Summary(s.now()) + "\n")
		if t, err := nutrition.LatestTargets(ctx, tx); err == nil && t != nil {
			fmt.Fprintf(&b, "Nutrition targets: %d kcal, protein %d g, carbs %d g, fat %d g (goal %s)\n", t.Calories, t.ProteinG, t.CarbsG, t.FatG, t.Goal)
			if m, err := nutrition.DayTotalsTx(ctx, tx, today); err == nil {
				fmt.Fprintf(&b, "Logged today: %.0f kcal, protein %.0f g\n", m.Kcal, m.ProteinG)
			}
		}
		if v, err := plan.TodayTx(ctx, tx, today, today); err == nil && len(v.Tasks) > 0 {
			done := 0
			var items []string
			for _, t := range v.Tasks {
				mark := "[ ]"
				if t.Completed {
					mark = "[x]"
					done++
				}
				items = append(items, mark+" "+t.Title)
			}
			fmt.Fprintf(&b, "Today's tasks (%d/%d done, streak %d, level %d): %s\n", done, len(v.Tasks), v.Streak, v.Level, strings.Join(items, "; "))
		}
		var progName string
		var days int
		if tx.QueryRow(ctx, `SELECT name, days_per_week FROM workout_programs WHERE status = 'active'`).Scan(&progName, &days) == nil {
			fmt.Fprintf(&b, "Active workout program: %s (%d days/week)\n", progName, days)
		}
		return nil
	})
	if len(photoLines) > 0 {
		b.WriteString("Photos attached to this message: " + strings.Join(photoLines, ", ") + "\n")
	}
	if summary != "" {
		b.WriteString("Summary of the earlier conversation:\n" + summary + "\n")
	}
	return strings.TrimSpace(b.String()), err
}

// ---------------------------------------------------------------------------
// Actions and undo
// ---------------------------------------------------------------------------

func (s *Service) decide(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Approve bool `json:"approve"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if s.Runner == nil || s.Runner() == nil {
		return httpx.NewError(http.StatusServiceUnavailable, "coach_unavailable", "the coach is not configured")
	}
	uid := httpx.UserID(r.Context())
	status, result, err := s.Runner().DecideAction(r.Context(), uid, id, in.Approve)
	switch {
	case errors.Is(err, agent.ErrActionNotFound):
		return httpx.ErrNotFound
	case errors.Is(err, agent.ErrActionNotPending):
		return httpx.NewError(http.StatusConflict, "action_not_pending", "this action was already decided")
	case err != nil:
		return err
	}
	s.Tracker.Track(r.Context(), &uid, analytics.EventActionDecided, map[string]any{"status": status})
	httpx.JSON(w, http.StatusOK, map[string]any{"status": status, "result": result})
	return nil
}

func (s *Service) undo(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Kind     string    `json:"kind"`
		TargetID uuid.UUID `json:"target_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	exec, ok := s.Registry.Undo(in.Kind)
	if !ok {
		return httpx.Validation(map[string]string{"kind": "unknown undo kind"})
	}
	uid := httpx.UserID(r.Context())
	var expired bool
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var expires time.Time
		var undone *time.Time
		err := tx.QueryRow(r.Context(), `SELECT expires_at, undone_at FROM undo_entries WHERE kind = $1 AND target_id = $2 ORDER BY created_at DESC LIMIT 1`,
			in.Kind, in.TargetID).Scan(&expires, &undone)
		if err == nil && (undone != nil || expires.Before(s.now())) {
			expired = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if expired {
		return httpx.NewError(http.StatusConflict, "undo_unavailable", "this change can no longer be undone")
	}
	env := agent.ToolEnv{UserID: uid, Locale: httpx.Locale(r.Context()), DB: s.DB, Logger: s.Log}
	if err := exec(r.Context(), env, in.TargetID); err != nil {
		return kit.NotFound(err)
	}
	_ = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE undo_entries SET undone_at = now() WHERE kind = $1 AND target_id = $2 AND undone_at IS NULL`, in.Kind, in.TargetID)
		return err
	})
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteConversation removes a conversation, its messages (cascade) and their personal-search documents.
// Continuation threads that pointed at it keep their own messages (parent_id is set to NULL).
func (s *Service) deleteConversation(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `DELETE FROM user_documents WHERE kind = 'chat'
			AND source_id IN (SELECT id FROM messages WHERE conversation_id = $1)`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), `DELETE FROM conversations WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
