// Package analysis runs the face analysis pipeline: quality gate → objective observations with coordinates →
// rubric review → Go validation (one repair) → stored scores, report and normalized overlay annotations.
package analysis

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/ai/vision"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

const JobFace = "face_analysis"

var (
	FaceShapes    = []string{"oval", "round", "square", "heart", "diamond", "oblong", "triangle"}
	LandmarkNames = []string{"hairline", "glabella", "brow_left", "brow_right", "eye_left", "eye_right", "nose_base", "mouth_left", "mouth_right",
		"chin", "cheekbone_left", "cheekbone_right", "jaw_left", "jaw_right"}
	MarkerTypes = []string{"acne", "pigmentation", "under_eye", "redness"}
	ScoreKeys   = []string{"overall", "potential", "skin", "jawline", "hair", "grooming", "facial_leanness", "symmetry"}
)

type Service struct {
	Cfg     config.Config
	DB      *db.DB
	LLM     llm.Client
	Search  *vectorsearch.Searcher
	Media   *media.Service
	Jobs    *jobs.Queue
	Tracker analytics.Tracker
	Log     *slog.Logger
}

// ---------------------------------------------------------------------------
// Model output schemas
// ---------------------------------------------------------------------------

type qualityPhoto struct {
	PhotoIndex int      `json:"photo_index"`
	Usable     bool     `json:"usable"`
	Issues     []string `json:"issues" jsonschema:"description=Problems such as blurry\\, too dark\\, face cut off\\, heavy filter\\, sunglasses\\, multiple faces"`
}

type qualityOut struct {
	OK       bool           `json:"ok" jsonschema:"description=True when the first (front) photo is usable for analysis"`
	Photos   []qualityPhoto `json:"photos"`
	Guidance string         `json:"guidance" jsonschema:"description=If not ok: how to retake the photo\\, in the output language"`
}

type obsPoint struct {
	Name string  `json:"name" jsonschema:"enum=hairline,enum=glabella,enum=brow_left,enum=brow_right,enum=eye_left,enum=eye_right,enum=nose_base,enum=mouth_left,enum=mouth_right,enum=chin,enum=cheekbone_left,enum=cheekbone_right,enum=jaw_left,enum=jaw_right"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type obsMarker struct {
	Type string    `json:"type" jsonschema:"enum=acne,enum=pigmentation,enum=under_eye,enum=redness"`
	Box  []float64 `json:"box" jsonschema:"description=[x1\\, y1\\, x2\\, y2]"`
	Note string    `json:"note" jsonschema:"description=Short neutral description in the output language"`
}

type obsPhoto struct {
	PhotoIndex  int         `json:"photo_index"`
	Landmarks   []obsPoint  `json:"landmarks"`
	SkinMarkers []obsMarker `json:"skin_markers"`
}

type Observations struct {
	Jawline    string `json:"jawline"`
	Cheekbones string `json:"cheekbones"`
	Symmetry   string `json:"symmetry"`
	Skin       string `json:"skin"`
	Hair       string `json:"hair"`
	Grooming   string `json:"grooming" jsonschema:"description=Eyebrows\\, facial hair\\, overall grooming"`
	Leanness   string `json:"leanness" jsonschema:"description=Facial adiposity / definition\\, neutral wording"`
	Posture    string `json:"posture" jsonschema:"description=Head/neck posture if visible in the side photo\\, else empty"`
}

type obsOut struct {
	FaceShape    string       `json:"face_shape" jsonschema:"enum=oval,enum=round,enum=square,enum=heart,enum=diamond,enum=oblong,enum=triangle"`
	Observations Observations `json:"observations"`
	Photos       []obsPhoto   `json:"photos"`
}

type Scores struct {
	Overall        float64 `json:"overall"`
	Potential      float64 `json:"potential"`
	Skin           float64 `json:"skin"`
	Jawline        float64 `json:"jawline"`
	Hair           float64 `json:"hair"`
	Grooming       float64 `json:"grooming"`
	FacialLeanness float64 `json:"facial_leanness"`
	Symmetry       float64 `json:"symmetry"`
}

func (s Scores) Map() map[string]float64 {
	return map[string]float64{"overall": s.Overall, "potential": s.Potential, "skin": s.Skin, "jawline": s.Jawline, "hair": s.Hair,
		"grooming": s.Grooming, "facial_leanness": s.FacialLeanness, "symmetry": s.Symmetry}
}

func (s *Scores) round() {
	for _, p := range []*float64{&s.Overall, &s.Potential, &s.Skin, &s.Jawline, &s.Hair, &s.Grooming, &s.FacialLeanness, &s.Symmetry} {
		*p = math.Round(*p*10) / 10
	}
}

type Strength struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Improvement struct {
	Area      string `json:"area" jsonschema:"enum=skin,enum=hair,enum=grooming,enum=jawline,enum=body_fat,enum=posture,enum=teeth,enum=eyes,enum=style,enum=other"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Kind      string `json:"kind" jsonschema:"enum=softmax,enum=professional"`
	Priority  int    `json:"priority" jsonschema:"description=1 = highest"`
	Timeframe string `json:"timeframe" jsonschema:"description=e.g. 2-4 weeks\\, 3 months"`
}

type reviewOut struct {
	Scores       Scores        `json:"scores" jsonschema:"description=Honest 1.0-10.0 with one decimal against the general adult population of the same sex (5.0 = median); potential is the realistic score after the improvements"`
	Summary      string        `json:"summary"`
	Strengths    []Strength    `json:"strengths"`
	Improvements []Improvement `json:"improvements"`
	QuickWins    []string      `json:"quick_wins"`
}

// ValidateReview enforces score ranges, enums, list sizes and banned content.
func ValidateReview(r *reviewOut) error {
	var problems []string
	for k, v := range r.Scores.Map() {
		if v < 1 || v > 10 || math.IsNaN(v) {
			problems = append(problems, fmt.Sprintf("score %s=%v must be 1-10", k, v))
		}
	}
	if r.Scores.Potential+0.05 < r.Scores.Overall {
		problems = append(problems, "potential must be >= overall")
	}
	if strings.TrimSpace(r.Summary) == "" {
		problems = append(problems, "summary is required")
	}
	if len(r.Strengths) < 1 || len(r.Strengths) > 6 {
		problems = append(problems, "1-6 strengths required")
	}
	if len(r.Improvements) < 2 || len(r.Improvements) > 8 {
		problems = append(problems, "2-8 improvements required")
	}
	for i, im := range r.Improvements {
		if !kit.OneOf(im.Kind, "softmax", "professional") {
			problems = append(problems, fmt.Sprintf("improvement %d: kind must be softmax or professional", i))
		}
		if im.Priority < 1 || im.Priority > 3 {
			problems = append(problems, fmt.Sprintf("improvement %d: priority must be 1-3", i))
		}
	}
	if len(r.QuickWins) < 1 || len(r.QuickWins) > 6 {
		problems = append(problems, "1-6 quick_wins required")
	}
	if w, bad := kit.ContainsBannedJSON(r); bad {
		problems = append(problems, "remove banned or demeaning content: "+w)
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// Thirds are facial thirds ratios (sum ≈ 1).
type Thirds struct {
	Upper  float64 `json:"upper"`
	Middle float64 `json:"middle"`
	Lower  float64 `json:"lower"`
}

// ComputeThirds derives facial thirds from hairline, glabella, nose base and chin y coordinates.
func ComputeThirds(hairline, glabella, noseBase, chin float64) (Thirds, bool) {
	if !(hairline < glabella && glabella < noseBase && noseBase < chin) {
		return Thirds{}, false
	}
	total := chin - hairline
	t := Thirds{Upper: (glabella - hairline) / total, Middle: (noseBase - glabella) / total, Lower: (chin - noseBase) / total}
	t.Upper, t.Middle, t.Lower = kit.Round2(t.Upper), kit.Round2(t.Middle), kit.Round2(1-kit.Round2(t.Upper)-kit.Round2(t.Middle))
	return t, true
}

// Report is the stored analyses.result.
type Report struct {
	FaceShape    string        `json:"face_shape"`
	Summary      string        `json:"summary"`
	PhotoQuality PhotoQuality  `json:"photo_quality"`
	Strengths    []Strength    `json:"strengths"`
	Improvements []Improvement `json:"improvements"`
	QuickWins    []string      `json:"quick_wins"`
	Thirds       *Thirds       `json:"thirds,omitempty"`
	Tier         *TierInfo     `json:"tier,omitempty"`
	Observations *Observations `json:"observations,omitempty"`
	Reason       string        `json:"reason,omitempty"`
}

type PhotoQuality struct {
	OK     bool     `json:"ok"`
	Issues []string `json:"issues"`
}

// ---------------------------------------------------------------------------
// Annotations
// ---------------------------------------------------------------------------

func point(p obsPoint, mode string, w, h int) (float64, float64) {
	n := vision.NormalizeCoords([]float64{p.X, p.Y}, mode, w, h)
	return n[0], n[1]
}

// BuildAnnotations converts observations to normalized overlays: thirds lines, landmark points, skin markers.
func BuildAnnotations(ph obsPhoto, mode string, w, h int) ([]vision.Annotation, *Thirds) {
	out := []vision.Annotation{}
	pts := map[string][2]float64{}
	for _, lm := range ph.Landmarks {
		if !kit.OneOf(lm.Name, LandmarkNames...) {
			continue
		}
		x, y := point(lm, mode, w, h)
		pts[lm.Name] = [2]float64{x, y}
		out = append(out, vision.Annotation{ID: "lm-" + lm.Name, Kind: vision.KindPoint, Label: lm.Name, Category: "landmark",
			Coords: []float64{round4(x), round4(y)}, Payload: map[string]string{"title": lm.Name, "detail": ""}})
	}
	var thirds *Thirds
	glab, okG := pts["glabella"]
	if !okG {
		if l, ok1 := pts["brow_left"]; ok1 {
			if r, ok2 := pts["brow_right"]; ok2 {
				glab, okG = [2]float64{(l[0] + r[0]) / 2, (l[1] + r[1]) / 2}, true
			}
		}
	}
	hl, okH := pts["hairline"]
	nb, okN := pts["nose_base"]
	ch, okC := pts["chin"]
	if okH && okG && okN && okC {
		if t, ok := ComputeThirds(hl[1], glab[1], nb[1], ch[1]); ok {
			thirds = &t
			x1, x2 := 0.2, 0.8
			if l, ok := pts["cheekbone_left"]; ok {
				if r, ok := pts["cheekbone_right"]; ok {
					x1, x2 = math.Min(l[0], r[0])-0.05, math.Max(l[0], r[0])+0.05
				}
			}
			x1, x2 = vision.Clamp01(x1), vision.Clamp01(x2)
			for _, ln := range []struct {
				id string
				y  float64
			}{{"hairline", hl[1]}, {"brow", glab[1]}, {"nose_base", nb[1]}, {"chin", ch[1]}} {
				out = append(out, vision.Annotation{ID: "thirds-" + ln.id, Kind: vision.KindLine, Label: ln.id, Category: "thirds",
					Coords: []float64{x1, ln.y, x2, ln.y}, Payload: map[string]any{"title": ln.id, "detail": "", "thirds": t}})
			}
		}
	}
	for i, m := range ph.SkinMarkers {
		if !kit.OneOf(m.Type, MarkerTypes...) {
			continue
		}
		box := vision.NormalizeBox(m.Box, mode, w, h)
		if box == nil {
			continue
		}
		out = append(out, vision.Annotation{ID: fmt.Sprintf("skin-%d", i), Kind: vision.KindBox, Label: m.Type, Category: m.Type, Coords: box,
			Payload: map[string]string{"title": m.Type, "detail": m.Note}})
	}
	return out, thirds
}

// ---------------------------------------------------------------------------
// Pipeline
// ---------------------------------------------------------------------------

// Create validates photos, stores a pending analysis and enqueues the job. It returns (analysisID, jobID).
func (s *Service) Create(ctx context.Context, uid uuid.UUID, photoIDs []uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	if len(photoIDs) < 1 || len(photoIDs) > 3 {
		return uuid.Nil, uuid.Nil, kit.Errs{"photo_ids": "1-3 photos required (front first)"}.Err()
	}
	var aid, jid uuid.UUID
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := media.ListRowsTx(ctx, tx, photoIDs)
		if err != nil {
			return err
		}
		if len(rows) != len(photoIDs) {
			return kit.Errs{"photo_ids": "unknown photo"}.Err()
		}
		if err := tx.QueryRow(ctx, `INSERT INTO analyses (user_id, kind, photo_ids) VALUES ($1, 'face', $2) RETURNING id`, uid, photoIDs).Scan(&aid); err != nil {
			return err
		}
		jid, err = s.Jobs.EnqueueTx(ctx, tx, uid, JobFace, map[string]any{"analysis_id": aid})
		return err
	})
	return aid, jid, err
}

// CreateInline stores a pending analysis without a job (used by the baseline job, which runs it directly).
func (s *Service) CreateInline(ctx context.Context, uid uuid.UUID, photoIDs []uuid.UUID) (uuid.UUID, error) {
	var aid uuid.UUID
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO analyses (user_id, kind, photo_ids) VALUES ($1, 'face', $2) RETURNING id`, uid, photoIDs).Scan(&aid)
	})
	return aid, err
}

// RunJob is the face_analysis job handler.
func (s *Service) RunJob(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	var in struct {
		AnalysisID uuid.UUID `json:"analysis_id"`
	}
	if err := job.Decode(&in); err != nil {
		return nil, err
	}
	return s.Run(ctx, job.UserID, job.Locale, in.AnalysisID, rep)
}

// Result is returned to job pollers.
type Result struct {
	AnalysisID uuid.UUID `json:"analysis_id"`
	Status     string    `json:"status"`
	Reason     string    `json:"reason,omitempty"`
}

func (s *Service) progress(ctx context.Context, rep jobs.Reporter, stage string, pct int) {
	if rep != nil {
		rep.Progress(ctx, jobs.Progress{Stage: stage, Percent: pct})
	}
}

// Run executes the pipeline for a stored analysis.
func (s *Service) Run(ctx context.Context, uid uuid.UUID, locale string, aid uuid.UUID, rep jobs.Reporter) (Result, error) {
	var (
		photoIDs []uuid.UUID
		rows     []media.Row
		p        profile.Profile
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT photo_ids FROM analyses WHERE id = $1`, aid).Scan(&photoIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE analyses SET status = 'running' WHERE id = $1`, aid); err != nil {
			return err
		}
		var err error
		if rows, err = media.ListRowsTx(ctx, tx, photoIDs); err != nil {
			return err
		}
		p, err = profile.Load(ctx, tx, uid)
		return err
	})
	if err != nil {
		return Result{}, jobs.Permanent(err)
	}
	if len(rows) == 0 {
		s.fail(ctx, uid, aid, "photos missing")
		return Result{}, jobs.Permanent(errors.New("analysis photos were deleted"))
	}
	var imgs []llm.Image
	blocks := []llm.Block{}
	for i, r := range rows {
		img, err := s.Media.ImageForRow(ctx, r)
		if err != nil {
			return Result{}, err
		}
		imgs = append(imgs, img)
		blocks = append(blocks, llm.TextBlock(fmt.Sprintf("Photo %d (%s), %d x %d pixels:", i, r.Kind, img.Width, img.Height)), llm.ImageBlock(img))
	}
	mode := s.Cfg.LLM.VisionCoords

	// 1. Quality gate
	s.progress(ctx, rep, "quality_check", 10)
	var q qualityOut
	if _, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{Task: "face_quality", Prompt: "face_quality", Locale: locale,
		User: llm.UserBlocks(append(blocks, llm.TextBlock("Check whether these photos are usable for a face analysis."))...), MaxTokens: 1500, Effort: llm.EffortLow,
	}, &q, func(o *qualityOut) error {
		if !o.OK && strings.TrimSpace(o.Guidance) == "" {
			return errors.New("guidance is required when ok is false")
		}
		return nil
	}); err != nil {
		s.fail(ctx, uid, aid, err.Error())
		return Result{}, err
	}
	var issues []string
	for _, ph := range q.Photos {
		issues = append(issues, ph.Issues...)
	}
	if issues == nil {
		issues = []string{}
	}
	if !q.OK {
		rep := Report{PhotoQuality: PhotoQuality{OK: false, Issues: issues}, Reason: q.Guidance, Strengths: []Strength{}, Improvements: []Improvement{}, QuickWins: []string{}}
		err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE analyses SET status = 'rejected', result = $2, completed_at = now() WHERE id = $1`, aid, kit.JSONB(rep))
			return err
		})
		return Result{AnalysisID: aid, Status: "rejected", Reason: q.Guidance}, err
	}

	// 2. Observations with coordinates
	s.progress(ctx, rep, "observing", 35)
	var obs obsOut
	if _, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{Task: "face_observe", Prompt: "face_observe", Locale: locale,
		Data:      map[string]any{"Coords": mode},
		User:      llm.UserBlocks(append(blocks, llm.TextBlock("Describe objective observations and return landmarks and skin markers for each photo."))...),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &obs, func(o *obsOut) error { return validateObs(o, len(imgs), imgs, mode) }); err != nil {
		s.fail(ctx, uid, aid, err.Error())
		return Result{}, err
	}

	// 3. Review against the rubric, grounded on catalog candidates.
	s.progress(ctx, rep, "reviewing", 65)
	hairNames, productNames := s.candidates(ctx, uid, obs.FaceShape, p)
	obsJSON := string(kit.JSONB(obs.Observations))
	var rv reviewOut
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{Task: "face_review", Prompt: "face_review", Locale: locale,
		Data: map[string]any{"Profile": p.Summary(time.Now()), "FaceShape": obs.FaceShape, "Hairstyles": strings.Join(hairNames, "; "),
			"Products": strings.Join(productNames, "; ")},
		User:      llm.UserText("Objective observations (JSON):\n" + obsJSON + "\n\nScore with the rubric and write the report."),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &rv, ValidateReview)
	if err != nil {
		s.fail(ctx, uid, aid, err.Error())
		return Result{}, err
	}
	rv.Scores.round()

	// 4. Store with normalized annotations keyed by photo id.
	annotations := map[string][]vision.Annotation{}
	var thirds *Thirds
	for _, ph := range obs.Photos {
		if ph.PhotoIndex < 0 || ph.PhotoIndex >= len(rows) {
			continue
		}
		r := rows[ph.PhotoIndex]
		ann, t := BuildAnnotations(ph, mode, r.AnalysisWidth, r.AnalysisHeight)
		annotations[r.ID.String()] = ann
		if ph.PhotoIndex == 0 && t != nil {
			thirds = t
		}
	}
	report := Report{FaceShape: obs.FaceShape, Summary: rv.Summary, PhotoQuality: PhotoQuality{OK: true, Issues: issues},
		Strengths: rv.Strengths, Improvements: rv.Improvements, QuickWins: rv.QuickWins, Thirds: thirds, Observations: &obs.Observations}
	tier := BuildTierInfo(rv.Scores, p.Sex)
	report.Tier = &tier
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE analyses SET status = 'succeeded', result = $2, scores = $3, annotations = $4, prompt_version = $5, model = $6,
			completed_at = now(), error = NULL WHERE id = $1`, aid, kit.JSONB(report), kit.JSONB(rv.Scores), kit.JSONB(annotations), res.PromptVersion, res.Model); err != nil {
			return err
		}
		doc := fmt.Sprintf("Face analysis: overall %.1f (%s), potential %.1f (%s), skin %.1f. Face shape %s. %s Improvements: %s.",
			rv.Scores.Overall, tier.Current.Label, rv.Scores.Potential, tier.Potential.Label, rv.Scores.Skin, obs.FaceShape, rv.Summary, improvementTitles(rv.Improvements))
		return vectorsearch.UpsertDocument(ctx, tx, uid, "analysis", aid, doc, time.Now())
	})
	if err != nil {
		return Result{}, err
	}
	s.Tracker.Track(ctx, &uid, analytics.EventAnalysisCompleted, map[string]any{"kind": "face", "status": "succeeded"})
	return Result{AnalysisID: aid, Status: "succeeded"}, nil
}

func improvementTitles(im []Improvement) string {
	var t []string
	for _, i := range im {
		t = append(t, i.Title)
	}
	return strings.Join(t, "; ")
}

func validateObs(o *obsOut, n int, imgs []llm.Image, mode string) error {
	if !kit.OneOf(o.FaceShape, FaceShapes...) {
		return errors.New("invalid face_shape")
	}
	if w, bad := kit.ContainsBannedJSON(o); bad {
		return fmt.Errorf("remove demeaning content: %s", w)
	}
	for _, ph := range o.Photos {
		if ph.PhotoIndex < 0 || ph.PhotoIndex >= n {
			return fmt.Errorf("photo_index %d out of range", ph.PhotoIndex)
		}
		maxX, maxY := float64(imgs[ph.PhotoIndex].Width), float64(imgs[ph.PhotoIndex].Height)
		if mode == "normalized_1000" {
			maxX, maxY = 1000, 1000
		}
		ys := map[string]float64{}
		for _, lm := range ph.Landmarks {
			if lm.X < 0 || lm.X > maxX*1.02 || lm.Y < 0 || lm.Y > maxY*1.02 {
				return fmt.Errorf("photo %d landmark %s outside the image (%vx%v)", ph.PhotoIndex, lm.Name, maxX, maxY)
			}
			ys[lm.Name] = lm.Y
		}
		if ph.PhotoIndex == 0 {
			var present []string
			for _, name := range []string{"hairline", "glabella", "nose_base", "chin"} {
				if _, ok := ys[name]; ok {
					present = append(present, name)
				}
			}
			for i := 1; i < len(present); i++ {
				if ys[present[i-1]] >= ys[present[i]] {
					return fmt.Errorf("front photo: %s must be above %s (smaller y)", present[i-1], present[i])
				}
			}
		}
	}
	return nil
}

// candidates returns hairstyle and product names to ground the review's recommendations.
func (s *Service) candidates(ctx context.Context, uid uuid.UUID, faceShape string, p profile.Profile) ([]string, []string) {
	var hair, prods []string
	_ = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name FROM hairstyles WHERE $1 = ANY(face_shapes) AND ($2 = '' OR $2 = ANY(hair_textures)) ORDER BY name LIMIT 8`,
			faceShape, p.Hair.Texture)
		if err == nil {
			hair, _ = pgx.CollectRows(rows, pgx.RowTo[string])
		}
		q := strings.TrimSpace(p.Skin.SkinType + " skin " + strings.Join(p.Skin.Concerns, " "))
		if hits, err := s.Search.Search(ctx, tx, vectorsearch.Products, vectorsearch.Query{Text: q, Limit: 8}); err == nil {
			rows, err := tx.Query(ctx, `SELECT category || ': ' || name FROM skincare_products WHERE id = ANY($1)`, vectorsearch.IDs(hits))
			if err == nil {
				prods, _ = pgx.CollectRows(rows, pgx.RowTo[string])
			}
		}
		return nil
	})
	return hair, prods
}

func (s *Service) fail(ctx context.Context, uid, aid uuid.UUID, msg string) {
	_ = s.DB.WithUserTx(context.WithoutCancel(ctx), uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE analyses SET status = 'failed', error = $2, completed_at = now() WHERE id = $1`, aid, kit.Truncate(msg, 500))
		return err
	})
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
