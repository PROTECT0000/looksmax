// Package media stores user photos: EXIF-stripped originals plus a resized "analysis" copy that vision models
// receive. All overlay coordinates refer to the analysis copy.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // register decoder
	"io"
	"net/http"
	"time"

	"github.com/disintegration/imaging"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "golang.org/x/image/webp" // register decoder

	"looksmax/internal/ai/vision"
	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/storage"
)

const (
	MaxUploadBytes = 15 << 20
	URLTTL         = 15 * time.Minute
)

// Kinds accepted by POST /photos.
var Kinds = []string{"face_front", "face_side", "face_45", "body", "skin", "hair", "food", "product", "progress", "chat"}

// Photo is the API representation.
type Photo struct {
	ID             uuid.UUID `json:"id"`
	Kind           string    `json:"kind"`
	URL            string    `json:"url"`
	Width          int       `json:"width"`
	Height         int       `json:"height"`
	AnalysisWidth  int       `json:"analysis_width"`
	AnalysisHeight int       `json:"analysis_height"`
	TakenAt        time.Time `json:"taken_at"`
}

// Row is the stored photo record.
type Row struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	Kind           string
	StorageKey     string
	AnalysisKey    string
	Width, Height  int
	AnalysisWidth  int
	AnalysisHeight int
	TakenAt        time.Time
}

type Service struct {
	DB    *db.DB
	Store storage.Store
	Tier  vision.Tier
}

func New(database *db.DB, store storage.Store, tier vision.Tier) *Service {
	return &Service{DB: database, Store: store, Tier: tier}
}

func (s *Service) Routes(r chi.Router) {
	r.Post("/photos", httpx.Handler(s.upload))
	r.Get("/photos/{id}", httpx.Handler(s.get))
}

func (s *Service) upload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "photos must be 15 MB or smaller")
		}
		return httpx.BadRequest("expected multipart form with a file field")
	}
	defer r.MultipartForm.RemoveAll()
	kind := r.FormValue("kind")
	if !kit.OneOf(kind, Kinds...) {
		return httpx.Validation(map[string]string{"kind": "invalid photo kind"})
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return httpx.Validation(map[string]string{"file": "required"})
	}
	defer f.Close()
	if hdr.Size > MaxUploadBytes {
		return httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "photos must be 15 MB or smaller")
	}
	p, err := s.Upload(r.Context(), httpx.UserID(r.Context()), kind, f)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, p)
	return nil
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	p, err := s.Get(r.Context(), httpx.UserID(r.Context()), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

// ErrUnsupportedImage is returned for files that are not JPEG, PNG or WebP.
var ErrUnsupportedImage = httpx.NewError(http.StatusUnsupportedMediaType, "unsupported_image",
	"unsupported image format; upload JPEG, PNG or WebP (convert HEIC on the device)")

// Processed holds the re-encoded original and analysis copy.
type Processed struct {
	Original             []byte
	Analysis             []byte
	Width, Height        int
	AnalysisW, AnalysisH int
}

// Process decodes an image, applies EXIF orientation, re-encodes it as JPEG (dropping all metadata incl. GPS)
// and produces the analysis copy sized for the vision tier.
func Process(r io.Reader, tier vision.Tier) (Processed, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return Processed{}, err
	}
	if len(raw) > MaxUploadBytes {
		return Processed{}, httpx.NewError(http.StatusRequestEntityTooLarge, "file_too_large", "photos must be 15 MB or smaller")
	}
	if _, format, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil || !kit.OneOf(format, "jpeg", "png", "webp") {
		return Processed{}, ErrUnsupportedImage
	}
	img, err := imaging.Decode(bytes.NewReader(raw), imaging.AutoOrientation(true))
	if err != nil {
		return Processed{}, ErrUnsupportedImage
	}
	b := img.Bounds()
	out := Processed{Width: b.Dx(), Height: b.Dy()}
	if out.Original, err = encodeJPEG(img, 90); err != nil {
		return out, err
	}
	out.AnalysisW, out.AnalysisH = vision.ResizedSize(out.Width, out.Height, tier)
	analysis := img
	if out.AnalysisW != out.Width || out.AnalysisH != out.Height {
		analysis = imaging.Resize(img, out.AnalysisW, out.AnalysisH, imaging.Lanczos)
	}
	if out.Analysis, err = encodeJPEG(analysis, 88); err != nil {
		return out, err
	}
	return out, nil
}

func encodeJPEG(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	// Flatten transparency onto white so PNG/WebP with alpha look right as JPEG.
	bg := imaging.New(img.Bounds().Dx(), img.Bounds().Dy(), image.White.C)
	flat := imaging.Overlay(bg, img, image.Point{}, 1)
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Upload processes and stores a photo for userID.
func (s *Service) Upload(ctx context.Context, userID uuid.UUID, kind string, r io.Reader) (Photo, error) {
	p, err := Process(r, s.Tier)
	if err != nil {
		return Photo{}, err
	}
	id := uuid.New()
	prefix := storage.UserPrefix(userID.String()) + "photos/" + id.String()
	key, akey := prefix+".jpg", prefix+"_analysis.jpg"
	if err := s.Store.Put(ctx, key, bytes.NewReader(p.Original), int64(len(p.Original)), "image/jpeg"); err != nil {
		return Photo{}, fmt.Errorf("store photo: %w", err)
	}
	if err := s.Store.Put(ctx, akey, bytes.NewReader(p.Analysis), int64(len(p.Analysis)), "image/jpeg"); err != nil {
		return Photo{}, fmt.Errorf("store analysis photo: %w", err)
	}
	row := Row{ID: id, UserID: userID, Kind: kind, StorageKey: key, AnalysisKey: akey, Width: p.Width, Height: p.Height,
		AnalysisWidth: p.AnalysisW, AnalysisHeight: p.AnalysisH}
	err = s.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO photos (id, user_id, kind, storage_key, analysis_key, content_type, width, height, analysis_width, analysis_height)
			VALUES ($1, $2, $3, $4, $5, 'image/jpeg', $6, $7, $8, $9) RETURNING taken_at`,
			id, userID, kind, key, akey, p.Width, p.Height, p.AnalysisW, p.AnalysisH).Scan(&row.TakenAt)
	})
	if err != nil {
		_ = s.Store.Delete(ctx, key)
		_ = s.Store.Delete(ctx, akey)
		return Photo{}, err
	}
	return s.View(ctx, row)
}

const rowColumns = `id, user_id, kind, storage_key, coalesce(analysis_key, storage_key), width, height,
	coalesce(analysis_width, width), coalesce(analysis_height, height), taken_at`

func scanRow(row pgx.Row) (Row, error) {
	var r Row
	err := row.Scan(&r.ID, &r.UserID, &r.Kind, &r.StorageKey, &r.AnalysisKey, &r.Width, &r.Height, &r.AnalysisWidth, &r.AnalysisHeight, &r.TakenAt)
	return r, err
}

// GetRowTx loads a photo visible to the user bound to tx.
func GetRowTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Row, error) {
	r, err := scanRow(tx.QueryRow(ctx, `SELECT `+rowColumns+` FROM photos WHERE id = $1`, id))
	return r, kit.NotFound(err)
}

// ListRowsTx loads photos by ids (missing ids are skipped), keeping the input order.
func ListRowsTx(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]Row, error) {
	rows, err := tx.Query(ctx, `SELECT `+rowColumns+` FROM photos WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[uuid.UUID]Row{}
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		byID[r.ID] = r
	}
	out := make([]Row, 0, len(ids))
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// RecentRowsTx lists the user's latest photos of the given kinds.
func RecentRowsTx(ctx context.Context, tx pgx.Tx, kinds []string, limit int) ([]Row, error) {
	rows, err := tx.Query(ctx, `SELECT `+rowColumns+` FROM photos WHERE kind = ANY($1) ORDER BY taken_at DESC LIMIT $2`, kinds, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Row
	for rows.Next() {
		r, err := scanRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Get returns a photo with a fresh presigned URL.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (Photo, error) {
	var row Row
	err := s.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		var err error
		row, err = GetRowTx(ctx, tx, id)
		return err
	})
	if err != nil {
		return Photo{}, err
	}
	return s.View(ctx, row)
}

// View converts a row to the API shape with a presigned URL.
func (s *Service) View(ctx context.Context, r Row) (Photo, error) {
	url, err := s.Store.PresignGet(ctx, r.StorageKey, URLTTL)
	if err != nil {
		return Photo{}, fmt.Errorf("presign: %w", err)
	}
	return Photo{ID: r.ID, Kind: r.Kind, URL: url, Width: r.Width, Height: r.Height,
		AnalysisWidth: r.AnalysisWidth, AnalysisHeight: r.AnalysisHeight, TakenAt: r.TakenAt}, nil
}

// Views converts rows, skipping photos whose URL cannot be signed.
func (s *Service) Views(ctx context.Context, rows []Row) []Photo {
	out := make([]Photo, 0, len(rows))
	for _, r := range rows {
		if p, err := s.View(ctx, r); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// ViewByID loads and signs a photo; it returns nil when the photo does not exist.
func (s *Service) ViewByID(ctx context.Context, userID uuid.UUID, id *uuid.UUID) *Photo {
	if id == nil {
		return nil
	}
	p, err := s.Get(ctx, userID, *id)
	if err != nil {
		return nil
	}
	return &p
}

// LoadForLLM returns the analysis copy as an inline image block (Data + StorageKey) and its record.
func (s *Service) LoadForLLM(ctx context.Context, userID, photoID uuid.UUID) (llm.Image, Row, error) {
	var row Row
	err := s.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		var err error
		row, err = GetRowTx(ctx, tx, photoID)
		return err
	})
	if err != nil {
		return llm.Image{}, row, err
	}
	img, err := s.ImageForRow(ctx, row)
	return img, row, err
}

// ImageForRow reads the analysis copy of a known row.
func (s *Service) ImageForRow(ctx context.Context, row Row) (llm.Image, error) {
	data, err := s.read(ctx, row.AnalysisKey)
	if err != nil {
		return llm.Image{}, err
	}
	return llm.Image{MediaType: "image/jpeg", Data: data, StorageKey: row.AnalysisKey, Width: row.AnalysisWidth, Height: row.AnalysisHeight}, nil
}

// Hydrate fills Data for an image that was persisted with only its StorageKey.
func (s *Service) Hydrate(ctx context.Context, img *llm.Image) error {
	if len(img.Data) > 0 || img.StorageKey == "" {
		return nil
	}
	data, err := s.read(ctx, img.StorageKey)
	if err != nil {
		return err
	}
	img.Data = data
	return nil
}

func (s *Service) read(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.Store.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// CropForLLM crops a normalized [x1,y1,x2,y2] region (padded by pad) of the analysis copy.
// It returns the cropped image and the normalized crop box actually used.
func (s *Service) CropForLLM(ctx context.Context, row Row, box []float64, pad float64) (llm.Image, []float64, error) {
	if !vision.ValidBox(box) {
		return llm.Image{}, nil, httpx.Validation(map[string]string{"box": "must be [x1,y1,x2,y2] in 0..1 with x2>x1, y2>y1"})
	}
	data, err := s.read(ctx, row.AnalysisKey)
	if err != nil {
		return llm.Image{}, nil, err
	}
	img, err := imaging.Decode(bytes.NewReader(data))
	if err != nil {
		return llm.Image{}, nil, err
	}
	crop := vision.PadBox(box, pad)
	cropped, err := CropImage(img, crop)
	if err != nil {
		return llm.Image{}, nil, err
	}
	enc, err := encodeJPEG(cropped, 90)
	if err != nil {
		return llm.Image{}, nil, err
	}
	b := cropped.Bounds()
	return llm.Image{MediaType: "image/jpeg", Data: enc, Width: b.Dx(), Height: b.Dy()}, crop, nil
}

// CropImage crops img to a normalized box; the region is at least 16 px on each side.
func CropImage(img image.Image, box []float64) (image.Image, error) {
	b := img.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	rect := image.Rect(int(box[0]*w), int(box[1]*h), int(box[2]*w+0.5), int(box[3]*h+0.5)).Add(b.Min).Intersect(b)
	if rect.Dx() < 16 || rect.Dy() < 16 {
		return nil, httpx.Validation(map[string]string{"box": "region is too small"})
	}
	return imaging.Crop(img, rect), nil
}

// LoadImage reads stored image bytes by key; it matches agent.RunnerDeps.LoadImage for history replay.
func (s *Service) LoadImage(ctx context.Context, key string) ([]byte, string, error) {
	data, err := s.read(ctx, key)
	return data, "image/jpeg", err
}
