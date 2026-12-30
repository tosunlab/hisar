#!/usr/bin/env bash
# Plans one dated custom-build version for each app in the Release workflow.
set -euo pipefail

apps=(server cli desktop extension docs)
nightlyDate=${NIGHTLY_DATE:-$(date -u +%Y%m%d)}
[[ "$nightlyDate" =~ ^[0-9]{8}$ ]] || { echo "NIGHTLY_DATE must be YYYYMMDD" >&2; exit 1; }
if [ -n "${GITHUB_REF:-}" ] && [ "$GITHUB_REF" != refs/heads/main ]; then
  echo "nightly releases must be built from main, not $GITHUB_REF" >&2
  exit 1
fi

releases='{"include":['
separator=
rows=
for app in "${apps[@]}"; do
  previousTag=$(git tag --list "$app-*" |
    grep -E "^$app-(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$" |
    sort -V | tail -n 1 || true)
  if [ -n "$previousTag" ]; then
    IFS=. read -r major minor patch <<< "${previousTag#"$app"-}"
    if [ "$patch" -lt 999 ]; then
      patch=$((patch + 1))
    elif [ "$minor" -lt 999 ]; then
      minor=$((minor + 1))
      patch=0
    elif [ "$major" -lt 999 ]; then
      major=$((major + 1))
      minor=0
      patch=0
    else
      echo "no nightly version remains after $previousTag" >&2
      exit 1
    fi
    baseVersion="$major.$minor.$patch"
  else
    baseVersion=0.1.0
  fi
  version="$baseVersion-nightly.$nightlyDate"
  bash scripts/get-build-number.sh "$version" >/dev/null
  releases+="$separator{\"app\":\"$app\",\"version\":\"$version\"}"
  separator=,
  rows+="| $app | \`$version\` |"$'\n'
done
releases+=']}'

{
  echo "releases=$releases"
  echo "date=$nightlyDate"
} >> "${GITHUB_OUTPUT:-/dev/null}"

{
  echo '### Nightly release plan'
  echo
  echo '| App | Version |'
  echo '|---|---|'
  printf '%s' "$rows"
} >> "${GITHUB_STEP_SUMMARY:-/dev/null}"
