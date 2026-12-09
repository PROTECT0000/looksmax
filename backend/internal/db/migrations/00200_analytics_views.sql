-- +goose Up
-- +goose StatementBegin

-- Product analytics read model for Grafana (looksmax_analytics role).
--
-- Rules:
--   * Everything in schema "analytics" is aggregated and free of PII: no emails, names, free text or user ids.
--   * Materialized views have a UNIQUE index so analytics_refresh() can REFRESH ... CONCURRENTLY.
--   * Days are UTC calendar days.
--   * Views here are owned by looksmax_owner (BYPASSRLS), so they aggregate across users by design.
--     Never grant looksmax_app access to this schema or to analytics_private.

SET LOCAL TimeZone = 'UTC';

-- Private helpers (not granted to anyone): per-user building blocks that must not be exposed directly.
CREATE SCHEMA analytics_private;
REVOKE ALL ON SCHEMA analytics_private FROM PUBLIC;

CREATE FUNCTION analytics_private.utc_day(timestamptz) RETURNS date
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT ($1 AT TIME ZONE 'UTC')::date $$;

CREATE FUNCTION analytics_private.utc_today() RETURNS date
    LANGUAGE sql STABLE PARALLEL SAFE
AS $$ SELECT (now() AT TIME ZONE 'UTC')::date $$;

CREATE FUNCTION analytics_private.utc_week(timestamptz) RETURNS date
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
AS $$ SELECT date_trunc('week', $1 AT TIME ZONE 'UTC')::date $$;

-- A user is "active" on a day when they did anything meaningful: any tracked event (login, screen view, ...)
-- or a write to one of the core modules.
CREATE VIEW analytics_private.user_activity_days AS
SELECT DISTINCT user_id, day FROM (
    SELECT user_id, analytics_private.utc_day(occurred_at) AS day FROM public.analytics_events WHERE user_id IS NOT NULL
    UNION ALL
    SELECT user_id, analytics_private.utc_day(created_at) FROM public.task_completions
    UNION ALL
    SELECT user_id, analytics_private.utc_day(created_at) FROM public.food_logs
    UNION ALL
    SELECT user_id, analytics_private.utc_day(created_at) FROM public.food_scans
    UNION ALL
    SELECT user_id, analytics_private.utc_day(started_at) FROM public.workout_sessions
    UNION ALL
    SELECT user_id, analytics_private.utc_day(created_at) FROM public.messages WHERE role = 'user'
    UNION ALL
    SELECT user_id, analytics_private.utc_day(created_at) FROM public.analyses
) a;

-- ---------------------------------------------------------------------------
-- Engagement
-- ---------------------------------------------------------------------------

-- DAU / WAU / MAU for the last 180 days (rolling 7- and 30-day windows ending on "day").
CREATE MATERIALIZED VIEW analytics.daily_active_users AS
WITH days AS (
    SELECT generate_series(analytics_private.utc_today() - 179, analytics_private.utc_today(), interval '1 day')::date AS day
)
SELECT d.day,
       count(DISTINCT a.user_id) FILTER (WHERE a.day = d.day)    AS dau,
       count(DISTINCT a.user_id) FILTER (WHERE a.day > d.day - 7) AS wau,
       count(DISTINCT a.user_id)                                  AS mau
FROM days d
LEFT JOIN analytics_private.user_activity_days a ON a.day > d.day - 30 AND a.day <= d.day
GROUP BY d.day;
CREATE UNIQUE INDEX daily_active_users_day ON analytics.daily_active_users (day);

CREATE MATERIALIZED VIEW analytics.signups_daily AS
WITH days AS (
    SELECT generate_series(analytics_private.utc_today() - 179, analytics_private.utc_today(), interval '1 day')::date AS day
), per_day AS (
    SELECT d.day,
           count(u.id)                                  AS signups,
           count(u.id) FILTER (WHERE u.locale = 'en')   AS signups_en,
           count(u.id) FILTER (WHERE u.locale = 'id')   AS signups_id
    FROM days d
    LEFT JOIN public.users u ON analytics_private.utc_day(u.created_at) = d.day
    GROUP BY d.day
)
SELECT p.day, p.signups, p.signups_en, p.signups_id,
       (SELECT count(*) FROM public.users u WHERE analytics_private.utc_day(u.created_at) < analytics_private.utc_today() - 179)
           + sum(p.signups) OVER (ORDER BY p.day) AS total_users
FROM per_day p;
CREATE UNIQUE INDEX signups_daily_day ON analytics.signups_daily (day);

-- Users reaching each onboarding step. A step counts as reached from either the profile's saved step or an
-- onboarding_step_completed event with props.step; completing onboarding implies every step.
CREATE MATERIALIZED VIEW analytics.onboarding_funnel AS
WITH ev AS (
    SELECT user_id, max((props ->> 'step')::int) AS max_step
    FROM public.analytics_events
    WHERE name = 'onboarding_step_completed' AND user_id IS NOT NULL AND props ->> 'step' ~ '^[0-9]{1,3}$'
    GROUP BY user_id
), reach AS (
    SELECT u.id,
           greatest(coalesce(p.onboarding_step, 0), coalesce(ev.max_step, 0)) AS step,
           p.onboarding_completed_at IS NOT NULL                              AS completed
    FROM public.users u
    LEFT JOIN public.profiles p ON p.user_id = u.id
    LEFT JOIN ev ON ev.user_id = u.id
), steps AS (
    SELECT generate_series(1, greatest(7, coalesce((SELECT max(step) FROM reach), 0))) AS step
), funnel AS (
    SELECT 0 AS step, 'signed_up' AS label, count(*) AS users FROM reach
    UNION ALL
    SELECT s.step, 'step_' || s.step, count(r.id) FILTER (WHERE r.step >= s.step OR r.completed)
    FROM steps s LEFT JOIN reach r ON true
    GROUP BY s.step
    UNION ALL
    SELECT 1000, 'completed', count(*) FILTER (WHERE completed) FROM reach
)
SELECT f.step, f.label, f.users,
       round(f.users::numeric / nullif((SELECT count(*) FROM reach), 0), 4) AS pct_of_signups
FROM funnel f;
CREATE UNIQUE INDEX onboarding_funnel_step ON analytics.onboarding_funnel (step);

-- Activation: the baseline report was ready within 1 day of signup (event or succeeded baseline analysis).
CREATE MATERIALIZED VIEW analytics.activation AS
WITH ready AS (
    SELECT user_id, min(occurred_at) AS at FROM public.analytics_events
    WHERE name = 'baseline_report_ready' AND user_id IS NOT NULL GROUP BY user_id
    UNION ALL
    SELECT user_id, min(coalesce(completed_at, created_at)) FROM public.analyses
    WHERE kind = 'baseline' AND status = 'succeeded' GROUP BY user_id
), first_ready AS (
    SELECT user_id, min(at) AS at FROM ready GROUP BY user_id
)
SELECT analytics_private.utc_day(u.created_at)                                   AS cohort_day,
       count(*)                                                                  AS signups,
       count(*) FILTER (WHERE f.at <= u.created_at + interval '1 day')           AS activated,
       count(*) FILTER (WHERE f.at IS NOT NULL)                                  AS activated_ever,
       round(count(*) FILTER (WHERE f.at <= u.created_at + interval '1 day')::numeric / count(*), 4) AS activation_rate
FROM public.users u
LEFT JOIN first_ready f ON f.user_id = u.id
WHERE u.created_at >= now() - interval '180 days'
GROUP BY 1;
CREATE UNIQUE INDEX activation_cohort_day ON analytics.activation (cohort_day);

-- Weekly signup cohorts. D1 = active on the day after signup; D7 = active on days 7-13; D30 = days 30-36.
-- Rates only count users whose window has started (NULL when nobody in the cohort is eligible yet).
CREATE MATERIALIZED VIEW analytics.retention_cohorts AS
WITH cohort AS (
    SELECT id AS user_id, analytics_private.utc_day(created_at) AS signup_day,
           analytics_private.utc_week(created_at) AS cohort_week
    FROM public.users
    WHERE created_at >= now() - interval '26 weeks'
), per_user AS (
    SELECT c.user_id, c.cohort_week, c.signup_day,
           coalesce(bool_or(a.day = c.signup_day + 1), false)                          AS r1,
           coalesce(bool_or(a.day BETWEEN c.signup_day + 7 AND c.signup_day + 13), false)  AS r7,
           coalesce(bool_or(a.day BETWEEN c.signup_day + 30 AND c.signup_day + 36), false) AS r30
    FROM cohort c
    LEFT JOIN analytics_private.user_activity_days a ON a.user_id = c.user_id AND a.day > c.signup_day
    GROUP BY c.user_id, c.cohort_week, c.signup_day
)
SELECT cohort_week,
       count(*) AS users,
       count(*) FILTER (WHERE signup_day + 1 <= analytics_private.utc_today())  AS d1_eligible,
       count(*) FILTER (WHERE r1)                                                AS d1_retained,
       round(count(*) FILTER (WHERE r1)::numeric
             / nullif(count(*) FILTER (WHERE signup_day + 1 <= analytics_private.utc_today()), 0), 4)  AS d1_rate,
       count(*) FILTER (WHERE signup_day + 7 <= analytics_private.utc_today())  AS d7_eligible,
       count(*) FILTER (WHERE r7)                                                AS d7_retained,
       round(count(*) FILTER (WHERE r7)::numeric
             / nullif(count(*) FILTER (WHERE signup_day + 7 <= analytics_private.utc_today()), 0), 4)  AS d7_rate,
       count(*) FILTER (WHERE signup_day + 30 <= analytics_private.utc_today()) AS d30_eligible,
       count(*) FILTER (WHERE r30)                                               AS d30_retained,
       round(count(*) FILTER (WHERE r30)::numeric
             / nullif(count(*) FILTER (WHERE signup_day + 30 <= analytics_private.utc_today()), 0), 4) AS d30_rate
FROM per_user
GROUP BY cohort_week;
CREATE UNIQUE INDEX retention_cohorts_week ON analytics.retention_cohorts (cohort_week);

-- Event volume per day, event name and (for screen/feature events) the screen or feature key.
CREATE MATERIALIZED VIEW analytics.feature_usage_daily AS
SELECT analytics_private.utc_day(occurred_at)                                   AS day,
       name,
       coalesce(left(coalesce(props ->> 'feature', props ->> 'screen'), 64), '') AS feature,
       count(DISTINCT user_id)                                                  AS users,
       count(*)                                                                 AS events
FROM public.analytics_events
WHERE occurred_at >= now() - interval '90 days'
GROUP BY 1, 2, 3;
CREATE UNIQUE INDEX feature_usage_daily_key ON analytics.feature_usage_daily (day, name, feature);

-- Scheduled vs completed plan tasks per day and module (last 90 days). Only tasks of currently active plans
-- count as scheduled (task history is not versioned), so "completions_total" may exceed "completed".
CREATE MATERIALIZED VIEW analytics.task_completion_daily AS
WITH days AS (
    SELECT generate_series(analytics_private.utc_today() - 89, analytics_private.utc_today(), interval '1 day')::date AS day
), scheduled AS (
    SELECT d.day, t.id AS task_id, t.module
    FROM days d
    JOIN public.plan_tasks t ON t.active AND analytics_private.utc_day(t.created_at) <= d.day
    JOIN public.plans p ON p.id = t.plan_id AND p.status = 'active' AND p.starts_on <= d.day
                       AND (p.ends_on IS NULL OR p.ends_on >= d.day)
    WHERE coalesce(t.schedule ->> 'type', 'daily') = 'daily'
       OR (t.schedule ->> 'type' = 'weekly'
           AND jsonb_typeof(t.schedule -> 'days') = 'array'
           AND (t.schedule -> 'days') @> to_jsonb(extract(isodow FROM d.day)::int))
), sched AS (
    SELECT s.day, s.module, count(*) AS scheduled, count(c.id) AS completed
    FROM scheduled s
    LEFT JOIN public.task_completions c ON c.task_id = s.task_id AND c.completed_on = s.day
    GROUP BY s.day, s.module
), done AS (
    SELECT c.completed_on AS day, t.module, count(*) AS completions_total, count(DISTINCT c.user_id) AS users
    FROM public.task_completions c
    JOIN public.plan_tasks t ON t.id = c.task_id
    WHERE c.completed_on >= analytics_private.utc_today() - 89
    GROUP BY 1, 2
)
SELECT coalesce(s.day, d.day)                       AS day,
       coalesce(s.module, d.module)                 AS module,
       coalesce(s.scheduled, 0)                     AS scheduled,
       coalesce(s.completed, 0)                     AS completed,
       coalesce(d.completions_total, 0)             AS completions_total,
       coalesce(d.users, 0)                         AS users,
       round(s.completed::numeric / nullif(s.scheduled, 0), 4) AS completion_rate
FROM sched s
FULL JOIN done d ON d.day = s.day AND d.module = s.module;
CREATE UNIQUE INDEX task_completion_daily_key ON analytics.task_completion_daily (day, module);

CREATE MATERIALIZED VIEW analytics.workouts_weekly AS
WITH sets AS (
    SELECT session_id,
           count(*) FILTER (WHERE NOT is_warmup)                AS work_sets,
           coalesce(sum(reps * weight_kg) FILTER (WHERE NOT is_warmup), 0) AS volume_kg
    FROM public.workout_sets
    GROUP BY session_id
)
SELECT analytics_private.utc_week(s.started_at)                       AS week,
       count(*)                                                       AS sessions,
       count(*) FILTER (WHERE s.ended_at IS NOT NULL)                 AS completed_sessions,
       count(DISTINCT s.user_id)                                      AS users,
       round(count(*)::numeric / nullif(count(DISTINCT s.user_id), 0), 2) AS sessions_per_user,
       round((avg(extract(epoch FROM s.ended_at - s.started_at) / 60)
              FILTER (WHERE s.ended_at > s.started_at))::numeric, 1)  AS avg_duration_min,
       coalesce(sum(x.work_sets), 0)                                  AS work_sets,
       coalesce(sum(x.volume_kg), 0)                                  AS volume_kg
FROM public.workout_sessions s
LEFT JOIN sets x ON x.session_id = s.id
WHERE s.started_at >= now() - interval '52 weeks'
GROUP BY 1;
CREATE UNIQUE INDEX workouts_weekly_week ON analytics.workouts_weekly (week);

-- Food Lens funnel and estimation accuracy. kcal_correction = |final - ai| / ai per logged photo item,
-- using food_log_items.ai_original.kcal (what the model proposed) vs the stored final kcal.
CREATE MATERIALIZED VIEW analytics.foodlens_daily AS
WITH scans AS (
    SELECT analytics_private.utc_day(created_at)          AS day,
           count(*)                                       AS scans,
           count(*) FILTER (WHERE status = 'ready')       AS ready,
           count(*) FILTER (WHERE status = 'logged')      AS logged,
           count(*) FILTER (WHERE status = 'rejected')    AS rejected,
           count(*) FILTER (WHERE status = 'failed')      AS failed,
           count(DISTINCT user_id)                        AS users
    FROM public.food_scans
    WHERE created_at >= now() - interval '180 days'
    GROUP BY 1
), items AS (
    SELECT analytics_private.utc_day(l.logged_at) AS day,
           count(*)                                AS items_logged,
           count(c.corr)                           AS items_with_ai_estimate,
           count(*) FILTER (WHERE c.corr > 0.01)   AS items_edited,
           round(avg(c.corr), 4)                   AS avg_kcal_correction,
           round((percentile_cont(0.5) WITHIN GROUP (ORDER BY c.corr))::numeric, 4) AS median_kcal_correction
    FROM public.food_log_items i
    JOIN public.food_logs l ON l.id = i.food_log_id
    CROSS JOIN LATERAL (
        SELECT CASE WHEN jsonb_typeof(i.ai_original -> 'kcal') = 'number' AND (i.ai_original ->> 'kcal')::numeric > 0
                    THEN abs(i.kcal - (i.ai_original ->> 'kcal')::numeric) / (i.ai_original ->> 'kcal')::numeric
               END AS corr
    ) c
    WHERE l.source = 'photo' AND l.deleted_at IS NULL AND l.logged_at >= now() - interval '180 days'
    GROUP BY 1
)
SELECT day,
       coalesce(s.scans, 0)    AS scans,
       coalesce(s.ready, 0)    AS ready,
       coalesce(s.logged, 0)   AS logged,
       coalesce(s.rejected, 0) AS rejected,
       coalesce(s.failed, 0)   AS failed,
       coalesce(s.users, 0)    AS users,
       round(s.logged::numeric / nullif(s.scans, 0), 4) AS log_rate,
       coalesce(i.items_logged, 0)           AS items_logged,
       coalesce(i.items_with_ai_estimate, 0) AS items_with_ai_estimate,
       coalesce(i.items_edited, 0)           AS items_edited,
       i.avg_kcal_correction,
       i.median_kcal_correction,
       greatest(0, 1 - i.avg_kcal_correction) AS kcal_accuracy
FROM scans s
FULL JOIN items i USING (day);
CREATE UNIQUE INDEX foodlens_daily_day ON analytics.foodlens_daily (day);

-- ---------------------------------------------------------------------------
-- AI
-- ---------------------------------------------------------------------------
CREATE MATERIALIZED VIEW analytics.ai_usage_daily AS
SELECT analytics_private.utc_day(created_at)               AS day,
       task, provider, model,
       count(*)                                            AS calls,
       count(*) FILTER (WHERE status = 'error')            AS errors,
       count(*) FILTER (WHERE status = 'refusal')          AS refusals,
       count(*) FILTER (WHERE status = 'repaired')         AS repaired,
       sum(input_tokens)                                   AS input_tokens,
       sum(output_tokens)                                  AS output_tokens,
       sum(cost_usd)                                       AS cost_usd,
       round(avg(latency_ms))                              AS avg_latency_ms,
       round((percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms))::numeric) AS p95_latency_ms,
       count(DISTINCT user_id)                             AS users
FROM public.llm_calls
WHERE created_at >= now() - interval '180 days'
GROUP BY 1, 2, 3, 4;
CREATE UNIQUE INDEX ai_usage_daily_key ON analytics.ai_usage_daily (day, task, provider, model);

CREATE MATERIALIZED VIEW analytics.ai_cost_daily AS
SELECT analytics_private.utc_day(created_at) AS day,
       count(*)                              AS calls,
       sum(input_tokens)                     AS input_tokens,
       sum(output_tokens)                    AS output_tokens,
       sum(cost_usd)                         AS cost_usd,
       count(DISTINCT user_id)               AS ai_users
FROM public.llm_calls
WHERE created_at >= now() - interval '180 days'
GROUP BY 1;
CREATE UNIQUE INDEX ai_cost_daily_day ON analytics.ai_cost_daily (day);

-- LLM spend per active user per day (DAU from daily_active_users).
CREATE VIEW analytics.ai_cost_per_active_user AS
SELECT d.day,
       d.dau,
       coalesce(c.ai_users, 0)                             AS ai_users,
       coalesce(c.calls, 0)                                AS calls,
       coalesce(c.cost_usd, 0)                             AS cost_usd,
       round(coalesce(c.cost_usd, 0) / nullif(d.dau, 0), 6)  AS cost_per_active_user,
       round(c.cost_usd / nullif(c.ai_users, 0), 6)        AS cost_per_ai_user
FROM analytics.daily_active_users d
LEFT JOIN analytics.ai_cost_daily c ON c.day = d.day;

CREATE MATERIALIZED VIEW analytics.ai_feedback_daily AS
SELECT analytics_private.utc_day(created_at)    AS day,
       target_kind,
       count(*) FILTER (WHERE rating = 1)       AS thumbs_up,
       count(*) FILTER (WHERE rating = -1)      AS thumbs_down,
       count(*)                                 AS total,
       count(*) FILTER (WHERE comment <> '')    AS commented,
       round(count(*) FILTER (WHERE rating = 1)::numeric / count(*), 4) AS up_ratio
FROM public.ai_feedback
WHERE created_at >= now() - interval '180 days'
GROUP BY 1, 2;
CREATE UNIQUE INDEX ai_feedback_daily_key ON analytics.ai_feedback_daily (day, target_kind);

-- Latest agent runs for the trace table (no user id, no conversation id, no error text).
CREATE VIEW analytics.recent_agent_runs AS
SELECT r.id,
       r.profile,
       r.status,
       r.model,
       r.prompt_version,
       r.steps,
       r.input_tokens,
       r.output_tokens,
       r.input_tokens + r.output_tokens                 AS tokens,
       r.cost_usd,
       r.latency_ms,
       array_to_string(r.safety_flags, ', ')            AS safety_flags,
       cardinality(r.safety_flags)                      AS safety_flag_count,
       (SELECT count(*) FROM public.agent_steps s WHERE s.run_id = r.id AND s.kind = 'tool')                      AS tool_calls,
       (SELECT count(*) FROM public.agent_steps s WHERE s.run_id = r.id AND s.kind = 'tool' AND s.status <> 'ok') AS tool_errors,
       r.created_at,
       r.finished_at
FROM public.agent_runs r
ORDER BY r.created_at DESC
LIMIT 500;

-- ---------------------------------------------------------------------------
-- Users
-- ---------------------------------------------------------------------------

-- Current daily-task streak per user (consecutive days with >= 1 completion, ending today or yesterday).
CREATE MATERIALIZED VIEW analytics.streak_distribution AS
WITH d AS (
    SELECT DISTINCT user_id, completed_on AS day FROM public.task_completions
), g AS (
    SELECT user_id, day, day - (row_number() OVER (PARTITION BY user_id ORDER BY day))::int AS grp FROM d
), runs AS (
    SELECT user_id, max(day) AS last_day, count(*) AS len FROM g GROUP BY user_id, grp
), cur AS (
    SELECT user_id, max(len) FILTER (WHERE last_day >= analytics_private.utc_today() - 1) AS streak
    FROM runs GROUP BY user_id
), per_user AS (
    SELECT u.id, coalesce(c.streak, 0) AS streak FROM public.users u LEFT JOIN cur c ON c.user_id = u.id
), buckets (bucket_order, bucket, lo, hi) AS (
    VALUES (0, '0', 0, 0), (1, '1', 1, 1), (2, '2', 2, 2), (3, '3-6', 3, 6),
           (4, '7-13', 7, 13), (5, '14-29', 14, 29), (6, '30+', 30, 2147483647)
)
SELECT b.bucket_order, b.bucket, count(p.id) AS users
FROM buckets b
LEFT JOIN per_user p ON p.streak BETWEEN b.lo AND b.hi
GROUP BY b.bucket_order, b.bucket;
CREATE UNIQUE INDEX streak_distribution_bucket ON analytics.streak_distribution (bucket_order);

CREATE MATERIALIZED VIEW analytics.locale_split AS
WITH active AS (
    SELECT DISTINCT user_id FROM analytics_private.user_activity_days WHERE day > analytics_private.utc_today() - 30
)
SELECT u.locale,
       count(*)          AS users,
       count(a.user_id)  AS active_30d
FROM public.users u
LEFT JOIN active a ON a.user_id = u.id
GROUP BY u.locale;
CREATE UNIQUE INDEX locale_split_locale ON analytics.locale_split (locale);

-- Default privileges (00001) cover relations created by looksmax_owner in this schema; grant explicitly
-- as well so views and materialized views created here are always readable by Grafana.
GRANT USAGE ON SCHEMA analytics TO looksmax_analytics;
GRANT SELECT ON ALL TABLES IN SCHEMA analytics TO looksmax_analytics;

-- analytics_refresh rebuilds every materialized view in schema analytics. An advisory lock makes concurrent
-- callers (several API instances) return immediately with no rows instead of queueing.
CREATE FUNCTION analytics_refresh()
    RETURNS TABLE (view_name text, duration_ms double precision)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path = public, pg_temp
    SET TimeZone = 'UTC'
AS $$
DECLARE
    r  record;
    t0 timestamptz;
BEGIN
    IF NOT pg_try_advisory_xact_lock(7428001) THEN
        RETURN;
    END IF;
    FOR r IN
        SELECT m.matviewname, m.ispopulated FROM pg_matviews m WHERE m.schemaname = 'analytics' ORDER BY m.matviewname
    LOOP
        t0 := clock_timestamp();
        IF r.ispopulated THEN
            EXECUTE format('REFRESH MATERIALIZED VIEW CONCURRENTLY analytics.%I', r.matviewname);
        ELSE
            EXECUTE format('REFRESH MATERIALIZED VIEW analytics.%I', r.matviewname);
        END IF;
        view_name := r.matviewname;
        duration_ms := extract(epoch FROM clock_timestamp() - t0) * 1000;
        RETURN NEXT;
    END LOOP;
END $$;

REVOKE ALL ON FUNCTION analytics_refresh() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION analytics_refresh() TO looksmax_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS analytics_refresh();
DROP VIEW IF EXISTS analytics.ai_cost_per_active_user, analytics.recent_agent_runs;
DROP MATERIALIZED VIEW IF EXISTS
    analytics.daily_active_users, analytics.signups_daily, analytics.onboarding_funnel, analytics.activation,
    analytics.retention_cohorts, analytics.feature_usage_daily, analytics.task_completion_daily,
    analytics.workouts_weekly, analytics.foodlens_daily, analytics.ai_usage_daily, analytics.ai_cost_daily,
    analytics.ai_feedback_daily, analytics.streak_distribution, analytics.locale_split;
DROP SCHEMA IF EXISTS analytics_private CASCADE;
-- +goose StatementEnd
