package metrics

import (
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// poolCollector exposes pgxpool statistics. Values are read from pool.Stat() at scrape time,
// so there is no background goroutine and no drift between the pool and the exported numbers.
type poolCollector struct {
	pool *pgxpool.Pool

	acquired, idle, total, max, constructing                    *prometheus.Desc
	acquireCount, acquireSeconds, emptyAcquire, emptyWaitSecond *prometheus.Desc
	canceledAcquire, newConns, lifetimeDestroy, idleDestroy     *prometheus.Desc
}

func newPoolCollector(pool *pgxpool.Pool) *poolCollector {
	d := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc(prometheus.BuildFQName(ns, "db_pool", name), help, nil, nil)
	}
	return &poolCollector{
		pool:            pool,
		acquired:        d("acquired_conns", "Connections currently checked out of the pool."),
		idle:            d("idle_conns", "Idle connections in the pool."),
		total:           d("total_conns", "Total connections in the pool (acquired + idle + constructing)."),
		max:             d("max_conns", "Maximum pool size."),
		constructing:    d("constructing_conns", "Connections currently being established."),
		acquireCount:    d("acquire_count_total", "Successful acquires from the pool."),
		acquireSeconds:  d("acquire_duration_seconds_total", "Total time spent acquiring connections."),
		emptyAcquire:    d("empty_acquire_count_total", "Acquires that had to wait because the pool had no idle connection."),
		emptyWaitSecond: d("empty_acquire_wait_seconds_total", "Total time acquires waited for a connection when the pool was empty."),
		canceledAcquire: d("canceled_acquire_count_total", "Acquires cancelled by their context."),
		newConns:        d("new_conns_total", "Connections opened by the pool."),
		lifetimeDestroy: d("max_lifetime_destroy_total", "Connections closed because they reached max lifetime."),
		idleDestroy:     d("max_idle_destroy_total", "Connections closed because they were idle too long."),
	}
}

func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		c.acquired, c.idle, c.total, c.max, c.constructing,
		c.acquireCount, c.acquireSeconds, c.emptyAcquire, c.emptyWaitSecond,
		c.canceledAcquire, c.newConns, c.lifetimeDestroy, c.idleDestroy,
	} {
		ch <- d
	}
}

func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	g := func(d *prometheus.Desc, v float64) { ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v) }
	k := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}
	g(c.acquired, float64(s.AcquiredConns()))
	g(c.idle, float64(s.IdleConns()))
	g(c.total, float64(s.TotalConns()))
	g(c.max, float64(s.MaxConns()))
	g(c.constructing, float64(s.ConstructingConns()))
	k(c.acquireCount, float64(s.AcquireCount()))
	k(c.acquireSeconds, s.AcquireDuration().Seconds())
	k(c.emptyAcquire, float64(s.EmptyAcquireCount()))
	k(c.emptyWaitSecond, s.EmptyAcquireWaitTime().Seconds())
	k(c.canceledAcquire, float64(s.CanceledAcquireCount()))
	k(c.newConns, float64(s.NewConnsCount()))
	k(c.lifetimeDestroy, float64(s.MaxLifetimeDestroyCount()))
	k(c.idleDestroy, float64(s.MaxIdleDestroyCount()))
}

var (
	poolMu        sync.Mutex
	poolCollected *poolCollector
)

// RegisterPoolCollector exports pgxpool statistics (looksmax_db_pool_*) on Registry.
// Calling it again replaces the previously registered pool (useful in tests).
func RegisterPoolCollector(pool *pgxpool.Pool) {
	poolMu.Lock()
	defer poolMu.Unlock()
	if poolCollected != nil {
		Registry.Unregister(poolCollected)
	}
	poolCollected = newPoolCollector(pool)
	Registry.MustRegister(poolCollected)
}
