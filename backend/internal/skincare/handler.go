package skincare

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
	"looksmax/internal/vectorsearch"
)

func (s *Service) Routes(r chi.Router) {
	r.Get("/skincare/routine", httpx.Handler(s.getRoutine))
	r.Put("/skincare/routine/{slot}", httpx.Handler(s.putRoutine))
	r.Post("/skincare/routine/generate", httpx.Handler(s.generate))
	r.Post("/skincare/check-conflicts", httpx.Handler(s.checkConflicts))
	r.Get("/skincare/actives", httpx.Handler(s.activesAutocomplete))
	r.Post("/skincare/steps/howto", httpx.Handler(s.stepHowto))
	r.Post("/skincare/products/scan", httpx.Handler(s.scan))
	r.Get("/skincare/products", httpx.Handler(s.products))
	r.Get("/skincare/products/{id}/dupes", httpx.Handler(s.dupes))
	r.Get("/skincare/logs", httpx.Handler(s.logs))
	r.Post("/skincare/logs", httpx.Handler(s.createLog))
}

func (s *Service) getRoutine(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	var rt Routine
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		rt, err = LoadRoutineTx(r.Context(), tx, uid)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, rt)
	return nil
}

func (s *Service) putRoutine(w http.ResponseWriter, r *http.Request) error {
	slot := chi.URLParam(r, "slot")
	var in struct {
		Steps []Step `json:"steps"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := ValidateSteps(slot, in.Steps); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var out struct {
		Routine
		Conflicts []Conflict `json:"conflicts"`
	}
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if err := SaveSlotTx(r.Context(), tx, uid, slot, in.Steps); err != nil {
			return err
		}
		var err error
		if out.Routine, err = LoadRoutineTx(r.Context(), tx, uid); err != nil {
			return err
		}
		steps := out.AM
		if slot == "pm" {
			steps = out.PM
		}
		out.Conflicts, err = SlotConflictsTx(r.Context(), tx, steps)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) generate(w http.ResponseWriter, r *http.Request) error {
	id, err := s.Jobs.Enqueue(r.Context(), httpx.UserID(r.Context()), JobRoutine, map[string]any{})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

// ConflictsFor checks loose ingredients and catalog products (each product is one source).
func ConflictsFor(ctx context.Context, tx pgx.Tx, ingredients []string, productIDs []uuid.UUID) ([]Conflict, error) {
	var srcs []Source
	for _, ing := range ingredients {
		if strings.TrimSpace(ing) != "" {
			srcs = append(srcs, Source{Label: strings.TrimSpace(ing), Ingredients: []string{ing}})
		}
	}
	ps, err := ProductsByID(ctx, tx, productIDs)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		srcs = append(srcs, Source{Label: strings.TrimSpace(p.Brand + " " + p.Name), Ingredients: append(kit.Clone(p.Ingredients), p.Actives...)})
	}
	return Check(srcs), nil
}

func (s *Service) checkConflicts(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Ingredients []string    `json:"ingredients"`
		ProductIDs  []uuid.UUID `json:"product_ids"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if len(in.Ingredients)+len(in.ProductIDs) < 2 || len(in.Ingredients) > 50 || len(in.ProductIDs) > 20 {
		return httpx.Validation(map[string]string{"ingredients": "provide at least two ingredients or products (max 50 / 20)"})
	}
	var out []Conflict
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = ConflictsFor(r.Context(), tx, in.Ingredients, in.ProductIDs)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"conflicts": out})
	return nil
}

func (s *Service) scan(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PhotoID uuid.UUID `json:"photo_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var id uuid.UUID
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if _, err := media.GetRowTx(r.Context(), tx, in.PhotoID); err != nil {
			return err
		}
		var err error
		id, err = s.Jobs.EnqueueTx(r.Context(), tx, uid, JobProductScan, map[string]any{"photo_id": in.PhotoID})
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

func (s *Service) products(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	cat := r.URL.Query().Get("category")
	if cat != "" && !kit.OneOf(cat, Categories...) {
		return httpx.Validation(map[string]string{"category": "invalid category"})
	}
	rx := r.URL.Query().Get("rx")
	if !kit.OneOf(rx, RxAny, RxOnly, RxExclude) {
		return httpx.Validation(map[string]string{"rx": "must be only or exclude"})
	}
	var out []Product
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.SearchProducts(r.Context(), tx, q, cat, r.URL.Query().Get("max_price_tier"), rx, kit.QueryInt(r, "limit", 30, 1, 100))
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) dupes(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var out []ProductWithSimilarity
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		out, err = s.Dupes(r.Context(), tx, id, 8)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) logs(w http.ResponseWriter, r *http.Request) error {
	out, err := s.listLogs(r.Context(), httpx.UserID(r.Context()), "true")
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) createLog(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		PhotoID   *uuid.UUID `json:"photo_id"`
		Condition int        `json:"condition"`
		Notes     string     `json:"notes"`
		Date      string     `json:"date"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	errs := kit.Errs{}
	errs.Check(in.Condition >= 1 && in.Condition <= 5, "condition", "must be 1-5")
	errs.Check(len(in.Notes) <= 2000, "notes", "max 2000 characters")
	if err := errs.Err(); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var id uuid.UUID
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		if in.PhotoID != nil {
			if _, err := media.GetRowTx(r.Context(), tx, *in.PhotoID); err != nil {
				return err
			}
		}
		date, err := kit.DateOr(in.Date, kit.LocalToday(time.Now(), profile.Timezone(r.Context(), tx)))
		if err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO skin_logs (user_id, photo_id, condition, notes, logged_on) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			uid, in.PhotoID, in.Condition, strings.TrimSpace(in.Notes), date).Scan(&id); err != nil {
			return err
		}
		return vectorsearch.UpsertDocument(r.Context(), tx, uid, "skin_log", id, SkinLogDocument(date, in.Condition, in.Notes), time.Now())
	})
	if err != nil {
		return err
	}
	logs, err := s.listLogs(r.Context(), uid, "id = $1", id)
	if err != nil {
		return err
	}
	if len(logs) == 0 {
		return errors.New("skin log not found after insert")
	}
	httpx.JSON(w, http.StatusCreated, logs[0])
	return nil
}
