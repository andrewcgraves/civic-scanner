-- +goose Up
ALTER TABLE agenda_versions ADD COLUMN IF NOT EXISTS source_published_at timestamptz;

-- +goose Down
ALTER TABLE agenda_versions DROP COLUMN IF EXISTS source_published_at;
