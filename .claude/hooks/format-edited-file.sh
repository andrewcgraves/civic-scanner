#!/usr/bin/env bash
set -uo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd -P)"

command -v jq >/dev/null 2>&1 || exit 0
file="$(jq -r '.tool_input.file_path // empty')"
[ -n "$file" ] && [ -f "$file" ] || exit 0

file="$(cd "$(dirname "$file")" && pwd -P)/$(basename "$file")"
case "$file" in
  "$root"/*) ;;
  *) exit 0 ;;
esac
rel="${file#"$root"/}"

run() {
  local out
  if ! out="$("$@" 2>&1)" || [ -n "$out" ]; then
    printf 'Formatting %s failed:\n%s\n' "$rel" "$out" >&2
    exit 2
  fi
}

case "$rel" in
  api/*.go)
    lint="$(make -s -C "$root" --no-print-directory print-GOLANGCI_LINT 2>/dev/null)"
    [ -x "$lint" ] || exit 0
    cd "$root/api" && run "$lint" fmt "${rel#api/}"
    ;;
  web/*)
    prettier="$root/web/node_modules/.bin/prettier"
    [ -x "$prettier" ] || exit 0
    cd "$root/web" && run "$prettier" --write --ignore-unknown --log-level warn "${rel#web/}"
    ;;
esac
exit 0
