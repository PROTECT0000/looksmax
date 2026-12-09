package workout

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

type Set struct {
	ID         uuid.UUID `json:"id"`
	ExerciseID uuid.UUID `json:"exercise_id"`
	SetIndex   int       `json:"set_index"`
	Reps       int       `json:"reps"`
	WeightKG   float64   `json:"weight_kg"`
	RPE        *float64  `json:"rpe,omitempty"`
	IsWarmup   bool      `json:"is_warmup"`
}

type SessionExercise struct {
	Exercise   ExerciseRef `json:"exercise"`
	Target     Target      `json:"target"`
	Suggestion Suggestion  `json:"suggestion"`
	Sets       []Set       `json:"sets"`
}

type SessionDay struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type Session struct {
	ID        uuid.UUID         `json:"id"`
	StartedAt time.Time         `json:"started_at"`
	EndedAt   *time.Time        `json:"ended_at,omitempty"`
	Day       *SessionDay       `json:"day,omitempty"`
	Notes     string            `json:"notes,omitempty"`
	Exercises []SessionExercise `json:"exercises"`
}

// DefaultTarget is used for exercises logged outside a program day.
var DefaultTarget = Target{Sets: 3, RepsMin: 8, RepsMax: 12, RPE: 8, RestSeconds: 90}

func loadSetsTx(ctx context.Context, tx pgx.Tx, sessionID uuid.UUID) ([]Set, error) {
	rows, err := tx.Query(ctx, `SELECT id, exercise_id, set_index, reps, weight_kg::float8, rpe::float8, is_warmup FROM workout_sets
		WHERE session_id = $1 ORDER BY created_at, set_index`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Set
	for rows.Next() {
		var s Set
		if err := rows.Scan(&s.ID, &s.ExerciseID, &s.SetIndex, &s.Reps, &s.WeightKG, &s.RPE, &s.IsWarmup); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// HistoryTx returns the sets of the last n sessions (most recent first) for an exercise, excluding a session.
func HistoryTx(ctx context.Context, tx pgx.Tx, exerciseID uuid.UUID, exclude *uuid.UUID, n int) ([][]SetLog, error) {
	rows, err := tx.Query(ctx, `SELECT s.session_id, s.reps, s.weight_kg::float8, s.rpe::float8, s.is_warmup
		FROM workout_sets s JOIN workout_sessions ws ON ws.id = s.session_id
		WHERE s.exercise_id = $1 AND ($2::uuid IS NULL OR s.session_id <> $2)
		AND s.session_id IN (SELECT ws2.id FROM workout_sessions ws2 JOIN workout_sets s2 ON s2.session_id = ws2.id
			WHERE s2.exercise_id = $1 AND ($2::uuid IS NULL OR ws2.id <> $2) GROUP BY ws2.id ORDER BY max(ws2.started_at) DESC LIMIT $3)
		ORDER BY ws.started_at DESC, s.set_index`, exerciseID, exclude, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][]SetLog
	var cur uuid.UUID
	for rows.Next() {
		var sid uuid.UUID
		var sl SetLog
		if err := rows.Scan(&sid, &sl.Reps, &sl.WeightKG, &sl.RPE, &sl.IsWarmup); err != nil {
			return nil, err
		}
		if len(out) == 0 || sid != cur {
			out = append(out, nil)
			cur = sid
		}
		out[len(out)-1] = append(out[len(out)-1], sl)
	}
	return out, rows.Err()
}

// LoadSessionTx builds the full session view with targets, suggestions and logged sets.
func LoadSessionTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Session, error) {
	var s Session
	var dayID *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id, started_at, ended_at, program_day_id, notes FROM workout_sessions WHERE id = $1`, id).
		Scan(&s.ID, &s.StartedAt, &s.EndedAt, &dayID, &s.Notes)
	if err != nil {
		return s, err
	}
	sets, err := loadSetsTx(ctx, tx, id)
	if err != nil {
		return s, err
	}
	type planned struct {
		id     uuid.UUID
		target Target
	}
	var order []planned
	inPlan := map[uuid.UUID]bool{}
	if dayID != nil {
		if d, err := ProgramDayTx(ctx, tx, *dayID); err == nil {
			s.Day = &SessionDay{ID: d.ID, Name: d.Name}
			for _, e := range d.Exercises {
				order = append(order, planned{e.ExerciseID, Target{Sets: e.Sets, RepsMin: e.RepsMin, RepsMax: e.RepsMax, RPE: e.RPE, RestSeconds: e.RestSeconds}})
				inPlan[e.ExerciseID] = true
			}
		}
	}
	for _, st := range sets {
		if !inPlan[st.ExerciseID] {
			inPlan[st.ExerciseID] = true
			order = append(order, planned{st.ExerciseID, DefaultTarget})
		}
	}
	ids := make([]uuid.UUID, len(order))
	for i, o := range order {
		ids[i] = o.id
	}
	lib, err := ExercisesByID(ctx, tx, ids)
	if err != nil {
		return s, err
	}
	s.Exercises = []SessionExercise{}
	for _, o := range order {
		ex := lib[o.id]
		hist, err := HistoryTx(ctx, tx, o.id, &s.ID, 3)
		if err != nil {
			return s, err
		}
		se := SessionExercise{Exercise: ex.Ref(), Target: o.target, Sets: []Set{},
			Suggestion: SuggestLoad(hist, o.target, IsLower(ex.PrimaryMuscles), ex.Bodyweight())}
		for _, st := range sets {
			if st.ExerciseID == o.id {
				se.Sets = append(se.Sets, st)
			}
		}
		s.Exercises = append(s.Exercises, se)
	}
	return s, nil
}

// ActiveSessionIDTx returns the unfinished session, if any.
func ActiveSessionIDTx(ctx context.Context, tx pgx.Tx) (*uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM workout_sessions WHERE ended_at IS NULL ORDER BY started_at DESC LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// StartSessionTx returns the active session or starts one (optionally for a program day).
func StartSessionTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, dayID *uuid.UUID) (uuid.UUID, bool, error) {
	if cur, err := ActiveSessionIDTx(ctx, tx); err != nil || cur != nil {
		if cur != nil {
			return *cur, false, nil
		}
		return uuid.Nil, false, err
	}
	if dayID != nil {
		if _, err := ProgramDayTx(ctx, tx, *dayID); err != nil {
			return uuid.Nil, false, kit.Errs{"program_day_id": "unknown program day"}.Err()
		}
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO workout_sessions (user_id, program_day_id) VALUES ($1, $2) RETURNING id`, uid, dayID).Scan(&id)
	return id, true, err
}

// SetInput is a set to log.
type SetInput struct {
	ExerciseID uuid.UUID `json:"exercise_id"`
	SetIndex   int       `json:"set_index"`
	Reps       int       `json:"reps"`
	WeightKG   float64   `json:"weight_kg"`
	RPE        *float64  `json:"rpe"`
	IsWarmup   bool      `json:"is_warmup"`
}

func (in SetInput) Validate() error {
	errs := kit.Errs{}
	errs.Check(in.Reps >= 0 && in.Reps <= 300, "reps", "must be 0-300")
	errs.Check(in.WeightKG >= 0 && in.WeightKG <= 600, "weight_kg", "must be 0-600")
	errs.Check(in.RPE == nil || (*in.RPE >= 1 && *in.RPE <= 10), "rpe", "must be 1-10")
	errs.Check(in.SetIndex >= 0 && in.SetIndex <= 100, "set_index", "must be 0-100")
	return errs.Err()
}

// LogSetTx stores a set and records new personal records. It returns the set and the most important new PR.
func LogSetTx(ctx context.Context, tx pgx.Tx, uid, sessionID uuid.UUID, in SetInput) (Set, *PR, error) {
	if err := in.Validate(); err != nil {
		return Set{}, nil, err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workout_sessions WHERE id = $1)`, sessionID).Scan(&exists); err != nil {
		return Set{}, nil, err
	}
	if !exists {
		return Set{}, nil, pgx.ErrNoRows
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exercises WHERE id = $1)`, in.ExerciseID).Scan(&exists); err != nil || !exists {
		return Set{}, nil, kit.Errs{"exercise_id": "unknown exercise"}.Err()
	}
	if in.SetIndex == 0 {
		_ = tx.QueryRow(ctx, `SELECT coalesce(max(set_index), 0) + 1 FROM workout_sets WHERE session_id = $1 AND exercise_id = $2`, sessionID, in.ExerciseID).Scan(&in.SetIndex)
	}
	st := Set{ExerciseID: in.ExerciseID, SetIndex: in.SetIndex, Reps: in.Reps, WeightKG: in.WeightKG, RPE: in.RPE, IsWarmup: in.IsWarmup}
	if err := tx.QueryRow(ctx, `INSERT INTO workout_sets (session_id, user_id, exercise_id, set_index, reps, weight_kg, rpe, is_warmup)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, sessionID, uid, in.ExerciseID, in.SetIndex, in.Reps, in.WeightKG, in.RPE, in.IsWarmup).Scan(&st.ID); err != nil {
		return st, nil, err
	}
	best := map[string]float64{}
	rows, err := tx.Query(ctx, `SELECT metric, max(value)::float8 FROM personal_records WHERE exercise_id = $1 GROUP BY metric`, in.ExerciseID)
	if err != nil {
		return st, nil, err
	}
	for rows.Next() {
		var m string
		var v float64
		if err := rows.Scan(&m, &v); err != nil {
			rows.Close()
			return st, nil, err
		}
		best[m] = v
	}
	rows.Close()
	var top *PR
	for _, pr := range DetectPRs(SetLog{Reps: in.Reps, WeightKG: in.WeightKG, RPE: in.RPE, IsWarmup: in.IsWarmup}, best) {
		if _, err := tx.Exec(ctx, `INSERT INTO personal_records (user_id, exercise_id, metric, value, set_id) VALUES ($1, $2, $3, $4, $5)`,
			uid, in.ExerciseID, pr.Metric, pr.Value, st.ID); err != nil {
			return st, nil, err
		}
		// Only improvements over an existing record are celebrated; first records are stored silently.
		if _, had := best[pr.Metric]; had && top == nil {
			p := pr
			top = &p
		}
	}
	return st, top, nil
}

// DeleteSetTx removes a set and the PRs it produced.
func DeleteSetTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM personal_records WHERE set_id = $1`, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM workout_sets WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

type FinishSummary struct {
	DurationMin int         `json:"duration_min"`
	VolumeKG    float64     `json:"volume_kg"`
	Sets        int         `json:"sets"`
	PRs         []SessionPR `json:"prs"`
	EstKcal     int         `json:"est_kcal"`
}

type SessionPR struct {
	ExerciseName string  `json:"exercise_name"`
	Metric       string  `json:"metric"`
	Value        float64 `json:"value"`
}

// FinishTx ends a session and computes the summary (volume, PRs, MET-based kcal).
func FinishTx(ctx context.Context, tx pgx.Tx, uid, id uuid.UUID, notes string, now time.Time) (FinishSummary, error) {
	var started time.Time
	var ended *time.Time
	if err := tx.QueryRow(ctx, `SELECT started_at, ended_at FROM workout_sessions WHERE id = $1 FOR UPDATE`, id).Scan(&started, &ended); err != nil {
		return FinishSummary{}, err
	}
	end := now
	if ended != nil {
		end = *ended
	}
	sets, err := loadSetsTx(ctx, tx, id)
	if err != nil {
		return FinishSummary{}, err
	}
	var ids []uuid.UUID
	for _, s := range sets {
		ids = append(ids, s.ExerciseID)
	}
	lib, err := ExercisesByID(ctx, tx, ids)
	if err != nil {
		return FinishSummary{}, err
	}
	sum := FinishSummary{PRs: []SessionPR{}}
	metSum, metN := 0.0, 0
	perEx := map[uuid.UUID]int{}
	for _, s := range sets {
		if s.IsWarmup {
			continue
		}
		sum.Sets++
		sum.VolumeKG += s.WeightKG * float64(s.Reps)
		metSum += lib[s.ExerciseID].MET
		metN++
		perEx[s.ExerciseID]++
	}
	sum.VolumeKG = kit.Round1(sum.VolumeKG)
	dur := end.Sub(started)
	if dur > 4*time.Hour {
		dur = 4 * time.Hour
	}
	sum.DurationMin = int(dur.Minutes() + 0.5)
	met := 5.0
	if metN > 0 {
		met = metSum / float64(metN)
	}
	p, err := profile.Load(ctx, tx, uid)
	if err != nil {
		return sum, err
	}
	weight := p.WeightKG
	if weight <= 0 {
		weight = 70
	}
	if sum.Sets > 0 {
		sum.EstKcal = EstimateKcal(met, weight, dur.Hours())
	}
	rows, err := tx.Query(ctx, `SELECT pr.exercise_id, pr.metric, pr.value::float8 FROM personal_records pr JOIN workout_sets s ON s.id = pr.set_id
		WHERE s.session_id = $1 ORDER BY pr.achieved_at`, id)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var eid uuid.UUID
		var pr SessionPR
		if err := rows.Scan(&eid, &pr.Metric, &pr.Value); err != nil {
			rows.Close()
			return sum, err
		}
		pr.ExerciseName = lib[eid].Name
		sum.PRs = append(sum.PRs, pr)
	}
	rows.Close()
	if _, err := tx.Exec(ctx, `UPDATE workout_sessions SET ended_at = $2, notes = CASE WHEN $3 = '' THEN notes ELSE $3 END, est_kcal = $4 WHERE id = $1`,
		id, end, notes, sum.EstKcal); err != nil {
		return sum, err
	}
	var names []string
	for eid, n := range perEx {
		names = append(names, fmt.Sprintf("%s (%d sets)", lib[eid].Name, n))
	}
	sort.Strings(names)
	doc := fmt.Sprintf("Workout on %s: %s. Volume %.0f kg, %d sets, %d min, about %d kcal.", started.Format(kit.DateLayout),
		strings.Join(names, ", "), sum.VolumeKG, sum.Sets, sum.DurationMin, sum.EstKcal)
	if notes != "" {
		doc += " Notes: " + notes
	}
	return sum, vectorsearch.UpsertDocument(ctx, tx, uid, "workout", id, doc, started)
}

type HistorySession struct {
	ID       uuid.UUID `json:"id"`
	Date     kit.Date  `json:"date"`
	Name     string    `json:"name"`
	VolumeKG float64   `json:"volume_kg"`
	Sets     int       `json:"sets"`
}

type WeekVolume struct {
	WeekStart kit.Date `json:"week_start"`
	VolumeKG  float64  `json:"volume_kg"`
	Sessions  int      `json:"sessions"`
}

type History struct {
	Sessions []HistorySession `json:"sessions"`
	Weekly   []WeekVolume     `json:"weekly"`
}

// HistoryRangeTx summarises finished sessions since from (local dates in tz).
func HistoryRangeTx(ctx context.Context, tx pgx.Tx, from time.Time, tz string) (History, error) {
	h := History{Sessions: []HistorySession{}, Weekly: []WeekVolume{}}
	rows, err := tx.Query(ctx, `SELECT ws.id, ws.started_at, coalesce(d.name, ''),
			coalesce(sum(s.weight_kg * s.reps) FILTER (WHERE NOT s.is_warmup), 0)::float8, count(s.id) FILTER (WHERE NOT s.is_warmup)
		FROM workout_sessions ws LEFT JOIN workout_program_days d ON d.id = ws.program_day_id
		LEFT JOIN workout_sets s ON s.session_id = ws.id
		WHERE ws.started_at >= $1 AND ws.ended_at IS NOT NULL
		GROUP BY ws.id, d.name ORDER BY ws.started_at DESC`, from)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	loc := kit.Location(tz)
	weeks := map[string]*WeekVolume{}
	for rows.Next() {
		var s HistorySession
		var started time.Time
		if err := rows.Scan(&s.ID, &started, &s.Name, &s.VolumeKG, &s.Sets); err != nil {
			return h, err
		}
		l := started.In(loc)
		d := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
		s.Date = kit.Date(d)
		s.VolumeKG = kit.Round1(s.VolumeKG)
		if s.Name == "" {
			s.Name = "Workout"
		}
		h.Sessions = append(h.Sessions, s)
		ws := kit.WeekStart(d)
		key := ws.Format(kit.DateLayout)
		if weeks[key] == nil {
			weeks[key] = &WeekVolume{WeekStart: kit.Date(ws)}
		}
		weeks[key].VolumeKG = kit.Round1(weeks[key].VolumeKG + s.VolumeKG)
		weeks[key].Sessions++
	}
	keys := make([]string, 0, len(weeks))
	for k := range weeks {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Weekly = append(h.Weekly, *weeks[k])
	}
	return h, rows.Err()
}

type PRView struct {
	Exercise   ExerciseRef `json:"exercise"`
	Metric     string      `json:"metric"`
	Value      float64     `json:"value"`
	AchievedAt time.Time   `json:"achieved_at"`
}

// PRsTx returns the best record per exercise and metric.
func PRsTx(ctx context.Context, tx pgx.Tx) ([]PRView, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT ON (exercise_id, metric) exercise_id, metric, value::float8, achieved_at
		FROM personal_records ORDER BY exercise_id, metric, value DESC, achieved_at`)
	if err != nil {
		return nil, err
	}
	type rec struct {
		id uuid.UUID
		PRView
	}
	var recs []rec
	var ids []uuid.UUID
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.id, &r.Metric, &r.Value, &r.AchievedAt); err != nil {
			rows.Close()
			return nil, err
		}
		recs = append(recs, r)
		ids = append(ids, r.id)
	}
	rows.Close()
	lib, err := ExercisesByID(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := []PRView{}
	for _, r := range recs {
		r.Exercise = lib[r.id].Ref()
		out = append(out, r.PRView)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AchievedAt.After(out[j].AchievedAt) })
	return out, nil
}
