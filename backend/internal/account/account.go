// Package account handles account deletion: the user row (every per-user table cascades) and all stored media.
package account

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/storage"
)

type Service struct {
	DB    *db.DB
	Store storage.Store
	Log   *slog.Logger
}

func (s *Service) Routes(r chi.Router) {
	r.Delete("/me", httpx.Handler(s.delete))
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	uid := httpx.UserID(r.Context())
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Objects are removed after the rows: a failure here leaves orphaned objects (logged) but no user data in the DB.
	if err := s.Store.DeletePrefix(r.Context(), storage.UserPrefix(uid.String())); err != nil {
		s.Log.Error("delete user media", "user_id", uid, "err", err)
	}
	http.SetCookie(w, &http.Cookie{Name: "lm_refresh", Value: "", Path: "/api/auth", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
	return nil
}
