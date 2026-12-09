package analytics

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
	"looksmax/internal/metrics"
)

const (
	bufferSize    = 10_000
	flushEvery    = 2 * time.Second
	flushBatch    = 200
	flushTimeout  = 10 * time.Second
	maxProps      = 20
	maxPropString = 200
	maxPropDepth  = 2

	SourceServer = "server"
	SourceClient = "client"
)

// Event is one analytics event as stored in analytics_events.
type Event struct {
	UserID     *uuid.UUID
	SessionID  string
	Name       string
	Props      map[string]any
	Source     string // SourceServer | SourceClient
	OccurredAt time.Time
}

// EventSink accepts fully specified events (session id, source, timestamp). PgTracker implements it;
// the HTTP handler uses it for client events and falls back to Tracker.Track otherwise.
type EventSink interface {
	Enqueue(ev Event) bool
}

// PgTracker buffers events in memory and inserts them in batches from a background goroutine.
// Track never blocks: when the buffer is full the event is dropped and counted.
type PgTracker struct {
	db  *db.DB
	log *slog.Logger
	ch  chan Event

	mu      sync.Mutex
	closed  bool
	started bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewPgTracker creates a tracker. Call Start to begin flushing and Close on shutdown.
func NewPgTracker(database *db.DB, logger *slog.Logger) *PgTracker {
	if logger == nil {
		logger = slog.Default()
	}
	return &PgTracker{db: database, log: logger, ch: make(chan Event, bufferSize), done: make(chan struct{})}
}

// Track records a server-side event. Props are sanitized (PII-looking keys are removed).
func (t *PgTracker) Track(_ context.Context, userID *uuid.UUID, name string, props map[string]any) {
	t.Enqueue(Event{UserID: userID, Name: name, Props: props, Source: SourceServer})
}

// Enqueue adds an event to the buffer without blocking. It reports whether the event was accepted.
func (t *PgTracker) Enqueue(ev Event) bool {
	if ev.Name == "" {
		return false
	}
	if ev.Source == "" {
		ev.Source = SourceServer
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now()
	}
	if ev.UserID != nil && *ev.UserID == uuid.Nil {
		ev.UserID = nil
	}
	ev.Props = SanitizeProps(ev.Props)

	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		metrics.AnalyticsEventsDropped.WithLabelValues("closed").Inc()
		return false
	}
	select {
	case t.ch <- ev:
		metrics.AnalyticsBufferLength.Set(float64(len(t.ch)))
		return true
	default:
		metrics.AnalyticsEventsDropped.WithLabelValues("buffer_full").Inc()
		return false
	}
}

// Start launches the background batch inserter. It stops (after a final flush) when ctx is
// cancelled or Close is called. Calling Start more than once has no effect.
func (t *PgTracker) Start(ctx context.Context) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.started || t.closed {
		return
	}
	t.started = true
	ctx, t.cancel = context.WithCancel(ctx)
	go t.loop(ctx)
}

// Close stops accepting events, flushes what is buffered and waits for the inserter to exit.
func (t *PgTracker) Close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	started, cancel := t.started, t.cancel
	t.mu.Unlock()
	if !started {
		return
	}
	cancel()
	select {
	case <-t.done:
	case <-time.After(flushTimeout + time.Second):
		t.log.Warn("analytics: tracker close timed out")
	}
}

func (t *PgTracker) loop(ctx context.Context) {
	defer close(t.done)
	ticker := time.NewTicker(flushEvery)
	defer ticker.Stop()
	batch := make([]Event, 0, flushBatch)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		t.flush(batch)
		batch = batch[:0]
		metrics.AnalyticsBufferLength.Set(float64(len(t.ch)))
	}
	for {
		select {
		case ev := <-t.ch:
			batch = append(batch, ev)
			if len(batch) >= flushBatch {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-ctx.Done():
			// Drain whatever is buffered, then exit.
			for {
				select {
				case ev := <-t.ch:
					batch = append(batch, ev)
					if len(batch) >= flushBatch {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

// flush inserts a batch. Events are grouped by user: user events go through WithUserTx (the RLS
// insert policy requires user_id = the bound user), anonymous ones through WithSystemTx.
func (t *PgTracker) flush(batch []Event) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()

	groups := map[uuid.UUID][]Event{}
	for _, ev := range batch {
		key := uuid.Nil
		if ev.UserID != nil {
			key = *ev.UserID
		}
		groups[key] = append(groups[key], ev)
	}
	for uid, evs := range groups {
		insert := func(tx pgx.Tx) error { return insertEvents(ctx, tx, uid, evs) }
		var err error
		if uid == uuid.Nil {
			err = t.db.WithSystemTx(ctx, insert)
		} else {
			err = t.db.WithUserTx(ctx, uid, insert)
		}
		if err != nil {
			metrics.AnalyticsEventsDropped.WithLabelValues("insert_error").Add(float64(len(evs)))
			t.log.Warn("analytics: insert batch failed", "err", err, "events", len(evs))
			continue
		}
		for _, ev := range evs {
			metrics.AnalyticsEvents.WithLabelValues(ev.Source).Inc()
		}
	}
	metrics.AnalyticsFlushDuration.Observe(time.Since(start).Seconds())
}

// insertEvents writes events with one INSERT ... SELECT FROM unnest(...). COPY is not used because
// COPY FROM is not supported on tables with row level security.
func insertEvents(ctx context.Context, tx pgx.Tx, userID uuid.UUID, evs []Event) error {
	n := len(evs)
	sessions, names, props, sources := make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	times := make([]time.Time, n)
	for i, ev := range evs {
		sessions[i], names[i], sources[i], times[i] = ev.SessionID, ev.Name, ev.Source, ev.OccurredAt
		b, err := json.Marshal(ev.Props)
		if err != nil || ev.Props == nil {
			b = []byte("{}")
		}
		props[i] = string(b)
	}
	var uid any
	if userID != uuid.Nil {
		uid = userID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO analytics_events (user_id, session_id, name, props, source, occurred_at)
		SELECT $1::uuid, NULLIF(s, ''), n, p::jsonb, src, t
		FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::timestamptz[]) AS x(s, n, p, src, t)`,
		uid, sessions, names, props, sources, times)
	return err
}

// piiTokens are key fragments that suggest personal data or free text; such keys are dropped.
var piiTokens = map[string]bool{
	"email": true, "mail": true, "name": true, "phone": true, "mobile": true, "text": true, "content": true,
	"comment": true, "message": true, "note": true, "notes": true, "password": true, "token": true,
	"address": true, "ip": true, "body": true, "prompt": true, "query": true, "birth": true, "dob": true,
}

// piiSubstrings catch run-together keys such as "useremail".
var piiSubstrings = []string{"email", "phone", "password", "username", "fullname", "firstname", "lastname"}

// IsPIIKey reports whether a property key looks like it may carry personal data or free text.
func IsPIIKey(key string) bool {
	lower := strings.ToLower(key)
	for _, s := range piiSubstrings {
		if strings.Contains(lower, s) {
			return true
		}
	}
	for _, tok := range splitKey(key) {
		if piiTokens[tok] {
			return true
		}
	}
	return false
}

// splitKey splits snake_case, kebab-case, dotted and camelCase keys into lower-case tokens.
func splitKey(key string) []string {
	var toks []string
	var cur strings.Builder
	runes := []rune(key)
	emit := func() {
		if cur.Len() > 0 {
			toks = append(toks, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			emit()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(runes[i-1]):
			emit()
			cur.WriteRune(r)
		default:
			cur.WriteRune(r)
		}
	}
	emit()
	return toks
}

// SanitizeProps returns a copy of props without PII-looking keys, with long strings truncated,
// email-looking values removed, nesting limited and at most maxProps keys per object.
func SanitizeProps(props map[string]any) map[string]any {
	return sanitizeMap(props, 0)
}

func sanitizeMap(in map[string]any, depth int) map[string]any {
	out := make(map[string]any, min(len(in), maxProps))
	for k, v := range in {
		if len(out) >= maxProps {
			break
		}
		if k == "" || len(k) > 64 || IsPIIKey(k) {
			continue
		}
		if clean, ok := sanitizeValue(v, depth); ok {
			out[k] = clean
		}
	}
	return out
}

func sanitizeValue(v any, depth int) (any, bool) {
	switch x := v.(type) {
	case nil, bool, float64, float32, int, int32, int64, uint, uint32, uint64, json.Number:
		return x, true
	case string:
		if strings.Contains(x, "@") && strings.Contains(x, ".") {
			return nil, false // looks like an email address
		}
		if len(x) > maxPropString {
			x = strings.ToValidUTF8(x[:maxPropString], "")
		}
		return x, true
	case map[string]any:
		if depth >= maxPropDepth {
			return nil, false
		}
		return sanitizeMap(x, depth+1), true
	case []any:
		if depth >= maxPropDepth {
			return nil, false
		}
		out := make([]any, 0, min(len(x), maxProps))
		for _, e := range x {
			if len(out) >= maxProps {
				break
			}
			if c, ok := sanitizeValue(e, depth+1); ok {
				out = append(out, c)
			}
		}
		return out, true
	case []string:
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = s
		}
		return sanitizeValue(out, depth)
	case uuid.UUID:
		return x.String(), true
	case time.Time:
		return x.UTC().Format(time.RFC3339), true
	default:
		// Unknown types (structs etc.) are dropped rather than serialized blindly.
		return nil, false
	}
}
