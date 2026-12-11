package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	webhookTestPattern     = "/v1/webhook-subscriptions/{id}/test"
	maxWebhookTestsPerUser = 10
	webhookTestWindow      = time.Minute
)

func WithWebhookTestQueue(q store.WebhookTestQueue) HandlerOption {
	return func(h *Handler) { h.webhookTestQueue = q }
}

func WithClock(c clock.Clock) HandlerOption {
	return func(h *Handler) { h.clock = c }
}

func retryAfterSeconds(wait time.Duration) int {
	return max(int(math.Ceil(wait.Seconds())), 1)
}

func apiWebhookAttempt(a store.WebhookAttempt) v1.WebhookDeliveryAttempt {
	return v1.WebhookDeliveryAttempt{
		Attempt:    a.Attempt,
		StartedAt:  a.StartedAt.UTC(),
		DurationMs: int(a.Duration.Milliseconds()),
		StatusCode: a.StatusCode,
		Error:      a.Error,
		Succeeded:  a.Succeeded,
	}
}

func apiWebhookDelivery(d store.WebhookDeliveryLogEntry) v1.WebhookDelivery {
	attempts := make([]v1.WebhookDeliveryAttempt, 0, len(d.Attempts))
	for _, a := range d.Attempts {
		attempts = append(attempts, apiWebhookAttempt(a))
	}
	meeting := v1.WebhookMeeting{Id: d.Meeting.ID, Title: d.Meeting.Title, StartsAt: d.Meeting.StartsAt.UTC()}
	if d.Meeting.SourceURL != "" {
		meeting.SourceUrl = &d.Meeting.SourceURL
	}
	return v1.WebhookDelivery{
		EventId:        d.EventID.UUID,
		Type:           v1.WebhookEventType(d.EventType),
		Meeting:        meeting,
		Test:           d.Test,
		Succeeded:      d.Succeeded,
		FirstAttemptAt: d.FirstAttemptAt.UTC(),
		LastAttemptAt:  d.LastAttemptAt.UTC(),
		Attempts:       attempts,
	}
}

func (h *Handler) ListWebhookDeliveries(ctx context.Context, req v1.ListWebhookDeliveriesRequestObject) (v1.ListWebhookDeliveriesResponseObject, error) {
	user, _, err := entitledFrom(ctx)
	if err != nil {
		return nil, err
	}
	params := store.ListWebhookDeliveriesParams{}
	if req.Params.Limit != nil {
		if *req.Params.Limit < 1 || *req.Params.Limit > store.MaxWebhookDeliveriesLimit {
			return v1.ListWebhookDeliveries400JSONResponse{BadRequestJSONResponse: v1.BadRequestJSONResponse{
				Code:    "invalid_parameter",
				Message: fmt.Sprintf("limit must be between 1 and %d", store.MaxWebhookDeliveriesLimit),
			}}, nil
		}
		params.Limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		params.Cursor = *req.Params.Cursor
	}
	page, err := h.store.ListWebhookDeliveries(ctx, user.ID, store.WebhookSubscriptionID{UUID: req.Id}, params)
	switch {
	case errors.Is(err, store.ErrInvalidCursor):
		return v1.ListWebhookDeliveries400JSONResponse{BadRequestJSONResponse: v1.BadRequestJSONResponse{
			Code:    "invalid_cursor",
			Message: "cursor is not valid for this list; start again without a cursor",
		}}, nil
	case errors.Is(err, store.ErrNotFound):
		return v1.ListWebhookDeliveries404JSONResponse{WebhookSubscriptionNotFoundJSONResponse: webhookNotFound}, nil
	case err != nil:
		h.logger.ErrorContext(ctx, "list webhook deliveries failed", "error", err, "user_id", user.ID, "subscription_id", req.Id)
		return v1.ListWebhookDeliveriesdefaultJSONResponse{StatusCode: http.StatusInternalServerError, Body: internalError}, nil
	}
	list := v1.WebhookDeliveryList{Deliveries: make([]v1.WebhookDelivery, 0, len(page.Deliveries))}
	for _, d := range page.Deliveries {
		list.Deliveries = append(list.Deliveries, apiWebhookDelivery(d))
	}
	if page.NextCursor != "" {
		list.NextCursor = &page.NextCursor
	}
	return v1.ListWebhookDeliveries200JSONResponse{Body: list}, nil
}

func (h *Handler) SendWebhookTest(ctx context.Context, req v1.SendWebhookTestRequestObject) (v1.SendWebhookTestResponseObject, error) {
	user, _, err := entitledFrom(ctx)
	if err != nil {
		return nil, err
	}
	eventType := store.EventAgendaPublished
	if req.Body != nil && req.Body.Type != nil {
		eventType = store.EventType(*req.Body.Type)
		if !eventType.Valid() {
			return v1.SendWebhookTest400JSONResponse{InvalidWebhookSubscriptionJSONResponse: invalidWebhook("invalid_event_type",
				"type must be agenda_published, agenda_changed or transcript_ready")}, nil
		}
	}
	if !h.webhookSealer.Configured() || h.webhookTestQueue == nil {
		return v1.SendWebhookTest503JSONResponse{WebhooksUnavailableJSONResponse: webhooksNotConfigured}, nil
	}
	id, err := h.store.QueueWebhookTest(ctx, store.WebhookTestRequest{
		UserID:         user.ID,
		SubscriptionID: store.WebhookSubscriptionID{UUID: req.Id},
		EventType:      eventType,
		Limit:          maxWebhookTestsPerUser,
		Window:         webhookTestWindow,
		Queue:          h.webhookTestQueue,
	})
	if limited, ok := errors.AsType[*store.WebhookTestLimitError](err); ok {
		retryAfter := retryAfterSeconds(limited.RetryAfter)
		h.logger.InfoContext(ctx, "webhook test refused", "reason", "rate_limited", "user_id", user.ID, "subscription_id", req.Id)
		return v1.SendWebhookTest429JSONResponse{WebhookTestLimitJSONResponse: v1.WebhookTestLimitJSONResponse{
			Body:    v1.Error{Code: "test_limit_reached", Message: fmt.Sprintf("you can send at most %d test webhooks a minute", maxWebhookTestsPerUser)},
			Headers: v1.WebhookTestLimitResponseHeaders{RetryAfter: &retryAfter},
		}}, nil
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return v1.SendWebhookTest404JSONResponse{WebhookSubscriptionNotFoundJSONResponse: webhookNotFound}, nil
	case err != nil:
		h.logger.ErrorContext(ctx, "queue webhook test failed", "error", err, "user_id", user.ID, "subscription_id", req.Id)
		return v1.SendWebhookTestdefaultJSONResponse{StatusCode: http.StatusInternalServerError, Body: internalError}, nil
	}
	h.logger.InfoContext(ctx, "webhook test queued", "test_id", id, "subscription_id", req.Id, "user_id", user.ID, "event_type", string(eventType))
	return v1.SendWebhookTest202JSONResponse{Body: v1.WebhookTestQueued{Id: id, Type: v1.WebhookEventType(eventType)}}, nil
}
