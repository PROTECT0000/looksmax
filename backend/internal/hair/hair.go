// Package hair serves the hairstyle library (hybrid search, similar styles), personalised recommendations
// with barber cards and hairstyle try-on previews.
package hair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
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
	"looksmax/internal/imagegen"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

const JobRecommend = "hair_recommend"

var (
	FaceShapes = []string{"oval", "round", "square", "heart", "diamond", "oblong", "triangle"}
	Textures   = []string{"straight", "wavy", "curly", "coily"}
)

type Service struct {
	DB     *db.DB
	LLM    llm.Client
	Search *vectorsearch.Searcher
	Jobs   *jobs.Queue
	Media  *media.Service
	Images imagegen.Editor // hairstyle try-on; nil = offline placeholder
	Log    *slog.Logger
}

type BarberCard struct {
	Summary      string `json:"summary"`
	Top          string `json:"top"`
	Sides        string `json:"sides"`
	Back         string `json:"back"`
	Fade         string `json:"fade"`
	ClipperGuard string `json:"clipper_guard"`
	Finish       string `json:"finish"`
	AskFor       string `json:"ask_for"`
}

type Hairstyle struct {
	ID           uuid.UUID  `json:"id"`
	Slug         string     `json:"slug"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	FaceShapes   []string   `json:"face_shapes"`
	HairTextures []string   `json:"hair_textures"`
	Lengths      []string   `json:"lengths"`
	Maintenance  string     `json:"maintenance"`
	Tags         []string   `json:"tags"`
	Barber       BarberCard `json:"-"`
	Styling      string     `json:"-"`
}

const styleColumns = `id, slug, name, description, face_shapes, hair_textures, lengths, maintenance, tags, barber_instructions, styling`

func scanStyle(r pgx.Row) (Hairstyle, error) {
	var h Hairstyle
	var raw []byte
	err := r.Scan(&h.ID, &h.Slug, &h.Name, &h.Description, &h.FaceShapes, &h.HairTextures, &h.Lengths, &h.Maintenance, &h.Tags, &raw, &h.Styling)
	if err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &h.Barber)
	}
	return h, err
}

func collect(rows pgx.Rows, err error) ([]Hairstyle, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hairstyle{}
	for rows.Next() {
		h, err := scanStyle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// StylesByID loads hairstyles in id order.
func StylesByID(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Hairstyle, error) {
	hs, err := collect(tx.Query(ctx, `SELECT `+styleColumns+` FROM hairstyles WHERE id = ANY($1)`, ids))
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID]Hairstyle{}
	for _, h := range hs {
		by[h.ID] = h
	}
	out := make([]Hairstyle, 0, len(ids))
	for _, id := range ids {
		if h, ok := by[id]; ok {
			out = append(out, h)
		}
	}
	return out, nil
}

func filters(texture, faceShape, length string) []vectorsearch.Filter {
	var f []vectorsearch.Filter
	if texture != "" {
		f = append(f, vectorsearch.F("@texture = ANY(t.hair_textures)", pgx.NamedArgs{"texture": texture}))
	}
	if faceShape != "" {
		f = append(f, vectorsearch.F("@face_shape = ANY(t.face_shapes)", pgx.NamedArgs{"face_shape": faceShape}))
	}
	if length != "" {
		f = append(f, vectorsearch.F("@length = ANY(t.lengths)", pgx.NamedArgs{"length": length}))
	}
	return f
}

// SearchStyles runs hybrid search (or a filtered listing when q is empty).
func (s *Service) SearchStyles(ctx context.Context, tx pgx.Tx, q, texture, faceShape, length string, limit int) ([]Hairstyle, error) {
	hits, err := s.Search.Search(ctx, tx, vectorsearch.Hairstyles, vectorsearch.Query{Text: q, Filters: filters(texture, faceShape, length), Limit: limit})
	if err != nil {
		return nil, err
	}
	return StylesByID(ctx, tx, vectorsearch.IDs(hits))
}

// SimilarStyle is a hairstyle with similarity.
type SimilarStyle struct {
	Hairstyle
	Similarity float64 `json:"similarity"`
}

// Similar returns embedding neighbours, falling back to attribute overlap.
func (s *Service) Similar(ctx context.Context, tx pgx.Tx, id uuid.UUID, limit int) ([]SimilarStyle, error) {
	src, err := scanStyle(tx.QueryRow(ctx, `SELECT `+styleColumns+` FROM hairstyles WHERE id = $1`, id))
	if err != nil {
		return nil, kit.NotFound(err)
	}
	out := []SimilarStyle{}
	if s.Search.Enabled() {
		hits, err := s.Search.Similar(ctx, tx, vectorsearch.Hairstyles, id, nil, limit)
		if err != nil {
			return nil, err
		}
		hs, err := StylesByID(ctx, tx, vectorsearch.IDs(hits))
		if err != nil {
			return nil, err
		}
		for i, h := range hs {
			out = append(out, SimilarStyle{h, kit.Round2(*hits[i].VectorSim)})
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	all, err := collect(tx.Query(ctx, `SELECT `+styleColumns+` FROM hairstyles WHERE id <> $1`, id))
	if err != nil {
		return nil, err
	}
	for _, h := range all {
		if sim := AttributeSimilarity(src, h); sim > 0 {
			out = append(out, SimilarStyle{h, kit.Round2(sim)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Similarity > out[j].Similarity })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// AttributeSimilarity averages Jaccard overlap of tags, lengths, textures and face shapes.
func AttributeSimilarity(a, b Hairstyle) float64 {
	j := func(x, y []string) float64 {
		set := map[string]bool{}
		for _, v := range x {
			set[v] = true
		}
		inter, union := 0, len(set)
		for _, v := range y {
			if set[v] {
				inter++
			} else {
				union++
			}
		}
		if union == 0 {
			return 0
		}
		return float64(inter) / float64(union)
	}
	return 0.4*j(a.Tags, b.Tags) + 0.3*j(a.Lengths, b.Lengths) + 0.15*j(a.HairTextures, b.HairTextures) + 0.15*j(a.FaceShapes, b.FaceShapes)
}

// ---------------------------------------------------------------------------
// Recommendations
// ---------------------------------------------------------------------------

type recStyle struct {
	HairstyleRef string     `json:"hairstyle_ref" jsonschema:"description=Reference from the candidate list\\, e.g. h3"`
	Why          string     `json:"why" jsonschema:"description=Why it suits this user (face shape\\, texture\\, lifestyle)\\, 1-2 sentences"`
	FitScore     float64    `json:"fit_score" jsonschema:"description=1-10"`
	BarberCard   BarberCard `json:"barber_card"`
	Styling      string     `json:"styling" jsonschema:"description=Daily styling steps and product"`
}

type routineItem struct {
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Frequency string `json:"frequency" jsonschema:"description=e.g. daily\\, 2x per week\\, every 3-4 weeks"`
}

type recOut struct {
	Styles       []recStyle    `json:"styles"`
	Routine      []routineItem `json:"routine"`
	HairlineNote string        `json:"hairline_note" jsonschema:"description=Only if thinning/receding concerns: educational note recommending a dermatologist; otherwise empty"`
}

type storedStyle struct {
	HairstyleID uuid.UUID  `json:"hairstyle_id"`
	Why         string     `json:"why"`
	FitScore    float64    `json:"fit_score"`
	BarberCard  BarberCard `json:"barber_card"`
	Styling     string     `json:"styling"`
}

type storedRec struct {
	Styles       []storedStyle `json:"styles"`
	Routine      []routineItem `json:"routine"`
	HairlineNote string        `json:"hairline_note,omitempty"`
	FaceShape    string        `json:"face_shape,omitempty"`
}

// ValidateRec checks the model output against the candidate references.
func ValidateRec(o *recOut, refs map[string]Hairstyle) error {
	if len(o.Styles) < 3 || len(o.Styles) > 5 {
		return fmt.Errorf("return 3-5 styles, got %d", len(o.Styles))
	}
	seen := map[string]bool{}
	for i, st := range o.Styles {
		if _, ok := refs[st.HairstyleRef]; !ok {
			return fmt.Errorf("style %d: unknown hairstyle_ref %q", i, st.HairstyleRef)
		}
		if seen[st.HairstyleRef] {
			return fmt.Errorf("style %d: duplicate %q", i, st.HairstyleRef)
		}
		seen[st.HairstyleRef] = true
		if st.FitScore < 1 || st.FitScore > 10 {
			return fmt.Errorf("style %d: fit_score must be 1-10", i)
		}
		if strings.TrimSpace(st.Why) == "" || strings.TrimSpace(st.BarberCard.AskFor) == "" {
			return fmt.Errorf("style %d: why and barber_card.ask_for are required", i)
		}
	}
	if len(o.Routine) > 8 {
		return errors.New("at most 8 routine items")
	}
	if w, bad := kit.ContainsBannedJSON(o); bad {
		return fmt.Errorf("remove unsafe or demeaning content: %s", w)
	}
	return nil
}

// LatestFaceShape returns the face shape and id of the latest successful face analysis.
func LatestFaceShape(ctx context.Context, tx pgx.Tx) (string, *uuid.UUID) {
	var shape *string
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id, result->>'face_shape' FROM analyses WHERE kind = 'face' AND status = 'succeeded'
		ORDER BY created_at DESC LIMIT 1`).Scan(&id, &shape)
	if err != nil || shape == nil {
		return "", nil
	}
	return *shape, &id
}

// Recommend is the hair_recommend job handler.
func (s *Service) Recommend(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	uid := job.UserID
	var (
		p          profile.Profile
		faceShape  string
		analysisID *uuid.UUID
		cands      []Hairstyle
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if p, err = profile.Load(ctx, tx, uid); err != nil {
			return err
		}
		faceShape, analysisID = LatestFaceShape(ctx, tx)
		texture := p.Hair.Texture
		seen := map[uuid.UUID]bool{}
		add := func(hs []Hairstyle) {
			for _, h := range hs {
				if !seen[h.ID] && len(cands) < 14 {
					seen[h.ID] = true
					cands = append(cands, h)
				}
			}
		}
		query := strings.Join(append(append([]string{texture, p.Hair.Density, "hair"}, p.Hair.Concerns...), p.Hair.Length), " ")
		if p.DailyMinutes > 0 && p.DailyMinutes <= 10 {
			query += " low maintenance"
		}
		for _, fs := range []string{faceShape, ""} {
			hs, err := s.SearchStyles(ctx, tx, query, texture, fs, "", 10)
			if err != nil {
				return err
			}
			add(hs)
		}
		if len(cands) < 6 {
			hs, err := s.SearchStyles(ctx, tx, query, "", "", "", 10)
			if err != nil {
				return err
			}
			add(hs)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(cands) < 3 {
		return nil, jobs.Permanent(errors.New("hairstyle library is empty; run the seed first"))
	}
	refs := map[string]Hairstyle{}
	var lines []string
	for i, h := range cands {
		ref := "h" + strconv.Itoa(i+1)
		refs[ref] = h
		lines = append(lines, fmt.Sprintf("%s | %s | face shapes: %s | textures: %s | lengths: %s | maintenance %s | %s | barber notes: %s",
			ref, h.Name, strings.Join(h.FaceShapes, ","), strings.Join(h.HairTextures, ","), strings.Join(h.Lengths, ","), h.Maintenance,
			h.Description, h.Barber.Summary))
	}
	rep.Progress(ctx, jobs.Progress{Stage: "recommending", Percent: 30})
	var out recOut
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "hair_recommend", Prompt: "hair_recommend", Locale: job.Locale,
		Data: map[string]any{"Profile": p.Summary(time.Now()), "FaceShape": faceShape, "Texture": p.Hair.Texture, "Length": p.Hair.Length,
			"Density": p.Hair.Density, "Concerns": strings.Join(p.Hair.Concerns, ", "), "Minutes": p.DailyMinutes},
		User:      llm.UserText("Candidate hairstyles (choose 3-5 by reference):\n" + strings.Join(lines, "\n")),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &out, func(o *recOut) error { return ValidateRec(o, refs) })
	if err != nil {
		return nil, err
	}
	st := storedRec{Routine: out.Routine, HairlineNote: out.HairlineNote, FaceShape: faceShape}
	for _, r := range out.Styles {
		st.Styles = append(st.Styles, storedStyle{HairstyleID: refs[r.HairstyleRef].ID, Why: r.Why, FitScore: kit.Round1(r.FitScore),
			BarberCard: r.BarberCard, Styling: r.Styling})
	}
	if st.Routine == nil {
		st.Routine = []routineItem{}
	}
	var id uuid.UUID
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO hair_recommendations (user_id, analysis_id, result, prompt_version) VALUES ($1, $2, $3, $4) RETURNING id`,
			uid, analysisID, kit.JSONB(st), res.PromptVersion).Scan(&id)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"recommendation_id": id}, nil
}

// RecommendationView is the GET /hair/recommendations response.
type RecommendationView struct {
	ID           uuid.UUID     `json:"id"`
	CreatedAt    time.Time     `json:"created_at"`
	Styles       []styleView   `json:"styles"`
	Routine      []routineItem `json:"routine"`
	HairlineNote string        `json:"hairline_note,omitempty"`
}

type styleView struct {
	Hairstyle  Hairstyle  `json:"hairstyle"`
	Why        string     `json:"why"`
	FitScore   float64    `json:"fit_score"`
	BarberCard BarberCard `json:"barber_card"`
	Styling    string     `json:"styling"`
}

// LatestTx loads the newest recommendation (ErrNoRows when none).
func LatestTx(ctx context.Context, tx pgx.Tx) (RecommendationView, error) {
	var v RecommendationView
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT id, created_at, result FROM hair_recommendations ORDER BY created_at DESC LIMIT 1`).Scan(&v.ID, &v.CreatedAt, &raw); err != nil {
		return v, err
	}
	var st storedRec
	if err := json.Unmarshal(raw, &st); err != nil {
		return v, err
	}
	ids := make([]uuid.UUID, len(st.Styles))
	for i, s := range st.Styles {
		ids[i] = s.HairstyleID
	}
	hs, err := StylesByID(ctx, tx, ids)
	if err != nil {
		return v, err
	}
	by := map[uuid.UUID]Hairstyle{}
	for _, h := range hs {
		by[h.ID] = h
	}
	v.Styles = []styleView{}
	for _, s := range st.Styles {
		if h, ok := by[s.HairstyleID]; ok {
			v.Styles = append(v.Styles, styleView{Hairstyle: h, Why: s.Why, FitScore: s.FitScore, BarberCard: s.BarberCard, Styling: s.Styling})
		}
	}
	v.Routine, v.HairlineNote = st.Routine, st.HairlineNote
	if v.Routine == nil {
		v.Routine = []routineItem{}
	}
	return v, nil
}

// ---------------------------------------------------------------------------
// HTTP + tools
// ---------------------------------------------------------------------------

func (s *Service) Routes(r chi.Router) {
	r.Get("/hair/recommendations", httpx.Handler(s.getRec))
	r.Post("/hair/recommendations", httpx.Handler(s.createRec))
	r.Get("/hair/styles", httpx.Handler(s.styles))
	r.Get("/hair/styles/{id}/similar", httpx.Handler(s.similar))
	r.Post("/hair/styles/{id}/preview", httpx.Handler(s.createPreview))
	r.Get("/hair/previews", httpx.Handler(s.listPreviews))
}

func (s *Service) getRec(w http.ResponseWriter, r *http.Request) error {
	var v RecommendationView
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		v, err = LatestTx(r.Context(), tx)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, v)
	return nil
}

func (s *Service) createRec(w http.ResponseWriter, r *http.Request) error {
	id, err := s.Jobs.Enqueue(r.Context(), httpx.UserID(r.Context()), JobRecommend, map[string]any{})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

func (s *Service) styles(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	tex, fs, ln := q.Get("texture"), q.Get("face_shape"), q.Get("length")
	errs := kit.Errs{}
	errs.Check(tex == "" || kit.OneOf(tex, Textures...), "texture", "invalid texture")
	errs.Check(fs == "" || kit.OneOf(fs, FaceShapes...), "face_shape", "invalid face shape")
	if err := errs.Err(); err != nil {
		return err
	}
	var out []Hairstyle
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.SearchStyles(r.Context(), tx, strings.TrimSpace(q.Get("q")), tex, fs, ln, kit.QueryInt(r, "limit", 30, 1, 100))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) similar(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var out []SimilarStyle
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.Similar(r.Context(), tx, id, 8)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type searchIn struct {
	Query     string `json:"query" jsonschema:"description=Style description\\, e.g. low maintenance textured crop for wavy hair"`
	Texture   string `json:"texture,omitempty" jsonschema:"enum=straight,enum=wavy,enum=curly,enum=coily"`
	FaceShape string `json:"face_shape,omitempty" jsonschema:"enum=oval,enum=round,enum=square,enum=heart,enum=diamond,enum=oblong,enum=triangle"`
	Length    string `json:"length,omitempty" jsonschema:"enum=buzz,enum=short,enum=medium,enum=long"`
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "search_hairstyles", Label: "Searching hairstyles", Kind: agent.KindRead,
			Description: "Search the hairstyle library by description with optional texture, face shape and length filters. Returns styles with barber instructions."},
			func(ctx context.Context, env agent.ToolEnv, in searchIn) (agent.ToolResult, error) {
				var out []map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					hs, err := s.SearchStyles(ctx, tx, in.Query, in.Texture, in.FaceShape, in.Length, 6)
					for _, h := range hs {
						out = append(out, map[string]any{"id": h.ID, "name": h.Name, "description": h.Description, "face_shapes": h.FaceShapes,
							"textures": h.HairTextures, "lengths": h.Lengths, "maintenance": h.Maintenance, "barber_instructions": h.Barber, "styling": h.Styling})
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"hairstyles": out}}, err
			}),
	}
}
