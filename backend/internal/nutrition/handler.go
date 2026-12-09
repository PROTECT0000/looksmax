package nutrition

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/onboarding/profile"
)

func (s *Service) Routes(r chi.Router) {
	r.Get("/nutrition/targets", httpx.Handler(s.getTargets))
	r.Post("/nutrition/targets/recompute", httpx.Handler(s.recompute))
	r.Get("/nutrition/day", httpx.Handler(s.day))
	r.Get("/nutrition/history", httpx.Handler(s.history))
	r.Post("/nutrition/logs/text", httpx.Handler(s.logText))
	r.Post("/nutrition/logs", httpx.Handler(s.logManual))
	r.Delete("/nutrition/logs/{id}", httpx.Handler(s.deleteLog))
	r.Get("/foods/search", httpx.Handler(s.searchFoods))
	r.Get("/nutrition/meal-plan", httpx.Handler(s.getMealPlan))
	r.Post("/nutrition/meal-plan", httpx.Handler(s.createMealPlan))
}

func (s *Service) getTargets(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var t Targets
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		t, err = s.EnsureTargets(r.Context(), tx, uid)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

func (s *Service) recompute(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Goal string `json:"goal"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	if in.Goal != "" && !kit.OneOf(in.Goal, Goals...) {
		return httpx.Validation(map[string]string{"goal": "must be lose, maintain, gain or recomp"})
	}
	uid := httpx.UserID(r.Context())
	var t Targets
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		t, err = s.RecomputeTx(r.Context(), tx, uid, in.Goal)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, t)
	return nil
}

// DayView is the GET /nutrition/day response.
type DayView struct {
	Date      kit.Date  `json:"date"`
	Targets   Targets   `json:"targets"`
	Totals    Macros    `json:"totals"`
	Remaining Macros    `json:"remaining"`
	Logs      []FoodLog `json:"logs"`
}

func (s *Service) day(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var v DayView
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		tz := profile.Timezone(r.Context(), tx)
		date, err := kit.DateOr(r.URL.Query().Get("date"), kit.LocalToday(s.now(), tz))
		if err != nil {
			return err
		}
		v.Date = kit.Date(date)
		if v.Targets, err = s.EnsureTargets(r.Context(), tx, uid); err != nil {
			return err
		}
		if v.Logs, err = LoadLogsTx(r.Context(), tx, "l.logged_on = $1", date); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	var ms []Macros
	for _, l := range v.Logs {
		ms = append(ms, l.Totals)
	}
	v.Totals = Sum(ms)
	v.Remaining = v.Targets.Macros().Sub(v.Totals).Round()
	if v.Logs == nil {
		v.Logs = []FoodLog{}
	}
	s.AttachPhotos(r.Context(), uid, v.Logs)
	httpx.JSON(w, http.StatusOK, v)
	return nil
}

type historyDay struct {
	Date kit.Date `json:"date"`
	Macros
}

func (s *Service) history(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	days := kit.QueryInt(r, "days", 30, 1, 365)
	var out struct {
		Days        []historyDay  `json:"days"`
		AverageKcal float64       `json:"average_kcal"`
		Weight      []WeightPoint `json:"weight"`
	}
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		today := kit.LocalToday(s.now(), profile.Timezone(r.Context(), tx))
		from := today.AddDate(0, 0, -(days - 1))
		totals, err := DayTotalsRangeTx(r.Context(), tx, from, today)
		if err != nil {
			return err
		}
		sum, n := 0.0, 0
		for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
			m, ok := totals[d.Format(kit.DateLayout)]
			if ok {
				sum += m.Kcal
				n++
			} else {
				m = Sum(nil)
			}
			out.Days = append(out.Days, historyDay{Date: kit.Date(d), Macros: m})
		}
		if n > 0 {
			out.AverageKcal = kit.Round1(sum / float64(n))
		}
		out.Weight, err = WeightTrendTx(r.Context(), tx, from)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func validateMeal(meal string, errs kit.Errs) {
	errs.Check(kit.OneOf(meal, Meals...), "meal", "must be breakfast, lunch, dinner or snack")
}

func (s *Service) logText(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Text string `json:"text"`
		Meal string `json:"meal"`
		Date string `json:"date"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	errs := kit.Errs{}
	in.Text = strings.TrimSpace(in.Text)
	errs.Check(in.Text != "" && len(in.Text) <= 1000, "text", "required, max 1000 characters")
	validateMeal(in.Meal, errs)
	if err := errs.Err(); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var tz string
	_ = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error { tz = profile.Timezone(r.Context(), tx); return nil })
	date, err := kit.DateOr(in.Date, kit.LocalToday(s.now(), tz))
	if err != nil {
		return err
	}
	log, err := s.LogText(r.Context(), uid, httpx.Locale(r.Context()), in.Text, in.Meal, date, tz)
	if err != nil {
		return kit.LLMError(err)
	}
	s.Tracker.Track(r.Context(), &uid, analytics.EventFoodLogged, map[string]any{"source": "text", "items": len(log.Items)})
	httpx.JSON(w, http.StatusCreated, log)
	return nil
}

func (s *Service) logManual(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Meal  string    `json:"meal"`
		Date  string    `json:"date"`
		Note  string    `json:"note"`
		Items []ItemRef `json:"items"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	errs := kit.Errs{}
	validateMeal(in.Meal, errs)
	errs.Check(len(in.Items) > 0 && len(in.Items) <= 30, "items", "1-30 items required")
	for _, it := range in.Items {
		if it.Grams < 0 || it.Grams > 3000 || (it.FoodID == nil && strings.TrimSpace(it.Name) == "") {
			errs.Add("items", "each item needs food_id or name, and grams 0-3000")
		}
	}
	if err := errs.Err(); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var log FoodLog
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		tz := profile.Timezone(r.Context(), tx)
		date, err := kit.DateOr(in.Date, kit.LocalToday(s.now(), tz))
		if err != nil {
			return err
		}
		items, unmatched, err := s.ResolveCatalogTx(r.Context(), tx, in.Items)
		if err != nil {
			return err
		}
		if len(unmatched) > 0 {
			return &httpx.APIError{Status: http.StatusUnprocessableEntity, Code: "unknown_food",
				Message: "some items did not match the food catalog; pick a food_id or use text logging", Details: unmatched}
		}
		id, err := s.CreateLogTx(r.Context(), tx, uid, tz, CreateLogInput{Meal: in.Meal, Date: date, Source: "manual", Note: in.Note, Items: items})
		if err != nil {
			return err
		}
		logs, err := LoadLogsTx(r.Context(), tx, "l.id = $1", id)
		if err == nil && len(logs) > 0 {
			log = logs[0]
		}
		return err
	})
	if err != nil {
		return err
	}
	s.Tracker.Track(r.Context(), &uid, analytics.EventFoodLogged, map[string]any{"source": "manual", "items": len(log.Items)})
	httpx.JSON(w, http.StatusCreated, log)
	return nil
}

func (s *Service) deleteLog(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error { return DeleteLogTx(r.Context(), tx, id) })
	if err != nil {
		return kit.NotFound(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) searchFoods(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	uid := httpx.UserID(r.Context())
	foods := []Food{}
	if q != "" {
		err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
			f, _, err := SearchFoods(r.Context(), tx, s.Search, q, kit.QueryInt(r, "limit", 20, 1, 50))
			if f != nil {
				foods = f
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	httpx.JSON(w, http.StatusOK, foods)
	return nil
}

func (s *Service) getMealPlan(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var mp MealPlan
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		mp, err = ActiveMealPlanTx(r.Context(), tx)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, mp)
	return nil
}

func (s *Service) createMealPlan(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	id, err := s.Jobs.Enqueue(r.Context(), uid, JobMealPlan, map[string]any{})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

var _ = time.Now
