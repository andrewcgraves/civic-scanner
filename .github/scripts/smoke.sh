#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
verify="$root/.claude/skills/verify-civic-scanner/scripts/civic-verify"
run_id="smoke-$(date +%Y%m%d-%H%M%S)-$$"
upcoming="11111111-1111-4111-8111-111111111111"
past="22222222-2222-4222-8222-222222222222"
failed=0

finish() {
  local code=$?
  if [ "$code" -ne 0 ] || [ "$failed" -ne 0 ]; then
    "$verify" logs "$run_id" api 2>/dev/null || true
    "$verify" logs "$run_id" web 2>/dev/null || true
  fi
  "$verify" down "$run_id" || true
}
trap finish EXIT

page() {
  local path="$1" want="$2" out status body text
  shift 2
  out="$("$verify" fetch "$run_id" web "$path" "page$(printf '%s' "$path" | tr -c 'A-Za-z0-9' '-')")"
  status="${out%% *}"
  body="${out#* }"
  if [ "$status" != "$want" ]; then
    echo "FAIL  $path: status $status, want $want"
    failed=1
    return
  fi
  for text in "$@"; do
    if ! grep -qF -- "$text" "$body"; then
      echo "FAIL  $path: no $text"
      failed=1
      return
    fi
  done
  echo "ok    $path ($status)"
}

"$verify" up "$run_id"
"$verify" doctor "$run_id"

page / 200 'aria-label="Agencies"' '>LA Metro<' '>VCTC<' 'href="/agencies/la-metro"' 'href="/agencies/vctc"' '>What Civic Scanner does<'
page /agencies 200 '>LA Metro<' 'href="/agencies/la-metro"' 'href="/agencies/metrolink"' '>Coming soon<'
page /agencies/la-metro 200 '>LA Metro<' '>Verify Seed Board Meeting<' '>Verify Seed Past Committee Meeting<' \
  "href=\"/meetings/$upcoming\"" 'href="/agencies/la-metro/feed.xml"'
page /agencies/metrolink 200 '>Meetings for this agency are not tracked yet.<'
page "/meetings/$upcoming" 200 '>Verify Seed Board Meeting<' 'href="https://www.metro.net/about/board/verify-seed-agenda.pdf"' \
  'Verify seed summary: the board will vote on a fare capping pilot and bus lane enforcement.'
page "/meetings/$past" 200 '>Verify Seed Past Committee Meeting<' '>What happened<' \
  'Verify seed transcript summary: the committee approved the fare capping pilot and continued bus lane enforcement.'
page /agencies/la-metro/feed.xml 200 '<title>LA Metro meetings</title>' 'Agenda posted: Verify Seed Board Meeting' \
  "/meetings/$upcoming</link>"
page /agencies/no-such-agency 404
page /meetings/00000000-0000-4000-8000-000000000000 404

feed_headers="${CIVIC_VERIFY_HOME:-$HOME/.cache/civic-verify}/$run_id/evidence/page-agencies-la-metro-feed-xml.headers"
if grep -qi '^content-type: application/rss+xml' "$feed_headers"; then
  echo "ok    /agencies/la-metro/feed.xml is application/rss+xml"
else
  echo "FAIL  /agencies/la-metro/feed.xml is not application/rss+xml"
  failed=1
fi

[ "$failed" -eq 0 ]
