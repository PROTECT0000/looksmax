package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"looksmax/internal/httpx"
)

type fakeSink struct{ events []Event }

func (f *fakeSink) Track(context.Context, *uuid.UUID, string, map[string]any) {}
func (f *fakeSink) Enqueue(ev Event) bool {
	f.events = append(f.events, ev)
	return true
}

func serve(t *testing.T, h *Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	h.Routes(r)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req = req.WithContext(httpx.WithUser(req.Context(), uuid.New(), "en"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestPostEvents(t *testing.T) {
	sink := &fakeSink{}
	h := &Handler{Tracker: sink}
	old := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
	body := fmt.Sprintf(`{"session_id":"s1","events":[
		{"name":"screen_view","props":{"screen":"home","email":"a@b.c"},"occurred_at":%q},
		{"name":"signup"},
		{"name":"feature_opened","props":{"feature":"foodlens"}}]}`, old)
	rec := serve(t, h, "/events", body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var out map[string]int
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out["accepted"] != 2 || len(sink.events) != 2 {
		t.Fatalf("accepted %v, sink %d (want 2: signup is not a client event)", out, len(sink.events))
	}
	ev := sink.events[0]
	if ev.Source != SourceClient || ev.SessionID != "s1" || ev.UserID == nil {
		t.Errorf("event metadata wrong: %+v", ev)
	}
	if time.Since(ev.OccurredAt) > 24*time.Hour+time.Minute {
		t.Errorf("occurred_at not clamped: %v", ev.OccurredAt)
	}
}

func TestPostEventsLimits(t *testing.T) {
	h := &Handler{Tracker: &fakeSink{}}
	many := strings.Repeat(`{"name":"screen_view"},`, 51)
	if rec := serve(t, h, "/events", `{"events":[`+strings.TrimSuffix(many, ",")+`]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("51 events: status %d", rec.Code)
	}
	long := strings.Repeat("x", 65)
	if rec := serve(t, h, "/events", `{"session_id":"`+long+`","events":[]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("long session id: status %d", rec.Code)
	}
}

func TestPostFeedbackValidation(t *testing.T) {
	h := &Handler{}
	for _, body := range []string{
		`{"target_kind":"nope","target_id":"` + uuid.NewString() + `","rating":1}`,
		`{"target_kind":"message","target_id":"` + uuid.NewString() + `","rating":0}`,
		`{"target_kind":"message","target_id":"00000000-0000-0000-0000-000000000000","rating":1}`,
	} {
		if rec := serve(t, h, "/feedback", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d", body, rec.Code)
		}
	}
}
