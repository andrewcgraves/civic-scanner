#!/usr/bin/env bash
set -euo pipefail

CONTRACT_EXCLUDE="require-lock-timeout,require-statement-timeout,ban-drop-column,ban-drop-table"

cd "$(dirname "$0")/../.."

squawk=node_modules/.bin/squawk
if [ ! -x "$squawk" ]; then
  echo "Squawk is not installed. Run 'make install' (or 'pnpm install' at the repository root)." >&2
  exit 2
fi

shopt -s nullglob
all_migrations=(api/migrations/*.sql)
shopt -u nullglob

number_of() {
  local name="${1##*/}"
  printf '%s' "${name%%_*}"
}

numbers=""
for path in "${all_migrations[@]}"; do
  number="$(number_of "$path")"
  if ! [[ "$number" =~ ^[0-9]{5}$ ]]; then
    echo "$path: a migration's name starts with a five-digit number and an underscore." >&2
    exit 1
  fi
  numbers+="$number"$'\n'
done
repeated="$(printf '%s' "$numbers" | sort | uniq -d | head -n 1)"
if [ -n "$repeated" ]; then
  echo "More than one migration is numbered $repeated. Number a new migration above the newest on main." >&2
  exit 1
fi

if [ -n "${MIGRATION_BASE:-}" ]; then
  newest="$(git ls-tree --name-only "$MIGRATION_BASE" api/migrations/ | grep -E '/[0-9]{5}_[^/]*\.sql$' | sed -E 's#^.*/([0-9]{5})_.*#\1#' | sort | tail -n 1)"
  while IFS= read -r added; do
    if [ "$((10#$(number_of "$added")))" -le "$((10#${newest:-0}))" ]; then
      echo "$added: the newest migration on $MIGRATION_BASE is ${newest}; number a new migration above it." >&2
      exit 1
    fi
  done < <(git diff --diff-filter=A --name-only "$MIGRATION_BASE" HEAD -- 'api/migrations/*.sql')
fi

if [ "$#" -eq 0 ]; then
  set -- "${all_migrations[@]}"
fi
if [ "$#" -eq 0 ]; then
  echo "No migrations to lint."
  exit 0
fi

reporter="tty"
if [ -n "${GITHUB_ACTIONS:-}" ]; then
  reporter=gcc
fi

failed=0
for file in "$@"; do
  args=(--reporter "$reporter" --stdin-filepath "$file")
  if grep -qiE '^-- \+goose NO TRANSACTION' "$file"; then
    args+=(--no-assume-in-transaction)
  else
    args+=(--assume-in-transaction)
  fi
  kind="expand"
  if grep -qiE '^-- migration: contract[[:space:]]*$' "$file"; then
    kind=contract
    args+=("--exclude=${CONTRACT_EXCLUDE}")
  fi
  echo "==> $file ($kind)"
  if ! awk '/^-- \+goose Down/ { exit } { print }' "$file" | "$squawk" "${args[@]}"; then
    failed=1
  fi
done

if [ "$failed" -ne 0 ]; then
  echo
  echo "Migration lint failed. Destructive changes belong in a separate, later"
  echo "migration marked with a '-- migration: contract' line."
  exit 1
fi
