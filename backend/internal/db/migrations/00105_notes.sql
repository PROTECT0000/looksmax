-- +goose Up
-- +goose StatementBegin
-- Private notes: free-form text owned by one user. Readable and writable only by its owner (RLS).
CREATE TABLE notes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL DEFAULT app_current_user_id() REFERENCES users (id) ON DELETE CASCADE,
    title      text NOT NULL DEFAULT '' CHECK (char_length(title) <= 120),
    body       text NOT NULL DEFAULT '' CHECK (char_length(body) <= 5000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notes_user_updated_idx ON notes (user_id, updated_at DESC);

ALTER TABLE notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE notes FORCE ROW LEVEL SECURITY;
-- One policy per command so each rule is explicit: a row is visible and changeable only when
-- its user_id equals the user id the API sets for the transaction (app.user_id).
CREATE POLICY notes_select_own ON notes FOR SELECT TO looksmax_app
    USING (user_id = app_current_user_id());
CREATE POLICY notes_insert_own ON notes FOR INSERT TO looksmax_app
    WITH CHECK (user_id = app_current_user_id());
CREATE POLICY notes_update_own ON notes FOR UPDATE TO looksmax_app
    USING (user_id = app_current_user_id()) WITH CHECK (user_id = app_current_user_id());
CREATE POLICY notes_delete_own ON notes FOR DELETE TO looksmax_app
    USING (user_id = app_current_user_id());
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM user_documents WHERE kind = 'note';
DROP TABLE notes;
-- +goose StatementEnd
