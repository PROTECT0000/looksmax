package nutrition

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/llm"
)

// Per100Estimate is the model's per-100 g estimate, used only when no catalog food matches (flagged estimated).
type Per100Estimate struct {
	Kcal     float64 `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
	FiberG   float64 `json:"fiber_g"`
}

func (e Per100Estimate) Macros() Macros {
	return Macros{e.Kcal, e.ProteinG, e.CarbsG, e.FatG, e.FiberG}
}

// ValidatePer100 checks that a per-100 g estimate is physically plausible.
func ValidatePer100(e Per100Estimate) error {
	if e.Kcal < 0 || e.Kcal > 900 || e.ProteinG < 0 || e.CarbsG < 0 || e.FatG < 0 || e.FiberG < 0 {
		return fmt.Errorf("per-100 g values out of range")
	}
	if e.ProteinG+e.CarbsG+e.FatG+e.FiberG > 101 {
		return fmt.Errorf("macros exceed 100 g per 100 g")
	}
	calc := 4*e.ProteinG + 4*e.CarbsG + 9*e.FatG
	if math.Abs(calc-e.Kcal) > 0.3*math.Max(e.Kcal, calc)+25 {
		return fmt.Errorf("kcal %.0f inconsistent with macros (%.0f)", e.Kcal, calc)
	}
	return nil
}

type parsedItem struct {
	Name       string         `json:"name" jsonschema:"description=Canonical English food name\\, e.g. Fried rice"`
	LocalName  string         `json:"local_name" jsonschema:"description=Indonesian name when applicable (e.g. nasi goreng)\\, otherwise empty"`
	Quantity   string         `json:"quantity" jsonschema:"description=Quantity as the user wrote it\\, e.g. 2 skewers"`
	Grams      float64        `json:"grams" jsonschema:"description=Estimated edible weight in grams for the stated quantity"`
	EstPer100g Per100Estimate `json:"est_per_100g" jsonschema:"description=Fallback nutrition estimate per 100 g\\, used only if the catalog has no match"`
}

type parsedText struct {
	Items []parsedItem `json:"items"`
}

func validateParsed(p *parsedText) error {
	if len(p.Items) == 0 {
		return fmt.Errorf("no food items found; return at least one item or explain nothing was food")
	}
	if len(p.Items) > 15 {
		return fmt.Errorf("too many items (max 15)")
	}
	for i, it := range p.Items {
		if strings.TrimSpace(it.Name) == "" {
			return fmt.Errorf("item %d: name is required", i)
		}
		if it.Grams <= 0 || it.Grams > 2000 {
			return fmt.Errorf("item %d (%s): grams must be between 1 and 2000", i, it.Name)
		}
		if err := ValidatePer100(it.EstPer100g); err != nil {
			return fmt.Errorf("item %d (%s): %v", i, it.Name, err)
		}
	}
	return nil
}

// ParseText asks the model to split free text into items; then each item is matched to the catalog and its
// nutrition is computed in Go. Unmatched items use the model's per-100 g estimate and are flagged estimated.
func (s *Service) ParseText(ctx context.Context, uid uuid.UUID, locale, text string) ([]ResolvedItem, error) {
	var out parsedText
	_, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "food_parse_text", Prompt: "food_parse_text", Locale: locale,
		User: llm.UserText("Meal description:\n" + text), MaxTokens: 3000, Effort: llm.EffortLow,
	}, &out, validateParsed)
	if err != nil {
		return nil, err
	}
	var items []ResolvedItem
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		for _, it := range out.Items {
			ri, err := s.resolveParsed(ctx, tx, it)
			if err != nil {
				return err
			}
			items = append(items, ri)
		}
		return nil
	})
	return items, err
}

func (s *Service) resolveParsed(ctx context.Context, tx pgx.Tx, it parsedItem) (ResolvedItem, error) {
	m, err := MatchFood(ctx, tx, s.Search, it.Name, it.LocalName)
	if err != nil {
		return ResolvedItem{}, err
	}
	name := it.Name
	if it.LocalName != "" && !strings.EqualFold(it.LocalName, it.Name) {
		name = it.Name + " (" + it.LocalName + ")"
	}
	ai := map[string]any{"name": it.Name, "local_name": it.LocalName, "quantity": it.Quantity, "grams": it.Grams,
		"est_per_100g": it.EstPer100g}
	ri := ResolvedItem{Name: name, Grams: it.Grams, Nutrition: it.EstPer100g.Macros().ForGrams(it.Grams), Estimated: true, AIOriginal: ai}
	if m.OK() {
		id := m.Food.ID
		ri.FoodID, ri.Nutrition, ri.Estimated = &id, m.Food.Per100().ForGrams(it.Grams), false
	}
	// ai_original carries top-level nutrition keys (kcal, protein_g, ...) of what the pipeline proposed.
	ai["kcal"], ai["protein_g"], ai["carbs_g"], ai["fat_g"], ai["fiber_g"] = ri.Nutrition.Kcal, ri.Nutrition.ProteinG, ri.Nutrition.CarbsG, ri.Nutrition.FatG, ri.Nutrition.FiberG
	return ri, nil
}

// LogText parses and stores a meal from free text.
func (s *Service) LogText(ctx context.Context, uid uuid.UUID, locale, text, meal string, date time.Time, tz string) (FoodLog, error) {
	items, err := s.ParseText(ctx, uid, locale, text)
	if err != nil {
		return FoodLog{}, err
	}
	var log FoodLog
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		id, err := s.CreateLogTx(ctx, tx, uid, tz, CreateLogInput{Meal: meal, Date: date, Source: "text", Note: text, Items: items})
		if err != nil {
			return err
		}
		logs, err := LoadLogsTx(ctx, tx, "l.id = $1", id)
		if err != nil || len(logs) == 0 {
			return err
		}
		log = logs[0]
		return nil
	})
	return log, err
}
