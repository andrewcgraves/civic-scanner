package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type QueueHealthParams struct {
	Queues         []string
	DiscardedSince time.Time
}

type QueueHealth struct {
	Queue           string
	OldestAvailable time.Time
	Discarded       int
}

func (s *Store) QueueHealth(ctx context.Context, p QueueHealthParams) ([]QueueHealth, error) {
	rows, err := s.pool.Query(ctx, `
SELECT q.queue,
       (SELECT min(j.scheduled_at) FROM river_job j WHERE j.state = 'available' AND j.queue = q.queue),
       (SELECT count(*) FROM river_job j WHERE j.state = 'discarded' AND j.queue = q.queue AND j.finalized_at >= $2)
FROM unnest($1::text[]) WITH ORDINALITY AS q(queue, position)
ORDER BY q.position`, p.Queues, p.DiscardedSince)
	if err != nil {
		return nil, fmt.Errorf("queue health: %w", err)
	}
	health, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (QueueHealth, error) {
		var h QueueHealth
		var oldest *time.Time
		if err := row.Scan(&h.Queue, &oldest, &h.Discarded); err != nil {
			return QueueHealth{}, err
		}
		if oldest != nil {
			h.OldestAvailable = *oldest
		}
		return h, nil
	})
	if err != nil {
		return nil, fmt.Errorf("queue health: %w", err)
	}
	return health, nil
}
