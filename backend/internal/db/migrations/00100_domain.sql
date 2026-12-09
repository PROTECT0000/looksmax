-- +goose Up
-- +goose StatementBegin

-- Seeded skincare products are upserted by slug (user-scanned products have no slug).
ALTER TABLE skincare_products ADD COLUMN slug text UNIQUE;

-- Onboarding step 7 stores the baseline photo ids ({front, side, angle45}).
ALTER TABLE profiles ADD COLUMN baseline_photos jsonb NOT NULL DEFAULT '{}';

-- Trigram indexes for short / misspelled catalog queries (word_similarity on the display names).
CREATE INDEX foods_names_trgm_idx ON foods
    USING gin ((lower(name || ' ' || coalesce(local_name, '') || ' ' || imm_array_to_string(aliases, ' '))) gin_trgm_ops);
CREATE INDEX food_aliases_alias_trgm_idx ON food_aliases USING gin (alias gin_trgm_ops);
CREATE INDEX exercises_name_trgm_idx ON exercises USING gin (lower(name) gin_trgm_ops);
CREATE INDEX hairstyles_name_trgm_idx ON hairstyles USING gin (lower(name) gin_trgm_ops);
CREATE INDEX skincare_products_name_trgm_idx ON skincare_products USING gin (lower(brand || ' ' || name) gin_trgm_ops);

CREATE INDEX user_products_user_idx ON user_products (user_id, created_at DESC);
CREATE INDEX food_scans_user_idx ON food_scans (user_id, created_at DESC);
CREATE INDEX conversations_parent_idx ON conversations (parent_id);
CREATE INDEX hair_recommendations_user_idx ON hair_recommendations (user_id, created_at DESC);
CREATE INDEX meal_plans_user_idx ON meal_plans (user_id, created_at DESC);
CREATE INDEX workout_sets_session_idx ON workout_sets (session_id, exercise_id, set_index);
CREATE INDEX undo_entries_target_idx ON undo_entries (user_id, kind, target_id);

-- Users that have per-user rows (personal search documents, coach memories) still missing an embedding.
-- The embed backfill then processes each user inside that user's RLS transaction.
CREATE FUNCTION user_embeddings_pending(p_limit int)
    RETURNS TABLE (user_id uuid) LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public AS $$
    SELECT s.user_id FROM (
        SELECT d.user_id FROM user_documents d WHERE d.embedding IS NULL
        UNION
        SELECT m.user_id FROM user_memories m WHERE m.embedding IS NULL AND m.deleted_at IS NULL
    ) s
    LIMIT p_limit
$$;
REVOKE ALL ON FUNCTION user_embeddings_pending FROM PUBLIC;
GRANT EXECUTE ON FUNCTION user_embeddings_pending TO looksmax_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS user_embeddings_pending;
DROP INDEX IF EXISTS foods_names_trgm_idx, food_aliases_alias_trgm_idx, exercises_name_trgm_idx, hairstyles_name_trgm_idx,
    skincare_products_name_trgm_idx, user_products_user_idx, food_scans_user_idx, conversations_parent_idx,
    hair_recommendations_user_idx, meal_plans_user_idx, workout_sets_session_idx, undo_entries_target_idx;
ALTER TABLE profiles DROP COLUMN IF EXISTS baseline_photos;
ALTER TABLE skincare_products DROP COLUMN IF EXISTS slug;
-- +goose StatementEnd
