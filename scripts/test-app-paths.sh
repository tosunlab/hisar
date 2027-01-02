#!/usr/bin/env bash
set -euo pipefail

scriptDirectory="$(cd "$(dirname "$0")" && pwd)"
workDirectory=$(mktemp -d)
trap 'rm -rf "$workDirectory"' EXIT
cd "$workDirectory"
git init -q
git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit --allow-empty -qm base
base=$(git rev-parse HEAD)
printf '*\n' > .dockerignore
git add .dockerignore
git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit -qm 'Change only Docker context policy'
head=$(git rev-parse HEAD)

# shellcheck source=scripts/app-paths.sh
source "$scriptDirectory/app-paths.sh"
releasePathspec=()
setReleasePathspec server
selected=$(git diff --name-only "$base" "$head" -- "${releasePathspec[@]}")
if [ "$selected" != .dockerignore ]; then
  printf 'Expected server release inputs to include only .dockerignore, got: %s\n' "$selected" >&2
  exit 1
fi
output=$(BASE_SHA=$base HEAD_SHA=$head WORKFLOW_FILE=.github/workflows/ci.yml GITHUB_OUTPUT=/dev/null \
  bash "$scriptDirectory/detect-app-changes.sh")
for expected in isAdminChanged=true isServerChanged=true isDesktopChanged=false isMobileChanged=false isAndroidChanged=false \
  isExtensionChanged=false isDocsChanged=false; do
  if [[ "$output" != *"$expected"* ]]; then
    printf 'Expected change detector output to contain %s, got:\n%s\n' "$expected" "$output" >&2
    exit 1
  fi
done
printf '%s\n' "$selected" "$output" 'Docker-context-only change selects server releases and admin/image CI.'

# commitChange <file> commits one change to <file> on top of $base and prints the commit.
commitChange() {
  git checkout -q "$base"
  mkdir -p "$(dirname "$1")"
  printf 'change\n' > "$1"
  git add "$1"
  git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit -qm "Change $1"
  git rev-parse HEAD
}

# The admin browser tests run against hisar-server and the hisar CLI, and every job but the phones' builds through the
# Makefile, so those changes select the tests that exercise them; a desktop build uses neither server nor phone code. The
# iPhone and Android jobs run only for their own folder and their test scripts, never for HisarKit, core/, the server, the
# CLI or the Makefile. The Go job skips changes only to the apps without Go and to Markdown.
while read -r file desktop mobile android admin go server extension docs raycast omp action; do
  head=$(commitChange "$file")
  output=$(BASE_SHA=$base HEAD_SHA=$head WORKFLOW_FILE=.github/workflows/ci.yml GITHUB_OUTPUT=/dev/null \
    bash "$scriptDirectory/detect-app-changes.sh")
  for expected in "isDesktopChanged=$desktop" "isMobileChanged=$mobile" "isAndroidChanged=$android" "isAdminChanged=$admin" \
    "isGoChanged=$go" "isServerChanged=$server" "isExtensionChanged=$extension" "isDocsChanged=$docs" \
    "isRaycastChanged=$raycast" "isOmpChanged=$omp" "isActionChanged=$action"; do
    if [[ "$output" != *"$expected"* ]]; then
      printf 'A change to %s: expected %s, got:\n%s\n' "$file" "$expected" "$output" >&2
      exit 1
    fi
  done
done <<'EOF'
server/internal/api/server.go false false false true true true false false false false true
server/cmd/hisar-sign-in-site-fixture/main.go true false false true true true false false false false true
cli/cmd/hisar/main.go true false false true true false false false false false true
cli/cmd/hisar/testdata/usage.golden true false false true true false false true false false true
Makefile true false false true true true true true true true true
mobile/ios/App/App.swift false true false false false false false false false false false
mobile/android/app/build.gradle.kts false false true false false false false false false false false
mobile/hisarkit/hisarkit.go false false false false true false false false false false false
scripts/test-ios-ui.sh false true false false true false false false false false false
scripts/package-ios.sh false true false false true false false false false false false
scripts/test-android-ui.sh false false true false true false false false false false false
scripts/ui-test-parts.sh false true true false true false false false false false false
extension/src/background/controller.ts false false false false false false true false false false false
docs/docs/security/threat-model.md false false false false false false false true false false false
raycast/src/index.ts false false false false false false false false true false false
omp/src/index.ts true false false false true false false false false true false
core/README.md true false false true false true false false false false true
scripts/get-build-number.sh true false false false true false false false false false false
.github/workflows/ci.yml true true true true true true true true true true true
.github/workflows/macos.yml true true false false true false false false false false false
.github/workflows/nightly.yml true true true true true true true true true true true
action/action.yml false false false false false false false false false false true
scripts/pin-action-cli.sh false false false false true false false false false false true
.github/workflows/action.yml false false false false true false false false false false false
EOF

# Release sets stay what each app is built from: a CLI change is not a reason to release the server.
head=$(commitChange cli/cmd/hisar/main.go)
setReleasePathspec server
if [ -n "$(git diff --name-only "$base" "$head" -- "${releasePathspec[@]}")" ]; then
  printf 'A CLI-only change selected a server release\n' >&2
  exit 1
fi
echo 'Server, CLI and Makefile changes select their tests; a CLI-only change still does not select a server release.'

assertReleaseInput() {
  local path=$1 app=$2 selected
  mkdir -p "$(dirname "$path")"
  printf '%s\n' "$app" > "$path"
  git add "$path"
  git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit -qm "Change $path"
  head=$(git rev-parse HEAD)
  setReleasePathspec "$app"
  selected=$(git diff --name-only "$head^" "$head" -- "${releasePathspec[@]}")
  [ "$selected" = "$path" ] || { echo "$path does not select a $app release" >&2; exit 1; }
}
for app in server cli desktop extension; do
  for path in "${releasePaths[@]}" ".github/workflows/release-$app.yml"; do
    assertReleaseInput "$path" "$app"
  done
done
output=$(BASE_SHA='' HEAD_SHA=$head IS_FORCED=true WORKFLOW_FILE=.github/workflows/ci.yml GITHUB_OUTPUT=/dev/null \
  bash "$scriptDirectory/detect-app-changes.sh")
for area in Desktop Mobile Android Admin Go Server Extension Docs Raycast Omp Action; do
  [[ "$output" = *"is${area}Changed=true"* ]] || { echo "release did not force $area tests" >&2; exit 1; }
done
echo 'All release evidence inputs select their apps; releases force every CI area without a diff.'

# Nightlies can repeat the same source on a later day, but normal custom builds still require a source change. A tag on
# another commit must never be reused.
nightlyDirectory="$workDirectory/nightly-fixture"
mkdir -p "$nightlyDirectory/scripts" "$nightlyDirectory/cli/cmd/hisar"
for script in app-paths.sh get-build-number.sh plan-release.sh plan-nightly-releases.sh release-notes.sh; do
  cp "$scriptDirectory/$script" "$nightlyDirectory/scripts/"
done
cd "$nightlyDirectory"
git init -q -b main
git config user.name Test
git config user.email test@example.invalid
git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit --allow-empty -qm 'Initial source'
printf 'package main\n' > cli/cmd/hisar/main.go
git add cli/cmd/hisar/main.go
git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit -qm 'Add CLI source'
git -c tag.gpgSign=false tag -a cli-0.1.0 -m 'CLI release'

if APP=cli RELEASE_TYPE=custom CUSTOM_VERSION=0.1.1-nightly.20261229 GITHUB_REF=refs/heads/main \
  GITHUB_OUTPUT=/dev/null GITHUB_STEP_SUMMARY=/dev/null bash scripts/plan-release.sh > "$nightlyDirectory/normal.log" 2>&1; then
  echo 'A normal custom build unexpectedly accepted no changes since its previous release' >&2
  exit 1
fi
grep -q 'nothing changed in cli' "$nightlyDirectory/normal.log" ||
  { echo 'The normal custom build failed for an unexpected reason' >&2; cat "$nightlyDirectory/normal.log" >&2; exit 1; }

nightlyOutput="$nightlyDirectory/nightly.output"
APP=cli RELEASE_TYPE=custom CUSTOM_VERSION=0.1.1-nightly.20261229 NIGHTLY_BUILD=true GITHUB_REF=refs/heads/main \
  GITHUB_OUTPUT="$nightlyOutput" GITHUB_STEP_SUMMARY=/dev/null bash scripts/plan-release.sh
grep -q '^tag=cli-0.1.1-nightly.20261229$' "$nightlyOutput" ||
  { echo 'The nightly release planner chose the wrong tag' >&2; exit 1; }
git -c tag.gpgSign=false tag -a cli-0.1.1-nightly.20261229 -m 'CLI nightly'
APP=cli RELEASE_TYPE=custom CUSTOM_VERSION=0.1.1-nightly.20261229 NIGHTLY_BUILD=true GITHUB_REF=refs/heads/main \
  GITHUB_OUTPUT=/dev/null GITHUB_STEP_SUMMARY=/dev/null bash scripts/plan-release.sh

printf 'package main\n// changed\n' > cli/cmd/hisar/main.go
git add cli/cmd/hisar/main.go
git -c commit.gpgsign=false -c user.name=Test -c user.email=test@example.invalid commit -qm 'Change CLI source'
if APP=cli RELEASE_TYPE=custom CUSTOM_VERSION=0.1.1-nightly.20261229 NIGHTLY_BUILD=true GITHUB_REF=refs/heads/main \
  GITHUB_OUTPUT=/dev/null GITHUB_STEP_SUMMARY=/dev/null bash scripts/plan-release.sh > "$nightlyDirectory/moved.log" 2>&1; then
  echo 'A nightly release unexpectedly reused a tag from another commit' >&2
  exit 1
fi
grep -q 'the tag cli-0.1.1-nightly.20261229 exists' "$nightlyDirectory/moved.log" ||
  { echo 'The nightly release rejected the moved tag for an unexpected reason' >&2; cat "$nightlyDirectory/moved.log" >&2; exit 1; }

matrixOutput="$nightlyDirectory/matrix.output"
NIGHTLY_DATE=20261229 GITHUB_REF=refs/heads/main GITHUB_OUTPUT="$matrixOutput" GITHUB_STEP_SUMMARY=/dev/null \
  bash scripts/plan-nightly-releases.sh
python3 - "$matrixOutput" <<'PY'
import json
import sys

values = dict(line.rstrip().split("=", 1) for line in open(sys.argv[1]))
items = json.loads(values["releases"])["include"]
assert [item["app"] for item in items] == ["server", "cli", "desktop", "extension", "docs"]
assert next(item for item in items if item["app"] == "cli")["version"] == "0.1.1-nightly.20261229"
assert values["date"] == "20261229"
PY
echo 'Nightly version planning allows unchanged sources and same-commit reruns, but refuses moved tags.'

# A release forces only the jobs that test what its app is built from; a forced run for no app (a nightly's or a manual
# one) or an unknown app runs every job.
while read -r app desktop mobile android admin go server extension docs raycast omp action; do
  output=$(BASE_SHA='' HEAD_SHA=$head IS_FORCED=true RELEASE_APP=$app WORKFLOW_FILE=.github/workflows/ci.yml \
    GITHUB_OUTPUT=/dev/null bash "$scriptDirectory/detect-app-changes.sh")
  for expected in "isDesktopChanged=$desktop" "isMobileChanged=$mobile" "isAndroidChanged=$android" "isAdminChanged=$admin" \
    "isGoChanged=$go" "isServerChanged=$server" "isExtensionChanged=$extension" "isDocsChanged=$docs" \
    "isRaycastChanged=$raycast" "isOmpChanged=$omp" "isActionChanged=$action"; do
    if [[ "$output" != *"$expected"* ]]; then
      printf 'A release of %s: expected %s, got:\n%s\n' "${app:-every app}" "$expected" "$output" >&2
      exit 1
    fi
  done
done <<'APPS'
server false false false true true true false false false false false
cli false false false false true false false false false false false
desktop true false false false true false false false false true false
extension false false false false false false true false false false false
docs false false false false false false false true false false false
unknown true true true true true true true true true true true
APPS
echo 'A release forces only its own app'"'"'s CI areas; nightlies, manual runs and unknown apps force every area.'
