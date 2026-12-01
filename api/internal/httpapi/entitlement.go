package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/andrewcgraves/civic-scanner/api/internal/auth"
	"github.com/andrewcgraves/civic-scanner/api/internal/entitlement"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var entitledOperations = map[string]bool{
	"ListWebhookSubscriptions":        true,
	"CreateWebhookSubscription":       true,
	"GetWebhookSubscription":          true,
	"UpdateWebhookSubscription":       true,
	"DeleteWebhookSubscription":       true,
	"RotateWebhookSubscriptionSecret": true,
	"ListWebhookDeliveries":           true,
	"SendWebhookTest":                 true,
	"PreviewWebhookTemplate":          true,
}

var (
	errNotPaid     = errors.New("user is on the free plan")
	errFeatureOff  = errors.New("the route's flag is off for this user")
	errNotEntitled = errors.New("operation reached without passing the entitlement gate")
)

var paymentRequired = v1.Error{Code: "payment_required", Message: "this route needs the paid plan"}

type entitledContextKey struct{}

type entitled struct {
	user     store.User
	decision entitlement.Decision
}

func (h *Handler) requireEntitled(ctx context.Context) (entitled, error) {
	identity, err := IdentityFrom(ctx)
	if err != nil {
		return entitled{}, err
	}
	if !h.enabled(ctx, featureflags.Accounts) {
		return entitled{}, errAccountsOff
	}
	user, err := h.requireUser(ctx)
	if err != nil {
		return entitled{}, err
	}
	e := entitled{user: user, decision: entitlement.Decide(ctx, h.enabled, entitlement.Subject{WorkOSUserID: identity.UserID, Plan: user.Plan})}
	switch webhooks := e.decision.Webhooks; {
	case webhooks.Allowed():
		return e, nil
	case webhooks.Reason == entitlement.AccountsOff:
		return e, errAccountsOff
	case webhooks.Reason == entitlement.TurnedOff:
		return e, errFeatureOff
	}
	return e, errNotPaid
}

func (h *Handler) entitlementGate(operations map[string]bool) v1.StrictMiddlewareFunc {
	return func(f v1.StrictHandlerFunc, operationID string) v1.StrictHandlerFunc {
		if !operations[operationID] {
			return f
		}
		return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
			w.Header().Set("Cache-Control", "no-store")
			e, err := h.requireEntitled(ctx)
			if err != nil {
				h.refuseEntitlement(ctx, w, operationID, e.user, err)
				return nil, nil
			}
			return f(context.WithValue(ctx, entitledContextKey{}, e), w, r, request)
		}
	}
}

func (h *Handler) refuseEntitlement(ctx context.Context, w http.ResponseWriter, operationID string, user store.User, err error) {
	switch {
	case writeSignInRefusal(w, err):
	case errors.Is(err, errNotPaid):
		h.logger.InfoContext(ctx, "paid route refused", "operation", operationID, "user_id", user.ID, "plan", string(user.Plan),
			"request_id", middleware.GetReqID(ctx))
		writeError(w, http.StatusPaymentRequired, paymentRequired.Code, paymentRequired.Message)
	default:
		h.logger.ErrorContext(ctx, "paid check failed", "operation", operationID, "error", err, "request_id", middleware.GetReqID(ctx))
		writeError(w, http.StatusInternalServerError, internalError.Code, internalError.Message)
	}
}

func writeSignInRefusal(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrNoCredentials), errors.Is(err, auth.ErrInvalidToken):
		w.Header().Set("WWW-Authenticate", unauthorized.Headers.WWWAuthenticate)
		writeError(w, http.StatusUnauthorized, unauthorized.Body.Code, unauthorized.Body.Message)
	case errors.Is(err, auth.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable, authNotConfigured.Body.Code, authNotConfigured.Body.Message)
	case errors.Is(err, auth.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, authUnavailable.Body.Code, authUnavailable.Body.Message)
	case errors.Is(err, errAccountsOff), errors.Is(err, errFeatureOff):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	default:
		return false
	}
	return true
}

func entitledFrom(ctx context.Context) (store.User, entitlement.Decision, error) {
	e, ok := ctx.Value(entitledContextKey{}).(entitled)
	if !ok {
		return store.User{}, entitlement.Decision{}, errNotEntitled
	}
	return e.user, e.decision, nil
}
