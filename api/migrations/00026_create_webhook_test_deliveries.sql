-- +goose Up
CREATE TABLE IF NOT EXISTS webhook_test_deliveries (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    subscription_id uuid REFERENCES webhook_subscriptions (id) ON DELETE SET NULL,
    event_type text NOT NULL
        CONSTRAINT webhook_test_deliveries_event_type_check CHECK (event_type IN ('agenda_published', 'agenda_changed', 'transcript_ready')),
    requested_at timestamptz NOT NULL,
    meeting_id uuid,
    meeting_title text,
    meeting_starts_at timestamptz,
    started_at timestamptz,
    duration_ms bigint
        CONSTRAINT webhook_test_deliveries_duration_check CHECK (duration_ms >= 0),
    status_code bigint
        CONSTRAINT webhook_test_deliveries_status_code_check CHECK (status_code BETWEEN 100 AND 599),
    error text
        CONSTRAINT webhook_test_deliveries_error_check CHECK (octet_length(error) BETWEEN 1 AND 500),
    succeeded boolean,
    CONSTRAINT webhook_test_deliveries_outcome_check CHECK (
        (started_at IS NULL AND meeting_id IS NULL AND meeting_title IS NULL AND meeting_starts_at IS NULL
            AND duration_ms IS NULL AND status_code IS NULL AND error IS NULL AND succeeded IS NULL)
        OR (started_at IS NOT NULL AND meeting_id IS NOT NULL AND meeting_title IS NOT NULL AND meeting_starts_at IS NOT NULL
            AND duration_ms IS NOT NULL AND (
                (succeeded AND status_code BETWEEN 200 AND 299 AND error IS NULL)
                OR (NOT succeeded AND (status_code IS NOT NULL OR error IS NOT NULL))
            ))
    )
);

CREATE INDEX IF NOT EXISTS webhook_test_deliveries_user_idx ON webhook_test_deliveries (user_id, requested_at);

CREATE INDEX IF NOT EXISTS webhook_test_deliveries_subscription_idx
    ON webhook_test_deliveries (subscription_id, started_at DESC, id) WHERE started_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS webhook_test_deliveries_requested_idx ON webhook_test_deliveries (requested_at);

-- +goose Down
-- squawk-ignore ban-drop-table
DROP TABLE IF EXISTS webhook_test_deliveries;
