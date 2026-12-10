package nutrition

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/app/kit"
	"looksmax/internal/onboarding/profile"
)

// UndoFoodLog is the undo kind for food logs created by the coach.
const UndoFoodLog = "food_log"

type searchFoodsIn struct {
	Query string `json:"query" jsonschema:"description=Food name in English or Indonesian\\, e.g. nasi goreng or grilled chicken"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max results (default 8\\, max 20)"`
}

type targetsIn struct {
	Goal string `json:"goal,omitempty" jsonschema:"enum=lose,enum=maintain,enum=gain,enum=recomp,description=Goal to compute for; omit to use the user's current goal"`
}

type logFoodItem struct {
	FoodID string  `json:"food_id,omitempty" jsonschema:"description=Catalog food id from search_foods (preferred)"`
	Name   string  `json:"name" jsonschema:"description=Food name as the user said it"`
	Grams  float64 `json:"grams" jsonschema:"description=Edible grams; 0 uses the catalog default serving"`
}

type logFoodIn struct {
	Meal  string        `json:"meal" jsonschema:"enum=breakfast,enum=lunch,enum=dinner,enum=snack"`
	Date  string        `json:"date,omitempty" jsonschema:"description=YYYY-MM-DD in the user's time zone; omit for today"`
	Items []logFoodItem `json:"items" jsonschema:"description=Foods eaten in this meal"`
}

func foodBrief(f Food) map[string]any {
	return map[string]any{"id": f.ID, "name": f.DisplayName(), "category": f.Category, "per_100g": f.Per100(),
		"default_serving_g": f.DefaultServingG, "serving_label": f.ServingLabel}
}

// Tools returns the nutrition agent tools.
func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "search_foods", Label: "Searching the food catalog", Kind: agent.KindRead,
			Description: "Search the food catalog (Indonesian and international foods) by name. Returns per-100 g nutrition and default servings."},
			func(ctx context.Context, env agent.ToolEnv, in searchFoodsIn) (agent.ToolResult, error) {
				limit := in.Limit
				if limit <= 0 || limit > 20 {
					limit = 8
				}
				var out []map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					foods, _, err := SearchFoods(ctx, tx, s.Search, in.Query, limit)
					for _, f := range foods {
						out = append(out, foodBrief(f))
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"foods": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "compute_nutrition_targets", Label: "Calculating nutrition targets", Kind: agent.KindCompute,
			Description: "Deterministically compute daily calorie, protein, carb, fat and fiber targets from the user's profile (Mifflin-St Jeor, activity factor, goal adjustment, safety floor). Does not save anything."},
			func(ctx context.Context, env agent.ToolEnv, in targetsIn) (agent.ToolResult, error) {
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					p, err := profile.Load(ctx, tx, env.UserID)
					if err != nil {
						return err
					}
					goal := in.Goal
					cur, err := LatestTargets(ctx, tx)
					if err != nil {
						return err
					}
					if goal == "" && cur != nil {
						goal = cur.Goal
					}
					input := InputFromProfile(p, goal, s.now())
					t, err := ComputeTargets(input)
					if err != nil {
						return err
					}
					out = map[string]any{"targets": t, "inputs": input, "current_saved_targets": cur,
						"rules": "Mifflin-St Jeor BMR x activity; lose -20%, recomp -10%, gain +10%; max deficit 25%; floor 1500 kcal male / 1200 kcal female; protein 1.6-2.2 g/kg"}
					return nil
				})
				return agent.ToolResult{Content: out}, err
			}),
		agent.NewTool(agent.Spec{Name: "prepare_food_log", Label: "Preparing your meal", Kind: agent.KindCompute,
			Description: "Prepare a meal entry from what the user said they ate. Items are matched to the catalog and nutrition is computed by the app. It does NOT save anything: the reply shows a card that opens the Nutrition screen, where the user reviews portions and saves. If an item does not match, nothing is prepared and suggestions are returned: call again with food_id from the suggestions or search_foods."},
			func(ctx context.Context, env agent.ToolEnv, in logFoodIn) (agent.ToolResult, error) {
				if !kit.OneOf(in.Meal, Meals...) || len(in.Items) == 0 || len(in.Items) > 20 {
					return agent.ToolResult{}, fmt.Errorf("%w: meal and 1-20 items are required", agent.ErrInvalidInput)
				}
				refs := make([]ItemRef, 0, len(in.Items))
				for _, it := range in.Items {
					ref := ItemRef{Name: it.Name, Grams: it.Grams}
					if it.FoodID != "" {
						id, err := uuid.Parse(it.FoodID)
						if err != nil {
							return agent.ToolResult{}, fmt.Errorf("%w: invalid food_id %q", agent.ErrInvalidInput, it.FoodID)
						}
						ref.FoodID = &id
					}
					refs = append(refs, ref)
				}
				var res agent.ToolResult
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					tz := profile.Timezone(ctx, tx)
					date, err := kit.DateOr(in.Date, kit.LocalToday(s.now(), tz))
					if err != nil {
						return fmt.Errorf("%w: date must be YYYY-MM-DD", agent.ErrInvalidInput)
					}
					items, unmatched, err := s.ResolveCatalogTx(ctx, tx, refs)
					if err != nil {
						return err
					}
					if len(unmatched) > 0 {
						var sugg []map[string]any
						for _, u := range unmatched {
							var opts []map[string]any
							for _, f := range u.Options {
								opts = append(opts, foodBrief(f))
							}
							sugg = append(sugg, map[string]any{"name": u.Name, "options": opts})
						}
						res.Content = map[string]any{"prepared": false, "reason": "some items did not match the catalog", "unmatched": sugg}
						return nil
					}
					draft := FoodDraft{Meal: in.Meal, Date: date.Format(kit.DateLayout), Items: make([]DraftItem, 0, len(items))}
					for _, it := range items {
						draft.Items = append(draft.Items, DraftItem{FoodID: it.FoodID, Name: it.Name, Grams: it.Grams, Nutrition: it.Nutrition.Round(), Estimated: it.Estimated})
						draft.Totals = draft.Totals.Add(it.Nutrition)
					}
					draft.Totals = draft.Totals.Round()
					dayTotals, err := DayTotalsTx(ctx, tx, date)
					if err != nil {
						return err
					}
					content := map[string]any{"saved": false, "meal": draft.Meal, "date": draft.Date, "items": draft.Items, "totals": draft.Totals,
						"day_totals_before": dayTotals,
						"note": "Not saved yet. The card opens the Nutrition screen, where the user checks the portions and saves the meal. Do not say it was logged."}
					if tgt, _ := LatestTargets(ctx, tx); tgt != nil {
						content["day_remaining_kcal_if_saved"] = kit.Round1(float64(tgt.Calories) - dayTotals.Kcal - draft.Totals.Kcal)
					}
					res = agent.ToolResult{Content: content, Display: agent.Card{Kind: "food_draft", Data: draft}}
					return nil
				})
				return res, err
			}),
	}
}

// FoodDraft is a meal the coach prepared but did not save; the user reviews and saves it in Nutrition.
type FoodDraft struct {
	Meal   string      `json:"meal"`
	Date   string      `json:"date"`
	Items  []DraftItem `json:"items"`
	Totals Macros      `json:"totals"`
}

// DraftItem is one catalog-matched item of a FoodDraft.
type DraftItem struct {
	FoodID    *uuid.UUID `json:"food_id"`
	Name      string     `json:"name"`
	Grams     float64    `json:"grams"`
	Nutrition Macros     `json:"nutrition"`
	Estimated bool       `json:"estimated"`
}

// Register adds tools and undo executors. The food-log undo stays registered for undo chips in older chats.
func (s *Service) Register(reg *agent.Registry) {
	reg.Register(s.Tools()...)
	reg.RegisterUndo(UndoFoodLog, func(ctx context.Context, env agent.ToolEnv, id uuid.UUID) error {
		return env.Tx(ctx, func(tx pgx.Tx) error { return DeleteLogTx(ctx, tx, id) })
	})
}

var _ = strings.TrimSpace
