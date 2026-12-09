package analysis

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/media"
)

type PhotoRef struct {
	ID             uuid.UUID `json:"id"`
	Kind           string    `json:"kind"`
	URL            string    `json:"url"`
	AnalysisWidth  int       `json:"analysis_width"`
	AnalysisHeight int       `json:"analysis_height"`
}

type View struct {
	ID          uuid.UUID       `json:"id"`
	Kind        string          `json:"kind"`
	Status      string          `json:"status"`
	CreatedAt   time.Time       `json:"created_at"`
	Photos      []PhotoRef      `json:"photos"`
	Scores      json.RawMessage `json:"scores"`
	Result      json.RawMessage `json:"result"`
	Annotations json.RawMessage `json:"annotations"`
	photoIDs    []uuid.UUID
}

type ListItem struct {
	ID        uuid.UUID       `json:"id"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	CreatedAt time.Time       `json:"created_at"`
	Scores    json.RawMessage `json:"scores"`
}

func (s *Service) Routes(r chi.Router) {
	r.Post("/analyses", httpx.Handler(s.create))
	r.Get("/analyses", httpx.Handler(s.list))
	r.Get("/analyses/compare", httpx.Handler(s.compare))
	r.Get("/analyses/{id}", httpx.Handler(s.get))
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Kind     string      `json:"kind"`
		PhotoIDs []uuid.UUID `json:"photo_ids"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Kind != "" && in.Kind != "face" {
		return httpx.Validation(map[string]string{"kind": "only face analyses are supported"})
	}
	_, jid, err := s.Create(r.Context(), httpx.UserID(r.Context()), in.PhotoIDs)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": jid})
	return nil
}

// ListTx lists analyses of a kind, newest first.
func ListTx(ctx context.Context, tx pgx.Tx, kind string, onlySucceeded bool) ([]ListItem, error) {
	rows, err := tx.Query(ctx, `SELECT id, kind, status, created_at, scores FROM analyses WHERE kind = $1 AND (NOT $2 OR status = 'succeeded')
		ORDER BY created_at DESC LIMIT 100`, kind, onlySucceeded)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ListItem{}
	for rows.Next() {
		var it ListItem
		if err := rows.Scan(&it.ID, &it.Kind, &it.Status, &it.CreatedAt, &it.Scores); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "face"
	}
	var out []ListItem
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = ListTx(r.Context(), tx, kind, false)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

// Load returns an analysis with fresh photo URLs.
func (s *Service) Load(ctx context.Context, uid, id uuid.UUID) (View, error) {
	var v View
	var rows []media.Row
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id, kind, status, created_at, photo_ids, scores, result, annotations FROM analyses WHERE id = $1`, id).
			Scan(&v.ID, &v.Kind, &v.Status, &v.CreatedAt, &v.photoIDs, &v.Scores, &v.Result, &v.Annotations); err != nil {
			return err
		}
		var err error
		rows, err = media.ListRowsTx(ctx, tx, v.photoIDs)
		return err
	})
	if err != nil {
		return v, kit.NotFound(err)
	}
	v.Photos = []PhotoRef{}
	for _, p := range s.Media.Views(ctx, rows) {
		v.Photos = append(v.Photos, PhotoRef{ID: p.ID, Kind: p.Kind, URL: p.URL, AnalysisWidth: p.AnalysisWidth, AnalysisHeight: p.AnalysisHeight})
	}
	for _, raw := range []*json.RawMessage{&v.Scores, &v.Result, &v.Annotations} {
		if len(*raw) == 0 {
			*raw = json.RawMessage("null")
		}
	}
	if string(v.Annotations) == "null" {
		v.Annotations = json.RawMessage("{}")
	}
	return v, nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	v, err := s.Load(r.Context(), httpx.UserID(r.Context()), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, v)
	return nil
}

// Delta computes b − a per score key (one decimal).
func Delta(a, b map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for _, k := range ScoreKeys {
		av, okA := a[k]
		bv, okB := b[k]
		if okA && okB {
			out[k] = kit.Round1(bv - av)
		}
	}
	return out
}

func (s *Service) compare(w http.ResponseWriter, r *http.Request) error {
	a, errA := uuid.Parse(r.URL.Query().Get("a"))
	b, errB := uuid.Parse(r.URL.Query().Get("b"))
	if errA != nil || errB != nil {
		return httpx.Validation(map[string]string{"a": "a and b must be analysis ids"})
	}
	uid := httpx.UserID(r.Context())
	va, err := s.Load(r.Context(), uid, a)
	if err != nil {
		return err
	}
	vb, err := s.Load(r.Context(), uid, b)
	if err != nil {
		return err
	}
	var sa, sb map[string]float64
	_ = json.Unmarshal(va.Scores, &sa)
	_ = json.Unmarshal(vb.Scores, &sb)
	httpx.JSON(w, http.StatusOK, map[string]any{"a": va, "b": vb, "delta": Delta(sa, sb)})
	return nil
}

type latestIn struct{}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "get_latest_analysis", Label: "Reading your latest face analysis", Kind: agent.KindRead,
			Description: "Get the user's latest successful face analysis: scores (1-10), face shape, strengths, improvements and quick wins."},
			func(ctx context.Context, env agent.ToolEnv, _ latestIn) (agent.ToolResult, error) {
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var id uuid.UUID
					var created time.Time
					var scores, result json.RawMessage
					err := tx.QueryRow(ctx, `SELECT id, created_at, scores, result FROM analyses WHERE kind = 'face' AND status = 'succeeded'
						ORDER BY created_at DESC LIMIT 1`).Scan(&id, &created, &scores, &result)
					if err == pgx.ErrNoRows {
						out = map[string]any{"found": false}
						return nil
					}
					if err != nil {
						return err
					}
					var rep map[string]any
					_ = json.Unmarshal(result, &rep)
					delete(rep, "observations")
					out = map[string]any{"found": true, "analysis_id": id, "created_at": created, "scores": scores, "report": rep}
					return nil
				})
				return agent.ToolResult{Content: out}, err
			}),
	}
}
