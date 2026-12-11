#!/usr/bin/env bash
set -euo pipefail

file="${1:-.github/rulesets/main.json}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY must be set}"

name="$(jq -r .name "$file")"
id="$(gh api --paginate "repos/$GITHUB_REPOSITORY/rulesets?includes_parents=false" \
  --jq ".[] | select(.name == \"$name\" and .source_type == \"Repository\") | .id")"
if [ -z "$id" ]; then
  echo "::error::$GITHUB_REPOSITORY has no ruleset named $name."
  exit 1
fi
live="$(gh api "repos/$GITHUB_REPOSITORY/rulesets/$id")"

keys='["name", "target", "enforcement", "conditions", "bypass_actors", "rules"]'
if ! jq -e 'has("bypass_actors")' <<<"$live" >/dev/null; then
  echo "::warning::This token cannot read bypass actors, so they are not compared. Set the RULESET_READ_TOKEN secret to include them."
  keys='["name", "target", "enforcement", "conditions", "rules"]'
fi

normalize() {
  jq -S --argjson keys "$keys" 'with_entries(select(.key as $k | $keys | index($k))) | .rules |= sort_by(.type)'
}

if ! diff -u --label "$file" --label "live ruleset $id" <(normalize <"$file") <(normalize <<<"$live"); then
  echo "::error::The live $name ruleset differs from $file. Re-import the file, or update it to match the live ruleset."
  exit 1
fi
echo "The live $name ruleset matches $file."
