package analytics

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
)

func TestIsPIIKey(t *testing.T) {
	pii := []string{"email", "userEmail", "display_name", "firstName", "phone_number", "text", "content", "comment", "query", "full-name", "useremail"}
	safe := []string{"screen", "feature", "step", "locale", "rating", "target_kind", "module", "commented", "context_size"}
	for _, k := range pii {
		if !IsPIIKey(k) {
			t.Errorf("IsPIIKey(%q) = false, want true", k)
		}
	}
	for _, k := range safe {
		if IsPIIKey(k) {
			t.Errorf("IsPIIKey(%q) = true, want false", k)
		}
	}
}

func TestSanitizeProps(t *testing.T) {
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'a'
	}
	got := SanitizeProps(map[string]any{
		"screen": "home",
		"email":  "a@b.co",
		"ref":    "someone@example.com",
		"long":   string(long),
		"nested": map[string]any{"name": "x", "ok": 1.0, "deep": map[string]any{"deeper": map[string]any{"x": 1}}},
		"fn":     func() {},
	})
	if got["screen"] != "home" {
		t.Errorf("screen dropped: %v", got)
	}
	for _, k := range []string{"email", "ref", "fn"} {
		if _, ok := got[k]; ok {
			t.Errorf("%s should be dropped: %v", k, got)
		}
	}
	if s, _ := got["long"].(string); len(s) != maxPropString {
		t.Errorf("long string not truncated: %d", len(s))
	}
	nested, _ := got["nested"].(map[string]any)
	if _, ok := nested["name"]; ok || nested["ok"] != 1.0 {
		t.Errorf("nested not sanitized: %v", nested)
	}
	if deep, _ := nested["deep"].(map[string]any); deep == nil || deep["deeper"] != nil {
		t.Errorf("depth limit not applied: %v", nested["deep"])
	}
}

func TestClampTime(t *testing.T) {
	now := time.Now()
	if got := clampTime(now.Add(-72*time.Hour), now, 24*time.Hour); !got.Equal(now.Add(-24 * time.Hour)) {
		t.Errorf("past not clamped: %v", got)
	}
	if got := clampTime(now.Add(72*time.Hour), now, 24*time.Hour); !got.Equal(now.Add(24 * time.Hour)) {
		t.Errorf("future not clamped: %v", got)
	}
	in := now.Add(-time.Hour)
	if got := clampTime(in, now, 24*time.Hour); !got.Equal(in) {
		t.Errorf("in-range time changed: %v", got)
	}
}

func TestEnqueueDropsWhenFull(t *testing.T) {
	tr := NewPgTracker(nil, nil)
	tr.ch = make(chan Event, 1)
	if !tr.Enqueue(Event{Name: EventScreenView}) {
		t.Fatal("first event rejected")
	}
	if tr.Enqueue(Event{Name: EventScreenView}) {
		t.Fatal("second event accepted although buffer is full")
	}
	tr.Close()
	if tr.Enqueue(Event{Name: EventScreenView}) {
		t.Fatal("event accepted after Close")
	}
}

// TestPgTrackerIntegration inserts events through the real batch writer (RLS insert policy included).
func TestPgTrackerIntegration(t *testing.T) {
	ctx := context.Background()
	ownerURL := os.Getenv("TEST_DATABASE_OWNER_URL")
	if ownerURL == "" {
		ownerURL = "postgres://looksmax_owner:owner@localhost:5433/looksmax_test?sslmode=disable"
	}
	appURL := os.Getenv("TEST_DATABASE_URL")
	if appURL == "" {
		appURL = "postgres://looksmax_app:app@localhost:5433/looksmax_test?sslmode=disable"
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	owner, err := db.Open(pingCtx, ownerURL)
	if err != nil {
		t.Skipf("test database unreachable: %v", err)
	}
	defer owner.Close()
	// Serialize with other test packages that migrate the same database (see db/rls_test.go).
	conn, err := owner.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(7428002)"); err != nil {
		t.Fatal(err)
	}
	err = db.Migrate(ctx, ownerURL)
	_, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock(7428002)")
	conn.Release()
	if err != nil {
		t.Fatal(err)
	}
	app, err := db.Open(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var uid uuid.UUID
	err = app.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT auth_create_user($1, 'x', 'Tracker Test', 'en')", "tracker-"+uuid.NewString()[:8]+"@example.test").Scan(&uid)
	})
	if err != nil {
		t.Fatal(err)
	}
	session := "tracker-test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = owner.Pool.Exec(ctx, "DELETE FROM analytics_events WHERE session_id = $1", session)
		_, _ = owner.Pool.Exec(ctx, "DELETE FROM users WHERE id = $1", uid)
	}()

	tr := NewPgTracker(app, nil)
	tr.Start(ctx)
	tr.Enqueue(Event{UserID: &uid, SessionID: session, Name: EventScreenView, Source: SourceClient, Props: map[string]any{"screen": "home", "email": "x@y.z"}})
	tr.Enqueue(Event{SessionID: session, Name: EventFeatureOpened, Props: map[string]any{"feature": "foodlens"}})
	tr.Close()

	var total, withUser int
	var leaked bool
	err = owner.Pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE user_id = $2), coalesce(bool_or(props ? 'email'), false)
		FROM analytics_events WHERE session_id = $1`, session, uid).Scan(&total, &withUser, &leaked)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || withUser != 1 || leaked {
		t.Errorf("inserted total=%d withUser=%d emailLeaked=%v (want 2, 1, false)", total, withUser, leaked)
	}
}
