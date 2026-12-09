package nutrition

import (
	"time"

	"github.com/google/uuid"

	"looksmax/internal/app/kit"
	"looksmax/internal/media"
)

// Macros are absolute amounts (or per-100 g values when used as such).
// SugarG and SodiumMg are nil when unknown (catalog foods without data, items logged before they were tracked);
// sums treat unknown values as missing, not as zero.
type Macros struct {
	Kcal     float64  `json:"kcal"`
	ProteinG float64  `json:"protein_g"`
	CarbsG   float64  `json:"carbs_g"`
	FatG     float64  `json:"fat_g"`
	FiberG   float64  `json:"fiber_g"`
	SugarG   *float64 `json:"sugar_g"`
	SodiumMg *float64 `json:"sodium_mg"`
}

// Opt returns a pointer to v (for optional nutrients).
func Opt(v float64) *float64 { return &v }

// optAdd sums two optional values: unknown + unknown = unknown, otherwise the known parts are added.
func optAdd(a, b *float64) *float64 {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return Opt(*b)
	case b == nil:
		return Opt(*a)
	}
	return Opt(*a + *b)
}

// optSub subtracts optional values; the result is unknown when either side is unknown.
func optSub(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	return Opt(*a - *b)
}

func optScale(a *float64, f float64) *float64 {
	if a == nil {
		return nil
	}
	return Opt(*a * f)
}

func optRound(a *float64) *float64 {
	if a == nil {
		return nil
	}
	return Opt(kit.Round1(*a))
}

// ForGrams scales per-100 g values to an amount.
func (m Macros) ForGrams(g float64) Macros {
	f := g / 100
	return Macros{Kcal: m.Kcal * f, ProteinG: m.ProteinG * f, CarbsG: m.CarbsG * f, FatG: m.FatG * f, FiberG: m.FiberG * f,
		SugarG: optScale(m.SugarG, f), SodiumMg: optScale(m.SodiumMg, f)}.Round()
}

// Scale multiplies every value by f (e.g. 0.5 for half a portion).
func (m Macros) Scale(f float64) Macros { return m.ForGrams(f * 100) }

func (m Macros) Add(o Macros) Macros {
	return Macros{m.Kcal + o.Kcal, m.ProteinG + o.ProteinG, m.CarbsG + o.CarbsG, m.FatG + o.FatG, m.FiberG + o.FiberG,
		optAdd(m.SugarG, o.SugarG), optAdd(m.SodiumMg, o.SodiumMg)}
}

func (m Macros) Sub(o Macros) Macros {
	return Macros{m.Kcal - o.Kcal, m.ProteinG - o.ProteinG, m.CarbsG - o.CarbsG, m.FatG - o.FatG, m.FiberG - o.FiberG,
		optSub(m.SugarG, o.SugarG), optSub(m.SodiumMg, o.SodiumMg)}
}

// Round rounds every field to one decimal.
func (m Macros) Round() Macros {
	return Macros{kit.Round1(m.Kcal), kit.Round1(m.ProteinG), kit.Round1(m.CarbsG), kit.Round1(m.FatG), kit.Round1(m.FiberG),
		optRound(m.SugarG), optRound(m.SodiumMg)}
}

// Sum adds macros. An empty list sums to zero (sugar and sodium included); a non-empty list whose sugar or
// sodium values are all unknown keeps them unknown.
func Sum(items []Macros) Macros {
	t := Macros{}
	if len(items) == 0 {
		t.SugarG, t.SodiumMg = Opt(0), Opt(0)
	}
	for _, m := range items {
		t = t.Add(m)
	}
	return t.Round()
}

// TargetMacros converts targets to Macros; sugar and sodium use the daily guidance limits.
func (t Targets) Macros() Macros {
	return Macros{Kcal: float64(t.Calories), ProteinG: float64(t.ProteinG), CarbsG: float64(t.CarbsG), FatG: float64(t.FatG), FiberG: float64(t.FiberG),
		SugarG: Opt(float64(t.SugarLimitG)), SodiumMg: Opt(float64(t.SodiumLimitMg))}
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
	SugarPer100g    *float64  `json:"sugar_per_100g"`
	SodiumMgPer100g *float64  `json:"sodium_mg_per_100g"`
	DefaultServingG float64   `json:"default_serving_g"`
	ServingLabel    string    `json:"serving_label"`
}

// Per100 returns the per-100 g macros.
func (f Food) Per100() Macros {
	return Macros{f.KcalPer100g, f.ProteinPer100g, f.CarbsPer100g, f.FatPer100g, f.FiberPer100g, f.SugarPer100g, f.SodiumMgPer100g}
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
	SugarG    *float64   `json:"sugar_g"`
	SodiumMg  *float64   `json:"sodium_mg"`
	Estimated bool       `json:"estimated"`
	Box       []float64  `json:"box,omitempty"`
}

func (i LogItem) Macros() Macros {
	return Macros{i.Kcal, i.ProteinG, i.CarbsG, i.FatG, i.FiberG, i.SugarG, i.SodiumMg}
}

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
