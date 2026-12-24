# Home and agency list

The home page explains Agendawire and shows every agency it covers as a card in a carousel. `/agencies` lists the same agencies, and there an agency with no meetings yet carries a "Coming soon" badge. Each agency links to its own page.

## Sub-features

- `home-render` shows the heading "Follow your transportation agency's board meetings", the "Agencies" carousel and the five features under "What Agendawire does", with no "Coming soon" badges.
- `home-carousel` shows one card per agency with its short name (OCTA, RCTC, SBCTA, VCTC) and scrolls slowly through all of them in a loop. Hovering, touching or focusing a card holds it. "Pause scrolling" stops it, and so do "Scroll back" and "Scroll forward". It does not move by itself under `prefers-reduced-motion`.
- `list-links` lists every live agency as a link to `/agencies/<slug>` with its website hostname.
- `list-coming-soon` on `/agencies` badges every agency with no meetings "Coming soon" and shows the note that explains the badge.
- `agencies-page` shows the same list at `/agencies` under the heading "Agencies".

## How to get to it (user POV)

- Open the site root.
- Choose `Agencies` in the primary navigation, or in the breadcrumb on any agency or meeting page.

## Driving it with civic-verify

Preconditions:

- Baseline seed: `la-metro` has meetings, and the other five agencies have none.

- **Open home.** Browser: `preview_start` with `url: WEB_URL`, then `read_page` with `filter: "all"`. You see the heading "Follow your transportation agency's board meetings", a region named `Agencies` with a list of six card links, and the buttons "Pause scrolling", "Scroll back" and "Scroll forward". The loop repeats the cards as `aria-hidden` copies, so count only the visible-to-assistive-technology ones. HTTP: `civic-verify fetch <run-id> web / home`.
- **Coming soon.** On `/agencies`, rows `metrolink`, `octa`, `rctc`, `sbcta` and `vctc` each contain the generic text "Coming soon". The `la-metro` row (`href="/agencies/la-metro"`, text "LA Metro" and "metro.net") does not. The note reads: Agencies marked "Coming soon" are not connected yet.
- **Agencies page.** Click the `link "Agencies"` with `href="/agencies"` in `navigation "Primary"`. The tab title becomes `Agencies | Agendawire` and six rows appear. HTTP: `civic-verify fetch <run-id> web /agencies agencies`.
- **Second view.** `civic-verify fetch <run-id> api /agencies api-agencies` returns the same six slugs.

## Gotchas

- The rows are links only while the `agency-pages` flag is on. With the flag off they render as plain text with an external website link, and the agency pages return 404.
- "Suggest an agency" appears on `/agencies` only when WorkOS has a redirect URI configured, so it never appears in a local run. See `signed-in.md`.
- "Coming soon" depends on each agency's meeting list from the API. If the API is slow (over 10 seconds) every badge disappears rather than erroring.
