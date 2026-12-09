from lib import *

N = 'job="node-exporter"'
C = 'name!="", container_label_com_docker_compose_project=~"$project"'
FALLBACK_ID = 'id=~"/docker/.+|/system.slice/docker-.+"'
PGF = 'datname=~"$database"'

d = Dash("looksmax-infra", "Infrastructure", ["looksmax", "infrastructure"], "now-6h",
         "Host (node-exporter), containers (cAdvisor) and Postgres (postgres-exporter). On Docker Desktop / OrbStack "
         "the host is the Linux VM that runs the containers.")
d.vars.append(query_var("project", "Compose project",
                        'label_values(container_last_seen, container_label_com_docker_compose_project)', default="looksmax"))
d.vars.append(query_var("database", "Database", 'label_values(pg_stat_database_xact_commit, datname)', default="looksmax",
                        regex="/^(?!template).*/"))


def container_query(metric_expr_named, metric_expr_fallback):
    """Named containers first; fall back to cgroup ids when cAdvisor cannot resolve container names."""
    return [prom(metric_expr_named, "{{name}}"),
            prom(f'({metric_expr_fallback}) unless on() (count(container_last_seen{{name!=""}}) > 0)', "{{id}}")]


# Host
d.row("Host")
d.add(stat("CPU usage", [prom(f'1 - avg(rate(node_cpu_seconds_total{{{N},mode="idle"}}[$__rate_interval]))')], "percentunit",
           thresholds=[("green", None), ("orange", 0.7), ("red", 0.9)], decimals=1), 4, 4)
d.add(stat("Memory usage", [prom(f'1 - sum(node_memory_MemAvailable_bytes{{{N}}}) / sum(node_memory_MemTotal_bytes{{{N}}})')], "percentunit",
           thresholds=[("green", None), ("orange", 0.75), ("red", 0.9)], decimals=1), 4, 4)
d.add(stat("Root disk usage", [prom(f'1 - max(node_filesystem_avail_bytes{{{N},mountpoint="/"}}) / max(node_filesystem_size_bytes{{{N},mountpoint="/"}})')], "percentunit",
           thresholds=[("green", None), ("orange", 0.8), ("red", 0.9)], decimals=1), 4, 4)
d.add(stat("CPU cores", [prom(f'count(count by (cpu) (node_cpu_seconds_total{{{N}}}))')], "short", graph=False), 4, 4)
d.add(stat("Total memory", [prom(f'sum(node_memory_MemTotal_bytes{{{N}}})')], "bytes", graph=False), 4, 4)
d.add(stat("Load (1m)", [prom(f'node_load1{{{N}}}')], "short", decimals=2), 4, 4)
d.add(timeseries("Host CPU by mode", [prom(f'sum by (mode) (rate(node_cpu_seconds_total{{{N},mode!="idle"}}[$__rate_interval])) / scalar(count(count by (cpu) (node_cpu_seconds_total{{{N}}})))', "{{mode}}")],
                 "percentunit", stack=True, max_=1), 12, 8)
d.add(timeseries("Host memory", [
    prom(f'node_memory_MemTotal_bytes{{{N}}} - node_memory_MemAvailable_bytes{{{N}}}', "used"),
    prom(f'node_memory_Cached_bytes{{{N}}} + node_memory_Buffers_bytes{{{N}}}', "cache + buffers"),
    prom(f'node_memory_MemTotal_bytes{{{N}}}', "total"),
    prom(f'node_memory_SwapTotal_bytes{{{N}}} - node_memory_SwapFree_bytes{{{N}}}', "swap used"),
], "bytes", overrides=[override("total", {"custom.lineStyle": {"fill": "dash", "dash": [10, 10]}, "custom.fillOpacity": 0})]), 12, 8)
d.add(timeseries("Load average", [prom(f'node_load1{{{N}}}', "1m"), prom(f'node_load5{{{N}}}', "5m"), prom(f'node_load15{{{N}}}', "15m")], "short"), 8, 8)
d.add(timeseries("Disk usage by mount", [prom(f'1 - node_filesystem_avail_bytes{{{N},fstype!~"tmpfs|ramfs|squashfs|overlay|nsfs|fuse.*"}} / node_filesystem_size_bytes{{{N},fstype!~"tmpfs|ramfs|squashfs|overlay|nsfs|fuse.*"}}', "{{mountpoint}}")],
                 "percentunit", max_=1, legend="list"), 8, 8)
d.add(timeseries("Disk I/O", [
    prom(f'sum by (device) (rate(node_disk_read_bytes_total{{{N}}}[$__rate_interval]))', "read {{device}}"),
    prom(f'-sum by (device) (rate(node_disk_written_bytes_total{{{N}}}[$__rate_interval]))', "write {{device}}"),
], "Bps", min0=False, desc="Reads above zero, writes below."), 8, 8)
d.add(timeseries("Network traffic", [
    prom(f'sum by (device) (rate(node_network_receive_bytes_total{{{N},device!~"lo|veth.*|br-.*|docker.*|\\\\..*"}}[$__rate_interval]))', "rx {{device}}"),
    prom(f'-sum by (device) (rate(node_network_transmit_bytes_total{{{N},device!~"lo|veth.*|br-.*|docker.*|\\\\..*"}}[$__rate_interval]))', "tx {{device}}"),
], "Bps", min0=False, desc="Received above zero, transmitted below."), 24, 8)

# Containers
d.row("Containers")
d.add(timeseries("CPU by container", container_query(
    f'sum by (name) (rate(container_cpu_usage_seconds_total{{{C}}}[$__rate_interval]))',
    f'sum by (id) (rate(container_cpu_usage_seconds_total{{{FALLBACK_ID}}}[$__rate_interval]))'),
    "percentunit", desc="CPU time per container; 100% = one core. Falls back to cgroup ids when container names are unavailable."), 12, 9)
d.add(timeseries("Memory by container (working set)", container_query(
    f'sum by (name) (container_memory_working_set_bytes{{{C}}})',
    f'sum by (id) (container_memory_working_set_bytes{{{FALLBACK_ID}}})'), "bytes"), 12, 9)
d.add(timeseries("Network by container", [
    prom(f'sum by (name) (rate(container_network_receive_bytes_total{{{C}}}[$__rate_interval]))', "rx {{name}}"),
    prom(f'-sum by (name) (rate(container_network_transmit_bytes_total{{{C}}}[$__rate_interval]))', "tx {{name}}"),
], "Bps", min0=False), 12, 8)
d.add(table("Container resources", [
    prom(f'sum by (name) (rate(container_cpu_usage_seconds_total{{{C}}}[5m]))', instant=True, fmt="table"),
    prom(f'sum by (name) (container_memory_working_set_bytes{{{C}}})', instant=True, fmt="table"),
    prom(f'sum by (name) (container_spec_memory_limit_bytes{{{C}}})', instant=True, fmt="table"),
], ds=PROM, transformations=[
    {"id": "merge", "options": {}},
    {"id": "organize", "options": {"excludeByName": {"Time": True},
                                   "renameByName": {"name": "Container", "Value #A": "CPU", "Value #B": "Memory", "Value #C": "Memory limit"}}},
], overrides=[override("CPU", {"unit": "percentunit", "decimals": 1, "custom.cellOptions": {"type": "gauge", "mode": "basic"}, "max": 1}),
              override("Memory", {"unit": "bytes"}),
              override("Memory limit", {"unit": "bytes", "noValue": "none", "mappings": [{"type": "value", "options": {"0": {"text": "none"}}}]})],
   sort=[{"displayName": "Memory", "desc": True}]), 12, 8)

# Postgres
d.row("Postgres")
d.add(stat("Postgres", [prom('max(pg_up)')], "short", graph=False, thresholds=[("red", None), ("green", 1)], color_mode="background", text_mode="value"), 4, 4)
d.panels[-1]["fieldConfig"]["defaults"]["mappings"] = [{"type": "value", "options": {"0": {"text": "DOWN"}, "1": {"text": "UP"}}}]
d.panels[-1]["fieldConfig"]["defaults"]["noValue"] = "DOWN"
d.add(stat("Connections", [prom('sum(pg_stat_activity_count)')], "short"), 4, 4)
d.add(stat("Max connections", [prom('max(pg_settings_max_connections)')], "short", graph=False), 4, 4)
d.add(stat("Cache hit ratio", [prom(f'sum(rate(pg_stat_database_blks_hit{{{PGF}}}[$__rate_interval])) / clamp_min(sum(rate(pg_stat_database_blks_hit{{{PGF}}}[$__rate_interval])) + sum(rate(pg_stat_database_blks_read{{{PGF}}}[$__rate_interval])), 1e-9)')],
           "percentunit", thresholds=[("red", None), ("orange", 0.9), ("green", 0.99)], decimals=2), 4, 4)
d.add(stat("Database size", [prom(f'sum(pg_database_size_bytes{{{PGF}}})')], "bytes"), 4, 4)
d.add(stat("Longest transaction", [prom('max(pg_stat_activity_max_tx_duration)')], "s", thresholds=[("green", None), ("orange", 60), ("red", 300)]), 4, 4)
d.add(timeseries("Connections by state", [prom('sum by (datname, state) (pg_stat_activity_count{datname!=""}) > 0', "{{datname}} {{state}}")], "short", stack=True), 12, 8)
d.add(timeseries("Transactions per second", [
    prom(f'sum by (datname) (rate(pg_stat_database_xact_commit{{{PGF}}}[$__rate_interval]))', "commit {{datname}}"),
    prom(f'sum by (datname) (rate(pg_stat_database_xact_rollback{{{PGF}}}[$__rate_interval]))', "rollback {{datname}}"),
], "ops"), 12, 8)
d.add(timeseries("Cache hit ratio", [prom(f'sum by (datname) (rate(pg_stat_database_blks_hit{{{PGF}}}[$__rate_interval])) / clamp_min(sum by (datname) (rate(pg_stat_database_blks_hit{{{PGF}}}[$__rate_interval]) + rate(pg_stat_database_blks_read{{{PGF}}}[$__rate_interval])), 1e-9)', "{{datname}}")],
                 "percentunit", min0=False, max_=1), 8, 8)
d.add(timeseries("Rows", [
    prom(f'sum(rate(pg_stat_database_tup_fetched{{{PGF}}}[$__rate_interval]))', "fetched"),
    prom(f'sum(rate(pg_stat_database_tup_inserted{{{PGF}}}[$__rate_interval]))', "inserted"),
    prom(f'sum(rate(pg_stat_database_tup_updated{{{PGF}}}[$__rate_interval]))', "updated"),
    prom(f'sum(rate(pg_stat_database_tup_deleted{{{PGF}}}[$__rate_interval]))', "deleted"),
], "rowsps"), 8, 8)
d.add(timeseries("Database size", [prom('pg_database_size_bytes{datname!~"template.*"}', "{{datname}}")], "bytes", min0=False), 8, 8)
d.add(timeseries("Long-running transactions", [
    prom('max(pg_stat_activity_max_tx_duration{datname!=""}) by (datname)', "longest tx {{datname}}"),
    prom('max(pg_long_running_transactions_oldest_timestamp_seconds)', "oldest transaction over 5 min"),
], "s", desc="Slow query statistics need pg_stat_statements in shared_preload_libraries, which the dev Postgres does not load; the longest open transaction is shown instead."), 12, 8)
d.add(timeseries("Deadlocks, conflicts and temp files", [
    prom(f'sum(increase(pg_stat_database_deadlocks{{{PGF}}}[$__rate_interval]))', "deadlocks"),
    prom(f'sum(increase(pg_stat_database_conflicts{{{PGF}}}[$__rate_interval]))', "conflicts"),
    prom(f'sum(rate(pg_stat_database_temp_bytes{{{PGF}}}[$__rate_interval]))', "temp bytes/s"),
], "short"), 12, 8)

d.write(out("infrastructure.json"))
