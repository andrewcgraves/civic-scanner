package store

import (
	"context"
	"fmt"
	"time"
)

type OldWebhookAttemptsParams struct {
	Before    time.Time
	RetryKind string
	Limit     int
}

func (s *Store) DeleteOldWebhookAttempts(ctx context.Context, p OldWebhookAttemptsParams) (int, error) {
	var deliveries int
	err := s.pool.QueryRow(ctx, `
WITH old AS (
    SELECT DISTINCT a.subscription_id, a.event_id
    FROM webhook_delivery_attempts a
    WHERE a.started_at < $1
      AND NOT EXISTS (
        SELECT 1 FROM webhook_delivery_attempts n
        WHERE n.subscription_id = a.subscription_id AND n.event_id = a.event_id AND n.started_at >= $1
      )
      AND NOT EXISTS (
        SELECT 1 FROM river_job j
        WHERE j.kind = $2
          AND j.args @> jsonb_build_object('subscription_id', a.subscription_id, 'event_id', a.event_id)
          AND j.state IN ('available', 'pending', 'retryable', 'running', 'scheduled')
      )
    LIMIT $3
), deleted AS (
    DELETE FROM webhook_delivery_attempts d USING old o
    WHERE d.subscription_id = o.subscription_id AND d.event_id = o.event_id
), old_tests AS (
    SELECT id FROM webhook_test_deliveries WHERE requested_at < $1 LIMIT $3
), deleted_tests AS (
    DELETE FROM webhook_test_deliveries t USING old_tests o WHERE t.id = o.id
)
SELECT (SELECT count(*) FROM old) + (SELECT count(*) FROM old_tests)`, p.Before, p.RetryKind, p.Limit).Scan(&deliveries)
	if err != nil {
		return 0, fmt.Errorf("delete old webhook attempts: %w", err)
	}
	return deliveries, nil
}
