// Package search is personal search over the user's own history (food, skin and workout logs, notes,
// coach messages, analyses) stored in user_documents, scoped by RLS.
package search

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/vectorsearch"
)

var Kinds = []string{"food_log", "skin_log", "workout", "note", "chat", "analysis", "body_metric"}

type Service struct {
	DB      *db.DB
	Search  *vectorsearch.Searcher
	Tracker analytics.Tracker
}

type Result struct {
	Kind       string    `json:"kind"`
	SourceID   uuid.UUID `json:"source_id"`
	Snippet    string    `json:"snippet"`
	OccurredAt time.Time `json:"occurred_at"`
	Score      float64   `json:"score"`
}

// Snippet returns ~2*radius characters of content around the first query word found.
func Snippet(content, query string, radius int) string {
	lower := strings.ToLower(content)
	pos := -1
	for _, w := range strings.Fields(kit.NormalizeText(query)) {
		if len(w) < 2 {
			continue
		}
		if i := strings.Index(lower, w); i >= 0 && (pos < 0 || i < pos) {
			pos = i
		}
	}
	if pos < 0 {
		return kit.Truncate(content, 2*radius)
	}
	start, end := pos-radius, pos+radius
	if start < 0 {
		start = 0
	}
	if end > len(content) {
		end = len(content)
	}
	for start > 0 && !utf8.RuneStart(content[start]) {
		start--
	}
	for end < len(content) && !utf8.RuneStart(content[end]) {
		end++
	}
	s := strings.TrimSpace(content[start:end])
	if start > 0 {
		s = "…" + s
	}
	if end < len(content) {
		s += "…"
	}
	return s
}

// QueryTx searches the user's documents.
func (s *Service) QueryTx(ctx context.Context, tx pgx.Tx, q string, kinds []string, limit int) ([]Result, error) {
	var filters []vectorsearch.Filter
	if len(kinds) > 0 {
		filters = append(filters, vectorsearch.F("t.kind = ANY(@kinds)", pgx.NamedArgs{"kinds": kinds}))
	}
	hits, err := s.Search.Search(ctx, tx, vectorsearch.Documents, vectorsearch.Query{Text: q, Filters: filters, Limit: limit, MinTrigram: 0.25})
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id, kind, source_id, content, occurred_at FROM user_documents WHERE id = ANY($1)`, vectorsearch.IDs(hits))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type doc struct {
		kind     string
		source   uuid.UUID
		content  string
		occurred time.Time
	}
	by := map[uuid.UUID]doc{}
	for rows.Next() {
		var id uuid.UUID
		var d doc
		if err := rows.Scan(&id, &d.kind, &d.source, &d.content, &d.occurred); err != nil {
			return nil, err
		}
		by[id] = d
	}
	out := []Result{}
	for _, h := range hits {
		if d, ok := by[h.ID]; ok {
			out = append(out, Result{Kind: d.kind, SourceID: d.source, Snippet: Snippet(d.content, q, 110), OccurredAt: d.occurred,
				Score: h.Score})
		}
	}
	return out, rows.Err()
}

func parseKinds(s string) ([]string, error) {
	var out []string
	for _, k := range strings.Split(s, ",") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !kit.OneOf(k, Kinds...) {
			return nil, httpx.Validation(map[string]string{"kinds": "unknown kind " + k})
		}
		out = append(out, k)
	}
	return out, nil
}

func (s *Service) Routes(r chi.Router) {
	r.Get("/search", httpx.Handler(s.get))
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || len(q) > 300 {
		return httpx.Validation(map[string]string{"q": "required, max 300 characters"})
	}
	kinds, err := parseKinds(r.URL.Query().Get("kinds"))
	if err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var out []Result
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		out, err = s.QueryTx(r.Context(), tx, q, kinds, kit.QueryInt(r, "limit", 20, 1, 50))
		return err
	})
	if err != nil {
		return err
	}
	s.Tracker.Track(r.Context(), &uid, analytics.EventSearch, map[string]any{"count": len(out), "kind": strings.Join(kinds, ",")})
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type historyIn struct {
	Query string   `json:"query" jsonschema:"description=What to look for in the user's own history\\, e.g. breakouts after dairy\\, last leg day"`
	Kinds []string `json:"kinds,omitempty" jsonschema:"description=Optional filter: food_log\\, skin_log\\, workout\\, note\\, chat\\, analysis\\, body_metric"`
	Limit int      `json:"limit,omitempty" jsonschema:"description=Max results (default 8)"`
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "search_my_history", Label: "Searching your history", Kind: agent.KindRead,
			Description: "Semantic + keyword search over the user's own logs (food, skin, workouts, body metrics), analyses and past coach messages."},
			func(ctx context.Context, env agent.ToolEnv, in historyIn) (agent.ToolResult, error) {
				for _, k := range in.Kinds {
					if !kit.OneOf(k, Kinds...) {
						return agent.ToolResult{}, fmt.Errorf("%w: unknown kind %q", agent.ErrInvalidInput, k)
					}
				}
				limit := in.Limit
				if limit <= 0 || limit > 20 {
					limit = 8
				}
				var out []Result
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var err error
					out, err = s.QueryTx(ctx, tx, in.Query, in.Kinds, limit)
					return err
				})
				return agent.ToolResult{Content: map[string]any{"results": out}}, err
			}),
	}
}
