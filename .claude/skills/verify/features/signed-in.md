---
covers:
  - web/src/app/dashboard/**
  - web/src/app/billing/**
  - web/src/app/submit-agency/**
  - web/src/app/admin/**
  - web/src/app/auth/**
---

# Signed-in features

Signed-in visitors get a dashboard, webhook subscriptions (create, edit, view deliveries, send a test), billing through Stripe, a form to suggest an agency, and, for admins, a review queue for those suggestions. All of these need a WorkOS session.

## Sub-features

- `dashboard` at `/dashboard`.
- `subscriptions` at `/dashboard/subscriptions`, `/dashboard/subscriptions/new`, `/dashboard/subscriptions/<id>` and `/dashboard/subscriptions/<id>/edit`.
- `billing` at `/billing`, `/billing/success` and `/billing/cancel`.
- `submit-agency` at `/submit-agency`.
- `admin-submissions` at `/admin/agency-submissions`.

## How to get to it (user POV)

- Sign in through `/auth/sign-in` (WorkOS AuthKit), then use the account links in the header.

## Driving it with civic-verify

Preconditions:

- A WorkOS staging tenant: `WORKOS_CLIENT_ID`, `WORKOS_COOKIE_PASSWORD` and `NEXT_PUBLIC_WORKOS_REDIRECT_URI` for the web app, and `WORKOS_CLIENT_ID`, `WORKOS_ISSUER` and `WORKOS_AUDIENCE` for the API, plus a test user. A local run has none of these, and `civic-verify up` blanks them on purpose.

- **Confirm it is off.** `civic-verify fetch <run-id> web /dashboard dashboard` returns 404, because accounts are off without WorkOS.
- **Everything else.** Not drivable. Report each sub-feature as unverified: precondition "WorkOS tenant and test user", and the command tried was the `fetch` above.

## Explore

Not drivable locally, for the same reason as the rest of this file. Report Explore as not run, with the precondition "WorkOS tenant and test user".

## Gotchas

- Do not paste real WorkOS, Stripe or PostHog credentials into a run to get past this. Only a dedicated staging tenant and test user, supplied by the user for that purpose, would make these journeys verifiable.
- The API's signed-in endpoints (`/v1/me`, `/v1/webhook-subscriptions`, ...) answer 503 `{"code":"auth_not_configured"}` while WorkOS is unset, so an API `fetch` proves only the refusal.
