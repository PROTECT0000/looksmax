package workout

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
	"looksmax/internal/db"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

const JobProgram = "workout_program"

type Service struct {
	DB      *db.DB
	LLM     llm.Client
	Search  *vectorsearch.Searcher
	Jobs    *jobs.Queue
	Tracker analytics.Tracker
	Log     *slog.Logger
	// OnProgramChanged runs inside the user transaction after the active program changes
	// (the plan module uses it to sync workout tasks). Optional.
	OnProgramChanged func(ctx context.Context, tx pgx.Tx, uid uuid.UUID) error
}

type Exercise struct {
	ID                uuid.UUID `json:"id"`
	Slug              string    `json:"slug"`
	Name              string    `json:"name"`
	Description       string    `json:"description"`
	Category          string    `json:"category"`
	PrimaryMuscles    []string  `json:"primary_muscles"`
	SecondaryMuscles  []string  `json:"secondary_muscles"`
	Equipment         []string  `json:"equipment"`
	Level             string    `json:"level"`
	Cues              []string  `json:"cues"`
	Contraindications []string  `json:"contraindications"`
	MET               float64   `json:"-"`
	Tags              []string  `json:"-"`
}

type ExerciseRef struct {
	ID             uuid.UUID `json:"id"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	PrimaryMuscles []string  `json:"primary_muscles"`
	Equipment      []string  `json:"equipment"`
}

func (e Exercise) Ref() ExerciseRef {
	return ExerciseRef{ID: e.ID, Slug: e.Slug, Name: e.Name, PrimaryMuscles: e.PrimaryMuscles, Equipment: e.Equipment}
}

func (e Exercise) Info() ExerciseInfo {
	return ExerciseInfo{ID: e.ID, Name: e.Name, Category: e.Category, Level: e.Level, Primary: e.PrimaryMuscles, Secondary: e.SecondaryMuscles,
		Equipment: e.Equipment, Tags: e.Tags, Contraindications: e.Contraindications, MET: e.MET}
}

// Bodyweight reports whether the exercise needs no equipment.
func (e Exercise) Bodyweight() bool { return len(e.Equipment) == 0 }

const exerciseColumns = `id, slug, name, description, category, primary_muscles, secondary_muscles, equipment, level, cues, contraindications, met::float8, tags`

func scanExercise(r pgx.Row) (Exercise, error) {
	var e Exercise
	err := r.Scan(&e.ID, &e.Slug, &e.Name, &e.Description, &e.Category, &e.PrimaryMuscles, &e.SecondaryMuscles, &e.Equipment, &e.Level,
		&e.Cues, &e.Contraindications, &e.MET, &e.Tags)
	return e, err
}

func collectExercises(rows pgx.Rows, err error) ([]Exercise, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Exercise{}
	for rows.Next() {
		e, err := scanExercise(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ExercisesByID loads exercises keyed by id.
func ExercisesByID(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]Exercise, error) {
	es, err := collectExercises(tx.Query(ctx, `SELECT `+exerciseColumns+` FROM exercises WHERE id = ANY($1)`, ids))
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]Exercise{}
	for _, e := range es {
		out[e.ID] = e
	}
	return out, nil
}

// SearchExercises runs hybrid search; equipment limits results to exercises doable with that equipment.
func (s *Service) SearchExercises(ctx context.Context, tx pgx.Tx, q string, equipment []string, muscle, category string, limit int) ([]Exercise, error) {
	var f []vectorsearch.Filter
	if muscle != "" {
		f = append(f, vectorsearch.F("(@muscle = ANY(t.primary_muscles) OR @muscle = ANY(t.secondary_muscles))", pgx.NamedArgs{"muscle": muscle}))
	}
	if category != "" {
		f = append(f, vectorsearch.F("t.category = @category", pgx.NamedArgs{"category": category}))
	}
	if len(equipment) > 0 && !kit.Contains(equipment, "gym") {
		f = append(f, vectorsearch.F("t.equipment <@ @equipment::text[]", pgx.NamedArgs{"equipment": equipment}))
	}
	hits, err := s.Search.Search(ctx, tx, vectorsearch.Exercises, vectorsearch.Query{Text: q, Filters: f, Limit: limit})
	if err != nil {
		return nil, err
	}
	by, err := ExercisesByID(ctx, tx, vectorsearch.IDs(hits))
	if err != nil {
		return nil, err
	}
	out := []Exercise{}
	for _, h := range hits {
		if e, ok := by[h.ID]; ok {
			out = append(out, e)
		}
	}
	return out, nil
}

// Alternative is an exercise with similarity to the source.
type Alternative struct {
	Exercise
	Similarity float64 `json:"similarity"`
}

// MuscleSimilarity weighs primary-muscle overlap twice as much as secondary overlap (0..1).
func MuscleSimilarity(a, b Exercise) float64 {
	score, total := 0.0, 0.0
	for _, m := range a.PrimaryMuscles {
		total += 2
		if kit.Contains(b.PrimaryMuscles, m) {
			score += 2
		} else if kit.Contains(b.SecondaryMuscles, m) {
			score += 1
		}
	}
	for _, m := range a.SecondaryMuscles {
		total++
		if kit.Contains(b.PrimaryMuscles, m) || kit.Contains(b.SecondaryMuscles, m) {
			score++
		}
	}
	if total == 0 {
		return 0
	}
	if a.Category == b.Category {
		return score / total
	}
	return 0.7 * score / total
}

// Alternatives finds swaps that train the same muscles, respecting equipment and injuries.
func (s *Service) Alternatives(ctx context.Context, tx pgx.Tx, id uuid.UUID, equipment, injuries []string, limit int) ([]Alternative, error) {
	src, err := scanExercise(tx.QueryRow(ctx, `SELECT `+exerciseColumns+` FROM exercises WHERE id = $1`, id))
	if err != nil {
		return nil, kit.NotFound(err)
	}
	codes := ContraindicationCodes(injuries, false, false)
	all, err := collectExercises(tx.Query(ctx, `SELECT `+exerciseColumns+` FROM exercises WHERE id <> $1`, id))
	if err != nil {
		return nil, err
	}
	vec := map[uuid.UUID]float64{}
	if s.Search.Enabled() {
		hits, err := s.Search.Similar(ctx, tx, vectorsearch.Exercises, id, nil, 40)
		if err != nil {
			return nil, err
		}
		for _, h := range hits {
			vec[h.ID] = *h.VectorSim
		}
	}
	var out []Alternative
	for _, e := range all {
		if len(equipment) > 0 && !EquipmentOK(e.Equipment, equipment) {
			continue
		}
		if Contraindicated(e.Info(), codes) {
			continue
		}
		sim := MuscleSimilarity(src, e)
		if v, ok := vec[e.ID]; ok {
			sim = 0.6*sim + 0.4*v
		}
		if sim >= 0.3 {
			out = append(out, Alternative{e, kit.Round2(sim)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Similarity > out[j].Similarity })
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []Alternative{}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Programs
// ---------------------------------------------------------------------------

type ProgramExerciseView struct {
	Exercise    ExerciseRef `json:"exercise"`
	Sets        int         `json:"sets"`
	RepsMin     int         `json:"reps_min"`
	RepsMax     int         `json:"reps_max"`
	RPE         float64     `json:"rpe"`
	RestSeconds int         `json:"rest_seconds"`
	Notes       string      `json:"notes"`
}

type DayView struct {
	ID        uuid.UUID             `json:"id"`
	DayIndex  int                   `json:"day_index"`
	Name      string                `json:"name"`
	Weekday   *int                  `json:"weekday,omitempty"`
	Exercises []ProgramExerciseView `json:"exercises"`
}

type Program struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Goal        string    `json:"goal"`
	DaysPerWeek int       `json:"days_per_week"`
	Weeks       int       `json:"weeks"`
	Notes       string    `json:"notes"`
	Days        []DayView `json:"days"`
	raw         []ProgramDay
}

// ActiveProgramTx loads the active program (ErrNoRows when none).
func ActiveProgramTx(ctx context.Context, tx pgx.Tx) (Program, error) {
	var p Program
	err := tx.QueryRow(ctx, `SELECT id, name, goal, days_per_week, weeks, notes FROM workout_programs WHERE status = 'active'`).
		Scan(&p.ID, &p.Name, &p.Goal, &p.DaysPerWeek, &p.Weeks, &p.Notes)
	if err != nil {
		return p, err
	}
	rows, err := tx.Query(ctx, `SELECT id, day_index, name, weekday, exercises FROM workout_program_days WHERE program_id = $1 ORDER BY day_index`, p.ID)
	if err != nil {
		return p, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var d ProgramDay
		var raw []byte
		if err := rows.Scan(&d.ID, &d.DayIndex, &d.Name, &d.Weekday, &raw); err != nil {
			rows.Close()
			return p, err
		}
		if err := json.Unmarshal(raw, &d.Exercises); err != nil {
			rows.Close()
			return p, err
		}
		for _, e := range d.Exercises {
			ids = append(ids, e.ExerciseID)
		}
		p.raw = append(p.raw, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return p, err
	}
	lib, err := ExercisesByID(ctx, tx, ids)
	if err != nil {
		return p, err
	}
	p.Days = []DayView{}
	for _, d := range p.raw {
		dv := DayView{ID: d.ID, DayIndex: d.DayIndex, Name: d.Name, Weekday: d.Weekday, Exercises: []ProgramExerciseView{}}
		for _, e := range d.Exercises {
			ex := lib[e.ExerciseID]
			dv.Exercises = append(dv.Exercises, ProgramExerciseView{Exercise: ex.Ref(), Sets: e.Sets, RepsMin: e.RepsMin, RepsMax: e.RepsMax,
				RPE: e.RPE, RestSeconds: e.RestSeconds, Notes: e.Notes})
		}
		p.Days = append(p.Days, dv)
	}
	return p, nil
}

// ProgramDayTx loads one program day.
func ProgramDayTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (ProgramDay, error) {
	var d ProgramDay
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT id, day_index, name, weekday, exercises FROM workout_program_days WHERE id = $1`, id).
		Scan(&d.ID, &d.DayIndex, &d.Name, &d.Weekday, &raw)
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(raw, &d.Exercises)
}

func saveDayTx(ctx context.Context, tx pgx.Tx, d ProgramDay) error {
	_, err := tx.Exec(ctx, `UPDATE workout_program_days SET exercises = $2 WHERE id = $1`, d.ID, kit.JSONB(d.Exercises))
	return err
}

// rulesFor builds validation rules for the user's profile.
func rulesFor(p profile.Profile, daysPerWeek int, lib map[uuid.UUID]ExerciseInfo) ProgramRules {
	level := p.Fitness.Level
	if level == "" {
		level = "beginner"
	}
	return ProgramRules{DaysPerWeek: daysPerWeek, Level: level, ParqFlagged: p.Fitness.Parq.Flagged(), Exercises: lib}
}

// ValidateActiveTx re-validates the active program after an edit.
func ValidateActiveTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, days []ProgramDay, daysPerWeek int) error {
	p, err := profile.Load(ctx, tx, uid)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	for _, d := range days {
		for _, e := range d.Exercises {
			ids = append(ids, e.ExerciseID)
		}
	}
	lib, err := ExercisesByID(ctx, tx, ids)
	if err != nil {
		return err
	}
	info := map[uuid.UUID]ExerciseInfo{}
	for id, e := range lib {
		info[id] = e.Info()
	}
	return ValidateProgram(days, rulesFor(p, daysPerWeek, info))
}

type genExercise struct {
	ExerciseRef string  `json:"exercise_ref" jsonschema:"description=Reference from the exercise list\\, e.g. e12"`
	Sets        int     `json:"sets"`
	RepsMin     int     `json:"reps_min"`
	RepsMax     int     `json:"reps_max" jsonschema:"description=For holds and cardio use seconds"`
	RPE         float64 `json:"rpe" jsonschema:"description=Target effort 5-9.5"`
	RestSeconds int     `json:"rest_seconds"`
	Notes       string  `json:"notes"`
}

type genDay struct {
	DayIndex  int           `json:"day_index"`
	Name      string        `json:"name" jsonschema:"description=e.g. Upper A\\, Pull + posture"`
	Weekday   int           `json:"weekday" jsonschema:"description=ISO weekday 1=Monday..7=Sunday"`
	Exercises []genExercise `json:"exercises"`
}

type genProgram struct {
	Name  string   `json:"name"`
	Goal  string   `json:"goal" jsonschema:"description=fat_loss\\, v_taper\\, recomposition\\, strength\\, posture or general_fitness"`
	Weeks int      `json:"weeks" jsonschema:"description=Program length in weeks\\, 4-8"`
	Notes string   `json:"notes" jsonschema:"description=Progression\\, warm-up and safety notes in the output language"`
	Days  []genDay `json:"days"`
}

// ProgramRequest is the payload of the workout_program job.
type ProgramRequest struct {
	Goal        string   `json:"goal,omitempty"`
	DaysPerWeek int      `json:"days_per_week,omitempty"`
	Equipment   []string `json:"equipment,omitempty"`
}

// GenerateProgram is the workout_program job handler.
func (s *Service) GenerateProgram(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	var req ProgramRequest
	if err := job.Decode(&req); err != nil {
		return nil, err
	}
	uid := job.UserID
	var (
		p     profile.Profile
		cands []Exercise
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if p, err = profile.Load(ctx, tx, uid); err != nil {
			return err
		}
		cands, err = collectExercises(tx.Query(ctx, `SELECT `+exerciseColumns+` FROM exercises ORDER BY category, name`))
		return err
	})
	if err != nil {
		return nil, err
	}
	days := req.DaysPerWeek
	if days == 0 {
		days = p.Fitness.DaysPerWeek
	}
	if days < 2 || days > 6 {
		days = 3
	}
	equipment := req.Equipment
	if len(equipment) == 0 {
		equipment = p.Fitness.Equipment
	}
	codes := ContraindicationCodes(p.Fitness.Injuries, p.Fitness.Parq.BloodPressureMedication, p.Fitness.Parq.HeartCondition || p.Fitness.Parq.ChestPain)
	level := p.Fitness.Level
	if level == "" {
		level = "beginner"
	}
	parq := p.Fitness.Parq.Flagged()
	refs := map[string]Exercise{}
	info := map[uuid.UUID]ExerciseInfo{}
	var lines []string
	n := 0
	for _, e := range cands {
		if !EquipmentOK(e.Equipment, equipment) || Contraindicated(e.Info(), codes) {
			continue
		}
		if level == "beginner" && e.Level == "advanced" {
			continue
		}
		if parq && !LowImpactOK(e.Info()) {
			continue
		}
		n++
		ref := "e" + strconv.Itoa(n)
		refs[ref] = e
		info[e.ID] = e.Info()
		eq := strings.Join(e.Equipment, ",")
		if eq == "" {
			eq = "bodyweight"
		}
		lines = append(lines, fmt.Sprintf("%s | %s | %s | primary: %s | secondary: %s | equipment: %s | level %s | tags: %s",
			ref, e.Name, e.Category, strings.Join(e.PrimaryMuscles, ","), strings.Join(e.SecondaryMuscles, ","), eq, e.Level, strings.Join(e.Tags, ",")))
	}
	if n < 6 {
		return nil, jobs.Permanent(errors.New("not enough suitable exercises in the library; run the seed first"))
	}
	goal := req.Goal
	if goal == "" {
		goal = p.PrimaryGoal
	}
	rules := ProgramRules{DaysPerWeek: days, Level: level, ParqFlagged: parq, Exercises: info}
	rep.Progress(ctx, jobs.Progress{Stage: "building", Percent: 30})
	var built []ProgramDay
	var out genProgram
	res, err := pipelines.Structured(ctx, s.LLM, pipelines.Call{
		Task: "workout_builder", Prompt: "workout_builder", Locale: job.Locale,
		Data: map[string]any{"Profile": p.Summary(time.Now()), "Goal": goal, "DaysPerWeek": days, "Level": level,
			"SessionMinutes": p.Fitness.SessionMinutes, "ParqFlagged": parq, "MaxWeeklySets": MaxWeeklySets[level]},
		User:      llm.UserText("Exercise list (use only these references):\n" + strings.Join(lines, "\n")),
		MaxTokens: 10000, Effort: llm.EffortMedium,
	}, &out, func(o *genProgram) error {
		built = nil
		for _, d := range o.Days {
			pd := ProgramDay{ID: uuid.New(), DayIndex: d.DayIndex, Name: d.Name}
			if d.Weekday >= 1 && d.Weekday <= 7 {
				wd := d.Weekday
				pd.Weekday = &wd
			}
			for _, ge := range d.Exercises {
				e, ok := refs[strings.TrimSpace(ge.ExerciseRef)]
				if !ok {
					return fmt.Errorf("day %d: unknown exercise_ref %q", d.DayIndex, ge.ExerciseRef)
				}
				pd.Exercises = append(pd.Exercises, ProgramExercise{ExerciseID: e.ID, Sets: ge.Sets, RepsMin: ge.RepsMin, RepsMax: ge.RepsMax,
					RPE: ge.RPE, RestSeconds: ge.RestSeconds, Notes: ge.Notes})
			}
			built = append(built, pd)
		}
		if o.Weeks < 4 || o.Weeks > 8 {
			return errors.New("weeks must be 4-8")
		}
		if w, bad := kit.ContainsBannedJSON(o); bad {
			return fmt.Errorf("remove unsafe content: %s", w)
		}
		return ValidateProgram(built, rules)
	})
	if err != nil {
		return nil, err
	}
	var programID uuid.UUID
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE workout_programs SET status = 'archived' WHERE status = 'active'`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO workout_programs (user_id, name, goal, weeks, days_per_week, notes, prompt_version)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, uid, out.Name, out.Goal, out.Weeks, days, out.Notes, res.PromptVersion).Scan(&programID); err != nil {
			return err
		}
		for _, d := range built {
			if _, err := tx.Exec(ctx, `INSERT INTO workout_program_days (id, program_id, user_id, day_index, name, weekday, exercises) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				d.ID, programID, uid, d.DayIndex, d.Name, d.Weekday, kit.JSONB(d.Exercises)); err != nil {
				return err
			}
		}
		if s.OnProgramChanged != nil {
			return s.OnProgramChanged(ctx, tx, uid)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"program_id": programID}, nil
}

// SwapTx replaces an exercise in a program day after checking the result is still valid.
func SwapTx(ctx context.Context, tx pgx.Tx, uid, dayID, from, to uuid.UUID) error {
	d, err := ProgramDayTx(ctx, tx, dayID)
	if err != nil {
		return kit.NotFound(err)
	}
	found := false
	for i := range d.Exercises {
		if d.Exercises[i].ExerciseID == to {
			return kit.Errs{"to_exercise_id": "already in this day"}.Err()
		}
		if d.Exercises[i].ExerciseID == from {
			d.Exercises[i].ExerciseID = to
			found = true
		}
	}
	if !found {
		return kit.Errs{"from_exercise_id": "not in this day"}.Err()
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exercises WHERE id = $1)`, to).Scan(&exists); err != nil || !exists {
		return kit.Errs{"to_exercise_id": "unknown exercise"}.Err()
	}
	return saveDayTx(ctx, tx, d)
}
