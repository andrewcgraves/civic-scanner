#!/usr/bin/env bash
set -uo pipefail

command -v jq >/dev/null 2>&1 || exit 0
command -v git >/dev/null 2>&1 || exit 0
file="$(jq -r '.tool_input.file_path // empty')"
[ -n "$file" ] && [ -f "$file" ] || exit 0

common_dir() {
  (cd "$1" && cd "$(git rev-parse --git-common-dir 2>/dev/null)" && pwd -P)
}

dir="$(cd "$(dirname "$file")" && pwd -P)" || exit 0
file="$dir/$(basename "$file")"
root="$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null)" || exit 0
root="$(cd "$root" && pwd -P)" || exit 0
repo="$(common_dir "$(dirname "$0")")" || exit 0
[ -n "$repo" ] && [ "$(common_dir "$root")" = "$repo" ] || exit 0
case "$file" in
  "$root"/*) ;;
  *) exit 0 ;;
esac
rel="${file#"$root"/}"

run() {
  local out
  if ! out="$("$@" 2>&1)" || grep -q 'formatting file ' <<<"$out"; then
    printf 'Formatting %s failed:\n%s\n' "$file" "$out" >&2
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
