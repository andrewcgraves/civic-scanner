# Agendawire verification map

This directory is the maintained source for verifying what a visitor to Agendawire sees. Read this index before driving the app, then use the matching feature file as the recipe.

## Baseline preconditions

- A run started with `civic-verify up`, whose `civic-verify doctor <run-id>` passes with every line `ok`.
- `WEB_URL` and `API_URL` are taken from the `up` output, or from `civic-verify doctor`.
- All feature flags are on (`*`) on both sides. WorkOS, PostHog, Stripe and the worker are off.
- The agencies come from migrations 00002, 00030 and 00032: `la-metro` (LA Metro), `lossan`, `metrolink`, `octa`, `rctc`, `sbcta`, `sandag`, `vctc`.
- The seed adds four meetings, all for `la-metro`, and nothing for the other agencies:
  - `11111111-1111-4111-8111-111111111111`: "Verify Seed Board Meeting", scheduled 7 days after `up`, with agenda version 1 (`33333333-3333-4333-8333-333333333333`), which has a summary, and one `agenda_published` event that feeds the RSS feed.
  - `22222222-2222-4222-8222-222222222222`: "Verify Seed Past Committee Meeting", held 7 days before `up`, with agenda versions 1 and 2 (found 12 and 9 days before `up`, version 2 with a change note) and a recording whose 150-minute transcript and summary are ready.
  - `66666666-6666-4666-8666-666666666666`: "Verify Seed Cancelled Workshop", set for 3 days after `up` and cancelled 2 days before it, with agenda version 1.
  - `77777777-7777-4777-8777-777777777777`: "Verify Seed Blocked Recording Meeting", held 14 days before `up`, with no agenda and one YouTube recording (a made-up video id) whose download was refused, so it has no transcript.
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

Each feature file starts with frontmatter, then an H1 title and one paragraph describing the user-visible behavior, then exactly five H2 sections in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with civic-verify`, `Explore`, `Gotchas`.

The frontmatter tells `scripts/verify-select.mjs` when a change should rerun the feature:

```yaml
---
covers:
  - <glob of a source path whose change this feature's proof covers>
script: <feature>.mjs
pages:
  - <path of a page exploring must reach>
---
```

- `covers` lists only the files that render this feature, so a pass means the changed file was exercised. Globs use `**` and `*`; brackets are literal, so `web/src/app/meetings/[id]/**` matches the route folder. A file that no feature covers is reported as `uncovered`, which is the intended result for shared code such as `api/internal/httpapi/`: decide which features it reaches and drive those.
- `script` is optional. It names a Playwright script beside the feature file that drives the feature and checks every result that has an exact expected value. It uses `scripts/drive-lib.mjs` (`goto`, `chapter`, `click`, `viewport`, `shot`, `check`) and saves a screenshot with `shot` at each state worth looking at; pass `shot` a locator to center that element first. The feature file names the sub-features the script drives and does not repeat its steps.
- `pages` is optional. It lists the pages whose rules an agent should check, one per state or record worth seeing. `verify-video` tells the agent which of them the script did not reach, and the report names any that nobody visited.
- When a script exists, add a check to it for behavior a change adds or fixes. `verify-base` proves the change by showing that check fail on the merge base.
- `Explore` is for step 6 of `SKILL.md`, where an agent drives the feature on its own. It gives goals, not steps, in bold-labeled lists: **Goals** (what a visitor would try to do), **Vary** (what to change from run to run: order, input, viewport, mouse or keyboard) and **Rules** (what must hold after every action, beyond the baseline rules below), and optionally **Known** (problems already found and not fixed yet, so nobody spends a run on them again; delete the line with the fix). Write each rule so a snapshot, a URL, an attribute or a short `evaluate_script` can decide it.

## Baseline rules for Explore

These hold for every feature. The recorder checks the first three on its own, after every action, and `verify-video finish` reports a break:

- No error appears in the console.
- No request to the site is answered with a 5xx or a 404, unless you caused it on purpose.
- At phone width the page doesn't scroll sideways. It compares `scrollWidth` with `clientWidth`; `innerWidth` grows with the content under mobile emulation, so it can't show the problem.
- With the keyboard, Tab reaches every link and button you used, and the focused one is visibly marked. You check this one.

## Features

- [Home and agency list](./agency-list.md): the home page and `/agencies`, the agency links and the "Coming soon" badges.
- [Hidden agencies](./agency-visibility.md): agencies whose flag is off, in the lists and by direct link.
- [Agency page](./agency-page.md): upcoming and past meetings, the empty state, the agency website and RSS links, an unknown slug.
- [Meeting page](./meeting-page.md): meeting details, the agenda with its AI summary, an agenda that is still missing, the recording placeholder, a recording that will have no transcript, an unknown id.
- [Meeting audio](./meeting-audio.md): the player on a meeting's page, from "Listen" to the highlighted sentence. It needs stored audio, which the seed lacks.
- [Agency RSS feed](./agency-feed.md): `/agencies/<slug>/feed.xml`.
- [Signed-in features](./signed-in.md): the dashboard, subscriptions, billing, suggesting an agency and admin. These are not drivable locally.
