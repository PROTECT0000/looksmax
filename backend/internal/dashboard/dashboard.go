// Package dashboard assembles the Today screen insights (tasks, calories, macros, weight trend, workouts,
// habit grid, looks score) and stores the user's insight layout.
package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/plan"
	"looksmax/internal/workout"
)

// InsightKeys in default order.
var InsightKeys = []string{"tasks", "calories", "macros", "weight_trend", "workouts_week", "habit_grid", "looks_score"}

type Service struct {
	DB  *db.DB
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) Routes(r chi.Router) {
	r.Get("/dashboard", httpx.Handler(s.get))
	r.Put("/dashboard/layout", httpx.Handler(s.putLayout))
}

// ValidateLayout checks keys are known and unique.
func ValidateLayout(layout []string) error {
	seen := map[string]bool{}
	for _, k := range layout {
		if !kit.OneOf(k, InsightKeys...) || seen[k] {
			return httpx.Validation(map[string]string{"layout": "unknown or duplicate insight key " + k})
		}
		seen[k] = true
	}
	return nil
}

type macroPair struct {
	Target   float64 `json:"target"`
	Consumed float64 `json:"consumed"`
}

type scorePoint struct {
	Date    kit.Date `json:"date"`
	Overall float64  `json:"overall"`
}

type habitDay struct {
	Date      kit.Date `json:"date"`
	Completed int      `json:"completed"`
	Total     int      `json:"total"`
}

// Build computes the insights listed in layout.
func (s *Service) Build(ctx context.Context, tx pgx.Tx, uid uuid.UUID, layout []string) (map[string]any, error) {
	tz := profile.Timezone(ctx, tx)
	today := kit.LocalToday(s.now(), tz)
	out := map[string]any{}
	var (
		targets  *nutrition.Targets
		consumed *nutrition.Macros
	)
	loadNutrition := func() error {
		if consumed != nil {
			return nil
		}
		var err error
		if targets, err = nutrition.LatestTargets(ctx, tx); err != nil {
			return err
		}
		m, err := nutrition.DayTotalsTx(ctx, tx, today)
		consumed = &m
		return err
	}
	for _, key := range layout {
		switch key {
		case "tasks":
			v, err := plan.TodayTx(ctx, tx, today, today)
			if err != nil {
				return nil, err
			}
			out[key] = v
		case "calories":
			if err := loadNutrition(); err != nil {
				return nil, err
			}
			t := 0.0
			if targets != nil {
				t = float64(targets.Calories)
			}
			out[key] = map[string]float64{"target": t, "consumed": consumed.Kcal, "remaining": kit.Round1(t - consumed.Kcal)}
		case "macros":
			if err := loadNutrition(); err != nil {
				return nil, err
			}
			var tm nutrition.Macros
			if targets != nil {
				tm = targets.Macros()
			}
			out[key] = map[string]macroPair{"protein": {tm.ProteinG, consumed.ProteinG}, "carbs": {tm.CarbsG, consumed.CarbsG}, "fat": {tm.FatG, consumed.FatG}}
		case "weight_trend":
			pts, err := nutrition.WeightTrendTx(ctx, tx, today.AddDate(0, 0, -90))
			if err != nil {
				return nil, err
			}
			out[key] = map[string]any{"points": pts, "change_7d": Change7d(pts, today)}
		case "workouts_week":
			ws := kit.WeekStart(today)
			h, err := workout.HistoryRangeTx(ctx, tx, ws.Add(-24*time.Hour), tz)
			if err != nil {
				return nil, err
			}
			done, vol := 0, 0.0
			for _, sess := range h.Sessions {
				if !sess.Date.Time().Before(ws) {
					done++
					vol += sess.VolumeKG
				}
			}
			planned := 0
			_ = tx.QueryRow(ctx, `SELECT days_per_week FROM workout_programs WHERE status = 'active'`).Scan(&planned)
			out[key] = map[string]any{"done": done, "planned": planned, "volume_kg": kit.Round1(vol)}
		case "habit_grid":
			stats, err := plan.DayStatsTx(ctx, tx, today.AddDate(0, 0, -34), today)
			if err != nil {
				return nil, err
			}
			days := make([]habitDay, len(stats))
			for i, st := range stats {
				days[i] = habitDay{Date: kit.Date(st.Date), Completed: st.Completed, Total: st.Total}
			}
			out[key] = map[string]any{"days": days}
		case "looks_score":
			v, err := looksScore(ctx, tx, tz)
			if err != nil {
				return nil, err
			}
			out[key] = v
		}
	}
	return out, nil
}

func looksScore(ctx context.Context, tx pgx.Tx, tz string) (map[string]any, error) {
	rows, err := tx.Query(ctx, `SELECT created_at, scores FROM analyses WHERE kind = 'face' AND status = 'succeeded' AND scores IS NOT NULL ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []scorePoint{}
	var latest, potential *float64
	loc := kit.Location(tz)
	for rows.Next() {
		var at time.Time
		var raw []byte
		if err := rows.Scan(&at, &raw); err != nil {
			return nil, err
		}
		var sc map[string]float64
		if json.Unmarshal(raw, &sc) != nil {
			continue
		}
		l := at.In(loc)
		points = append(points, scorePoint{Date: kit.Date(time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)), Overall: sc["overall"]})
		o, p := sc["overall"], sc["potential"]
		latest, potential = &o, &p
	}
	return map[string]any{"points": points, "latest": latest, "potential": potential}, rows.Err()
}

// Change7d is the trend change between the latest point and the latest point at least 7 days earlier.
func Change7d(pts []nutrition.WeightPoint, today time.Time) *float64 {
	if len(pts) < 2 {
		return nil
	}
	last := pts[len(pts)-1]
	cut := last.Date.Time().AddDate(0, 0, -7)
	for i := len(pts) - 2; i >= 0; i-- {
		if !pts[i].Date.Time().After(cut) {
			v := kit.Round2(last.TrendKG - pts[i].TrendKG)
			return &v
		}
	}
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var out struct {
		Layout   []string       `json:"layout"`
		Insights map[string]any `json:"insights"`
	}
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(r.Context(), `SELECT dashboard_layout FROM profiles`).Scan(&raw); err != nil {
			return err
		}
		_ = json.Unmarshal(raw, &out.Layout)
		if len(out.Layout) == 0 || ValidateLayout(out.Layout) != nil {
			out.Layout = InsightKeys
		}
		var err error
		out.Insights, err = s.Build(r.Context(), tx, uid, out.Layout)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) putLayout(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Layout []string `json:"layout"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Layout == nil {
		in.Layout = []string{}
	}
	if err := ValidateLayout(in.Layout); err != nil {
		return err
	}
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE profiles SET dashboard_layout = $1, updated_at = now()`, kit.JSONB(in.Layout))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"layout": in.Layout})
	return nil
}
