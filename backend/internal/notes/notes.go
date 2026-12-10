// Package notes is a simple private notebook. Every query runs in the owner's RLS transaction, so another
// user's note is invisible: reading, updating or deleting it by id returns 404. Notes are also indexed for
// personal (vector) search.
package notes

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/vectorsearch"
)

const (
	DocKind  = "note"
	MaxTitle = 120
	MaxBody  = 5000
)

type Service struct {
	DB     *db.DB
	Search *vectorsearch.Searcher
	Log    *slog.Logger
}

type Note struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const cols = `id, title, body, created_at, updated_at`

func (s *Service) Routes(r chi.Router) {
	r.Get("/notes", httpx.Handler(s.list))
	r.Post("/notes", httpx.Handler(s.create))
	r.Get("/notes/{id}", httpx.Handler(s.get))
	r.Patch("/notes/{id}", httpx.Handler(s.patch))
	r.Delete("/notes/{id}", httpx.Handler(s.delete))
}

type input struct {
	Title *string `json:"title"`
	Body  *string `json:"body"`
}

func (in *input) validate(creating bool) error {
	errs := kit.Errs{}
	if in.Title != nil {
		*in.Title = strings.TrimSpace(*in.Title)
		errs.Check(len([]rune(*in.Title)) <= MaxTitle, "title", "max 120 characters")
	}
	if in.Body != nil {
		*in.Body = strings.TrimSpace(*in.Body)
		errs.Check(len([]rune(*in.Body)) <= MaxBody, "body", "max 5000 characters")
	}
	if creating {
		errs.Check(deref(in.Title) != "" || deref(in.Body) != "", "body", "write a title or some text")
	}
	return errs.Err()
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func scan(row pgx.Row) (Note, error) {
	var n Note
	err := row.Scan(&n.ID, &n.Title, &n.Body, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

// docText is the text indexed for personal search.
func docText(n Note) string {
	return strings.TrimSpace(n.Title + "\n" + n.Body)
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) error {
	out := []Note{}
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT `+cols+` FROM notes ORDER BY updated_at DESC LIMIT 200`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Note, error) { return scan(row) })
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var n Note
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		n, err = scan(tx.QueryRow(r.Context(), `SELECT `+cols+` FROM notes WHERE id = $1`, id))
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, n)
	return nil
}

func (s *Service) create(w http.ResponseWriter, r *http.Request) error {
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(true); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var n Note
	err := s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		var err error
		n, err = scan(tx.QueryRow(r.Context(), `INSERT INTO notes (user_id, title, body) VALUES ($1, $2, $3) RETURNING `+cols,
			uid, deref(in.Title), deref(in.Body)))
		if err != nil {
			return err
		}
		return vectorsearch.UpsertDocument(r.Context(), tx, uid, DocKind, n.ID, docText(n), n.UpdatedAt)
	})
	if err != nil {
		return err
	}
	s.embedSoon(uid)
	httpx.JSON(w, http.StatusCreated, n)
	return nil
}

func (s *Service) patch(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(false); err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var n Note
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		// RLS hides other users' rows, so a foreign id matches nothing and yields ErrNoRows (404).
		n, err = scan(tx.QueryRow(r.Context(), `UPDATE notes SET title = coalesce($2, title), body = coalesce($3, body), updated_at = now()
			WHERE id = $1 RETURNING `+cols, id, in.Title, in.Body))
		if err != nil {
			return err
		}
		return vectorsearch.UpsertDocument(r.Context(), tx, uid, DocKind, n.ID, docText(n), n.UpdatedAt)
	})
	if err != nil {
		return kit.NotFound(err)
	}
	s.embedSoon(uid)
	httpx.JSON(w, http.StatusOK, n)
	return nil
}

func (s *Service) delete(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	err = s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM notes WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return vectorsearch.DeleteDocument(r.Context(), tx, DocKind, id)
	})
	if err != nil {
		return kit.NotFound(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// embedSoon embeds the user's new or changed documents right away instead of waiting for the periodic backfill.
func (s *Service) embedSoon(uid uuid.UUID) {
	if s.Search == nil || !s.Search.Enabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := s.Search.BackfillUser(ctx, s.DB, uid); err != nil && s.Log != nil {
			s.Log.Warn("embed notes", "user_id", uid, "err", err)
		}
	}()
}
