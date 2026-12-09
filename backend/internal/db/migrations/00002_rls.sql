-- +goose Up
-- +goose StatementBegin

-- Row level security: every per-user table is only visible to the user bound with db.WithUserTx.
-- The owner role has BYPASSRLS so SECURITY DEFINER functions below can do narrow, audited cross-user work.
DO $$
DECLARE
    t text;
    user_tables text[] := ARRAY[
        'profiles', 'photos', 'analyses', 'plans', 'plan_tasks', 'task_completions',
        'skincare_routines', 'user_products', 'skin_logs', 'hair_recommendations',
        'nutrition_targets', 'meal_plans', 'food_scans', 'food_logs', 'food_log_items',
        'workout_programs', 'workout_program_days', 'workout_sessions', 'workout_sets', 'personal_records',
        'body_metrics', 'conversations', 'messages', 'agent_runs', 'agent_steps', 'llm_calls',
        'pending_actions', 'undo_entries', 'user_memories', 'user_documents', 'ai_feedback', 'jobs', 'refresh_tokens'
    ];
BEGIN
    FOREACH t IN ARRAY user_tables LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY %I ON %I FOR ALL TO looksmax_app USING (user_id = app_current_user_id()) WITH CHECK (user_id = app_current_user_id())',
            t || '_owner_only', t);
    END LOOP;
END $$;

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY users_self ON users FOR ALL TO looksmax_app
    USING (id = app_current_user_id()) WITH CHECK (id = app_current_user_id());

-- Shared catalogs: everyone reads; seeded rows are written by the owner role.
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['foods', 'food_aliases', 'hairstyles', 'exercises'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO looksmax_app USING (true)', t || '_read_all', t);
    END LOOP;
END $$;

-- Skincare products: everyone reads; users may add products they scanned and edit only their own.
ALTER TABLE skincare_products ENABLE ROW LEVEL SECURITY;
CREATE POLICY skincare_products_read_all ON skincare_products FOR SELECT TO looksmax_app USING (true);
CREATE POLICY skincare_products_insert_own ON skincare_products FOR INSERT TO looksmax_app
    WITH CHECK (created_by = app_current_user_id());
CREATE POLICY skincare_products_update_own ON skincare_products FOR UPDATE TO looksmax_app
    USING (created_by = app_current_user_id()) WITH CHECK (created_by = app_current_user_id());

-- Analytics events are append-only for the app (no SELECT privilege, see 00001).
ALTER TABLE analytics_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY analytics_events_insert ON analytics_events FOR INSERT TO looksmax_app
    WITH CHECK (user_id IS NULL OR user_id = app_current_user_id());

-- ---------------------------------------------------------------------------
-- SECURITY DEFINER functions: the only paths that cross the per-user boundary.
-- ---------------------------------------------------------------------------

-- Authentication happens before a user is known.
CREATE FUNCTION auth_create_user(p_email text, p_password_hash text, p_display_name text, p_locale text)
    RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS $$
DECLARE v_id uuid;
BEGIN
    INSERT INTO users (email, password_hash, display_name, locale)
    VALUES (lower(trim(p_email)), p_password_hash, p_display_name, p_locale)
    RETURNING id INTO v_id;
    INSERT INTO profiles (user_id) VALUES (v_id);
    RETURN v_id;
END $$;

CREATE FUNCTION auth_find_user_by_email(p_email text)
    RETURNS TABLE (id uuid, password_hash text)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public AS $$
    SELECT u.id, u.password_hash FROM users u WHERE lower(u.email) = lower(trim(p_email))
$$;

CREATE FUNCTION auth_store_refresh_token(p_user_id uuid, p_token_hash text, p_expires_at timestamptz)
    RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (p_user_id, p_token_hash, p_expires_at)
$$;

-- Consumes a refresh token (one-time use) and returns its user, or NULL when invalid/expired/reused.
-- Reuse of an already revoked token revokes every token of that user (token theft signal).
CREATE FUNCTION auth_consume_refresh_token(p_token_hash text)
    RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS $$
DECLARE r refresh_tokens%ROWTYPE;
BEGIN
    SELECT * INTO r FROM refresh_tokens WHERE token_hash = p_token_hash FOR UPDATE;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF r.revoked_at IS NOT NULL THEN
        UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = r.user_id AND revoked_at IS NULL;
        RETURN NULL;
    END IF;
    UPDATE refresh_tokens SET revoked_at = now() WHERE id = r.id;
    IF r.expires_at < now() THEN
        RETURN NULL;
    END IF;
    RETURN r.user_id;
END $$;

CREATE FUNCTION auth_revoke_refresh_token(p_token_hash text)
    RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = p_token_hash AND revoked_at IS NULL
$$;

-- Job queue: workers claim jobs across users, then process each job inside that user's RLS transaction.
CREATE FUNCTION jobs_enqueue(p_user_id uuid, p_kind text, p_payload jsonb, p_run_at timestamptz, p_max_attempts int)
    RETURNS uuid LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    INSERT INTO jobs (user_id, kind, payload, run_at, max_attempts)
    VALUES (p_user_id, p_kind, coalesce(p_payload, '{}'), coalesce(p_run_at, now()), coalesce(p_max_attempts, 3))
    RETURNING id
$$;

CREATE FUNCTION jobs_claim_next(p_kinds text[])
    RETURNS SETOF jobs LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    UPDATE jobs SET status = 'running', attempts = attempts + 1, locked_at = now(), updated_at = now()
    WHERE id = (
        SELECT id FROM jobs
        WHERE status = 'queued' AND run_at <= now() AND (p_kinds IS NULL OR kind = ANY (p_kinds))
        ORDER BY run_at
        FOR UPDATE SKIP LOCKED
        LIMIT 1
    )
    RETURNING *
$$;

-- p_status: 'succeeded' | 'failed' | 'retry' (re-queue with backoff when attempts remain).
CREATE FUNCTION jobs_finish(p_id uuid, p_status text, p_result jsonb, p_error text, p_retry_at timestamptz)
    RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS $$
BEGIN
    IF p_status = 'retry' THEN
        UPDATE jobs SET
            status = CASE WHEN attempts < max_attempts THEN 'queued' ELSE 'failed' END,
            run_at = coalesce(p_retry_at, now() + interval '30 seconds'),
            error = p_error, locked_at = NULL, updated_at = now()
        WHERE id = p_id;
    ELSE
        UPDATE jobs SET status = p_status, result = p_result, error = p_error, locked_at = NULL, updated_at = now()
        WHERE id = p_id;
    END IF;
END $$;

CREATE FUNCTION jobs_set_progress(p_id uuid, p_progress jsonb)
    RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    UPDATE jobs SET progress = p_progress, updated_at = now() WHERE id = p_id
$$;

-- Re-queues jobs whose worker died while holding them.
CREATE FUNCTION jobs_requeue_stale(p_older_than interval)
    RETURNS int LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    WITH r AS (
        UPDATE jobs SET status = 'queued', locked_at = NULL, updated_at = now()
        WHERE status = 'running' AND locked_at < now() - p_older_than
        RETURNING 1
    ) SELECT count(*)::int FROM r
$$;

CREATE FUNCTION jobs_queue_depth()
    RETURNS TABLE (kind text, status text, n bigint)
    LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public AS $$
    SELECT kind, status, count(*) FROM jobs WHERE status IN ('queued', 'running') GROUP BY kind, status
$$;

-- Catalog embeddings are filled in asynchronously by the embed job.
CREATE FUNCTION catalog_set_embedding(p_table text, p_id uuid, p_embedding vector)
    RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS $$
BEGIN
    IF p_table NOT IN ('foods', 'hairstyles', 'exercises', 'skincare_products') THEN
        RAISE EXCEPTION 'catalog_set_embedding: table % not allowed', p_table;
    END IF;
    EXECUTE format('UPDATE %I SET embedding = $1 WHERE id = $2', p_table) USING p_embedding, p_id;
END $$;

CREATE FUNCTION catalog_missing_embeddings(p_table text, p_limit int)
    RETURNS TABLE (id uuid) LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public AS $$
BEGIN
    IF p_table NOT IN ('foods', 'hairstyles', 'exercises', 'skincare_products') THEN
        RAISE EXCEPTION 'catalog_missing_embeddings: table % not allowed', p_table;
    END IF;
    RETURN QUERY EXECUTE format('SELECT id FROM %I WHERE embedding IS NULL LIMIT $1', p_table) USING p_limit;
END $$;

-- Lets a user add a learned alias to a shared food (used by Food Lens corrections).
CREATE FUNCTION food_alias_bump(p_food_id uuid, p_alias text)
    RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
    INSERT INTO food_aliases (food_id, alias) VALUES (p_food_id, lower(trim(p_alias)))
    ON CONFLICT (food_id, alias) DO UPDATE SET hits = food_aliases.hits + 1
$$;

REVOKE ALL ON FUNCTION auth_create_user, auth_find_user_by_email, auth_store_refresh_token, auth_consume_refresh_token,
    auth_revoke_refresh_token, jobs_enqueue, jobs_claim_next, jobs_finish, jobs_set_progress, jobs_requeue_stale,
    jobs_queue_depth, catalog_set_embedding, catalog_missing_embeddings, food_alias_bump FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_create_user, auth_find_user_by_email, auth_store_refresh_token, auth_consume_refresh_token,
    auth_revoke_refresh_token, jobs_enqueue, jobs_claim_next, jobs_finish, jobs_set_progress, jobs_requeue_stale,
    jobs_queue_depth, catalog_set_embedding, catalog_missing_embeddings, food_alias_bump TO looksmax_app;
GRANT EXECUTE ON FUNCTION app_current_user_id() TO looksmax_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS auth_create_user, auth_find_user_by_email, auth_store_refresh_token, auth_consume_refresh_token,
    auth_revoke_refresh_token, jobs_enqueue, jobs_claim_next, jobs_finish, jobs_set_progress, jobs_requeue_stale,
    jobs_queue_depth, catalog_set_embedding, catalog_missing_embeddings, food_alias_bump;
-- +goose StatementEnd
