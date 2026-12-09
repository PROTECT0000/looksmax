-- +goose Up
-- Full-text column for memory recall when embeddings are disabled (and for hybrid ranking when enabled).
ALTER TABLE user_memories
    ADD COLUMN search_tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', kind || ' ' || content)) STORED;
CREATE INDEX user_memories_tsv_idx ON user_memories USING gin (search_tsv);
CREATE INDEX IF NOT EXISTS user_memories_trgm_idx ON user_memories USING gin (content gin_trgm_ops);

-- +goose Down
DROP INDEX IF EXISTS user_memories_trgm_idx;
DROP INDEX IF EXISTS user_memories_tsv_idx;
ALTER TABLE user_memories DROP COLUMN IF EXISTS search_tsv;
