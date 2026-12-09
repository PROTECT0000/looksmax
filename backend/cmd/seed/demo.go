package main

// Demo mode (-demo): creates three demo accounts with ~60 days of realistic, deterministic history so a fresh
// deployment looks lived-in. No LLM, embedding or other paid API is called.
//
// Idempotency: an existing demo account (matched by email and the profiles.consents.demo_seed marker) is
// deleted (all per-user rows cascade, like DELETE /me, plus its analytics events) and recreated, so a re-run
// never duplicates rows and the history always ends today. Accounts with a demo email but without the marker
// are left untouched unless -demo-force is given.
//
// Every per-user row is written inside db.WithUserTx through the runtime (RLS) role, reusing the module
// functions the API uses (onboarding steps, nutrition targets and logs, workout sessions/sets/PRs, body metrics,
// skincare routine, plan + task completion, memories). Direct SQL is used only where the API path needs an LLM
// (program, plan and hair recommendation contents, coach replies) or to backdate timestamps.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/hair"
	"looksmax/internal/llm"
	"looksmax/internal/memory"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/plan"
	"looksmax/internal/progress"
	"looksmax/internal/skincare"
	"looksmax/internal/storage"
	"looksmax/internal/vectorsearch"
	"looksmax/internal/workout"
)

const (
	demoTimezone       = "Asia/Jakarta"
	demoMarker         = "demo_seed"
	demoPromptVersion  = "demo_seed"
	defaultDemoPass    = "LooksmaxDemo2026!"
	defaultDemoDomain  = "looksmax.app"
	defaultDemoHistory = 60
)

type demoOptions struct {
	Password string
	Domain   string
	Days     int
	Force    bool
}

// ---------------------------------------------------------------------------
// Catalog
// ---------------------------------------------------------------------------

type catalog struct {
	foods      map[string]nutrition.Food
	exercises  map[string]workout.Exercise
	products   map[string]uuid.UUID
	hairstyles map[string]uuid.UUID
}

func loadCatalog(ctx context.Context, d *db.DB) (*catalog, error) {
	c := &catalog{foods: map[string]nutrition.Food{}, exercises: map[string]workout.Exercise{}, products: map[string]uuid.UUID{}, hairstyles: map[string]uuid.UUID{}}
	err := d.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, slug, name, coalesce(local_name, ''), category, kcal_per_100g::float8, protein_per_100g::float8,
			carbs_per_100g::float8, fat_per_100g::float8, fiber_per_100g::float8, sugar_per_100g::float8, sodium_mg_per_100g::float8,
			default_serving_g::float8, serving_label FROM foods`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var f nutrition.Food
			if err := rows.Scan(&f.ID, &f.Slug, &f.Name, &f.LocalName, &f.Category, &f.KcalPer100g, &f.ProteinPer100g, &f.CarbsPer100g,
				&f.FatPer100g, &f.FiberPer100g, &f.SugarPer100g, &f.SodiumMgPer100g, &f.DefaultServingG, &f.ServingLabel); err != nil {
				rows.Close()
				return err
			}
			c.foods[f.Slug] = f
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		idRows, err := tx.Query(ctx, `SELECT id FROM exercises`)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(idRows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		exs, err := workout.ExercisesByID(ctx, tx, ids)
		if err != nil {
			return err
		}
		for _, e := range exs {
			c.exercises[e.Slug] = e
		}
		for table, dst := range map[string]map[string]uuid.UUID{"skincare_products": c.products, "hairstyles": c.hairstyles} {
			rows, err := tx.Query(ctx, `SELECT slug, id FROM `+table+` WHERE slug IS NOT NULL`)
			if err != nil {
				return err
			}
			for rows.Next() {
				var slug string
				var id uuid.UUID
				if err := rows.Scan(&slug, &id); err != nil {
					rows.Close()
					return err
				}
				dst[slug] = id
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(c.foods) == 0 || len(c.exercises) == 0 || len(c.products) == 0 || len(c.hairstyles) == 0 {
		return nil, errors.New("catalogs are empty: run the catalog seed (make seed) before -demo")
	}
	return c, nil
}

// ---------------------------------------------------------------------------
// Entry point
// ---------------------------------------------------------------------------

func runDemo(ctx context.Context, opts demoOptions) error {
	if len(opts.Password) < 8 {
		return errors.New("-demo-password must be at least 8 characters")
	}
	if opts.Days < 14 || opts.Days > 180 {
		return errors.New("-demo-days must be 14-180")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	appDB, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("runtime database: %w", err)
	}
	defer appDB.Close()
	ownerDB, err := db.Open(ctx, cfg.DatabaseOwnerURL)
	if err != nil {
		return fmt.Errorf("owner database: %w", err)
	}
	defer ownerDB.Close()

	cat, err := loadCatalog(ctx, appDB)
	if err != nil {
		return err
	}
	realNow := time.Now()
	type result struct {
		p      persona
		email  string
		uid    uuid.UUID
		counts []tableCount
	}
	var results []result
	for _, p := range personas() {
		email := p.EmailLocal + "@" + strings.TrimPrefix(opts.Domain, "@")
		uid, err := seedPersona(ctx, cfg, appDB, ownerDB, cat, p, email, opts, realNow)
		if err != nil {
			return fmt.Errorf("demo %s: %w", p.Key, err)
		}
		counts, err := countRows(ctx, appDB, ownerDB, uid)
		if err != nil {
			return err
		}
		results = append(results, result{p, email, uid, counts})
		slog.Info("demo account seeded", "email", email, "user_id", uid)
	}
	analytics.RefreshOnce(ctx, appDB)

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintf(w, "\nDemo accounts (password for all: %s)\n", opts.Password)
	for _, r := range results {
		fmt.Fprintf(w, "  %s\t%s\t%s\n", r.email, r.p.DisplayName, r.uid)
	}
	fmt.Fprintln(w, "\nRows per account:")
	header := "  table"
	for _, r := range results {
		header += "\t" + r.p.Key
	}
	fmt.Fprintln(w, header)
	for i, tc := range results[0].counts {
		line := "  " + tc.Table
		for _, r := range results {
			line += fmt.Sprintf("\t%d", r.counts[i].N)
		}
		fmt.Fprintln(w, line)
	}
	return w.Flush()
}

// seedPersona (re)creates one account and fills its history in a single user transaction.
func seedPersona(ctx context.Context, cfg config.Config, appDB, ownerDB *db.DB, cat *catalog, p persona, email string, opts demoOptions, realNow time.Time) (uuid.UUID, error) {
	var existing uuid.UUID
	err := appDB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		var hash string
		return tx.QueryRow(ctx, "SELECT id, password_hash FROM auth_find_user_by_email($1)", email).Scan(&existing, &hash)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return uuid.Nil, err
	default:
		if err := resetDemoUser(ctx, cfg, appDB, ownerDB, existing, email, opts.Force); err != nil {
			return uuid.Nil, err
		}
	}

	hash, err := argon2id.CreateHash(opts.Password, argon2id.DefaultParams)
	if err != nil {
		return uuid.Nil, err
	}
	var uid uuid.UUID
	if err := appDB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT auth_create_user($1, $2, $3, $4)", email, hash, p.DisplayName, "id").Scan(&uid)
	}); err != nil {
		return uuid.Nil, err
	}
	err = appDB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		b := newBuilder(ctx, tx, uid, p, cat, opts.Days, realNow)
		return b.build()
	})
	if err != nil {
		// Leave nothing half-seeded behind.
		_ = appDB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, uid)
			return err
		})
		return uuid.Nil, err
	}
	return uid, nil
}

// resetDemoUser deletes a previously seeded demo account the same way DELETE /me does (the user row; every
// per-user table cascades; stored media under users/<id>/), plus the account's analytics events.
func resetDemoUser(ctx context.Context, cfg config.Config, appDB, ownerDB *db.DB, uid uuid.UUID, email string, force bool) error {
	var isDemo bool
	var photos int
	err := appDB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT coalesce((consents->>'`+demoMarker+`')::boolean, false) FROM profiles`).Scan(&isDemo); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM photos`).Scan(&photos)
	})
	if err != nil {
		return err
	}
	if !isDemo && !force {
		return fmt.Errorf("%s exists but was not created by the demo seeder; refusing to delete it (use -demo-force to override)", email)
	}
	// The app role may only append analytics events; the owner role removes the account's events so a re-run
	// does not leave orphaned (user_id NULL) copies behind.
	if err := ownerDB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM analytics_events WHERE user_id = $1`, uid)
		return err
	}); err != nil {
		return err
	}
	if err := appDB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, uid)
		return err
	}); err != nil {
		return err
	}
	if photos > 0 {
		store, err := storage.NewS3(ctx, storage.S3Config{Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			Bucket: cfg.S3Bucket, Region: cfg.S3Region, UseSSL: cfg.S3UseSSL})
		if err == nil {
			err = store.DeletePrefix(ctx, storage.UserPrefix(uid.String()))
		}
		if err != nil {
			slog.Warn("demo: could not delete stored media of the old account", "user_id", uid, "err", err)
		}
	}
	slog.Info("demo account deleted for re-seeding", "email", email, "user_id", uid)
	return nil
}

type tableCount struct {
	Table string
	N     int
}

var countedTables = []string{"body_metrics", "nutrition_targets", "food_logs", "food_log_items", "workout_programs", "workout_program_days",
	"workout_sessions", "workout_sets", "personal_records", "skincare_routines", "user_products", "skin_logs", "plans", "plan_tasks",
	"task_completions", "hair_recommendations", "conversations", "messages", "user_memories", "user_documents"}

func countRows(ctx context.Context, appDB, ownerDB *db.DB, uid uuid.UUID) ([]tableCount, error) {
	var out []tableCount
	err := appDB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		for _, t := range countedTables {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+t).Scan(&n); err != nil {
				return err
			}
			out = append(out, tableCount{t, n})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// analytics_events is not readable by the app role.
	var n int
	if err := ownerDB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM analytics_events WHERE user_id = $1`, uid).Scan(&n)
	}); err != nil {
		return nil, err
	}
	return append(out, tableCount{"analytics_events", n}), nil
}

// ---------------------------------------------------------------------------
// Builder: one persona inside one user transaction
// ---------------------------------------------------------------------------

type demoEvent struct {
	Name    string
	Props   map[string]any
	At      time.Time
	Session string
	Client  bool
}

type seededTask struct {
	ID         uuid.UUID
	Module     string
	Slot       string
	Schedule   plan.Schedule
	Def        *taskDef
	WorkoutDay *uuid.UUID
}

type programDay struct {
	ID  uuid.UUID
	Def dayDef
}

type builder struct {
	ctx     context.Context
	tx      pgx.Tx
	uid     uuid.UUID
	p       persona
	cat     *catalog
	loc     *time.Location
	clock   time.Time
	realNow time.Time
	start   time.Time // signup date (UTC-midnight date value, like kit.LocalToday)
	days    int

	onb   *onboarding.Service
	nut   *nutrition.Service
	plans *plan.Service
	mem   *memory.Service

	targets  nutrition.Targets
	program  []programDay
	lifters  map[string]*lifter
	tasks    []seededTask
	events   []demoEvent
	session  string
	convByDy map[int]uuid.UUID
}

func newBuilder(ctx context.Context, tx pgx.Tx, uid uuid.UUID, p persona, cat *catalog, days int, realNow time.Time) *builder {
	b := &builder{ctx: ctx, tx: tx, uid: uid, p: p, cat: cat, loc: kit.Location(demoTimezone), realNow: realNow, days: days,
		lifters: map[string]*lifter{}, convByDy: map[int]uuid.UUID{}}
	b.start = kit.LocalToday(realNow, demoTimezone).AddDate(0, 0, -days)
	now := func() time.Time { return b.clock }
	b.onb = &onboarding.Service{Now: now}
	b.nut = &nutrition.Service{Now: now}
	b.plans = &plan.Service{Now: now}
	b.mem = &memory.Service{Log: slog.Default()} // no embedder: memories are stored without vectors (full-text recall)
	return b
}

func (b *builder) rng(stream uint64) *rand.Rand { return newRNG(b.p.Seed, stream) }

// at returns the local time h:m on date.
func (b *builder) at(date time.Time, h, m int) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), h, m, 0, 0, b.loc)
}

func (b *builder) future(t time.Time) bool { return t.After(b.realNow) }

func (b *builder) exec(sql string, args ...any) error {
	_, err := b.tx.Exec(b.ctx, sql, args...)
	return err
}

func (b *builder) track(name string, at time.Time, props map[string]any) {
	b.events = append(b.events, demoEvent{Name: name, Props: props, At: at, Session: b.session})
}

func (b *builder) screen(screen string, at time.Time) {
	b.events = append(b.events, demoEvent{Name: analytics.EventScreenView, Props: map[string]any{"screen": screen}, At: at, Session: b.session, Client: true})
}

func (b *builder) build() error {
	weights := weightCurve(b.p.StartWeight, b.p.EndWeight, b.days+1, b.p.WeightSD, b.p.WeightEase, kit.ISOWeekday(b.start), b.rng(1))
	signup := b.at(b.start, 19, 30)
	b.session = fmt.Sprintf("%016x", b.rng(99).Uint64())
	if err := b.onboard(signup, weights[0]); err != nil {
		return fmt.Errorf("onboarding: %w", err)
	}
	if err := b.createProgram(signup.Add(16 * time.Minute)); err != nil {
		return fmt.Errorf("program: %w", err)
	}
	if err := b.createRoutine(signup.Add(17 * time.Minute)); err != nil {
		return fmt.Errorf("routine: %w", err)
	}
	if err := b.createHairRec(signup.Add(18 * time.Minute)); err != nil {
		return fmt.Errorf("hair: %w", err)
	}
	if err := b.savePlan(b.p.Plan1, b.start, signup.Add(19*time.Minute)); err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	b.screen("today", signup.Add(20*time.Minute))
	if err := b.simulate(weights); err != nil {
		return err
	}
	// Timestamps the module functions set to now(): align them with the simulated history.
	for _, q := range []string{
		`UPDATE food_logs SET created_at = logged_at`,
		`UPDATE body_metrics SET created_at = (measured_on + time '06:45') AT TIME ZONE '` + demoTimezone + `'`,
		`UPDATE user_documents SET created_at = occurred_at`,
		`UPDATE profiles SET updated_at = $1`,
	} {
		args := []any{}
		if strings.Contains(q, "$1") {
			args = append(args, b.realNow)
		}
		if err := b.exec(q, args...); err != nil {
			return err
		}
	}
	return b.insertEvents()
}

// onboard runs onboarding steps 1-6 through the onboarding module (step 7 needs photos and is skipped; the
// account is marked completed like the baseline job does) and computes the first nutrition targets.
func (b *builder) onboard(signup time.Time, weight float64) error {
	birth := kit.LocalToday(b.realNow, demoTimezone).AddDate(-b.p.Age, 0, -b.p.BirthOffset)
	steps := []map[string]any{
		{"locale": "id", "age_confirmed": true, "consents": map[string]any{"disclaimer": true, "photo_storage": true}, "timezone": demoTimezone},
		{"sex": b.p.Sex, "birth_date": birth.Format(kit.DateLayout), "height_cm": b.p.HeightCM, "weight_kg": weight, "activity_level": b.p.Activity},
		b.p.Step3, b.p.Step4, b.p.Step5, b.p.Step6,
	}
	if err := b.exec(`UPDATE users SET created_at = $2, updated_at = $2 WHERE id = $1`, b.uid, signup); err != nil {
		return err
	}
	if err := b.exec(`UPDATE profiles SET created_at = $1`, signup); err != nil {
		return err
	}
	b.track(analytics.EventSignup, signup, map[string]any{"locale": "id"})
	for i, body := range steps {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		b.clock = signup.Add(time.Duration(i+1) * 2 * time.Minute)
		if err := b.onb.ApplyStepTx(b.ctx, b.tx, b.uid, i+1, raw); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
		b.track(analytics.EventOnboardingStep, b.clock, map[string]any{"step": i + 1})
	}
	done := signup.Add(15 * time.Minute)
	b.clock = done
	if err := b.exec(`UPDATE profiles SET onboarding_completed_at = $1, consents = consents || jsonb_build_object($2::text, true)`, done, demoMarker); err != nil {
		return err
	}
	b.track(analytics.EventOnboardingCompleted, done, map[string]any{"count": 0})
	return b.recomputeTargets(done)
}

func (b *builder) recomputeTargets(at time.Time) error {
	b.clock = at
	t, err := b.nut.RecomputeTx(b.ctx, b.tx, b.uid, "")
	if err != nil {
		return err
	}
	b.targets = t
	return b.exec(`UPDATE nutrition_targets SET computed_at = $1 WHERE id = (SELECT id FROM nutrition_targets ORDER BY computed_at DESC LIMIT 1)`, at)
}

// createProgram stores the persona's program after the same validation the generator applies
// (workout.ValidateProgram via ValidateActiveTx, plus equipment checks).
func (b *builder) createProgram(at time.Time) error {
	prof, err := profile.Load(b.ctx, b.tx, b.uid)
	if err != nil {
		return err
	}
	var days []workout.ProgramDay
	for i, d := range b.p.Program.Days {
		wd := d.Weekday
		pd := workout.ProgramDay{ID: uuid.New(), DayIndex: i, Name: d.Name, Weekday: &wd}
		for _, e := range d.Exercises {
			ex, ok := b.cat.exercises[e.Slug]
			if !ok {
				return fmt.Errorf("unknown exercise %q", e.Slug)
			}
			if !workout.EquipmentOK(ex.Equipment, prof.Fitness.Equipment) {
				return fmt.Errorf("%s needs %v, user has %v", e.Slug, ex.Equipment, prof.Fitness.Equipment)
			}
			pd.Exercises = append(pd.Exercises, workout.ProgramExercise{ExerciseID: ex.ID, Sets: e.Sets, RepsMin: e.RepsMin, RepsMax: e.RepsMax,
				RPE: e.RPE, RestSeconds: e.Rest, Notes: e.Notes})
			if _, ok := b.lifters[e.Slug]; !ok {
				b.lifters[e.Slug] = newLifter(liftSpec{
					Target:     workout.Target{Sets: e.Sets, RepsMin: e.RepsMin, RepsMax: e.RepsMax, RPE: e.RPE, RestSeconds: e.Rest},
					Lower:      workout.IsLower(ex.PrimaryMuscles),
					Bodyweight: e.StartKG == 0,
					StartKG:    e.StartKG, StepKG: e.StepKG, MaxJumpKG: e.MaxJumpKG, GrowthWeek: b.p.GrowthWeek,
				})
			}
		}
		days = append(days, pd)
		b.program = append(b.program, programDay{ID: pd.ID, Def: d})
	}
	if err := workout.ValidateActiveTx(b.ctx, b.tx, b.uid, days, len(days)); err != nil {
		return err
	}
	var programID uuid.UUID
	if err := b.tx.QueryRow(b.ctx, `INSERT INTO workout_programs (user_id, name, goal, weeks, days_per_week, notes, prompt_version, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, b.uid, b.p.Program.Name, b.p.Program.Goal, b.p.Program.Weeks, len(days),
		b.p.Program.Notes, demoPromptVersion, at).Scan(&programID); err != nil {
		return err
	}
	for _, d := range days {
		if err := b.exec(`INSERT INTO workout_program_days (id, program_id, user_id, day_index, name, weekday, exercises) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			d.ID, programID, b.uid, d.DayIndex, d.Name, d.Weekday, kit.JSONB(d.Exercises)); err != nil {
			return err
		}
	}
	return nil
}

// createRoutine saves both routine slots with skincare.SaveSlotTx after the generator's checks
// (valid steps, AM sunscreen, a cleanser, no high-severity conflict inside a slot).
func (b *builder) createRoutine(at time.Time) error {
	slots := map[string][]skincare.Step{}
	for slot, defs := range map[string][]routineStep{"am": b.p.AM, "pm": b.p.PM} {
		var steps []skincare.Step
		for i, d := range defs {
			id, ok := b.cat.products[d.Product]
			if !ok {
				return fmt.Errorf("unknown product %q", d.Product)
			}
			steps = append(steps, skincare.Step{Order: i + 1, Category: d.Category, Name: d.Name, ProductID: &id,
				Instructions: d.Instructions, Frequency: d.Frequency, RxAccepted: d.RxAccepted})
		}
		if err := skincare.ValidateSteps(slot, steps); err != nil {
			return fmt.Errorf("%s: %w", slot, err)
		}
		conflicts, err := skincare.SlotConflictsTx(b.ctx, b.tx, steps)
		if err != nil {
			return err
		}
		for _, c := range conflicts {
			if c.Severity == "high" {
				return fmt.Errorf("%s routine: high-severity conflict %s / %s", slot, c.A, c.B)
			}
		}
		slots[slot] = steps
	}
	if !hasCategory(slots["am"], "sunscreen") || !(hasCategory(slots["am"], "cleanser") || hasCategory(slots["pm"], "cleanser")) {
		return errors.New("routine needs an AM sunscreen and a cleanser")
	}
	for _, slot := range []string{"am", "pm"} {
		if err := skincare.SaveSlotTx(b.ctx, b.tx, b.uid, slot, slots[slot]); err != nil {
			return err
		}
		for _, st := range slots[slot] {
			if err := b.exec(`INSERT INTO user_products (user_id, product_id, status, created_at) VALUES ($1, $2, 'using', $3) ON CONFLICT DO NOTHING`,
				b.uid, *st.ProductID, at); err != nil {
				return err
			}
		}
	}
	return b.exec(`UPDATE skincare_routines SET updated_at = $1`, at)
}

func hasCategory(steps []skincare.Step, c string) bool {
	for _, s := range steps {
		if s.Category == c {
			return true
		}
	}
	return false
}

// createHairRec stores a recommendation in the shape the hair module reads (hair.LatestTx) and verifies it.
func (b *builder) createHairRec(at time.Time) error {
	type storedStyle struct {
		HairstyleID uuid.UUID       `json:"hairstyle_id"`
		Why         string          `json:"why"`
		FitScore    float64         `json:"fit_score"`
		BarberCard  hair.BarberCard `json:"barber_card"`
		Styling     string          `json:"styling"`
	}
	var styles []storedStyle
	for _, s := range b.p.HairStyles {
		id, ok := b.cat.hairstyles[s.Slug]
		if !ok {
			return fmt.Errorf("unknown hairstyle %q", s.Slug)
		}
		styles = append(styles, storedStyle{id, s.Why, s.Fit, s.Card, s.Styling})
	}
	rec := map[string]any{"styles": styles, "routine": b.p.HairRoutine}
	if w, bad := kit.ContainsBannedJSON(rec); bad {
		return fmt.Errorf("banned content %q", w)
	}
	if err := b.exec(`INSERT INTO hair_recommendations (user_id, result, prompt_version, created_at) VALUES ($1, $2, $3, $4)`,
		b.uid, kit.JSONB(rec), demoPromptVersion, at); err != nil {
		return err
	}
	v, err := hair.LatestTx(b.ctx, b.tx)
	if err != nil {
		return err
	}
	if len(v.Styles) != len(styles) {
		return fmt.Errorf("hair recommendation resolved %d of %d styles", len(v.Styles), len(styles))
	}
	return nil
}

// validatePlanDef mirrors plan.ValidatePlan (4-14 valid tasks, no workout tasks, unique titles, daily load
// within the user's minutes budget).
func validatePlanDef(pd planDef, dailyMinutes int) error {
	if strings.TrimSpace(pd.Summary.Headline) == "" {
		return errors.New("headline required")
	}
	if len(pd.Tasks) < 4 || len(pd.Tasks) > 14 {
		return fmt.Errorf("4-14 tasks required, got %d", len(pd.Tasks))
	}
	maxDaily := 6
	if dailyMinutes >= 45 {
		maxDaily = 9
	} else if dailyMinutes > 0 && dailyMinutes <= 10 {
		maxDaily = 4
	}
	titles, daily := map[string]bool{}, 0
	for _, t := range pd.Tasks {
		if err := plan.ValidateTask(t.Spec); err != nil {
			return err
		}
		if t.Spec.Module == "workout" {
			return errors.New("workout tasks come from the program")
		}
		k := kit.NormalizeText(t.Spec.Title)
		if titles[k] {
			return fmt.Errorf("duplicate task %q", t.Spec.Title)
		}
		titles[k] = true
		if t.Spec.Schedule.Type == "daily" {
			daily++
		}
	}
	if daily > maxDaily {
		return fmt.Errorf("%d daily tasks exceed %d", daily, maxDaily)
	}
	if w, bad := kit.ContainsBannedJSON(pd); bad {
		return fmt.Errorf("banned content %q", w)
	}
	return nil
}

// savePlan stores a plan with plan.SavePlanTx (which also mirrors the workout program days as weekly tasks).
func (b *builder) savePlan(pd planDef, startsOn, at time.Time) error {
	prof, err := profile.Load(b.ctx, b.tx, b.uid)
	if err != nil {
		return err
	}
	if err := validatePlanDef(pd, prof.DailyMinutes); err != nil {
		return err
	}
	specs := make([]plan.TaskSpec, len(pd.Tasks))
	for i, t := range pd.Tasks {
		specs[i] = t.Spec
	}
	b.clock = at
	planID, err := plan.SavePlanTx(b.ctx, b.tx, b.uid, startsOn, pd.Summary, specs, demoPromptVersion)
	if err != nil {
		return err
	}
	if err := b.exec(`UPDATE plans SET created_at = $2 WHERE id = $1`, planID, at); err != nil {
		return err
	}
	if err := b.exec(`UPDATE plan_tasks SET created_at = $2 WHERE plan_id = $1`, planID, at); err != nil {
		return err
	}
	rows, err := b.tx.Query(b.ctx, `SELECT id, module, slot, title, schedule, (source_ref->>'day_id')::uuid FROM plan_tasks WHERE plan_id = $1 AND active`, planID)
	if err != nil {
		return err
	}
	defer rows.Close()
	b.tasks = nil
	for rows.Next() {
		var t seededTask
		var title string
		var sched []byte
		if err := rows.Scan(&t.ID, &t.Module, &t.Slot, &title, &sched, &t.WorkoutDay); err != nil {
			return err
		}
		if err := json.Unmarshal(sched, &t.Schedule); err != nil {
			return err
		}
		for i := range pd.Tasks {
			if pd.Tasks[i].Spec.Title == title {
				t.Def = &pd.Tasks[i]
			}
		}
		b.tasks = append(b.tasks, t)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	b.track(analytics.EventPlanGenerated, at, map[string]any{"count": len(pd.Tasks), "source": demoPromptVersion})
	return nil
}

// ---------------------------------------------------------------------------
// Daily simulation
// ---------------------------------------------------------------------------

type dayLog struct {
	foodLogs   int
	protein    float64
	workoutEnd *time.Time
	skinLog    bool
}

func (b *builder) simulate(weights []float64) error {
	rDays := b.rng(2)
	active := pickActiveDays(b.days+1, b.p.MissDay, 14, rDays)
	plan2Day := b.days - 20
	convDays := map[int]convDef{}
	for _, c := range b.p.Conversations {
		convDays[b.days-c.DaysAgo] = c
	}
	memDays := map[int][]memDef{}
	for _, m := range b.p.Memories {
		memDays[b.days-m.DaysAgo] = append(memDays[b.days-m.DaysAgo], m)
	}
	rMeals, rLift, rSkin, rTask, rMisc := b.rng(3), b.rng(4), b.rng(5), b.rng(6), b.rng(7)
	activeCount := 0
	for i := 1; i <= b.days; i++ {
		date := b.start.AddDate(0, 0, i)
		wd := kit.ISOWeekday(date)
		b.session = fmt.Sprintf("%016x", rMisc.Uint64())
		dayStart := len(b.events)
		_, hasConv := convDays[i]
		if i == plan2Day {
			at := b.at(date, 8, 0)
			if err := b.recomputeTargets(at); err != nil {
				return err
			}
			if err := b.savePlan(b.p.Plan2, date, at.Add(time.Minute)); err != nil {
				return fmt.Errorf("plan 2: %w", err)
			}
		}
		if !(active[i] || i == plan2Day || hasConv) {
			// Memories come from the background extractor, not from app use that day.
			for _, m := range memDays[i] {
				if err := b.memory(date, m); err != nil {
					return fmt.Errorf("memory: %w", err)
				}
			}
			continue
		}
		activeCount++
		var dl dayLog

		// Morning weigh-in (weekly body fat / waist on Sunday).
		if rMisc.Float64() < 0.86 || wd == 7 {
			t := b.at(date, 6, 25+rMisc.IntN(40))
			if !b.future(t) {
				in := progress.MetricInput{WeightKG: &weights[i]}
				if wd == 7 {
					frac := float64(i) / float64(b.days)
					bf := round1(b.p.BodyFat[0] + (b.p.BodyFat[1]-b.p.BodyFat[0])*frac + gauss(rMisc, 0.3, 2))
					in.BodyFatPct = &bf
					if b.p.Waist[0] > 0 {
						waist := round1(b.p.Waist[0] + (b.p.Waist[1]-b.p.Waist[0])*frac + gauss(rMisc, 0.4, 2))
						in.WaistCM = &waist
					}
				}
				if err := progress.UpsertMetricTx(b.ctx, b.tx, b.uid, date, in); err != nil {
					return err
				}
				b.screen("me/progress", t)
			}
		}

		// Workout on program days.
		for _, d := range b.program {
			if d.Def.Weekday == wd && rLift.Float64() >= b.p.MissWorkout {
				end, err := b.workoutSession(date, d, float64(i)/7, rLift)
				if err != nil {
					return fmt.Errorf("workout %s: %w", date.Format(kit.DateLayout), err)
				}
				dl.workoutEnd = end
			}
		}

		if err := b.meals(date, &dl, rMeals); err != nil {
			return fmt.Errorf("meals %s: %w", date.Format(kit.DateLayout), err)
		}

		if kit.Contains(b.p.SkinDays, wd) && rSkin.Float64() > 0.15 {
			ok, err := b.skinLog(date, i, rSkin)
			if err != nil {
				return err
			}
			dl.skinLog = ok
		}

		if c, ok := convDays[i]; ok {
			if err := b.conversation(date, c); err != nil {
				return fmt.Errorf("conversation: %w", err)
			}
		}
		for _, m := range memDays[i] {
			if err := b.memory(date, m); err != nil {
				return fmt.Errorf("memory: %w", err)
			}
		}

		if err := b.completeTasks(date, dl, rTask); err != nil {
			return fmt.Errorf("tasks %s: %w", date.Format(kit.DateLayout), err)
		}

		// Every active day opens on the Today screen; a fresh login now and then (refresh tokens last 30 days).
		if len(b.events) > dayStart {
			first := b.events[dayStart].At
			for _, e := range b.events[dayStart:] {
				if e.At.Before(first) {
					first = e.At
				}
			}
			b.screen("today", first.Add(-40*time.Second))
			if activeCount%9 == 1 {
				b.track(analytics.EventLogin, first.Add(-time.Minute), nil)
			}
		}
	}
	return nil
}

var sessionNotes = []string{"Tenaga lagi bagus hari ini.", "Kurang tidur, fokus teknik saja.", "Gym ramai, istirahat antar set agak lama.", "Pump-nya mantap.", "Pemanasan lebih lama, badan agak kaku."}

// workoutSession logs a session with workout.StartSessionTx / LogSetTx (PR detection) / FinishTx.
// It returns the end time, or nil when the session would still be in the future.
func (b *builder) workoutSession(date time.Time, d programDay, weeks float64, r *rand.Rand) (*time.Time, error) {
	start := b.at(date, b.p.TrainAt[0], b.p.TrainAt[1]).Add(time.Duration(r.IntN(40)-15) * time.Minute)
	if b.future(start.Add(90 * time.Minute)) {
		return nil, nil
	}
	dayID := d.ID
	sid, created, err := workout.StartSessionTx(b.ctx, b.tx, b.uid, &dayID)
	if err != nil {
		return nil, err
	}
	if !created {
		return nil, errors.New("an unfinished session already exists")
	}
	if err := b.exec(`UPDATE workout_sessions SET started_at = $2, created_at = $2 WHERE id = $1`, sid, start); err != nil {
		return nil, err
	}
	b.screen("train/session", start)
	b.track(analytics.EventWorkoutStarted, start, map[string]any{"source": "app"})
	t := start.Add(time.Duration(5+r.IntN(5)) * time.Minute)
	logSet := func(in workout.SetInput) error {
		st, _, err := workout.LogSetTx(b.ctx, b.tx, b.uid, sid, in)
		if err != nil {
			return err
		}
		if err := b.exec(`UPDATE workout_sets SET created_at = $2 WHERE id = $1`, st.ID, t); err != nil {
			return err
		}
		return b.exec(`UPDATE personal_records SET achieved_at = $2 WHERE set_id = $1`, st.ID, t)
	}
	for idx, e := range d.Def.Exercises {
		ex := b.cat.exercises[e.Slug]
		l := b.lifters[e.Slug]
		sugg, sets := l.session(weeks, r)
		if idx == 0 && !l.spec.Bodyweight {
			if err := logSet(workout.SetInput{ExerciseID: ex.ID, Reps: 8, WeightKG: roundTo(sugg.WeightKG*0.5, l.spec.StepKG), IsWarmup: true}); err != nil {
				return nil, err
			}
			t = t.Add(2 * time.Minute)
		}
		for _, s := range sets {
			if err := logSet(workout.SetInput{ExerciseID: ex.ID, Reps: s.Reps, WeightKG: s.WeightKG, RPE: s.RPE}); err != nil {
				return nil, err
			}
			t = t.Add(time.Duration(e.Rest+35+r.IntN(30)) * time.Second)
		}
		t = t.Add(time.Duration(60+r.IntN(90)) * time.Second)
	}
	end := t.Add(2 * time.Minute)
	notes := ""
	if r.Float64() < 0.2 {
		notes = sessionNotes[r.IntN(len(sessionNotes))]
	}
	sum, err := workout.FinishTx(b.ctx, b.tx, b.uid, sid, notes, end)
	if err != nil {
		return nil, err
	}
	b.track(analytics.EventWorkoutCompleted, end, map[string]any{"count": sum.Sets, "duration_min": sum.DurationMin})
	return &end, nil
}

// meals logs the day's food through nutrition.ResolveCatalogTx + CreateLogTx (deterministic macros, sugar,
// sodium and the personal-search document). Portions are scaled so the planned day lands near the target.
func (b *builder) meals(date time.Time, dl *dayLog, r *rand.Rand) error {
	wd := kit.ISOWeekday(date)
	weekend := wd == 6 || wd == 7
	pick := func(pool, weekendPool []mealOption) mealOption {
		if weekend && len(weekendPool) > 0 && r.Float64() < 0.55 {
			return weekendPool[r.IntN(len(weekendPool))]
		}
		return pool[r.IntN(len(pool))]
	}
	mp := b.p.Meals
	type plannedMeal struct {
		meal  string
		items mealOption
		prob  float64
		h, m  int
	}
	dinnerH, dinnerM := 19, 0
	if dl.workoutEnd != nil && dl.workoutEnd.In(b.loc).Hour() >= 17 {
		e := dl.workoutEnd.In(b.loc).Add(35 * time.Minute)
		dinnerH, dinnerM = e.Hour(), e.Minute()
	}
	snackP := 0.7
	if weekend {
		snackP = 0.85
	}
	// The snack is decided first (eaten or not); the meals eaten are scaled together to the day's goal, and a
	// meal that was eaten is occasionally not logged (forgotten).
	planned := []plannedMeal{
		{"breakfast", pick(mp.Breakfast, nil), 0.92, 6, 50},
		{"lunch", pick(mp.Lunch, mp.WeekendLunch), 0.96, 12, 0},
		{"dinner", pick(mp.Dinner, mp.WeekendDinner), 0.94, dinnerH, dinnerM},
	}
	if r.Float64() < snackP {
		planned = append(planned, plannedMeal{"snack", pick(mp.Snack, mp.WeekendSnack), 1, 15, 30})
	}
	factor := b.p.KcalFactor * (1 + gauss(r, 0.06, 2))
	if weekend {
		factor *= 1.08
	}
	target := float64(b.targets.Calories) * factor
	if len(planned) == 3 {
		target *= 0.9 // no snack today: the main meals are a bit bigger, the day a bit lighter
	}
	var grams, kcal []float64
	var fixed []bool
	for _, pm := range planned {
		for _, it := range pm.items {
			fd, ok := b.cat.foods[it.Slug]
			if !ok {
				return fmt.Errorf("unknown food %q", it.Slug)
			}
			grams = append(grams, it.Grams)
			kcal = append(kcal, fd.KcalPer100g)
			fixed = append(fixed, kit.OneOf(fd.Category, "beverage", "condiment", "sauce") || kit.OneOf(it.Slug, "whey-protein-powder", "protein-bar"))
		}
	}
	scaled := scaleGrams(grams, kcal, fixed, target)
	k := 0
	for _, pm := range planned {
		n := len(pm.items)
		portion := scaled[k : k+n]
		k += n
		if r.Float64() >= pm.prob {
			continue
		}
		t := b.at(date, pm.h, pm.m).Add(time.Duration(r.IntN(50)) * time.Minute)
		if b.future(t) {
			continue
		}
		source := "manual"
		switch x := r.Float64(); {
		case x < 0.08 && (pm.meal == "lunch" || pm.meal == "dinner"):
			source = "photo"
		case x < 0.22:
			source = "text"
		}
		var refs []nutrition.ItemRef
		var words []string
		for j, it := range pm.items {
			fd := b.cat.foods[it.Slug]
			id := fd.ID
			ref := nutrition.ItemRef{FoodID: &id, Grams: portion[j]}
			local := fd.LocalName
			if local == "" {
				local = fd.Name
			}
			if source == "text" {
				ref.Name = local
			}
			words = append(words, strings.ToLower(local))
			refs = append(refs, ref)
		}
		items, unmatched, err := b.nut.ResolveCatalogTx(b.ctx, b.tx, refs)
		if err != nil {
			return err
		}
		if len(unmatched) > 0 {
			return fmt.Errorf("unmatched foods %v", unmatched)
		}
		note := ""
		if source == "text" {
			note = strings.Join(words, ", ")
		}
		b.clock = t
		if _, err := b.nut.CreateLogTx(b.ctx, b.tx, b.uid, demoTimezone, nutrition.CreateLogInput{Meal: pm.meal, Date: date, Source: source, Note: note, Items: items}); err != nil {
			return err
		}
		for _, it := range items {
			dl.protein += it.Nutrition.ProteinG
		}
		dl.foodLogs++
		screen := "nutrition"
		if source == "photo" {
			screen = "nutrition/lens"
		}
		b.screen(screen, t.Add(-30*time.Second))
		b.track(analytics.EventFoodLogged, t, map[string]any{"source": source, "items": len(items)})
	}
	return nil
}

// skinLog writes a skin log the way POST /skincare/logs does (row + personal-search document).
func (b *builder) skinLog(date time.Time, i int, r *rand.Rand) (bool, error) {
	t := b.at(date, 21, 15+r.IntN(40))
	if b.future(t) {
		return false, nil
	}
	cond := skinScore(b.p.SkinScore[0], b.p.SkinScore[1], i, b.days+1, r)
	phase := min(2, i*3/(b.days+1))
	notes := ""
	if r.Float64() < 0.85 {
		pool := b.p.SkinNotes[phase]
		notes = pool[r.IntN(len(pool))]
	}
	var id uuid.UUID
	if err := b.tx.QueryRow(b.ctx, `INSERT INTO skin_logs (user_id, condition, notes, logged_on, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		b.uid, cond, notes, date, t).Scan(&id); err != nil {
		return false, err
	}
	if err := vectorsearch.UpsertDocument(b.ctx, b.tx, b.uid, "skin_log", id, skincare.SkinLogDocument(date, cond, notes), t); err != nil {
		return false, err
	}
	b.screen("me/skin", t.Add(-time.Minute))
	return true, nil
}

// conversation stores a past coach thread in the coach module's format: user messages carry the display text,
// assistant messages are plain text blocks (no thinking/opaque provider blocks, so replay stays valid).
func (b *builder) conversation(date time.Time, c convDef) error {
	t := b.at(date, c.Hour, c.Minute)
	if b.future(t) || len(c.Exchanges) == 0 {
		return nil
	}
	var convID uuid.UUID
	title := kit.Truncate(strings.ReplaceAll(c.Exchanges[0].User, "\n", " "), 60)
	if err := b.tx.QueryRow(b.ctx, `INSERT INTO conversations (user_id, title, created_at, updated_at) VALUES ($1, $2, $3, $3) RETURNING id`,
		b.uid, title, t).Scan(&convID); err != nil {
		return err
	}
	b.screen("coach/[id]", t.Add(-20*time.Second))
	seq := 1
	for _, ex := range c.Exchanges {
		if w, bad := kit.ContainsBannedAdvice(ex.Assistant); bad {
			return fmt.Errorf("banned advice %q", w)
		}
		var userMsg uuid.UUID
		if err := b.tx.QueryRow(b.ctx, `INSERT INTO messages (conversation_id, user_id, seq, role, content, display, created_at) VALUES ($1, $2, $3, 'user', $4, $5, $6) RETURNING id`,
			convID, b.uid, seq, kit.JSONB(llm.UserText(ex.User)), kit.JSONB(map[string]any{"text": ex.User}), t).Scan(&userMsg); err != nil {
			return err
		}
		if err := vectorsearch.UpsertDocument(b.ctx, b.tx, b.uid, "chat", userMsg, "User asked the coach: "+ex.User, t); err != nil {
			return err
		}
		reply := t.Add(time.Duration(8+len(ex.Assistant)/60) * time.Second)
		if err := b.exec(`INSERT INTO messages (conversation_id, user_id, seq, role, content, created_at) VALUES ($1, $2, $3, 'assistant', $4, $5)`,
			convID, b.uid, seq+1, kit.JSONB(llm.AssistantText(ex.Assistant)), reply); err != nil {
			return err
		}
		b.track(analytics.EventCoachMessage, reply, map[string]any{"status": "succeeded", "count": 1, "source": "text"})
		seq += 2
		t = reply.Add(time.Duration(90+len(ex.User)) * time.Second)
	}
	b.convByDy[int(date.Sub(b.start).Hours()/24)] = convID
	// Mark the thread as already processed by the memory extractor (memories are seeded separately).
	return b.exec(`UPDATE conversations SET updated_at = $2, memory_extracted_at = $2 WHERE id = $1`, convID, t)
}

// memory saves a coach memory with memory.Service.SaveTx (dedupe/supersede logic, no embedding).
func (b *builder) memory(date time.Time, m memDef) error {
	t := b.at(date, 22, 40)
	if b.future(t) {
		return nil
	}
	src := map[string]any{"type": "extractor"}
	if cid, ok := b.convByDy[int(date.Sub(b.start).Hours()/24)]; ok {
		src["conversation_id"] = cid
	} else {
		src["type"] = "chat"
	}
	res, err := b.mem.SaveTx(b.ctx, b.tx, b.uid, m.Kind, m.Content, m.Importance, src)
	if err != nil {
		return err
	}
	return b.exec(`UPDATE user_memories SET created_at = $2, updated_at = $2 WHERE id = $1`, res.ID, t)
}

// completeTasks completes the day's due tasks with plan.Service.SetCompletedTx (XP, streak), tied to what the
// user actually did that day.
func (b *builder) completeTasks(date time.Time, dl dayLog, r *rand.Rand) error {
	for _, t := range b.tasks {
		if !t.Schedule.Due(date) {
			continue
		}
		var done bool
		var at time.Time
		switch {
		case t.WorkoutDay != nil:
			done = dl.workoutEnd != nil
			if done {
				at = dl.workoutEnd.Add(time.Duration(1+r.IntN(4)) * time.Minute)
			}
		case t.Def == nil:
			continue
		case t.Def.Link == "log_food":
			done = dl.foodLogs >= 3
		case t.Def.Link == "protein":
			done = dl.protein >= 0.85*float64(b.targets.ProteinG)
		case t.Def.Link == "skin_log":
			done = dl.skinLog
		default:
			done = r.Float64() < t.Def.P
		}
		if !done {
			continue
		}
		if at.IsZero() {
			switch t.Slot {
			case "am":
				at = b.at(date, 7, 30+r.IntN(45))
			case "pm":
				at = b.at(date, 22, r.IntN(50))
			default:
				at = b.at(date, 20, 15+r.IntN(60))
			}
		}
		if b.future(at) {
			continue
		}
		b.clock = at
		prog, module, err := b.plans.SetCompletedTx(b.ctx, b.tx, b.uid, t.ID, date, date, true)
		if err != nil {
			return err
		}
		if err := b.exec(`UPDATE task_completions SET created_at = $3 WHERE task_id = $1 AND completed_on = $2`, t.ID, date, at); err != nil {
			return err
		}
		if module == "" {
			module = t.Module
		}
		b.track(analytics.EventTaskCompleted, at, map[string]any{"module": module, "streak": prog.Streak})
	}
	return nil
}

// insertEvents appends the analytics events (same statement shape as the analytics tracker; the app role may
// insert events of the bound user only).
func (b *builder) insertEvents() error {
	n := len(b.events)
	if n == 0 {
		return nil
	}
	sessions, names, props, sources := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	times := make([]time.Time, n)
	for i, ev := range b.events {
		sessions[i], names[i], times[i] = ev.Session, ev.Name, ev.At
		sources[i] = analytics.SourceServer
		if ev.Client {
			sources[i] = analytics.SourceClient
		}
		p := analytics.SanitizeProps(ev.Props)
		if p == nil {
			p = map[string]any{}
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		props[i] = string(raw)
	}
	return b.exec(`INSERT INTO analytics_events (user_id, session_id, name, props, source, occurred_at, received_at)
		SELECT $1::uuid, NULLIF(s, ''), n, p::jsonb, src, t, t
		FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::timestamptz[]) AS x(s, n, p, src, t)`,
		b.uid, sessions, names, props, sources, times)
}
