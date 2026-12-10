// Package app wires the domain modules (handlers, agent tools, action/undo executors, job handlers and agent
// profiles) for cmd/api.
package app

import (
	"context"
	"log/slog"
	"os"
	"reflect"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"looksmax/internal/account"
	"looksmax/internal/agent"
	"looksmax/internal/ai/vision"
	"looksmax/internal/analysis"
	"looksmax/internal/analytics"
	"looksmax/internal/coach"
	"looksmax/internal/config"
	"looksmax/internal/dashboard"
	"looksmax/internal/db"
	"looksmax/internal/foodlens"
	"looksmax/internal/hair"
	"looksmax/internal/imagegen"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/media"
	"looksmax/internal/memory"
	"looksmax/internal/notes"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding"
	"looksmax/internal/plan"
	"looksmax/internal/progress"
	"looksmax/internal/search"
	"looksmax/internal/skincare"
	"looksmax/internal/storage"
	"looksmax/internal/vectorsearch"
	"looksmax/internal/workout"
)

// Deps are the shared dependencies of every module.
type Deps struct {
	Cfg      config.Config
	DB       *db.DB
	Store    storage.Store
	LLM      llm.Client
	Embedder llm.Embedder // may be nil: search falls back to full-text + trigram
	Tracker  analytics.Tracker
	Registry *agent.Registry
	Runner   agent.Runner // set by the integrator after agent.NewRunner
	// ImageEditor edits images (hairstyle try-on); nil = built from Cfg.ImageGen (placeholder without an API key).
	ImageEditor imagegen.Editor
	Logger      *slog.Logger

	once sync.Once
	svc  *Services
}

// Services are the constructed module services (exposed for tests and the integrator).
type Services struct {
	Jobs       *jobs.Queue
	Search     *vectorsearch.Searcher
	Media      *media.Service
	Nutrition  *nutrition.Service
	FoodLens   *foodlens.Service
	Skincare   *skincare.Service
	Hair       *hair.Service
	Workout    *workout.Service
	Analysis   *analysis.Service
	Plan       *plan.Service
	Dashboard  *dashboard.Service
	Memory     *memory.Service
	Notes      *notes.Service
	Search2    *search.Service
	Progress   *progress.Service
	Onboarding *onboarding.Service
	Coach      *coach.Service
	Account    *account.Service
}

// Services builds (once) and returns the module services.
func (d *Deps) Services() *Services {
	d.once.Do(func() {
		if d.Logger == nil {
			d.Logger = slog.Default()
		}
		if d.Tracker == nil {
			d.Tracker = analytics.Noop{}
		}
		log := d.Logger
		var emb llm.Embedder
		if d.Embedder != nil && !isNilInterface(d.Embedder) {
			emb = d.Embedder
		}
		s := &Services{}
		s.Jobs = jobs.New(d.DB, log.With("module", "jobs"))
		s.Search = vectorsearch.New(emb, log.With("module", "vectorsearch"))
		s.Media = media.New(d.DB, d.Store, vision.TierByName(os.Getenv("VISION_IMAGE_TIER")))
		s.Nutrition = &nutrition.Service{Cfg: d.Cfg, DB: d.DB, LLM: d.LLM, Search: s.Search, Media: s.Media, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "nutrition")}
		s.FoodLens = &foodlens.Service{Cfg: d.Cfg, DB: d.DB, LLM: d.LLM, Search: s.Search, Media: s.Media, Nutrition: s.Nutrition, Tracker: d.Tracker, Log: log.With("module", "foodlens")}
		s.Skincare = &skincare.Service{Cfg: d.Cfg, DB: d.DB, LLM: d.LLM, Search: s.Search, Media: s.Media, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "skincare")}
		if d.ImageEditor == nil {
			d.ImageEditor = imagegen.New(d.Cfg.ImageGen)
		}
		s.Hair = &hair.Service{DB: d.DB, LLM: d.LLM, Search: s.Search, Jobs: s.Jobs, Media: s.Media, Images: d.ImageEditor, Log: log.With("module", "hair")}
		s.Workout = &workout.Service{DB: d.DB, LLM: d.LLM, Search: s.Search, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "workout"),
			OnProgramChanged: plan.SyncWorkoutTasksTx}
		s.Analysis = &analysis.Service{Cfg: d.Cfg, DB: d.DB, LLM: d.LLM, Search: s.Search, Media: s.Media, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "analysis")}
		s.Plan = &plan.Service{DB: d.DB, LLM: d.LLM, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "plan")}
		s.Dashboard = &dashboard.Service{DB: d.DB}
		s.Memory = &memory.Service{DB: d.DB, LLM: d.LLM, Search: s.Search, Log: log.With("module", "memory")}
		s.Notes = &notes.Service{DB: d.DB, Search: s.Search, Log: log.With("module", "notes")}
		s.Search2 = &search.Service{DB: d.DB, Search: s.Search, Tracker: d.Tracker}
		s.Progress = &progress.Service{DB: d.DB, Media: s.Media, Analysis: s.Analysis}
		s.Onboarding = &onboarding.Service{DB: d.DB, Jobs: s.Jobs, Tracker: d.Tracker, Log: log.With("module", "onboarding"), Analysis: s.Analysis,
			Nutrition: s.Nutrition, Plan: s.Plan, Hair: s.Hair, Skincare: s.Skincare, Workout: s.Workout}
		s.Coach = &coach.Service{DB: d.DB, LLM: d.LLM, Media: s.Media, Registry: d.Registry, Runner: func() agent.Runner { return d.Runner },
			Tracker: d.Tracker, Log: log.With("module", "coach")}
		s.Account = &account.Service{DB: d.DB, Store: d.Store, Log: log.With("module", "account")}
		d.svc = s
	})
	return d.svc
}

// isNilInterface catches typed nil pointers stored in the interface.
func isNilInterface(e llm.Embedder) bool {
	if e == nil {
		return true
	}
	v := reflect.ValueOf(e)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// RegisterTools registers every agent tool plus action and undo executors.
func RegisterTools(reg *agent.Registry, d *Deps) {
	if d.Registry == nil {
		d.Registry = reg
	}
	s := d.Services()
	s.Coach.Registry = reg
	reg.Register(s.Onboarding.Tools()...) // get_profile
	s.Plan.Register(reg)                  // get_active_plan, get_today_tasks, propose_plan_change + plan_change
	reg.Register(s.Analysis.Tools()...)   // get_latest_analysis
	reg.Register(s.Progress.Tools()...)   // get_recent_logs
	reg.Register(s.Search2.Tools()...)    // search_my_history
	s.Memory.Register(reg)                // recall_memories, save_memory, forget_memory + memory undo
	s.Nutrition.Register(reg)             // search_foods, compute_nutrition_targets, prepare_food_log + food_log undo (older chats)
	reg.Register(s.FoodLens.Tools()...)   // analyze_food_photo
	reg.Register(s.Hair.Tools()...)       // search_hairstyles
	s.Skincare.Register(reg)              // search_products, find_product_dupes, check_ingredient_conflicts, propose_routine_change + routine_change
	s.Workout.Register(reg)               // search_exercises, find_exercise_alternatives, get_workout_history, suggest_next_loads, log_workout_set, propose_workout_change + workout_set undo, workout_change
}

// CoachTools are the tools available to the coach profile.
var CoachTools = []string{
	"get_profile", "get_active_plan", "get_today_tasks", "get_latest_analysis", "get_recent_logs", "search_my_history",
	"recall_memories", "save_memory", "forget_memory",
	"search_foods", "search_hairstyles", "search_products", "find_product_dupes", "search_exercises", "find_exercise_alternatives",
	"get_workout_program", "get_workout_history", "suggest_next_loads", "log_workout_set", "propose_workout_change",
	"compute_nutrition_targets", "check_ingredient_conflicts", "analyze_food_photo", "prepare_food_log",
	"propose_plan_change", "propose_routine_change",
}

// Profiles returns the agent profiles. The domain pipelines (plan, meal plan, workout, analysis review, food
// parsing) run as structured calls; the non-coach profiles expose the same work as tool-using agents
// (e.g. for cmd/eval) with their own "<name>_agent" prompts.
func Profiles() map[string]agent.Profile {
	return map[string]agent.Profile{
		"coach": {Name: "coach", Prompt: "coach", Task: "coach", Tools: CoachTools, Effort: llm.EffortMedium, MaxSteps: 8, MaxTokens: 4096, RiskCheck: true,
			// Anthropic server-side web search for fresh/external info (ignored by OpenAI-compatible providers).
			ServerTools: []llm.ServerTool{{Type: llm.ServerToolWebSearch, MaxUses: 5,
				UserLocation: &llm.Location{Country: "ID", Timezone: "Asia/Jakarta"}}}},
		"plan_builder": {Name: "plan_builder", Prompt: "plan_builder_agent", Task: "plan_builder", Effort: llm.EffortMedium, MaxSteps: 6, MaxTokens: 6000,
			Tools: []string{"get_profile", "get_latest_analysis", "compute_nutrition_targets", "get_active_plan", "get_recent_logs", "recall_memories"}},
		"workout_builder": {Name: "workout_builder", Prompt: "workout_builder_agent", Task: "workout_builder", Effort: llm.EffortMedium, MaxSteps: 6, MaxTokens: 6000,
			Tools: []string{"get_profile", "search_exercises", "find_exercise_alternatives", "get_workout_history", "suggest_next_loads"}},
		"meal_planner": {Name: "meal_planner", Prompt: "meal_planner_agent", Task: "meal_planner", Effort: llm.EffortMedium, MaxSteps: 6, MaxTokens: 8000,
			Tools: []string{"get_profile", "search_foods", "compute_nutrition_targets", "recall_memories"}},
		"analysis_reviewer": {Name: "analysis_reviewer", Prompt: "analysis_reviewer_agent", Task: "face_review", Effort: llm.EffortMedium, MaxSteps: 4, MaxTokens: 6000,
			Tools: []string{"search_hairstyles", "search_products", "check_ingredient_conflicts"}},
		"food_logger": {Name: "food_logger", Prompt: "food_logger_agent", Task: "food_parse_text", Effort: llm.EffortLow, MaxSteps: 5, MaxTokens: 2000,
			Tools: []string{"search_foods", "prepare_food_log", "analyze_food_photo", "compute_nutrition_targets"}},
	}
}

// Mount registers the authenticated domain routes (r is already behind RequireAuth under /api).
func Mount(r chi.Router, d *Deps) {
	s := d.Services()
	s.Account.Routes(r)
	s.Jobs.Routes(r)
	s.Media.Routes(r)
	s.Onboarding.Routes(r)
	s.Analysis.Routes(r)
	s.Plan.Routes(r)
	s.Dashboard.Routes(r)
	s.Skincare.Routes(r)
	s.Hair.Routes(r)
	s.Nutrition.Routes(r)
	s.FoodLens.Routes(r)
	s.Workout.Routes(r)
	s.Progress.Routes(r)
	s.Coach.Routes(r)
	s.Memory.Routes(r)
	s.Notes.Routes(r)
	s.Search2.Routes(r)
}

// Job kinds handled by the worker pool.
const (
	JobEmbedUser = "embed_user"
)

// RegisterJobs binds every job kind to its handler (StartWorkers calls it; exposed for tests).
func RegisterJobs(d *Deps) {
	s := d.Services()
	q := s.Jobs
	q.Register(onboarding.JobBaseline, s.Onboarding.Baseline)
	q.Register(analysis.JobFace, s.Analysis.RunJob)
	q.Register(plan.JobPlan, s.Plan.RunJob)
	q.Register(nutrition.JobMealPlan, s.Nutrition.GenerateMealPlan)
	q.Register(skincare.JobRoutine, s.Skincare.GenerateRoutine)
	q.Register(skincare.JobProductScan, s.Skincare.ScanProduct)
	q.Register(hair.JobRecommend, s.Hair.Recommend)
	q.Register(hair.JobPreview, s.Hair.GeneratePreview)
	q.Register(workout.JobProgram, s.Workout.GenerateProgram)
	q.Register(memory.JobExtract, s.Memory.Extract)
	q.Register(JobEmbedUser, func(ctx context.Context, job jobs.Job, _ jobs.Reporter) (any, error) {
		return nil, s.Search.BackfillUser(ctx, d.DB, job.UserID)
	})
}

var registerJobsOnce sync.Once

// StartWorkers registers job handlers and, when workers are enabled, starts the worker pool (cfg.WorkerCount),
// the stale-job requeuer, the queue-depth poller and the periodic embedding backfill. It returns immediately.
func StartWorkers(ctx context.Context, d *Deps) error {
	registerJobsOnce.Do(func() { RegisterJobs(d) })
	s := d.Services()
	if !d.Cfg.WorkerEnabled {
		d.Logger.Info("background workers disabled")
		return nil
	}
	go s.Jobs.Run(ctx, d.Cfg.WorkerCount)
	go s.Search.RunBackfill(ctx, d.DB, 10*time.Minute)
	d.Logger.Info("background workers started", "workers", d.Cfg.WorkerCount, "embeddings", s.Search.Enabled())
	return nil
}
