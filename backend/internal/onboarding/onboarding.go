package onboarding

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analysis"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/hair"
	"looksmax/internal/httpx"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/metrics"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/plan"
	"looksmax/internal/progress"
	"looksmax/internal/skincare"
	"looksmax/internal/workout"
)

const JobBaseline = "baseline"

type Service struct {
	DB        *db.DB
	Jobs      *jobs.Queue
	Tracker   analytics.Tracker
	Log       *slog.Logger
	Analysis  *analysis.Service
	Nutrition *nutrition.Service
	Plan      *plan.Service
	Hair      *hair.Service
	Skincare  *skincare.Service
	Workout   *workout.Service
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) Routes(r chi.Router) {
	r.Get("/onboarding", httpx.Handler(s.get))
	r.Put("/onboarding/steps/{n}", httpx.Handler(s.putStep))
	r.Post("/onboarding/complete", httpx.Handler(s.complete))
}

// Data is the onboarding data echoed to the client.
func Data(p profile.Profile) map[string]any {
	d := map[string]any{
		"locale": p.Locale, "age_confirmed": p.Consents.AgeConfirmed,
		"consents":    map[string]any{"disclaimer": p.Consents.Disclaimer, "photo_storage": p.Consents.PhotoStorage},
		"focus_areas": p.FocusAreas, "fitness": p.Fitness, "skin": p.Skin, "hair": p.Hair, "lifestyle": p.Lifestyle,
		"photos": p.BaselinePhotos, "timezone": p.Timezone,
	}
	if p.Sex != "" {
		d["sex"] = p.Sex
	}
	if p.BirthDate != nil {
		d["birth_date"] = p.BirthDate.Format(kit.DateLayout)
	}
	if p.HeightCM > 0 {
		d["height_cm"] = p.HeightCM
	}
	if p.WeightKG > 0 {
		d["weight_kg"] = p.WeightKG
	}
	if p.ActivityLevel != "" {
		d["activity_level"] = p.ActivityLevel
	}
	if p.PrimaryGoal != "" {
		d["primary_goal"] = p.PrimaryGoal
	}
	if p.DailyMinutes > 0 {
		d["daily_minutes"] = p.DailyMinutes
	}
	if p.BudgetTier != "" {
		d["budget_tier"] = p.BudgetTier
	}
	return d
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var p profile.Profile
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		p, err = profile.Load(r.Context(), tx, uid)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"step": p.OnboardingStep, "completed_at": p.OnboardingCompletedAt, "data": Data(p)})
	return nil
}

type step1 struct {
	Locale       string `json:"locale"`
	AgeConfirmed bool   `json:"age_confirmed"`
	Consents     struct {
		Disclaimer   bool `json:"disclaimer"`
		PhotoStorage bool `json:"photo_storage"`
	} `json:"consents"`
	Timezone string `json:"timezone,omitempty"`
}

type step2 struct {
	Sex           string  `json:"sex"`
	BirthDate     string  `json:"birth_date"`
	HeightCM      float64 `json:"height_cm"`
	WeightKG      float64 `json:"weight_kg"`
	ActivityLevel string  `json:"activity_level"`
}

type step3 struct {
	FocusAreas   []string         `json:"focus_areas"`
	PrimaryGoal  string           `json:"primary_goal"`
	DailyMinutes int              `json:"daily_minutes"`
	BudgetTier   string           `json:"budget_tier"`
	Fitness      *profile.Fitness `json:"fitness,omitempty"`
}

type step4 struct {
	Answers  map[string]int `json:"answers"`
	Concerns []string       `json:"concerns"`
}

type step5 struct {
	Texture  string   `json:"texture"`
	Length   string   `json:"length"`
	Density  string   `json:"density"`
	Concerns []string `json:"concerns"`
}

type step7 struct {
	Photos profile.BaselinePhotos `json:"photos"`
}

var (
	focusAreas    = []string{"face", "skin", "hair", "body", "nutrition"}
	activity      = []string{"sedentary", "light", "moderate", "active", "very_active"}
	skinConcerns  = []string{"acne", "dark_spots", "texture", "redness", "dullness", "aging", "dark_circles", "oiliness", "dryness"}
	hairConcerns  = []string{"thinning", "receding", "dandruff", "frizz", "oily_scalp", "dry_scalp"}
	equipmentList = []string{"gym", "dumbbells", "barbell", "kettlebell", "bands", "pullup_bar", "bench", "none"}
)

func allOneOf(vals []string, allowed []string) bool {
	for _, v := range vals {
		if !kit.OneOf(v, allowed...) {
			return false
		}
	}
	return true
}

func decodeStrict(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return httpx.BadRequest("invalid JSON body: " + err.Error())
	}
	return nil
}

// ValidateFitness checks the optional fitness block of step 3.
func ValidateFitness(f *profile.Fitness, errs kit.Errs) {
	errs.Check(kit.OneOf(f.Level, "beginner", "intermediate", "advanced"), "fitness.level", "must be beginner, intermediate or advanced")
	errs.Check(f.DaysPerWeek >= 2 && f.DaysPerWeek <= 6, "fitness.days_per_week", "must be 2-6")
	errs.Check(f.SessionMinutes >= 10 && f.SessionMinutes <= 180, "fitness.session_minutes", "must be 10-180")
	errs.Check(allOneOf(f.Equipment, equipmentList), "fitness.equipment", "unknown equipment")
	errs.Check(len(f.Injuries) <= 10, "fitness.injuries", "max 10 entries")
}

// applyStep validates a step body and writes it. It returns the analytics props.
func (s *Service) applyStep(ctx context.Context, tx pgx.Tx, uid uuid.UUID, n int, raw json.RawMessage) error {
	errs := kit.Errs{}
	switch n {
	case 1:
		var in step1
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		errs.Check(in.Locale == "en" || in.Locale == "id", "locale", "must be en or id")
		errs.Check(in.AgeConfirmed, "age_confirmed", "you must be 18 or older")
		errs.Check(in.Consents.Disclaimer, "consents.disclaimer", "must be accepted")
		if in.Timezone != "" {
			_, err := time.LoadLocation(in.Timezone)
			errs.Check(err == nil, "timezone", "unknown time zone")
		}
		if err := errs.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET locale = $2, updated_at = now() WHERE id = $1`, uid, in.Locale); err != nil {
			return err
		}
		cons := profile.Consents{AgeConfirmed: true, Disclaimer: true, PhotoStorage: in.Consents.PhotoStorage, AcceptedAt: kit.Ptr(s.now().UTC())}
		_, err := tx.Exec(ctx, `UPDATE profiles SET consents = $1, timezone = coalesce(nullif($2, ''), timezone)`, kit.JSONB(cons), in.Timezone)
		return err
	case 2:
		var in step2
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		bd, err := kit.ParseDate(in.BirthDate)
		errs.Check(in.Sex == "male" || in.Sex == "female", "sex", "must be male or female")
		if err != nil {
			errs.Add("birth_date", "must be YYYY-MM-DD")
		} else if age := kit.Age(bd, s.now()); age < 18 || age > 100 {
			errs.Add("birth_date", "you must be 18 or older")
		}
		errs.Check(in.HeightCM >= 120 && in.HeightCM <= 250, "height_cm", "must be 120-250")
		errs.Check(in.WeightKG >= 30 && in.WeightKG <= 350, "weight_kg", "must be 30-350")
		errs.Check(kit.OneOf(in.ActivityLevel, activity...), "activity_level", "invalid activity level")
		if err := errs.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE profiles SET sex = $1, birth_date = $2, height_cm = $3, weight_kg = $4, activity_level = $5`,
			in.Sex, bd, in.HeightCM, in.WeightKG, in.ActivityLevel); err != nil {
			return err
		}
		today := kit.LocalToday(s.now(), profile.Timezone(ctx, tx))
		return progress.UpsertMetricTx(ctx, tx, uid, today, progress.MetricInput{WeightKG: &in.WeightKG})
	case 3:
		var in step3
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		errs.Check(len(in.FocusAreas) > 0 && allOneOf(in.FocusAreas, focusAreas), "focus_areas", "choose at least one of face, skin, hair, body, nutrition")
		errs.Check(len(strings.TrimSpace(in.PrimaryGoal)) > 0 && len(in.PrimaryGoal) <= 200, "primary_goal", "required, max 200 characters")
		errs.Check(kit.Contains([]int{10, 20, 45, 60}, in.DailyMinutes), "daily_minutes", "must be 10, 20, 45 or 60")
		errs.Check(kit.OneOf(in.BudgetTier, "low", "mid", "high"), "budget_tier", "must be low, mid or high")
		fit := profile.Fitness{Equipment: []string{}, Injuries: []string{}}
		if kit.Contains(in.FocusAreas, "body") && in.Fitness == nil {
			errs.Add("fitness", "required when body is a focus area")
		}
		if in.Fitness != nil {
			ValidateFitness(in.Fitness, errs)
			fit = *in.Fitness
		}
		if err := errs.Err(); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET focus_areas = $1, primary_goal = $2, daily_minutes = $3, budget_tier = $4, fitness = $5`,
			in.FocusAreas, strings.TrimSpace(in.PrimaryGoal), in.DailyMinutes, in.BudgetTier, kit.JSONB(fit))
		return err
	case 4:
		var in step4
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		for _, q := range SkinQuestions {
			v, ok := in.Answers[q]
			errs.Check(ok && v >= 1 && v <= 4, "answers."+q, "must be 1-4")
		}
		errs.Check(len(in.Answers) == len(SkinQuestions), "answers", "unexpected question")
		errs.Check(allOneOf(in.Concerns, skinConcerns), "concerns", "unknown concern")
		if err := errs.Err(); err != nil {
			return err
		}
		skinType, scores := ScoreSkin(in.Answers, in.Concerns)
		if in.Concerns == nil {
			in.Concerns = []string{}
		}
		skin := map[string]any{"answers": in.Answers, "concerns": in.Concerns, "skin_type": skinType, "scores": scores}
		_, err := tx.Exec(ctx, `UPDATE profiles SET skin = $1`, kit.JSONB(skin))
		return err
	case 5:
		var in step5
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		errs.Check(kit.OneOf(in.Texture, "straight", "wavy", "curly", "coily"), "texture", "invalid texture")
		errs.Check(kit.OneOf(in.Length, "buzz", "short", "medium", "long"), "length", "invalid length")
		errs.Check(kit.OneOf(in.Density, "thin", "medium", "thick"), "density", "invalid density")
		errs.Check(allOneOf(in.Concerns, hairConcerns), "concerns", "unknown concern")
		if err := errs.Err(); err != nil {
			return err
		}
		if in.Concerns == nil {
			in.Concerns = []string{}
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET hair = $1`, kit.JSONB(profile.Hair{Texture: in.Texture, Length: in.Length, Density: in.Density, Concerns: in.Concerns}))
		return err
	case 6:
		var in profile.Lifestyle
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		errs.Check(in.SleepHours >= 0 && in.SleepHours <= 16, "sleep_hours", "must be 0-16")
		errs.Check(in.WaterLiters >= 0 && in.WaterLiters <= 10, "water_liters", "must be 0-10")
		errs.Check(len(in.Diet.Allergies) <= 20, "diet.allergies", "max 20 entries")
		if err := errs.Err(); err != nil {
			return err
		}
		if in.Diet.Allergies == nil {
			in.Diet.Allergies = []string{}
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET lifestyle = $1`, kit.JSONB(in))
		return err
	case 7:
		var in step7
		if err := decodeStrict(raw, &in); err != nil {
			return err
		}
		errs.Check(in.Photos.Front != nil, "photos.front", "required")
		errs.Check(in.Photos.Side != nil, "photos.side", "required")
		if err := errs.Err(); err != nil {
			return err
		}
		ids := in.Photos.IDs()
		rows, err := media.ListRowsTx(ctx, tx, ids)
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return kit.Errs{"photos": "unknown photo id"}.Err()
		}
		_, err = tx.Exec(ctx, `UPDATE profiles SET baseline_photos = $1`, kit.JSONB(in.Photos))
		return err
	}
	return httpx.ErrNotFound
}

// ApplyStepTx validates and saves onboarding step n (1-7) for the user bound to tx and advances
// onboarding_step, exactly like PUT /onboarding/steps/{n} (used by the HTTP handler and the demo seeder).
func (s *Service) ApplyStepTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, n int, raw json.RawMessage) error {
	if err := s.applyStep(ctx, tx, uid, n, raw); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE profiles SET onboarding_step = greatest(onboarding_step, $1), updated_at = now()`, n)
	return err
}

func (s *Service) putStep(w http.ResponseWriter, r *http.Request) error {
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil || n < 1 || n > 7 {
		return httpx.ErrNotFound
	}
	var raw json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var p profile.Profile
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if err := s.ApplyStepTx(r.Context(), tx, uid, n, raw); err != nil {
			return err
		}
		var err error
		p, err = profile.Load(r.Context(), tx, uid)
		return err
	})
	if err != nil {
		return err
	}
	s.Tracker.Track(r.Context(), &uid, analytics.EventOnboardingStep, map[string]any{"step": n})
	httpx.JSON(w, http.StatusOK, map[string]any{"step": p.OnboardingStep, "data": Data(p)})
	return nil
}

func (s *Service) complete(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var jid uuid.UUID
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		p, err := profile.Load(r.Context(), tx, uid)
		if err != nil {
			return err
		}
		errs := kit.Errs{}
		errs.Check(p.Consents.AgeConfirmed, "step_1", "incomplete")
		errs.Check(p.Sex != "" && p.BirthDate != nil && p.HeightCM > 0 && p.WeightKG > 0, "step_2", "incomplete")
		errs.Check(len(p.FocusAreas) > 0, "step_3", "incomplete")
		errs.Check(p.BaselinePhotos.Front != nil, "step_7", "incomplete")
		if err := errs.Err(); err != nil {
			return err
		}
		jid, err = s.Jobs.EnqueueTx(r.Context(), tx, uid, JobBaseline, map[string]any{})
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": jid})
	return nil
}

type quietReporter struct{}

func (quietReporter) Progress(context.Context, jobs.Progress) {}

// Baseline is the baseline job handler. Every step after the face analysis is tolerant: a failed optional
// step is logged and the job continues.
func (s *Service) Baseline(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	uid := job.UserID
	// The user waits on a progress screen: ask for fast output and low effort on every model call of this job.
	ctx = llm.WithTuning(ctx, llm.Tuning{Fast: true, MaxEffort: llm.EffortLow})
	log := s.Log.With("job_id", job.ID, "user_id", uid)
	var p profile.Profile
	if err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error { var err error; p, err = profile.Load(ctx, tx, uid); return err }); err != nil {
		return nil, err
	}
	stage := func(name string, pct int) { rep.Progress(ctx, jobs.Progress{Stage: name, Percent: pct}) }
	result := map[string]any{"analysis_id": nil, "plan_id": nil}
	var failed []string

	stage("analyzing_face", 5)
	if ids := p.BaselinePhotos.IDs(); len(ids) > 0 {
		aid, err := s.Analysis.CreateInline(ctx, uid, ids)
		if err == nil {
			result["analysis_id"] = aid
			res, err := s.Analysis.Run(ctx, uid, job.Locale, aid, quietReporter{})
			if err != nil {
				log.Warn("baseline face analysis failed", "err", err)
				failed = append(failed, "analysis")
			} else if res.Status == "rejected" {
				result["analysis_status"] = "rejected"
				result["analysis_reason"] = res.Reason
			}
		} else {
			return nil, err
		}
	}

	stage("computing_targets", 30)
	if err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error { _, err := s.Nutrition.RecomputeTx(ctx, tx, uid, ""); return err }); err != nil {
		log.Warn("baseline targets failed", "err", err)
		failed = append(failed, "targets")
	}

	// The remaining steps only depend on the analysis and the targets, so they run concurrently: plan, then the
	// workout program (its sessions are synced into the plan, so it needs the plan first); hair; skincare.
	stage("building_plan", 45)
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		planErr error
		done    int
	)
	steps := 2
	if p.Hair.Texture != "" {
		steps++
	}
	wantWorkout := p.HasFocus("body") || p.Fitness.Level != ""
	if wantWorkout {
		steps++
	}
	// The progress screen names a step that is still running (stage keys match the onboarding i18n keys).
	pending := []string{"building_plan", "skincare"}
	if p.Hair.Texture != "" {
		pending = append(pending, "hair")
	}
	if wantWorkout {
		pending = append(pending, "workout")
	}
	finish := func(name string, err error) {
		mu.Lock()
		defer mu.Unlock()
		done++
		key := name
		if name == "plan" {
			key = "building_plan"
		}
		for i, k := range pending {
			if k == key {
				pending = append(pending[:i], pending[i+1:]...)
				break
			}
		}
		if err != nil && name != "plan" { // a plan failure fails the whole job below
			log.Warn("baseline step failed", "step", name, "err", err)
			failed = append(failed, name)
		}
		if len(pending) > 0 {
			stage(pending[0], 45+50*done/steps)
		}
	}
	run := func(fn func()) {
		wg.Add(1)
		go func() { defer wg.Done(); fn() }()
	}
	run(func() {
		// The plan is the most constrained output (4-14 tasks with strict schedules): at low effort it failed
		// validation and fell back to the default plan, so it keeps fast output but its normal effort.
		planCtx := llm.WithTuning(ctx, llm.Tuning{Fast: true})
		planID, err := s.Plan.Generate(planCtx, uid, job.Locale)
		mu.Lock()
		if err != nil {
			planErr = err
		} else {
			result["plan_id"] = planID
		}
		mu.Unlock()
		finish("plan", err)
		if err != nil || !wantWorkout {
			return
		}
		sub := job
		sub.Payload = json.RawMessage(`{}`)
		_, err = s.Workout.GenerateProgram(ctx, sub, quietReporter{})
		finish("workout", err)
	})
	if p.Hair.Texture != "" {
		run(func() {
			_, err := s.Hair.Recommend(ctx, job, quietReporter{})
			finish("hair", err)
		})
	}
	run(func() {
		_, err := s.Skincare.GenerateRoutine(ctx, job, quietReporter{})
		finish("skincare", err)
	})
	wg.Wait()
	if planErr != nil {
		return nil, fmt.Errorf("baseline plan: %w", planErr)
	}

	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE profiles SET onboarding_completed_at = coalesce(onboarding_completed_at, now()), updated_at = now()`)
		return err
	})
	if err != nil {
		return nil, err
	}
	stage("done", 100)
	if p.OnboardingCompletedAt == nil {
		metrics.OnboardingCompleted.Inc()
		s.Tracker.Track(ctx, &uid, analytics.EventOnboardingCompleted, map[string]any{"count": len(failed)})
	}
	s.Tracker.Track(ctx, &uid, analytics.EventBaselineReady, map[string]any{"status": map[bool]string{true: "partial", false: "complete"}[len(failed) > 0]})
	if failed == nil {
		failed = []string{}
	}
	result["failed_steps"] = failed
	return result, nil
}

type profileIn struct{}

// Tools returns get_profile.
func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "get_profile", Label: "Reading your profile", Kind: agent.KindRead,
			Description: "Get the user's profile: age, sex, height, weight, activity, goals, focus areas, skin type and concerns, hair, training setup (level, days, equipment, injuries, PAR-Q), diet and lifestyle."},
			func(ctx context.Context, env agent.ToolEnv, _ profileIn) (agent.ToolResult, error) {
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					p, err := profile.Load(ctx, tx, env.UserID)
					if err != nil {
						return err
					}
					out = map[string]any{"age": p.Age(s.now()), "profile": p, "parq_flagged": p.Fitness.Parq.Flagged(), "summary": p.Summary(s.now())}
					return nil
				})
				return agent.ToolResult{Content: out}, err
			}),
	}
}
