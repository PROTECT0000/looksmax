package auth

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"looksmax/internal/analytics"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/metrics"
)

const refreshCookie = "lm_refresh"

type Handler struct {
	DB         *db.DB
	Tokens     *Tokens
	RefreshTTL time.Duration
	Secure     bool // set the Secure flag on cookies (production)
	Tracker    analytics.Tracker
}

// PublicRoutes are mounted without authentication.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/auth/register", httpx.Handler(h.register))
	r.Post("/auth/login", httpx.Handler(h.login))
	r.Post("/auth/refresh", httpx.Handler(h.refresh))
	r.Post("/auth/logout", httpx.Handler(h.logout))
}

// Routes are mounted behind RequireAuth.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/me", httpx.Handler(h.me))
	r.Patch("/me", httpx.Handler(h.updateMe))
}

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name,omitempty"`
	Locale      string `json:"locale,omitempty"`
}

type tokenResponse struct {
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	User        User      `json:"user"`
}

type User struct {
	ID                    uuid.UUID  `json:"id"`
	Email                 string     `json:"email"`
	DisplayName           string     `json:"display_name"`
	Locale                string     `json:"locale"`
	OnboardingStep        int        `json:"onboarding_step"`
	OnboardingCompletedAt *time.Time `json:"onboarding_completed_at"`
	CreatedAt             time.Time  `json:"created_at"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) error {
	var in credentials
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Email = strings.TrimSpace(in.Email)
	if _, err := mail.ParseAddress(in.Email); err != nil {
		return httpx.Validation(map[string]string{"email": "invalid email"})
	}
	if len(in.Password) < 8 || len(in.Password) > 200 {
		return httpx.Validation(map[string]string{"password": "must be 8-200 characters"})
	}
	if in.Locale != "id" {
		in.Locale = "en"
	}
	hash, err := argon2id.CreateHash(in.Password, argon2id.DefaultParams)
	if err != nil {
		return err
	}
	var userID uuid.UUID
	err = h.DB.WithSystemTx(r.Context(), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT auth_create_user($1, $2, $3, $4)",
			in.Email, hash, strings.TrimSpace(in.DisplayName), in.Locale).Scan(&userID)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "email_taken", "an account with this email already exists")
	}
	if err != nil {
		return err
	}
	metrics.Signups.Inc()
	h.Tracker.Track(r.Context(), &userID, analytics.EventSignup, map[string]any{"locale": in.Locale})
	return h.issue(w, r, userID, http.StatusCreated)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) error {
	var in credentials
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	invalid := httpx.NewError(http.StatusUnauthorized, "invalid_credentials", "email or password is incorrect")
	var (
		userID uuid.UUID
		hash   string
	)
	err := h.DB.WithSystemTx(r.Context(), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT id, password_hash FROM auth_find_user_by_email($1)", in.Email).Scan(&userID, &hash)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Spend comparable time to avoid user enumeration through timing.
		_, _ = argon2id.CreateHash(in.Password, argon2id.DefaultParams)
		return invalid
	}
	if err != nil {
		return err
	}
	ok, err := argon2id.ComparePasswordAndHash(in.Password, hash)
	if err != nil || !ok {
		return invalid
	}
	h.Tracker.Track(r.Context(), &userID, analytics.EventLogin, nil)
	return h.issue(w, r, userID, http.StatusOK)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(refreshCookie)
	if err != nil || c.Value == "" {
		return httpx.ErrUnauthorized
	}
	var userID *uuid.UUID
	err = h.DB.WithSystemTx(r.Context(), func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), "SELECT auth_consume_refresh_token($1)", hashToken(c.Value)).Scan(&userID)
	})
	if err != nil {
		return err
	}
	if userID == nil {
		h.clearCookie(w)
		return httpx.ErrUnauthorized
	}
	return h.issue(w, r, *userID, http.StatusOK)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(refreshCookie); err == nil && c.Value != "" {
		_ = h.DB.WithSystemTx(r.Context(), func(tx pgx.Tx) error {
			_, err := tx.Exec(r.Context(), "SELECT auth_revoke_refresh_token($1)", hashToken(c.Value))
			return err
		})
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) error {
	u, err := h.loadUser(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, u)
	return nil
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		DisplayName *string `json:"display_name"`
		Locale      *string `json:"locale"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if in.Locale != nil && *in.Locale != "en" && *in.Locale != "id" {
		return httpx.Validation(map[string]string{"locale": "must be en or id"})
	}
	uid := httpx.UserID(r.Context())
	err := h.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE users SET
			display_name = coalesce($2, display_name), locale = coalesce($3, locale), updated_at = now()
			WHERE id = $1`, uid, in.DisplayName, in.Locale)
		return err
	})
	if err != nil {
		return err
	}
	return h.me(w, r)
}

func (h *Handler) loadUser(ctx context.Context, uid uuid.UUID) (User, error) {
	var u User
	err := h.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT u.id, u.email, u.display_name, u.locale, p.onboarding_step, p.onboarding_completed_at, u.created_at
			FROM users u JOIN profiles p ON p.user_id = u.id WHERE u.id = $1`, uid).
			Scan(&u.ID, &u.Email, &u.DisplayName, &u.Locale, &u.OnboardingStep, &u.OnboardingCompletedAt, &u.CreatedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return u, httpx.ErrUnauthorized
	}
	return u, err
}

// issue creates a new access token and rotates the refresh cookie.
func (h *Handler) issue(w http.ResponseWriter, r *http.Request, userID uuid.UUID, status int) error {
	u, err := h.loadUser(r.Context(), userID)
	if err != nil {
		return err
	}
	access, exp, err := h.Tokens.IssueAccessToken(userID, u.Locale)
	if err != nil {
		return err
	}
	refresh, refreshHash, err := newRefreshToken()
	if err != nil {
		return err
	}
	refreshExp := time.Now().Add(h.RefreshTTL)
	err = h.DB.WithSystemTx(r.Context(), func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), "SELECT auth_store_refresh_token($1, $2, $3)", userID, refreshHash, refreshExp)
		return err
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: refresh, Path: "/api/auth", Expires: refreshExp,
		HttpOnly: true, Secure: h.Secure, SameSite: http.SameSiteLaxMode,
	})
	httpx.JSON(w, status, tokenResponse{AccessToken: access, ExpiresAt: exp, User: u})
	return nil
}

func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: "/api/auth", MaxAge: -1,
		HttpOnly: true, Secure: h.Secure, SameSite: http.SameSiteLaxMode,
	})
}
