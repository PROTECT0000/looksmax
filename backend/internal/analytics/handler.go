package analytics

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/metrics"
)

const (
	maxClientEvents   = 50
	maxSessionIDLen   = 64
	maxFeedbackLen    = 2000
	clientClockWindow = 24 * time.Hour
)

// FeedbackTargets are the AI outputs a user can rate.
var FeedbackTargets = map[string]bool{
	"message": true, "analysis": true, "plan": true, "food_scan": true, "meal_plan": true,
	"workout_program": true, "hair_recommendation": true, "agent_run": true, "product_analysis": true,
}

// Handler serves the client analytics endpoints (mounted under /api behind auth).
type Handler struct {
	DB      *db.DB
	Tracker Tracker
}

func (h *Handler) tracker() Tracker {
	if h.Tracker == nil {
		return Noop{}
	}
	return h.Tracker
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/events", httpx.Handler(h.postEvents))
	r.Post("/feedback", httpx.Handler(h.postFeedback))
}

type clientEvent struct {
	Name       string         `json:"name"`
	Props      map[string]any `json:"props,omitempty"`
	OccurredAt *time.Time     `json:"occurred_at,omitempty"`
}

type eventsRequest struct {
	SessionID string        `json:"session_id"`
	Events    []clientEvent `json:"events"`
}

// postEvents ingests a batch of allowlisted client events. Unknown event names are dropped and
// counted; client timestamps are clamped to now ± 1 day.
func (h *Handler) postEvents(w http.ResponseWriter, r *http.Request) error {
	var req eventsRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	errs := map[string]string{}
	if len(req.Events) > maxClientEvents {
		errs["events"] = "at most 50 events per request"
	}
	if len(req.SessionID) > maxSessionIDLen {
		errs["session_id"] = "at most 64 characters"
	}
	if len(errs) > 0 {
		return httpx.Validation(errs)
	}

	uid := httpx.UserID(r.Context())
	now := time.Now()
	tracker := h.tracker()
	sink, hasSink := tracker.(EventSink)
	accepted := 0
	for _, e := range req.Events {
		if !ClientEvents[e.Name] {
			metrics.AnalyticsEventsDropped.WithLabelValues("not_allowed").Inc()
			continue
		}
		at := now
		if e.OccurredAt != nil {
			at = clampTime(*e.OccurredAt, now, clientClockWindow)
		}
		if hasSink {
			if sink.Enqueue(Event{UserID: &uid, SessionID: req.SessionID, Name: e.Name, Props: e.Props, Source: SourceClient, OccurredAt: at}) {
				accepted++
			}
			continue
		}
		tracker.Track(r.Context(), &uid, e.Name, SanitizeProps(e.Props))
		accepted++
	}
	httpx.JSON(w, http.StatusAccepted, map[string]int{"accepted": accepted})
	return nil
}

func clampTime(t, now time.Time, window time.Duration) time.Time {
	if t.Before(now.Add(-window)) {
		return now.Add(-window)
	}
	if t.After(now.Add(window)) {
		return now.Add(window)
	}
	return t
}

type feedbackRequest struct {
	TargetKind string    `json:"target_kind"`
	TargetID   uuid.UUID `json:"target_id"`
	Rating     int       `json:"rating"`
	Comment    string    `json:"comment,omitempty"`
}

// postFeedback stores a thumbs up/down (one per user and target, last vote wins).
func (h *Handler) postFeedback(w http.ResponseWriter, r *http.Request) error {
	var req feedbackRequest
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	req.Comment = strings.TrimSpace(req.Comment)
	errs := map[string]string{}
	if !FeedbackTargets[req.TargetKind] {
		errs["target_kind"] = "unknown target kind"
	}
	if req.TargetID == uuid.Nil {
		errs["target_id"] = "required"
	}
	if req.Rating != -1 && req.Rating != 1 {
		errs["rating"] = "must be -1 or 1"
	}
	if utf8.RuneCountInString(req.Comment) > maxFeedbackLen {
		errs["comment"] = "too long"
	}
	if len(errs) > 0 {
		return httpx.Validation(errs)
	}

	uid := httpx.UserID(r.Context())
	err := h.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `
			INSERT INTO ai_feedback (user_id, target_kind, target_id, rating, comment)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, target_kind, target_id)
			DO UPDATE SET rating = EXCLUDED.rating, comment = EXCLUDED.comment, created_at = now()`,
			uid, req.TargetKind, req.TargetID, req.Rating, req.Comment)
		return err
	})
	if err != nil {
		return err
	}
	// The comment is free text and never goes into analytics events.
	h.tracker().Track(r.Context(), &uid, EventFeedback, map[string]any{
		"target_kind": req.TargetKind, "rating": req.Rating, "commented": req.Comment != "",
	})
	w.WriteHeader(http.StatusNoContent)
	return nil
}
