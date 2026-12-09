package hair

// Hairstyle try-on: the user's front photo edited by an image model (internal/imagegen) to wear a library style.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/prompts"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/imagegen"
	"looksmax/internal/jobs"
	"looksmax/internal/media"
	"looksmax/internal/onboarding/profile"
)

const (
	JobPreview = "hair_preview"
	// PreviewDailyLimit caps model-generated previews per user per UTC day (placeholder previews are free).
	PreviewDailyLimit = 10
	PhotoKindPreview  = "hair_preview"
)

// PreviewSourceKinds are photo kinds usable as the try-on source (front face shots; /me/progress stores
// new front photos as "progress").
var PreviewSourceKinds = []string{"face_front", "progress"}

var (
	ErrNoFacePhoto  = httpx.NewError(http.StatusUnprocessableEntity, "no_face_photo", "add a front face photo first")
	ErrPreviewQuota = httpx.NewError(http.StatusTooManyRequests, "preview_quota",
		fmt.Sprintf("you can create %d hairstyle previews per day, try again tomorrow", PreviewDailyLimit))
)

// Preview is a generated try-on.
type Preview struct {
	ID          uuid.UUID    `json:"id"`
	HairstyleID uuid.UUID    `json:"hairstyle_id"`
	Photo       *media.Photo `json:"photo"`
	SourcePhoto *media.Photo `json:"source_photo"`
	Provider    string       `json:"provider"`
	CreatedAt   time.Time    `json:"created_at"`
}

type previewPayload struct {
	HairstyleID   uuid.UUID `json:"hairstyle_id"`
	SourcePhotoID uuid.UUID `json:"source_photo_id"`
}

func (s *Service) editor() imagegen.Editor {
	if s.Images == nil {
		return imagegen.Placeholder{}
	}
	return s.Images
}

// PreviewQuotaExceeded reports whether a new preview from provider would exceed the daily limit.
func PreviewQuotaExceeded(provider string, usedToday int) bool {
	return provider != imagegen.ProviderPlaceholder && usedToday >= PreviewDailyLimit
}

// previewsTodayTx counts today's (UTC) model-generated previews of the user bound to tx.
func previewsTodayTx(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM hair_previews WHERE provider <> $1
		AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`, imagegen.ProviderPlaceholder).Scan(&n)
	return n, err
}

func (s *Service) checkQuotaTx(ctx context.Context, tx pgx.Tx) error {
	provider := s.editor().Name()
	if provider == imagegen.ProviderPlaceholder {
		return nil
	}
	n, err := previewsTodayTx(ctx, tx)
	if err != nil {
		return err
	}
	if PreviewQuotaExceeded(provider, n) {
		return ErrPreviewQuota
	}
	return nil
}

// sourcePhotoTx resolves the try-on source: the given photo (must be a front face shot) or the latest one.
func sourcePhotoTx(ctx context.Context, tx pgx.Tx, photoID *uuid.UUID) (media.Row, error) {
	if photoID != nil {
		row, err := media.GetRowTx(ctx, tx, *photoID)
		if err != nil {
			return row, err
		}
		if !kit.OneOf(row.Kind, PreviewSourceKinds...) {
			return row, httpx.Validation(map[string]string{"photo_id": "must be a front face photo"})
		}
		return row, nil
	}
	rows, err := media.RecentRowsTx(ctx, tx, PreviewSourceKinds, 1)
	if err != nil {
		return media.Row{}, err
	}
	if len(rows) == 0 {
		return media.Row{}, ErrNoFacePhoto
	}
	return rows[0], nil
}

// POST /hair/styles/{id}/preview {photo_id?} → {job_id}
func (s *Service) createPreview(w http.ResponseWriter, r *http.Request) error {
	styleID, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		PhotoID *uuid.UUID `json:"photo_id"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
	}
	ctx, uid := r.Context(), httpx.UserID(r.Context())
	var jobID uuid.UUID
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if hs, err := StylesByID(ctx, tx, []uuid.UUID{styleID}); err != nil {
			return err
		} else if len(hs) == 0 {
			return kit.NotFound(pgx.ErrNoRows)
		}
		src, err := sourcePhotoTx(ctx, tx, in.PhotoID)
		if err != nil {
			return err
		}
		if err := s.checkQuotaTx(ctx, tx); err != nil {
			return err
		}
		jobID, err = s.Jobs.EnqueueTx(ctx, tx, uid, JobPreview, previewPayload{HairstyleID: styleID, SourcePhotoID: src.ID})
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": jobID})
	return nil
}

// GeneratePreview is the hair_preview job handler.
func (s *Service) GeneratePreview(ctx context.Context, job jobs.Job, rep jobs.Reporter) (any, error) {
	var in previewPayload
	if err := job.Decode(&in); err != nil {
		return nil, err
	}
	uid := job.UserID
	var (
		style   Hairstyle
		src     media.Row
		texture string
	)
	err := s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		hs, err := StylesByID(ctx, tx, []uuid.UUID{in.HairstyleID})
		if err != nil {
			return err
		}
		if len(hs) == 0 {
			return jobs.Permanent(errors.New("hairstyle not found"))
		}
		style = hs[0]
		if src, err = media.GetRowTx(ctx, tx, in.SourcePhotoID); err != nil {
			return jobs.Permanent(ErrNoFacePhoto)
		}
		if err := s.checkQuotaTx(ctx, tx); err != nil {
			return jobs.Permanent(err)
		}
		if p, err := profile.Load(ctx, tx, uid); err == nil {
			texture = p.Hair.Texture
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	rep.Progress(ctx, jobs.Progress{Stage: "editing", Percent: 15})
	img, err := s.Media.ImageForRow(ctx, src)
	if err != nil {
		return nil, err
	}
	barber := strings.TrimSpace(strings.Join(nonEmpty(style.Barber.Summary, style.Barber.Top, style.Barber.Sides, style.Barber.Fade, style.Barber.Finish), "; "))
	prompt, _, err := prompts.Render("hair_preview", map[string]any{
		"Name": style.Name, "Description": style.Description, "Barber": barber, "Texture": texture,
	})
	if err != nil {
		return nil, jobs.Permanent(err)
	}
	ed := s.editor()
	res, err := ed.Edit(ctx, imagegen.EditRequest{Task: JobPreview, Prompt: prompt, Images: []imagegen.Input{{Bytes: img.Data, MIME: img.MediaType}}})
	if err != nil {
		if !imagegen.Retryable(err) {
			return nil, jobs.Permanent(err)
		}
		return nil, err
	}
	rep.Progress(ctx, jobs.Progress{Stage: "saving", Percent: 90})
	photo, err := s.Media.Upload(ctx, uid, PhotoKindPreview, bytes.NewReader(res.Bytes))
	if err != nil {
		return nil, jobs.Permanent(fmt.Errorf("store preview: %w", err))
	}
	pv := Preview{HairstyleID: style.ID, Photo: &photo, Provider: ed.Name()}
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO hair_previews (user_id, hairstyle_id, source_photo_id, photo_id, provider, model)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
			uid, style.ID, src.ID, photo.ID, pv.Provider, res.Model).Scan(&pv.ID, &pv.CreatedAt)
	})
	if err != nil {
		return nil, err
	}
	if sp, err := s.Media.View(ctx, src); err == nil {
		pv.SourcePhoto = &sp
	}
	return map[string]any{"preview": pv}, nil
}

func nonEmpty(xs ...string) []string {
	var out []string
	for _, x := range xs {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// GET /hair/previews?style_id= → {provider, previews: latest preview per style}
func (s *Service) listPreviews(w http.ResponseWriter, r *http.Request) error {
	var styleID *uuid.UUID
	if v := r.URL.Query().Get("style_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation(map[string]string{"style_id": "invalid id"})
		}
		styleID = &id
	}
	ctx := r.Context()
	type rec struct {
		Preview
		photoID, sourceID *uuid.UUID
	}
	var recs []rec
	byID := map[uuid.UUID]media.Row{}
	err := s.DB.WithUserTx(ctx, httpx.UserID(ctx), func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT ON (hairstyle_id) id, hairstyle_id, photo_id, source_photo_id, provider, created_at
			FROM hair_previews WHERE photo_id IS NOT NULL AND ($1::uuid IS NULL OR hairstyle_id = $1)
			ORDER BY hairstyle_id, created_at DESC`, styleID)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		for rows.Next() {
			var x rec
			if err := rows.Scan(&x.ID, &x.HairstyleID, &x.photoID, &x.sourceID, &x.Provider, &x.CreatedAt); err != nil {
				rows.Close()
				return err
			}
			recs = append(recs, x)
			for _, id := range []*uuid.UUID{x.photoID, x.sourceID} {
				if id != nil {
					ids = append(ids, *id)
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		prs, err := media.ListRowsTx(ctx, tx, ids)
		for _, p := range prs {
			byID[p.ID] = p
		}
		return err
	})
	if err != nil {
		return err
	}
	view := func(id *uuid.UUID) *media.Photo {
		if id == nil {
			return nil
		}
		row, ok := byID[*id]
		if !ok {
			return nil
		}
		p, err := s.Media.View(ctx, row)
		if err != nil {
			return nil
		}
		return &p
	}
	out := []Preview{}
	for _, x := range recs {
		x.Photo, x.SourcePhoto = view(x.photoID), view(x.sourceID)
		if x.Photo != nil {
			out = append(out, x.Preview)
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"provider": s.editor().Name(), "previews": out})
	return nil
}
