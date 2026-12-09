package skincare

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/ai/vision"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
)

type scanIngredient struct {
	Name string    `json:"name" jsonschema:"description=Ingredient exactly as printed (INCI)"`
	Box  []float64 `json:"box" jsonschema:"description=Box [x1\\, y1\\, x2\\, y2] around the printed ingredient text\\, or an empty array if unsure"`
}

type scanFit struct {
	Score   float64  `json:"score" jsonschema:"description=1-10 fit for this user's skin type and concerns"`
	Summary string   `json:"summary" jsonschema:"description=One or two sentences in the output language"`
	Good    []string `json:"good" jsonschema:"description=Ingredients or traits that suit the user"`
	Watch   []string `json:"watch" jsonschema:"description=Ingredients to watch (irritants\\, fragrance\\, comedogenic oils) for this user"`
}

type scanOut struct {
	IsLabel      bool             `json:"is_label"`
	RejectReason string           `json:"reject_reason" jsonschema:"description=Why the ingredient list cannot be read; empty when is_label is true"`
	Name         string           `json:"name" jsonschema:"description=Product name as printed\\, or a generic description"`
	Brand        string           `json:"brand"`
	Category     string           `json:"category" jsonschema:"enum=cleanser,enum=moisturizer,enum=sunscreen,enum=serum,enum=toner,enum=exfoliant,enum=treatment,enum=other"`
	Ingredients  []scanIngredient `json:"ingredients"`
	Fit          scanFit          `json:"fit"`
}

// ProductScan is the job result.
type ProductScan struct {
	Product     Product             `json:"product"`
	Fit         scanFit             `json:"fit"`
	Conflicts   []Conflict          `json:"conflicts"`
	Photo       media.Photo         `json:"photo"`
	Annotations []vision.Annotation `json:"annotations"`
}

// AdjustFit lowers the model's fit score for deterministic conflicts with the current routine.
func AdjustFit(score float64, conflicts []Conflict) float64 {
	for _, c := range conflicts {
		switch c.Severity {
		case "high":
			score -= 2
		case "medium":
			score -= 1
		}
	}
	return math.Round(kit.Clamp(score, 1, 10)*10) / 10
}

// ScanProduct is the product_scan job handler.
func (s *Service) ScanProduct(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	var in struct {
		PhotoID uuid.UUID `json:"photo_id"`
	}
	if err := job.Decode(&in); err != nil {
		return nil, err
	}
	uid := job.UserID
	img, row, err := s.Media.LoadForLLM(ctx, uid, in.PhotoID)
	if err != nil {
		return nil, jobs.Permanent(err)
	}
	var p profile.Profile
	if err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error { var err error; p, err = profile.Load(ctx, tx, uid); return err }); err != nil {
		return nil, err
	}
	rep.Progress(ctx, jobs.Progress{Stage: "reading_label", Percent: 20})
	mode := s.Cfg.LLM.VisionCoords
	var out scanOut
	_, err = pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "product_scan", Prompt: "product_scan", Locale: job.Locale,
		Data: map[string]any{"Coords": mode, "Width": img.Width, "Height": img.Height, "SkinType": p.Skin.SkinType,
			"Concerns": strings.Join(p.Skin.Concerns, ", ")},
		User:      llm.UserBlocks(llm.ImageBlock(img), llm.TextBlock(fmt.Sprintf("Image size: %d x %d pixels. Read the product label.", img.Width, img.Height))),
		MaxTokens: 8000, Effort: llm.EffortMedium,
	}, &out, func(o *scanOut) error {
		if !o.IsLabel {
			if strings.TrimSpace(o.RejectReason) == "" {
				return errors.New("reject_reason required when is_label is false")
			}
			return nil
		}
		if len(o.Ingredients) == 0 || len(o.Ingredients) > 80 {
			return errors.New("ingredients must list 1-80 entries")
		}
		if !kit.OneOf(o.Category, Categories...) {
			return errors.New("invalid category")
		}
		if o.Fit.Score < 1 || o.Fit.Score > 10 {
			return errors.New("fit.score must be 1-10")
		}
		if w, bad := kit.ContainsBannedJSON(o); bad {
			return fmt.Errorf("remove unsafe content: %s", w)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !out.IsLabel {
		return map[string]any{"status": "rejected", "reason": out.RejectReason}, nil
	}
	rep.Progress(ctx, jobs.Progress{Stage: "checking_routine", Percent: 70})
	ingredients := make([]string, 0, len(out.Ingredients))
	for _, ing := range out.Ingredients {
		if n := strings.TrimSpace(ing.Name); n != "" {
			ingredients = append(ingredients, n)
		}
	}
	actives := Actives(ingredients)
	var result ProductScan
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		prod, err := upsertScannedProduct(ctx, tx, uid, strings.TrimSpace(out.Name), strings.TrimSpace(out.Brand), out.Category, ingredients, actives)
		if err != nil {
			return err
		}
		routine, err := LoadRoutineTx(ctx, tx, uid)
		if err != nil {
			return err
		}
		steps := append(append([]Step{}, routine.AM...), routine.PM...)
		srcs, err := StepSources(ctx, tx, steps)
		if err != nil {
			return err
		}
		label := strings.TrimSpace(prod.Brand + " " + prod.Name)
		all := Check(append(srcs, Source{Label: label, Ingredients: ingredients}))
		conflicts := []Conflict{}
		for _, c := range all {
			if c.A == label || c.B == label {
				conflicts = append(conflicts, c)
			}
		}
		fit := out.Fit
		fit.Score = AdjustFit(fit.Score, conflicts)
		fit.Good, fit.Watch = nonNil(fit.Good), nonNil(fit.Watch)
		result = ProductScan{Product: prod, Fit: fit, Conflicts: conflicts,
			Annotations: ingredientAnnotations(out.Ingredients, conflicts, fit.Watch, mode, row)}
		_, err = tx.Exec(ctx, `INSERT INTO user_products (user_id, product_id, status, photo_id, analysis) VALUES ($1, $2, 'scanned', $3, $4)
			ON CONFLICT (user_id, product_id) DO UPDATE SET photo_id = EXCLUDED.photo_id, analysis = EXCLUDED.analysis`,
			uid, prod.ID, in.PhotoID, kit.JSONB(map[string]any{"fit": fit, "conflicts": conflicts, "annotations": result.Annotations}))
		return err
	})
	if err != nil {
		return nil, err
	}
	if ph, err := s.Media.View(ctx, row); err == nil {
		result.Photo = ph
	}
	s.Tracker.Track(ctx, &uid, analytics.EventProductScanned, map[string]any{"category": out.Category, "count": len(result.Conflicts)})
	return result, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// upsertScannedProduct reuses a catalog or own product with the same brand+name, otherwise inserts one.
func upsertScannedProduct(ctx context.Context, tx pgx.Tx, uid uuid.UUID, name, brand, category string, ingredients, actives []string) (Product, error) {
	if name == "" {
		name = "Scanned " + category
	}
	p, err := scanProduct(tx.QueryRow(ctx, `SELECT `+productColumns+` FROM skincare_products
		WHERE lower(name) = lower($1) AND lower(brand) = lower($2) AND (created_by IS NULL OR created_by = $3)
		ORDER BY created_by NULLS FIRST LIMIT 1`, name, brand, uid))
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return p, err
	}
	return scanProduct(tx.QueryRow(ctx, `INSERT INTO skincare_products (created_by, name, brand, category, ingredients, actives, description)
		VALUES ($1, $2, $3, $4, $5, $6, '') RETURNING `+productColumns, uid, name, brand, category, ingredients, actives))
}

func ingredientAnnotations(ings []scanIngredient, conflicts []Conflict, watch []string, mode string, row media.Row) []vision.Annotation {
	out := []vision.Annotation{}
	for i, ing := range ings {
		box := vision.NormalizeBox(ing.Box, mode, row.AnalysisWidth, row.AnalysisHeight)
		if box == nil {
			continue
		}
		n := Normalize(ing.Name)
		cat, note := "ok", ""
		for _, c := range conflicts {
			if c.Ingredients[0] == n || c.Ingredients[1] == n {
				cat, note = "conflict", c.Reason
				break
			}
		}
		if cat == "ok" {
			for _, w := range watch {
				wn := Normalize(w)
				if wn != "" && (strings.Contains(n, wn) || strings.Contains(wn, n)) {
					cat = "watch"
					break
				}
			}
		}
		out = append(out, vision.Annotation{ID: fmt.Sprintf("ing-%d", i), Kind: vision.KindBox, Label: ing.Name, Category: cat, Coords: box,
			Payload: map[string]string{"ingredient": ing.Name, "note": note}})
	}
	return out
}

var _ = time.Now
