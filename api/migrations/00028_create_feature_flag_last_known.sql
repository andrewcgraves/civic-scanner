-- +goose Up
CREATE TABLE IF NOT EXISTS feature_flag_last_known (
    flag text PRIMARY KEY
        CONSTRAINT feature_flag_last_known_flag_check CHECK (flag <> ''),
    enabled boolean NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- squawk-ignore ban-drop-table
DROP TABLE IF EXISTS feature_flag_last_known;
