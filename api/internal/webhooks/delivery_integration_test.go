//go:build integration

package webhooks_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/open-feature/go-sdk/openfeature"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks/webhookstest"
)

var deliveryNow = time.Date(2026, 11, 18, 9, 30, 15, 0, time.UTC)

type recordingSender struct {
	mu       sync.Mutex
	result   webhooks.Result
	requests []webhooks.Request
}

func (s *recordingSender) Send(_ context.Context, req webhooks.Request) webhooks.Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, req)
	return s.result
}

func (s *recordingSender) sent() []webhooks.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]webhooks.Request(nil), s.requests...)
}

type publicResolver struct{}

func (publicResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if strings.HasPrefix(host, "missing.") {
		return nil, errors.New("no such host")
	}
	if strings.HasPrefix(host, "internal.") {
		return []netip.Addr{netip.MustParseAddr("10.0.0.7")}, nil
	}
	return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
}

type deliveryFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	st       *store.Store
	sender   *recordingSender
	d        *webhooks.Delivery
	logs     *bytes.Buffer
	user     store.User
	sub      store.WebhookSubscription
	secret   config.Secret
	slug     string
	meeting  store.Meeting
	event    store.MeetingEvent
	flagsOff map[featureflags.Key]bool
}

func newDeliveryFixture(t *testing.T) *deliveryFixture {
	t.Helper()
	ctx := t.Context()
	pool := testdb.Pool(t)
	st := store.New(pool)
	f := &deliveryFixture{t: t, pool: pool, st: st, flagsOff: map[featureflags.Key]bool{}, logs: &bytes.Buffer{}}

	f.slug = "webhooks-delivery-" + uuid.NewString()
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ($1, 'Delivery Agency', 'live', 'https://example.com') RETURNING id`,
		f.slug).Scan(&agencyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.WithoutCancel(ctx)
		_, _ = pool.Exec(bg, `DELETE FROM meeting_events WHERE meeting_id IN (SELECT id FROM meetings WHERE agency_id = $1)`, agencyID)
		_, _ = pool.Exec(bg, `DELETE FROM meetings WHERE agency_id = $1`, agencyID)
		_, _ = pool.Exec(bg, `DELETE FROM agencies WHERE id = $1`, agencyID)
	})
	var err error
	f.meeting, _, err = st.UpsertMeeting(ctx, store.MeetingInput{
		AgencyID: agencyID, Title: "Board of Directors", StartsAt: deliveryNow.AddDate(0, 0, 7),
		Status: "scheduled", SourceURL: "https://agency.example/board", SourceID: "board",
	})
	if err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		f.event, err = st.RecordMeetingEventTx(ctx, tx, store.MeetingEventInput{
			Type: store.EventAgendaPublished, MeetingID: f.meeting.ID,
			Payload: store.AgendaEventPayload{AgendaVersionID: uuid.New(), Version: 1}, OccurredAt: deliveryNow.Add(-time.Hour),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	workOSID := "user_webhooks_delivery_" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM users WHERE workos_user_id = $1`, workOSID)
	})
	if f.user, _, err = st.EnsureUser(ctx, store.UserInput{WorkOSUserID: workOSID}); err != nil {
		t.Fatal(err)
	}
	f.setPlan(store.PlanPaid)

	sealer, err := webhooks.NewSealer(deliveryKey(5), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	f.secret = webhooks.NewSecret()
	id := uuid.New()
	sealed, err := sealer.Seal(store.WebhookSubscriptionID{UUID: id}, f.secret)
	if err != nil {
		t.Fatal(err)
	}
	f.sub, err = st.CreateWebhookSubscription(ctx, store.WebhookSubscriptionInput{
		ID: store.WebhookSubscriptionID{UUID: id}, UserID: f.user.ID, AgencySlug: f.slug, URL: "https://hooks.example.com/" + uuid.NewString(),
		PayloadVersion: store.WebhookPayloadV1, SecretCiphertext: sealed,
	})
	if err != nil {
		t.Fatal(err)
	}

	f.sender = &recordingSender{result: webhooks.Result{StatusCode: http.StatusOK, Duration: 42 * time.Millisecond}}
	f.d = &webhooks.Delivery{
		Store:     st,
		Sealer:    sealer,
		Sender:    f.sender,
		Addresses: webhooks.AddressCheck{Resolver: publicResolver{}},
		Enabled:   func(_ context.Context, flag featureflags.Key) bool { return !f.flagsOff[flag] },
		Clock:     clock.Func(func() time.Time { return deliveryNow }),
		Logger:    slog.New(slog.NewJSONHandler(f.logs, nil)),
	}
	return f
}

func deliveryKey(fill byte) config.Secret {
	return config.NewSecret(string(bytes.Repeat([]byte{fill}, config.WebhookSecretKeyBytes)))
}

func (f *deliveryFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.t.Context(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *deliveryFixture) setPlan(plan store.Plan) {
	f.exec(`UPDATE users SET plan = $2 WHERE id = $1`, f.user.ID, string(plan))
}

func (f *deliveryFixture) setURL(url string) {
	f.exec(`UPDATE webhook_subscriptions SET url = $2 WHERE id = $1`, f.sub.ID, url)
	f.sub.URL = url
}

func (f *deliveryFixture) setTemplate(format store.WebhookFormat, template *string) {
	f.exec(`UPDATE webhook_subscriptions SET format = $2, template = $3 WHERE id = $1`, f.sub.ID, string(format), template)
	f.sub.Format, f.sub.Template = format, template
}

func (f *deliveryFixture) setFailures(n int) {
	f.exec(`UPDATE webhook_subscriptions SET consecutive_failed_events = $2 WHERE id = $1`, f.sub.ID, n)
}

func (f *deliveryFixture) attempt(number int, final bool) webhooks.Attempt {
	return webhooks.Attempt{SubscriptionID: f.sub.ID, EventID: f.event.ID, Number: number, Final: final}
}

func (f *deliveryFixture) deliver(number int, final bool) webhooks.Outcome {
	f.t.Helper()
	return f.d.Deliver(f.t.Context(), f.attempt(number, final))
}

func (f *deliveryFixture) attempts() []store.WebhookAttempt {
	f.t.Helper()
	attempts, err := f.st.ListWebhookAttempts(f.t.Context(), f.sub.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return attempts
}

func (f *deliveryFixture) subscription() store.WebhookSubscription {
	f.t.Helper()
	read, err := f.st.GetWebhookSubscription(f.t.Context(), f.user.ID, f.sub.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return read
}

func TestDeliverSendsASignedV1BodyAndResetsTheFailureCount(t *testing.T) {
	f := newDeliveryFixture(t)
	f.setFailures(2)
	if got := f.deliver(2, false); got.Kind != webhooks.Sent {
		t.Fatalf("outcome = %+v", got)
	}
	sent := f.sender.sent()
	if len(sent) != 1 {
		t.Fatalf("requests = %d", len(sent))
	}
	req := sent[0]
	if req.URL != f.sub.URL || req.ID != f.event.ID.String() || !req.At.Equal(deliveryNow) || req.Secret.Reveal() != f.secret.Reveal() {
		t.Errorf("request = %+v", req)
	}
	var body v1.WebhookEventV1
	if err := json.Unmarshal(req.Body, &body); err != nil || body.Type != v1.WebhookAgendaPublished || body.Test != nil || body.Agency.Slug != f.slug {
		t.Errorf("body = %s, %v", req.Body, err)
	}
	attempts := f.attempts()
	if len(attempts) != 1 || !attempts[0].Succeeded || attempts[0].Attempt != 2 || *attempts[0].StatusCode != http.StatusOK ||
		!attempts[0].StartedAt.Equal(deliveryNow) || attempts[0].Duration != 42*time.Millisecond {
		t.Errorf("attempts = %+v", attempts)
	}
	if read := f.subscription(); read.ConsecutiveFailedEvents != 0 {
		t.Errorf("a delivered event resets the count: %+v", read)
	}
}

func TestDeliverRendersEachFormatWithTheMeetingLink(t *testing.T) {
	template := `{"title": "{{meeting.title}}", "link": "{{meeting.link}}"}`
	for _, tc := range []struct {
		format   store.WebhookFormat
		template *string
		web      string
		link     string
	}{
		{store.WebhookFormatDiscord, nil, "https://civic.example/", "https://civic.example/meetings/"},
		{store.WebhookFormatSlack, nil, "https://civic.example", "https://civic.example/meetings/"},
		{store.WebhookFormatSlack, nil, "", "https://agency.example/board"},
		{store.WebhookFormatCustom, &template, "https://civic.example", "https://civic.example/meetings/"},
		{store.WebhookFormatStandard, nil, "https://civic.example", `"pageUrl":"https://civic.example/meetings/`},
	} {
		f := newDeliveryFixture(t)
		f.setTemplate(tc.format, tc.template)
		f.d.WebURL = tc.web
		if _, err := f.st.RecordDirectedRun(t.Context(), store.DirectedRunInput{
			SubscriptionID: f.sub.ID, EventID: f.event.ID, Outcome: store.DirectedRelevant, Message: "Item 4 sets the bus fares.",
		}); err != nil {
			t.Fatal(err)
		}
		if got := f.deliver(1, false); got.Kind != webhooks.Sent || len(f.sender.sent()) != 1 {
			t.Fatalf("%s: outcome %+v, requests %d", tc.format, got, len(f.sender.sent()))
		}
		body := string(f.sender.sent()[0].Body)
		if !strings.Contains(body, tc.link) || strings.Contains(body, "Item 4 sets the bus fares.") == (tc.template != nil) {
			t.Errorf("%s with web URL %q: body %s", tc.format, tc.web, body)
		}
	}
}

func TestDeliverCarriesOnlyARelevantDirectedMessage(t *testing.T) {
	for _, tc := range []struct {
		outcome store.DirectedOutcome
		message string
	}{
		{store.DirectedRelevant, "Student fares on the A Line drop to $1 in July."},
		{store.DirectedFailed, ""},
	} {
		f := newDeliveryFixture(t)
		if _, err := f.st.RecordDirectedRun(t.Context(), store.DirectedRunInput{
			SubscriptionID: f.sub.ID, EventID: f.event.ID, Outcome: tc.outcome, Message: tc.message,
		}); err != nil {
			t.Fatal(err)
		}
		if got := f.deliver(1, false); got.Kind != webhooks.Sent {
			t.Fatalf("%s: outcome %+v", tc.outcome, got)
		}
		var body v1.WebhookEventV1
		if err := json.Unmarshal(f.sender.sent()[0].Body, &body); err != nil {
			t.Fatal(err)
		}
		if (body.Message != nil) != (tc.message != "") ||
			(body.Message != nil && (body.Message.Text != tc.message || body.Message.Source != v1.WebhookMessageFromDirectedPrompt)) {
			t.Errorf("%s: message %+v", tc.outcome, body.Message)
		}
	}
}

func TestDeliverFillsACustomTemplateWithTheDirectedMessage(t *testing.T) {
	template := `{"message":"{{message.text}}"}`
	for _, tc := range []struct {
		outcome store.DirectedOutcome
		message string
		want    string
	}{
		{store.DirectedRelevant, "Item 4 sets the bus fares.", `{"message":"Item 4 sets the bus fares."}`},
		{store.DirectedFailed, "", `{"message":""}`},
	} {
		f := newDeliveryFixture(t)
		f.setTemplate(store.WebhookFormatCustom, &template)
		if _, err := f.st.RecordDirectedRun(t.Context(), store.DirectedRunInput{
			SubscriptionID: f.sub.ID, EventID: f.event.ID, Outcome: tc.outcome, Message: tc.message,
		}); err != nil {
			t.Fatal(err)
		}
		if got := f.deliver(1, false); got.Kind != webhooks.Sent || len(f.sender.sent()) != 1 {
			t.Fatalf("%s: outcome %+v, requests %d", tc.outcome, got, len(f.sender.sent()))
		}
		if body := string(f.sender.sent()[0].Body); body != tc.want {
			t.Errorf("%s: body %s, want %s", tc.outcome, body, tc.want)
		}
	}
}

func TestTestSendFillsACustomTemplateWithTheSampleMessage(t *testing.T) {
	f := newDeliveryFixture(t)
	template := `{"message":"{{message.text}}"}`
	f.setTemplate(store.WebhookFormatCustom, &template)
	if _, err := f.test(store.EventAgendaPublished); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE webhook_subscriptions SET prompt = $2 WHERE id = $1`, f.sub.ID, "Tell me about bus fares")
	if _, err := f.test(store.EventAgendaPublished); err != nil {
		t.Fatal(err)
	}
	requests := f.sender.sent()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if body := string(requests[0].Body); body != `{"message":""}` {
		t.Errorf("without a prompt: body %s", body)
	}
	if body, want := string(requests[1].Body), `{"message":"`+webhooks.SampleMessage+`"}`; body != want {
		t.Errorf("with a prompt: body %s, want %s", body, want)
	}
}

func TestDeliverSkipsWhatShouldNotBeSent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *deliveryFixture, a *webhooks.Attempt)
		reason webhooks.SkipReason
	}{
		{"gone", func(_ *deliveryFixture, a *webhooks.Attempt) {
			a.SubscriptionID = store.WebhookSubscriptionID{UUID: uuid.New()}
		}, webhooks.SubscriptionGone},
		{"paused", func(f *deliveryFixture, _ *webhooks.Attempt) {
			f.exec(`UPDATE webhook_subscriptions SET status = 'paused' WHERE id = $1`, f.sub.ID)
		}, webhooks.SubscriptionPaused},
		{"free plan", func(f *deliveryFixture, _ *webhooks.Attempt) {
			f.setPlan(store.PlanFree)
			f.flagsOff[featureflags.PlanGranted] = true
		}, webhooks.FreePlan},
		{"granted but flag off", func(f *deliveryFixture, _ *webhooks.Attempt) {
			f.setPlan(store.PlanFree)
			f.flagsOff[featureflags.WebhookSubscriptions] = true
		}, webhooks.FlagOff},
		{"flag off", func(f *deliveryFixture, _ *webhooks.Attempt) { f.flagsOff[featureflags.WebhookSubscriptions] = true }, webhooks.FlagOff},
		{"accounts off", func(f *deliveryFixture, _ *webhooks.Attempt) { f.flagsOff[featureflags.Accounts] = true }, webhooks.FlagOff},
		{"not relevant", func(f *deliveryFixture, _ *webhooks.Attempt) {
			if _, err := f.st.RecordDirectedRun(f.t.Context(), store.DirectedRunInput{
				SubscriptionID: f.sub.ID, EventID: f.event.ID, Outcome: store.DirectedNotRelevant,
			}); err != nil {
				f.t.Fatal(err)
			}
		}, webhooks.NotRelevant},
	} {
		f := newDeliveryFixture(t)
		a := f.attempt(webhooks.MaxAttempts, true)
		tc.change(f, &a)
		got := f.d.Deliver(t.Context(), a)
		if got.Kind != webhooks.Skipped || got.Reason != tc.reason || len(f.sender.sent()) != 0 {
			t.Errorf("%s: outcome %+v, requests %d", tc.name, got, len(f.sender.sent()))
		}
		if read, err := f.st.ListWebhookAttempts(t.Context(), f.sub.ID); err != nil || len(read) != 0 {
			t.Errorf("%s: attempts %+v, %v", tc.name, read, err)
		}
		if read := f.subscription(); read.ConsecutiveFailedEvents != 0 {
			t.Errorf("%s: a skipped delivery was counted: %+v", tc.name, read)
		}
		if !strings.Contains(f.logs.String(), `"reason":"`+string(tc.reason)+`"`) {
			t.Errorf("%s: no log line: %s", tc.name, f.logs)
		}
	}
}

func TestDeliverAsksTheFlagsForTheSubscriber(t *testing.T) {
	f := newDeliveryFixture(t)
	f.setPlan(store.PlanFree)
	var identities []string
	f.d.Enabled = func(ctx context.Context, _ featureflags.Key) bool {
		identities = append(identities, openfeature.TransactionContext(ctx).TargetingKey())
		return true
	}
	if got := f.deliver(1, false); got.Kind != webhooks.Sent {
		t.Fatalf("a granted free user: outcome %+v", got)
	}
	if len(identities) == 0 {
		t.Fatal("no flag was asked")
	}
	for _, id := range identities {
		if id != f.user.WorkOSUserID {
			t.Errorf("identities = %q, want %s", identities, f.user.WorkOSUserID)
		}
	}
}

func TestDeliverPostponesWithoutTheSecretKey(t *testing.T) {
	for name, change := range map[string]func(*webhooks.Delivery){
		"no sealer": func(d *webhooks.Delivery) { d.Sealer = nil },
		"no sender": func(d *webhooks.Delivery) { d.Sender = nil },
	} {
		f := newDeliveryFixture(t)
		change(f.d)
		got := f.deliver(1, true)
		if got.Kind != webhooks.Postponed || got.Wait <= 0 || len(f.sender.sent()) != 0 || len(f.attempts()) != 0 {
			t.Errorf("%s: outcome %+v", name, got)
		}
	}
}

func TestDeliverClassifiesFailures(t *testing.T) {
	refused := webhooks.Result{Err: errors.Join(errors.New("refused to connect to 10.0.0.1"), webhooks.ErrForbiddenAddress), Duration: time.Millisecond}
	timeout := webhooks.Result{Err: errors.New("the endpoint did not answer in time: context deadline exceeded"), Duration: 15 * time.Second}
	for name, tc := range map[string]struct {
		result     webhooks.Result
		kind       webhooks.Kind
		statusCode int
		problem    string
	}{
		"server error":    {webhooks.Result{StatusCode: 503}, webhooks.Retryable, 503, "the endpoint answered 503"},
		"client error":    {webhooks.Result{StatusCode: 404}, webhooks.Retryable, 404, "the endpoint answered 404"},
		"redirect":        {webhooks.Result{StatusCode: 302}, webhooks.Retryable, 302, "the endpoint answered 302"},
		"network":         {webhooks.Result{Err: errors.New("connection reset")}, webhooks.Retryable, 0, "connection reset"},
		"timeout":         {timeout, webhooks.Retryable, 0, timeout.Err.Error()},
		"refused address": {refused, webhooks.Final, 0, refused.Err.Error()},
	} {
		f := newDeliveryFixture(t)
		f.sender.result = tc.result
		got := f.deliver(2, false)
		if got.Kind != tc.kind || got.Err == nil || got.Err.Error() != tc.problem {
			t.Errorf("%s: outcome %+v, want %s", name, got, tc.kind)
		}
		attempts := f.attempts()
		if len(attempts) != 1 || attempts[0].Succeeded || attempts[0].Attempt != 2 || *attempts[0].Error != tc.problem ||
			(attempts[0].StatusCode == nil) != (tc.statusCode == 0) || (attempts[0].StatusCode != nil && *attempts[0].StatusCode != tc.statusCode) {
			t.Errorf("%s: attempts = %+v", name, attempts)
		}
		want := 0
		if tc.kind == webhooks.Final {
			want = 1
		}
		if read := f.subscription(); read.ConsecutiveFailedEvents != want {
			t.Errorf("%s: failed events = %d, want %d; a final failure counts, a retried one not yet", name, read.ConsecutiveFailedEvents, want)
		}
	}
}

func TestAFinalAttemptCountsTowardPausingWhateverFailed(t *testing.T) {
	expired, cancel := context.WithDeadline(context.WithoutCancel(t.Context()), time.Now().Add(-time.Second))
	defer cancel()
	for name, tc := range map[string]struct {
		ctx      context.Context
		result   webhooks.Result
		attempts int
	}{
		"server error": {t.Context(), webhooks.Result{StatusCode: 500}, 1},
		"timeout":      {t.Context(), webhooks.Result{Err: errors.New("the endpoint did not answer in time: context deadline exceeded")}, 1},
		"store error":  {expired, webhooks.Result{StatusCode: 200}, 0},
	} {
		for _, final := range []bool{false, true} {
			f := newDeliveryFixture(t)
			f.sender.result = tc.result
			got := f.d.Deliver(tc.ctx, f.attempt(webhooks.MaxAttempts, final))
			if got.Kind != webhooks.Retryable || got.Err == nil {
				t.Errorf("%s, final %v: outcome %+v", name, final, got)
			}
			if n := len(f.attempts()); n != tc.attempts {
				t.Errorf("%s, final %v: %d attempts recorded", name, final, n)
			}
			want := 0
			if final {
				want = 1
			}
			if read := f.subscription(); read.ConsecutiveFailedEvents != want {
				t.Errorf("%s, final %v: failed events = %d, want %d", name, final, read.ConsecutiveFailedEvents, want)
			}
		}
	}
}

func TestATemplateThatFailsToRenderIsAFinalFailure(t *testing.T) {
	for name, template := range map[string]*string{"invalid": new(`{"a":`), "unknown placeholder": new(`{"a": "{{meeting.colour}}"}`)} {
		for _, final := range []bool{false, true} {
			f := newDeliveryFixture(t)
			f.setTemplate(store.WebhookFormatCustom, template)
			got := f.deliver(1, final)
			if got.Kind != webhooks.Final || got.Err == nil || len(f.sender.sent()) != 0 {
				t.Fatalf("%s, final %v: outcome %+v, requests %d", name, final, got, len(f.sender.sent()))
			}
			attempts := f.attempts()
			if len(attempts) != 1 || attempts[0].Succeeded || attempts[0].Error == nil || *attempts[0].Error != got.Err.Error() {
				t.Errorf("%s, final %v: attempts = %+v", name, final, attempts)
			}
			if read := f.subscription(); read.ConsecutiveFailedEvents != 1 {
				t.Errorf("%s, final %v: counted %d times, want once", name, final, read.ConsecutiveFailedEvents)
			}
		}
	}
}

func TestTheFifthFailedEventPausesTheSubscription(t *testing.T) {
	f := newDeliveryFixture(t)
	f.sender.result = webhooks.Result{StatusCode: 500}
	f.setFailures(webhooks.PauseAfterFailures - 2)
	f.deliver(webhooks.MaxAttempts, true)
	if read := f.subscription(); read.Status != store.WebhookActive || read.ConsecutiveFailedEvents != webhooks.PauseAfterFailures-1 {
		t.Fatalf("before the threshold: %+v", read)
	}
	f.deliver(webhooks.MaxAttempts, true)
	read := f.subscription()
	if read.Status != store.WebhookPaused || read.PausedReason == nil || *read.PausedReason != store.WebhookPausedFailedDeliveries ||
		read.ConsecutiveFailedEvents != webhooks.PauseAfterFailures {
		t.Fatalf("at the threshold: %+v", read)
	}
	if !strings.Contains(f.logs.String(), `"msg":"webhook subscription paused"`) {
		t.Errorf("no log line: %s", f.logs)
	}
	if got := f.deliver(1, false); got.Kind != webhooks.Skipped || got.Reason != webhooks.SubscriptionPaused {
		t.Errorf("after pausing: %+v", got)
	}
}

func TestDeliverChecksTheAddressBeforeSending(t *testing.T) {
	for _, tc := range []struct {
		url  string
		kind webhooks.Kind
	}{
		{"https://10.1.2.3/hook", webhooks.Final},
		{"https://internal.example.com/hook", webhooks.Final},
		{"https://missing.example.com/hook", webhooks.Retryable},
	} {
		f := newDeliveryFixture(t)
		f.setURL(tc.url)
		got := f.deliver(1, false)
		if got.Kind != tc.kind || len(f.sender.sent()) != 0 {
			t.Errorf("%s: outcome %+v, requests %d", tc.url, got, len(f.sender.sent()))
		}
		if attempts := f.attempts(); len(attempts) != 1 || attempts[0].Error == nil || *attempts[0].Error != got.Err.Error() {
			t.Errorf("%s: attempts = %+v", tc.url, attempts)
		}
		if strings.Contains(f.logs.String(), tc.url) {
			t.Errorf("%s: the URL was logged", tc.url)
		}
	}
}

func TestASecretSealedWithThePreviousKeyStillSends(t *testing.T) {
	f := newDeliveryFixture(t)
	rotated, err := webhooks.NewSealer(deliveryKey(6), deliveryKey(5))
	if err != nil {
		t.Fatal(err)
	}
	f.d.Sealer = rotated
	if got := f.deliver(1, false); got.Kind != webhooks.Sent {
		t.Fatalf("real send: %+v", got)
	}
	if _, err := f.test(store.EventAgendaPublished); err != nil {
		t.Fatal(err)
	}
	sent := f.sender.sent()
	if len(sent) != 2 {
		t.Fatalf("requests = %d", len(sent))
	}
	for _, req := range sent {
		if req.Secret.Reveal() != f.secret.Reveal() {
			t.Errorf("request signed with the wrong secret: %+v", req)
		}
	}
}

type noJobQueue struct{}

func (noJobQueue) WebhookTestQueued(context.Context, pgx.Tx, uuid.UUID) error { return nil }

func (f *deliveryFixture) queueTest(eventType store.EventType) uuid.UUID {
	f.t.Helper()
	id, err := f.st.QueueWebhookTest(f.t.Context(), store.WebhookTestRequest{
		UserID: f.user.ID, SubscriptionID: f.sub.ID, EventType: eventType, Limit: 100, Window: time.Minute, Queue: noJobQueue{},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *deliveryFixture) test(eventType store.EventType) (webhooks.TestSend, error) {
	f.t.Helper()
	id := f.queueTest(eventType)
	sent, err := f.d.Test(f.t.Context(), id)
	if err == nil && sent.Event.ID != id {
		f.t.Fatalf("test %s sent event %s", id, sent.Event.ID)
	}
	return sent, err
}

func (f *deliveryFixture) loggedTests() []store.WebhookDeliveryLogEntry {
	f.t.Helper()
	page, err := f.st.ListWebhookDeliveries(f.t.Context(), f.user.ID, f.sub.ID, store.ListWebhookDeliveriesParams{Limit: store.MaxWebhookDeliveriesLimit})
	if err != nil {
		f.t.Fatal(err)
	}
	var tests []store.WebhookDeliveryLogEntry
	for _, d := range page.Deliveries {
		if d.Test {
			tests = append(tests, d)
		}
	}
	return tests
}

func TestRealAndTestSendsGiveTheSameErrors(t *testing.T) {
	for name, change := range map[string]func(*deliveryFixture){
		"refused address":    func(f *deliveryFixture) { f.setURL("https://10.1.2.3/hook") },
		"resolves privately": func(f *deliveryFixture) { f.setURL("https://internal.example.com/hook") },
		"unreadable secret": func(f *deliveryFixture) {
			f.exec(`UPDATE webhook_subscriptions SET secret_ciphertext = $2 WHERE id = $1`, f.sub.ID, []byte("not sealed"))
		},
		"template fails to render": func(f *deliveryFixture) { f.setTemplate(store.WebhookFormatCustom, new(`{"a": "{{meeting.colour}}"}`)) },
	} {
		f := newDeliveryFixture(t)
		change(f)
		delivered := f.deliver(1, false)
		test, err := f.test(store.EventAgendaPublished)
		if err != nil {
			t.Fatalf("%s: Test = %v", name, err)
		}
		if delivered.Kind != webhooks.Final || test.Result.Err == nil || delivered.Err.Error() != test.Result.Problem() || len(f.sender.sent()) != 0 {
			t.Errorf("%s: real %+v, test %+v, requests %d", name, delivered, test.Result, len(f.sender.sent()))
		}
		if logged := f.loggedTests(); len(logged) != 1 || logged[0].Attempts[0].Error == nil || *logged[0].Attempts[0].Error != delivered.Err.Error() {
			t.Errorf("%s: logged tests = %+v", name, logged)
		}
	}
	f := newDeliveryFixture(t)
	f.exec(`UPDATE webhook_subscriptions SET secret_ciphertext = $2 WHERE id = $1`, f.sub.ID, []byte("not sealed"))
	if got := f.deliver(1, false); got.Err == nil || got.Err.Error() != "the signing secret cannot be read; rotate the secret" {
		t.Errorf("unreadable secret = %+v", got)
	}
}

func TestTestSendSignsAMarkedSampleAsARealDelivery(t *testing.T) {
	f := newDeliveryFixture(t)
	receiver := webhookstest.NewReceiver(t, f.secret.Reveal(), func(int) int { return http.StatusAccepted })
	f.setURL(receiver.URL())
	f.d.Sender = webhooks.NewSender("civic-scanner-test", receiver.SenderOptions()...)
	f.d.Addresses = receiver.AddressCheck()

	sent, err := f.test(store.EventAgendaPublished)
	if err != nil || !sent.Result.Succeeded() || sent.Result.StatusCode != http.StatusAccepted || !sent.SentAt.Equal(deliveryNow) {
		t.Fatalf("Test = %+v, %v", sent, err)
	}
	got := receiver.Deliveries()
	if len(got) != 1 || got[0].VerifyErr != nil || got[0].Header.Get("webhook-id") != sent.Event.ID.String() || !got[0].Timestamp.Equal(deliveryNow) {
		t.Fatalf("deliveries = %+v", got)
	}
	var body v1.WebhookEventV1
	if err := json.Unmarshal(got[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Test == nil || !*body.Test || body.Id != sent.Event.ID || body.Agency.Slug != f.slug || body.Agency.Name != "Delivery Agency" ||
		body.Meeting.Title != webhooks.SampleMeetingTitle || body.Message != nil {
		t.Errorf("body = %s", got[0].Body)
	}
	logged := f.loggedTests()
	if len(logged) != 1 {
		t.Fatalf("logged tests = %+v", logged)
	}
	entry := logged[0]
	if entry.EventID.UUID != sent.Event.ID || entry.EventType != store.EventAgendaPublished || !entry.Succeeded || entry.Meeting.ID != body.Meeting.Id ||
		entry.Meeting.Title != webhooks.SampleMeetingTitle || !entry.Meeting.StartsAt.Equal(body.Meeting.StartsAt) || !entry.FirstAttemptAt.Equal(deliveryNow) {
		t.Errorf("log entry = %+v", entry)
	}
	if a := entry.Attempts; len(a) != 1 || a[0].Attempt != 1 || a[0].StatusCode == nil || *a[0].StatusCode != http.StatusAccepted || a[0].Error != nil || !a[0].Succeeded {
		t.Errorf("attempts = %+v", a)
	}
}

func TestTestSendLinksTheAgencyPageAndSamplesTheDirectedMessage(t *testing.T) {
	f := newDeliveryFixture(t)
	f.d.WebURL = "https://civic.example/"
	f.setTemplate(store.WebhookFormatSlack, nil)
	sent, err := f.test(store.EventAgendaPublished)
	if err != nil {
		t.Fatal(err)
	}
	link := "https://civic.example/agencies/" + f.slug
	if body := string(f.sender.sent()[0].Body); !strings.Contains(body, link) || strings.Contains(body, webhooks.SampleMessage) || sent.Event.PageURL != link {
		t.Errorf("without a prompt: body %s", body)
	}

	f.exec(`UPDATE webhook_subscriptions SET prompt = $2 WHERE id = $1`, f.sub.ID, "Tell me about bus fares")
	for _, format := range []store.WebhookFormat{store.WebhookFormatSlack, store.WebhookFormatStandard} {
		f.setTemplate(format, nil)
		if _, err := f.test(store.EventAgendaPublished); err != nil {
			t.Fatal(err)
		}
		requests := f.sender.sent()
		body := requests[len(requests)-1].Body
		if !strings.Contains(string(body), webhooks.SampleMessage) || !strings.HasPrefix(webhooks.SampleMessage, "Sample") {
			t.Errorf("%s with a prompt: body %s", format, body)
		}
		if !strings.Contains(string(body), link) {
			t.Errorf("%s with a prompt: no agency link in %s", format, body)
		}
	}
}

func TestTestSendRendersACustomTemplate(t *testing.T) {
	f := newDeliveryFixture(t)
	template := `{"content":"{{event.label}}: {{meeting.title}}","id":"{{event.id}}","test":"{{event.test}}"}`
	f.setTemplate(store.WebhookFormatCustom, &template)
	sent, err := f.test(store.EventAgendaChanged)
	if err != nil {
		t.Fatal(err)
	}
	requests := f.sender.sent()
	if len(requests) != 1 || requests[0].ID != sent.Event.ID.String() {
		t.Fatalf("requests = %+v", requests)
	}
	want := `{"content":"Test: Agenda changed: ` + webhooks.SampleMeetingTitle + `","id":"` + sent.Event.ID.String() + `","test":"true"}`
	if string(requests[0].Body) != want {
		t.Errorf("body\n got %s\nwant %s", requests[0].Body, want)
	}
}

func TestTestSendIsLoggedOnceAndNeverCountedTowardPausing(t *testing.T) {
	for _, eventType := range []store.EventType{store.EventAgendaPublished, store.EventAgendaChanged, store.EventTranscriptReady} {
		f := newDeliveryFixture(t)
		f.sender.result = webhooks.Result{StatusCode: 500}
		f.setFailures(webhooks.PauseAfterFailures - 1)
		first, err := f.test(eventType)
		if err != nil {
			t.Fatal(err)
		}
		second, err := f.test(eventType)
		if err != nil || first.Event.ID == second.Event.ID || first.Event.Type != eventType || first.Result.Succeeded() {
			t.Errorf("%s: %+v then %+v, %v", eventType, first, second, err)
		}
		if read := f.subscription(); read.Status != store.WebhookActive || read.ConsecutiveFailedEvents != webhooks.PauseAfterFailures-1 {
			t.Errorf("%s: a failed test changed the subscription: %+v", eventType, read)
		}
		if n := len(f.attempts()); n != 0 {
			t.Errorf("%s: %d real attempts recorded", eventType, n)
		}
		logged := f.loggedTests()
		if len(logged) != 2 || logged[0].EventType != eventType || logged[0].Succeeded || logged[1].Succeeded {
			t.Fatalf("%s: logged tests = %+v", eventType, logged)
		}
		for _, entry := range logged {
			if a := entry.Attempts; len(a) != 1 || a[0].StatusCode == nil || *a[0].StatusCode != 500 || a[0].Error == nil || *a[0].Error != "the endpoint answered 500" {
				t.Errorf("%s: attempts = %+v", eventType, a)
			}
		}
		if _, err := f.d.Test(t.Context(), first.Event.ID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: a recorded test was tried again: %v", eventType, err)
		}
		if n := len(f.sender.sent()); n != 2 {
			t.Errorf("%s: %d requests, want 2", eventType, n)
		}
	}
}

func TestTestSendWithoutTheSecretKeyIsRecordedAsFailed(t *testing.T) {
	for name, unsigned := range map[string]func(*deliveryFixture){
		"no key":    func(f *deliveryFixture) { f.d.Sealer = nil },
		"no sender": func(f *deliveryFixture) { f.d.Sender = nil },
	} {
		f := newDeliveryFixture(t)
		requests := f.sender
		unsigned(f)
		sent, err := f.test(store.EventTranscriptReady)
		if err != nil || sent.Result.Succeeded() || sent.Result.Problem() != "the test could not be signed; try again later" {
			t.Fatalf("%s: Test = %+v, %v", name, sent, err)
		}
		if n := len(requests.sent()); n != 0 {
			t.Errorf("%s: %d requests", name, n)
		}
		logged := f.loggedTests()
		if len(logged) != 1 || logged[0].Succeeded || logged[0].Attempts[0].Error == nil || *logged[0].Attempts[0].Error != sent.Result.Problem() {
			t.Errorf("%s: logged tests = %+v", name, logged)
		}
		if read := f.subscription(); read.ConsecutiveFailedEvents != 0 {
			t.Errorf("%s: counted toward pausing: %+v", name, read)
		}
	}
}

func TestTestSendOfAGoneTest(t *testing.T) {
	f := newDeliveryFixture(t)
	if _, err := f.d.Test(t.Context(), uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("unknown test: %v", err)
	}
	id := f.queueTest(store.EventAgendaPublished)
	if err := f.st.DeleteWebhookSubscription(t.Context(), f.user.ID, f.sub.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Test(t.Context(), id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("test of a deleted subscription: %v", err)
	}
	if n := len(f.sender.sent()); n != 0 {
		t.Errorf("%d sent", n)
	}
}
