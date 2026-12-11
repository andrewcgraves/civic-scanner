//go:build integration

package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
)

const retryKindForRetentionTest = "deliver_webhook_retention_test"

func deliveryJob(t *testing.T, pool *pgxpool.Pool, subID, eventID uuid.UUID, state string) {
	t.Helper()
	ctx := t.Context()
	var finalizedAt *time.Time
	if state == "completed" || state == "discarded" || state == "cancelled" {
		now := time.Now()
		finalizedAt = &now
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO river_job (kind, args, queue, state, finalized_at, max_attempts, attempt)
VALUES ($1, jsonb_build_object('subscription_id', $2::text, 'event_id', $3::text), 'retention_test', $4, $5, 8, 1)`,
		retryKindForRetentionTest, subID, eventID, state, finalizedAt); err != nil {
		t.Fatalf("insert %s delivery job: %v", state, err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM river_job WHERE kind = $1`, retryKindForRetentionTest)
	})
}

func loggedEvents(t *testing.T, s *store.Store, userID, subID uuid.UUID) map[uuid.UUID]int {
	t.Helper()
	page, err := s.ListWebhookDeliveries(t.Context(), store.UserID{UUID: userID}, store.WebhookSubscriptionID{UUID: subID}, store.ListWebhookDeliveriesParams{Limit: store.MaxWebhookDeliveriesLimit})
	if err != nil {
		t.Fatal(err)
	}
	events := map[uuid.UUID]int{}
	for _, d := range page.Deliveries {
		events[d.EventID.UUID] = len(d.Attempts)
	}
	return events
}

func TestOldWebhookAttemptsAreDeletedUnlessRecentOrStillRetried(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	f := seedDeliveryFixture(t, pool)
	user, sub := paidSubscription(t, pool, f.slug, "https://hooks.example/retention", true)
	before := time.Date(1990, 6, 1, 0, 0, 0, 0, time.UTC)
	old := f.event
	recent := recordEvent(t, pool, f.meeting.ID)
	spanning := recordEvent(t, pool, f.meeting.ID)
	retrying := recordEvent(t, pool, f.meeting.ID)
	finished := recordEvent(t, pool, f.meeting.ID)

	recordAttempt(t, s, sub.ID, old.ID, 1, before.Add(-48*time.Hour), 500, false)
	recordAttempt(t, s, sub.ID, old.ID, 2, before.Add(-47*time.Hour), 204, true)
	recordAttempt(t, s, sub.ID, recent.ID, 1, before, 204, true)
	recordAttempt(t, s, sub.ID, spanning.ID, 1, before.Add(-time.Hour), 500, false)
	recordAttempt(t, s, sub.ID, spanning.ID, 2, before.Add(time.Hour), 204, true)
	recordAttempt(t, s, sub.ID, retrying.ID, 1, before.Add(-72*time.Hour), 0, false)
	recordAttempt(t, s, sub.ID, finished.ID, 1, before.Add(-72*time.Hour), 503, false)
	deliveryJob(t, pool, sub.ID.UUID, retrying.ID.UUID, "retryable")
	deliveryJob(t, pool, sub.ID.UUID, finished.ID.UUID, "discarded")

	deleted, err := s.DeleteOldWebhookAttempts(ctx, store.OldWebhookAttemptsParams{Before: before, RetryKind: retryKindForRetentionTest, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Errorf("deleted %d deliveries, want 2", deleted)
	}
	want := map[uuid.UUID]int{recent.ID.UUID: 1, spanning.ID.UUID: 2, retrying.ID.UUID: 1}
	got := loggedEvents(t, s, user.ID.UUID, sub.ID.UUID)
	if len(got) != len(want) {
		t.Errorf("logged deliveries = %v, want %v", got, want)
	}
	for id, attempts := range want {
		if got[id] != attempts {
			t.Errorf("delivery of event %s has %d attempts, want %d", id, got[id], attempts)
		}
	}

	if deleted, err = s.DeleteOldWebhookAttempts(ctx, store.OldWebhookAttemptsParams{Before: before, RetryKind: retryKindForRetentionTest, Limit: 100}); err != nil || deleted != 0 {
		t.Errorf("second run deleted %d, %v; want 0", deleted, err)
	}
}

func TestOldWebhookAttemptsAreDeletedInBatches(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	f := seedDeliveryFixture(t, pool)
	user, sub := paidSubscription(t, pool, f.slug, "https://hooks.example/retention-batches", true)
	before := time.Date(1990, 6, 1, 0, 0, 0, 0, time.UTC)
	second := recordEvent(t, pool, f.meeting.ID)
	third := recordEvent(t, pool, f.meeting.ID)
	for i, e := range []uuid.UUID{f.event.ID.UUID, second.ID.UUID, third.ID.UUID} {
		recordAttempt(t, s, sub.ID, store.EventID{UUID: e}, 1, before.Add(-time.Duration(i+1)*time.Hour), 500, false)
		recordAttempt(t, s, sub.ID, store.EventID{UUID: e}, 2, before.Add(-time.Duration(i+1)*time.Minute), 204, true)
	}

	params := store.OldWebhookAttemptsParams{Before: before, RetryKind: retryKindForRetentionTest, Limit: 2}
	for i, want := range []int{2, 1, 0} {
		deleted, err := s.DeleteOldWebhookAttempts(ctx, params)
		if err != nil || deleted != want {
			t.Fatalf("batch %d deleted %d, %v; want %d", i, deleted, err, want)
		}
	}
	if got := loggedEvents(t, s, user.ID.UUID, sub.ID.UUID); len(got) != 0 {
		t.Errorf("deliveries left = %v", got)
	}
}

func TestOldWebhookTestsAreDeletedWithTheAttempts(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	s := store.New(pool)
	f := seedDeliveryFixture(t, pool)
	user, sub := paidSubscription(t, pool, f.slug, "https://hooks.example/retention-tests", true)
	before := time.Date(1990, 6, 1, 0, 0, 0, 0, time.UTC)
	q := &recordingTestQueue{}
	var ids []uuid.UUID
	for range 4 {
		id, err := s.QueueWebhookTest(ctx, testRequest(user, sub, q))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for i, at := range []time.Time{before.Add(-48 * time.Hour), before.Add(-time.Hour), before.Add(-time.Minute), before} {
		if _, err := pool.Exec(ctx, `UPDATE webhook_test_deliveries SET requested_at = $2 WHERE id = $1`, ids[i], at); err != nil {
			t.Fatal(err)
		}
	}
	recordAttempt(t, s, sub.ID, f.event.ID, 1, before.Add(-time.Hour), 500, false)

	params := store.OldWebhookAttemptsParams{Before: before, RetryKind: retryKindForRetentionTest, Limit: 2}
	for i, want := range []int{3, 1, 0} {
		deleted, err := s.DeleteOldWebhookAttempts(ctx, params)
		if err != nil || deleted != want {
			t.Fatalf("batch %d deleted %d, %v; want %d", i, deleted, err, want)
		}
	}
	rows, err := pool.Query(ctx, `SELECT id FROM webhook_test_deliveries WHERE user_id = $1`, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	left, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(left) != 1 || left[0] != ids[3] {
		t.Errorf("tests left = %v, %v; want only %s", left, err, ids[3])
	}
}
