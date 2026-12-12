//go:build integration

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi/spectest"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpapi"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/jobs"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks/webhookstest"
)

func webhookFlagsOn(_ context.Context, flag featureflags.Key) bool {
	return slices.Contains([]featureflags.Key{featureflags.Accounts, featureflags.WebhookSubscriptions}, flag)
}

func testSealer(t *testing.T) *webhooks.Sealer {
	t.Helper()
	sealer, err := webhooks.NewSealer(config.NewSecret(string(bytes.Repeat([]byte{9}, config.WebhookSecretKeyBytes))), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	return sealer
}

func testQueue(t *testing.T, pool *pgxpool.Pool) jobs.EnqueueWebhookTest {
	t.Helper()
	inserter, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	queue := "httpapi_webhook_tests_" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(t.Context()), `DELETE FROM river_job WHERE queue = $1`, queue)
	})
	return jobs.EnqueueWebhookTest{Client: inserter, Queue: queue}
}

type queuedTestJob struct {
	TestID      uuid.UUID
	MaxAttempts int
}

func queuedTestJobs(t *testing.T, pool *pgxpool.Pool, queue string) []queuedTestJob {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT (args->>'test_id')::uuid, max_attempts FROM river_job WHERE kind = $1 AND queue = $2 ORDER BY id`,
		jobs.DeliverWebhookTestArgs{}.Kind(), queue)
	if err != nil {
		t.Fatal(err)
	}
	queued, err := pgx.CollectRows(rows, pgx.RowToStructByPos[queuedTestJob])
	if err != nil {
		t.Fatal(err)
	}
	return queued
}

func seedLogAgency(t *testing.T, pool *pgxpool.Pool) (string, uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	slug := "civ53-" + uuid.NewString()
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ($1, 'Log Agency', 'live', 'https://example.com') RETURNING id`, slug).Scan(&agencyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.WithoutCancel(ctx)
		_, _ = pool.Exec(bg, `DELETE FROM meeting_events WHERE meeting_id IN (SELECT id FROM meetings WHERE agency_id = $1)`, agencyID)
		_, _ = pool.Exec(bg, `DELETE FROM meetings WHERE agency_id = $1`, agencyID)
		_, _ = pool.Exec(bg, `DELETE FROM agencies WHERE id = $1`, agencyID)
	})
	return slug, agencyID
}

func payFor(t *testing.T, pool *pgxpool.Pool, workosIDs ...string) {
	t.Helper()
	for _, workosID := range workosIDs {
		if _, err := pool.Exec(t.Context(), `UPDATE users SET plan = 'paid' WHERE workos_user_id = $1`, workosID); err != nil {
			t.Fatal(err)
		}
	}
}

func queueTest(t *testing.T, url, token, body string) v1.WebhookTestQueued {
	t.Helper()
	status, header, raw := callJSON(t, http.MethodPost, url, token, body)
	if status != http.StatusAccepted || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("test: %d %s", status, raw)
	}
	var queued v1.WebhookTestQueued
	if err := json.Unmarshal(raw, &queued); err != nil {
		t.Fatal(err)
	}
	return queued
}

func loggedDeliveries(t *testing.T, url, token string) []v1.WebhookDelivery {
	t.Helper()
	status, _, raw := callJSON(t, http.MethodGet, url+"?limit=100", token, "")
	if status != http.StatusOK {
		t.Fatalf("log: %d %s", status, raw)
	}
	var page v1.WebhookDeliveryList
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	return page.Deliveries
}

func findDelivery(deliveries []v1.WebhookDelivery, id uuid.UUID) (v1.WebhookDelivery, bool) {
	for _, d := range deliveries {
		if d.EventId == id {
			return d, true
		}
	}
	return v1.WebhookDelivery{}, false
}

func TestWebhookDeliveryLogAndQueuedTestAgainstPostgres(t *testing.T) {
	ctx := t.Context()
	pool := testdb.Pool(t)
	db := store.New(pool)
	sealer := testSealer(t)
	queue := testQueue(t, pool)
	receiver := webhookstest.NewReceiver(t, "", nil)
	worker := &webhooks.Delivery{
		Store:     db,
		Sealer:    sealer,
		Sender:    webhooks.NewSender("civic-scanner-test", receiver.SenderOptions()...),
		Addresses: receiver.AddressCheck(),
		Clock:     clock.System{},
		Logger:    slog.New(slog.DiscardHandler),
	}
	s := newAuthServer(t, webhookFlagsOn,
		httpapi.WithWebhookSealer(sealer),
		httpapi.WithWebhookAddressCheck(webhooks.AddressCheck{Allow: netip.Addr.IsLoopback}),
		httpapi.WithWebhookTestQueue(queue),
	)
	strangerID := "user_integration_" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM users WHERE workos_user_id = $1`, strangerID)
	})
	owner := signedToken(t, s.key, "k1", s.claims(s.users, 5*time.Minute))
	stranger := signedToken(t, s.key, "k1", s.claims(strangerID, 5*time.Minute))

	slug, agencyID := seedLogAgency(t, pool)
	base := s.url + "/v1/webhook-subscriptions"
	for _, token := range []string{owner, stranger} {
		if status, _, raw := callJSON(t, http.MethodGet, base, token, ""); status != http.StatusPaymentRequired {
			t.Fatalf("free user: %d %s", status, raw)
		}
	}
	payFor(t, pool, s.users, strangerID)

	status, _, raw := callJSON(t, http.MethodPost, base, owner, `{"agency":"`+slug+`","url":"`+receiver.URL()+`"}`)
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, raw)
	}
	var created v1.WebhookSubscriptionWithSecret
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	receiver.SetSecret(created.Secret)
	one := base + "/" + created.Id.String()

	queued := queueTest(t, one+"/test", owner, `{"type":"agenda_changed"}`)
	if queued.Type != v1.WebhookAgendaChanged {
		t.Fatalf("queued = %+v", queued)
	}
	if n := len(receiver.Deliveries()); n != 0 {
		t.Fatalf("the API sent the test itself: %d requests reached the endpoint", n)
	}
	if got := queuedTestJobs(t, pool, queue.Queue); len(got) != 1 || got[0].TestID != queued.Id || got[0].MaxAttempts != 1 {
		t.Fatalf("queued jobs = %+v", got)
	}
	if status, _, raw := callJSON(t, http.MethodGet, one+"/deliveries", owner, ""); status != http.StatusOK || string(bytes.TrimSpace(raw)) != `{"deliveries":[],"nextCursor":null}` {
		t.Fatalf("log while the test waits: %d %s", status, raw)
	}

	sent, err := worker.Test(ctx, queued.Id)
	if err != nil || !sent.Result.Succeeded() {
		t.Fatalf("worker: %+v, %v", sent, err)
	}
	deliveries := receiver.Deliveries()
	if len(deliveries) != 1 || deliveries[0].VerifyErr != nil || deliveries[0].Header.Get("webhook-id") != queued.Id.String() {
		t.Fatalf("receiver got %+v", deliveries)
	}
	var body v1.WebhookEventV1
	if err := json.Unmarshal(deliveries[0].Body, &body); err != nil || body.Test == nil || !*body.Test || body.Id != queued.Id || body.Type != v1.WebhookAgendaChanged ||
		body.Agency.Slug != slug || body.Agency.Name != "Log Agency" {
		t.Fatalf("test body = %s, %v", deliveries[0].Body, err)
	}
	logged := loggedDeliveries(t, one+"/deliveries", owner)
	entry, ok := findDelivery(logged, queued.Id)
	if len(logged) != 1 || !ok || !entry.Test || !entry.Succeeded || entry.Type != v1.WebhookAgendaChanged || entry.Meeting.Id != body.Meeting.Id ||
		entry.Meeting.Title != webhooks.SampleMeetingTitle || len(entry.Attempts) != 1 || entry.Attempts[0].StatusCode == nil || *entry.Attempts[0].StatusCode != http.StatusNoContent {
		t.Fatalf("log after the test = %+v", logged)
	}

	if status, _, raw := callJSON(t, http.MethodPost, one+"/test", stranger, ""); status != http.StatusNotFound {
		t.Errorf("stranger's test: %d %s", status, raw)
	}
	if status, _, raw := callJSON(t, http.MethodGet, one+"/deliveries", stranger, ""); status != http.StatusNotFound {
		t.Errorf("stranger's log: %d %s", status, raw)
	}
	if got := queuedTestJobs(t, pool, queue.Queue); len(got) != 1 {
		t.Errorf("the stranger's test was queued: %+v", got)
	}

	meeting, _, err := db.UpsertMeeting(ctx, store.MeetingInput{
		AgencyID: agencyID, Title: "Board", StartsAt: time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC), Status: "scheduled", SourceID: "civ53",
	})
	if err != nil {
		t.Fatal(err)
	}
	var events []store.MeetingEvent
	for range 3 {
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			e, err := db.RecordMeetingEventTx(ctx, tx, store.MeetingEventInput{
				Type: store.EventTranscriptReady, MeetingID: meeting.ID,
				Payload: store.TranscriptEventPayload{TranscriptID: uuid.New(), RecordingID: uuid.New()},
			})
			events = append(events, e)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	for i, e := range events {
		for attempt := 1; attempt <= i+1; attempt++ {
			if err := db.RecordWebhookAttempt(ctx, store.WebhookAttemptInput{
				SubscriptionID: store.WebhookSubscriptionID{UUID: created.Id}, EventID: e.ID, Attempt: attempt, StartedAt: at.Add(time.Duration(i)*time.Minute + time.Duration(attempt)*time.Second),
				Duration: 20 * time.Millisecond, StatusCode: 500,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}

	var listed []v1.WebhookDelivery
	cursor := ""
	for pages := 0; pages < 5; pages++ {
		url := one + "/deliveries?limit=2"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		status, _, raw := callJSON(t, http.MethodGet, url, owner, "")
		if status != http.StatusOK {
			t.Fatalf("log page %d: %d %s", pages, status, raw)
		}
		var page v1.WebhookDeliveryList
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		listed = append(listed, page.Deliveries...)
		if page.NextCursor == nil {
			break
		}
		cursor = *page.NextCursor
	}
	if len(listed) != 4 || listed[0].EventId != queued.Id || !listed[0].Test {
		t.Fatalf("listed %+v", listed)
	}
	for i, d := range listed[1:] {
		want := events[len(events)-1-i]
		if d.EventId != want.ID.UUID || d.Test || d.Type != v1.WebhookTranscriptReady || d.Meeting.Id != meeting.ID || d.Succeeded || len(d.Attempts) != len(events)-i {
			t.Errorf("delivery %d = %+v", i, d)
		}
	}

	if status, _, raw := callJSON(t, http.MethodGet, one+"/deliveries?cursor=bogus", owner, ""); status != http.StatusBadRequest {
		t.Errorf("bad cursor: %d %s", status, raw)
	}

	status, _, raw = callJSON(t, http.MethodPost, one+"/secret", owner, "")
	if status != http.StatusOK {
		t.Fatalf("rotate: %d %s", status, raw)
	}
	var rotated v1.WebhookSubscriptionWithSecret
	if err := json.Unmarshal(raw, &rotated); err != nil {
		t.Fatal(err)
	}
	stale := queueTest(t, one+"/test", owner, "")
	if _, err := worker.Test(ctx, stale.Id); err != nil {
		t.Fatal(err)
	}
	if d, ok := findDelivery(loggedDeliveries(t, one+"/deliveries", owner), stale.Id); !ok || d.Succeeded || d.Attempts[0].StatusCode == nil || *d.Attempts[0].StatusCode != http.StatusUnauthorized {
		t.Fatalf("test with the old secret at the receiver: %+v", d)
	}
	receiver.SetSecret(rotated.Secret)
	fresh := queueTest(t, one+"/test", owner, "")
	if _, err := worker.Test(ctx, fresh.Id); err != nil {
		t.Fatal(err)
	}
	if d, ok := findDelivery(loggedDeliveries(t, one+"/deliveries", owner), fresh.Id); !ok || !d.Succeeded {
		t.Fatalf("test with the new secret: %+v", d)
	}

	if _, err := pool.Exec(ctx, `UPDATE webhook_subscriptions SET url = 'https://10.0.0.5/hook' WHERE id = $1`, created.Id); err != nil {
		t.Fatal(err)
	}
	reached := len(receiver.Deliveries())
	refused := queueTest(t, one+"/test", owner, "")
	if _, err := worker.Test(ctx, refused.Id); err != nil {
		t.Fatal(err)
	}
	if d, ok := findDelivery(loggedDeliveries(t, one+"/deliveries", owner), refused.Id); !ok || d.Succeeded || d.Attempts[0].Error == nil || d.Attempts[0].StatusCode != nil {
		t.Fatalf("test to a private address: %+v", d)
	}
	if len(receiver.Deliveries()) != reached {
		t.Error("a refused test reached the receiver")
	}
	var (
		failures int
		state    string
	)
	if err := pool.QueryRow(ctx, `SELECT consecutive_failed_events, status FROM webhook_subscriptions WHERE id = $1`, created.Id).Scan(&failures, &state); err != nil ||
		failures != 0 || state != string(store.WebhookActive) {
		t.Errorf("failed tests counted toward pausing: %d %s, %v", failures, state, err)
	}
}

func TestWebhookTestLimitHoldsAcrossReplicas(t *testing.T) {
	ctx := t.Context()
	sealer := testSealer(t)
	receiver := webhookstest.NewReceiver(t, "", nil)
	first := newAuthServer(t, webhookFlagsOn,
		httpapi.WithWebhookSealer(sealer),
		httpapi.WithWebhookAddressCheck(webhooks.AddressCheck{Allow: netip.Addr.IsLoopback}),
	)
	pools := []*pgxpool.Pool{testdb.Pool(t), testdb.Pool(t)}
	queue := testQueue(t, pools[0])
	replicas := make([]string, len(pools))
	for i, pool := range pools {
		h := httpapi.NewHandler(store.New(pool), slog.New(slog.DiscardHandler), "test",
			httpapi.WithAuthenticator(first.verifier), httpapi.WithFlags(webhookFlagsOn), httpapi.WithWebhookSealer(sealer),
			httpapi.WithWebhookAddressCheck(webhooks.AddressCheck{Allow: netip.Addr.IsLoopback}),
			httpapi.WithWebhookTestQueue(jobs.EnqueueWebhookTest{Client: queue.Client, Queue: queue.Queue}))
		srv := httptest.NewServer(spectest.Checked(t, httpapi.NewRouter(h, slog.New(slog.DiscardHandler))))
		t.Cleanup(srv.Close)
		replicas[i] = srv.URL + "/v1/webhook-subscriptions"
	}
	owner := signedToken(t, first.key, "k1", first.claims(first.users, 5*time.Minute))
	slug, _ := seedLogAgency(t, pools[0])
	if status, _, raw := callJSON(t, http.MethodGet, replicas[0], owner, ""); status != http.StatusPaymentRequired {
		t.Fatalf("free user: %d %s", status, raw)
	}
	payFor(t, pools[0], first.users)
	var ids []uuid.UUID
	for n := range 2 {
		status, _, raw := callJSON(t, http.MethodPost, replicas[n], owner, `{"agency":"`+slug+`","url":"`+receiver.URL()+"&n="+strconv.Itoa(n)+`"}`)
		if status != http.StatusCreated {
			t.Fatalf("create: %d %s", status, raw)
		}
		var created v1.WebhookSubscriptionWithSecret
		if err := json.Unmarshal(raw, &created); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, created.Id)
	}

	const requests = 24
	type answer struct {
		status     int
		retryAfter string
	}
	answers := make([]answer, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			url := replicas[i%len(replicas)] + "/" + ids[(i/2)%len(ids)].String() + "/test"
			status, header, _ := callJSON(t, http.MethodPost, url, owner, "")
			answers[i] = answer{status, header.Get("Retry-After")}
		})
	}
	wg.Wait()

	accepted := 0
	for i, a := range answers {
		switch a.status {
		case http.StatusAccepted:
			accepted++
		case http.StatusTooManyRequests:
			if wait, err := strconv.Atoi(a.retryAfter); err != nil || wait < 1 || wait > 60 {
				t.Errorf("request %d: Retry-After = %q", i, a.retryAfter)
			}
		default:
			t.Errorf("request %d: status %d", i, a.status)
		}
	}
	if accepted != 10 {
		t.Errorf("%d tests accepted across two replicas, want 10", accepted)
	}
	var stored int
	if err := pools[1].QueryRow(ctx, `SELECT count(*) FROM webhook_test_deliveries t JOIN users u ON u.id = t.user_id WHERE u.workos_user_id = $1`, first.users).Scan(&stored); err != nil || stored != 10 {
		t.Errorf("stored tests = %d, %v; want 10", stored, err)
	}
	if got := queuedTestJobs(t, pools[0], queue.Queue); len(got) != 10 {
		t.Errorf("queued jobs = %d, want 10", len(got))
	}
	if n := len(receiver.Deliveries()); n != 0 {
		t.Errorf("the API reached the endpoint %d times", n)
	}

	if status, _, raw := callJSON(t, http.MethodDelete, replicas[0]+"/"+ids[0].String(), owner, ""); status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", status, raw)
	}
	if status, _, raw := callJSON(t, http.MethodPost, replicas[1]+"/"+ids[1].String()+"/test", owner, ""); status != http.StatusTooManyRequests {
		t.Errorf("deleting a subscription freed the limit: %d %s", status, raw)
	}
}
