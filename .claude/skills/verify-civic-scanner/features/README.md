# Civic Scanner verification map

This directory is the maintained source for verifying what a visitor to Civic Scanner sees. Read this index before driving the app, then use the matching feature file as the recipe.

## Baseline preconditions

- A run started with `civic-verify up`, whose `civic-verify doctor <run-id>` passes with every line `ok`.
- `WEB_URL` and `API_URL` are taken from the `up` output, or from `civic-verify doctor`.
- All feature flags are on (`*`) on both sides. WorkOS, PostHog, Stripe and the worker are off.
- The six agencies come from migration 00002: `la-metro` (LA Metro), `metrolink`, `octa`, `rctc`, `sbcta`, `vctc`.
- The seed adds three meetings, all for `la-metro`, and nothing for the other five agencies:
  - `11111111-1111-4111-8111-111111111111`: "Verify Seed Board Meeting", scheduled 7 days after `up`, with agenda version 1 (`33333333-3333-4333-8333-333333333333`), which has a summary, and one `agenda_published` event that feeds the RSS feed.
  - `22222222-2222-4222-8222-222222222222`: "Verify Seed Past Committee Meeting", held 7 days before `up`, with agenda versions 1 and 2 (found 12 and 9 days before `up`, version 2 with a change note) and a recording whose 150-minute transcript and summary are ready.
  - `66666666-6666-4666-8666-666666666666`: "Verify Seed Cancelled Workshop", set for 3 days after `up` and cancelled 2 days before it, with agenda version 1.
- The seed also adds one user, `verify-seed@example.com`, for the worker's `set-role` command. No page shows it.
- Never drive a run this verification did not start.

## Driving conventions

- Start every recipe from the baseline state.
- In the browser, click by `ref` from `read_page` (`filter: "all"`). Agency and meeting rows are links whose accessible name is empty: take the `link` ref with the expected `href`, not the text node that `find` returns.
- Over HTTP, use `civic-verify fetch <run-id> web|api <path> <name>` and match markup as `>Text<` or by an `aria-label`.
- Treat paths, labels and IDs here as literal.

## Proof and skip reporting

- UI proof is a `read_page` excerpt (`<name>.aria.txt`) plus a screenshot (`<name>.jpg`), or an HTTP `fetch` body with the matched text quoted.
- Record the feature ID and the entry point with every artifact.
- Confirm data shown in the UI with a read-only second view: `civic-verify fetch <run-id> api ...` or `civic-verify sql`.
- If a path is unreachable, report the command you tried and the precondition that was missing. Never report a skipped entry point as verified through another path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior, then exactly four H2 sections in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with civic-verify`, `Gotchas`.

## Features

- [Home and agency list](./agency-list.md): the home page and `/agencies`, the agency links and the "Coming soon" badges.
- [Agency page](./agency-page.md): upcoming and past meetings, the empty state, the agency website and RSS links, an unknown slug.
- [Meeting page](./meeting-page.md): meeting details, the agenda with its AI summary, an agenda that is still missing, the recording placeholder, an unknown id.
- [Agency RSS feed](./agency-feed.md): `/agencies/<slug>/feed.xml`.
- [Signed-in features](./signed-in.md): the dashboard, subscriptions, billing, suggesting an agency and admin. These are not drivable locally.
