package nutrition

import (
	"time"

	"github.com/google/uuid"

	"looksmax/internal/app/kit"
	"looksmax/internal/media"
)

// Macros are absolute amounts (or per-100 g values when used as such).
type Macros struct {
	Kcal     float64 `json:"kcal"`
	ProteinG float64 `json:"protein_g"`
	CarbsG   float64 `json:"carbs_g"`
	FatG     float64 `json:"fat_g"`
	FiberG   float64 `json:"fiber_g"`
}

// ForGrams scales per-100 g values to an amount.
func (m Macros) ForGrams(g float64) Macros {
	f := g / 100
	return Macros{Kcal: m.Kcal * f, ProteinG: m.ProteinG * f, CarbsG: m.CarbsG * f, FatG: m.FatG * f, FiberG: m.FiberG * f}.Round()
}

func (m Macros) Add(o Macros) Macros {
	return Macros{m.Kcal + o.Kcal, m.ProteinG + o.ProteinG, m.CarbsG + o.CarbsG, m.FatG + o.FatG, m.FiberG + o.FiberG}
}

func (m Macros) Sub(o Macros) Macros {
	return Macros{m.Kcal - o.Kcal, m.ProteinG - o.ProteinG, m.CarbsG - o.CarbsG, m.FatG - o.FatG, m.FiberG - o.FiberG}
}

// Round rounds every field to one decimal.
func (m Macros) Round() Macros {
	return Macros{kit.Round1(m.Kcal), kit.Round1(m.ProteinG), kit.Round1(m.CarbsG), kit.Round1(m.FatG), kit.Round1(m.FiberG)}
}

// Sum adds macros.
func Sum(items []Macros) Macros {
	var t Macros
	for _, m := range items {
		t = t.Add(m)
	}
	return t.Round()
}

// TargetMacros converts targets to Macros.
func (t Targets) Macros() Macros {
	return Macros{Kcal: float64(t.Calories), ProteinG: float64(t.ProteinG), CarbsG: float64(t.CarbsG), FatG: float64(t.FatG), FiberG: float64(t.FiberG)}
}

// Food is a catalog row.
type Food struct {
	ID              uuid.UUID `json:"id"`
	Slug            string    `json:"-"`
	Name            string    `json:"name"`
	LocalName       string    `json:"local_name"`
	Aliases         []string  `json:"-"`
	Category        string    `json:"category"`
	KcalPer100g     float64   `json:"kcal_per_100g"`
	ProteinPer100g  float64   `json:"protein_per_100g"`
	CarbsPer100g    float64   `json:"carbs_per_100g"`
	FatPer100g      float64   `json:"fat_per_100g"`
	FiberPer100g    float64   `json:"fiber_per_100g"`
	DefaultServingG float64   `json:"default_serving_g"`
	ServingLabel    string    `json:"serving_label"`
}

// Per100 returns the per-100 g macros.
func (f Food) Per100() Macros {
	return Macros{f.KcalPer100g, f.ProteinPer100g, f.CarbsPer100g, f.FatPer100g, f.FiberPer100g}
}

// DisplayName prefers "Name (local)".
func (f Food) DisplayName() string {
	if f.LocalName != "" && f.LocalName != f.Name {
		return f.Name + " (" + f.LocalName + ")"
	}
	return f.Name
}

// LogItem is a food_log_items row in API shape.
type LogItem struct {
	ID        uuid.UUID  `json:"id"`
	FoodID    *uuid.UUID `json:"food_id,omitempty"`
	Name      string     `json:"name"`
	Grams     float64    `json:"grams"`
	Kcal      float64    `json:"kcal"`
	ProteinG  float64    `json:"protein_g"`
	CarbsG    float64    `json:"carbs_g"`
	FatG      float64    `json:"fat_g"`
	FiberG    float64    `json:"fiber_g"`
	Estimated bool       `json:"estimated"`
	Box       []float64  `json:"box,omitempty"`
}

func (i LogItem) Macros() Macros { return Macros{i.Kcal, i.ProteinG, i.CarbsG, i.FatG, i.FiberG} }

// FoodLog is the API shape of a logged meal.
type FoodLog struct {
	ID       uuid.UUID    `json:"id"`
	Meal     string       `json:"meal"`
	LoggedAt time.Time    `json:"logged_at"`
	LoggedOn kit.Date     `json:"logged_on"`
	Source   string       `json:"source"`
	Photo    *media.Photo `json:"photo,omitempty"`
	Note     string       `json:"note"`
	Totals   Macros       `json:"totals"`
	Items    []LogItem    `json:"items"`
	photoID  *uuid.UUID
}

// ResolvedItem is an item ready to be stored (nutrition already computed in Go).
type ResolvedItem struct {
	FoodID     *uuid.UUID
	Name       string
	Grams      float64
	Nutrition  Macros
	Estimated  bool
	Box        []float64
	AIOriginal any
}

// Meals are the allowed meal slots.
var Meals = []string{"breakfast", "lunch", "dinner", "snack"}
