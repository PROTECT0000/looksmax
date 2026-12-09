-- +goose Up
-- +goose StatementBegin
-- Hairstyle try-on: the user's front photo edited by an image model to wear a library hairstyle.
ALTER TABLE photos DROP CONSTRAINT photos_kind_check;
ALTER TABLE photos ADD CONSTRAINT photos_kind_check CHECK (kind IN
    ('face_front', 'face_side', 'face_45', 'body', 'skin', 'hair', 'food', 'product', 'progress', 'chat', 'hair_preview'));

CREATE TABLE hair_previews (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    hairstyle_id    uuid NOT NULL REFERENCES hairstyles (id) ON DELETE CASCADE,
    source_photo_id uuid REFERENCES photos (id) ON DELETE SET NULL,
    photo_id        uuid REFERENCES photos (id) ON DELETE CASCADE,
    provider        text NOT NULL,           -- openrouter | placeholder
    model           text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX hair_previews_user_style_idx ON hair_previews (user_id, hairstyle_id, created_at DESC);

ALTER TABLE hair_previews ENABLE ROW LEVEL SECURITY;
ALTER TABLE hair_previews FORCE ROW LEVEL SECURITY;
CREATE POLICY hair_previews_owner_only ON hair_previews FOR ALL TO looksmax_app
    USING (user_id = app_current_user_id()) WITH CHECK (user_id = app_current_user_id());
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE hair_previews;
DELETE FROM photos WHERE kind = 'hair_preview';
ALTER TABLE photos DROP CONSTRAINT photos_kind_check;
ALTER TABLE photos ADD CONSTRAINT photos_kind_check CHECK (kind IN
    ('face_front', 'face_side', 'face_45', 'body', 'skin', 'hair', 'food', 'product', 'progress', 'chat'));
-- +goose StatementEnd
