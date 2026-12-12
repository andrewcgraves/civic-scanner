-- +goose Up
ALTER TABLE meetings ADD COLUMN IF NOT EXISTS cancelled_at timestamptz;

-- +goose Down
ALTER TABLE meetings DROP COLUMN IF EXISTS cancelled_at;
