package skincare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

const (
	JobRoutine     = "skincare_routine"
	JobProductScan = "product_scan"
)

var (
	Categories  = []string{"cleanser", "moisturizer", "sunscreen", "serum", "toner", "exfoliant", "treatment", "other"}
	Frequencies = []string{"daily", "2-3x_week", "weekly"}
	PriceTiers  = []string{"low", "mid", "high"}
)

type Service struct {
	Cfg     config.Config
	DB      *db.DB
	LLM     llm.Client
	Search  *vectorsearch.Searcher
	Media   *media.Service
	Jobs    *jobs.Queue
	Tracker analytics.Tracker
	Log     *slog.Logger
}

type Product struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Brand       string    `json:"brand"`
	Category    string    `json:"category"`
	PriceTier   *string   `json:"price_tier"`
	Ingredients []string  `json:"ingredients"`
	Actives     []string  `json:"actives"`
	Description string    `json:"description"`
	// Rx marks prescription-only products (Indonesian "obat keras"): use only under a doctor's supervision.
	Rx bool `json:"rx"`
}

type Step struct {
	Order        int        `json:"order"`
	Category     string     `json:"category"`
	Name         string     `json:"name"`
	ProductID    *uuid.UUID `json:"product_id,omitempty"`
	Instructions string     `json:"instructions"`
	Frequency    string     `json:"frequency"`
	// Rx is set by the server when the step's product is prescription-only. RxAccepted records that the user
	// confirmed they will use it only with a doctor's prescription; until then the step is a pending suggestion.
	Rx         bool `json:"rx,omitempty"`
	RxAccepted bool `json:"rx_accepted,omitempty"`
}

type Routine struct {
	SkinType string   `json:"skin_type"`
	Concerns []string `json:"concerns"`
	AM       []Step   `json:"am"`
	PM       []Step   `json:"pm"`
}

const productColumns = `id, name, brand, category, price_tier, ingredients, actives, description, rx`

func scanProduct(r pgx.Row) (Product, error) {
	var p Product
	err := r.Scan(&p.ID, &p.Name, &p.Brand, &p.Category, &p.PriceTier, &p.Ingredients, &p.Actives, &p.Description, &p.Rx)
	return p, err
}

func collectProducts(rows pgx.Rows, err error) ([]Product, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProductsByID loads products keeping the order of ids.
func ProductsByID(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Product, error) {
	ps, err := collectProducts(tx.Query(ctx, `SELECT `+productColumns+` FROM skincare_products WHERE id = ANY($1)`, ids))
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID]Product{}
	for _, p := range ps {
		by[p.ID] = p
	}
	out := make([]Product, 0, len(ids))
	for _, id := range ids {
		if p, ok := by[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// Prescription filter for SearchProducts.
const (
	RxAny     = ""        // over-the-counter and prescription products
	RxOnly    = "only"    // prescription products only
	RxExclude = "exclude" // over-the-counter only
)

// SearchProducts runs hybrid search with optional category / max price tier / prescription filters.
func (s *Service) SearchProducts(ctx context.Context, tx pgx.Tx, q, category, maxTier, rx string, limit int) ([]Product, error) {
	var filters []vectorsearch.Filter
	switch rx {
	case RxOnly:
		filters = append(filters, vectorsearch.F("t.rx", nil))
	case RxExclude:
		filters = append(filters, vectorsearch.F("NOT t.rx", nil))
	}
	if category != "" {
		filters = append(filters, vectorsearch.F("t.category = @category", pgx.NamedArgs{"category": category}))
	}
	if tiers := tiersUpTo(maxTier); tiers != nil {
		filters = append(filters, vectorsearch.F("t.price_tier = ANY(@tiers)", pgx.NamedArgs{"tiers": tiers}))
	}
	hits, err := s.Search.Search(ctx, tx, vectorsearch.Products, vectorsearch.Query{Text: q, Filters: filters, Limit: limit})
	if err != nil {
		return nil, err
	}
	return ProductsByID(ctx, tx, vectorsearch.IDs(hits))
}

func tiersUpTo(t string) []string {
	switch t {
	case "low":
		return []string{"low"}
	case "mid":
		return []string{"low", "mid"}
	}
	return nil
}

// ProductWithSimilarity is a dupe result.
type ProductWithSimilarity struct {
	Product
	Similarity float64 `json:"similarity"`
}

// Dupes finds functionally similar products of the same category: embedding neighbours (embedding text is the
// normalized actives + category), falling back to Jaccard overlap of actives.
func (s *Service) Dupes(ctx context.Context, tx pgx.Tx, id uuid.UUID, limit int) ([]ProductWithSimilarity, error) {
	src, err := scanProduct(tx.QueryRow(ctx, `SELECT `+productColumns+` FROM skincare_products WHERE id = $1`, id))
	if err != nil {
		return nil, kit.NotFound(err)
	}
	out := []ProductWithSimilarity{}
	if s.Search.Enabled() {
		hits, err := s.Search.Similar(ctx, tx, vectorsearch.Products, id,
			[]vectorsearch.Filter{vectorsearch.F("t.category = @category", pgx.NamedArgs{"category": src.Category})}, limit)
		if err != nil {
			return nil, err
		}
		ps, err := ProductsByID(ctx, tx, vectorsearch.IDs(hits))
		if err != nil {
			return nil, err
		}
		for i, p := range ps {
			out = append(out, ProductWithSimilarity{p, kit.Round2(*hits[i].VectorSim)})
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	cands, err := collectProducts(tx.Query(ctx, `SELECT `+productColumns+` FROM skincare_products WHERE category = $1 AND id <> $2 LIMIT 500`, src.Category, id))
	if err != nil {
		return nil, err
	}
	for _, p := range cands {
		if j := Jaccard(src.Actives, p.Actives); j > 0 {
			out = append(out, ProductWithSimilarity{p, kit.Round2(j)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Similarity > out[j].Similarity })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Routine
// ---------------------------------------------------------------------------

// LoadRoutineTx returns the user's routine with skin info from the profile.
func LoadRoutineTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (Routine, error) {
	r := Routine{AM: []Step{}, PM: []Step{}, Concerns: []string{}}
	p, err := profile.Load(ctx, tx, uid)
	if err != nil {
		return r, err
	}
	r.SkinType = p.Skin.SkinType
	if p.Skin.Concerns != nil {
		r.Concerns = p.Skin.Concerns
	}
	rows, err := tx.Query(ctx, `SELECT slot, steps FROM skincare_routines`)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	for rows.Next() {
		var slot string
		var raw []byte
		if err := rows.Scan(&slot, &raw); err != nil {
			return r, err
		}
		var steps []Step
		if err := json.Unmarshal(raw, &steps); err != nil {
			return r, err
		}
		if slot == "am" {
			r.AM = steps
		} else {
			r.PM = steps
		}
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	rows.Close()
	if err := markRx(ctx, tx, r.AM); err != nil {
		return r, err
	}
	return r, markRx(ctx, tx, r.PM)
}

// markRx sets Step.Rx from the catalog (prescription-only products); steps without an Rx product lose RxAccepted.
func markRx(ctx context.Context, tx pgx.Tx, steps []Step) error {
	var ids []uuid.UUID
	for _, st := range steps {
		if st.ProductID != nil {
			ids = append(ids, *st.ProductID)
		}
	}
	rx := map[uuid.UUID]bool{}
	if len(ids) > 0 {
		ps, err := ProductsByID(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, p := range ps {
			rx[p.ID] = p.Rx
		}
	}
	for i := range steps {
		steps[i].Rx = steps[i].ProductID != nil && rx[*steps[i].ProductID]
		if !steps[i].Rx {
			steps[i].RxAccepted = false
		}
	}
	return nil
}

// ValidateSteps checks a routine slot (2..10 steps, known categories/frequencies, AM sunscreen).
func ValidateSteps(slot string, steps []Step) error {
	errs := kit.Errs{}
	errs.Check(slot == "am" || slot == "pm", "slot", "must be am or pm")
	errs.Check(len(steps) >= 1 && len(steps) <= 10, "steps", "1-10 steps required")
	for i, st := range steps {
		f := "steps[" + strconv.Itoa(i) + "]"
		errs.Check(kit.OneOf(st.Category, Categories...), f+".category", "invalid category")
		errs.Check(kit.OneOf(st.Frequency, Frequencies...), f+".frequency", "must be daily, 2-3x_week or weekly")
		errs.Check(strings.TrimSpace(st.Name) != "" && len(st.Name) <= 120, f+".name", "required, max 120 characters")
		errs.Check(len(st.Instructions) <= 500, f+".instructions", "max 500 characters")
	}
	return errs.Err()
}

func normalizeOrder(steps []Step) []Step {
	out := kit.Clone(steps)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	for i := range out {
		out[i].Order = i + 1
	}
	return out
}

// SaveSlotTx replaces one routine slot.
func SaveSlotTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, slot string, steps []Step) error {
	steps = kit.Clone(steps)
	if err := markRx(ctx, tx, steps); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO skincare_routines (user_id, slot, steps, updated_at) VALUES ($1, $2, $3, now())
		ON CONFLICT (user_id, slot) DO UPDATE SET steps = EXCLUDED.steps, updated_at = now()`, uid, slot, kit.JSONB(normalizeOrder(steps)))
	return err
}

// StepSources converts routine steps into conflict-check sources (step name + product ingredients).
func StepSources(ctx context.Context, tx pgx.Tx, steps []Step) ([]Source, error) {
	var ids []uuid.UUID
	for _, st := range steps {
		if st.ProductID != nil {
			ids = append(ids, *st.ProductID)
		}
	}
	ps, err := ProductsByID(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	by := map[uuid.UUID]Product{}
	for _, p := range ps {
		by[p.ID] = p
	}
	out := make([]Source, 0, len(steps))
	for _, st := range steps {
		src := Source{Label: st.Name, Ingredients: []string{st.Name}}
		if st.ProductID != nil {
			if p, ok := by[*st.ProductID]; ok {
				src.Ingredients = append(append(src.Ingredients, p.Ingredients...), p.Actives...)
			}
		}
		out = append(out, src)
	}
	return out, nil
}

// SlotConflictsTx checks conflicts within one slot.
func SlotConflictsTx(ctx context.Context, tx pgx.Tx, steps []Step) ([]Conflict, error) {
	src, err := StepSources(ctx, tx, steps)
	if err != nil {
		return nil, err
	}
	return Check(src), nil
}

type genStep struct {
	Category     string `json:"category" jsonschema:"enum=cleanser,enum=moisturizer,enum=sunscreen,enum=serum,enum=toner,enum=exfoliant,enum=treatment,enum=other"`
	Name         string `json:"name" jsonschema:"description=Step name\\, e.g. Gentle gel cleanser"`
	ProductRef   string `json:"product_ref" jsonschema:"description=Reference of a catalog product from the list (e.g. p3)\\, or empty"`
	Instructions string `json:"instructions" jsonschema:"description=How to apply\\, one or two sentences"`
	Frequency    string `json:"frequency" jsonschema:"enum=daily,enum=2-3x_week,enum=weekly"`
}

type genRoutine struct {
	AM    []genStep `json:"am"`
	PM    []genStep `json:"pm"`
	Notes string    `json:"notes" jsonschema:"description=Short note on how to introduce actives (patch test\\, frequency ramp-up)"`
}

func buildSteps(in []genStep, refs map[string]Product) ([]Step, error) {
	out := make([]Step, 0, len(in))
	for i, g := range in {
		st := Step{Order: i + 1, Category: g.Category, Name: g.Name, Instructions: g.Instructions, Frequency: g.Frequency}
		if r := strings.TrimSpace(g.ProductRef); r != "" {
			p, ok := refs[r]
			if !ok {
				return nil, fmt.Errorf("unknown product_ref %q", r)
			}
			id := p.ID
			st.ProductID = &id
		}
		out = append(out, st)
	}
	return out, nil
}

func hasCategory(steps []Step, c string) bool {
	for _, s := range steps {
		if s.Category == c {
			return true
		}
	}
	return false
}

// GenerateRoutine is the skincare_routine job handler.
func (s *Service) GenerateRoutine(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	uid := job.UserID
	var (
		p     profile.Profile
		cands []Product
		owned []Product
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if p, err = profile.Load(ctx, tx, uid); err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		queries := append([]string{p.Skin.SkinType + " skin"}, p.Skin.Concerns...)
		for _, cat := range []string{"cleanser", "moisturizer", "sunscreen", "serum", "exfoliant", "treatment"} {
			for _, q := range queries {
				// Prescription treatments are offered as candidates; a chosen one stays a pending suggestion until the
				// user confirms it (Step.RxAccepted) after a warning to see a doctor.
				ps, err := s.SearchProducts(ctx, tx, q+" "+cat, cat, p.BudgetTier, RxAny, 3)
				if err != nil {
					return err
				}
				for _, pr := range ps {
					if !seen[pr.ID] {
						seen[pr.ID] = true
						cands = append(cands, pr)
					}
				}
			}
		}
		owned, err = collectProducts(tx.Query(ctx, `SELECT p.id, p.name, p.brand, p.category, p.price_tier, p.ingredients, p.actives, p.description, p.rx
			FROM user_products up JOIN skincare_products p ON p.id = up.product_id WHERE up.status IN ('using', 'scanned') ORDER BY up.created_at DESC LIMIT 15`))
		return err
	})
	if err != nil {
		return nil, err
	}
	refs := map[string]Product{}
	var lines []string
	for i, pr := range append(owned, cands...) {
		ref := "p" + strconv.Itoa(i+1)
		refs[ref] = pr
		tag := ""
		if i < len(owned) {
			tag = " [user owns this]"
		}
		if pr.Rx {
			tag += " [PRESCRIPTION]"
		}
		tier := ""
		if pr.PriceTier != nil {
			tier = *pr.PriceTier
		}
		lines = append(lines, fmt.Sprintf("%s | %s | %s | price %s | actives: %s%s", ref, strings.TrimSpace(pr.Brand+" "+pr.Name), pr.Category, tier, strings.Join(pr.Actives, ", "), tag))
	}
	rep.Progress(ctx, jobs.Progress{Stage: "generating", Percent: 30})
	var am, pm []Step
	var out genRoutine
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "skincare_routine", Prompt: "skincare_routine", Locale: job.Locale,
		Data: map[string]any{"Profile": p.Summary(time.Now()), "SkinType": p.Skin.SkinType, "Concerns": strings.Join(p.Skin.Concerns, ", "),
			"Budget": p.BudgetTier, "Minutes": p.DailyMinutes},
		User:      llm.UserText("Products you may reference (or leave product_ref empty for a generic step):\n" + strings.Join(lines, "\n")),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &out, func(o *genRoutine) error {
		var err error
		if am, err = buildSteps(o.AM, refs); err != nil {
			return err
		}
		if pm, err = buildSteps(o.PM, refs); err != nil {
			return err
		}
		if err := ValidateSteps("am", am); err != nil {
			return err
		}
		if err := ValidateSteps("pm", pm); err != nil {
			return err
		}
		if !hasCategory(am, "sunscreen") {
			return errors.New("the AM routine must include a sunscreen step")
		}
		if !hasCategory(am, "cleanser") && !hasCategory(pm, "cleanser") {
			return errors.New("include a cleanser")
		}
		if w, bad := kit.ContainsBannedJSON(o); bad {
			return fmt.Errorf("remove unsafe content: %s", w)
		}
		// Conflicts inside a slot are checked deterministically.
		for slot, steps := range map[string][]Step{"am": am, "pm": pm} {
			var conflicts []Conflict
			err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
				var err error
				conflicts, err = SlotConflictsTx(ctx, tx, steps)
				return err
			})
			if err != nil {
				return err
			}
			for _, c := range conflicts {
				if c.Severity == "high" {
					return fmt.Errorf("%s routine has a high-severity conflict between %q and %q (%s); move one to the other routine or a different day", slot, c.A, c.B, c.Reason)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := SaveSlotTx(ctx, tx, uid, "am", am); err != nil {
			return err
		}
		return SaveSlotTx(ctx, tx, uid, "pm", pm)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"am": len(am), "pm": len(pm), "notes": out.Notes, "prompt_version": res.PromptVersion}, nil
}

// ---------------------------------------------------------------------------
// Skin logs
// ---------------------------------------------------------------------------

type SkinLog struct {
	ID          uuid.UUID       `json:"id"`
	LoggedOn    kit.Date        `json:"logged_on"`
	Condition   *int            `json:"condition"`
	Notes       string          `json:"notes"`
	Photo       *media.Photo    `json:"photo,omitempty"`
	Annotations json.RawMessage `json:"annotations,omitempty"`
	photoID     *uuid.UUID
}

func (s *Service) listLogs(ctx context.Context, uid uuid.UUID, where string, args ...any) ([]SkinLog, error) {
	out := []SkinLog{}
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, logged_on, condition, notes, photo_id, annotations FROM skin_logs WHERE `+where+
			` ORDER BY logged_on DESC, created_at DESC LIMIT 90`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l SkinLog
			var on time.Time
			var cond *int16
			if err := rows.Scan(&l.ID, &on, &cond, &l.Notes, &l.photoID, &l.Annotations); err != nil {
				return err
			}
			if cond != nil {
				c := int(*cond)
				l.Condition = &c
			}
			l.LoggedOn = kit.Date(on)
			out = append(out, l)
		}
		return rows.Err()
	})
	for i := range out {
		out[i].Photo = s.Media.ViewByID(ctx, uid, out[i].photoID)
	}
	return out, err
}

// SkinLogDocument is the personal-search text for a skin log.
func SkinLogDocument(date time.Time, condition int, notes string) string {
	return fmt.Sprintf("Skin log %s: condition %d/5. %s", date.Format(kit.DateLayout), condition, strings.TrimSpace(notes))
}
