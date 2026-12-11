package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func (f fakeStore) ListWebhookDeliveries(_ context.Context, userID store.UserID, subscriptionID store.WebhookSubscriptionID, params store.ListWebhookDeliveriesParams) (store.WebhookDeliveryPage, error) {
	if f.webhooks == nil {
		return store.WebhookDeliveryPage{}, errors.New("unexpected ListWebhookDeliveries")
	}
	f.webhooks.deliveryParams = append(f.webhooks.deliveryParams, params)
	if f.webhooks.deliveriesErr != nil {
		return store.WebhookDeliveryPage{}, f.webhooks.deliveriesErr
	}
	if _, err := f.webhooks.find(userID.UUID, subscriptionID.UUID); err != nil {
		return store.WebhookDeliveryPage{}, err
	}
	return f.webhooks.deliveries, nil
}

func (f fakeStore) QueueWebhookTest(_ context.Context, in store.WebhookTestRequest) (uuid.UUID, error) {
	if f.webhooks == nil {
		return uuid.Nil, errors.New("unexpected QueueWebhookTest")
	}
	if _, err := f.webhooks.find(in.UserID.UUID, in.SubscriptionID.UUID); err != nil {
		return uuid.Nil, err
	}
	if f.webhooks.queueErr != nil {
		return uuid.Nil, f.webhooks.queueErr
	}
	f.webhooks.queued = append(f.webhooks.queued, in)
	return uuid.New(), nil
}

type fakeTestQueue struct{ name string }

func (fakeTestQueue) WebhookTestQueued(context.Context, pgx.Tx, uuid.UUID) error {
	return errors.New("the fake store never enqueues")
}

var bothWebhookFlags = webhookFlags(featureflags.Accounts, featureflags.WebhookSubscriptions)

type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func decodeQueued(t *testing.T, rec *httptest.ResponseRecorder) v1.WebhookTestQueued {
	t.Helper()
	var queued v1.WebhookTestQueued
	if err := json.Unmarshal(rec.Body.Bytes(), &queued); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return queued
}

func TestListWebhookDeliveriesMapsTheLog(t *testing.T) {
	env := newWebhookEnv(t, store.PlanPaid, bothWebhookFlags)
	sub := env.add(t, env.user.ID.UUID)
	pst := time.FixedZone("PST", -8*3600)
	first := time.Date(2026, 11, 20, 1, 0, 0, 0, pst)
	status500, status204 := 500, 204
	timeout := "the endpoint did not answer in time"
	eventID, meetingID := uuid.New(), uuid.New()
	env.calls.deliveries = store.WebhookDeliveryPage{
		Deliveries: []store.WebhookDeliveryLogEntry{{
			EventID: store.EventID{UUID: eventID}, EventType: store.EventAgendaChanged,
			Meeting:        store.Meeting{ID: meetingID, Title: "Board", StartsAt: time.Date(2026, 12, 1, 10, 0, 0, 0, pst), SourceURL: "https://agency.example/m"},
			FirstAttemptAt: first, LastAttemptAt: first.Add(time.Minute), Succeeded: true,
			Attempts: []store.WebhookAttempt{
				{Attempt: 1, StartedAt: first, Duration: 1500 * time.Millisecond, StatusCode: &status500},
				{Attempt: 2, StartedAt: first.Add(16 * time.Second), Duration: 15 * time.Second, Error: &timeout},
				{Attempt: 3, StartedAt: first.Add(time.Minute), Duration: 40 * time.Millisecond, StatusCode: &status204, Succeeded: true},
			},
		}, {
			EventID: store.EventID{UUID: uuid.New()}, EventType: store.EventTranscriptReady, Meeting: store.Meeting{ID: uuid.New(), Title: "Committee", StartsAt: first}, Test: true,
			FirstAttemptAt: first, LastAttemptAt: first, Attempts: []store.WebhookAttempt{{Attempt: 1, StartedAt: first, StatusCode: &status500}},
		}},
		NextCursor: "next-page",
	}

	rec := env.do(t, http.MethodGet, "/v1/webhook-subscriptions/"+sub.ID.String()+"/deliveries?limit=2&cursor=abc", "Bearer good", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, Cache-Control %q, body %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	if got := env.calls.deliveryParams; len(got) != 1 || got[0] != (store.ListWebhookDeliveriesParams{Cursor: "abc", Limit: 2}) {
		t.Errorf("store params = %+v", got)
	}
	var list v1.WebhookDeliveryList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.NextCursor == nil || *list.NextCursor != "next-page" || len(list.Deliveries) != 2 {
		t.Fatalf("list = %+v", list)
	}
	d := list.Deliveries[0]
	if d.EventId != eventID || d.Type != v1.WebhookAgendaChanged || !d.Succeeded || d.Meeting.Id != meetingID || d.Meeting.Title != "Board" ||
		d.Meeting.SourceUrl == nil || *d.Meeting.SourceUrl != "https://agency.example/m" || d.Meeting.StartsAt.Location() != time.UTC {
		t.Errorf("delivery = %+v", d)
	}
	if d.FirstAttemptAt.Location() != time.UTC || !d.FirstAttemptAt.Equal(first) || !d.LastAttemptAt.Equal(first.Add(time.Minute)) || len(d.Attempts) != 3 {
		t.Errorf("delivery times = %+v", d)
	}
	if a := d.Attempts[0]; a.Attempt != 1 || a.DurationMs != 1500 || a.StatusCode == nil || *a.StatusCode != 500 || a.Error != nil || a.Succeeded {
		t.Errorf("attempt 1 = %+v", a)
	}
	if a := d.Attempts[1]; a.StatusCode != nil || a.Error == nil || *a.Error != timeout || a.DurationMs != 15000 {
		t.Errorf("attempt 2 = %+v", a)
	}
	if a := d.Attempts[2]; !a.Succeeded || a.StartedAt.Location() != time.UTC {
		t.Errorf("attempt 3 = %+v", a)
	}
	if list.Deliveries[1].Meeting.SourceUrl != nil {
		t.Errorf("a meeting without a source URL has one: %+v", list.Deliveries[1].Meeting)
	}
	if d.Test || !list.Deliveries[1].Test {
		t.Errorf("test marks = %v, %v; want false, true", d.Test, list.Deliveries[1].Test)
	}
	var raw struct {
		Deliveries []struct {
			Attempts []map[string]any `json:"attempts"`
		} `json:"deliveries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	attempt := raw.Deliveries[0].Attempts[0]
	if v, ok := attempt["error"]; !ok || v != nil {
		t.Errorf("error is not an explicit null: %v", attempt)
	}
}

func TestListWebhookDeliveriesLastPageAndEmptyLog(t *testing.T) {
	env := newWebhookEnv(t, store.PlanPaid, bothWebhookFlags)
	sub := env.add(t, env.user.ID.UUID)
	rec := env.do(t, http.MethodGet, "/v1/webhook-subscriptions/"+sub.ID.String()+"/deliveries", "Bearer good", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"deliveries":[],"nextCursor":null}` {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	if got := env.calls.deliveryParams; len(got) != 1 || got[0] != (store.ListWebhookDeliveriesParams{}) {
		t.Errorf("store params = %+v", got)
	}
}

func TestListWebhookDeliveriesRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		query  string
		other  bool
		err    error
		status int
		code   string
		stored bool
	}{
		{"limit 0", "?limit=0", false, nil, http.StatusBadRequest, "invalid_parameter", false},
		{"limit too big", "?limit=101", false, nil, http.StatusBadRequest, "invalid_parameter", false},
		{"limit not a number", "?limit=ten", false, nil, http.StatusBadRequest, "invalid_parameter", false},
		{"bad cursor", "?cursor=x", false, store.ErrInvalidCursor, http.StatusBadRequest, "invalid_cursor", true},
		{"another user's", "", true, nil, http.StatusNotFound, "not_found", true},
		{"store error", "", false, errors.New("boom"), http.StatusInternalServerError, "internal_error", true},
	} {
		env := newWebhookEnv(t, store.PlanPaid, bothWebhookFlags)
		owner := env.user.ID
		if tc.other {
			owner = store.UserID{UUID: uuid.New()}
		}
		sub := env.add(t, owner.UUID)
		env.calls.deliveriesErr = tc.err
		rec := env.do(t, http.MethodGet, "/v1/webhook-subscriptions/"+sub.ID.String()+"/deliveries"+tc.query, "Bearer good", "")
		if rec.Code != tc.status || decodeError(t, rec).Code != tc.code {
			t.Errorf("%s: status %d, body %s; want %d %s", tc.name, rec.Code, rec.Body, tc.status, tc.code)
		}
		if tc.name != "limit not a number" && rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: Cache-Control = %q", tc.name, rec.Header().Get("Cache-Control"))
		}
		if (len(env.calls.deliveryParams) > 0) != tc.stored {
			t.Errorf("%s: store called %d times", tc.name, len(env.calls.deliveryParams))
		}
	}
	env := newWebhookEnv(t, store.PlanPaid, bothWebhookFlags)
	if rec := env.do(t, http.MethodGet, "/v1/webhook-subscriptions/not-a-uuid/deliveries", "Bearer good", ""); rec.Code != http.StatusBadRequest || decodeError(t, rec).Code != "invalid_parameter" {
		t.Errorf("bad id: %d %s", rec.Code, rec.Body)
	}
	if rec := env.do(t, http.MethodPost, "/v1/webhook-subscriptions/"+uuid.NewString()+"/deliveries", "Bearer good", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST deliveries: %d %s", rec.Code, rec.Body)
	}
}

func newTestSendEnv(t *testing.T, opts ...HandlerOption) (webhookEnv, store.WebhookSubscription, fakeTestQueue) {
	t.Helper()
	queue := fakeTestQueue{name: "webhooks"}
	env := newWebhookEnv(t, store.PlanPaid, bothWebhookFlags, append([]HandlerOption{WithWebhookTestQueue(queue)}, opts...)...)
	sub := env.add(t, env.user.ID.UUID)
	return env, sub, queue
}

func testPath(id uuid.UUID) string { return "/v1/webhook-subscriptions/" + id.String() + "/test" }

func TestSendWebhookTestQueuesItAndAnswersAtOnce(t *testing.T) {
	env, sub, queue := newTestSendEnv(t)
	rec := env.do(t, http.MethodPost, testPath(sub.ID.UUID), "Bearer good", "")
	if rec.Code != http.StatusAccepted || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, Cache-Control %q, body %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	queued := decodeQueued(t, rec)
	if queued.Id == uuid.Nil || queued.Type != v1.WebhookAgendaPublished {
		t.Errorf("answer = %s", rec.Body)
	}
	want := store.WebhookTestRequest{
		UserID: env.user.ID, SubscriptionID: sub.ID, EventType: store.EventAgendaPublished,
		Limit: maxWebhookTestsPerUser, Window: webhookTestWindow, Queue: queue,
	}
	if got := env.calls.queued; len(got) != 1 || got[0] != want {
		t.Fatalf("queued = %+v, want %+v", got, want)
	}
	if strings.Contains(env.logs.String(), sub.URL) {
		t.Errorf("the URL was logged: %s", env.logs)
	}
	if !strings.Contains(env.logs.String(), `"msg":"webhook test queued"`) || !strings.Contains(env.logs.String(), queued.Id.String()) {
		t.Errorf("no log line with the test id: %s", env.logs)
	}
}

func TestSendWebhookTestOfEachType(t *testing.T) {
	for _, tc := range []struct {
		body string
		want v1.WebhookEventType
	}{
		{"", v1.WebhookAgendaPublished},
		{`{}`, v1.WebhookAgendaPublished},
		{`null`, v1.WebhookAgendaPublished},
		{`{"type":"agenda_published"}`, v1.WebhookAgendaPublished},
		{`{"type":"agenda_changed"}`, v1.WebhookAgendaChanged},
		{`{"type":"transcript_ready","other":1}`, v1.WebhookTranscriptReady},
	} {
		env, sub, _ := newTestSendEnv(t)
		rec := env.do(t, http.MethodPost, testPath(sub.ID.UUID), "Bearer good", tc.body)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%q: status %d, body %s", tc.body, rec.Code, rec.Body)
		}
		queued := env.calls.queued
		if decodeQueued(t, rec).Type != tc.want || len(queued) != 1 || queued[0].EventType != store.EventType(tc.want) {
			t.Errorf("%q: answer %s, queued %+v", tc.body, rec.Body, queued)
		}
	}
}

func TestSendWebhookTestToAPausedSubscription(t *testing.T) {
	env, sub, _ := newTestSendEnv(t)
	env.calls.subs[0].Status = store.WebhookPaused
	if rec := env.do(t, http.MethodPost, testPath(sub.ID.UUID), "Bearer good", ""); rec.Code != http.StatusAccepted || len(env.calls.queued) != 1 {
		t.Errorf("status %d, body %s, %d queued", rec.Code, rec.Body, len(env.calls.queued))
	}
	if env.calls.subs[0].Status != store.WebhookPaused || len(env.calls.updates) != 0 {
		t.Errorf("the subscription changed: %+v", env.calls)
	}
}

func TestSendWebhookTestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(env webhookEnv, sub *store.WebhookSubscription)
		opts   []HandlerOption
		body   string
		status int
		code   string
	}{
		{"unknown type", nil, nil, `{"type":"meeting_cancelled"}`, http.StatusBadRequest, "invalid_event_type"},
		{"empty type", nil, nil, `{"type":""}`, http.StatusBadRequest, "invalid_event_type"},
		{"not an object", nil, nil, `[1]`, http.StatusBadRequest, "invalid_body"},
		{"no queue", nil, []HandlerOption{WithWebhookTestQueue(nil)}, "", http.StatusServiceUnavailable, "webhooks_not_configured"},
		{"no secret key", nil, []HandlerOption{WithWebhookSealer(nil)}, "", http.StatusServiceUnavailable, "webhooks_not_configured"},
		{"another user's", func(env webhookEnv, _ *store.WebhookSubscription) {
			env.calls.subs[0].UserID = store.UserID{UUID: uuid.New()}
		}, nil, "", http.StatusNotFound, "not_found"},
		{"unknown id", func(_ webhookEnv, sub *store.WebhookSubscription) {
			sub.ID = store.WebhookSubscriptionID{UUID: uuid.New()}
		}, nil, "", http.StatusNotFound, "not_found"},
		{"store error", func(env webhookEnv, _ *store.WebhookSubscription) {
			env.calls.queueErr = errors.New("boom")
		}, nil, "", http.StatusInternalServerError, "internal_error"},
	} {
		env, sub, _ := newTestSendEnv(t, tc.opts...)
		if tc.setup != nil {
			tc.setup(env, &sub)
		}
		rec := env.do(t, http.MethodPost, testPath(sub.ID.UUID), "Bearer good", tc.body)
		if rec.Code != tc.status || decodeError(t, rec).Code != tc.code || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: status %d, body %s, Cache-Control %q; want %d %s", tc.name, rec.Code, rec.Body, rec.Header().Get("Cache-Control"), tc.status, tc.code)
		}
		if len(env.calls.queued) != 0 {
			t.Errorf("%s: a test was queued", tc.name)
		}
	}
}

func TestSendWebhookTestOverTheLimit(t *testing.T) {
	for _, tc := range []struct {
		wait time.Duration
		want string
	}{
		{49200 * time.Millisecond, "50"},
		{1500 * time.Millisecond, "2"},
		{0, "1"},
		{-time.Second, "1"},
	} {
		env, sub, _ := newTestSendEnv(t)
		env.calls.queueErr = &store.WebhookTestLimitError{RetryAfter: tc.wait}
		rec := env.do(t, http.MethodPost, testPath(sub.ID.UUID), "Bearer good", "")
		if rec.Code != http.StatusTooManyRequests || decodeError(t, rec).Code != "test_limit_reached" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status %d, body %s", tc.wait, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Retry-After"); got != tc.want {
			t.Errorf("%s: Retry-After = %q, want %s", tc.wait, got, tc.want)
		}
		if !strings.Contains(env.logs.String(), `"reason":"rate_limited"`) {
			t.Errorf("refusal not logged: %s", env.logs)
		}
	}
}
