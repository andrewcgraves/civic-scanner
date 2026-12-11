package entitlement_test

import (
	"context"
	"slices"
	"testing"

	"github.com/open-feature/go-sdk/openfeature"

	"github.com/andrewcgraves/civic-scanner/api/internal/entitlement"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const subscriber = "user_subscriber"

func flagsFor(user string, on ...featureflags.Key) featureflags.Func {
	return func(ctx context.Context, flag featureflags.Key) bool {
		return openfeature.TransactionContext(ctx).TargetingKey() == user && slices.Contains(on, flag)
	}
}

var everyFlag = []featureflags.Key{featureflags.Accounts, featureflags.WebhookSubscriptions, featureflags.DirectedPrompts, featureflags.PlanGranted}

func without(flag featureflags.Key) []featureflags.Key {
	return slices.DeleteFunc(slices.Clone(everyFlag), func(f featureflags.Key) bool { return f == flag })
}

func TestDecide(t *testing.T) {
	for _, tc := range []struct {
		name     string
		plan     store.Plan
		on       []featureflags.Key
		wantPlan store.Plan
		granted  bool
		webhooks entitlement.Reason
		directed entitlement.Reason
	}{
		{"paid", store.PlanPaid, without(featureflags.PlanGranted), store.PlanPaid, false, entitlement.Paid, entitlement.Paid},
		{"paid and granted", store.PlanPaid, everyFlag, store.PlanPaid, false, entitlement.Paid, entitlement.Paid},
		{"granted", store.PlanFree, everyFlag, store.PlanPaid, true, entitlement.Granted, entitlement.Granted},
		{"free", store.PlanFree, without(featureflags.PlanGranted), store.PlanFree, false, entitlement.FreePlan, entitlement.FreePlan},
		{"empty plan", "", without(featureflags.PlanGranted), store.PlanFree, false, entitlement.FreePlan, entitlement.FreePlan},
		{"unknown plan", "Paid", without(featureflags.PlanGranted), store.PlanFree, false, entitlement.FreePlan, entitlement.FreePlan},
		{"accounts off", store.PlanPaid, without(featureflags.Accounts), store.PlanPaid, false, entitlement.AccountsOff, entitlement.AccountsOff},
		{"accounts off for a free user", store.PlanFree, without(featureflags.Accounts), store.PlanPaid, true, entitlement.AccountsOff, entitlement.AccountsOff},
		{"webhooks off", store.PlanPaid, without(featureflags.WebhookSubscriptions), store.PlanPaid, false, entitlement.TurnedOff, entitlement.TurnedOff},
		{"webhooks off for a granted user", store.PlanFree, without(featureflags.WebhookSubscriptions), store.PlanPaid, true, entitlement.TurnedOff, entitlement.TurnedOff},
		{"webhooks off before the plan", store.PlanFree, []featureflags.Key{featureflags.Accounts}, store.PlanFree, false, entitlement.TurnedOff, entitlement.TurnedOff},
		{"directed off", store.PlanPaid, without(featureflags.DirectedPrompts), store.PlanPaid, false, entitlement.Paid, entitlement.TurnedOff},
		{"directed off for a granted user", store.PlanFree, without(featureflags.DirectedPrompts), store.PlanPaid, true, entitlement.Granted, entitlement.TurnedOff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := entitlement.Decide(t.Context(), flagsFor(subscriber, tc.on...), entitlement.Subject{WorkOSUserID: subscriber, Plan: tc.plan})
			want := entitlement.Decision{
				Plan:     tc.wantPlan,
				Granted:  tc.granted,
				Webhooks: entitlement.Verdict{Reason: tc.webhooks},
				Directed: entitlement.Verdict{Reason: tc.directed},
			}
			if got != want {
				t.Errorf("Decide = %+v, want %+v", got, want)
			}
		})
	}
}

func TestVerdictAllowed(t *testing.T) {
	for reason, want := range map[entitlement.Reason]bool{
		entitlement.Paid:        true,
		entitlement.Granted:     true,
		entitlement.FreePlan:    false,
		entitlement.TurnedOff:   false,
		entitlement.AccountsOff: false,
		"":                      false,
	} {
		if got := (entitlement.Verdict{Reason: reason}).Allowed(); got != want {
			t.Errorf("%q: Allowed = %v, want %v", reason, got, want)
		}
	}
}

func TestDecideAsksForTheSubject(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"no identity":      t.Context(),
		"another identity": featureflags.WithIdentity(t.Context(), "user_someone_else"),
	} {
		got := entitlement.Decide(ctx, flagsFor(subscriber, everyFlag...), entitlement.Subject{WorkOSUserID: subscriber, Plan: store.PlanFree})
		if !got.Granted || !got.Webhooks.Allowed() || !got.Directed.Allowed() {
			t.Errorf("%s: Decide = %+v, want every flag read for %s", name, got, subscriber)
		}
	}
}

func TestDecideRefusesWhenTheFlagsAreOnForSomeoneElse(t *testing.T) {
	got := entitlement.Decide(featureflags.WithIdentity(t.Context(), subscriber), flagsFor(subscriber, everyFlag...),
		entitlement.Subject{WorkOSUserID: "user_other", Plan: store.PlanPaid})
	if got.Webhooks.Reason != entitlement.AccountsOff || got.Directed.Allowed() || got.Granted {
		t.Errorf("Decide = %+v, want the other user's own flags, which are off", got)
	}
}
