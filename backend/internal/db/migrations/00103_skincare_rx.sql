-- +goose Up
-- Prescription-only (Indonesian "obat keras") products in the skincare catalog.
ALTER TABLE skincare_products ADD COLUMN rx boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE skincare_products DROP COLUMN rx;
