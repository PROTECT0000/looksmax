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
	SugarG   float64 `json:"sugar_g" jsonschema:"description=Total sugars in g per 100 g (part of carbs_g)"`
	SodiumMg float64 `json:"sodium_mg" jsonschema:"description=Sodium in mg per 100 g\\, including salt\\, soy sauce\\, stock and sauces"`
}

func (e Per100Estimate) Macros() Macros {
	return Macros{e.Kcal, e.ProteinG, e.CarbsG, e.FatG, e.FiberG, Opt(e.SugarG), Opt(e.SodiumMg)}
}

// Plausibility limits for model estimates.
const (
	MaxSodiumPer100Mg = 8000.0 // soy sauce is about 5500 mg per 100 g
	MaxItemSodiumMg   = 5000.0
	MaxItemSugarG     = 200.0
)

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
	if e.SugarG < 0 || e.SugarG > 100 {
		return fmt.Errorf("sugar_g must be 0-100 per 100 g")
	}
	if e.SugarG > e.CarbsG*1.05+2 {
		return fmt.Errorf("sugar_g %.1f cannot exceed carbs_g %.1f (sugar is part of carbs)", e.SugarG, e.CarbsG)
	}
	if e.SodiumMg < 0 || e.SodiumMg > MaxSodiumPer100Mg {
		return fmt.Errorf("sodium_mg must be 0-%.0f per 100 g", MaxSodiumPer100Mg)
	}
	return nil
}

// ValidateEstimate checks a per-100 g estimate and the per-item sugar and sodium it implies for grams
// (sodium 0-5000 mg, sugar 0-200 g per item).
func ValidateEstimate(e Per100Estimate, grams float64) error {
	if err := ValidatePer100(e); err != nil {
		return err
	}
	if v := e.SodiumMg * grams / 100; v > MaxItemSodiumMg {
		return fmt.Errorf("sodium %.0f mg for %.0f g exceeds %.0f mg per item; check sodium_mg per 100 g", v, grams, MaxItemSodiumMg)
	}
	if v := e.SugarG * grams / 100; v > MaxItemSugarG {
		return fmt.Errorf("sugar %.0f g for %.0f g exceeds %.0f g per item; check sugar_g per 100 g", v, grams, MaxItemSugarG)
	}
	return nil
}

type parsedItem struct {
	DisplayName string         `json:"display_name" jsonschema:"description=Short everyday name in the user's language"`
	Name        string         `json:"name" jsonschema:"description=Canonical English food name\\, e.g. Fried rice"`
	LocalName   string         `json:"local_name" jsonschema:"description=Indonesian name when applicable (e.g. nasi goreng)\\, otherwise empty"`
	Quantity    string         `json:"quantity" jsonschema:"description=Quantity as the user wrote it\\, e.g. 2 skewers"`
	Grams       float64        `json:"grams" jsonschema:"description=Estimated edible weight in grams for the stated quantity"`
	EstPer100g  Per100Estimate `json:"est_per_100g" jsonschema:"description=Fallback nutrition estimate per 100 g\\, used only if the catalog has no match"`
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
		if err := ValidateEstimate(it.EstPer100g, it.Grams); err != nil {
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
	// The diary shows the name in the user's language; older outputs without display_name fall back to "Name (local)".
	name := strings.TrimSpace(it.DisplayName)
	if name == "" {
		name = it.Name
		if it.LocalName != "" && !strings.EqualFold(it.LocalName, it.Name) {
			name = it.Name + " (" + it.LocalName + ")"
		}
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
	ai["sugar_g"], ai["sodium_mg"] = ri.Nutrition.SugarG, ri.Nutrition.SodiumMg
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
