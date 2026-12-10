package plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/pipelines"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
)

const JobPlan = "plan"

var (
	Modules = []string{"skin", "hair", "nutrition", "workout", "face", "lifestyle", "grooming"}
	Slots   = []string{"am", "pm", "anytime"}
)

type Service struct {
	DB      *db.DB
	LLM     llm.Client
	Jobs    *jobs.Queue
	Tracker analytics.Tracker
	Log     *slog.Logger
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

type Task struct {
	ID          uuid.UUID `json:"id"`
	Module      string    `json:"module"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Slot        string    `json:"slot"`
	XP          int       `json:"xp"`
	Schedule    Schedule  `json:"schedule"`
	active      bool
	planID      uuid.UUID
}

type Summary struct {
	Headline string   `json:"headline"`
	Focus    []string `json:"focus"`
	Notes    string   `json:"notes"`
}

type Plan struct {
	ID       uuid.UUID `json:"id"`
	StartsOn kit.Date  `json:"starts_on"`
	EndsOn   *kit.Date `json:"ends_on"`
	Summary  Summary   `json:"summary"`
	Tasks    []Task    `json:"tasks"`
}

// TaskSpec is a task to create (from the model, the fallback plan or a plan_change action).
type TaskSpec struct {
	Module      string   `json:"module" jsonschema:"enum=skin,enum=hair,enum=nutrition,enum=workout,enum=face,enum=lifestyle,enum=grooming"`
	Title       string   `json:"title" jsonschema:"description=Short imperative title in the output language"`
	Description string   `json:"description" jsonschema:"description=One or two sentences: how and why"`
	Slot        string   `json:"slot" jsonschema:"enum=am,enum=pm,enum=anytime"`
	Schedule    Schedule `json:"schedule"`
	XP          int      `json:"xp" jsonschema:"description=5-50\\, higher for harder tasks"`
}

// ValidateTask checks one task spec.
func ValidateTask(t TaskSpec) error {
	switch {
	case !kit.OneOf(t.Module, Modules...):
		return fmt.Errorf("invalid module %q", t.Module)
	case !kit.OneOf(t.Slot, Slots...):
		return fmt.Errorf("task %q: invalid slot", t.Title)
	case strings.TrimSpace(t.Title) == "" || len([]rune(t.Title)) > 80:
		return fmt.Errorf("task title must be 1-80 characters")
	case len([]rune(t.Description)) > 400:
		return fmt.Errorf("task %q: description too long", t.Title)
	case !t.Schedule.Valid():
		return fmt.Errorf("task %q: schedule must be daily or weekly with ISO days 1-7", t.Title)
	case t.XP < 5 || t.XP > 50:
		return fmt.Errorf("task %q: xp must be 5-50", t.Title)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Reads
// ---------------------------------------------------------------------------

func loadTasks(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Task, error) {
	rows, err := tx.Query(ctx, `SELECT id, plan_id, module, title, description, slot, xp, schedule, active FROM plan_tasks WHERE `+where+` ORDER BY sort, created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		var t Task
		var sched []byte
		if err := rows.Scan(&t.ID, &t.planID, &t.Module, &t.Title, &t.Description, &t.Slot, &t.XP, &sched, &t.active); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(sched, &t.Schedule)
		if t.Schedule.Type == "" {
			t.Schedule.Type = "daily"
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ActivePlanTx loads the active plan with its active tasks (ErrNoRows when none).
func ActivePlanTx(ctx context.Context, tx pgx.Tx) (Plan, error) {
	var p Plan
	var starts time.Time
	var ends *time.Time
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT id, starts_on, ends_on, summary FROM plans WHERE status = 'active'`).Scan(&p.ID, &starts, &ends, &raw); err != nil {
		return p, err
	}
	p.StartsOn = kit.Date(starts)
	if ends != nil {
		e := kit.Date(*ends)
		p.EndsOn = &e
	}
	_ = json.Unmarshal(raw, &p.Summary)
	if p.Summary.Focus == nil {
		p.Summary.Focus = []string{}
	}
	var err error
	p.Tasks, err = loadTasks(ctx, tx, "plan_id = $1 AND active", p.ID)
	return p, err
}

type planSpan struct {
	id     uuid.UUID
	starts time.Time
}

// plansInEffect lists plans ordered so the one in effect on a date is the last with starts <= date.
func plansInEffect(ctx context.Context, tx pgx.Tx) ([]planSpan, error) {
	rows, err := tx.Query(ctx, `SELECT id, starts_on FROM plans ORDER BY starts_on, created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []planSpan
	for rows.Next() {
		var p planSpan
		if err := rows.Scan(&p.id, &p.starts); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func planFor(spans []planSpan, date time.Time) (uuid.UUID, bool) {
	var id uuid.UUID
	ok := false
	for _, p := range spans {
		if !p.starts.After(date) {
			id, ok = p.id, true
		}
	}
	return id, ok
}

// DayStatsTx computes scheduled/completed counts for [from, to].
func DayStatsTx(ctx context.Context, tx pgx.Tx, from, to time.Time) ([]DayStat, error) {
	spans, err := plansInEffect(ctx, tx)
	if err != nil {
		return nil, err
	}
	tasks, err := loadTasks(ctx, tx, "true")
	if err != nil {
		return nil, err
	}
	byPlan := map[uuid.UUID][]Task{}
	for _, t := range tasks {
		byPlan[t.planID] = append(byPlan[t.planID], t)
	}
	done := map[string]map[uuid.UUID]bool{}
	rows, err := tx.Query(ctx, `SELECT task_id, completed_on FROM task_completions WHERE completed_on BETWEEN $1 AND $2`, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id uuid.UUID
		var on time.Time
		if err := rows.Scan(&id, &on); err != nil {
			rows.Close()
			return nil, err
		}
		k := on.Format(kit.DateLayout)
		if done[k] == nil {
			done[k] = map[uuid.UUID]bool{}
		}
		done[k][id] = true
	}
	rows.Close()
	var out []DayStat
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		st := DayStat{Date: d}
		k := d.Format(kit.DateLayout)
		if pid, ok := planFor(spans, d); ok {
			for _, t := range byPlan[pid] {
				isDone := done[k][t.ID]
				if (t.active || isDone) && t.Schedule.Due(d) {
					st.Total++
					if isDone {
						st.Completed++
					}
				}
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// TodayTask is a task with its completion flag.
type TodayTask struct {
	Task
	Completed bool `json:"completed"`
}

type TodayView struct {
	Date          kit.Date    `json:"date"`
	Tasks         []TodayTask `json:"tasks"`
	Streak        int         `json:"streak"`
	XP            int         `json:"xp"`
	Level         int         `json:"level"`
	LevelProgress float64     `json:"level_progress"`
}

// Progress is the response of task completion endpoints.
type Progress struct {
	XP            int     `json:"xp"`
	Level         int     `json:"level"`
	LevelProgress float64 `json:"level_progress"`
	Streak        int     `json:"streak"`
}

// StreakTx computes the streak ending at today.
func StreakTx(ctx context.Context, tx pgx.Tx, today time.Time) (int, error) {
	stats, err := DayStatsTx(ctx, tx, today.AddDate(0, 0, -365), today)
	if err != nil {
		return 0, err
	}
	return Streak(stats), nil
}

func progressTx(ctx context.Context, tx pgx.Tx, today time.Time) (Progress, error) {
	var p Progress
	if err := tx.QueryRow(ctx, `SELECT xp FROM profiles`).Scan(&p.XP); err != nil {
		return p, err
	}
	p.Level, p.LevelProgress = Level(p.XP)
	var err error
	p.Streak, err = StreakTx(ctx, tx, today)
	return p, err
}

// TodayTx returns the tasks due on date with completion flags, streak and level.
func TodayTx(ctx context.Context, tx pgx.Tx, date, today time.Time) (TodayView, error) {
	v := TodayView{Date: kit.Date(date), Tasks: []TodayTask{}}
	spans, err := plansInEffect(ctx, tx)
	if err != nil {
		return v, err
	}
	if pid, ok := planFor(spans, date); ok {
		tasks, err := loadTasks(ctx, tx, "plan_id = $1", pid)
		if err != nil {
			return v, err
		}
		done := map[uuid.UUID]bool{}
		rows, err := tx.Query(ctx, `SELECT task_id FROM task_completions WHERE completed_on = $1`, date)
		if err != nil {
			return v, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return v, err
		}
		for _, id := range ids {
			done[id] = true
		}
		for _, t := range tasks {
			if (t.active || done[t.ID]) && t.Schedule.Due(date) {
				v.Tasks = append(v.Tasks, TodayTask{Task: t, Completed: done[t.ID]})
			}
		}
		slotOrder := map[string]int{"am": 0, "anytime": 1, "pm": 2}
		sort.SliceStable(v.Tasks, func(i, j int) bool { return slotOrder[v.Tasks[i].Slot] < slotOrder[v.Tasks[j].Slot] })
	}
	p, err := progressTx(ctx, tx, today)
	if err != nil {
		return v, err
	}
	v.Streak, v.XP, v.Level, v.LevelProgress = p.Streak, p.XP, p.Level, p.LevelProgress
	return v, nil
}

// ErrDateOutOfRange is returned when completing a task too far in the past or in the future.
var ErrDateOutOfRange = errors.New("date must be within the last 7 days")

// SetCompletedTx completes or un-completes a task on a date and adjusts XP.
func (s *Service) SetCompletedTx(ctx context.Context, tx pgx.Tx, uid, taskID uuid.UUID, date, today time.Time, done bool) (Progress, string, error) {
	if date.After(today) || date.Before(today.AddDate(0, 0, -7)) {
		return Progress{}, "", kit.Errs{"date": ErrDateOutOfRange.Error()}.Err()
	}
	var xp int
	var module string
	if err := tx.QueryRow(ctx, `SELECT xp, module FROM plan_tasks WHERE id = $1`, taskID).Scan(&xp, &module); err != nil {
		return Progress{}, "", kit.NotFound(err)
	}
	changed := false
	if done {
		tag, err := tx.Exec(ctx, `INSERT INTO task_completions (task_id, user_id, completed_on) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, taskID, uid, date)
		if err != nil {
			return Progress{}, "", err
		}
		changed = tag.RowsAffected() > 0
		if changed {
			_, err = tx.Exec(ctx, `UPDATE profiles SET xp = xp + $1, updated_at = now()`, xp)
		}
		if err != nil {
			return Progress{}, "", err
		}
	} else {
		tag, err := tx.Exec(ctx, `DELETE FROM task_completions WHERE task_id = $1 AND completed_on = $2`, taskID, date)
		if err != nil {
			return Progress{}, "", err
		}
		if tag.RowsAffected() > 0 {
			if _, err := tx.Exec(ctx, `UPDATE profiles SET xp = greatest(0, xp - $1), updated_at = now()`, xp); err != nil {
				return Progress{}, "", err
			}
		}
	}
	p, err := progressTx(ctx, tx, today)
	if changed {
		metrics.TasksCompleted.WithLabelValues(module).Inc()
		return p, module, err
	}
	return p, "", err
}

// ---------------------------------------------------------------------------
// Writes
// ---------------------------------------------------------------------------

func insertTaskTx(ctx context.Context, tx pgx.Tx, uid, planID uuid.UUID, t TaskSpec, sort int, sourceRef any) (uuid.UUID, error) {
	var id uuid.UUID
	var ref []byte
	if sourceRef != nil {
		ref = kit.JSONB(sourceRef)
	}
	err := tx.QueryRow(ctx, `INSERT INTO plan_tasks (plan_id, user_id, module, title, description, slot, schedule, xp, sort, source_ref)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		planID, uid, t.Module, strings.TrimSpace(t.Title), strings.TrimSpace(t.Description), t.Slot, kit.JSONB(t.Schedule), t.XP, sort, ref).Scan(&id)
	return id, err
}

// SavePlanTx archives the current plan and stores a new one starting on startsOn (28 days).
func SavePlanTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, startsOn time.Time, sum Summary, tasks []TaskSpec, promptVersion string) (uuid.UUID, error) {
	if _, err := tx.Exec(ctx, `UPDATE plans SET status = 'archived' WHERE status = 'active'`); err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO plans (user_id, summary, starts_on, ends_on, prompt_version) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		uid, kit.JSONB(sum), startsOn, startsOn.AddDate(0, 0, 27), nullable(promptVersion)).Scan(&id); err != nil {
		return uuid.Nil, err
	}
	for i, t := range tasks {
		if _, err := insertTaskTx(ctx, tx, uid, id, t, i, nil); err != nil {
			return uuid.Nil, err
		}
	}
	return id, SyncWorkoutTasksTx(ctx, tx, uid)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// SyncWorkoutTasksTx mirrors the active workout program days into the active plan as weekly workout tasks.
func SyncWorkoutTasksTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error {
	var planID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM plans WHERE status = 'active'`).Scan(&planID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	rows, err := tx.Query(ctx, `SELECT d.id, d.name, d.weekday, d.day_index FROM workout_program_days d
		JOIN workout_programs p ON p.id = d.program_id WHERE p.status = 'active' ORDER BY d.day_index`)
	if err != nil {
		return err
	}
	type day struct {
		id      uuid.UUID
		name    string
		weekday *int
		idx     int
	}
	var days []day
	for rows.Next() {
		var d day
		if err := rows.Scan(&d.id, &d.name, &d.weekday, &d.idx); err != nil {
			rows.Close()
			return err
		}
		days = append(days, d)
	}
	rows.Close()
	existing, err := loadTasksWithRef(ctx, tx, planID)
	if err != nil {
		return err
	}
	defaults := DefaultWeekdays(len(days))
	want := map[uuid.UUID]TaskSpec{}
	for i, d := range days {
		wd := defaults[i]
		if d.weekday != nil {
			wd = *d.weekday
		}
		want[d.id] = TaskSpec{Module: "workout", Title: "Workout: " + kit.Truncate(d.name, 60), Description: "Open Train to start this session.",
			Slot: "anytime", Schedule: Schedule{Type: "weekly", Days: []int{wd}}, XP: 30}
	}
	for dayID, t := range existing {
		w, ok := want[dayID]
		if ok && w.Title == t.Title && len(t.Schedule.Days) == 1 && t.Schedule.Days[0] == w.Schedule.Days[0] {
			delete(want, dayID)
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE plan_tasks SET active = false WHERE id = $1`, t.ID); err != nil {
			return err
		}
	}
	i := 100
	for _, d := range days {
		if t, ok := want[d.id]; ok {
			if _, err := insertTaskTx(ctx, tx, uid, planID, t, i, map[string]any{"type": "workout_day", "day_id": d.id}); err != nil {
				return err
			}
			i++
		}
	}
	return nil
}

func loadTasksWithRef(ctx context.Context, tx pgx.Tx, planID uuid.UUID) (map[uuid.UUID]Task, error) {
	rows, err := tx.Query(ctx, `SELECT (source_ref->>'day_id')::uuid, id, title, schedule FROM plan_tasks
		WHERE plan_id = $1 AND active AND source_ref->>'type' = 'workout_day'`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]Task{}
	for rows.Next() {
		var dayID uuid.UUID
		var t Task
		var raw []byte
		if err := rows.Scan(&dayID, &t.ID, &t.Title, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &t.Schedule)
		out[dayID] = t
	}
	return out, rows.Err()
}

// DefaultWeekdays spreads n training days across the week (Mon/Wed/Fri style).
func DefaultWeekdays(n int) []int {
	table := map[int][]int{1: {1}, 2: {1, 4}, 3: {1, 3, 5}, 4: {1, 2, 4, 5}, 5: {1, 2, 3, 5, 6}, 6: {1, 2, 3, 4, 5, 6}, 7: {1, 2, 3, 4, 5, 6, 7}}
	if d, ok := table[n]; ok {
		return d
	}
	out := make([]int, n)
	for i := range out {
		out[i] = i%7 + 1
	}
	return out
}

// ---------------------------------------------------------------------------
// Generation
// ---------------------------------------------------------------------------

type genPlan struct {
	Summary Summary    `json:"summary"`
	Tasks   []TaskSpec `json:"tasks"`
}

// NormalizePlan fixes recoverable schedule slips in place and drops the tasks whose schedule cannot be recovered,
// so one malformed task does not throw away an otherwise valid personal plan. ValidatePlan still enforces 4-14 tasks.
func NormalizePlan(g *genPlan) {
	kept := g.Tasks[:0]
	for _, t := range g.Tasks {
		sch, ok := t.Schedule.Normalized()
		if !ok {
			continue
		}
		t.Schedule = sch
		kept = append(kept, t)
	}
	g.Tasks = kept
}

// ValidatePlan checks the generated plan: 4-14 tasks, valid specs, daily load within the user's minutes budget.
func ValidatePlan(g *genPlan, dailyMinutes int) error {
	if strings.TrimSpace(g.Summary.Headline) == "" {
		return errors.New("summary.headline is required")
	}
	if len(g.Tasks) < 4 || len(g.Tasks) > 14 {
		return fmt.Errorf("return 4-14 tasks, got %d", len(g.Tasks))
	}
	daily := 0
	titles := map[string]bool{}
	for _, t := range g.Tasks {
		if err := ValidateTask(t); err != nil {
			return err
		}
		if t.Module == "workout" {
			return errors.New("do not add workout session tasks; they are added from the workout program automatically")
		}
		k := kit.NormalizeText(t.Title)
		if titles[k] {
			return fmt.Errorf("duplicate task %q", t.Title)
		}
		titles[k] = true
		if t.Schedule.Type == "daily" {
			daily++
		}
	}
	maxDaily := 6
	if dailyMinutes >= 45 {
		maxDaily = 9
	} else if dailyMinutes > 0 && dailyMinutes <= 10 {
		maxDaily = 4
	}
	if daily > maxDaily {
		return fmt.Errorf("too many daily tasks (%d) for %d minutes a day; max %d", daily, dailyMinutes, maxDaily)
	}
	if w, bad := kit.ContainsBannedJSON(g); bad {
		return fmt.Errorf("remove unsafe content: %s", w)
	}
	return nil
}

// FallbackPlan is a deterministic starter plan used when the model is unavailable.
func FallbackPlan(p profile.Profile) (Summary, []TaskSpec) {
	daily := Schedule{Type: "daily"}
	tasks := []TaskSpec{
		{Module: "skin", Title: "Morning skincare + sunscreen", Description: "Cleanse, moisturize and apply SPF 30+.", Slot: "am", Schedule: daily, XP: 10},
		{Module: "skin", Title: "Evening skincare", Description: "Cleanse and moisturize before bed.", Slot: "pm", Schedule: daily, XP: 10},
		{Module: "lifestyle", Title: "Drink 2+ liters of water", Description: "Spread it through the day.", Slot: "anytime", Schedule: daily, XP: 5},
		{Module: "lifestyle", Title: "Sleep 7-9 hours", Description: "Keep a consistent bedtime.", Slot: "pm", Schedule: daily, XP: 10},
		{Module: "nutrition", Title: "Hit your protein target", Description: "Log your meals and reach your daily protein.", Slot: "anytime", Schedule: daily, XP: 15},
		{Module: "grooming", Title: "Groom brows and facial hair", Description: "Tidy stray hairs and keep lines clean.", Slot: "anytime", Schedule: Schedule{Type: "weekly", Days: []int{3, 7}}, XP: 10},
	}
	if p.HasFocus("hair") {
		tasks = append(tasks, TaskSpec{Module: "hair", Title: "Style your hair", Description: "Use a light product suited to your texture.", Slot: "am", Schedule: daily, XP: 5})
	}
	return Summary{Headline: "Your starter plan", Focus: p.FocusAreas, Notes: "Basics first: consistency beats intensity."}, tasks
}

// GenerateTx builds a plan with the model (falling back to the deterministic plan) and stores it.
func (s *Service) Generate(ctx context.Context, uid uuid.UUID, locale string) (uuid.UUID, error) {
	var (
		p       profile.Profile
		targets *nutrition.Targets
		report  []byte
		routine []string
		program []string
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if p, err = profile.Load(ctx, tx, uid); err != nil {
			return err
		}
		if targets, err = nutrition.LatestTargets(ctx, tx); err != nil {
			return err
		}
		_ = tx.QueryRow(ctx, `SELECT jsonb_build_object('scores', scores, 'improvements', result->'improvements', 'quick_wins', result->'quick_wins', 'face_shape', result->'face_shape')
			FROM analyses WHERE kind = 'face' AND status = 'succeeded' ORDER BY created_at DESC LIMIT 1`).Scan(&report)
		rows, err := tx.Query(ctx, `SELECT slot || ': ' || coalesce(string_agg(x->>'name', ' > ' ORDER BY (x->>'order')::int), '') FROM skincare_routines, jsonb_array_elements(steps) x GROUP BY slot`)
		if err == nil {
			routine, _ = pgx.CollectRows(rows, pgx.RowTo[string])
		}
		rows, err = tx.Query(ctx, `SELECT d.name FROM workout_program_days d JOIN workout_programs w ON w.id = d.program_id WHERE w.status = 'active' ORDER BY d.day_index`)
		if err == nil {
			program, _ = pgx.CollectRows(rows, pgx.RowTo[string])
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	targetText := "not computed"
	if targets != nil {
		targetText = fmt.Sprintf("%d kcal, protein %d g, carbs %d g, fat %d g, fiber %d g (goal %s)", targets.Calories, targets.ProteinG, targets.CarbsG, targets.FatG, targets.FiberG, targets.Goal)
	}
	if len(report) == 0 {
		report = []byte("none yet")
	}
	var out genPlan
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "plan_builder", Prompt: "plan_builder", Locale: locale,
		Data: map[string]any{"Profile": p.Summary(s.now()), "Minutes": p.DailyMinutes, "Targets": targetText},
		User: llm.UserText(fmt.Sprintf("Latest face analysis: %s\nSkincare routine: %s\nWorkout program days: %s\n\nBuild the 4-week plan.",
			report, orNone(strings.Join(routine, "; ")), orNone(strings.Join(program, ", ")))),
		MaxTokens: 6000, Effort: llm.EffortMedium,
	}, &out, func(g *genPlan) error { NormalizePlan(g); return ValidatePlan(g, p.DailyMinutes) })
	version := res.PromptVersion
	if err != nil {
		if errors.Is(err, llm.ErrQuotaExceeded) {
			return uuid.Nil, err
		}
		s.Log.Warn("plan generation failed; using fallback plan", "user_id", uid, "err", err)
		out.Summary, out.Tasks = FallbackPlan(p)
		version = "fallback"
	}
	if out.Summary.Focus == nil {
		out.Summary.Focus = []string{}
	}
	var id uuid.UUID
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		id, err = SavePlanTx(ctx, tx, uid, p.Today(s.now()), out.Summary, out.Tasks, version)
		return err
	})
	if err == nil {
		s.Tracker.Track(ctx, &uid, analytics.EventPlanGenerated, map[string]any{"count": len(out.Tasks), "source": version})
	}
	return id, err
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// RunJob is the plan job handler.
func (s *Service) RunJob(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	rep.Progress(ctx, jobs.Progress{Stage: "building_plan", Percent: 20})
	id, err := s.Generate(ctx, job.UserID, job.Locale)
	if err != nil {
		return nil, err
	}
	return map[string]any{"plan_id": id}, nil
}
