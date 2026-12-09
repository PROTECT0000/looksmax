// Package foodlens implements Food Lens: photo → vision detection with boxes → catalog matching → nutrition
// computed in Go → user corrections (deterministic recalc, add-by-box) → saved food log.
package foodlens

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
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
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/metrics"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

type Service struct {
	Cfg       config.Config
	DB        *db.DB
	LLM       llm.Client
	Search    *vectorsearch.Searcher
	Media     *media.Service
	Nutrition *nutrition.Service
	Tracker   analytics.Tracker
	Log       *slog.Logger
}

// Item is a FoodLensItem in API shape.
type Item struct {
	ID string `json:"id"`
	// Name is shown to the user, in their language (e.g. "Kerupuk udang"); CanonicalName is the model's English
	// name, used for catalog matching.
	Name            string           `json:"name"`
	CanonicalName   string           `json:"canonical_name,omitempty"`
	LocalName       string           `json:"local_name,omitempty"`
	Box             []float64        `json:"box"`
	Grams           float64          `json:"grams"`
	Household       string           `json:"household,omitempty"`
	Cooking         string           `json:"cooking,omitempty"`
	HiddenCalories  []string         `json:"hidden_calories"`
	Confidence      float64          `json:"confidence"`
	FoodID          *uuid.UUID       `json:"food_id,omitempty"`
	MatchSimilarity *float64         `json:"match_similarity,omitempty"`
	Estimated       bool             `json:"estimated"`
	Nutrition       nutrition.Macros `json:"nutrition"`
	Per100g         nutrition.Macros `json:"per_100g"`
}

// AIOriginal is what the model proposed for an item before user edits.
type AIOriginal struct {
	Name      string     `json:"name"`
	LocalName string     `json:"local_name,omitempty"`
	Grams     float64    `json:"grams"`
	FoodID    *uuid.UUID `json:"food_id,omitempty"`
	Box       []float64  `json:"box,omitempty"`
	// Macros are inlined so ai_original has top-level kcal/protein_g/.../sugar_g/sodium_mg keys (analytics views rely on "kcal").
	nutrition.Macros
}

// storedItem is the JSON persisted in food_scans.items.
type storedItem struct {
	Item
	AIEstPer100g nutrition.Macros `json:"ai_est_per_100g"`
	AIOriginal   *AIOriginal      `json:"ai_original,omitempty"`
}

type DayInfo struct {
	TargetKcal    float64 `json:"target_kcal"`
	ConsumedKcal  float64 `json:"consumed_kcal"`
	RemainingKcal float64 `json:"remaining_kcal"`
}

type ScanPhoto struct {
	ID             uuid.UUID `json:"id"`
	URL            string    `json:"url"`
	AnalysisWidth  int       `json:"analysis_width"`
	AnalysisHeight int       `json:"analysis_height"`
}

// Scan is the FoodScan API shape.
type Scan struct {
	ID      uuid.UUID        `json:"id"`
	Status  string           `json:"status"`
	Message string           `json:"message,omitempty"`
	Photo   *ScanPhoto       `json:"photo"`
	Items   []Item           `json:"items"`
	Totals  nutrition.Macros `json:"totals"`
	Day     DayInfo          `json:"day"`
}

// ---------------------------------------------------------------------------
// Vision detection
// ---------------------------------------------------------------------------

type detectItem struct {
	DisplayName    string                   `json:"display_name" jsonschema:"description=Short everyday name in the user's language"`
	Name           string                   `json:"name" jsonschema:"description=Canonical English food name"`
	LocalName      string                   `json:"local_name" jsonschema:"description=Indonesian name if the dish is Indonesian\\, else empty"`
	Box            []float64                `json:"box" jsonschema:"description=Bounding box [x1\\, y1\\, x2\\, y2] in the coordinate system described in the instructions"`
	Grams          float64                  `json:"grams" jsonschema:"description=Estimated edible grams visible"`
	Household      string                   `json:"household" jsonschema:"description=Household measure\\, e.g. 1 cup\\, 2 pieces"`
	Cooking        string                   `json:"cooking" jsonschema:"description=Cooking method\\, e.g. deep-fried\\, steamed\\, grilled"`
	HiddenCalories []string                 `json:"hidden_calories" jsonschema:"description=Likely hidden calories such as frying oil\\, coconut milk\\, sugar\\, sauce"`
	Confidence     float64                  `json:"confidence" jsonschema:"description=0..1 confidence in the identification"`
	EstPer100g     nutrition.Per100Estimate `json:"est_per_100g" jsonschema:"description=Fallback nutrition per 100 g if the catalog has no match"`
}

type detectOut struct {
	IsFood       bool         `json:"is_food"`
	RejectReason string       `json:"reject_reason" jsonschema:"description=Why the photo cannot be analysed (not food\\, too blurry\\, too dark); empty when is_food is true"`
	Items        []detectItem `json:"items"`
}

// validateDetect checks structure and coordinate ranges of the model output.
func validateDetect(o *detectOut, mode string, w, h int, maxItems int) error {
	return validateDetectBoxes(o, mode, w, h, maxItems, true)
}

func checkBox(i int, it detectItem, maxX, maxY float64) error {
	if len(it.Box) != 4 {
		return fmt.Errorf("item %d (%s): box must have 4 numbers", i, it.Name)
	}
	for j, v := range it.Box {
		lim := maxX
		if j%2 == 1 {
			lim = maxY
		}
		if v < -0.02*lim || v > 1.02*lim || math.IsNaN(v) {
			return fmt.Errorf("item %d (%s): box coordinate %v outside 0..%v", i, it.Name, v, lim)
		}
	}
	if it.Box[2] <= it.Box[0] || it.Box[3] <= it.Box[1] {
		return fmt.Errorf("item %d (%s): box must be [x1, y1, x2, y2] with x2>x1 and y2>y1", i, it.Name)
	}
	return nil
}

// validateDetectBoxes validates detection output; region detection keeps the user's box, so its boxes are not checked.
func validateDetectBoxes(o *detectOut, mode string, w, h int, maxItems int, checkBoxes bool) error {
	if !o.IsFood {
		if strings.TrimSpace(o.RejectReason) == "" {
			return errors.New("reject_reason is required when is_food is false")
		}
		return nil
	}
	if len(o.Items) == 0 {
		return errors.New("is_food is true but no items were returned")
	}
	if len(o.Items) > maxItems {
		return fmt.Errorf("at most %d items", maxItems)
	}
	maxX, maxY := float64(w), float64(h)
	if mode == "normalized_1000" {
		maxX, maxY = 1000, 1000
	}
	for i, it := range o.Items {
		if strings.TrimSpace(it.Name) == "" {
			return fmt.Errorf("item %d: name required", i)
		}
		if checkBoxes {
			if err := checkBox(i, it, maxX, maxY); err != nil {
				return err
			}
		}
		if it.Grams <= 0 || it.Grams > 2000 {
			return fmt.Errorf("item %d (%s): grams must be 1-2000", i, it.Name)
		}
		if it.Confidence < 0 || it.Confidence > 1 {
			return fmt.Errorf("item %d (%s): confidence must be 0..1", i, it.Name)
		}
		if err := nutrition.ValidateEstimate(it.EstPer100g, it.Grams); err != nil {
			return fmt.Errorf("item %d (%s): %v", i, it.Name, err)
		}
	}
	return nil
}

func (s *Service) coordsMode() string {
	if s.Cfg.LLM.VisionCoords == "normalized_1000" {
		return "normalized_1000"
	}
	return "pixels"
}

func (s *Service) detect(ctx context.Context, locale string, img llm.Image, task string, maxItems int) (detectOut, pipelines.Result, error) {
	var out detectOut
	mode := s.coordsMode()
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: task, Prompt: task, Locale: locale,
		Data: map[string]any{"Coords": mode, "Width": img.Width, "Height": img.Height, "MaxItems": maxItems},
		User: llm.UserBlocks(llm.ImageBlock(img), llm.TextBlock(fmt.Sprintf(
			"Image size: %d x %d pixels. Identify the food items and return JSON.", img.Width, img.Height))),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &out, func(o *detectOut) error {
		return validateDetectBoxes(o, mode, img.Width, img.Height, maxItems, task == "food_detect")
	})
	return out, res, err
}

// displayName is the user-facing name: the model's display_name, else its canonical English name.
func displayName(d detectItem) string {
	if n := strings.TrimSpace(d.DisplayName); n != "" {
		return n
	}
	return strings.TrimSpace(d.Name)
}

// resolveItem matches a detected item to the catalog and computes its nutrition in Go.
func (s *Service) resolveItem(ctx context.Context, tx pgx.Tx, d detectItem, box []float64) (storedItem, error) {
	it := storedItem{Item: Item{
		ID: uuid.NewString(), Name: displayName(d), CanonicalName: strings.TrimSpace(d.Name), LocalName: strings.TrimSpace(d.LocalName), Box: box,
		Grams: kit.Round1(d.Grams), Household: d.Household, Cooking: d.Cooking, HiddenCalories: nonNil(d.HiddenCalories),
		Confidence: kit.Round2(d.Confidence),
	}, AIEstPer100g: d.EstPer100g.Macros()}
	m, err := nutrition.MatchFood(ctx, tx, s.Search, it.CanonicalName, it.LocalName)
	if err != nil {
		return it, err
	}
	sim := kit.Round2(m.Similarity)
	if m.Food != nil {
		it.MatchSimilarity = &sim
	}
	if m.OK() {
		id := m.Food.ID
		it.FoodID = &id
		it.Per100g = m.Food.Per100()
	} else {
		it.Estimated = true
		it.Per100g = it.AIEstPer100g
	}
	it.Nutrition = it.Per100g.ForGrams(it.Grams)
	it.AIOriginal = &AIOriginal{Name: it.CanonicalName, LocalName: it.LocalName, Grams: it.Grams, FoodID: it.FoodID, Macros: it.Nutrition, Box: box}
	return it, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Progress receives pipeline stages (detecting, matching, done).
type Progress func(stage, message string)

// Run executes the full scan pipeline for a photo and stores the draft scan.
func (s *Service) Run(ctx context.Context, uid uuid.UUID, locale string, photoID uuid.UUID, progress Progress) (Scan, error) {
	if progress == nil {
		progress = func(string, string) {}
	}
	img, row, err := s.Media.LoadForLLM(ctx, uid, photoID)
	if err != nil {
		return Scan{}, err
	}
	var scanID uuid.UUID
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO food_scans (user_id, photo_id, status) VALUES ($1, $2, 'running') RETURNING id`, uid, photoID).Scan(&scanID)
	})
	if err != nil {
		return Scan{}, err
	}
	progress("detecting", "Detecting items")
	out, res, err := s.detect(ctx, locale, img, "food_detect", 20)
	if err != nil {
		s.finishFailed(ctx, uid, scanID, err)
		metrics.FoodLensScans.WithLabelValues("failed").Inc()
		return Scan{}, err
	}
	status, message := "ready", ""
	var items []storedItem
	if !out.IsFood {
		status, message = "rejected", out.RejectReason
	} else {
		progress("matching", "Matching nutrition")
		err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			for _, d := range out.Items {
				box := vision.NormalizeBox(d.Box, s.coordsMode(), row.AnalysisWidth, row.AnalysisHeight)
				if box == nil {
					continue
				}
				it, err := s.resolveItem(ctx, tx, d, box)
				if err != nil {
					return err
				}
				items = append(items, it)
			}
			return nil
		})
		if err != nil {
			s.finishFailed(ctx, uid, scanID, err)
			metrics.FoodLensScans.WithLabelValues("failed").Inc()
			return Scan{}, err
		}
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE food_scans SET status = $2, items = $3, totals = $4, message = $5, model = $6, prompt_version = $7, updated_at = now()
			WHERE id = $1`, scanID, status, kit.JSONB(storedOrEmpty(items)), kit.JSONB(totalsOf(items)), nullStr(message), res.Model, res.PromptVersion)
		return err
	})
	if err != nil {
		return Scan{}, err
	}
	metrics.FoodLensScans.WithLabelValues(status).Inc()
	s.Tracker.Track(ctx, &uid, analytics.EventFoodScan, map[string]any{"status": status, "items": len(items)})
	progress("done", "Done")
	return s.Get(ctx, uid, scanID)
}

func (s *Service) finishFailed(ctx context.Context, uid, scanID uuid.UUID, cause error) {
	_ = s.DB.WithUserTx(context.WithoutCancel(ctx), uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE food_scans SET status = 'failed', message = $2, updated_at = now() WHERE id = $1`, scanID, kit.Truncate(cause.Error(), 300))
		return err
	})
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func storedOrEmpty(items []storedItem) []storedItem {
	if items == nil {
		return []storedItem{}
	}
	return items
}

func totalsOf(items []storedItem) nutrition.Macros {
	ms := make([]nutrition.Macros, len(items))
	for i, it := range items {
		ms[i] = it.Nutrition
	}
	return nutrition.Sum(ms)
}

type scanRow struct {
	id      uuid.UUID
	photoID *uuid.UUID
	status  string
	message *string
	items   []storedItem
}

func loadScanTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, forUpdate bool) (scanRow, error) {
	var r scanRow
	var raw []byte
	q := `SELECT id, photo_id, status, message, items FROM food_scans WHERE id = $1`
	if forUpdate {
		q += ` FOR UPDATE`
	}
	err := tx.QueryRow(ctx, q, id).Scan(&r.id, &r.photoID, &r.status, &r.message, &raw)
	if err != nil {
		return r, kit.NotFound(err)
	}
	if err := json.Unmarshal(raw, &r.items); err != nil {
		return r, err
	}
	return r, nil
}

func saveItemsTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, items []storedItem) error {
	_, err := tx.Exec(ctx, `UPDATE food_scans SET items = $2, totals = $3, updated_at = now() WHERE id = $1`,
		id, kit.JSONB(storedOrEmpty(items)), kit.JSONB(totalsOf(items)))
	return err
}

// Get loads a scan in API shape with a fresh photo URL and today's calorie context.
func (s *Service) Get(ctx context.Context, uid, id uuid.UUID) (Scan, error) {
	var (
		r    scanRow
		day  DayInfo
		prow *media.Row
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if r, err = loadScanTx(ctx, tx, id, false); err != nil {
			return err
		}
		if r.photoID != nil {
			if pr, err := media.GetRowTx(ctx, tx, *r.photoID); err == nil {
				prow = &pr
			}
		}
		day, err = s.dayInfoTx(ctx, tx, uid, totalsOf(r.items).Kcal)
		return err
	})
	if err != nil {
		return Scan{}, err
	}
	sc := Scan{ID: r.id, Status: r.status, Items: make([]Item, len(r.items)), Totals: totalsOf(r.items), Day: day}
	if r.message != nil {
		sc.Message = *r.message
	}
	for i, it := range r.items {
		sc.Items[i] = it.Item
	}
	if prow != nil {
		if p, err := s.Media.View(ctx, *prow); err == nil {
			sc.Photo = &ScanPhoto{ID: p.ID, URL: p.URL, AnalysisWidth: p.AnalysisWidth, AnalysisHeight: p.AnalysisHeight}
		}
	}
	return sc, nil
}

// dayInfoTx: consumed = already logged today; remaining = target − consumed − this scan.
func (s *Service) dayInfoTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, scanKcal float64) (DayInfo, error) {
	t, err := s.Nutrition.EnsureTargets(ctx, tx, uid)
	if err != nil {
		// Incomplete profile: still return the scan without a target.
		t = nutrition.Targets{}
	}
	today := kit.LocalToday(time.Now(), profile.Timezone(ctx, tx))
	consumed, err := nutrition.DayTotalsTx(ctx, tx, today)
	if err != nil {
		return DayInfo{}, err
	}
	return DayInfo{TargetKcal: float64(t.Calories), ConsumedKcal: consumed.Kcal,
		RemainingKcal: kit.Round1(float64(t.Calories) - consumed.Kcal - scanKcal)}, nil
}

// EditItem is one entry of a recalc/log request.
type EditItem struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Grams   float64    `json:"grams"`
	FoodID  *uuid.UUID `json:"food_id,omitempty"`
	Box     []float64  `json:"box,omitempty"`
	Removed bool       `json:"removed,omitempty"`
}

// applyEdits recomputes items deterministically (no LLM). Items not mentioned are kept unchanged.
func (s *Service) applyEdits(ctx context.Context, tx pgx.Tx, items []storedItem, edits []EditItem) ([]storedItem, error) {
	byID := map[string]EditItem{}
	for _, e := range edits {
		if e.Grams < 0 || e.Grams > 3000 {
			return nil, kit.Errs{"items": "grams must be 0-3000"}.Err()
		}
		byID[e.ID] = e
	}
	known := map[string]bool{}
	out := make([]storedItem, 0, len(items))
	for _, it := range items {
		known[it.ID] = true
		e, ok := byID[it.ID]
		if !ok {
			out = append(out, it)
			continue
		}
		if e.Removed {
			continue
		}
		if e.Grams > 0 {
			it.Grams = kit.Round1(e.Grams)
		}
		if vision.ValidBox(e.Box) {
			it.Box = e.Box
		}
		newName := strings.TrimSpace(e.Name)
		switch {
		case e.FoodID != nil && (it.FoodID == nil || *e.FoodID != *it.FoodID):
			f, err := nutrition.FoodByID(ctx, tx, *e.FoodID)
			if err != nil {
				return nil, kit.Errs{"items": "unknown food_id"}.Err()
			}
			id := f.ID
			it.FoodID, it.Per100g, it.Estimated, it.MatchSimilarity = &id, f.Per100(), false, nil
			it.LocalName = f.LocalName
			if newName == "" {
				newName = f.Name
			}
			it.Name = newName
		case newName != "" && kit.NormalizeText(newName) != kit.NormalizeText(it.Name):
			it.Name = newName
			it.LocalName = ""
			m, err := nutrition.MatchFood(ctx, tx, s.Search, newName, "")
			if err != nil {
				return nil, err
			}
			if m.OK() {
				id, sim := m.Food.ID, kit.Round2(m.Similarity)
				it.FoodID, it.Per100g, it.Estimated, it.MatchSimilarity = &id, m.Food.Per100(), false, &sim
				it.LocalName = m.Food.LocalName
			} else {
				// No catalog match: fall back to the model's estimate for this item.
				it.FoodID, it.Per100g, it.Estimated, it.MatchSimilarity = nil, it.AIEstPer100g, true, nil
			}
		}
		it.Nutrition = it.Per100g.ForGrams(it.Grams)
		out = append(out, it)
	}
	for id := range byID {
		if !known[id] {
			return nil, kit.Errs{"items": "unknown item id " + id}.Err()
		}
	}
	return out, nil
}

var errLogged = httpx.NewError(http.StatusConflict, "scan_logged", "this scan was already saved to your log")

// Recalc applies user corrections and returns the updated scan.
func (s *Service) Recalc(ctx context.Context, uid, id uuid.UUID, edits []EditItem) (Scan, error) {
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := loadScanTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.status == "logged" {
			return errLogged
		}
		items, err := s.applyEdits(ctx, tx, r.items, edits)
		if err != nil {
			return err
		}
		return saveItemsTx(ctx, tx, id, items)
	})
	if err != nil {
		return Scan{}, err
	}
	return s.Get(ctx, uid, id)
}

// AddItem crops the region the user drew and detects a single food item in it.
func (s *Service) AddItem(ctx context.Context, uid uuid.UUID, locale string, id uuid.UUID, box []float64) (Item, error) {
	if !vision.ValidBox(box) {
		return Item{}, kit.Errs{"box": "must be [x1,y1,x2,y2] within 0..1"}.Err()
	}
	var r scanRow
	var prow media.Row
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if r, err = loadScanTx(ctx, tx, id, false); err != nil {
			return err
		}
		if r.status == "logged" {
			return errLogged
		}
		if r.photoID == nil {
			return httpx.NewError(http.StatusConflict, "photo_missing", "the scan photo was deleted")
		}
		prow, err = media.GetRowTx(ctx, tx, *r.photoID)
		return err
	})
	if err != nil {
		return Item{}, err
	}
	img, _, err := s.Media.CropForLLM(ctx, prow, box, 0.1)
	if err != nil {
		return Item{}, err
	}
	out, _, err := s.detect(ctx, locale, img, "food_detect_region", 1)
	if err != nil {
		return Item{}, kit.LLMError(err)
	}
	if !out.IsFood || len(out.Items) == 0 {
		msg := out.RejectReason
		if msg == "" {
			msg = "no food found in the selected area"
		}
		return Item{}, httpx.NewError(http.StatusUnprocessableEntity, "no_food_in_region", msg)
	}
	var added storedItem
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := loadScanTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		added, err = s.resolveItem(ctx, tx, out.Items[0], kit.Clone(box))
		if err != nil {
			return err
		}
		return saveItemsTx(ctx, tx, id, append(cur.items, added))
	})
	return added.Item, err
}

// LogScan saves the (corrected) scan to the food log and records correction metrics and learned aliases.
// portion is the share of the photographed food actually eaten: it scales the logged grams and nutrition, while
// the scan itself (and the AI-vs-corrected accuracy metric) keeps describing the whole plate.
func (s *Service) LogScan(ctx context.Context, uid, id uuid.UUID, meal string, date *time.Time, edits []EditItem, portion float64) (nutrition.FoodLog, error) {
	var log nutrition.FoodLog
	var ratios []float64
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		r, err := loadScanTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if r.status == "logged" {
			return errLogged
		}
		if r.status != "ready" {
			return httpx.NewError(http.StatusConflict, "scan_not_ready", "this scan has no items to log")
		}
		items, err := s.applyEdits(ctx, tx, r.items, edits)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return kit.Errs{"items": "nothing left to log"}.Err()
		}
		tz := profile.Timezone(ctx, tx)
		d := kit.LocalToday(time.Now(), tz)
		if date != nil {
			d = *date
		}
		resolved := make([]nutrition.ResolvedItem, len(items))
		for i, it := range items {
			resolved[i] = nutrition.ResolvedItem{FoodID: it.FoodID, Name: it.Name, Grams: kit.Round1(it.Grams * portion),
				Nutrition: it.Nutrition.Scale(portion), Estimated: it.Estimated, Box: it.Box}
			if it.AIOriginal != nil {
				resolved[i].AIOriginal = it.AIOriginal
				if it.AIOriginal.Kcal > 0 {
					ratios = append(ratios, CorrectionRatio(it.AIOriginal.Kcal, it.Nutrition.Kcal))
				}
				if ShouldLearnAlias(it.AIOriginal, it.Item) {
					if _, err := tx.Exec(ctx, `SELECT food_alias_bump($1, $2)`, *it.FoodID, it.AIOriginal.Name); err != nil {
						return err
					}
				}
			}
		}
		logID, err := s.Nutrition.CreateLogTx(ctx, tx, uid, tz, nutrition.CreateLogInput{
			Meal: meal, Date: d, Source: "photo", ScanID: &id, PhotoID: r.photoID, Items: resolved})
		if err != nil {
			return err
		}
		if err := saveItemsTx(ctx, tx, id, items); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE food_scans SET status = 'logged', updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		logs, err := nutrition.LoadLogsTx(ctx, tx, "l.id = $1", logID)
		if err == nil && len(logs) > 0 {
			log = logs[0]
		}
		return err
	})
	if err != nil {
		return log, err
	}
	for _, r := range ratios {
		metrics.FoodLensCorrection.Observe(r)
	}
	metrics.FoodLensScans.WithLabelValues("logged").Inc()
	s.Tracker.Track(ctx, &uid, analytics.EventFoodLogged, map[string]any{"source": "photo", "items": len(log.Items)})
	logs := []nutrition.FoodLog{log}
	s.Nutrition.AttachPhotos(ctx, uid, logs)
	return logs[0], nil
}

// CorrectionRatio is |final − ai| / ai kcal (0 when ai is 0).
func CorrectionRatio(ai, final float64) float64 {
	if ai <= 0 {
		return 0
	}
	return math.Abs(final-ai) / ai
}

// ShouldLearnAlias reports whether the user renamed an item to a catalog food different from the model's guess;
// the model's name then becomes a learned alias of that food (hits accumulate across users).
func ShouldLearnAlias(ai *AIOriginal, final Item) bool {
	if ai == nil || final.FoodID == nil || strings.TrimSpace(ai.Name) == "" {
		return false
	}
	if ai.FoodID != nil && *ai.FoodID == *final.FoodID {
		return false
	}
	return kit.NormalizeText(ai.Name) != kit.NormalizeText(final.Name)
}
