---
covers:
  - web/src/app/page.tsx
  - web/src/app/agencies/page.tsx
  - web/src/components/agency-list.tsx
  - web/src/components/agency-carousel.tsx
script: agency-list.mjs
pages:
  - /agencies/la-metro
  - /agencies/lossan
  - /agencies/metrolink
  - /agencies/octa
  - /agencies/rctc
  - /agencies/sbcta
  - /agencies/sandag
  - /agencies/vctc
---

# Home and agency list

The home page explains Agendawire and shows every agency it covers as a card in a carousel. `/agencies` lists the same agencies, and there an agency with no meetings yet carries a "Coming soon" badge. Each agency links to its own page.

## Sub-features

- `home-render` shows the heading "Follow your transportation agency's board meetings", the "Agencies" carousel and the five features under "What Agendawire does", with no "Coming soon" badges.
- `home-carousel` shows one card per agency with its short name (LOSSAN, OCTA, RCTC, SBCTA, SANDAG, VCTC) and "Scroll back" and "Scroll forward" buttons that are disabled at each end. It scrolls slowly to the last card, rests, then scrolls back. Hovering, touching or focusing a card holds it. "Pause scrolling" stops it, and so do the arrows. It does not move by itself under `prefers-reduced-motion`.
- `list-links` lists every live agency as a link to `/agencies/<slug>` with its logo and website hostname.
- `list-coming-soon` on `/agencies` badges every agency with no meetings "Coming soon" and shows the note that explains the badge.
- `agencies-page` shows the same list at `/agencies` under the heading "Agencies".

`agency-list.mjs` drives `home-render`, `home-carousel`, `list-links`, `list-coming-soon` and `agencies-page`, except the hostnames, the five features, the touch and focus holds, the automatic return and reduced motion.

## How to get to it (user POV)

- Open the site root.
- Choose `Agencies` in the primary navigation, or in the breadcrumb on any agency or meeting page.

## Driving it with civic-verify

Preconditions:

- Baseline seed: `la-metro` has meetings, and the other agencies have none.

- **Open home.** Browser: `preview_start` with `url: WEB_URL`, then `read_page` with `filter: "all"`. You see the heading "Follow your transportation agency's board meetings", a region named `Agencies` with a list of card links, one per agency, and the buttons "Pause scrolling", "Scroll back" (disabled at first) and "Scroll forward". HTTP: `civic-verify fetch <run-id> web / home`.
- **Coming soon.** On `/agencies`, rows `lossan`, `metrolink`, `octa`, `rctc`, `sbcta`, `sandag` and `vctc` each contain the generic text "Coming soon". The `la-metro` row (`href="/agencies/la-metro"`, text "LA Metro" and "metro.net") does not. The note reads: Agencies marked "Coming soon" are not connected yet.
- **Agencies page.** Click the `link "Agencies"` with `href="/agencies"` in `navigation "Primary"`. The tab title becomes `Agencies | Agendawire` and one row per agency appears. HTTP: `civic-verify fetch <run-id> web /agencies agencies`.
- **Second view.** `civic-verify fetch <run-id> api /agencies api-agencies` returns the same slugs.

## Explore

**Goals**

- Reach every agency from the home carousel and from `/agencies`.
- Page the carousel to both ends and back, at 1440 px and at 390 px wide.

**Vary**

- Mouse or keyboard only (Tab and Enter).
- The order of agencies, and whether you start on `/` or `/agencies`.
- Resize between 1440 and 390 px partway through the carousel.

**Rules**

- "Scroll back" is disabled only at the start of the carousel, and "Scroll forward" only at the end.
- Every agency link opens a page whose heading names that agency.
- The home page shows no "Coming soon" badge. On `/agencies`, exactly the agencies without meetings carry one.

## Gotchas

- The rows are links only while the `agency-pages` flag is on. With the flag off they render as plain text with an external website link, and the agency pages return 404.
- "Suggest an agency" appears on `/agencies` only when WorkOS has a redirect URI configured, so it never appears in a local run. See `signed-in.md`.
- "Coming soon" depends on each agency's meeting list from the API. If the API is slow (over 10 seconds) every badge disappears rather than erroring.
