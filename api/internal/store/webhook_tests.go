package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type WebhookTestQueue interface {
	WebhookTestQueued(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
}

type WebhookTestRequest struct {
	UserID         UserID
	SubscriptionID WebhookSubscriptionID
	EventType      EventType
	Limit          int
	Window         time.Duration
	Queue          WebhookTestQueue
}

type WebhookTestLimitError struct {
	RetryAfter time.Duration
}

func (e *WebhookTestLimitError) Error() string {
	return fmt.Sprintf("webhook test limit reached; the next is allowed in %s", e.RetryAfter)
}

func (s *Store) QueueWebhookTest(ctx context.Context, in WebhookTestRequest) (uuid.UUID, error) {
	if in.Queue == nil {
		return uuid.Nil, errors.New("queue webhook test: no job queue")
	}
	id := uuid.New()
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, in.UserID); err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		var owned bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM webhook_subscriptions WHERE id = $1 AND user_id = $2)`,
			in.SubscriptionID, in.UserID).Scan(&owned)
		if err != nil {
			return fmt.Errorf("check webhook subscription: %w", err)
		}
		if !owned {
			return ErrNotFound
		}
		var (
			sent int
			wait float64
		)
		err = tx.QueryRow(ctx, `
SELECT count(*), COALESCE(EXTRACT(EPOCH FROM min(requested_at) + make_interval(secs => $2) - now()), 0)::float8
FROM webhook_test_deliveries
WHERE user_id = $1 AND requested_at > now() - make_interval(secs => $2)`, in.UserID, in.Window.Seconds()).Scan(&sent, &wait)
		if err != nil {
			return fmt.Errorf("count webhook tests: %w", err)
		}
		if sent >= in.Limit {
			return &WebhookTestLimitError{RetryAfter: time.Duration(wait * float64(time.Second))}
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO webhook_test_deliveries (id, user_id, subscription_id, event_type, requested_at) VALUES ($1, $2, $3, $4, now())`,
			id, in.UserID, in.SubscriptionID, in.EventType); err != nil {
			return fmt.Errorf("insert webhook test: %w", err)
		}
		return in.Queue.WebhookTestQueued(ctx, tx, id)
	})
	if limited, ok := errors.AsType[*WebhookTestLimitError](err); ok {
		return uuid.Nil, limited
	}
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("queue webhook test: %w", err)
	}
	return id, nil
}

type QueuedWebhookTest struct {
	ID               uuid.UUID
	EventType        EventType
	Subscription     WebhookSubscription
	SecretCiphertext []byte
}

func (s *Store) QueuedWebhookTest(ctx context.Context, id uuid.UUID) (QueuedWebhookTest, error) {
	t := QueuedWebhookTest{ID: id}
	var (
		userID         UserID
		subscriptionID WebhookSubscriptionID
	)
	err := s.pool.QueryRow(ctx, `
SELECT event_type, user_id, subscription_id FROM webhook_test_deliveries
WHERE id = $1 AND subscription_id IS NOT NULL AND started_at IS NULL`, id).Scan(&t.EventType, &userID, &subscriptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return QueuedWebhookTest{}, ErrNotFound
	}
	if err != nil {
		return QueuedWebhookTest{}, fmt.Errorf("read webhook test: %w", err)
	}
	if t.Subscription, err = s.GetWebhookSubscription(ctx, userID, subscriptionID); err != nil {
		return QueuedWebhookTest{}, err
	}
	if t.SecretCiphertext, err = s.WebhookSubscriptionSecret(ctx, subscriptionID); err != nil {
		return QueuedWebhookTest{}, err
	}
	return t, nil
}

type WebhookTestResult struct {
	ID         uuid.UUID
	Meeting    Meeting
	StartedAt  time.Time
	Duration   time.Duration
	StatusCode int
	Error      string
	Succeeded  bool
}

func (s *Store) RecordWebhookTestResult(ctx context.Context, r WebhookTestResult) error {
	status, message := attemptOutcome(r.StatusCode, r.Error, r.Succeeded)
	tag, err := s.pool.Exec(ctx, `
UPDATE webhook_test_deliveries
SET meeting_id = $2, meeting_title = $3, meeting_starts_at = $4, started_at = $5, duration_ms = $6, status_code = $7, error = $8, succeeded = $9
WHERE id = $1 AND started_at IS NULL`,
		r.ID, r.Meeting.ID, r.Meeting.Title, r.Meeting.StartsAt, r.StartedAt, max(r.Duration.Milliseconds(), 0), status, message, r.Succeeded)
	if err != nil {
		return fmt.Errorf("record webhook test: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
