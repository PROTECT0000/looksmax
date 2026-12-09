package foodlens

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/nutrition"
	"looksmax/internal/onboarding/profile"
)

func (s *Service) Routes(r chi.Router) {
	r.Post("/foodlens/scans", s.scan) // SSE
	r.Get("/foodlens/scans/{id}", httpx.Handler(s.get))
	r.Post("/foodlens/scans/{id}/recalc", httpx.Handler(s.recalc))
	r.Post("/foodlens/scans/{id}/items", httpx.Handler(s.addItem))
	r.Post("/foodlens/scans/{id}/log", httpx.Handler(s.log))
}

// scan streams progress events and finishes with `done {scan}` or `error {code, message}`.
func (s *Service) scan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PhotoID uuid.UUID `json:"photo_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Error(w, r, err)
		return
	}
	uid := httpx.UserID(r.Context())
	// Validate ownership before switching to SSE so a bad id is a plain 404.
	if _, err := s.Media.Get(r.Context(), uid, in.PhotoID); err != nil {
		httpx.Error(w, r, err)
		return
	}
	sse, err := httpx.NewSSE(w)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	done := make(chan struct{})
	go func() { // keep-alive for proxies during long vision calls
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				sse.Comment("ping")
			}
		}
	}()
	scan, err := s.Run(ctx, uid, httpx.Locale(r.Context()), in.PhotoID, func(stage, msg string) {
		_ = sse.Send("progress", map[string]string{"stage": stage, "message": msg})
	})
	close(done)
	if err != nil {
		code, msg := "scan_failed", "could not analyse the photo"
		var apiErr *httpx.APIError
		if errors.As(kit.LLMError(err), &apiErr) {
			code, msg = apiErr.Code, apiErr.Message
		} else {
			s.Log.Error("food lens scan", "err", err)
		}
		_ = sse.Send("error", map[string]string{"code": code, "message": msg})
		return
	}
	_ = sse.Send("done", map[string]any{"scan": scan})
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	scan, err := s.Get(r.Context(), httpx.UserID(r.Context()), id)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, scan)
	return nil
}

func (s *Service) recalc(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Items []EditItem `json:"items"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	scan, err := s.Recalc(r.Context(), httpx.UserID(r.Context()), id, in.Items)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, scan)
	return nil
}

func (s *Service) addItem(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Box []float64 `json:"box"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	it, err := s.AddItem(r.Context(), httpx.UserID(r.Context()), httpx.Locale(r.Context()), id, in.Box)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, it)
	return nil
}

func (s *Service) log(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Meal    string     `json:"meal"`
		Date    string     `json:"date"`
		Items   []EditItem `json:"items"`
		Portion *float64   `json:"portion"` // share of the photographed food eaten, default 1
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if !kit.OneOf(in.Meal, nutrition.Meals...) {
		return httpx.Validation(map[string]string{"meal": "must be breakfast, lunch, dinner or snack"})
	}
	portion := 1.0
	if in.Portion != nil {
		portion = *in.Portion
	}
	if portion <= 0 || portion > 3 {
		return httpx.Validation(map[string]string{"portion": "must be between 0 and 3"})
	}
	var date *time.Time
	if in.Date != "" {
		d, err := kit.ParseDate(in.Date)
		if err != nil {
			return httpx.Validation(map[string]string{"date": "must be YYYY-MM-DD"})
		}
		date = &d
	}
	log, err := s.LogScan(r.Context(), httpx.UserID(r.Context()), id, in.Meal, date, in.Items, portion)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, log)
	return nil
}

type analyzeIn struct {
	PhotoID string `json:"photo_id" jsonschema:"description=Id of a photo the user attached to the conversation"`
}

// Tools returns analyze_food_photo.
func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "analyze_food_photo", Label: "Analysing your food photo", Kind: agent.KindRead, Timeout: 150 * time.Second,
			Description: "Run Food Lens on a food photo the user sent: detects each item with a box, matches the food catalog and computes calories and macros. Shows an interactive card the user can correct and save; it does NOT log the meal."},
			func(ctx context.Context, env agent.ToolEnv, in analyzeIn) (agent.ToolResult, error) {
				pid, err := uuid.Parse(in.PhotoID)
				if err != nil {
					return agent.ToolResult{}, fmt.Errorf("%w: photo_id must be a UUID", agent.ErrInvalidInput)
				}
				scan, err := s.Run(ctx, env.UserID, env.Locale, pid, nil)
				if err != nil {
					return agent.ToolResult{}, err
				}
				var items []map[string]any
				for _, it := range scan.Items {
					items = append(items, map[string]any{"name": it.Name, "grams": it.Grams, "nutrition": it.Nutrition, "estimated": it.Estimated})
				}
				content := map[string]any{"scan_id": scan.ID, "status": scan.Status, "message": scan.Message, "items": items,
					"totals": scan.Totals, "day": scan.Day, "note": "The user can correct items and save the scan from the card."}
				return agent.ToolResult{Content: content, Display: agent.Card{Kind: "food_scan", Data: scan}}, nil
			}),
	}
}

var _ = pgx.ErrNoRows
var _ = profile.Timezone
