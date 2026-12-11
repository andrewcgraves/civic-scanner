//go:build integration

package jobs

import (
	"bytes"
	"context"
	"errors"
	cmdflag "flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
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
	"github.com/andrewcgraves/civic-scanner/api/internal/sources/sourcestest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
	"github.com/andrewcgraves/civic-scanner/api/internal/testdb"
	"github.com/andrewcgraves/civic-scanner/api/internal/webhooks"
)

var webhookModelStart = time.Date(2026, 11, 17, 13, 0, 0, 0, time.UTC)

const (
	webhookModelSubscriptions = 2
	webhookModelChecks        = "60"
	webhookModelSteps         = "90"
)

type deliveryState string

const (
	deliveryPending   deliveryState = "pending"
	deliveryCompleted deliveryState = "completed"
	deliveryCancelled deliveryState = "cancelled"
	deliveryDiscarded deliveryState = "discarded"
)

func riverDeliveryState(s rivertype.JobState) deliveryState {
	switch s {
	case rivertype.JobStateAvailable, rivertype.JobStateRetryable:
		return deliveryPending
	case rivertype.JobStateCompleted:
		return deliveryCompleted
	case rivertype.JobStateCancelled:
		return deliveryCancelled
	case rivertype.JobStateDiscarded:
		return deliveryDiscarded
	default:
		return deliveryState(s)
	}
}

type modelSubscription struct {
	id       uuid.UUID
	userID   uuid.UUID
	url      string
	status   store.WebhookStatus
	reason   store.WebhookPausedReason
	failures int
	deleted  bool
	secret   string
	sends    int
}

func (s *modelSubscription) receives() bool { return !s.deleted && s.status == store.WebhookActive }

func (s *modelSubscription) failEvent() {
	s.failures++
	if s.status == store.WebhookActive && s.failures >= webhooks.PauseAfterFailures {
		s.status, s.reason = store.WebhookPaused, store.WebhookPausedFailedDeliveries
	}
}

type deliveryKey struct{ subscription, event uuid.UUID }

type modelDelivery struct {
	sub      *modelSubscription
	event    uuid.UUID
	state    deliveryState
	attempts []bool
}

type modelSender struct {
	result   webhooks.Result
	requests []webhooks.Request
}

func (s *modelSender) Send(_ context.Context, req webhooks.Request) webhooks.Result {
	s.requests = append(s.requests, req)
	return s.result
}

type webhookMachine struct {
	tb         *testing.T
	ctx        context.Context
	pool       *pgxpool.Pool
	st         *store.Store
	client     *river.Client[pgx.Tx]
	clock      *sourcestest.Clock
	sealer     *webhooks.Sealer
	sender     *modelSender
	fanOut     *rivertest.Worker[FanOutWebhooksArgs, pgx.Tx]
	deliver    *rivertest.Worker[DeliverWebhookArgs, pgx.Tx]
	queue      string
	agencySlug string
	meetingID  uuid.UUID
	workOSIDs  []string
	subs       []*modelSubscription
	events     []uuid.UUID
	fanned     map[uuid.UUID]bool
	deliveries []*modelDelivery
}

func newWebhookMachine(tb *testing.T, pool *pgxpool.Pool, sealer *webhooks.Sealer) *webhookMachine {
	ctx := tb.Context()
	suffix := uuid.NewString()
	m := &webhookMachine{
		tb: tb, ctx: ctx, pool: pool, st: store.New(pool), clock: sourcestest.NewClock(webhookModelStart), sealer: sealer,
		sender: &modelSender{}, queue: "webhook_model_" + suffix[:8], agencySlug: "webhook-model-" + suffix, fanned: map[uuid.UUID]bool{},
	}
	var agencyID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO agencies (slug, name, status, website) VALUES ($1, $1, 'live', 'https://example.com') RETURNING id`,
		m.agencySlug).Scan(&agencyID); err != nil {
		tb.Fatal(err)
	}
	meeting, _, err := m.st.UpsertMeeting(ctx, store.MeetingInput{
		AgencyID: agencyID, Title: "Board", StartsAt: webhookModelStart.AddDate(0, 0, 7), Status: "scheduled",
		SourceURL: "https://agency.example/board", SourceID: "board",
	})
	if err != nil {
		tb.Fatal(err)
	}
	m.meetingID = meeting.ID

	logger := slog.New(slog.DiscardHandler)
	allOn := func(context.Context, string) bool { return true }
	delivery := &webhooks.Delivery{
		Store: m.st, Sealer: sealer, Sender: m.sender, Addresses: webhooks.AddressCheck{}, Enabled: allOn, Now: m.clock.Now, Logger: logger,
	}
	driver := riverpgxv5.New(pool)
	m.fanOut = rivertest.NewWorker(tb, driver, &river.Config{Logger: logger}, &FanOutWebhooksWorker{
		logger: logger, pool: pool, store: m.st, enabled: allOn, deliverQueue: m.queue, promptQueue: m.queue,
	})
	m.deliver = rivertest.NewWorker(tb, driver, &river.Config{Logger: logger}, &DeliverWebhookWorker{delivery: delivery, clock: m.clock})
	if m.client, err = river.NewClient(driver, &river.Config{Logger: logger}); err != nil {
		tb.Fatal(err)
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

func (m *webhookMachine) drawPending(t *rapid.T) *modelDelivery {
	var pending []*modelDelivery
	for _, d := range m.deliveries {
		if d.state == deliveryPending {
			pending = append(pending, d)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	return pending[rapid.IntRange(0, len(pending)-1).Draw(t, "delivery")]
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
	id, secret := uuid.New(), webhooks.NewSecret()
	sealed, err := m.sealer.Seal(id, secret)
	if err != nil {
		t.Fatal(err)
	}
	url := "https://8.8.8.8/hooks/" + id.String()
	if _, err := m.st.CreateWebhookSubscription(m.ctx, store.WebhookSubscriptionInput{
		ID: id, UserID: user.ID, AgencySlug: m.agencySlug, URL: url, PayloadVersion: store.WebhookPayloadV1, SecretCiphertext: sealed,
	}); err != nil {
		t.Fatal(err)
	}
	m.subs = append(m.subs, &modelSubscription{id: id, userID: user.ID, url: url, status: store.WebhookActive, secret: secret.Reveal()})
}

func (m *webhookMachine) RecordEventAndFanOut(t *rapid.T) {
	var event uuid.UUID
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

func (m *webhookMachine) fanOutEvent(t *rapid.T, event uuid.UUID) {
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
			m.deliveries = append(m.deliveries, &modelDelivery{sub: s, event: event, state: deliveryPending})
		}
	}
}

func (m *webhookMachine) DeliverSucceeds(t *rapid.T) {
	if d := m.drawPending(t); d != nil {
		m.attempt(t, d, webhooks.Result{StatusCode: http.StatusNoContent})
	}
}

func (m *webhookMachine) DeliverFails(t *rapid.T) {
	if d := m.drawPending(t); d != nil {
		m.attempt(t, d, webhooks.Result{StatusCode: http.StatusServiceUnavailable})
	}
}

func (m *webhookMachine) DeliverRefused(t *rapid.T) {
	if d := m.drawPending(t); d != nil {
		m.attempt(t, d, webhooks.Result{Err: fmt.Errorf("refused to connect: %w", webhooks.ErrForbiddenAddress)})
	}
}

func (m *webhookMachine) RetryUntilRiverGivesUp(t *rapid.T) {
	d := m.drawPending(t)
	for d != nil && d.state == deliveryPending {
		m.attempt(t, d, webhooks.Result{StatusCode: http.StatusInternalServerError})
		m.Check(t)
	}
}

func (m *webhookMachine) attempt(t *rapid.T, d *modelDelivery, result webhooks.Result) {
	m.clock.Advance(time.Minute)
	m.sender.result = result
	sent := len(m.sender.requests)
	var worked *rivertest.WorkResult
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
		worked, _ = m.deliver.WorkJob(m.ctx, m.tb, tx, job)
		return nil
	})

	s := d.sub
	sends := s.sends
	switch {
	case !s.receives():
		d.state = deliveryCompleted
	case result.Succeeded():
		s.sends++
		d.attempts = append(d.attempts, true)
		d.state, s.failures = deliveryCompleted, 0
	case result.Refused():
		s.sends++
		d.attempts = append(d.attempts, false)
		d.state = deliveryCancelled
		s.failEvent()
	default:
		s.sends++
		d.attempts = append(d.attempts, false)
		if len(d.attempts) >= webhooks.MaxAttempts {
			d.state = deliveryDiscarded
			s.failEvent()
		}
	}

	if got := riverDeliveryState(worked.Job.State); got != d.state {
		t.Fatalf("delivery job for subscription %s is %s (%s), model says %s", s.id, worked.Job.State, got, d.state)
	}
	requests := m.sender.requests[sent:]
	if len(requests) != s.sends-sends {
		t.Fatalf("subscription %s got %d requests for one attempt, model says %d", s.id, len(requests), s.sends-sends)
	}
	for _, req := range requests {
		if req.URL != s.url || req.ID != d.event.String() || req.Secret.Reveal() != s.secret {
			t.Fatalf("request %+v does not match subscription %s and event %s with its current secret", req, s.id, d.event)
		}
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
	want := map[deliveryKey][]bool{}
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
		if len(attempts) > webhooks.MaxAttempts {
			t.Fatalf("subscription %s event %s has %d attempts, the limit is %d", key.subscription, key.event, len(attempts), webhooks.MaxAttempts)
		}
		succeeded := make([]bool, len(attempts))
		for i, a := range attempts {
			if a.Attempt != i+1 {
				t.Fatalf("subscription %s event %s: attempt %d started in position %d", key.subscription, key.event, a.Attempt, i+1)
			}
			succeeded[i] = a.Succeeded
		}
		if !slices.Equal(succeeded, want[key]) {
			t.Fatalf("subscription %s event %s attempts succeeded %v, model says %v", key.subscription, key.event, succeeded, want[key])
		}
	}
	for key, attempts := range want {
		if _, ok := got[key]; !ok {
			t.Fatalf("subscription %s event %s has no attempts, model says %v", key.subscription, key.event, attempts)
		}
	}
}

func (m *webhookMachine) checkJobs(t *rapid.T) {
	rows, err := m.pool.Query(m.ctx, `SELECT (args->>'subscription_id')::uuid, (args->>'event_id')::uuid, state, attempt, max_attempts
FROM river_job WHERE kind = $1 AND queue = $2`, DeliverWebhookArgs{}.Kind(), m.queue)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type job struct {
		state                rivertype.JobState
		attempt, maxAttempts int
	}
	jobs := map[deliveryKey]job{}
	for rows.Next() {
		var (
			key deliveryKey
			j   job
		)
		if err := rows.Scan(&key.subscription, &key.event, &j.state, &j.attempt, &j.maxAttempts); err != nil {
			t.Fatal(err)
		}
		if _, dup := jobs[key]; dup {
			t.Fatalf("subscription %s event %s has more than one delivery job", key.subscription, key.event)
		}
		if j.attempt > j.maxAttempts || j.maxAttempts != webhooks.MaxAttempts {
			t.Fatalf("subscription %s event %s: job attempt %d of %d", key.subscription, key.event, j.attempt, j.maxAttempts)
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
		if !ok || riverDeliveryState(j.state) != d.state {
			t.Fatalf("subscription %s event %s job %+v (found %v), model says %s", d.sub.id, d.event, j, ok, d.state)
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
	rapid.Check(t, func(rt *rapid.T) {
		m := newWebhookMachine(t, pool, sealer)
		defer m.cleanup()
		m.run(rt)
	})
}
