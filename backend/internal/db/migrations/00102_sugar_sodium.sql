-- +goose Up
-- Sugar and sodium tracking. NULL means unknown (catalog foods without data, items logged before this migration).
-- food_logs.totals and food_scans.totals (jsonb) simply gain sugar_g / sodium_mg keys.
ALTER TABLE foods
    ADD COLUMN sugar_per_100g     numeric(6, 2),
    ADD COLUMN sodium_mg_per_100g numeric(8, 1);

ALTER TABLE food_log_items
    ADD COLUMN sugar_g   numeric(6, 1),
    ADD COLUMN sodium_mg numeric(8, 1);

-- +goose Down
ALTER TABLE food_log_items
    DROP COLUMN IF EXISTS sodium_mg,
    DROP COLUMN IF EXISTS sugar_g;

ALTER TABLE foods
    DROP COLUMN IF EXISTS sodium_mg_per_100g,
    DROP COLUMN IF EXISTS sugar_per_100g;
