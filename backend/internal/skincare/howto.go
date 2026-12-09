package skincare

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
)

// GET /skincare/actives?q= : autocomplete for step names from common actives and catalog products.
func (s *Service) activesAutocomplete(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := struct {
		Actives  []Active  `json:"actives"`
		Products []Product `json:"products"`
	}{Actives: SearchActives(q, map[bool]int{true: 200, false: 12}[q == ""]), Products: []Product{}}
	if out.Actives == nil {
		out.Actives = []Active{}
	}
	if len([]rune(q)) >= 2 {
		err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
			ps, err := s.SearchProducts(r.Context(), tx, q, "", "", RxAny, 15)
			if err != nil {
				return err
			}
			// Hybrid search is fuzzy; for autocomplete keep only products that literally match the query
			// in their name, brand or actives.
			for _, p := range ps {
				if productMatches(p, q) {
					out.Products = append(out.Products, p)
					if len(out.Products) == 5 {
						break
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type howtoOut struct {
	Instructions string   `json:"instructions"`
	Frequency    string   `json:"frequency" jsonschema:"enum=daily,enum=2-3x_week,enum=weekly"`
	Cautions     []string `json:"cautions"`
}

// POST /skincare/steps/howto {name, category?, slot, product_id?} : AI-written how-to-use for one step,
// grounded on the user's skin profile, current routine and the deterministic conflict checker.
func (s *Service) stepHowto(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name      string     `json:"name"`
		Category  string     `json:"category"`
		Slot      string     `json:"slot"`
		ProductID *uuid.UUID `json:"product_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	errs := kit.Errs{}
	errs.Check(in.Name != "" && len(in.Name) <= 120, "name", "required, max 120 characters")
	errs.Check(in.Slot == "am" || in.Slot == "pm", "slot", "must be am or pm")
	errs.Check(in.Category == "" || kit.OneOf(in.Category, Categories...), "category", "invalid category")
	if err := errs.Err(); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	ctx := llm.WithCaller(r.Context(), llm.Caller{UserID: uid})

	var (
		rt        Routine
		product   *Product
		conflicts []Conflict
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if rt, err = LoadRoutineTx(ctx, tx, uid); err != nil {
			return err
		}
		if in.ProductID != nil {
			ps, err := ProductsByID(ctx, tx, []uuid.UUID{*in.ProductID})
			if err != nil {
				return err
			}
			if len(ps) == 1 {
				product = &ps[0]
			}
		}
		// The new step versus every existing step (both slots).
		newIngs := []string{in.Name}
		if product != nil {
			newIngs = append(append(kit.Clone(product.Ingredients), product.Actives...), in.Name)
		}
		srcs := []Source{{Label: in.Name, Ingredients: newIngs}}
		var stepProducts []uuid.UUID
		for _, st := range append(kit.Clone(rt.AM), rt.PM...) {
			if strings.EqualFold(st.Name, in.Name) {
				continue
			}
			if st.ProductID != nil {
				stepProducts = append(stepProducts, *st.ProductID)
			} else {
				srcs = append(srcs, Source{Label: st.Name, Ingredients: []string{st.Name}})
			}
		}
		ps, err := ProductsByID(ctx, tx, stepProducts)
		if err != nil {
			return err
		}
		for _, p := range ps {
			srcs = append(srcs, Source{Label: strings.TrimSpace(p.Brand + " " + p.Name), Ingredients: append(kit.Clone(p.Ingredients), p.Actives...)})
		}
		for _, c := range Check(srcs) {
			if c.A == in.Name || c.B == in.Name {
				conflicts = append(conflicts, c)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	routine := describeRoutine(rt)
	conflictText := "none"
	if len(conflicts) > 0 {
		var parts []string
		for _, c := range conflicts {
			parts = append(parts, fmt.Sprintf("%s + %s (%s): %s", c.A, c.B, c.Severity, c.Reason))
		}
		conflictText = strings.Join(parts, "; ")
	}
	productText, activeText := "", ""
	if product != nil {
		productText = fmt.Sprintf("%s %s (%s); actives: %s", product.Brand, product.Name, product.Category, strings.Join(product.Actives, ", "))
	}
	if as := SearchActives(in.Name, 1); len(as) == 1 {
		a := as[0]
		activeText = fmt.Sprintf("%s (%s, usually %s%s)", a.Name, a.Kind, a.Slot, map[bool]string{true: ", prescription", false: ""}[a.Prescription])
	}
	category := in.Category
	if category == "" {
		category = "unknown"
	}
	var out howtoOut
	_, err = pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "skincare_howto", Prompt: "skincare_step_howto", Locale: httpx.Locale(r.Context()),
		Data: map[string]any{"SkinType": orUnknown(rt.SkinType), "Concerns": orUnknown(strings.Join(rt.Concerns, ", ")), "Slot": in.Slot,
			"Name": in.Name, "Category": category, "Product": productText, "Active": activeText, "Routine": routine, "Conflicts": conflictText},
		User:      llm.UserText("Write the how-to-use for this step."),
		MaxTokens: 1200, Effort: llm.EffortLow,
	}, &out, func(o *howtoOut) error {
		if strings.TrimSpace(o.Instructions) == "" {
			return fmt.Errorf("instructions required")
		}
		if !kit.OneOf(o.Frequency, "daily", "2-3x_week", "weekly") {
			return fmt.Errorf("frequency must be daily, 2-3x_week or weekly")
		}
		if len(o.Cautions) > 3 {
			o.Cautions = o.Cautions[:3]
		}
		return nil
	})
	if err != nil {
		return err
	}
	if out.Cautions == nil {
		out.Cautions = []string{}
	}
	if conflicts == nil {
		conflicts = []Conflict{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"instructions": out.Instructions, "frequency": out.Frequency, "cautions": out.Cautions, "conflicts": conflicts})
	return nil
}

func describeRoutine(rt Routine) string {
	var parts []string
	for _, st := range rt.AM {
		parts = append(parts, "AM: "+st.Name)
	}
	for _, st := range rt.PM {
		parts = append(parts, "PM: "+st.Name)
	}
	if len(parts) == 0 {
		return "empty"
	}
	return strings.Join(parts, "; ")
}

func orUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "unknown"
	}
	return s
}

func productMatches(p Product, q string) bool {
	q = strings.ToLower(q)
	hay := strings.ToLower(p.Brand + " " + p.Name + " " + strings.Join(p.Actives, " "))
	if strings.Contains(hay, q) {
		return true
	}
	return wordPrefix(hay, q)
}
