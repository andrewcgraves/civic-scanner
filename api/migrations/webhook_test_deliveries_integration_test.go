//go:build integration

package migrations

import (
	"strings"
	"testing"
)

func TestWebhookTestDeliveriesMigration(t *testing.T) {
	ctx := t.Context()
	provider, pool, schema := isolatedProvider(t)

	if _, err := provider.UpTo(ctx, 26); err != nil {
		t.Fatalf("UpTo(26): %v", err)
	}
	var userID, agencyID, subID string
	if err := pool.QueryRow(ctx, `INSERT INTO users (workos_user_id) VALUES ('user_tests') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ('tests', 'T', 'live', 'https://t.example') RETURNING id`).Scan(&agencyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO webhook_subscriptions (id, user_id, agency_id, url, payload_version, secret_ciphertext)
VALUES (gen_random_uuid(), $1, $2, 'https://hooks.example/t', 'v1', '\x01') RETURNING id`, userID, agencyID).Scan(&subID); err != nil {
		t.Fatal(err)
	}

	queue := `INSERT INTO webhook_test_deliveries (id, user_id, subscription_id, event_type, requested_at) VALUES (gen_random_uuid(), $1, $2, $3, now()) RETURNING id`
	var waiting string
	if err := pool.QueryRow(ctx, queue, userID, subID, "agenda_changed").Scan(&waiting); err != nil {
		t.Fatalf("a queued test: %v", err)
	}
	if _, err := pool.Exec(ctx, queue, userID, subID, "meeting_cancelled"); err == nil {
		t.Error("an unknown event type was accepted")
	} else if _, constraint := pgCode(err); constraint != "webhook_test_deliveries_event_type_check" {
		t.Errorf("unknown event type: %v", err)
	}

	record := `UPDATE webhook_test_deliveries SET meeting_id = gen_random_uuid(), meeting_title = 'Sample', meeting_starts_at = now(),
started_at = now(), duration_ms = $2, status_code = $3, error = $4, succeeded = $5 WHERE id = $1`
	for name, tc := range map[string]struct {
		row        []any
		constraint string
	}{
		"negative duration":  {[]any{-1, 204, nil, true}, "webhook_test_deliveries_duration_check"},
		"bad status":         {[]any{1, 99, nil, false}, "webhook_test_deliveries_status_code_check"},
		"long error":         {[]any{1, nil, strings.Repeat("x", 501), false}, "webhook_test_deliveries_error_check"},
		"success with 500":   {[]any{1, 500, nil, true}, "webhook_test_deliveries_outcome_check"},
		"failure with none":  {[]any{1, nil, nil, false}, "webhook_test_deliveries_outcome_check"},
		"result with no run": {[]any{nil, 204, nil, true}, "webhook_test_deliveries_outcome_check"},
	} {
		_, err := pool.Exec(ctx, record, append([]any{waiting}, tc.row...)...)
		if _, constraint := pgCode(err); constraint != tc.constraint {
			t.Errorf("%s: err = %v, want %s", name, err, tc.constraint)
		}
	}
	for name, row := range map[string][]any{
		"delivered": {12, 204, nil, true},
		"no answer": {15000, nil, "timeout", false},
	} {
		var id string
		if err := pool.QueryRow(ctx, queue, userID, subID, "transcript_ready").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, record, append([]any{id}, row...)...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := pool.Exec(ctx, `DELETE FROM webhook_subscriptions WHERE id = $1`, subID); err != nil {
		t.Fatal(err)
	}
	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM webhook_test_deliveries WHERE subscription_id IS NULL AND user_id = $1`, userID).Scan(&kept); err != nil || kept != 3 {
		t.Errorf("tests kept after deleting the subscription = %d, %v; want 3", kept, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM webhook_test_deliveries`).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("tests left after deleting the user = %d, %v", kept, err)
	}

	if _, err := provider.DownTo(ctx, 25); err != nil {
		t.Fatalf("DownTo(25): %v", err)
	}
	if tableExists(t, pool, schema, "webhook_test_deliveries") {
		t.Error("webhook_test_deliveries still exists after rolling back 00026")
	}
	if !tableExists(t, pool, schema, "webhook_delivery_attempts") {
		t.Error("rolling back 00026 dropped an earlier table")
	}
}
