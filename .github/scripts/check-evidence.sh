#!/usr/bin/env bash
set -euo pipefail

found="$(git ls-files -- '*.mp4' '*.webm' '*.mov' '*.mkv' '*.gif' '*/actions.jsonl')"
if [ -n "$found" ]; then
  echo "Recordings are committed to the code. Publish them to the pull request instead with" >&2
  echo "node .claude/skills/verify/scripts/publish-evidence.mjs, and remove:" >&2
  while IFS= read -r path; do
    echo "  $path" >&2
  done <<<"$found"
  exit 1
fi
echo "No recordings are committed."
