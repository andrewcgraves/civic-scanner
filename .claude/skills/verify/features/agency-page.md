---
covers:
  - web/src/app/agencies/[slug]/page.tsx
  - web/src/app/agencies/[slug]/_components/**
---

# Agency page

An agency's page shows its upcoming meetings and past meetings, with links to the agency's website and its RSS feed. An agency with no meetings shows an empty state, and an unknown slug is a 404.

## Sub-features

- `agency-upcoming` lists future meetings under "Upcoming meetings" with a status badge and a local date and time.
- `agency-past` lists earlier meetings under "Past meetings".
- `agency-empty` shows "Meetings for this agency are not tracked yet." for an agency with no meetings.
- `agency-links` shows "Agency website" (an external link) and "RSS feed" (`type="application/rss+xml"`).
- `agency-logo` shows the agency's one-tone logo (`data-agency-logo="<slug>"`) to the right of the title, or a monogram of its initials when it has none. The rows on `/agencies` show the same mark before each name.
- `agency-not-found` returns 404 for an unknown slug.

## How to get to it (user POV)

- Click an agency row on the home page or on `/agencies`.
- Click the agency's name in the breadcrumb of one of its meeting pages.

## Driving it with civic-verify

Preconditions:

- Baseline seed: four `la-metro` meetings, none for `metrolink`.

- **Open from the list.** On the home page, click the `link` with `href="/agencies/la-metro"`. The tab title becomes `LA Metro | Agendawire`, with the heading "LA Metro" and a breadcrumb `Agencies › LA Metro`.
- **Upcoming.** `list "Upcoming meetings"` has two links: `href="/meetings/66666666-6666-4666-8666-666666666666"` with "Verify Seed Cancelled Workshop" and "Cancelled", then `href="/meetings/11111111-1111-4111-8111-111111111111"` with "Verify Seed Board Meeting" and "Scheduled".
- **Past.** `list "Past meetings"` has two links: `href="/meetings/22222222-2222-4222-8222-222222222222"` with "Verify Seed Past Committee Meeting" and "Held", then `href="/meetings/77777777-7777-4777-8777-777777777777"` with "Verify Seed Blocked Recording Meeting" and "Held".
- **Links.** `link "Agency website"` has `href="https://www.metro.net"`, and `link "RSS feed"` has `href="/agencies/la-metro/feed.xml"`.
- **Empty agency.** `civic-verify fetch <run-id> web /agencies/metrolink metrolink` returns 200, and the body contains `Meetings for this agency are not tracked yet.`
- **Unknown slug.** `civic-verify fetch <run-id> web /agencies/no-such-agency unknown-agency` returns 404.
- **Second view.** `civic-verify fetch <run-id> api /agencies/la-metro/meetings api-la-metro-meetings` lists all four seed ids.

## Explore

**Goals**

- Open each meeting row and come back, once with the browser's Back and once with the breadcrumb.
- Open an agency with no meetings and a slug that doesn't exist.

**Vary**

- Which agency and which meeting.
- Back or the breadcrumb.
- 1440 px or 390 px wide.

**Rules**

- Each meeting row opens that meeting's page, and Back returns to the agency page.
- Upcoming meetings are listed soonest first.
- The "RSS feed" link points at `/agencies/<slug>/feed.xml` for the agency you are on.
- An unknown slug shows the site's 404 page, not an error page.

## Gotchas

- The dates are relative to the time `up` ran, so a run left up for more than a week moves the "upcoming" meeting into the past. Start a fresh run instead.
- Times render in the server's time zone (`PST` locally), so they won't match UTC values in the API.
- With more than one page of past meetings, the heading becomes "Older meetings" on later pages (`?cursor=`). The seed has only one page.
