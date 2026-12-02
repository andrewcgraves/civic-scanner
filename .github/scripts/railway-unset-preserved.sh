#!/usr/bin/env bash
set -euo pipefail

usage="usage: $0 <railway config plan --json output> <expected unset json>"
plan="${1:?$usage}"
expected="${2:?$usage}"

rows="$(jq -r --slurpfile expected "$expected" '
  ([.currentGraph.resources[] | {key: .address, value: (.variables // {} | keys)}] | from_entries) as $live
  | .desiredGraph.resources[]
  | .name as $service
  | .address as $address
  | (.variables // {} | to_entries[])
  | select(.value.type == "preserve")
  | .key as $name
  | select(($live[$address] // []) | index($name) | not)
  | [$service, $name, (if ($expected[0][$service] // []) | index($name) then "expected" else "unexpected" end)]
  | @tsv
' "$plan")"

echo "<!-- railway-unset-preserved -->"
echo "### Preserved variables with no value"
echo

if [ -z "$rows" ]; then
  echo "Every variable declared with \`preserve()\` has a value."
  exit 0
fi

echo "| Service | Variable | Status |"
echo "|---|---|---|"
unexpected=0
while IFS=$'\t' read -r service name status; do
  if [ "$status" = "unexpected" ]; then
    unexpected=$((unexpected + 1))
    status="**unexpected**"
  fi
  echo "| \`$service\` | \`$name\` | $status |"
done <<<"$rows"

if [ "$unexpected" -gt 0 ]; then
  echo
  echo "Set each unexpected variable in Railway, or add it to \`.railway/expected-unset.json\`. The apply job fails until then."
  exit 1
fi
