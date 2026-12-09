package analytics

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"looksmax/internal/db"
	"looksmax/internal/metrics"
)

// DefaultRefreshEvery is how often the analytics materialized views are rebuilt.
const DefaultRefreshEvery = 15 * time.Minute

// StartRefresher refreshes the analytics materialized views once immediately and then every
// `every` (DefaultRefreshEvery when <= 0) until ctx is cancelled. It returns at once; the work runs
// in a goroutine. Refreshes go through the SECURITY DEFINER function analytics_refresh(), which
// serializes concurrent callers with an advisory lock, so running several API instances is safe.
func StartRefresher(ctx context.Context, database *db.DB, every time.Duration) {
	if every <= 0 {
		every = DefaultRefreshEvery
	}
	go func() {
		RefreshOnce(ctx, database)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				RefreshOnce(ctx, database)
			}
		}
	}()
}

// RefreshOnce runs analytics_refresh() and logs how long each view took.
func RefreshOnce(ctx context.Context, database *db.DB) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	type viewTiming struct {
		name string
		ms   float64
	}
	var timings []viewTiming
	err := database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT view_name, duration_ms FROM analytics_refresh()")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var vt viewTiming
			if err := rows.Scan(&vt.name, &vt.ms); err != nil {
				return err
			}
			timings = append(timings, vt)
		}
		return rows.Err()
	})
	elapsed := time.Since(start)
	switch {
	case err != nil:
		if ctx.Err() != nil && elapsed < time.Second {
			return // shutting down
		}
		metrics.AnalyticsRefreshes.WithLabelValues("error").Inc()
		slog.Error("analytics: refresh failed", "err", err, "duration_ms", elapsed.Milliseconds())
	case len(timings) == 0:
		// Another instance holds the refresh lock.
		metrics.AnalyticsRefreshes.WithLabelValues("skipped").Inc()
		slog.Info("analytics: refresh skipped, another refresh is running")
	default:
		metrics.AnalyticsRefreshes.WithLabelValues("ok").Inc()
		metrics.AnalyticsRefreshDuration.Observe(elapsed.Seconds())
		attrs := []any{"views", len(timings), "duration_ms", elapsed.Milliseconds()}
		slowest := timings[0]
		for _, t := range timings[1:] {
			if t.ms > slowest.ms {
				slowest = t
			}
		}
		attrs = append(attrs, "slowest_view", slowest.name, "slowest_ms", int64(slowest.ms))
		slog.Info("analytics: refreshed materialized views", attrs...)
	}
}
