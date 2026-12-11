#!/usr/bin/env bash
set -euo pipefail

sha="${SHA:?set SHA to the deployed commit}"
api="${API_BASE_URL:-}"
web="${WEB_URL:-}"
delay="${DELAY_SECONDS:-20}"
api_wait="${API_WAIT_SECONDS:-600}"
web_wait="${WEB_WAIT_SECONDS:-120}"

if [ -z "$api" ] || [ -z "$web" ]; then
  echo "::notice title=Deploy check skipped::Set the PRODUCTION_API_BASE_URL (with /v1) and PRODUCTION_WEB_URL repository variables to check production after each deploy."
  exit 0
fi
if [[ ! "$sha" =~ ^[0-9a-f]{40}$ ]]; then
  echo "::error title=Deploy check misconfigured::SHA must be a full commit SHA, got '$sha'."
  exit 1
fi
api="${api%/}"
web="${web%/}"

serves() {
  [[ "$1" =~ ^[0-9a-f]{40}$ ]] && { [ "$1" = "$sha" ] || { git cat-file -e "$1^{commit}" 2>/dev/null && git merge-base --is-ancestor "$sha" "$1"; }; }
}

deadline=$((SECONDS + api_wait))
while :; do
  body="$(curl -sS --max-time 10 "$api/healthz" 2>/dev/null || true)"
  status="$(jq -r '.status // empty' <<<"$body" 2>/dev/null || true)"
  version="$(jq -r '.version // empty' <<<"$body" 2>/dev/null || true)"
  if [ "$status" = "ok" ] && serves "$version"; then
    if [ "$version" = "$sha" ]; then
      echo "API healthy at $sha."
    else
      echo "::notice title=Deploy superseded::$api/healthz is healthy at $version, a later commit that contains $sha."
    fi
    break
  fi
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "::error title=API not deployed::$api/healthz did not report status ok at $sha or a later commit within ${api_wait}s (last: status ${status:-none}, version ${version:-none})."
    exit 1
  fi
  sleep "$delay"
done

deadline=$((SECONDS + web_wait))
while :; do
  code="$(curl -sS -L -o /dev/null -w '%{http_code}' --max-time 20 "$web/" 2>/dev/null || true)"
  if [[ "$code" == 2?? ]]; then
    echo "Home page answered $code."
    exit 0
  fi
  if [ "$SECONDS" -ge "$deadline" ]; then
    case "$code" in
      403 | 429 | 503)
        echo "::error title=Home page refused the check::$web/ answered HTTP $code for ${web_wait}s. This can be bot protection challenging the GitHub runner rather than an outage: open the page in a browser before acting."
        ;;
      "" | 000)
        echo "::error title=Home page unreachable::$web/ did not answer within ${web_wait}s."
        ;;
      *)
        echo "::error title=Home page unhealthy::$web/ answered HTTP $code for ${web_wait}s."
        ;;
    esac
    exit 1
  fi
  sleep "$delay"
done
