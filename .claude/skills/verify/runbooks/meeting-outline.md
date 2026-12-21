---
id: meeting-outline
covers:
  - web/src/app/meetings/[id]/**
  - web/src/app/agencies/[slug]/page.tsx
  - web/src/app/page.tsx
  - web/src/components/agency-carousel.tsx
  - web/src/components/ui/date-time.tsx
  - api/internal/httpapi/**
script: runbooks/meeting-outline.mjs
---

# Meeting outline

## Journey

A visitor opens a meeting that has a transcript. At desktop width (1024 px and up) an "On this page" rail sits to the right: "What happened", "Transcript", and a list "Times in the transcript" with one link per 15 minutes. Clicking a rail link jumps to that section, and the rail marks the section at the top of the window with `aria-current="location"`. Below 1024 px the rail is replaced by a collapsed "On this page" disclosure above the content. The visitor reaches the meeting from the home page: LA Metro, then a past meeting. Page details are in `verify-civic-scanner/features/meeting-page.md`.

## Scripted

`runbooks/meeting-outline.mjs` at 1440×900:

1. `home-loaded`: the home page lists agencies.
2. Click the `a[href="/agencies/la-metro"]` row. `agency-page`: heading "LA Metro".
3. Click the link to `/meetings/22222222-2222-4222-8222-222222222222`. `meeting-page`: heading "Verify Seed Past Committee Meeting".
4. `rail-visible`: `nav[aria-label="On this page"]` is visible.
5. `rail-entries`: the rail has "What happened", "Transcript", and ten links under "Times in the transcript" (0:00 to 2:15:00).
6. `rail-none-current`: no rail link has `aria-current="location"` at the top of the page.

Handoff: the past meeting at the top of the page, desktop viewport, rail visible, nothing current.

## Explore

Rail links have accessible names equal to their text, so `take_snapshot` lists them as `link "Transcript"`, `link "1:00:00"`. The time links also appear in the transcript's "Jump to a time in the recording" list; use the uid inside `navigation "On this page"`. Check each criterion with `evaluate_script`, for example `() => [location.hash, [...document.querySelectorAll('nav[aria-label="On this page"] a[aria-current="location"]')].map(a => a.textContent)]`.

1. Click rail link "Transcript". Pass: `location.hash` is `#recording-1-transcript` and the only current rail link is "Transcript".
2. Click rail link "1:00:00". Pass: hash `#transcript-1-3600`, the only current rail link is "1:00:00", and the transcript anchor `a[href="#transcript-1-3600"]` with "Link to 1:00:00" is within 0 to 200 px of the top of the window.
3. Click "Back to top". Pass: hash `#main` and no rail link is current.
4. `emulate` with `viewport: "390x844x2,mobile,touch"`. Pass: the rail is not visible and the "On this page" disclosure (`details` with summary "On this page") is.
5. Click the disclosure's summary. Pass: the `details` element is `open`.
6. Click "What happened" inside the disclosure. Pass: hash `#what-happened` and the "What happened" heading is within 0 to 200 px of the top.
7. `emulate` with no viewport to restore the desktop size. Pass: the rail is visible again.

## Second view

`civic-verify fetch <run-id> api /meetings/22222222-2222-4222-8222-222222222222 api-meeting-outline`: status 200, `recordings[0].transcript.segments` has 150 entries, the last ending at 8985000 ms, which is why the rail offers times up to 2:15:00.

## Gotchas

- The rail only renders when the meeting has a summary or a transcript; the seed's upcoming meeting has neither, so it is not a substitute.
- `aria-current` follows scroll position, not the hash: any scroll between a click and its check can move it. Check right after each click.
- The recording is 1440×900, so the mobile steps appear small and letterboxed in the video.
