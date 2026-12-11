//go:build integration

package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	cmdflag "flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertest"
	"github.com/riverqueue/river/rivertype"
	"pgregory.net/rapid"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks/webhookstest"
)

const (
	webhookModelSubscriptions = 2
	webhookModelChecks        = "60"
	webhookModelSteps         = "90"
	webhookModelMaxAttempts   = 8
	webhookModelPauseAfter    = 5
	webhookModelJitter        = 10
)

var (
	webhookModelRetryDelays = []time.Duration{
		time.Minute, 4 * time.Minute, 16 * time.Minute, 64 * time.Minute, 256 * time.Minute, 9 * time.Hour, 9 * time.Hour,
	}
	webhookModelNet = netip.MustParsePrefix("192.0.2.0/24")
)

type attemptClass string

const (
	classDelivered attemptClass = "delivered"
	classRejected  attemptClass = "rejected"
	classRefused   attemptClass = "refused"
)

type injected struct {
	class  attemptClass
	result webhooks.Result
}

func answered(class attemptClass, status int) injected {
	return injected{class: class, result: webhooks.Result{StatusCode: status}}
}

func refusedAddress() injected {
	return injected{class: classRefused, result: webhooks.Result{Err: fmt.Errorf("refused to connect: %w", webhooks.ErrForbiddenAddress)}}
}

type modelAttempt struct {
	class   attemptClass
	status  int
	problem string
}

func recorded(a store.WebhookAttempt) (int, string) {
	status, problem := 0, ""
	if a.StatusCode != nil {
		status = *a.StatusCode
	}
	if a.Error != nil {
		problem = *a.Error
	}
	return status, problem
}

func (a modelAttempt) matches(got store.WebhookAttempt) bool {
	status, problem := recorded(got)
	switch a.class {
	case classDelivered:
		return got.Succeeded && status == a.status && problem == ""
	case classRejected:
		return !got.Succeeded && status == a.status && strings.Contains(problem, strconv.Itoa(a.status))
	case classRefused:
		return !got.Succeeded && status == 0 && problem == a.problem
	}
	return false
}

type modelSubscription struct {
	id       store.WebhookSubscriptionID
	userID   store.UserID
	url      string
	status   store.WebhookStatus
	reason   store.WebhookPausedReason
	failures int
	deleted  bool
	secret   string
	sends    int
}

func (s *modelSubscription) receives() bool { return !s.deleted && s.status == store.WebhookActive }

type deliveryKey struct {
	subscription store.WebhookSubscriptionID
	event        store.EventID
}

type modelDelivery struct {
	sub        *modelSubscription
	event      store.EventID
	state      rivertype.JobState
	works      int
	attempts   []modelAttempt
	retryFrom  time.Time
	retryUntil time.Time
}

func (d *modelDelivery) open() bool {
	return d.state == rivertype.JobStateAvailable || d.state == rivertype.JobStateRetryable
}

func (d *modelDelivery) retriesAt(at time.Time) bool {
	return !at.Before(d.retryFrom) && !at.After(d.retryUntil)
}

type modelSender struct {
	result   webhooks.Result
	requests []webhooks.Request
}

func (s *modelSender) Send(_ context.Context, req webhooks.Request) webhooks.Result {
	s.requests = append(s.requests, req)
	return s.result
}

type rapidTB struct {
	testing.TB
	t *rapid.T
}

func (r rapidTB) Helper()                           { r.t.Helper() }
func (r rapidTB) Log(args ...any)                   { r.t.Log(args...) }
func (r rapidTB) Logf(format string, args ...any)   { r.t.Logf(format, args...) }
func (r rapidTB) Error(args ...any)                 { r.t.Error(args...) }
func (r rapidTB) Errorf(format string, args ...any) { r.t.Errorf(format, args...) }
func (r rapidTB) Fatal(args ...any)                 { r.t.Fatal(args...) }
func (r rapidTB) Fatalf(format string, args ...any) { r.t.Fatalf(format, args...) }
func (r rapidTB) Fail()                             { r.t.Fail() }
func (r rapidTB) FailNow()                          { r.t.FailNow() }
func (r rapidTB) Failed() bool                      { return r.t.Failed() }

type webhookMachine struct {
	tb            testing.TB
	ctx           context.Context
	pool          *pgxpool.Pool
	st            *store.Store
	client        *river.Client[pgx.Tx]
	clock         *sourcestest.Clock
	sealer        *webhooks.Sealer
	sender        *modelSender
	fanOut        *rivertest.Worker[FanOutWebhooksArgs, pgx.Tx]
	deliver       *rivertest.Worker[DeliverWebhookArgs, pgx.Tx]
	queue         string
	agencySlug    string
	meetingID     uuid.UUID
	workOSIDs     []string
	subs          []*modelSubscription
	events        []store.EventID
	fanned        map[store.EventID]bool
	deliveries    []*modelDelivery
	failurePauses *int
}

func newWebhookMachine(rt *rapid.T, outer *testing.T, pool *pgxpool.Pool, sealer *webhooks.Sealer, failurePauses *int) *webhookMachine {
	tb := rapidTB{TB: outer, t: rt}
	ctx := outer.Context()
	suffix := uuid.NewString()
	m := &webhookMachine{
		tb: tb, ctx: ctx, pool: pool, st: store.New(pool), clock: sourcestest.NewClock(time.Now().UTC().Truncate(time.Microsecond)), sealer: sealer,
		sender: &modelSender{}, queue: "webhook_model_" + suffix[:8], agencySlug: "webhook-model-" + suffix, fanned: map[store.EventID]bool{},
		failurePauses: failurePauses,
	}
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ($1, $1, 'live', 'https://example.com') RETURNING id`,
		m.agencySlug).Scan(&agencyID); err != nil {
		rt.Fatal(err)
	}
	meeting, _, err := m.st.UpsertMeeting(ctx, store.MeetingInput{
		AgencyID: agencyID, Title: "Board", StartsAt: m.clock.Now().AddDate(0, 0, 7), Status: "scheduled",
		SourceURL: "https://agency.example/board", SourceID: "board",
	})
	if err != nil {
		rt.Fatal(err)
	}
	m.meetingID = meeting.ID

	logger := slog.New(slog.DiscardHandler)
	allOn := func(context.Context, featureflags.Key) bool { return true }
	delivery := &webhooks.Delivery{
		Store: m.st, Sealer: sealer, Sender: m.sender, Addresses: webhooks.AddressCheck{Allow: webhookModelNet.Contains},
		Enabled: allOn, Clock: m.clock, Logger: logger,
	}
	driver := riverpgxv5.New(pool)
	m.fanOut = rivertest.NewWorker(tb, driver, &river.Config{Logger: logger}, &FanOutWebhooksWorker{
		logger: logger, pool: pool, store: m.st, enabled: allOn, deliverQueue: m.queue, promptQueue: m.queue,
	})
	m.deliver = rivertest.NewWorker(tb, driver, &river.Config{Logger: logger}, &DeliverWebhookWorker{delivery: delivery, clock: m.clock})
	if m.client, err = river.NewClient(driver, &river.Config{Logger: logger}); err != nil {
		rt.Fatal(err)
	}
	return m
}

func (m *webhookMachine) cleanup() {
	ctx := context.WithoutCancel(m.ctx)
	_, _ = m.pool.Exec(ctx, `DELETE FROM river_job WHERE queue = $1`, m.queue)
	_, _ = m.pool.Exec(ctx, `DELETE FROM users WHERE workos_user_id = ANY($1)`, m.workOSIDs)
	_, _ = m.pool.Exec(ctx, `DELETE FROM meeting_events WHERE meeting_id = $1`, m.meetingID)
	_, _ = m.pool.Exec(ctx, `DELETE FROM meetings WHERE id = $1`, m.meetingID)
	_, _ = m.pool.Exec(ctx, `DELETE FROM agencies WHERE slug = $1`, m.agencySlug)
}

func (m *webhookMachine) inTx(t *rapid.T, work func(pgx.Tx) error) {
	if err := pgx.BeginFunc(m.ctx, m.pool, work); err != nil {
		t.Fatal(err)
	}
}

func (m *webhookMachine) live() int {
	n := 0
	for _, s := range m.subs {
		if !s.deleted {
			n++
		}
	}
	return n
}

type webhookModelAction struct {
	name   string
	weight int
	run    func(*rapid.T)
}

func (m *webhookMachine) actions() []webhookModelAction {
	return []webhookModelAction{
		{"FanOutAgain", 1, m.FanOutAgain},
		{"RotateSecret", 1, m.RotateSecret},
		{"CreateSubscription", 2, m.CreateSubscription},
		{"RecordEventAndFanOut", 4, m.RecordEventAndFanOut},
		{"DeliverSucceeds", 1, m.DeliverSucceeds},
		{"DeliverFails", 2, m.DeliverFails},
		{"DeliverRefused", 5, m.DeliverRefused},
		{"RetryUntilRiverGivesUp", 2, m.RetryUntilRiverGivesUp},
		{"PauseByOwner", 2, m.PauseByOwner},
		{"Resume", 1, m.Resume},
		{"Delete", 1, m.Delete},
	}
}

func (m *webhookMachine) run(t *rapid.T) {
	byName := map[string]func(*rapid.T){}
	var weighted []string
	for _, a := range m.actions() {
		byName[a.name] = a.run
		for range a.weight {
			weighted = append(weighted, a.name)
		}
	}
	t.Repeat(map[string]func(*rapid.T){
		"step": func(t *rapid.T) { byName[rapid.SampledFrom(weighted).Draw(t, "action")](t) },
		"":     m.Check,
	})
}

func (m *webhookMachine) drawSubscription(t *rapid.T) *modelSubscription {
	if len(m.subs) == 0 {
		return nil
	}
	return m.subs[rapid.IntRange(0, len(m.subs)-1).Draw(t, "subscription")]
}

func (m *webhookMachine) drawOpen(t *rapid.T) *modelDelivery {
	var open []*modelDelivery
	for _, d := range m.deliveries {
		if d.open() {
			open = append(open, d)
		}
	}
	if len(open) == 0 {
		return nil
	}
	return open[rapid.IntRange(0, len(open)-1).Draw(t, "delivery")]
}

func (m *webhookMachine) CreateSubscription(t *rapid.T) {
	if m.live() >= webhookModelSubscriptions {
		return
	}
	workOSID := "user_webhook_model_" + uuid.NewString()
	m.workOSIDs = append(m.workOSIDs, workOSID)
	user, _, err := m.st.EnsureUser(m.ctx, store.UserInput{WorkOSUserID: workOSID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.pool.Exec(m.ctx, `UPDATE users SET plan = 'paid' WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	id, secret := store.WebhookSubscriptionID{UUID: uuid.New()}, webhooks.NewSecret()
	sealed, err := m.sealer.Seal(id, secret)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("https://192.0.2.%d/hooks/%s", len(m.subs)+1, id)
	if _, err := m.st.CreateWebhookSubscription(m.ctx, store.WebhookSubscriptionInput{
		ID: id, UserID: user.ID, AgencySlug: m.agencySlug, URL: url, PayloadVersion: store.WebhookPayloadV1, SecretCiphertext: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	m.subs = append(m.subs, &modelSubscription{id: id, userID: user.ID, url: url, status: store.WebhookActive, secret: secret.Reveal()})
}

func (m *webhookMachine) RecordEventAndFanOut(t *rapid.T) {
	var event store.EventID
	m.inTx(t, func(tx pgx.Tx) error {
		e, err := m.st.RecordMeetingEventTx(m.ctx, tx, store.MeetingEventInput{
			Type: store.EventAgendaPublished, MeetingID: m.meetingID,
			Payload: store.AgendaEventPayload{AgendaVersionID: uuid.New(), Version: len(m.events) + 1}, OccurredAt: m.clock.Now(),
		})
		if err != nil {
			return err
		}
		event = e.ID
		m.events = append(m.events, e.ID)
		return nil
	})
	m.fanOutEvent(t, event)
}

func (m *webhookMachine) FanOutAgain(t *rapid.T) {
	if len(m.events) == 0 {
		return
	}
	m.fanOutEvent(t, m.events[rapid.IntRange(0, len(m.events)-1).Draw(t, "event")])
}

func (m *webhookMachine) fanOutEvent(t *rapid.T, event store.EventID) {
	m.inTx(t, func(tx pgx.Tx) error {
		res, err := m.fanOut.Work(m.ctx, m.tb, tx, FanOutWebhooksArgs{EventID: event}, &river.InsertOpts{Queue: m.queue})
		if err == nil && res.Job.State != rivertype.JobStateCompleted {
			err = fmt.Errorf("fan-out job %s", res.Job.State)
		}
		return err
	})
	if m.fanned[event] {
		return
	}
	m.fanned[event] = true
	for _, s := range m.subs {
		if s.receives() {
			m.deliveries = append(m.deliveries, &modelDelivery{sub: s, event: event, state: rivertype.JobStateAvailable})
		}
	}
}

func (m *webhookMachine) DeliverSucceeds(t *rapid.T) {
	if d := m.drawOpen(t); d != nil {
		m.attempt(t, d, answered(classDelivered, http.StatusNoContent))
	}
}

func (m *webhookMachine) DeliverFails(t *rapid.T) {
	if d := m.drawOpen(t); d != nil {
		m.attempt(t, d, answered(classRejected, http.StatusServiceUnavailable))
	}
}

func (m *webhookMachine) DeliverRefused(t *rapid.T) {
	if d := m.drawOpen(t); d != nil {
		m.attempt(t, d, refusedAddress())
	}
}

func (m *webhookMachine) RetryUntilRiverGivesUp(t *rapid.T) {
	d := m.drawOpen(t)
	for d != nil && d.open() {
		m.attempt(t, d, answered(classRejected, http.StatusInternalServerError))
		m.Check(t)
	}
}

func (m *webhookMachine) failEvent(s *modelSubscription) {
	s.failures++
	if s.status == store.WebhookActive && s.failures >= webhookModelPauseAfter {
		s.status, s.reason = store.WebhookPaused, store.WebhookPausedFailedDeliveries
		*m.failurePauses++
	}
}

func (m *webhookMachine) attempt(t *rapid.T, d *modelDelivery, in injected) {
	m.clock.Advance(time.Minute)
	at := m.clock.Now()
	m.sender.result = in.result
	sent := len(m.sender.requests)
	var (
		worked  *rivertest.WorkResult
		workErr error
	)
	m.inTx(t, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(m.ctx, `SELECT id FROM river_job WHERE kind = $1 AND queue = $2 AND args->>'subscription_id' = $3 AND args->>'event_id' = $4`,
			DeliverWebhookArgs{}.Kind(), m.queue, d.sub.id.String(), d.event.String()).Scan(&id); err != nil {
			return err
		}
		job, err := m.client.JobGetTx(m.ctx, tx, id)
		if err != nil {
			return err
		}
		if worked, workErr = m.deliver.WorkJob(m.ctx, m.tb, tx, job); worked == nil {
			return fmt.Errorf("work delivery job %d: %w", id, workErr)
		}
		return nil
	})

	s := d.sub
	sends := s.sends
	d.works++
	retried := false
	switch {
	case !s.receives():
		d.state = rivertype.JobStateCompleted
	case in.class == classDelivered:
		s.sends++
		d.attempts = append(d.attempts, modelAttempt{class: in.class, status: in.result.StatusCode})
		d.state, s.failures = rivertype.JobStateCompleted, 0
	case in.class == classRefused:
		s.sends++
		d.attempts = append(d.attempts, modelAttempt{class: in.class, problem: in.result.Err.Error()})
		d.state = rivertype.JobStateCancelled
		m.failEvent(s)
	default:
		s.sends++
		retried = true
		d.attempts = append(d.attempts, modelAttempt{class: in.class, status: in.result.StatusCode})
		if d.works >= webhookModelMaxAttempts {
			d.state = rivertype.JobStateDiscarded
			m.failEvent(s)
			break
		}
		delay := webhookModelRetryDelays[d.works-1]
		spread := delay / webhookModelJitter
		d.state = rivertype.JobStateRetryable
		d.retryFrom, d.retryUntil = at.Add(delay-spread-time.Millisecond), at.Add(delay+spread+time.Millisecond)
	}

	job := worked.Job
	if (workErr != nil) != retried {
		t.Fatalf("delivery job for subscription %s returned error %v, model expects a retry: %v", s.id, workErr, retried)
	}
	if job.State != d.state || job.Attempt != d.works {
		t.Fatalf("delivery job for subscription %s is %s at attempt %d, model says %s at attempt %d", s.id, job.State, job.Attempt, d.state, d.works)
	}
	if d.state == rivertype.JobStateRetryable && !d.retriesAt(job.ScheduledAt) {
		t.Fatalf("delivery job for subscription %s retries %s after attempt %d, model says between %s and %s",
			s.id, job.ScheduledAt.Sub(at), d.works, d.retryFrom.Sub(at), d.retryUntil.Sub(at))
	}
	requests := m.sender.requests[sent:]
	if len(requests) != s.sends-sends {
		t.Fatalf("subscription %s got %d requests for one attempt, model says %d", s.id, len(requests), s.sends-sends)
	}
	for _, req := range requests {
		m.checkRequest(t, req, d, at)
	}
}

func (m *webhookMachine) checkRequest(t *rapid.T, req webhooks.Request, d *modelDelivery, at time.Time) {
	s := d.sub
	if req.URL != s.url || req.ID != d.event.String() {
		t.Fatalf("request to %s with id %s, model says %s with id %s", req.URL, req.ID, s.url, d.event)
	}
	signature, err := webhooks.Sign(req.Secret, req.ID, req.At, req.Body)
	if err != nil {
		t.Fatalf("subscription %s: request cannot be signed: %v", s.id, err)
	}
	header := http.Header{}
	header.Set(webhooks.HeaderID, req.ID)
	header.Set(webhooks.HeaderTimestamp, strconv.FormatInt(req.At.Unix(), 10))
	header.Set(webhooks.HeaderSignature, signature)
	signedAt, err := webhookstest.Verify(s.secret, header, req.Body)
	if err != nil || !signedAt.Equal(at.Truncate(time.Second)) {
		t.Fatalf("subscription %s: signature does not verify with the current secret at %s: signed at %s, %v", s.id, at, signedAt, err)
	}
	var body struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(req.Body, &body); err != nil || body.ID != d.event.UUID {
		t.Fatalf("subscription %s: body %s does not carry event %s: %v", s.id, req.Body, d.event, err)
	}
}

func (m *webhookMachine) PauseByOwner(t *rapid.T) {
	s := m.drawSubscription(t)
	if s == nil {
		return
	}
	status := store.WebhookPaused
	_, err := m.st.UpdateWebhookSubscription(m.ctx, s.userID, s.id, store.WebhookSubscriptionUpdate{Status: &status})
	if m.expectGone(t, s, err) {
		return
	}
	if s.status == store.WebhookActive {
		s.status, s.reason = store.WebhookPaused, store.WebhookPausedByOwner
	}
}

func (m *webhookMachine) Resume(t *rapid.T) {
	s := m.drawSubscription(t)
	if s == nil {
		return
	}
	status := store.WebhookActive
	_, err := m.st.UpdateWebhookSubscription(m.ctx, s.userID, s.id, store.WebhookSubscriptionUpdate{Status: &status})
	if m.expectGone(t, s, err) {
		return
	}
	s.status, s.reason, s.failures = store.WebhookActive, "", 0
}

func (m *webhookMachine) RotateSecret(t *rapid.T) {
	s := m.drawSubscription(t)
	if s == nil {
		return
	}
	secret := webhooks.NewSecret()
	sealed, err := m.sealer.Seal(s.id, secret)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.st.RotateWebhookSubscriptionSecret(m.ctx, s.userID, s.id, sealed)
	if m.expectGone(t, s, err) {
		return
	}
	s.secret = secret.Reveal()
}

func (m *webhookMachine) Delete(t *rapid.T) {
	s := m.drawSubscription(t)
	if s == nil {
		return
	}
	if m.expectGone(t, s, m.st.DeleteWebhookSubscription(m.ctx, s.userID, s.id)) {
		return
	}
	s.deleted = true
}

func (m *webhookMachine) expectGone(t *rapid.T, s *modelSubscription, err error) bool {
	switch {
	case s.deleted && errors.Is(err, store.ErrNotFound):
		return true
	case s.deleted || err != nil:
		t.Fatalf("subscription %s (deleted %v): %v", s.id, s.deleted, err)
	}
	return false
}

func (m *webhookMachine) Check(t *rapid.T) {
	m.checkSubscriptions(t)
	m.checkAttempts(t)
	m.checkJobs(t)
	m.checkRequests(t)
}

func (m *webhookMachine) checkSubscriptions(t *rapid.T) {
	for _, s := range m.subs {
		got, err := m.st.GetWebhookSubscription(m.ctx, s.userID, s.id)
		if s.deleted {
			if !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("deleted subscription %s still reads: %+v, %v", s.id, got, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		var reason store.WebhookPausedReason
		if got.PausedReason != nil {
			reason = *got.PausedReason
		}
		if got.Status != s.status || reason != s.reason || got.ConsecutiveFailedEvents != s.failures {
			t.Fatalf("subscription %s is %s (reason %q, %d failed events), model says %s (reason %q, %d failed events)",
				s.id, got.Status, reason, got.ConsecutiveFailedEvents, s.status, s.reason, s.failures)
		}
	}
}

func (m *webhookMachine) checkAttempts(t *rapid.T) {
	want := map[deliveryKey][]modelAttempt{}
	for _, d := range m.deliveries {
		if !d.sub.deleted && len(d.attempts) > 0 {
			want[deliveryKey{d.sub.id, d.event}] = d.attempts
		}
	}
	got := map[deliveryKey][]store.WebhookAttempt{}
	for _, s := range m.subs {
		attempts, err := m.st.ListWebhookAttempts(m.ctx, s.id)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range attempts {
			key := deliveryKey{a.SubscriptionID, a.EventID}
			got[key] = append(got[key], a)
		}
	}
	for key, attempts := range got {
		slices.SortFunc(attempts, func(a, b store.WebhookAttempt) int { return a.StartedAt.Compare(b.StartedAt) })
		expected := want[key]
		if len(attempts) != len(expected) {
			t.Fatalf("subscription %s event %s has %d attempts, model says %d", key.subscription, key.event, len(attempts), len(expected))
		}
		for i, a := range attempts {
			if a.Attempt != i+1 || !expected[i].matches(a) {
				status, problem := recorded(a)
				t.Fatalf("subscription %s event %s attempt %d in position %d: succeeded %v, status %d, error %q; model says %+v",
					key.subscription, key.event, a.Attempt, i+1, a.Succeeded, status, problem, expected[i])
			}
		}
	}
	for key, attempts := range want {
		if _, ok := got[key]; !ok {
			t.Fatalf("subscription %s event %s has no attempts, model says %+v", key.subscription, key.event, attempts)
		}
	}
}

type deliveryJobRow struct {
	state                rivertype.JobState
	attempt, maxAttempts int
	scheduledAt          time.Time
	due                  bool
}

func (m *webhookMachine) checkJobs(t *rapid.T) {
	rows, err := m.pool.Query(m.ctx, `SELECT (args->>'subscription_id')::uuid, (args->>'event_id')::uuid, state, attempt, max_attempts,
	scheduled_at, scheduled_at <= now()
FROM river_job WHERE kind = $1 AND queue = $2`, DeliverWebhookArgs{}.Kind(), m.queue)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	jobs := map[deliveryKey]deliveryJobRow{}
	for rows.Next() {
		var (
			key deliveryKey
			j   deliveryJobRow
		)
		if err := rows.Scan(&key.subscription, &key.event, &j.state, &j.attempt, &j.maxAttempts, &j.scheduledAt, &j.due); err != nil {
			t.Fatal(err)
		}
		if _, dup := jobs[key]; dup {
			t.Fatalf("subscription %s event %s has more than one delivery job", key.subscription, key.event)
		}
		jobs[key] = j
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(jobs) != len(m.deliveries) {
		t.Fatalf("%d delivery jobs, model says %d", len(jobs), len(m.deliveries))
	}
	for _, d := range m.deliveries {
		j, ok := jobs[deliveryKey{d.sub.id, d.event}]
		if !ok {
			t.Fatalf("subscription %s event %s has no delivery job, model says %s", d.sub.id, d.event, d.state)
		}
		promoted := d.state == rivertype.JobStateRetryable && j.state == rivertype.JobStateAvailable && j.due
		if (j.state != d.state && !promoted) || j.attempt != d.works || j.maxAttempts != webhookModelMaxAttempts {
			t.Fatalf("subscription %s event %s job is %s at attempt %d of %d, model says %s at attempt %d of %d",
				d.sub.id, d.event, j.state, j.attempt, j.maxAttempts, d.state, d.works, webhookModelMaxAttempts)
		}
		if d.state == rivertype.JobStateRetryable && !d.retriesAt(j.scheduledAt) {
			t.Fatalf("subscription %s event %s job retries at %s, model says between %s and %s", d.sub.id, d.event, j.scheduledAt, d.retryFrom, d.retryUntil)
		}
	}
}

func (m *webhookMachine) checkRequests(t *rapid.T) {
	sends := map[string]int{}
	for _, req := range m.sender.requests {
		sends[req.URL]++
	}
	for _, s := range m.subs {
		if sends[s.url] != s.sends {
			t.Fatalf("subscription %s received %d requests, model says %d", s.id, sends[s.url], s.sends)
		}
	}
}

func defaultRapidFlag(t *testing.T, name, value string) {
	explicit := false
	cmdflag.Visit(func(f *cmdflag.Flag) { explicit = explicit || f.Name == name })
	if _, env := os.LookupEnv(strings.ToUpper(strings.ReplaceAll(name, ".", "_"))); explicit || env {
		return
	}
	previous := cmdflag.Lookup(name).Value.String()
	if err := cmdflag.Set(name, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmdflag.Set(name, previous) })
}

func TestWebhookDeliveryMatchesItsModel(t *testing.T) {
	defaultRapidFlag(t, "rapid.checks", webhookModelChecks)
	defaultRapidFlag(t, "rapid.steps", webhookModelSteps)
	pool := testdb.Pool(t)
	sealer, err := webhooks.NewSealer(config.NewSecret(string(bytes.Repeat([]byte{7}, config.WebhookSecretKeyBytes))), config.Secret{})
	if err != nil {
		t.Fatal(err)
	}
	failurePauses := 0
	rapid.Check(t, func(rt *rapid.T) {
		m := newWebhookMachine(rt, t, pool, sealer, &failurePauses)
		defer m.cleanup()
		m.run(rt)
	})
	if failurePauses == 0 {
		t.Fatalf("no subscription was paused after %d failed events in a row, so that rule went untested", webhookModelPauseAfter)
	}
}
