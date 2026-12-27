# Meeting page

A meeting page shows the meeting's title, agency and time, a timeline of where the meeting is (agenda found, revised, meeting, recording, transcript), one line of links (recording, original agenda, the agency's meeting page) and one AI note. Before a transcript the agenda comes first; once the recording has a transcript, "What happened" and the transcript lead and the agenda is folded at the end. A meeting without an agenda says so, and an unknown id is a 404.

## Sub-features

- `meeting-open-from-agency` reaches the meeting from its row on the agency page.
- `meeting-header` shows the breadcrumb `Agencies › <agency> › <title>`, the heading, the time, `list "Timeline"` and `list "Links for this meeting"`.
- `meeting-timeline` marks the latest step with `aria-current="step"`; a cancelled meeting stops at "Cancelled" with its date.
- `meeting-agenda-summary` shows the "Agenda" region with the summary as plain text and no AI note of its own.
- `meeting-no-agenda` shows "No agenda yet" for a meeting that has no agenda version. Every seeded meeting has one, so add a meeting to `scripts/seed.sql` to see it.
- `meeting-recording-empty` shows "No recording yet" under "Recording and transcript".
- `meeting-transcript` shows "What happened" with the summary, then "Transcript" with "Jump to" times, then the folded agenda.
- `meeting-audio` shows "Listen" first in the links and a player docked to the bottom once pressed. It needs stored audio, which the seed and a run do not have, so a baseline run shows no "Listen".
- `meeting-outline` shows "On this page": a sticky rail at 1024px and wider that marks the part in view, and a closed list above the agenda on narrower screens.
- `meeting-not-found` returns 404 for an unknown id.

## How to get to it (user POV)

- Click a meeting row on its agency page.
- Open a meeting link from the agency's RSS feed.

## Driving it with civic-verify

Preconditions:

- Baseline seed: see `README.md`. Meeting `1111…` is upcoming with agenda version 1, `2222…` is held with agenda version 2 and a transcribed recording, and `6666…` is cancelled.

- **Open from agency.** Starting on `/agencies/la-metro`, click the `link` with `href="/meetings/11111111-1111-4111-8111-111111111111"`. The tab title becomes `Verify Seed Board Meeting — LA Metro | Agendawire`.
- **Header.** You see `heading "Verify Seed Board Meeting"`, `list "Timeline"` with "Agenda found" marked `aria-current="step"` and "Meeting", "Recording" and "Transcript and summary" not yet reached, and `link "LA Metro's meeting page"` with `href="https://www.metro.net/about/board/"`.
- **Agenda and summary.** `link "Original agenda"` has `href="https://www.metro.net/about/board/verify-seed-agenda.pdf"`, and `region` "Agenda" shows "Verify seed summary: the board will vote on a fare capping pilot and bus lane enforcement." with no "Written by AI" note.
- **Recording.** `region` "Recording and transcript" shows "No recording yet".
- **Recording first.** On meeting `2222…`, `region` "What happened" comes before `region` "Transcript", and `region` "Agenda" is last with a closed "Show agenda". The timeline reads "Agenda found", "Revised, version 2", "Meeting held", "Recording found" and "Transcript and summary", the last marked `aria-current="step"`.
- **Outline.** On meeting `2222…` at 1280px wide, `navigation "On this page"` links `#what-happened`, `#recording-1-transcript`, the times `0:00` to `2:15:00`, then `#agenda`. Scroll to a time and its link gets `aria-current="location"`.
- **Cancelled.** On meeting `6666…`, the timeline ends at "Cancelled" with a date, and the page says "LA Metro cancelled this meeting."
- **Unknown id.** `civic-verify fetch <run-id> web /meetings/00000000-0000-4000-8000-000000000000 unknown-meeting` returns 404.
- **Second view.** `civic-verify fetch <run-id> api /meetings/11111111-1111-4111-8111-111111111111 api-meeting` returns the same title and summary.

## Gotchas

- Summaries, agenda change notes, recordings and transcripts are produced by the worker, which a run never starts. To show a state the seed lacks (a revised agenda, a transcript), add rows to `scripts/seed.sql`. If you can't, report the journey as blocked by that precondition.
- To drive the player, start an `adobe/s3mock` container, upload an MP3 encoded as the worker does (`-write_xing 0`; without it Chromium jumps to the wrong place), set `recordings.audio_key` and `audio_expires_at` for `5555…`, and restart the run's API with the `STORAGE_*` variables. Mute the browser.
- An id that is not a UUID is a 404 from the web app before the API is called, so it does not prove the API's 404.
