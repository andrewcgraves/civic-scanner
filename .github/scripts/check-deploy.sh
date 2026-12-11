#!/usr/bin/env bash
set -euo pipefail

sha="${SHA:?set SHA to the commit that was merged}"
api="${API_BASE_URL:-}"
web="${WEB_URL:-}"
delay="${DELAY_SECONDS:-20}"

if [ -z "$api" ] || [ -z "$web" ]; then
  echo "::notice title=Deploy check skipped::Set the PRODUCTION_API_BASE_URL (with /v1) and PRODUCTION_WEB_URL repository variables to check production after each merge."
  exit 0
fi
api="${api%/}"
web="${web%/}"

want=""
attempts="${QUICK_ATTEMPTS:-6}"
if ! git diff --quiet "$sha^" "$sha" -- api; then
  want="$sha"
  attempts="${DEPLOY_ATTEMPTS:-75}"
fi

for ((i = 1; ; i++)); do
  body="$(curl -sS --max-time 10 "$api/healthz" 2>/dev/null || true)"
  status="$(jq -r '.status // empty' <<<"$body" 2>/dev/null || true)"
  version="$(jq -r '.version // empty' <<<"$body" 2>/dev/null || true)"
  if [ "$status" = "ok" ] && { [ -z "$want" ] || [ "$version" = "$want" ]; }; then
    echo "API healthy at version ${version:-unknown}."
    break
  fi
  if [ "$i" -ge "$attempts" ]; then
    if [ -n "$want" ]; then
      echo "::error title=API not deployed::$api/healthz did not report status ok at version $want after $attempts checks (last: status ${status:-none}, version ${version:-none})."
    else
      echo "::error title=API unhealthy::$api/healthz did not report status ok after $attempts checks (last: status ${status:-none})."
    fi
    exit 1
  fi
  sleep "$delay"
done

for ((i = 1; ; i++)); do
  code="$(curl -sS -L -o /dev/null -w '%{http_code}' --max-time 20 "$web/" 2>/dev/null || true)"
  if [[ "$code" == 2?? ]]; then
    echo "Home page answered $code."
    exit 0
  fi
  if [ "$i" -ge "${QUICK_ATTEMPTS:-6}" ]; then
    echo "::error title=Home page unhealthy::$web/ answered ${code:-nothing} after $i checks."
    exit 1
  fi
  sleep "$delay"
done
