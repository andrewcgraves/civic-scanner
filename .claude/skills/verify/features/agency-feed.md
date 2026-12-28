---
covers:
  - web/src/app/agencies/[slug]/feed.xml/**
---

# Agency RSS feed

Each agency page links an RSS feed of what happened at its meetings: agendas published, agendas changed, transcripts ready. The web app serves it at `/agencies/<slug>/feed.xml` by proxying the API's feed, so feed readers get `application/rss+xml`.

## Sub-features

- `feed-link` gives the agency page a `link "RSS feed"`, and a `<link rel="alternate" type="application/rss+xml">` in its head.
- `feed-content` serves an RSS document titled "<agency> meetings" with one item per meeting event, newest first.
- `feed-not-found` returns 404 for an unknown slug.

## How to get to it (user POV)

- Click "RSS feed" on an agency page.
- Point a feed reader at the agency page; it discovers the alternate link.

## Driving it with civic-verify

Preconditions:

- Baseline seed: one `agenda_published` event, for meeting `11111111-1111-4111-8111-111111111111`. The other meetings have no events.

- **Find the link.** On `/agencies/la-metro`, `read_page` shows `link "RSS feed"` with `href="/agencies/la-metro/feed.xml"` and `type="application/rss+xml"`. The page head has `<link rel="alternate" type="application/rss+xml" href="/agencies/la-metro/feed.xml" title="LA Metro meetings"/>`.
- **Fetch the feed.** `civic-verify fetch <run-id> web /agencies/la-metro/feed.xml feed` returns 200. `feed.headers` has `content-type: application/rss+xml; charset=utf-8`, and `feed.body` has `<title>LA Metro meetings</title>` and exactly one `<item>`, titled `Agenda posted: Verify Seed Board Meeting (<date>)`, whose `<link>` is `WEB_URL/meetings/11111111-1111-4111-8111-111111111111`.
- **Unknown slug.** `civic-verify fetch <run-id> web /agencies/no-such-agency/feed.xml feed-unknown` returns 404.
- **Second view.** `civic-verify fetch <run-id> api /agencies/la-metro/feed.xml api-feed` returns the same document from the API.

## Explore

This feature is explored over HTTP with `civic-verify fetch`, not in the browser.

**Goals**

- Fetch the feed of every agency, and of a slug that doesn't exist.
- Follow every item's `<link>`.

**Vary**

- The order of agencies, and fetching a feed before and after opening its agency page.

**Rules**

- Every known agency's feed answers 200 with `content-type: application/rss+xml`, even when it has no items.
- Every item's `<link>` opens a meeting page that answers 200 and whose title matches the item's meeting.
- An unknown slug answers 404.

## Gotchas

- Feed items come from meeting events, which the worker writes in production. A meeting without events never appears in the feed, so an empty `<channel>` usually means a missing event, not a broken feed.
- The API caches rendered feeds per slug. Seed before the API starts, which `up` does.
- The feed sits behind the `agency-rss-feeds` flag. With it off, the link disappears from the agency page.
- Opening the feed URL in the browser pane can trigger a download or show raw XML depending on the browser. Prove the feed with `fetch`, and prove the link with `read_page`.
