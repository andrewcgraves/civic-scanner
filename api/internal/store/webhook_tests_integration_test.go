//go:build integration

package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

type recordingTestQueue struct {
	mu   sync.Mutex
	ids  []uuid.UUID
	fail error
}

func (q *recordingTestQueue) WebhookTestQueued(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var visible bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM webhook_test_deliveries WHERE id = $1)`, id).Scan(&visible); err != nil || !visible {
		return errors.New("the test row is not in the enqueue transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.fail != nil {
		return q.fail
	}
	q.ids = append(q.ids, id)
	return nil
}

func (q *recordingTestQueue) queued() []uuid.UUID {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]uuid.UUID(nil), q.ids...)
}

func testRequest(user store.User, sub store.WebhookSubscription, q store.WebhookTestQueue) store.WebhookTestRequest {
	return store.WebhookTestRequest{
		UserID: user.ID, SubscriptionID: sub.ID, EventType: store.EventAgendaChanged, Limit: 10, Window: time.Minute, Queue: q,
	}
}

func storedTests(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM webhook_test_deliveries WHERE user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQueueWebhookTestCountsTheUsersRecentTests(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	f := seedDeliveryFixture(t, pool)
	user, first := paidSubscription(t, pool, f.slug, "https://hooks.example/tests-1", true)
	second, err := s.CreateWebhookSubscription(ctx, webhookInput(user, f.slug, "https://hooks.example/tests-2"))
	if err != nil {
		t.Fatal(err)
	}
	other, otherSub := paidSubscription(t, pool, f.slug, "https://hooks.example/tests-other", true)
	q := &recordingTestQueue{}

	for i := range 10 {
		sub := first
		if i%2 == 1 {
			sub = second
		}
		if _, err := s.QueueWebhookTest(ctx, testRequest(user, sub, q)); err != nil {
			t.Fatalf("test %d: %v", i+1, err)
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE webhook_test_deliveries SET requested_at = now() - interval '50 seconds' WHERE user_id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.QueueWebhookTest(ctx, testRequest(user, second, q))
	limited, ok := errors.AsType[*store.WebhookTestLimitError](err)
	if !ok || limited.RetryAfter <= 9*time.Second || limited.RetryAfter > 10*time.Second {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := s.QueueWebhookTest(ctx, testRequest(other, otherSub, q)); err != nil {
		t.Errorf("another user was limited: %v", err)
	}
	if _, err := s.QueueWebhookTest(ctx, testRequest(user, otherSub, q)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("another user's subscription: %v", err)
	}
	if n := storedTests(t, pool, user.ID.UUID); n != 10 || len(q.queued()) != 11 {
		t.Errorf("stored %d, queued %d; want 10 and 11", n, len(q.queued()))
	}

	if _, err := pool.Exec(ctx, `UPDATE webhook_test_deliveries SET requested_at = now() - interval '61 seconds' WHERE user_id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	id, err := s.QueueWebhookTest(ctx, testRequest(user, first, q))
	if err != nil {
		t.Fatalf("after the window: %v", err)
	}
	queued, err := s.QueuedWebhookTest(ctx, id)
	if err != nil || queued.ID != id || queued.EventType != store.EventAgendaChanged || queued.Subscription.ID != first.ID ||
		queued.Subscription.URL != first.URL || len(queued.SecretCiphertext) == 0 {
		t.Errorf("queued test = %+v, %v", queued, err)
	}

	q.fail = errors.New("queue down")
	if _, err := s.QueueWebhookTest(ctx, testRequest(other, otherSub, q)); err == nil {
		t.Error("a test was queued without its job")
	}
	if n := storedTests(t, pool, other.ID.UUID); n != 1 {
		t.Errorf("a test without its job was stored: %d", n)
	}
}

func TestQueueWebhookTestLimitHoldsAcrossPools(t *testing.T) {
	ctx := t.Context()
	pools := []*pgxpool.Pool{testdb.Pool(t), testdb.Pool(t)}
	f := seedDeliveryFixture(t, pools[0])
	user, sub := paidSubscription(t, pools[0], f.slug, "https://hooks.example/tests-pools", true)
	q := &recordingTestQueue{}
	const attempts = 30
	errs := make([]error, attempts)
	var wg sync.WaitGroup
	for i := range attempts {
		wg.Go(func() {
			_, errs[i] = store.New(pools[i%len(pools)]).QueueWebhookTest(ctx, testRequest(user, sub, q))
		})
	}
	wg.Wait()
	accepted := 0
	for i, err := range errs {
		if err == nil {
			accepted++
		} else if _, ok := errors.AsType[*store.WebhookTestLimitError](err); !ok {
			t.Errorf("attempt %d: %v", i, err)
		}
	}
	if accepted != 10 || storedTests(t, pools[1], user.ID.UUID) != 10 || len(q.queued()) != 10 {
		t.Errorf("accepted %d, stored %d, queued %d; want 10 each", accepted, storedTests(t, pools[1], user.ID.UUID), len(q.queued()))
	}
}

func TestWebhookTestResultIsRecordedOnce(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	f := seedDeliveryFixture(t, pool)
	user, sub := paidSubscription(t, pool, f.slug, "https://hooks.example/tests-result", true)
	q := &recordingTestQueue{}
	id, err := s.QueueWebhookTest(ctx, testRequest(user, sub, q))
	if err != nil {
		t.Fatal(err)
	}
	result := store.WebhookTestResult{
		ID: id, Meeting: store.Meeting{ID: uuid.New(), Title: "Sample", StartsAt: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)},
		StartedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC), Duration: 1500 * time.Millisecond, Error: "the endpoint did not answer in time",
	}
	if err := s.RecordWebhookTestResult(ctx, result); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordWebhookTestResult(ctx, result); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("recorded twice: %v", err)
	}
	if _, err := s.QueuedWebhookTest(ctx, id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a recorded test is still queued: %v", err)
	}
	page, err := s.ListWebhookDeliveries(ctx, user.ID, sub.ID, store.ListWebhookDeliveriesParams{})
	if err != nil || len(page.Deliveries) != 1 {
		t.Fatalf("log = %+v, %v", page, err)
	}
	d := page.Deliveries[0]
	if d.EventID.UUID != id || !d.Test || d.Succeeded || d.EventType != store.EventAgendaChanged || d.Meeting.Title != "Sample" || !d.FirstAttemptAt.Equal(result.StartedAt) ||
		len(d.Attempts) != 1 || d.Attempts[0].Duration != result.Duration || d.Attempts[0].Error == nil || *d.Attempts[0].Error != result.Error {
		t.Errorf("logged test = %+v", d)
	}

	waiting, err := s.QueueWebhookTest(ctx, testRequest(user, sub, q))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWebhookSubscription(ctx, user.ID, sub.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QueuedWebhookTest(ctx, waiting); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("a test of a deleted subscription is still queued: %v", err)
	}
	if n := storedTests(t, pool, user.ID.UUID); n != 2 {
		t.Errorf("deleting the subscription dropped tests that still count toward the limit: %d left", n)
	}
}
