// Package progress serves the progress overview (photos, analyses, body metrics, strength), body metric logging,
// re-analysis and the get_recent_logs coach tool.
package progress

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analysis"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/media"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
	"looksmax/internal/workout"
)

type Service struct {
	DB       *db.DB
	Media    *media.Service
	Analysis *analysis.Service
}

func (s *Service) Routes(r chi.Router) {
	r.Get("/progress/overview", httpx.Handler(s.overview))
	r.Post("/progress/metrics", httpx.Handler(s.metrics))
	r.Post("/progress/reanalyze", httpx.Handler(s.reanalyze))
}

type metricPoint struct {
	Date       kit.Date `json:"date"`
	WeightKG   *float64 `json:"weight_kg"`
	TrendKG    *float64 `json:"trend_kg"`
	BodyFatPct *float64 `json:"body_fat_pct"`
	WaistCM    *float64 `json:"waist_cm"`
}

type strengthPoint struct {
	Date kit.Date `json:"date"`
	E1RM float64  `json:"e1rm"`
}

type strengthSeries struct {
	Exercise workout.ExerciseRef `json:"exercise"`
	Points   []strengthPoint     `json:"points"`
}

func (s *Service) overview(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var (
		photos   []media.Row
		out      = map[string]any{}
		analyses []analysis.ListItem
		metrics  = []metricPoint{}
		strength = []strengthSeries{}
	)
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		ctx := r.Context()
		var err error
		if photos, err = media.RecentRowsTx(ctx, tx, []string{"face_front", "face_side", "face_45", "progress", "body"}, 60); err != nil {
			return err
		}
		if analyses, err = analysis.ListTx(ctx, tx, "face", true); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT measured_on, weight_kg::float8, body_fat_pct::float8, waist_cm::float8 FROM body_metrics ORDER BY measured_on`)
		if err != nil {
			return err
		}
		var weights []float64
		var idx []int
		for rows.Next() {
			var m metricPoint
			var d time.Time
			if err := rows.Scan(&d, &m.WeightKG, &m.BodyFatPct, &m.WaistCM); err != nil {
				rows.Close()
				return err
			}
			m.Date = kit.Date(d)
			if m.WeightKG != nil {
				weights = append(weights, *m.WeightKG)
				idx = append(idx, len(metrics))
			}
			metrics = append(metrics, m)
		}
		rows.Close()
		for i, t := range nutrition.EMA(weights, nutrition.WeightAlpha) {
			v := kit.Round2(t)
			metrics[idx[i]].TrendKG = &v
		}
		strength, err = strengthTx(ctx, tx, profile.Timezone(ctx, tx))
		return err
	})
	if err != nil {
		return err
	}
	out["photos"] = s.Media.Views(r.Context(), photos)
	list := []map[string]any{}
	for _, a := range analyses {
		list = append(list, map[string]any{"id": a.ID, "created_at": a.CreatedAt, "scores": a.Scores})
	}
	out["analyses"] = list
	out["metrics"] = metrics
	out["strength"] = strength
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

// strengthTx returns daily best e1RM for the user's 6 most-trained weighted exercises.
func strengthTx(ctx context.Context, tx pgx.Tx, tz string) ([]strengthSeries, error) {
	rows, err := tx.Query(ctx, `SELECT exercise_id FROM workout_sets WHERE NOT is_warmup AND weight_kg > 0
		GROUP BY exercise_id ORDER BY count(DISTINCT session_id) DESC LIMIT 6`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) == 0 {
		return []strengthSeries{}, err
	}
	lib, err := workout.ExercisesByID(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `SELECT s.exercise_id, (ws.started_at AT TIME ZONE $2)::date, s.weight_kg::float8, s.reps
		FROM workout_sets s JOIN workout_sessions ws ON ws.id = s.session_id
		WHERE s.exercise_id = ANY($1) AND NOT s.is_warmup AND s.weight_kg > 0 AND s.reps BETWEEN 1 AND 12 ORDER BY 2`, ids, tz)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	best := map[uuid.UUID]map[string]float64{}
	var order []string
	seenDay := map[string]bool{}
	for rows.Next() {
		var id uuid.UUID
		var d time.Time
		var wkg float64
		var reps int
		if err := rows.Scan(&id, &d, &wkg, &reps); err != nil {
			return nil, err
		}
		k := d.Format(kit.DateLayout)
		if !seenDay[k] {
			seenDay[k] = true
			order = append(order, k)
		}
		if best[id] == nil {
			best[id] = map[string]float64{}
		}
		if e := workout.E1RM(wkg, reps); e > best[id][k] {
			best[id][k] = e
		}
	}
	out := []strengthSeries{}
	for _, id := range ids {
		ser := strengthSeries{Exercise: lib[id].Ref(), Points: []strengthPoint{}}
		for _, k := range order {
			if v, ok := best[id][k]; ok {
				d, _ := kit.ParseDate(k)
				ser.Points = append(ser.Points, strengthPoint{Date: kit.Date(d), E1RM: v})
			}
		}
		out = append(out, ser)
	}
	return out, rows.Err()
}

// MetricInput is a body metric upsert.
type MetricInput struct {
	Date       string   `json:"date"`
	WeightKG   *float64 `json:"weight_kg"`
	BodyFatPct *float64 `json:"body_fat_pct"`
	WaistCM    *float64 `json:"waist_cm"`
	NeckCM     *float64 `json:"neck_cm"`
}

func (in MetricInput) Validate() error {
	errs := kit.Errs{}
	errs.Check(in.WeightKG == nil || (*in.WeightKG >= 30 && *in.WeightKG <= 350), "weight_kg", "must be 30-350")
	errs.Check(in.BodyFatPct == nil || (*in.BodyFatPct >= 2 && *in.BodyFatPct <= 70), "body_fat_pct", "must be 2-70")
	errs.Check(in.WaistCM == nil || (*in.WaistCM >= 40 && *in.WaistCM <= 250), "waist_cm", "must be 40-250")
	errs.Check(in.NeckCM == nil || (*in.NeckCM >= 20 && *in.NeckCM <= 70), "neck_cm", "must be 20-70")
	errs.Check(in.WeightKG != nil || in.BodyFatPct != nil || in.WaistCM != nil || in.NeckCM != nil, "weight_kg", "at least one measurement is required")
	return errs.Err()
}

// UpsertMetricTx stores measurements for a date (merging with existing values) and indexes them.
func UpsertMetricTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, date time.Time, in MetricInput) error {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO body_metrics (user_id, measured_on, weight_kg, body_fat_pct, waist_cm, neck_cm) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, measured_on) DO UPDATE SET weight_kg = coalesce(EXCLUDED.weight_kg, body_metrics.weight_kg),
			body_fat_pct = coalesce(EXCLUDED.body_fat_pct, body_metrics.body_fat_pct), waist_cm = coalesce(EXCLUDED.waist_cm, body_metrics.waist_cm),
			neck_cm = coalesce(EXCLUDED.neck_cm, body_metrics.neck_cm) RETURNING id`,
		uid, date, in.WeightKG, in.BodyFatPct, in.WaistCM, in.NeckCM).Scan(&id)
	if err != nil {
		return err
	}
	var w, bf, waist *float64
	if err := tx.QueryRow(ctx, `SELECT weight_kg::float8, body_fat_pct::float8, waist_cm::float8 FROM body_metrics WHERE id = $1`, id).Scan(&w, &bf, &waist); err != nil {
		return err
	}
	doc := "Body metrics " + date.Format(kit.DateLayout) + ":"
	if w != nil {
		doc += fmt.Sprintf(" weight %.1f kg", *w)
	}
	if bf != nil {
		doc += fmt.Sprintf(", body fat %.1f%%", *bf)
	}
	if waist != nil {
		doc += fmt.Sprintf(", waist %.1f cm", *waist)
	}
	return vectorsearch.UpsertDocument(ctx, tx, uid, "body_metric", id, doc, date)
}

func (s *Service) metrics(w http.ResponseWriter, r *http.Request) error {
	var in MetricInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.Validate(); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		today := kit.LocalToday(time.Now(), profile.Timezone(r.Context(), tx))
		date, err := kit.DateOr(in.Date, today)
		if err != nil {
			return err
		}
		if date.After(today) {
			return httpx.Validation(map[string]string{"date": "cannot be in the future"})
		}
		return UpsertMetricTx(r.Context(), tx, uid, date, in)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) reanalyze(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PhotoIDs []uuid.UUID `json:"photo_ids"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	_, jid, err := s.Analysis.Create(r.Context(), httpx.UserID(r.Context()), in.PhotoIDs)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": jid})
	return nil
}

// ---------------------------------------------------------------------------
// get_recent_logs
// ---------------------------------------------------------------------------

type recentIn struct {
	Kind string `json:"kind" jsonschema:"enum=food,enum=workout,enum=skin,enum=body"`
	Days int    `json:"days,omitempty" jsonschema:"description=Look-back window (default 7\\, max 60)"`
}

// RecentLogsTx returns compact recent logs of a kind for the coach.
func RecentLogsTx(ctx context.Context, tx pgx.Tx, kind string, days int) (any, error) {
	tz := profile.Timezone(ctx, tx)
	today := kit.LocalToday(time.Now(), tz)
	from := today.AddDate(0, 0, -(days - 1))
	switch kind {
	case "food":
		logs, err := nutrition.LoadLogsTx(ctx, tx, "l.logged_on BETWEEN $1 AND $2", from, today)
		if err != nil {
			return nil, err
		}
		totals, err := nutrition.DayTotalsRangeTx(ctx, tx, from, today)
		if err != nil {
			return nil, err
		}
		target, _ := nutrition.LatestTargets(ctx, tx)
		var meals []map[string]any
		for _, l := range logs {
			var items []string
			for _, it := range l.Items {
				items = append(items, fmt.Sprintf("%s %.0f g", it.Name, it.Grams))
			}
			meals = append(meals, map[string]any{"id": l.ID, "date": l.LoggedOn, "meal": l.Meal, "items": items, "totals": l.Totals})
		}
		return map[string]any{"daily_totals": totals, "meals": meals, "targets": target}, nil
	case "workout":
		return workout.HistoryRangeTx(ctx, tx, from.Add(-24*time.Hour), tz)
	case "skin":
		rows, err := tx.Query(ctx, `SELECT logged_on, condition, notes FROM skin_logs WHERE logged_on >= $1 ORDER BY logged_on DESC LIMIT 60`, from)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var d time.Time
			var c *int16
			var n string
			if err := rows.Scan(&d, &c, &n); err != nil {
				return nil, err
			}
			out = append(out, map[string]any{"date": kit.Date(d), "condition": c, "notes": n})
		}
		return map[string]any{"skin_logs": out}, rows.Err()
	case "body":
		pts, err := nutrition.WeightTrendTx(ctx, tx, from)
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `SELECT measured_on, body_fat_pct::float8, waist_cm::float8 FROM body_metrics WHERE measured_on >= $1 ORDER BY measured_on`, from)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var other []map[string]any
		for rows.Next() {
			var d time.Time
			var bf, waist *float64
			if err := rows.Scan(&d, &bf, &waist); err != nil {
				return nil, err
			}
			if bf != nil || waist != nil {
				other = append(other, map[string]any{"date": kit.Date(d), "body_fat_pct": bf, "waist_cm": waist})
			}
		}
		return map[string]any{"weight": pts, "measurements": other}, rows.Err()
	}
	return nil, fmt.Errorf("%w: unknown kind %q", agent.ErrInvalidInput, kind)
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "get_recent_logs", Label: "Checking your recent logs", Kind: agent.KindRead,
			Description: "Get the user's recent logs of one kind: food (meals and daily totals vs targets), workout (sessions and weekly volume), skin (condition notes) or body (weight trend and measurements)."},
			func(ctx context.Context, env agent.ToolEnv, in recentIn) (agent.ToolResult, error) {
				days := in.Days
				if days <= 0 || days > 60 {
					days = 7
				}
				var out any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					var err error
					out, err = RecentLogsTx(ctx, tx, in.Kind, days)
					return err
				})
				return agent.ToolResult{Content: out}, err
			}),
	}
}

var _ = json.Marshal
