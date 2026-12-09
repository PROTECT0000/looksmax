package workout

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
	"looksmax/internal/metrics"
	"looksmax/internal/onboarding/profile"
)

func (s *Service) Routes(r chi.Router) {
	r.Get("/workout/program", httpx.Handler(s.getProgram))
	r.Post("/workout/program/generate", httpx.Handler(s.generate))
	r.Post("/workout/program/days/{day_id}/swap", httpx.Handler(s.swap))
	r.Get("/exercises", httpx.Handler(s.exercises))
	r.Get("/exercises/{id}/alternatives", httpx.Handler(s.alternatives))
	r.Post("/workout/sessions", httpx.Handler(s.startSession))
	r.Get("/workout/sessions/active", httpx.Handler(s.activeSession))
	r.Get("/workout/sessions/{id}", httpx.Handler(s.getSession))
	r.Post("/workout/sessions/{id}/sets", httpx.Handler(s.logSet))
	r.Delete("/workout/sets/{id}", httpx.Handler(s.deleteSet))
	r.Post("/workout/sessions/{id}/finish", httpx.Handler(s.finish))
	r.Get("/workout/history", httpx.Handler(s.history))
	r.Get("/workout/prs", httpx.Handler(s.prs))
}

func (s *Service) getProgram(w http.ResponseWriter, r *http.Request) error {
	var p Program
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		p, err = ActiveProgramTx(r.Context(), tx)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) generate(w http.ResponseWriter, r *http.Request) error {
	var in ProgramRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	errs := kit.Errs{}
	errs.Check(in.DaysPerWeek == 0 || (in.DaysPerWeek >= 2 && in.DaysPerWeek <= 6), "days_per_week", "must be 2-6")
	if err := errs.Err(); err != nil {
		return err
	}
	id, err := s.Jobs.Enqueue(r.Context(), httpx.UserID(r.Context()), JobProgram, in)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

func (s *Service) swap(w http.ResponseWriter, r *http.Request) error {
	dayID, err := kit.PathUUID(r, "day_id")
	if err != nil {
		return err
	}
	var in struct {
		From uuid.UUID `json:"from_exercise_id"`
		To   uuid.UUID `json:"to_exercise_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var p Program
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if err := SwapTx(r.Context(), tx, uid, dayID, in.From, in.To); err != nil {
			return err
		}
		var err error
		p, err = ActiveProgramTx(r.Context(), tx)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Service) exercises(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	var out []Exercise
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.SearchExercises(r.Context(), tx, strings.TrimSpace(q.Get("q")), splitList(q.Get("equipment")), q.Get("muscle"), q.Get("category"),
			kit.QueryInt(r, "limit", 40, 1, 100))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) alternatives(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var out []Alternative
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.Alternatives(r.Context(), tx, id, splitList(r.URL.Query().Get("equipment")), splitList(r.URL.Query().Get("injury")), 10)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ProgramDayID *uuid.UUID `json:"program_day_id"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	uid := httpx.UserID(r.Context())
	var sess Session
	created := false
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		id, isNew, err := StartSessionTx(r.Context(), tx, uid, in.ProgramDayID)
		if err != nil {
			return err
		}
		created = isNew
		sess, err = LoadSessionTx(r.Context(), tx, id)
		return err
	})
	if err != nil {
		return err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		s.Tracker.Track(r.Context(), &uid, analytics.EventWorkoutStarted, map[string]any{"source": "app"})
	}
	httpx.JSON(w, status, sess)
	return nil
}

func (s *Service) activeSession(w http.ResponseWriter, r *http.Request) error {
	var sess Session
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		id, err := ActiveSessionIDTx(r.Context(), tx)
		if err != nil {
			return err
		}
		if id == nil {
			return pgx.ErrNoRows
		}
		sess, err = LoadSessionTx(r.Context(), tx, *id)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, sess)
	return nil
}

func (s *Service) getSession(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var sess Session
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		sess, err = LoadSessionTx(r.Context(), tx, id)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, sess)
	return nil
}

func (s *Service) logSet(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in SetInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var out struct {
		Set Set `json:"set"`
		PR  *PR `json:"pr,omitempty"`
	}
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		out.Set, out.PR, err = LogSetTx(r.Context(), tx, uid, id, in)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) deleteSet(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error { return DeleteSetTx(r.Context(), tx, id) })
	if err != nil {
		return kit.NotFound(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) finish(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Notes string `json:"notes"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	uid := httpx.UserID(r.Context())
	var out struct {
		Session Session       `json:"session"`
		Summary FinishSummary `json:"summary"`
	}
	wasActive := false
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var ended *time.Time
		if err := tx.QueryRow(r.Context(), `SELECT ended_at FROM workout_sessions WHERE id = $1`, id).Scan(&ended); err != nil {
			return err
		}
		wasActive = ended == nil
		var err error
		if out.Summary, err = FinishTx(r.Context(), tx, uid, id, strings.TrimSpace(in.Notes), time.Now()); err != nil {
			return err
		}
		out.Session, err = LoadSessionTx(r.Context(), tx, id)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	if wasActive {
		metrics.WorkoutSessions.Inc()
		s.Tracker.Track(r.Context(), &uid, analytics.EventWorkoutCompleted, map[string]any{"count": out.Summary.Sets, "duration_min": out.Summary.DurationMin})
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) history(w http.ResponseWriter, r *http.Request) error {
	days := kit.QueryInt(r, "days", 56, 1, 365)
	var h History
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		h, err = HistoryRangeTx(r.Context(), tx, time.Now().AddDate(0, 0, -days), profile.Timezone(r.Context(), tx))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, h)
	return nil
}

func (s *Service) prs(w http.ResponseWriter, r *http.Request) error {
	var out []PRView
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = PRsTx(r.Context(), tx)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

var _ = errors.New
