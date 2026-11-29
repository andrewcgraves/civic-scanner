# Meeting page

A meeting page shows the meeting's title, agency, status and time, a link to it on the agency's site, its agenda with the AI summary and a link to the original, and the recording and transcript section. A meeting without an agenda says so, and an unknown id is a 404.

## Sub-features

- `meeting-open-from-agency` reaches the meeting from its row on the agency page.
- `meeting-header` shows the breadcrumb `Agencies › <agency> › <title>`, the heading, the status badge, the time and "This meeting on <agency>'s site".
- `meeting-agenda-summary` shows the "Agenda" region with "Read the original agenda from <agency>", and a "Summary" region badged "AI-generated".
- `meeting-no-agenda` shows "No agenda yet" for a meeting that has no agenda version.
- `meeting-recording-empty` shows "No recording yet" under "Recording and transcript".
- `meeting-not-found` returns 404 for an unknown id.

## How to get to it (user POV)

- Click a meeting row on its agency page.
- Open a meeting link from the agency's RSS feed.

## Driving it with civic-verify

Preconditions:

- Baseline seed: meeting `11111111-1111-4111-8111-111111111111` has agenda version 1 with a summary, and meeting `22222222-2222-4222-8222-222222222222` has no agenda.

- **Open from agency.** Starting on `/agencies/la-metro`, click the `link` with `href="/meetings/11111111-1111-4111-8111-111111111111"`. The tab title becomes `Verify Seed Board Meeting — LA Metro | Civic Scanner`.
- **Header.** You see `heading "Verify Seed Board Meeting"`, the generic text "Scheduled", and `link "This meeting on LA Metro's site"` with `href="https://www.metro.net/about/board/"`.
- **Agenda and summary.** `region` "Agenda" has `link "Read the original agenda from LA Metro"` with `href="https://www.metro.net/about/board/verify-seed-agenda.pdf"`. The nested "Summary" region shows "AI-generated" and the text "Verify seed summary: the board will vote on a fare capping pilot and bus lane enforcement."
- **Recording.** `region` "Recording and transcript" shows "No recording yet".
- **No agenda.** `civic-verify fetch <run-id> web /meetings/22222222-2222-4222-8222-222222222222 meeting-past` returns 200, and the body contains `>Held<` and `>No agenda yet<`.
- **Unknown id.** `civic-verify fetch <run-id> web /meetings/00000000-0000-4000-8000-000000000000 unknown-meeting` returns 404.
- **Second view.** `civic-verify fetch <run-id> api /meetings/11111111-1111-4111-8111-111111111111 api-meeting` returns the same title and summary.

## Gotchas

- Summaries, agenda change notes, recordings and transcripts are produced by the worker, which a run never starts. To show a state the seed lacks (a revised agenda, a transcript), add rows to `scripts/seed.sql`. If you can't, report the journey as blocked by that precondition.
- An id that is not a UUID is a 404 from the web app before the API is called, so it does not prove the API's 404.
