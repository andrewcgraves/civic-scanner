-- +goose Up
ALTER TABLE agencies ADD COLUMN IF NOT EXISTS last_checked_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE agencies DROP COLUMN IF EXISTS last_checked_at;
