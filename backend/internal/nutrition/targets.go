// Package nutrition computes calorie/macro targets deterministically, logs food (text, manual, Food Lens) and
// builds weekly meal plans. Calories and macros are always computed in Go, never by the LLM.
package nutrition

import (
	"fmt"
	"math"
	"strings"

	"looksmax/internal/ai/safety"
)

// Goals accepted for targets.
var Goals = []string{"lose", "maintain", "gain", "recomp"}

// ActivityMultipliers are the standard TDEE factors applied to BMR.
var ActivityMultipliers = map[string]float64{
	"sedentary":   1.2,
	"light":       1.375,
	"moderate":    1.55,
	"active":      1.725,
	"very_active": 1.9,
}

// goalAdjust is the calorie change relative to TDEE per goal.
var goalAdjust = map[string]float64{"lose": -0.20, "recomp": -0.10, "maintain": 0, "gain": 0.10}

// proteinPerKg per goal; always within ProteinMinPerKg..ProteinMaxPerKg.
var proteinPerKg = map[string]float64{"lose": 2.0, "recomp": 2.0, "maintain": 1.6, "gain": 1.8}

const (
	MaxDeficit      = 0.25 // never more than 25% below TDEE
	ProteinMinPerKg = 1.6
	ProteinMaxPerKg = 2.2
	FatMinPerKg     = 0.6
	FatShare        = 0.25 // preferred share of calories from fat
	FiberPer1000    = 14.0

	// Daily guidance limits (WHO): free sugars below 10% of energy, about 50 g/day, ideally below 25 g;
	// sodium below 2000 mg/day (5 g salt). They are the same for every user and are not stored.
	SugarLimitG      = 50
	SugarIdealLimitG = 25
	SodiumLimitMg    = 2000
)

type Targets struct {
	Goal     string `json:"goal"`
	BMR      int    `json:"bmr"`
	TDEE     int    `json:"tdee"`
	Calories int    `json:"calories"`
	ProteinG int    `json:"protein_g"`
	CarbsG   int    `json:"carbs_g"`
	FatG     int    `json:"fat_g"`
	FiberG   int    `json:"fiber_g"`
	// Daily guidance limits (upper bounds, not goals).
	SugarLimitG   int `json:"sugar_limit_g"`
	SodiumLimitMg int `json:"sodium_limit_mg"`
}

// WithLimits fills the fixed daily sugar and sodium limits.
func (t Targets) WithLimits() Targets {
	t.SugarLimitG, t.SodiumLimitMg = SugarLimitG, SodiumLimitMg
	return t
}

type TargetInput struct {
	Sex      string  `json:"sex"`
	Age      int     `json:"age"`
	HeightCM float64 `json:"height_cm"`
	WeightKG float64 `json:"weight_kg"`
	Activity string  `json:"activity_level"`
	Goal     string  `json:"goal"`
}

// BMR uses the Mifflin-St Jeor equation.
func BMR(sex string, weightKG, heightCM float64, age int) float64 {
	b := 10*weightKG + 6.25*heightCM - 5*float64(age)
	if sex == "female" {
		return b - 161
	}
	return b + 5
}

// ReferenceWeight is the weight used for per-kg macro targets: for BMI > 30 it is the weight at BMI 25,
// which avoids excessive protein targets for people with obesity.
func ReferenceWeight(weightKG, heightCM float64) float64 {
	h := heightCM / 100
	if h <= 0 {
		return weightKG
	}
	if weightKG/(h*h) > 30 {
		return 25 * h * h
	}
	return weightKG
}

// ComputeTargets derives daily targets:
//   - BMR (Mifflin-St Jeor) × activity multiplier = TDEE
//   - goal adjustment (lose −20%, recomp −10%, maintain 0, gain +10%), deficit capped at 25% of TDEE
//   - clamped to the safety floor (1500 kcal male / 1200 kcal female), rounded to 10 kcal
//   - protein 1.6–2.2 g/kg of reference weight; fat max(0.6 g/kg, 25% kcal); carbs = remaining kcal;
//     fiber 14 g per 1000 kcal.
//   - sugar limit 50 g and sodium limit 2000 mg per day (WHO guidance, same for everyone).
func ComputeTargets(in TargetInput) (Targets, error) {
	if in.WeightKG < 30 || in.WeightKG > 350 || in.HeightCM < 120 || in.HeightCM > 250 || in.Age < 18 || in.Age > 100 {
		return Targets{}, fmt.Errorf("nutrition: incomplete or out-of-range profile (weight, height and age 18+ required)")
	}
	mult, ok := ActivityMultipliers[in.Activity]
	if !ok {
		mult = ActivityMultipliers["light"]
	}
	goal := in.Goal
	if _, ok := goalAdjust[goal]; !ok {
		goal = "maintain"
	}
	bmr := BMR(in.Sex, in.WeightKG, in.HeightCM, in.Age)
	tdee := bmr * mult
	adj := math.Max(goalAdjust[goal], -MaxDeficit)
	cal := tdee * (1 + adj)
	cal = math.Max(cal, tdee*(1-MaxDeficit))
	cal = math.Max(cal, float64(safety.MinCalories(in.Sex)))
	cal = math.Round(cal/10) * 10

	ref := ReferenceWeight(in.WeightKG, in.HeightCM)
	gpk := math.Min(math.Max(proteinPerKg[goal], ProteinMinPerKg), ProteinMaxPerKg)
	protein := math.Round(ref * gpk)
	fat := math.Round(math.Max(FatMinPerKg*ref, FatShare*cal/9))
	carbs := math.Floor((cal - 4*protein - 9*fat) / 4)
	if carbs < 0 {
		// Low-calorie edge case: drop fat to its floor before cutting carbs to zero.
		fat = math.Round(FatMinPerKg * ref)
		carbs = math.Max(0, math.Floor((cal-4*protein-9*fat)/4))
	}
	return Targets{
		Goal: goal, BMR: int(math.Round(bmr)), TDEE: int(math.Round(tdee)), Calories: int(cal),
		ProteinG: int(protein), CarbsG: int(carbs), FatG: int(fat), FiberG: int(math.Round(FiberPer1000 * cal / 1000)),
	}.WithLimits(), nil
}

// GoalFromProfile maps the free-text onboarding goal and focus areas to a nutrition goal.
func GoalFromProfile(primaryGoal string, focus []string) string {
	g := strings.ToLower(primaryGoal)
	switch {
	case containsAny(g, "recomp"):
		return "recomp"
	case containsAny(g, "lose", "fat", "lean", "cut", "weight_loss", "slim", "turun"):
		return "lose"
	case containsAny(g, "gain", "muscle", "bulk", "mass", "v_taper", "naik"):
		return "gain"
	}
	return "maintain"
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// EMA computes an exponential moving average trend over measurements (trend_0 = first value).
func EMA(values []float64, alpha float64) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		if i == 0 {
			out[i] = v
			continue
		}
		out[i] = out[i-1] + alpha*(v-out[i-1])
	}
	return out
}

// WeightAlpha is the smoothing factor for weight trends.
const WeightAlpha = 0.1
