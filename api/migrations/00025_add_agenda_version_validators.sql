-- +goose Up
ALTER TABLE agenda_versions ADD COLUMN IF NOT EXISTS etag text;
ALTER TABLE agenda_versions ADD COLUMN IF NOT EXISTS last_modified text;

-- +goose Down
ALTER TABLE agenda_versions DROP COLUMN IF EXISTS last_modified;
ALTER TABLE agenda_versions DROP COLUMN IF EXISTS etag;
