from lib import *

J = 'job="looksmax-api"'
R = 'job="looksmax-api", route=~"$route"'
d = Dash("looksmax-backend", "Backend Overview", ["looksmax", "backend"], "now-6h",
         "API traffic, latency, runtime, database pool and background jobs. Source: Prometheus (looksmax-api job).")
d.vars.append(query_var("route", "Route", 'label_values(looksmax_http_requests_total{job="looksmax-api"}, route)'))

# Summary
d.row("Summary")
d.add(stat("Requests per second", [prom(f'sum(rate(looksmax_http_requests_total{{{J}}}[$__rate_interval]))')],
           "reqps", decimals=2), 4, 4)
d.add(stat("Error rate (5xx)", [prom(f'sum(rate(looksmax_http_requests_total{{{J},status=~"5.."}}[$__rate_interval])) / clamp_min(sum(rate(looksmax_http_requests_total{{{J}}}[$__rate_interval])), 1e-9)')],
           "percentunit", thresholds=[("green", None), ("orange", 0.01), ("red", 0.05)], decimals=2), 4, 4)
d.add(stat("p95 latency", [prom(f'histogram_quantile(0.95, sum by (le) (rate(looksmax_http_request_duration_seconds_bucket{{{J},route!~"/healthz|unmatched|/api/coach/.*/messages|/api/foodlens/scans"}}[$__rate_interval])))')],
           "s", thresholds=[("green", None), ("orange", 1), ("red", 2)], desc="Excludes health checks and long-lived SSE streams."), 4, 4)
d.add(stat("In-flight requests", [prom(f'sum(looksmax_http_requests_in_flight{{{J}}})')], "short"), 4, 4)
d.add(stat("Uptime", [prom(f'time() - max(process_start_time_seconds{{{J}}})')], "s", graph=False, decimals=0), 4, 4)
d.add(stat("API target", [prom(f'max(up{{{J}}})')], "short", graph=False, thresholds=[("red", None), ("green", 1)],
           color_mode="background", text_mode="value"), 4, 4)
d.panels[-1]["fieldConfig"]["defaults"]["mappings"] = [{"type": "value", "options": {"0": {"text": "DOWN"}, "1": {"text": "UP"}}}]
d.panels[-1]["fieldConfig"]["defaults"]["noValue"] = "DOWN"

# Traffic
d.row("Traffic")
d.add(timeseries("Requests per second by route", [prom(f'sum by (route, method) (rate(looksmax_http_requests_total{{{R}}}[$__rate_interval]))', "{{method}} {{route}}")], "reqps"), 12, 9)
d.add(timeseries("Responses by status class", [prom(f'sum by (class) (label_replace(rate(looksmax_http_requests_total{{{R}}}[$__rate_interval]), "class", "${{1}}xx", "status", "([0-9]).."))', "{{class}}")],
                 "reqps", stack=True, overrides=[override("5xx", {"color": {"mode": "fixed", "fixedColor": "red"}}),
                                                 override("4xx", {"color": {"mode": "fixed", "fixedColor": "orange"}}),
                                                 override("2xx", {"color": {"mode": "fixed", "fixedColor": "green"}})]), 12, 9)
d.add(timeseries("Error rate (5xx) by route", [prom(f'sum by (route) (rate(looksmax_http_requests_total{{{R},status=~"5.."}}[$__rate_interval])) / clamp_min(sum by (route) (rate(looksmax_http_requests_total{{{R}}}[$__rate_interval])), 1e-9) > 0', "{{route}}")],
                 "percentunit", thresholds=[("transparent", None), ("red", 0.05)]), 12, 8)
d.add(timeseries("Client errors (4xx) by route", [prom(f'sum by (route, status) (rate(looksmax_http_requests_total{{{R},status=~"4.."}}[$__rate_interval])) > 0', "{{status}} {{route}}")], "reqps"), 12, 8)

# Latency
d.row("Latency")
for q, name in (("0.50", "p50"), ("0.95", "p95"), ("0.99", "p99")):
    d.add(timeseries(f"{name} latency by route", [prom(f'histogram_quantile({q}, sum by (route, le) (rate(looksmax_http_request_duration_seconds_bucket{{{R}}}[$__rate_interval])))', "{{route}}")],
                     "s", thresholds=[("transparent", None), ("red", 2)] if name == "p95" else None), 8, 9)
d.add(timeseries("Latency percentiles (all routes)", [
    prom(f'histogram_quantile(0.50, sum by (le) (rate(looksmax_http_request_duration_seconds_bucket{{{R}}}[$__rate_interval])))', "p50"),
    prom(f'histogram_quantile(0.95, sum by (le) (rate(looksmax_http_request_duration_seconds_bucket{{{R}}}[$__rate_interval])))', "p95"),
    prom(f'histogram_quantile(0.99, sum by (le) (rate(looksmax_http_request_duration_seconds_bucket{{{R}}}[$__rate_interval])))', "p99"),
], "s"), 12, 8)
d.add(timeseries("In-flight requests", [prom(f'sum(looksmax_http_requests_in_flight{{{J}}})', "in flight")], "short"), 12, 8)

# Process
d.row("Process")
d.add(timeseries("Process CPU", [prom(f'rate(process_cpu_seconds_total{{{J}}}[$__rate_interval])', "cpu {{instance}}")], "percentunit",
                 desc="CPU time used by the API process; 100% = one full core."), 8, 8)
d.add(timeseries("Process memory", [
    prom(f'process_resident_memory_bytes{{{J}}}', "resident (RSS)"),
    prom('looksmax:api_memory_limit_bytes', "memory budget"),
    prom(f'go_memstats_sys_bytes{{{J}}}', "Go runtime (sys)"),
], "bytes", overrides=[override("memory budget", {"custom.lineStyle": {"fill": "dash", "dash": [10, 10]},
                                                  "color": {"mode": "fixed", "fixedColor": "red"}, "custom.fillOpacity": 0})],
    desc="RSS against the budget in looksmax:api_memory_limit_bytes (ProcessMemoryHigh alerts at 85%)."), 8, 8)
d.add(timeseries("Goroutines", [prom(f'go_goroutines{{{J}}}', "goroutines"), prom(f'go_threads{{{J}}}', "OS threads")], "short"), 8, 8)
d.add(timeseries("Heap", [
    prom(f'go_memstats_heap_alloc_bytes{{{J}}}', "heap alloc"),
    prom(f'go_memstats_heap_inuse_bytes{{{J}}}', "heap in use"),
    prom(f'go_memstats_next_gc_bytes{{{J}}}', "next GC target"),
], "bytes"), 8, 8)
d.add(timeseries("GC pause", [
    prom(f'rate(go_gc_duration_seconds_sum{{{J}}}[$__rate_interval]) / clamp_min(rate(go_gc_duration_seconds_count{{{J}}}[$__rate_interval]), 1e-9)', "avg pause"),
    prom(f'max(go_gc_duration_seconds{{{J},quantile="1"}})', "max pause"),
], "s"), 8, 8)
d.add(timeseries("Allocation rate", [
    prom(f'rate(go_memstats_alloc_bytes_total{{{J}}}[$__rate_interval])', "allocated bytes/s"),
], "Bps"), 8, 8)

# DB pool
d.row("Database pool")
d.add(timeseries("Connections", [
    prom(f'looksmax_db_pool_acquired_conns{{{J}}}', "acquired"),
    prom(f'looksmax_db_pool_idle_conns{{{J}}}', "idle"),
    prom(f'looksmax_db_pool_total_conns{{{J}}}', "total"),
    prom(f'looksmax_db_pool_max_conns{{{J}}}', "max"),
], "short", overrides=[override("max", {"custom.lineStyle": {"fill": "dash", "dash": [10, 10]}, "custom.fillOpacity": 0})]), 8, 8)
d.add(timeseries("Acquires", [
    prom(f'rate(looksmax_db_pool_acquire_count_total{{{J}}}[$__rate_interval])', "acquires/s"),
    prom(f'rate(looksmax_db_pool_empty_acquire_count_total{{{J}}}[$__rate_interval])', "waited (pool empty)/s"),
    prom(f'rate(looksmax_db_pool_canceled_acquire_count_total{{{J}}}[$__rate_interval])', "cancelled/s"),
], "ops"), 8, 8)
d.add(timeseries("Acquire wait time", [
    prom(f'rate(looksmax_db_pool_acquire_duration_seconds_total{{{J}}}[$__rate_interval]) / clamp_min(rate(looksmax_db_pool_acquire_count_total{{{J}}}[$__rate_interval]), 1e-9)', "avg acquire"),
    prom(f'rate(looksmax_db_pool_empty_acquire_wait_seconds_total{{{J}}}[$__rate_interval]) / clamp_min(rate(looksmax_db_pool_empty_acquire_count_total{{{J}}}[$__rate_interval]), 1e-9)', "avg wait when empty"),
], "s"), 8, 8)

# Jobs
d.row("Background jobs")
d.add(timeseries("Queue depth", [prom(f'sum by (kind, status) (looksmax_job_queue_depth{{{J}}})', "{{status}} {{kind}}")], "short",
                 thresholds=[("transparent", None), ("red", 100)]), 8, 8)
d.add(timeseries("Throughput", [prom(f'sum by (kind, status) (rate(looksmax_jobs_processed_total{{{J}}}[$__rate_interval]))', "{{status}} {{kind}}")], "ops", stack=True), 8, 8)
d.add(timeseries("Failures", [prom(f'sum by (kind) (increase(looksmax_jobs_processed_total{{{J},status="failed"}}[$__rate_interval]))', "{{kind}}")], "short", bars=True), 8, 8)
d.add(timeseries("Job duration p95", [prom(f'histogram_quantile(0.95, sum by (kind, le) (rate(looksmax_job_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "{{kind}}")], "s"), 12, 8)
d.add(timeseries("Analytics pipeline", [
    prom(f'sum by (source) (rate(looksmax_analytics_events_total{{{J}}}[$__rate_interval]))', "ingested {{source}}"),
    prom(f'sum by (reason) (rate(looksmax_analytics_events_dropped_total{{{J}}}[$__rate_interval]))', "dropped {{reason}}"),
], "ops", desc="Product analytics events written to analytics_events, and events dropped by reason."), 12, 8)

# Product signals
d.row("Product signals")
d.add(timeseries("Food Lens scans by outcome", [prom(f'sum by (status) (increase(looksmax_foodlens_scans_total{{{J}}}[$__rate_interval]))', "{{status}}")],
                 "short", bars=True, stack=True), 8, 8)
d.add(timeseries("Food Lens kcal correction (median)", [prom(f'histogram_quantile(0.5, sum by (le) (rate(looksmax_foodlens_kcal_correction_ratio_bucket{{{J}}}[$__rate_interval])))', "median |final-ai|/ai")],
                 "percentunit", desc="How much users change AI kcal estimates before logging. Lower is better."), 8, 8)
d.add(timeseries("Signups, onboardings, workouts", [
    prom(f'sum(increase(looksmax_signups_total{{{J}}}[$__rate_interval]))', "signups"),
    prom(f'sum(increase(looksmax_onboarding_completed_total{{{J}}}[$__rate_interval]))', "onboardings completed"),
    prom(f'sum(increase(looksmax_workout_sessions_total{{{J}}}[$__rate_interval]))', "workout sessions"),
], "short", bars=True), 8, 8)
d.add(timeseries("Tasks completed by module", [prom(f'sum by (module) (increase(looksmax_tasks_completed_total{{{J}}}[$__rate_interval]))', "{{module}}")], "short", bars=True, stack=True), 24, 7)

d.write(out("backend-overview.json"))
