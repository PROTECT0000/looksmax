package metrics

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRegisterPoolCollector(t *testing.T) {
	// pgxpool does not connect until a connection is acquired, so no database is needed.
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db?pool_max_conns=7")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	RegisterPoolCollector(pool)
	RegisterPoolCollector(pool) // re-registering must not panic

	families, err := Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]float64{}
	for _, f := range families {
		for _, m := range f.GetMetric() {
			switch {
			case m.GetGauge() != nil:
				found[f.GetName()] = m.GetGauge().GetValue()
			case m.GetCounter() != nil:
				found[f.GetName()] = m.GetCounter().GetValue()
			}
		}
	}
	if found["looksmax_db_pool_max_conns"] != 7 {
		t.Errorf("max_conns = %v, want 7", found["looksmax_db_pool_max_conns"])
	}
	for _, name := range []string{"looksmax_db_pool_acquired_conns", "looksmax_db_pool_idle_conns", "looksmax_db_pool_total_conns",
		"looksmax_db_pool_acquire_count_total", "looksmax_db_pool_acquire_duration_seconds_total",
		"looksmax_db_pool_empty_acquire_count_total", "looksmax_db_pool_empty_acquire_wait_seconds_total"} {
		if _, ok := found[name]; !ok {
			t.Errorf("metric %s not exported", name)
		}
	}
}
