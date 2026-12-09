package skincare

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/app/kit"
)

// ActionRoutineChange is the pending-action kind for routine edits.
const ActionRoutineChange = "routine_change"

type searchProductsIn struct {
	Query        string `json:"query" jsonschema:"description=What to look for\\, e.g. gentle niacinamide serum for oily skin"`
	Category     string `json:"category,omitempty" jsonschema:"enum=cleanser,enum=moisturizer,enum=sunscreen,enum=serum,enum=toner,enum=exfoliant,enum=treatment,enum=other"`
	MaxPriceTier string `json:"max_price_tier,omitempty" jsonschema:"enum=low,enum=mid,enum=high"`
}

type dupesIn struct {
	ProductID string `json:"product_id" jsonschema:"description=Catalog product id"`
}

type conflictsIn struct {
	Ingredients []string `json:"ingredients,omitempty" jsonschema:"description=Ingredient or active names\\, e.g. retinol\\, glycolic acid"`
	ProductIDs  []string `json:"product_ids,omitempty" jsonschema:"description=Catalog product ids"`
}

// RoutineChange is the payload of a routine_change action: the full new step list for one slot.
type RoutineChange struct {
	Slot   string `json:"slot" jsonschema:"enum=am,enum=pm"`
	Steps  []Step `json:"steps" jsonschema:"description=The complete new list of steps for this slot\\, in order"`
	Reason string `json:"reason" jsonschema:"description=Why this change helps\\, one sentence in the user's language"`
}

func productBrief(p Product) map[string]any {
	return map[string]any{"id": p.ID, "name": strings.TrimSpace(p.Brand + " " + p.Name), "category": p.Category,
		"price_tier": p.PriceTier, "actives": p.Actives, "description": p.Description, "prescription_only": p.Rx}
}

func parseIDs(in []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(in))
	for _, s := range in {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid id %q", agent.ErrInvalidInput, s)
		}
		out = append(out, id)
	}
	return out, nil
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "search_products", Label: "Searching skincare products", Kind: agent.KindRead,
			Description: "Search the skincare product catalog (generic product archetypes plus products users scanned) by need, active or category. Results with prescription_only=true are prescription drugs (obat keras): only discuss them as something to ask a dermatologist about, never as something to start on their own."},
			func(ctx context.Context, env agent.ToolEnv, in searchProductsIn) (agent.ToolResult, error) {
				var out []map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					ps, err := s.SearchProducts(ctx, tx, in.Query, in.Category, in.MaxPriceTier, RxAny, 8)
					for _, p := range ps {
						out = append(out, productBrief(p))
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"products": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "find_product_dupes", Label: "Finding similar products", Kind: agent.KindRead,
			Description: "Find functionally similar products (same category, overlapping actives), often cheaper dupes."},
			func(ctx context.Context, env agent.ToolEnv, in dupesIn) (agent.ToolResult, error) {
				id, err := uuid.Parse(in.ProductID)
				if err != nil {
					return agent.ToolResult{}, fmt.Errorf("%w: product_id must be a UUID", agent.ErrInvalidInput)
				}
				var out []map[string]any
				err = env.Tx(ctx, func(tx pgx.Tx) error {
					ds, err := s.Dupes(ctx, tx, id, 6)
					for _, d := range ds {
						b := productBrief(d.Product)
						b["similarity"] = d.Similarity
						out = append(out, b)
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"dupes": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "check_ingredient_conflicts", Label: "Checking ingredient conflicts", Kind: agent.KindCompute,
			Description: "Deterministically check whether ingredients or products conflict when used in the same routine (retinoids with acids or benzoyl peroxide, stacked exfoliants, etc.). Returns severity, reason and advice."},
			func(ctx context.Context, env agent.ToolEnv, in conflictsIn) (agent.ToolResult, error) {
				ids, err := parseIDs(in.ProductIDs)
				if err != nil {
					return agent.ToolResult{}, err
				}
				var out []Conflict
				err = env.Tx(ctx, func(tx pgx.Tx) error {
					var err error
					out, err = ConflictsFor(ctx, tx, in.Ingredients, ids)
					return err
				})
				return agent.ToolResult{Content: map[string]any{"conflicts": out, "conflict_count": len(out)}}, err
			}),
		agent.NewTool(agent.Spec{Name: "propose_routine_change", Label: "Preparing a routine change", Kind: agent.KindWrite, Approval: agent.ApprovalConfirm,
			Description: "Propose replacing the user's AM or PM skincare routine with a new ordered list of steps. The user must approve it in the app before it is applied."},
			func(ctx context.Context, env agent.ToolEnv, in RoutineChange) (agent.ToolResult, error) {
				if err := ValidateSteps(in.Slot, in.Steps); err != nil {
					return agent.ToolResult{}, fmt.Errorf("%w: %v", agent.ErrInvalidInput, err)
				}
				var conflicts []Conflict
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var err error
					conflicts, err = SlotConflictsTx(ctx, tx, in.Steps)
					return err
				})
				if err != nil {
					return agent.ToolResult{}, err
				}
				for _, c := range conflicts {
					if c.Severity == "high" {
						return agent.ToolResult{Content: map[string]any{"proposed": false, "reason": "high-severity ingredient conflict", "conflicts": conflicts}}, nil
					}
				}
				names := make([]string, len(in.Steps))
				for i, st := range in.Steps {
					names[i] = st.Name
				}
				summary := fmt.Sprintf("%s routine: %s", strings.ToUpper(in.Slot), kit.Truncate(strings.Join(names, " → "), 160))
				return agent.ToolResult{
					Content: map[string]any{"proposed": true, "awaiting_user_approval": true, "conflicts": conflicts},
					Action:  &agent.ProposedAction{Kind: ActionRoutineChange, Summary: summary, Payload: in},
				}, nil
			}),
	}
}

// Register adds tools and the routine_change executor.
func (s *Service) Register(reg *agent.Registry) {
	reg.Register(s.Tools()...)
	reg.RegisterAction(ActionRoutineChange, func(ctx context.Context, env agent.ToolEnv, payload json.RawMessage) (any, error) {
		var ch RoutineChange
		if err := json.Unmarshal(payload, &ch); err != nil {
			return nil, err
		}
		if err := ValidateSteps(ch.Slot, ch.Steps); err != nil {
			return nil, err
		}
		var rt Routine
		err := env.Tx(ctx, func(tx pgx.Tx) error {
			if err := SaveSlotTx(ctx, tx, env.UserID, ch.Slot, ch.Steps); err != nil {
				return err
			}
			var err error
			rt, err = LoadRoutineTx(ctx, tx, env.UserID)
			return err
		})
		return rt, err
	})
}
