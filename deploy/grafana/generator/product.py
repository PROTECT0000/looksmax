from lib import *

T = "(day::timestamp AT TIME ZONE 'UTC')"
d = Dash("looksmax-product", "Product Analytics", ["looksmax", "product"], "now-30d",
         "Engagement, onboarding, activation, retention and feature usage from the aggregated analytics schema "
         "(materialized views refreshed every 15 minutes; days are UTC).")

d.row("Engagement")
d.add(stat("DAU", [sql("SELECT dau FROM analytics.daily_active_users ORDER BY day DESC LIMIT 1", fmt="table")], ds=PG, graph=False), 4, 4)
d.add(stat("WAU", [sql("SELECT wau FROM analytics.daily_active_users ORDER BY day DESC LIMIT 1", fmt="table")], ds=PG, graph=False), 4, 4)
d.add(stat("MAU", [sql("SELECT mau FROM analytics.daily_active_users ORDER BY day DESC LIMIT 1", fmt="table")], ds=PG, graph=False), 4, 4)
d.add(stat("Stickiness (DAU / MAU)", [sql("SELECT dau::float / nullif(mau, 0) AS stickiness FROM analytics.daily_active_users ORDER BY day DESC LIMIT 1", fmt="table")],
           "percentunit", ds=PG, graph=False, decimals=1), 4, 4)
d.add(stat("Signups (range)", [sql("SELECT coalesce(sum(signups), 0) AS signups FROM analytics.signups_daily WHERE $__timeFilter(day)", fmt="table")], ds=PG, graph=False), 4, 4)
d.add(stat("Total users", [sql("SELECT total_users FROM analytics.signups_daily ORDER BY day DESC LIMIT 1", fmt="table")], ds=PG, graph=False), 4, 4)
d.add(timeseries("Active users", [sql(f"""
SELECT {T} AS time, dau AS "DAU", wau AS "WAU", mau AS "MAU"
FROM analytics.daily_active_users
WHERE $__timeFilter(day)
ORDER BY 1""")], ds=PG, decimals=0), 12, 8)
d.add(timeseries("Signups per day", [sql(f"""
SELECT {T} AS time, signups_en AS "English", signups_id AS "Indonesian"
FROM analytics.signups_daily
WHERE $__timeFilter(day)
ORDER BY 1""")], ds=PG, bars=True, stack=True, decimals=0), 12, 8)

d.row("Onboarding and activation")
d.add(bargauge("Onboarding funnel (all time)", [sql("""
SELECT CASE f.label WHEN 'signed_up' THEN 'Signed up' WHEN 'completed' THEN 'Completed'
                    ELSE 'Step ' || f.step END AS "step",
       f.users
FROM analytics.onboarding_funnel f
ORDER BY f.step""", fmt="table")], fields="/^users$/",
    desc="Users who reached each onboarding step (profile progress or onboarding_step_completed events)."), 8, 9)
d.add(stat("Activation rate (range)", [sql("""
SELECT sum(activated)::float / nullif(sum(signups), 0) AS "activation rate"
FROM analytics.activation
WHERE $__timeFilter(cohort_day)""", fmt="table")], "percentunit", ds=PG, graph=False, decimals=1,
           thresholds=[("red", None), ("orange", 0.3), ("green", 0.6)],
           desc="Share of new users whose baseline report was ready within 1 day of signup."), 4, 9)
d.add(timeseries("Activation by signup day", [sql("""
SELECT (cohort_day::timestamp AT TIME ZONE 'UTC') AS time, activation_rate AS "activated within 1 day"
FROM analytics.activation
WHERE $__timeFilter(cohort_day)
ORDER BY 1""")], "percentunit", ds=PG, max_=1, legend="list"), 12, 9)

d.row("Retention")
pct = {"unit": "percentunit", "decimals": 1, "custom.cellOptions": {"type": "color-background", "mode": "gradient"},
       "color": {"mode": "continuous-RdYlGr"}, "min": 0, "max": 0.6}
d.add(table("Retention by weekly signup cohort", [sql("""
SELECT cohort_week AS "cohort (week of)", users AS "users",
       d1_rate AS "D1", d7_rate AS "D7", d30_rate AS "D30",
       d1_retained AS "D1 users", d7_retained AS "D7 users", d30_retained AS "D30 users"
FROM analytics.retention_cohorts
ORDER BY cohort_week DESC""", fmt="table")],
    desc="D1 = active the day after signup; D7 = active on days 7-13; D30 = active on days 30-36. Empty cells: cohort too young.",
    overrides=[override("D1", pct), override("D7", pct), override("D30", pct),
               override("cohort (week of)", {"unit": "time:YYYY-MM-DD"})]), 24, 9)

d.row("Feature usage")
d.add(timeseries("Events per day by name", [sql(f"""
SELECT {T} AS time, name AS metric, sum(events) AS value
FROM analytics.feature_usage_daily
WHERE $__timeFilter(day)
GROUP BY 1, 2
ORDER BY 1""")], ds=PG, decimals=0, legend="table", calcs=("sum", "max"), placement="right"), 14, 9)
d.add(table("Top screens and features (range)", [sql("""
SELECT name AS "event", nullif(feature, '') AS "screen / feature",
       max(users) AS "peak daily users", sum(events) AS "events"
FROM analytics.feature_usage_daily
WHERE $__timeFilter(day) AND name IN ('screen_view', 'feature_opened', 'workout_started', 'food_scan',
                                      'coach_message', 'personal_search', 'product_scanned', 'analysis_completed')
GROUP BY 1, 2
ORDER BY 4 DESC
LIMIT 25""", fmt="table")],
    overrides=[override("events", {"custom.cellOptions": {"type": "gauge", "mode": "basic"}, "color": {"mode": "continuous-BlPu"}})]), 10, 9)

d.row("Daily plan")
d.add(timeseries("Task completion rate by module", [sql(f"""
SELECT {T} AS time, module AS metric, completed::float / nullif(scheduled, 0) AS value
FROM analytics.task_completion_daily
WHERE $__timeFilter(day) AND scheduled > 0
ORDER BY 1""")], "percentunit", ds=PG, max_=1, legend="list"), 14, 8)
d.add(bargauge("Completion rate by module (range)", [sql("""
SELECT module, sum(completed)::float / nullif(sum(scheduled), 0) AS rate
FROM analytics.task_completion_daily
WHERE $__timeFilter(day)
GROUP BY module
HAVING sum(scheduled) > 0
ORDER BY rate DESC""", fmt="table")], "percentunit", fields="/^rate$/", color="continuous-RdYlGr"), 10, 8)
d.panels[-1]["fieldConfig"]["defaults"]["max"] = 1
d.add(barchart("Current streak distribution", [sql("""
SELECT bucket AS "streak (days)", users
FROM analytics.streak_distribution
ORDER BY bucket_order""", fmt="table")], "streak (days)",
    desc="Consecutive days with at least one completed task, ending today or yesterday."), 12, 8)
d.add(piechart("Users by language", [sql("""
SELECT CASE locale WHEN 'en' THEN 'English' WHEN 'id' THEN 'Indonesian' ELSE locale END AS "language", users
FROM analytics.locale_split
ORDER BY users DESC""", fmt="table")]), 6, 8)
d.add(piechart("Active users (30 days) by language", [sql("""
SELECT CASE locale WHEN 'en' THEN 'English' WHEN 'id' THEN 'Indonesian' ELSE locale END AS "language", active_30d AS "active"
FROM analytics.locale_split
ORDER BY active_30d DESC""", fmt="table")]), 6, 8)

d.row("Workouts and nutrition")
d.add(timeseries("Workouts per week", [sql("""
SELECT (week::timestamp AT TIME ZONE 'UTC') AS time, sessions AS "sessions", completed_sessions AS "completed", users AS "users"
FROM analytics.workouts_weekly
WHERE $__timeFilter(week)
ORDER BY 1""")], ds=PG, bars=True, decimals=0), 12, 8)
d.add(timeseries("Sessions per training user", [sql("""
SELECT (week::timestamp AT TIME ZONE 'UTC') AS time, sessions_per_user AS "sessions per user", avg_duration_min AS "avg duration (min)"
FROM analytics.workouts_weekly
WHERE $__timeFilter(week)
ORDER BY 1""")], ds=PG, decimals=1), 12, 8)
d.add(timeseries("Food Lens scans by outcome", [sql(f"""
SELECT {T} AS time, logged AS "logged", ready AS "ready (not logged)", rejected AS "rejected", failed AS "failed"
FROM analytics.foodlens_daily
WHERE $__timeFilter(day)
ORDER BY 1""")], ds=PG, bars=True, stack=True, decimals=0,
    overrides=[override("failed", {"color": {"mode": "fixed", "fixedColor": "red"}}),
               override("rejected", {"color": {"mode": "fixed", "fixedColor": "orange"}}),
               override("logged", {"color": {"mode": "fixed", "fixedColor": "green"}})]), 12, 8)
d.add(timeseries("Food Lens estimate accuracy", [sql(f"""
SELECT {T} AS time, kcal_accuracy AS "kcal accuracy", avg_kcal_correction AS "avg correction", log_rate AS "scan to log rate"
FROM analytics.foodlens_daily
WHERE $__timeFilter(day)
ORDER BY 1""")], "percentunit", ds=PG, legend="list",
    desc="kcal accuracy = 1 - mean(|final - AI| / AI) over logged photo items. Correction near 0 means users kept the AI estimate."), 12, 8)

d.write(out("product-analytics.json"))
