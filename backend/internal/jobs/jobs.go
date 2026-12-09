// Package jobs is the Postgres-backed background job queue.
//
// Workers claim jobs across users with the SECURITY DEFINER function jobs_claim_next, then run each handler
// with a context bound to the job's user (llm.WithCaller + httpx.WithUser). Handlers must still do every
// per-user query inside db.WithUserTx.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/app/kit"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
	"looksmax/internal/metrics"
)

// Job is a claimed job.
type Job struct {
	ID          uuid.UUID
	UserID      uuid.UUID // uuid.Nil for system jobs
	Locale      string
	Kind        string
	Payload     json.RawMessage
	Attempts    int
	MaxAttempts int
}

// Decode unmarshals the payload.
func (j Job) Decode(v any) error {
	if len(j.Payload) == 0 {
		return nil
	}
	if err := json.Unmarshal(j.Payload, v); err != nil {
		return Permanent(fmt.Errorf("decode %s payload: %w", j.Kind, err))
	}
	return nil
}

// Progress is reported to clients polling GET /jobs/{id}.
type Progress struct {
	Stage   string `json:"stage"`
	Message string `json:"message,omitempty"`
	Percent int    `json:"percent"`
}

// Reporter lets handlers publish progress.
type Reporter interface {
	Progress(ctx context.Context, p Progress)
}

// Handler processes one job and returns its JSON-encodable result.
type Handler func(ctx context.Context, job Job, rep Reporter) (any, error)

type permanentError struct{ err error }

func (p permanentError) Error() string { return p.err.Error() }
func (p permanentError) Unwrap() error { return p.err }

// Permanent marks an error as not retryable.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err}
}

// IsPermanent reports whether err should not be retried.
func IsPermanent(err error) bool {
	var p permanentError
	if errors.As(err, &p) {
		return true
	}
	// Quota, refusals and invalid structured output will not improve on retry.
	return errors.Is(err, llm.ErrQuotaExceeded) || errors.Is(err, llm.ErrRefusal)
}

// Queue enqueues and runs jobs.
type Queue struct {
	DB     *db.DB
	Logger *slog.Logger

	mu       sync.RWMutex
	handlers map[string]Handler
	wake     chan struct{}
}

func New(database *db.DB, logger *slog.Logger) *Queue {
	if logger == nil {
		logger = slog.Default()
	}
	return &Queue{DB: database, Logger: logger, handlers: map[string]Handler{}, wake: make(chan struct{}, 1)}
}

// Register binds a job kind to its handler.
func (q *Queue) Register(kind string, h Handler) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, dup := q.handlers[kind]; dup {
		panic("jobs: duplicate handler " + kind)
	}
	q.handlers[kind] = h
}

func (q *Queue) kinds() []string {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := make([]string, 0, len(q.handlers))
	for k := range q.handlers {
		out = append(out, k)
	}
	return out
}

func (q *Queue) handler(kind string) (Handler, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	h, ok := q.handlers[kind]
	return h, ok
}

// EnqueueTx inserts a job for the user bound to tx (RLS checks user_id).
func (q *Queue) EnqueueTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, kind string, payload any) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `INSERT INTO jobs (user_id, kind, payload) VALUES ($1, $2, $3) RETURNING id`,
		userID, kind, kit.JSONB(payload)).Scan(&id)
	if err == nil {
		q.notify()
	}
	return id, err
}

// Enqueue opens a user transaction and inserts the job.
func (q *Queue) Enqueue(ctx context.Context, userID uuid.UUID, kind string, payload any) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.DB.WithUserTx(ctx, userID, func(tx pgx.Tx) error {
		var err error
		id, err = q.EnqueueTx(ctx, tx, userID, kind, payload)
		return err
	})
	return id, err
}

// EnqueueSystem inserts a job through jobs_enqueue (userID may be nil for system jobs).
func (q *Queue) EnqueueSystem(ctx context.Context, userID *uuid.UUID, kind string, payload any, runAt *time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := q.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT jobs_enqueue($1, $2, $3, $4, $5)`, userID, kind, kit.JSONB(payload), runAt, nil).Scan(&id)
	})
	if err == nil {
		q.notify()
	}
	return id, err
}

func (q *Queue) notify() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// Run starts n workers, the stale-job requeuer and the queue-depth poller; it blocks until ctx is done.
func (q *Queue) Run(ctx context.Context, n int) {
	if n <= 0 {
		n = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.worker(ctx)
		}()
	}
	wg.Add(2)
	go func() { defer wg.Done(); q.every(ctx, time.Minute, q.requeueStale) }()
	go func() { defer wg.Done(); q.every(ctx, 15*time.Second, q.pollDepth) }()
	wg.Wait()
}

func (q *Queue) every(ctx context.Context, d time.Duration, fn func(context.Context)) {
	fn(ctx)
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn(ctx)
		}
	}
}

func (q *Queue) requeueStale(ctx context.Context) {
	var n int
	err := q.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT jobs_requeue_stale($1::interval)`, "10 minutes").Scan(&n)
	})
	if err != nil && ctx.Err() == nil {
		q.Logger.Warn("requeue stale jobs", "err", err)
	} else if n > 0 {
		q.Logger.Info("requeued stale jobs", "count", n)
		q.notify()
	}
}

func (q *Queue) pollDepth(ctx context.Context) {
	err := q.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT kind, status, n FROM jobs_queue_depth()`)
		if err != nil {
			return err
		}
		defer rows.Close()
		metrics.JobQueueDepth.Reset()
		for rows.Next() {
			var kind, status string
			var n int64
			if err := rows.Scan(&kind, &status, &n); err != nil {
				return err
			}
			metrics.JobQueueDepth.WithLabelValues(kind, status).Set(float64(n))
		}
		return rows.Err()
	})
	if err != nil && ctx.Err() == nil {
		q.Logger.Warn("poll job queue depth", "err", err)
	}
}

func (q *Queue) worker(ctx context.Context) {
	idle := 500 * time.Millisecond
	for ctx.Err() == nil {
		job, ok, err := q.claim(ctx)
		if err != nil {
			if ctx.Err() == nil {
				q.Logger.Warn("claim job", "err", err)
			}
			q.sleep(ctx, 2*time.Second)
			continue
		}
		if !ok {
			q.sleep(ctx, idle)
			if idle < 3*time.Second {
				idle *= 2
			}
			continue
		}
		idle = 500 * time.Millisecond
		q.process(ctx, job)
	}
}

func (q *Queue) sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	case <-q.wake:
	}
}

func (q *Queue) claim(ctx context.Context) (Job, bool, error) {
	var j Job
	var userID *uuid.UUID
	found := false
	err := q.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, user_id, kind, payload, attempts, max_attempts FROM jobs_claim_next($1)`, q.kinds())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := rows.Scan(&j.ID, &userID, &j.Kind, &j.Payload, &j.Attempts, &j.MaxAttempts); err != nil {
				return err
			}
			found = true
		}
		return rows.Err()
	})
	if err != nil || !found {
		return j, false, err
	}
	j.Locale = "en"
	if userID != nil {
		j.UserID = *userID
		_ = q.DB.WithUserTx(ctx, j.UserID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT locale FROM users WHERE id = $1`, j.UserID).Scan(&j.Locale)
		})
	}
	return j, true, nil
}

type reporter struct {
	q  *Queue
	id uuid.UUID
}

func (r reporter) Progress(ctx context.Context, p Progress) {
	err := r.q.DB.WithSystemTx(context.WithoutCancel(ctx), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT jobs_set_progress($1, $2)`, r.id, kit.JSONB(p))
		return err
	})
	if err != nil {
		r.q.Logger.Warn("job progress", "job_id", r.id, "err", err)
	}
}

// JobContext builds the context a handler runs with for userID.
func JobContext(ctx context.Context, userID uuid.UUID, locale string) context.Context {
	if userID == uuid.Nil {
		return ctx
	}
	ctx = llm.WithCaller(ctx, llm.Caller{UserID: userID})
	return httpx.WithUser(ctx, userID, locale)
}

func (q *Queue) process(ctx context.Context, job Job) {
	start := time.Now()
	log := q.Logger.With("job_id", job.ID, "kind", job.Kind, "attempt", job.Attempts)
	h, ok := q.handler(job.Kind)
	var (
		result any
		err    error
	)
	if !ok {
		err = Permanent(fmt.Errorf("no handler for job kind %q", job.Kind))
	} else {
		result, err = q.safeRun(JobContext(ctx, job.UserID, job.Locale), h, job, reporter{q: q, id: job.ID})
	}
	metrics.JobDuration.WithLabelValues(job.Kind).Observe(time.Since(start).Seconds())

	status, errText := "succeeded", ""
	var retryAt *time.Time
	if err != nil {
		errText = publicError(err)
		if IsPermanent(err) || job.Attempts >= job.MaxAttempts || ctx.Err() != nil && !errors.Is(err, context.Canceled) {
			status = "failed"
		} else {
			status = "retry"
			t := time.Now().Add(Backoff(job.Attempts))
			retryAt = &t
		}
		if ctx.Err() != nil {
			// Shutting down: put the job back without burning an attempt's backoff.
			status = "retry"
			t := time.Now()
			retryAt = &t
		}
		log.Warn("job failed", "err", err, "next", status)
	}
	var res []byte
	if result != nil && status == "succeeded" {
		res = kit.JSONB(result)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	ferr := q.DB.WithSystemTx(finishCtx, func(tx pgx.Tx) error {
		_, err := tx.Exec(finishCtx, `SELECT jobs_finish($1, $2, $3, $4, $5)`, job.ID, status, res, nullable(errText), retryAt)
		return err
	})
	if ferr != nil {
		log.Error("finish job", "err", ferr)
	}
	metrics.JobsProcessed.WithLabelValues(job.Kind, status).Inc()
}

func (q *Queue) safeRun(ctx context.Context, h Handler, job Job, rep Reporter) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = Permanent(fmt.Errorf("panic: %v", r))
		}
	}()
	return h(ctx, job, rep)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// publicError returns a short, user-safe error string stored on the job.
func publicError(err error) string {
	switch {
	case errors.Is(err, llm.ErrQuotaExceeded):
		return "ai_quota_exceeded"
	case errors.Is(err, llm.ErrRefusal):
		return "ai_refused"
	case errors.Is(err, llm.ErrInvalidStructuredOutput):
		return "ai_invalid_output"
	}
	var apiErr *httpx.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code + ": " + apiErr.Message
	}
	return kit.Truncate(err.Error(), 300)
}

// Backoff returns the retry delay after the given attempt (30s, 60s, 120s ... capped at 30 min).
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 12 {
		attempt = 12
	}
	d := 30 * time.Second * time.Duration(math.Pow(2, float64(attempt-1)))
	if d > 30*time.Minute {
		d = 30 * time.Minute
	}
	return d
}

// View is the GET /jobs/{id} response.
type View struct {
	ID       uuid.UUID       `json:"id"`
	Kind     string          `json:"kind"`
	Status   string          `json:"status"`
	Progress json.RawMessage `json:"progress,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
	Error    *string         `json:"error,omitempty"`
}

// Routes mounts GET /jobs/{id}.
func (q *Queue) Routes(r chi.Router) {
	r.Get("/jobs/{id}", httpx.Handler(q.get))
}

func (q *Queue) get(w http.ResponseWriter, r *http.Request) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	uid := httpx.UserID(r.Context())
	var v View
	err = q.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT id, kind, status, progress, result, error FROM jobs WHERE id = $1`, id).
			Scan(&v.ID, &v.Kind, &v.Status, &v.Progress, &v.Result, &v.Error)
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, v)
	return nil
}
