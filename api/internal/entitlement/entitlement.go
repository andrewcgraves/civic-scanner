package entitlement

import (
	"context"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	FlagPlanGranted          = "paid-plan-granted"
	FlagWebhookSubscriptions = "webhook-subscriptions"
	FlagDirectedPrompts      = "webhook-directed-prompts"
)

type Flags func(ctx context.Context, flag string) bool

type Subject struct {
	WorkOSUserID string
	Plan         store.Plan
}

type Reason string

const (
	AccountsOff Reason = "accounts_off"
	TurnedOff   Reason = "turned_off"
	FreePlan    Reason = "free_plan"
	Paid        Reason = "paid"
	Granted     Reason = "granted"
)

type Verdict struct {
	Reason Reason
}

func (v Verdict) Allowed() bool { return v.Reason == Paid || v.Reason == Granted }

type Decision struct {
	Plan     store.Plan
	Granted  bool
	Webhooks Verdict
	Directed Verdict
}

func Decide(ctx context.Context, enabled Flags, s Subject) Decision {
	ctx = featureflags.WithIdentity(ctx, s.WorkOSUserID)
	d := Decision{Plan: store.PlanFree}
	plan := FreePlan
	switch {
	case s.Plan.IsPaid():
		d.Plan, plan = store.PlanPaid, Paid
	case enabled(ctx, FlagPlanGranted):
		d.Plan, d.Granted, plan = store.PlanPaid, true, Granted
	}
	switch {
	case !enabled(ctx, featureflags.Accounts):
		d.Webhooks = Verdict{AccountsOff}
	case !enabled(ctx, FlagWebhookSubscriptions):
		d.Webhooks = Verdict{TurnedOff}
	default:
		d.Webhooks = Verdict{plan}
	}
	d.Directed = d.Webhooks
	if d.Directed.Allowed() && !enabled(ctx, FlagDirectedPrompts) {
		d.Directed = Verdict{TurnedOff}
	}
	return d
}
