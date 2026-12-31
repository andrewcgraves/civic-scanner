---
covers:
  - api/internal/featureflags/agencies.go
  - api/internal/httpapi/agency_visibility.go
script: agency-visibility.mjs
pages:
  - /agencies/la-metro
---

# Hidden agencies

An agency whose `agency-<slug>` flag is off is left out of the home page, `/agencies` and the API, and its pages, meetings and RSS feed are not found. The worker still checks it. A signed-in person the flag is on for in PostHog can open the agency's page and its meetings by their direct links.

## Sub-features

- `hidden-lists` leaves hidden agencies out of the home carousel and `/agencies`.
- `hidden-pages` answers 404 for a hidden agency's page, meetings and RSS feed, exactly as for an unknown slug.
- `preview` shows the agency page and its meeting pages to a signed-in person the flag is on for.

`agency-visibility.mjs` drives `hidden-lists` and `hidden-pages`, except a hidden agency's meetings, which the seed lacks.

## How to get to it (user POV)

- Open the site root or `/agencies`, or follow a direct link such as `/agencies/sandag`.

## Driving it with civic-verify

Preconditions: a run started with the agency flags off:

```bash
CIVIC_VERIFY_API_FLAGS=accounts,agency-rss-feeds,agency-submissions civic-verify up
```

`agency-list.mjs` fails on such a run, because it expects all eight agencies. `verify-base.mjs` starts the base with every flag on.

- **preview.** Not drivable locally: it needs WorkOS and PostHog. The API tests cover who sees a hidden agency, and the website tests cover asking again as the signed-in visitor.

## Explore

**Goals**

- Find any trace of LOSSAN or SANDAG while signed out.

**Vary**

- Direct links, the lists, and the width.

**Rules**

- No page names or links to LOSSAN or SANDAG.
- Every agency on `/agencies` opens.

## Gotchas

- A change to a flag reaches the public lists after up to about five minutes, because the website caches them.
