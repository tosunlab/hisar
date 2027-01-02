# shellcheck shell=bash disable=SC2034
# What each app is built from, as git pathspecs. Sourced by detect-app-changes.sh (which CI jobs a pull request needs) and
# plan-release.sh and release-notes.sh (which commits a release has).
#
# The Go apps compile against core/ and go.work. The desktop app also counts cli/ and omp/: its module requires cli/, and
# the app bundles the hisar CLI and the omp plugin. The server image embeds the admin dashboard. The iPhone and Android
# jobs, the most expensive in CI, count only their own folder and the scripts their builds and tests run: a change to
# HisarKit, core/, the server, the CLI or the Makefile does not run them (the Go job tests HisarKit, and a release runs every
# job).

releasePaths=(.github/workflows/release.yml .github/workflows/nightly.yml .github/workflows/publish.yml
  scripts/plan-nightly-releases.sh scripts/release-evidence.py scripts/check-release-files.sh scripts/check-build-images.py)
sharedGoPaths=(core/ go.work go.work.sum scripts/go-toolchain.sh)
serverPaths=(server/ admin/ deploy/Dockerfile .dockerignore .github/workflows/release-server.yml "${releasePaths[@]}" "${sharedGoPaths[@]}")
cliPaths=(cli/ scripts/package-cli-release.sh .github/workflows/release-cli.yml "${releasePaths[@]}" "${sharedGoPaths[@]}")
desktopPaths=(desktop/ cli/ omp/ scripts/download-sparkle.sh scripts/get-build-number.sh scripts/package-desktop-dmg.sh
  scripts/package-desktop-flatpak.sh scripts/package-desktop-linux.sh scripts/package-desktop-update.sh
  scripts/desktop-keychain-entitlements.py scripts/test-desktop-keychain-entitlements.py scripts/test-emergency-kit-qr.swift
  scripts/sign-desktop-app.sh scripts/stage-omp-plugin.sh scripts/test-desktop-linux-package.sh scripts/test-download-sparkle.sh
  scripts/test-secret-clipboard.sh scripts/test-agent-sign-in-linux.sh
  .github/workflows/release-desktop.yml .github/workflows/macos.yml "${releasePaths[@]}" "${sharedGoPaths[@]}")
# The phone UI tests' own scripts and helpers, which both phones' tests run.
phoneTestPaths=(mobile/fast-test-kdf.sh mobile/cmd/ scripts/ui-test-partner.sh scripts/ui-test-parts.sh)
mobilePaths=(mobile/ios/ mobile/build-framework.sh scripts/package-ios.sh scripts/test-ios-ui.sh .github/workflows/macos.yml
  "${phoneTestPaths[@]}")
androidPaths=(mobile/android/ mobile/build-android-aar.sh scripts/install-android-sdk.sh scripts/test-android-ui.sh
  "${phoneTestPaths[@]}")
extensionPaths=(extension/ .github/workflows/release-extension.yml "${releasePaths[@]}")
# The CLI reference page is generated from hisar's usage text, so a usage change runs the docs checks.
docsPaths=(docs/ cli/cmd/hisar/testdata/usage.golden .github/workflows/release-docs.yml "${releasePaths[@]}")
# Apps without releases of their own, for CI only.
raycastPaths=(raycast/)
ompPaths=(omp/)
# The GitHub Action, which workflows use from this repository at a commit; .github/workflows/action.yml tests it.
actionPaths=(action/ scripts/pin-action-cli.sh)
# Globs of what no Go test or build reads, so a change only to these skips the Go job.
nonGoPaths=('extension/**' 'docs/**' 'raycast/**' 'mobile/ios/**' 'mobile/android/**' 'action/**' '**/*.md')
# CI also runs an app's tests when something those tests run against changes, without making that a reason to release
# the app: the admin dashboard's browser tests and the GitHub Action's end-to-end test run against a real hisar-server and
# the hisar CLI built from the same commit, and every job but the phones' builds through Makefile recipes.
testBackendPaths=(server/ cli/ Makefile)
# The desktop job's website sign-in test signs in to this fixture site.
desktopTestPaths=(server/cmd/hisar-sign-in-site-fixture/)

# A commit that only changes tests or documentation is not a reason to release; the docs site is made of Markdown, so
# only the tests are excluded from it.
releaseExcludedTestPaths=(':(exclude,glob)**/*_test.go' ':(exclude,glob)**/testdata/**' ':(exclude,glob)**/*.spec.ts'
  ':(exclude,glob)**/*.test.ts' ':(exclude,glob)**/end-to-end/**')
releaseExcludedMarkdownPaths=(':(exclude,glob)**/*.md')

# Sets releasePathspec to the pathspec of the commits a release of app ($1: server, cli, desktop, extension or docs) counts.
setReleasePathspec() {
  case "$1" in
    server) releasePathspec=("${serverPaths[@]}") ;;
    cli) releasePathspec=("${cliPaths[@]}") ;;
    desktop) releasePathspec=("${desktopPaths[@]}") ;;
    extension) releasePathspec=("${extensionPaths[@]}") ;;
    docs) releasePathspec=("${docsPaths[@]}") ;;
    *) echo "unknown app $1 (server, cli, desktop, extension or docs)" >&2; return 1 ;;
  esac
  releasePathspec+=("${releaseExcludedTestPaths[@]}")
  [ "$1" = docs ] || releasePathspec+=("${releaseExcludedMarkdownPaths[@]}")
}
