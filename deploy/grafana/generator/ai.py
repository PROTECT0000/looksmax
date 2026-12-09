from lib import *

J = 'job="looksmax-api"'
M = 'job="looksmax-api", model=~"$model", task=~"$task"'
d = Dash("looksmax-ai", "AI and Agent", ["looksmax", "ai"], "now-24h",
         "LLM calls, cost, agent harness, tools, safety and feedback. Prometheus for live metrics, the analytics schema for traces and feedback.")
d.vars.append(query_var("model", "Model", 'label_values(looksmax_llm_requests_total{job="looksmax-api"}, model)'))
d.vars.append(query_var("task", "Task", 'label_values(looksmax_llm_requests_total{job="looksmax-api"}, task)'))

# Summary
d.row("Summary")
d.add(stat("LLM calls (range)", [prom(f'sum(increase(looksmax_llm_requests_total{{{M}}}[$__range]))')], "short", decimals=0), 4, 4)
d.add(stat("LLM error ratio", [prom(f'sum(rate(looksmax_llm_requests_total{{{M},status="error"}}[$__rate_interval])) / clamp_min(sum(rate(looksmax_llm_requests_total{{{M}}}[$__rate_interval])), 1e-9)')],
           "percentunit", thresholds=[("green", None), ("orange", 0.05), ("red", 0.1)], decimals=1), 4, 4)
d.add(stat("Cost (range)", [prom(f'sum(increase(looksmax_llm_cost_usd_total{{{M}}}[$__range]))')], "currencyUSD", decimals=2), 4, 4)
d.add(stat("Cost per hour (now)", [prom('looksmax:llm_cost_usd_total:per_hour')], "currencyUSD", decimals=3), 4, 4)
d.add(stat("Tokens per minute", [prom(f'sum(rate(looksmax_llm_tokens_total{{{M}}}[$__rate_interval])) * 60')], "short", decimals=0), 4, 4)
d.add(stat("Agent runs (range)", [prom(f'sum(increase(looksmax_agent_runs_total{{{J}}}[$__range]))')], "short", decimals=0), 4, 4)

# LLM
d.row("LLM requests")
d.add(timeseries("Requests by model and task", [prom(f'sum by (model, task) (rate(looksmax_llm_requests_total{{{M}}}[$__rate_interval]))', "{{model}} {{task}}")], "reqps"), 12, 8)
d.add(timeseries("Errors, refusals and repairs", [prom(f'sum by (status, model, task) (rate(looksmax_llm_requests_total{{{M},status!="ok"}}[$__rate_interval])) > 0', "{{status}} {{model}} {{task}}")],
                 "reqps", overrides=[override("/^error/", {"color": {"mode": "fixed", "fixedColor": "red"}}, by="byRegexp"),
                                     override("/^refusal/", {"color": {"mode": "fixed", "fixedColor": "orange"}}, by="byRegexp")]), 12, 8)
d.add(timeseries("Latency p50 / p95 by model", [
    prom(f'histogram_quantile(0.5, sum by (model, le) (rate(looksmax_llm_request_duration_seconds_bucket{{{M}}}[$__rate_interval])))', "p50 {{model}}"),
    prom(f'histogram_quantile(0.95, sum by (model, le) (rate(looksmax_llm_request_duration_seconds_bucket{{{M}}}[$__rate_interval])))', "p95 {{model}}"),
], "s"), 8, 8)
d.add(timeseries("Latency p95 by task", [prom(f'histogram_quantile(0.95, sum by (task, le) (rate(looksmax_llm_request_duration_seconds_bucket{{{M}}}[$__rate_interval])))', "{{task}}")], "s"), 8, 8)
d.add(timeseries("Time to first token p50 / p95", [
    prom(f'histogram_quantile(0.5, sum by (model, le) (rate(looksmax_llm_time_to_first_token_seconds_bucket{{{M}}}[$__rate_interval])))', "p50 {{model}}"),
    prom(f'histogram_quantile(0.95, sum by (model, le) (rate(looksmax_llm_time_to_first_token_seconds_bucket{{{M}}}[$__rate_interval])))', "p95 {{model}}"),
], "s", desc="Streaming calls only (coach chat)."), 8, 8)
d.add(timeseries("Error and refusal ratio by task", [
    prom(f'sum by (task) (rate(looksmax_llm_requests_total{{{M},status="error"}}[$__rate_interval])) / clamp_min(sum by (task) (rate(looksmax_llm_requests_total{{{M}}}[$__rate_interval])), 1e-9) > 0', "error {{task}}"),
    prom(f'sum by (task) (rate(looksmax_llm_requests_total{{{M},status="refusal"}}[$__rate_interval])) / clamp_min(sum by (task) (rate(looksmax_llm_requests_total{{{M}}}[$__rate_interval])), 1e-9) > 0', "refusal {{task}}"),
], "percentunit", thresholds=[("transparent", None), ("red", 0.1)]), 12, 8)
d.add(timeseries("Structured output repairs", [prom(f'sum by (task, outcome) (increase(looksmax_llm_structured_repairs_total{{{J}}}[$__rate_interval]))', "{{outcome}} {{task}}")], "short", bars=True, stack=True,
                 desc="Structured outputs that failed validation and needed a repair retry."), 12, 8)

# Tokens and cost
d.row("Tokens and cost")
d.add(timeseries("Tokens per minute by direction", [prom(f'sum by (direction) (rate(looksmax_llm_tokens_total{{{M}}}[$__rate_interval])) * 60', "{{direction}}")], "short", stack=True), 8, 8)
d.add(timeseries("Cost per hour by model and task", [prom(f'sum by (model, task) (rate(looksmax_llm_cost_usd_total{{{M}}}[$__rate_interval])) * 3600', "{{model}} {{task}}")], "currencyUSD", stack=True, decimals=3), 8, 8)
d.add(timeseries("Cost per day", [prom(f'sum by (model) (increase(looksmax_llm_cost_usd_total{{{M}}}[1d]))', "{{model}}")], "currencyUSD", bars=True, stack=True, decimals=2), 8, 8)
d.panels[-1]["interval"] = "1d"
d.add(timeseries("Cost per active user (daily)", [sql("""
SELECT (day::timestamp AT TIME ZONE 'UTC') AS time,
       cost_per_active_user AS "cost per active user",
       cost_per_ai_user AS "cost per AI user"
FROM analytics.ai_cost_per_active_user
WHERE $__timeFilter(day)
ORDER BY 1""")], "currencyUSD", ds=PG, decimals=4,
    desc="Daily LLM spend from llm_calls divided by daily active users (analytics views, refreshed every 15 min)."), 12, 8)
d.add(table("Usage by task and model (range)", [sql("""
SELECT task, model,
       sum(calls) AS calls, sum(errors) AS errors, sum(refusals) AS refusals,
       sum(input_tokens) AS input_tokens, sum(output_tokens) AS output_tokens,
       sum(cost_usd) AS cost_usd, round(avg(p95_latency_ms)) AS p95_latency_ms
FROM analytics.ai_usage_daily
WHERE $__timeFilter(day)
GROUP BY task, model
ORDER BY cost_usd DESC""", fmt="table")],
    overrides=[override("cost_usd", {"unit": "currencyUSD", "decimals": 4, "displayName": "Cost"}),
               override("p95_latency_ms", {"unit": "ms", "displayName": "p95 latency"}),
               override("input_tokens", {"displayName": "Input tokens"}), override("output_tokens", {"displayName": "Output tokens"})]), 12, 8)

# Agent
d.row("Agent runs")
d.add(timeseries("Runs by status", [prom(f'sum by (status) (increase(looksmax_agent_runs_total{{{J}}}[$__rate_interval]))', "{{status}}")], "short", bars=True, stack=True,
                 overrides=[override("failed", {"color": {"mode": "fixed", "fixedColor": "red"}}),
                            override("limited", {"color": {"mode": "fixed", "fixedColor": "orange"}}),
                            override("succeeded", {"color": {"mode": "fixed", "fixedColor": "green"}})]), 8, 8)
d.add(timeseries("Steps per run", [
    prom(f'sum by (profile) (rate(looksmax_agent_run_steps_sum{{{J}}}[$__rate_interval])) / clamp_min(sum by (profile) (rate(looksmax_agent_run_steps_count{{{J}}}[$__rate_interval])), 1e-9)', "avg {{profile}}"),
    prom(f'histogram_quantile(0.95, sum by (profile, le) (rate(looksmax_agent_run_steps_bucket{{{J}}}[$__rate_interval])))', "p95 {{profile}}"),
], "short", decimals=1), 8, 8)
d.add(timeseries("Run duration p50 / p95", [
    prom(f'histogram_quantile(0.5, sum by (profile, le) (rate(looksmax_agent_run_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "p50 {{profile}}"),
    prom(f'histogram_quantile(0.95, sum by (profile, le) (rate(looksmax_agent_run_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "p95 {{profile}}"),
], "s"), 8, 8)

d.row("Tools")
d.add(timeseries("Tool calls by tool", [prom(f'sum by (tool) (rate(looksmax_agent_tool_calls_total{{{J}}}[$__rate_interval]))', "{{tool}}")], "ops", stack=True), 8, 8)
d.add(timeseries("Tool errors by tool", [prom(f'sum by (tool, status) (increase(looksmax_agent_tool_calls_total{{{J},status=~"error|invalid_input|timeout"}}[$__rate_interval])) > 0', "{{status}} {{tool}}")], "short", bars=True, stack=True), 8, 8)
d.add(timeseries("Tool latency p95", [prom(f'histogram_quantile(0.95, sum by (tool, le) (rate(looksmax_agent_tool_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "{{tool}}")], "s"), 8, 8)

d.row("Safety and actions")
d.add(timeseries("Safety flags by category", [prom(f'sum by (category) (increase(looksmax_safety_flags_total{{{J}}}[$__rate_interval]))', "{{category}}")], "short", bars=True, stack=True), 8, 8)
d.add(timeseries("Pending actions by decision", [prom(f'sum by (decision) (increase(looksmax_pending_actions_total{{{J}}}[$__rate_interval]))', "{{decision}}")], "short", bars=True, stack=True,
                 overrides=[override("approved", {"color": {"mode": "fixed", "fixedColor": "green"}}),
                            override("rejected", {"color": {"mode": "fixed", "fixedColor": "red"}})]), 8, 8)
d.add(gauge("Action approval rate (range)", [prom(f'sum(increase(looksmax_pending_actions_total{{{J},decision="approved"}}[$__range])) / clamp_min(sum(increase(looksmax_pending_actions_total{{{J},decision=~"approved|rejected"}}[$__range])), 1e-9)')],
            thresholds=[("red", None), ("orange", 0.5), ("green", 0.75)],
            desc="Approved / (approved + rejected) agent-proposed actions."), 8, 8)

d.row("Retrieval")
d.add(timeseries("Embedding latency p50 / p95", [
    prom(f'histogram_quantile(0.5, sum by (model, le) (rate(looksmax_embedding_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "p50 {{model}}"),
    prom(f'histogram_quantile(0.95, sum by (model, le) (rate(looksmax_embedding_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "p95 {{model}}"),
], "s"), 12, 8)
d.add(timeseries("Vector search latency p95 by corpus", [prom(f'histogram_quantile(0.95, sum by (corpus, le) (rate(looksmax_vector_search_duration_seconds_bucket{{{J}}}[$__rate_interval])))', "{{corpus}}")], "s"), 12, 8)

d.row("Feedback and traces")
d.add(stat("Thumbs up ratio (range)", [sql("""
SELECT sum(thumbs_up)::float / nullif(sum(total), 0) AS "thumbs up"
FROM analytics.ai_feedback_daily
WHERE $__timeFilter(day)""", fmt="table")], "percentunit", ds=PG, graph=False,
           thresholds=[("red", None), ("orange", 0.6), ("green", 0.8)], decimals=1), 6, 8)
d.add(timeseries("Thumbs up ratio by output type", [sql("""
SELECT (day::timestamp AT TIME ZONE 'UTC') AS time, target_kind AS metric,
       sum(thumbs_up)::float / nullif(sum(total), 0) AS value
FROM analytics.ai_feedback_daily
WHERE $__timeFilter(day)
GROUP BY 1, 2
ORDER BY 1""")], "percentunit", ds=PG, max_=1, legend="list"), 9, 8)
d.add(barchart("Feedback votes by output type (range)", [sql("""
SELECT target_kind AS "output", sum(thumbs_up) AS "thumbs up", sum(thumbs_down) AS "thumbs down"
FROM analytics.ai_feedback_daily
WHERE $__timeFilter(day)
GROUP BY target_kind
ORDER BY sum(total) DESC""", fmt="table")], "output", stack=True), 9, 8)
d.panels[-1]["fieldConfig"]["overrides"] = [override("thumbs up", {"color": {"mode": "fixed", "fixedColor": "green"}}),
                                            override("thumbs down", {"color": {"mode": "fixed", "fixedColor": "red"}})]
d.add(table("Recent agent runs", [sql("""
SELECT created_at AS "time", profile, status, model, steps, tool_calls, tool_errors,
       tokens, cost_usd, latency_ms, safety_flags, prompt_version, id
FROM analytics.recent_agent_runs
WHERE $__timeFilter(created_at)
ORDER BY created_at DESC
LIMIT 100""", fmt="table")],
    desc="Latest agent runs from analytics.recent_agent_runs (no user ids).",
    overrides=[override("cost_usd", {"unit": "currencyUSD", "decimals": 5, "displayName": "cost"}),
               override("latency_ms", {"unit": "ms", "displayName": "latency"}),
               override("tool_errors", {"custom.cellOptions": {"type": "color-text"}, "thresholds": {"mode": "absolute", "steps": [{"color": "text", "value": None}, {"color": "red", "value": 1}]}}),
               override("status", {"custom.cellOptions": {"type": "color-text"}, "mappings": [{"type": "value", "options": {
                   "succeeded": {"color": "green", "index": 0}, "failed": {"color": "red", "index": 1},
                   "limited": {"color": "orange", "index": 2}, "running": {"color": "blue", "index": 3},
                   "cancelled": {"color": "text", "index": 4}}}]}),
               override("safety_flags", {"custom.cellOptions": {"type": "color-text"}, "color": {"mode": "fixed", "fixedColor": "orange"}}),
               override("time", {"unit": "dateTimeAsLocal"}),
               override("id", {"custom.width": 300})]), 24, 10)

d.write(out("ai-agent.json"))
