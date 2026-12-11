package webhooks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/entitlement"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	MaxAttempts        = 8
	PauseAfterFailures = 5
	retryBase          = time.Minute
	retryGrowth        = 4
	retryCap           = 9 * time.Hour
	retryJitter        = 0.1
	unconfiguredWait   = 10 * time.Minute
)

var (
	errUnreadableSecret = errors.New("the signing secret cannot be read; rotate the secret")
	errUnsignedTest     = errors.New("the test could not be signed; try again later")
)

func RetryDelay(failures int, jitter float64) time.Duration {
	delay := retryBase
	for i := 1; i < failures && delay < retryCap; i++ {
		delay *= retryGrowth
	}
	delay = min(delay, retryCap)
	spread := (jitter*2 - 1) * retryJitter
	return delay + time.Duration(float64(delay)*spread)
}

type WebhookSender interface {
	Send(ctx context.Context, req Request) Result
}

type Kind string

const (
	Sent      Kind = "sent"
	Retryable Kind = "retryable"
	Final     Kind = "final"
	Skipped   Kind = "skipped"
	Postponed Kind = "postponed"
)

type SkipReason string

const (
	SubscriptionGone   SkipReason = "subscription_gone"
	SubscriptionPaused SkipReason = "paused"
	FreePlan           SkipReason = "free_plan"
	FlagOff            SkipReason = "flag_off"
	NotRelevant        SkipReason = "not_relevant"
)

type Outcome struct {
	Kind   Kind
	Reason SkipReason
	Err    error
	Wait   time.Duration
}

type Attempt struct {
	SubscriptionID store.WebhookSubscriptionID
	EventID        store.EventID
	Number         int
	Final          bool
}

type TestSend struct {
	Event  Event
	SentAt time.Time
	Result Result
}

type Delivery struct {
	Store     *store.Store
	Sealer    *Sealer
	Sender    WebhookSender
	Addresses AddressCheck
	WebURL    string
	Enabled   featureflags.Func
	Clock     clock.Clock
	Logger    *slog.Logger
}

type finalError struct{ error }

func (e finalError) Unwrap() error { return e.error }

func (r Result) final() bool {
	_, ok := errors.AsType[finalError](r.Err)
	return ok || r.Refused()
}

type endpoint struct {
	subscriptionID store.WebhookSubscriptionID
	url            string
	format         store.WebhookFormat
	version        store.PayloadVersion
	template       *string
	sealed         []byte
}

func (d *Delivery) Configured() bool { return d.Sealer.Configured() && d.Sender != nil }

func (d *Delivery) Deliver(ctx context.Context, a Attempt) Outcome {
	logger := d.Logger.With("subscription_id", a.SubscriptionID, "event_id", a.EventID, "attempt", a.Number)
	row, err := d.Store.WebhookDelivery(ctx, a.SubscriptionID, a.EventID)
	if errors.Is(err, store.ErrNotFound) {
		return skip(ctx, logger, SubscriptionGone)
	}
	if err != nil {
		return d.failed(ctx, logger, a, Outcome{Kind: Retryable, Err: err})
	}
	logger = logger.With("user_id", row.UserID)
	if reason := d.skipReason(ctx, row); reason != "" {
		return skip(ctx, logger, reason)
	}
	if !d.Configured() {
		logger.WarnContext(ctx, "webhook not delivered yet: WEBHOOK_SECRET_KEY is not configured on the worker")
		return Outcome{Kind: Postponed, Wait: unconfiguredWait}
	}
	started := d.Clock.Now()
	result, err := d.send(ctx, endpoint{
		subscriptionID: row.SubscriptionID, url: row.URL, format: row.Format, version: row.PayloadVersion, template: row.Template, sealed: row.SecretCiphertext,
	}, d.event(row), started)
	if err != nil {
		result = Result{Err: finalError{err}}
	}
	if err := d.Store.RecordWebhookAttempt(context.WithoutCancel(ctx), store.WebhookAttemptInput{
		SubscriptionID: row.SubscriptionID,
		EventID:        row.Event.ID,
		Attempt:        a.Number,
		StartedAt:      started,
		Duration:       result.Duration,
		StatusCode:     result.StatusCode,
		Error:          result.Problem(),
		Succeeded:      result.Succeeded(),
	}); err != nil {
		logger.ErrorContext(ctx, "webhook attempt not recorded", "error", err)
	}
	logger = logger.With("event_type", string(row.Event.Type), "format", string(row.Format), "status_code", result.StatusCode,
		"duration_ms", result.Duration.Milliseconds())
	switch {
	case result.Succeeded():
		logger.InfoContext(ctx, "webhook delivered")
		if err := d.Store.RecordWebhookEventDelivered(context.WithoutCancel(ctx), row.SubscriptionID); err != nil {
			logger.ErrorContext(ctx, "failed webhook events not reset", "error", err)
		}
		return Outcome{Kind: Sent}
	case result.final():
		logger.WarnContext(ctx, "webhook delivery cancelled", "problem", result.Problem())
		return d.failed(ctx, logger, a, Outcome{Kind: Final, Err: errors.New(result.Problem())})
	default:
		logger.WarnContext(ctx, "webhook delivery failed", "problem", result.Problem(), "final_attempt", a.Final)
		return d.failed(ctx, logger, a, Outcome{Kind: Retryable, Err: errors.New(result.Problem())})
	}
}

func (d *Delivery) Test(ctx context.Context, id uuid.UUID) (TestSend, error) {
	logger := d.Logger.With("test_id", id)
	queued, err := d.Store.QueuedWebhookTest(ctx, id)
	if err != nil {
		return TestSend{}, err
	}
	sub := queued.Subscription
	logger = logger.With("subscription_id", sub.ID, "user_id", sub.UserID, "event_type", string(queued.EventType))
	at := d.Clock.Now()
	event, err := SampleEvent(queued.EventType, sub.AgencySlug, sub.AgencyName, at)
	if err != nil {
		return TestSend{}, err
	}
	event.ID = id
	event.PageURL = AgencyPage(d.WebURL, sub.AgencySlug)
	if sub.Prompt != nil {
		event.Message = SampleMessage
	}
	var result Result
	if d.Configured() {
		result, err = d.send(ctx, endpoint{
			subscriptionID: sub.ID, url: sub.URL, format: sub.Format, version: sub.PayloadVersion, template: sub.Template, sealed: queued.SecretCiphertext,
		}, event, at)
		if err != nil {
			result = Result{Err: err}
		}
	} else {
		logger.WarnContext(ctx, "webhook test not sent: WEBHOOK_SECRET_KEY is not configured on the worker")
		result = Result{Err: errUnsignedTest}
	}
	if err := d.Store.RecordWebhookTestResult(context.WithoutCancel(ctx), store.WebhookTestResult{
		ID:         id,
		Meeting:    event.Meeting,
		StartedAt:  at,
		Duration:   result.Duration,
		StatusCode: result.StatusCode,
		Error:      result.Problem(),
		Succeeded:  result.Succeeded(),
	}); err != nil {
		return TestSend{}, fmt.Errorf("record webhook test: %w", err)
	}
	logger.InfoContext(ctx, "webhook test recorded", "succeeded", result.Succeeded(), "status_code", result.StatusCode,
		"duration_ms", result.Duration.Milliseconds())
	return TestSend{Event: event, SentAt: at, Result: result}, nil
}

func (d *Delivery) skipReason(ctx context.Context, row store.WebhookDelivery) SkipReason {
	entitled := entitlement.Decide(ctx, d.Enabled, entitlement.Subject{WorkOSUserID: row.WorkOSUserID, Plan: row.Plan})
	switch {
	case row.Status != store.WebhookActive:
		return SubscriptionPaused
	case !entitled.Plan.IsPaid():
		return FreePlan
	case !entitled.Webhooks.Allowed():
		return FlagOff
	case row.DirectedOutcome != nil && *row.DirectedOutcome == store.DirectedNotRelevant:
		return NotRelevant
	default:
		return ""
	}
}

func skip(ctx context.Context, logger *slog.Logger, reason SkipReason) Outcome {
	logger.InfoContext(ctx, "webhook not delivered", "reason", string(reason))
	return Outcome{Kind: Skipped, Reason: reason}
}

func (d *Delivery) event(row store.WebhookDelivery) Event {
	message := ""
	if row.DirectedOutcome != nil && *row.DirectedOutcome == store.DirectedRelevant && row.DirectedMessage != nil {
		message = *row.DirectedMessage
	}
	return Event{
		ID:         row.Event.ID.UUID,
		Type:       row.Event.Type,
		Payload:    row.Event.Payload,
		OccurredAt: row.Event.OccurredAt,
		AgencySlug: row.AgencySlug,
		AgencyName: row.AgencyName,
		Meeting:    row.Meeting,
		Message:    message,
		PageURL:    MeetingPage(d.WebURL, row.Meeting),
	}
}

func (d *Delivery) send(ctx context.Context, to endpoint, e Event, at time.Time) (Result, error) {
	template := ""
	if to.template != nil {
		template = *to.template
	}
	body, err := Body(to.format, to.version, template, e)
	if err != nil {
		return Result{}, err
	}
	if problem := d.Addresses.Check(ctx, to.url); problem != nil {
		d.Logger.InfoContext(ctx, "webhook endpoint refused", "code", problem.Code, "subscription_id", to.subscriptionID)
		if problem == errUnresolvable {
			return Result{Err: problem}, nil
		}
		return Result{Err: finalError{problem}}, nil
	}
	secret, err := d.Sealer.Open(to.subscriptionID, to.sealed)
	if err != nil {
		return Result{Err: finalError{errUnreadableSecret}}, nil
	}
	return d.Sender.Send(ctx, Request{URL: to.url, ID: e.ID.String(), Body: body, Secret: secret, At: at}), nil
}

func (d *Delivery) failed(ctx context.Context, logger *slog.Logger, a Attempt, o Outcome) Outcome {
	if o.Kind != Final && !a.Final {
		return o
	}
	f, err := d.Store.RecordWebhookEventFailed(context.WithoutCancel(ctx), a.SubscriptionID, PauseAfterFailures)
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		logger.ErrorContext(ctx, "failed webhook event not counted", "error", err)
	case f.Paused:
		logger.WarnContext(ctx, "webhook subscription paused", "reason", string(store.WebhookPausedFailedDeliveries),
			"consecutive_failed_events", f.ConsecutiveFailedEvents)
	default:
		logger.InfoContext(ctx, "failed webhook event counted", "consecutive_failed_events", f.ConsecutiveFailedEvents,
			"pause_after", PauseAfterFailures)
	}
	return o
}
