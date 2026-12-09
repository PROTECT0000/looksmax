package nutrition

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

type Service struct {
	Cfg     config.Config
	DB      *db.DB
	LLM     llm.Client
	Search  *vectorsearch.Searcher
	Media   *media.Service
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

// ---------------------------------------------------------------------------
// Targets
// ---------------------------------------------------------------------------

// LatestTargets returns the newest stored targets (nil when none).
func LatestTargets(ctx context.Context, tx pgx.Tx) (*Targets, error) {
	var t Targets
	err := tx.QueryRow(ctx, `SELECT goal, bmr, tdee, calories, protein_g, carbs_g, fat_g, fiber_g FROM nutrition_targets
		ORDER BY computed_at DESC LIMIT 1`).Scan(&t.Goal, &t.BMR, &t.TDEE, &t.Calories, &t.ProteinG, &t.CarbsG, &t.FatG, &t.FiberG)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t = t.WithLimits()
	return &t, nil
}

// InputFromProfile builds the target input; goal "" derives it from the profile.
func InputFromProfile(p profile.Profile, goal string, now time.Time) TargetInput {
	if goal == "" {
		goal = GoalFromProfile(p.PrimaryGoal, p.FocusAreas)
	}
	return TargetInput{Sex: p.Sex, Age: p.Age(now), HeightCM: p.HeightCM, WeightKG: p.WeightKG, Activity: p.ActivityLevel, Goal: goal}
}

// RecomputeTx computes targets from the profile and stores them. goal "" keeps the latest goal (or derives one).
func (s *Service) RecomputeTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, goal string) (Targets, error) {
	p, err := profile.Load(ctx, tx, uid)
	if err != nil {
		return Targets{}, err
	}
	if goal == "" {
		if cur, err := LatestTargets(ctx, tx); err == nil && cur != nil {
			goal = cur.Goal
		}
	}
	in := InputFromProfile(p, goal, s.now())
	t, err := ComputeTargets(in)
	if err != nil {
		return Targets{}, kit.Errs{"profile": err.Error()}.Err()
	}
	_, err = tx.Exec(ctx, `INSERT INTO nutrition_targets (user_id, goal, bmr, tdee, calories, protein_g, carbs_g, fat_g, fiber_g, inputs)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, uid, t.Goal, t.BMR, t.TDEE, t.Calories, t.ProteinG, t.CarbsG, t.FatG, t.FiberG, kit.JSONB(in))
	return t, err
}

// EnsureTargets returns the latest targets, computing them when none exist.
func (s *Service) EnsureTargets(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (Targets, error) {
	t, err := LatestTargets(ctx, tx)
	if err != nil {
		return Targets{}, err
	}
	if t != nil {
		return *t, nil
	}
	return s.RecomputeTx(ctx, tx, uid, "")
}

// ---------------------------------------------------------------------------
// Logs
// ---------------------------------------------------------------------------

// CreateLogInput describes a meal to store.
type CreateLogInput struct {
	Meal    string
	Date    time.Time // local date
	Source  string    // photo | text | manual | coach
	ScanID  *uuid.UUID
	PhotoID *uuid.UUID
	Note    string
	Items   []ResolvedItem
}

// CreateLogTx stores a meal with its items and indexes it for personal search.
func (s *Service) CreateLogTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, tz string, in CreateLogInput) (uuid.UUID, error) {
	if len(in.Items) == 0 {
		return uuid.Nil, kit.Errs{"items": "at least one item is required"}.Err()
	}
	now := s.now()
	loggedAt := now
	if !in.Date.Equal(kit.LocalToday(now, tz)) {
		loc := kit.Location(tz)
		loggedAt = time.Date(in.Date.Year(), in.Date.Month(), in.Date.Day(), 12, 0, 0, 0, loc)
	}
	var totals []Macros
	for _, it := range in.Items {
		totals = append(totals, it.Nutrition)
	}
	total := Sum(totals)
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO food_logs (user_id, meal, logged_at, logged_on, source, scan_id, photo_id, note, totals)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		uid, in.Meal, loggedAt, in.Date, in.Source, in.ScanID, in.PhotoID, in.Note, kit.JSONB(total)).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	var parts []string
	for i, it := range in.Items {
		n := it.Nutrition.Round()
		var box, ai []byte
		if len(it.Box) == 4 {
			box = kit.JSONB(it.Box)
		}
		if it.AIOriginal != nil {
			ai = kit.JSONB(it.AIOriginal)
		}
		_, err := tx.Exec(ctx, `INSERT INTO food_log_items (food_log_id, user_id, food_id, name, grams, kcal, protein_g, carbs_g, fat_g, fiber_g,
				sugar_g, sodium_mg, estimated, box, ai_original, sort)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
			id, uid, it.FoodID, it.Name, kit.Round1(it.Grams), n.Kcal, n.ProteinG, n.CarbsG, n.FatG, n.FiberG, n.SugarG, n.SodiumMg, it.Estimated, box, ai, i)
		if err != nil {
			return uuid.Nil, err
		}
		parts = append(parts, fmt.Sprintf("%s %.0f g (%.0f kcal)", it.Name, it.Grams, n.Kcal))
	}
	doc := fmt.Sprintf("%s on %s: %s. Total %.0f kcal, protein %.0f g, carbs %.0f g, fat %.0f g.",
		strings.ToUpper(in.Meal[:1])+in.Meal[1:], in.Date.Format(kit.DateLayout), strings.Join(parts, ", "), total.Kcal, total.ProteinG, total.CarbsG, total.FatG)
	if in.Note != "" {
		doc += " Note: " + in.Note
	}
	if err := vectorsearch.UpsertDocument(ctx, tx, uid, "food_log", id, doc, loggedAt); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// DeleteLogTx soft-deletes a log; it returns ErrNoRows when the log does not exist.
func DeleteLogTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE food_logs SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return vectorsearch.DeleteDocument(ctx, tx, "food_log", id)
}

// LoadLogsTx loads logs matching the WHERE clause (on food_logs alias l) with their items.
func LoadLogsTx(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]FoodLog, error) {
	rows, err := tx.Query(ctx, `SELECT l.id, l.meal, l.logged_at, l.logged_on, l.source, l.photo_id, l.note FROM food_logs l
		WHERE l.deleted_at IS NULL AND `+where+` ORDER BY l.logged_at, l.created_at`, args...)
	if err != nil {
		return nil, err
	}
	var logs []FoodLog
	idx := map[uuid.UUID]int{}
	for rows.Next() {
		var l FoodLog
		var on time.Time
		if err := rows.Scan(&l.ID, &l.Meal, &l.LoggedAt, &on, &l.Source, &l.photoID, &l.Note); err != nil {
			rows.Close()
			return nil, err
		}
		l.LoggedOn = kit.Date(on)
		l.Items = []LogItem{}
		idx[l.ID] = len(logs)
		logs = append(logs, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(logs) == 0 {
		return logs, err
	}
	ids := make([]uuid.UUID, len(logs))
	for i, l := range logs {
		ids[i] = l.ID
	}
	irows, err := tx.Query(ctx, `SELECT food_log_id, id, food_id, name, grams::float8, kcal::float8, protein_g::float8, carbs_g::float8,
		fat_g::float8, fiber_g::float8, sugar_g::float8, sodium_mg::float8, estimated, box FROM food_log_items WHERE food_log_id = ANY($1) ORDER BY sort`, ids)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var logID uuid.UUID
		var it LogItem
		if err := irows.Scan(&logID, &it.ID, &it.FoodID, &it.Name, &it.Grams, &it.Kcal, &it.ProteinG, &it.CarbsG, &it.FatG, &it.FiberG, &it.SugarG, &it.SodiumMg, &it.Estimated, &it.Box); err != nil {
			return nil, err
		}
		l := &logs[idx[logID]]
		l.Items = append(l.Items, it)
	}
	for i := range logs {
		var ms []Macros
		for _, it := range logs[i].Items {
			ms = append(ms, it.Macros())
		}
		logs[i].Totals = Sum(ms)
	}
	return logs, irows.Err()
}

// AttachPhotos presigns photo URLs for logs.
func (s *Service) AttachPhotos(ctx context.Context, uid uuid.UUID, logs []FoodLog) {
	for i := range logs {
		logs[i].Photo = s.Media.ViewByID(ctx, uid, logs[i].photoID)
	}
}

// nutrientSums is the shared SELECT list of the day total queries. Sugar and sodium stay NULL (unknown) when no
// item of the day has them, except that a day without any items sums to zero.
const nutrientSums = `coalesce(sum(i.kcal), 0)::float8, coalesce(sum(i.protein_g), 0)::float8, coalesce(sum(i.carbs_g), 0)::float8,
	coalesce(sum(i.fat_g), 0)::float8, coalesce(sum(i.fiber_g), 0)::float8,
	CASE WHEN count(i.id) = 0 THEN 0 ELSE sum(i.sugar_g) END::float8, CASE WHEN count(i.id) = 0 THEN 0 ELSE sum(i.sodium_mg) END::float8`

// DayTotalsTx sums the non-deleted logs of a date.
func DayTotalsTx(ctx context.Context, tx pgx.Tx, date time.Time) (Macros, error) {
	var m Macros
	err := tx.QueryRow(ctx, `SELECT `+nutrientSums+`
		FROM food_log_items i JOIN food_logs l ON l.id = i.food_log_id WHERE l.logged_on = $1 AND l.deleted_at IS NULL`, date).
		Scan(macroDest(&m)...)
	return m.Round(), err
}

// DayTotalsRangeTx returns per-day totals for [from, to] (days without logs are absent).
func DayTotalsRangeTx(ctx context.Context, tx pgx.Tx, from, to time.Time) (map[string]Macros, error) {
	rows, err := tx.Query(ctx, `SELECT l.logged_on, `+nutrientSums+`
		FROM food_log_items i JOIN food_logs l ON l.id = i.food_log_id
		WHERE l.logged_on BETWEEN $1 AND $2 AND l.deleted_at IS NULL GROUP BY l.logged_on`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Macros{}
	for rows.Next() {
		var d time.Time
		var m Macros
		if err := rows.Scan(append([]any{&d}, macroDest(&m)...)...); err != nil {
			return nil, err
		}
		out[d.Format(kit.DateLayout)] = m.Round()
	}
	return out, rows.Err()
}

func macroDest(m *Macros) []any {
	return []any{&m.Kcal, &m.ProteinG, &m.CarbsG, &m.FatG, &m.FiberG, &m.SugarG, &m.SodiumMg}
}

// WeightPoint is a body weight measurement with its EMA trend.
type WeightPoint struct {
	Date     kit.Date `json:"date"`
	WeightKG float64  `json:"weight_kg"`
	TrendKG  float64  `json:"trend_kg"`
}

// WeightTrendTx returns weight points since from (the EMA is warmed up on earlier measurements).
func WeightTrendTx(ctx context.Context, tx pgx.Tx, from time.Time) ([]WeightPoint, error) {
	rows, err := tx.Query(ctx, `SELECT measured_on, weight_kg::float8 FROM body_metrics WHERE weight_kg IS NOT NULL
		AND measured_on >= $1::date - 120 ORDER BY measured_on`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var dates []time.Time
	var values []float64
	for rows.Next() {
		var d time.Time
		var w float64
		if err := rows.Scan(&d, &w); err != nil {
			return nil, err
		}
		dates, values = append(dates, d), append(values, w)
	}
	trend := EMA(values, WeightAlpha)
	out := []WeightPoint{}
	for i, d := range dates {
		if d.Before(from) {
			continue
		}
		out = append(out, WeightPoint{Date: kit.Date(d), WeightKG: values[i], TrendKG: kit.Round2(trend[i])})
	}
	return out, rows.Err()
}

// ItemRef references a food by id or name.
type ItemRef struct {
	FoodID *uuid.UUID `json:"food_id,omitempty"`
	Name   string     `json:"name"`
	Grams  float64    `json:"grams"`
}

// Suggestion is returned for unmatched items.
type Suggestion struct {
	Name    string `json:"name"`
	Options []Food `json:"options"`
}

// ResolveCatalogTx turns references into catalog-based items. Unmatched names are returned with suggestions.
func (s *Service) ResolveCatalogTx(ctx context.Context, tx pgx.Tx, refs []ItemRef) ([]ResolvedItem, []Suggestion, error) {
	var out []ResolvedItem
	var unmatched []Suggestion
	for _, r := range refs {
		var food *Food
		if r.FoodID != nil {
			f, err := FoodByID(ctx, tx, *r.FoodID)
			if errors.Is(err, pgx.ErrNoRows) {
				unmatched = append(unmatched, Suggestion{Name: r.Name})
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			food = &f
		} else {
			m, err := MatchFood(ctx, tx, s.Search, r.Name, "")
			if err != nil {
				return nil, nil, err
			}
			if !m.OK() {
				opts, _, err := SearchFoods(ctx, tx, s.Search, r.Name, 3)
				if err != nil {
					return nil, nil, err
				}
				unmatched = append(unmatched, Suggestion{Name: r.Name, Options: opts})
				continue
			}
			food = m.Food
		}
		grams := r.Grams
		if grams <= 0 {
			grams = food.DefaultServingG
		}
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = food.DisplayName()
		}
		fid := food.ID
		out = append(out, ResolvedItem{FoodID: &fid, Name: name, Grams: grams, Nutrition: food.Per100().ForGrams(grams)})
	}
	return out, unmatched, nil
}

// sortedKeys is a helper for deterministic map iteration.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
