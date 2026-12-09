package nutrition

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/app/kit"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/onboarding/profile"
)

// JobMealPlan is the job kind for meal plan generation.
const JobMealPlan = "meal_plan"

type MealPlanItem struct {
	FoodID *uuid.UUID `json:"food_id,omitempty"`
	Name   string     `json:"name"`
	Grams  float64    `json:"grams"`
}

type MealPlanMeal struct {
	Meal        string         `json:"meal"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Items       []MealPlanItem `json:"items"`
	Kcal        float64        `json:"kcal"`
	ProteinG    float64        `json:"protein_g"`
	CarbsG      float64        `json:"carbs_g"`
	FatG        float64        `json:"fat_g"`
}

type MealPlanDay struct {
	Date  kit.Date       `json:"date"`
	Meals []MealPlanMeal `json:"meals"`
}

type MealPlan struct {
	ID        uuid.UUID     `json:"id"`
	WeekStart kit.Date      `json:"week_start"`
	Days      []MealPlanDay `json:"days"`
	Tips      []string      `json:"tips"`
}

type mpItem struct {
	FoodRef string  `json:"food_ref" jsonschema:"description=Catalog reference from the food list\\, e.g. f12"`
	Grams   float64 `json:"grams" jsonschema:"description=Edible grams"`
}

type mpMeal struct {
	Meal        string   `json:"meal" jsonschema:"enum=breakfast,enum=lunch,enum=dinner,enum=snack"`
	Name        string   `json:"name" jsonschema:"description=Short dish name in the output language"`
	Description string   `json:"description" jsonschema:"description=One sentence: preparation or why it fits"`
	Items       []mpItem `json:"items"`
}

type mpDay struct {
	DayIndex int      `json:"day_index" jsonschema:"description=0 for the first day ... 6 for the seventh"`
	Meals    []mpMeal `json:"meals"`
}

type mpOut struct {
	Days []mpDay  `json:"days"`
	Tips []string `json:"tips" jsonschema:"description=3-6 practical tips (debloat\\, hydration\\, prep\\, budget)"`
}

// DietAllowed reports whether a catalog food respects the diet preferences.
func DietAllowed(f Food, d profile.Diet) bool {
	text := strings.ToLower(f.Name + " " + f.LocalName + " " + strings.Join(f.Aliases, " ") + " " + f.Category)
	if d.Halal {
		for _, w := range []string{"pork", "babi", "bacon", "ham ", "lard", "wine", "beer", "rum ", "sake", "liquor"} {
			if strings.Contains(text+" ", w) {
				return false
			}
		}
	}
	if d.Vegetarian {
		if kit.OneOf(f.Category, "meat", "poultry", "seafood") {
			return false
		}
		for _, w := range []string{"chicken", "beef", "ayam", "daging", "fish", "ikan", "shrimp", "udang", "lamb", "kambing", "squid", "cumi", "lele", "bebek", "duck", "tuna", "salmon", "rendang", "sate", "bakso", "meatball", "anchovy", "teri"} {
			if strings.Contains(text, w) {
				return false
			}
		}
	}
	for _, a := range d.Allergies {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && strings.Contains(text, a) {
			return false
		}
	}
	return true
}

// mealPlanCatalog returns the foods the planner may use, indexed by reference ("f1", "f2", ...).
func mealPlanCatalog(ctx context.Context, tx pgx.Tx, d profile.Diet) ([]Food, error) {
	rows, err := tx.Query(ctx, `SELECT `+foodColumns+` FROM foods WHERE source = 'seed' ORDER BY category, name LIMIT 400`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Food
	for rows.Next() {
		f, err := scanFood(rows)
		if err != nil {
			return nil, err
		}
		if DietAllowed(f, d) && f.Category != "condiment" {
			out = append(out, f)
		}
	}
	return out, rows.Err()
}

// computeMeal resolves catalog references and computes meal macros in Go.
func computeMeal(m mpMeal, refs map[string]Food) (MealPlanMeal, error) {
	out := MealPlanMeal{Meal: m.Meal, Name: m.Name, Description: m.Description}
	var total Macros
	for _, it := range m.Items {
		f, ok := refs[strings.TrimSpace(it.FoodRef)]
		if !ok {
			return out, fmt.Errorf("unknown food_ref %q (use only references from the list)", it.FoodRef)
		}
		if it.Grams <= 0 || it.Grams > 1000 {
			return out, fmt.Errorf("%s: grams must be 1-1000", f.Name)
		}
		id := f.ID
		out.Items = append(out.Items, MealPlanItem{FoodID: &id, Name: f.DisplayName(), Grams: kit.Round1(it.Grams)})
		total = total.Add(f.Per100().ForGrams(it.Grams))
	}
	total = total.Round()
	out.Kcal, out.ProteinG, out.CarbsG, out.FatG = math.Round(total.Kcal), total.ProteinG, total.CarbsG, total.FatG
	return out, nil
}

// BuildMealPlan validates the model output and computes every total in Go.
func BuildMealPlan(out mpOut, refs map[string]Food, target Targets, start time.Time) (MealPlan, error) {
	if len(out.Days) != 7 {
		return MealPlan{}, fmt.Errorf("expected 7 days, got %d", len(out.Days))
	}
	plan := MealPlan{WeekStart: kit.Date(start), Tips: out.Tips}
	var problems []string
	for i, d := range out.Days {
		if len(d.Meals) < 3 || len(d.Meals) > 5 {
			return plan, fmt.Errorf("day %d: 3-5 meals required", i)
		}
		day := MealPlanDay{Date: kit.Date(start.AddDate(0, 0, i))}
		kcal := 0.0
		for _, m := range d.Meals {
			if !kit.OneOf(m.Meal, Meals...) {
				return plan, fmt.Errorf("day %d: invalid meal %q", i, m.Meal)
			}
			if len(m.Items) == 0 {
				return plan, fmt.Errorf("day %d %s: at least one item", i, m.Meal)
			}
			cm, err := computeMeal(m, refs)
			if err != nil {
				return plan, fmt.Errorf("day %d %s: %w", i, m.Meal, err)
			}
			kcal += cm.Kcal
			day.Meals = append(day.Meals, cm)
		}
		if t := float64(target.Calories); math.Abs(kcal-t) > 0.12*t {
			problems = append(problems, fmt.Sprintf("day %d totals %.0f kcal (target %d ±12%%)", i, kcal, target.Calories))
		}
		plan.Days = append(plan.Days, day)
	}
	if len(problems) > 0 {
		return plan, fmt.Errorf("adjust grams so each day is within ±12%% of the calorie target: %s", strings.Join(problems, "; "))
	}
	if plan.Tips == nil {
		plan.Tips = []string{}
	}
	return plan, nil
}

// GenerateMealPlan is the meal_plan job handler.
func (s *Service) GenerateMealPlan(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	uid := job.UserID
	var (
		p      profile.Profile
		target Targets
		foods  []Food
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if p, err = profile.Load(ctx, tx, uid); err != nil {
			return err
		}
		if target, err = s.EnsureTargets(ctx, tx, uid); err != nil {
			return err
		}
		foods, err = mealPlanCatalog(ctx, tx, p.Lifestyle.Diet)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(foods) < 10 {
		return nil, jobs.Permanent(errors.New("food catalog is empty; run the seed first"))
	}
	refs := map[string]Food{}
	var lines []string
	for i, f := range foods {
		ref := "f" + strconv.Itoa(i+1)
		refs[ref] = f
		lines = append(lines, fmt.Sprintf("%s | %s | %s | serving %s | per 100 g: %.0f kcal, P %.1f, C %.1f, F %.1f",
			ref, f.DisplayName(), f.Category, f.ServingLabel, f.KcalPer100g, f.ProteinPer100g, f.CarbsPer100g, f.FatPer100g))
	}
	rep.Progress(ctx, jobs.Progress{Stage: "planning", Percent: 20})
	start := p.Today(s.now())
	var plan MealPlan
	var out mpOut
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "meal_planner", Prompt: "meal_planner", Locale: job.Locale,
		Data: map[string]any{
			"Profile": p.Summary(s.now()), "Targets": target, "Budget": p.BudgetTier,
			"Halal": p.Lifestyle.Diet.Halal, "Vegetarian": p.Lifestyle.Diet.Vegetarian, "Allergies": strings.Join(p.Lifestyle.Diet.Allergies, ", "),
		},
		User:      llm.UserText("Food list (use only these references):\n" + strings.Join(lines, "\n")),
		MaxTokens: 16000, Effort: llm.EffortMedium,
	}, &out, func(o *mpOut) error {
		var err error
		plan, err = BuildMealPlan(*o, refs, target, start)
		if err != nil {
			return err
		}
		if w, bad := kit.ContainsBannedJSON(o); bad {
			return fmt.Errorf("remove unsafe content: %s", w)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	rep.Progress(ctx, jobs.Progress{Stage: "saving", Percent: 90})
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE meal_plans SET status = 'archived' WHERE status = 'active'`); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO meal_plans (user_id, week_start, plan, prompt_version) VALUES ($1, $2, $3, $4) RETURNING id`,
			uid, start, kit.JSONB(map[string]any{"days": plan.Days, "tips": plan.Tips}), res.PromptVersion).Scan(&plan.ID)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"meal_plan_id": plan.ID}, nil
}

// ActiveMealPlanTx loads the active meal plan (ErrNoRows when none).
func ActiveMealPlanTx(ctx context.Context, tx pgx.Tx) (MealPlan, error) {
	var mp MealPlan
	var start time.Time
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT id, week_start, plan FROM meal_plans WHERE status = 'active' ORDER BY created_at DESC LIMIT 1`).
		Scan(&mp.ID, &start, &raw)
	if err != nil {
		return mp, err
	}
	mp.WeekStart = kit.Date(start)
	if err := json.Unmarshal(raw, &mp); err != nil {
		return mp, err
	}
	mp.WeekStart = kit.Date(start)
	return mp, nil
}
