---
sidebar_label: "CI and releases"
---

# CI and releases

How GitHub Actions tests pull requests, and how `server`, `cli`, `desktop`, `extension` and `docs` releases are cut, built and published. Deploying a released server image: [Self-hosting](../self-host/install.md).

GitHub Actions runs CI on pull requests, on manual runs (Actions → CI → Run workflow) and on a release that asks for it, never
on pushes to `main`: a merge was already tested as its pull request. A new push to a pull request cancels its running CI.

## Nightly releases

`.github/workflows/nightly.yml` runs at 00:00 UTC daily from `main` and can also be started manually from `main`. It runs
exact-commit CI once, then creates dated prereleases for the server, CLI, desktop, browser extension and docs. The server
and docs images are pushed with dated custom-version tags plus a moving `:nightly` tag; desktop and Firefox nightlies are
unsigned/unpublished custom builds and do not replace app updates. These prereleases are not published as stable releases.

The same run builds a signed iOS IPA, Android APK and `HisarKit.aar`, then attaches them to the `mobile-nightly-YYYYMMDD`
prerelease. The iOS IPA uses Ad Hoc provisioning and can only be installed on devices listed in its profiles; builds are
not uploaded to TestFlight or Google Play. Configure these repository Actions secrets before the first scheduled run:

| Secret | Value |
|---|---|
| `IOS_DISTRIBUTION_CERTIFICATE` | Base64-encoded Apple Distribution `.p12` |
| `IOS_DISTRIBUTION_CERTIFICATE_PASSWORD` | The `.p12` password |
| `IOS_HISAR_AD_HOC_PROFILE` | Base64-encoded Ad Hoc profile for the Hisar app, named `Hisar App Store` |
| `IOS_HISAR_AUTOFILL_AD_HOC_PROFILE` | Base64-encoded Ad Hoc profile for AutoFill, named `HisarAutoFill App Store` |
| `IOS_HISAR_NOTIFICATION_SERVICE_AD_HOC_PROFILE` | Base64-encoded Ad Hoc profile for notifications, named `HisarNotificationService App Store` |
| `IOS_HISAR_WIDGETS_AD_HOC_PROFILE` | Base64-encoded Ad Hoc profile for the Live Activity extension, named `HisarWidgets App Store` |
| `ANDROID_NIGHTLY_KEYSTORE` | Base64-encoded Android signing keystore |
| `ANDROID_NIGHTLY_KEY_ALIAS` | The Android keystore alias |
| `ANDROID_NIGHTLY_KEYSTORE_PASSWORD` | The Android keystore password |
| `ANDROID_NIGHTLY_KEY_PASSWORD` | The Android signing-key password |

Each iOS profile must include the nightly test devices and match the production bundle IDs, app group, keychain group and
push entitlements. The Android keystore must be the signing key for the installed package identity. The existing
`RELEASE_DEPLOY_KEY` is also needed to create the dated tags under the repository tag ruleset.

## Continuous integration

`.github/workflows/ci.yml` (Linux runners): gofmt, vet and all Go tests against Postgres (failing on any skipped test except the
`TestIntegration…` tests and `TestRecordOpenSSHFixture`) in one job, and the CLI for every release platform and the end-to-end test
of the built binaries in another (both unless the pull request changes only `extension/`, `docs/`, `raycast/`, `mobile/ios/`,
`mobile/android/` or Markdown; the tests create accounts with the minimum Argon2 parameters, through the test-only build tag
`hisar_fast_test_kdf`, which `scripts/check-fast-test-kdf.sh` keeps out of every release build),
the server Docker image for amd64 and arm64 (built into a throwaway registry and booted, never pushed; when the server or what it
builds from changes), the desktop app's Linux build (when the desktop app or what it builds from changes, as below), the extension
(tests, Chromium end-to-end tests and zip, when `extension/` changes) with the share link page in Chromium against the server (when
the extension or the server changes), the admin dashboard (typecheck, tests, the `admin/src/themes.css`
freshness check and Chromium end-to-end tests against the server; only when the pull request changes `admin/`, `server/`,
`core/`, `go.work` or the workflow), and the Android app (`HisarKit.aar`, the `ThemePalettes.kt` freshness check, the debug and
release APKs, lint and the JVM tests in one job, and the instrumented tests on x86_64 API 36 emulators against a local server in
three more, split by the test classes' measured run times in `scripts/ui-test-parts.sh`; only when the pull request changes
`mobile/android/`, the Android build and test scripts or the workflow, never for HisarKit, `core/`, the server, the CLI or the
Makefile alone, and not while the pull request has the label `skip-android`, for changes whose Android build
and tests already passed locally with `make build-android-aar build-android test-android test-android-ui`; add the label before
pushing). One job runs the small checks, each when its app changes: the desktop frontend (typecheck, tests, bundle check), the docs
site (host typecheck, then its image built and served once), the extension's Firefox end-to-end tests on Firefox 140 and 153, the
omp plugin and the Raycast extension. A change to the workflow runs every job, and a change to the Makefile every job but the iPhone and Android ones.

`.github/workflows/action.yml` tests the GitHub Action in `action/` when the pull request changes it, `core/`, `go.work`, the
server, the CLI, the Makefile or the workflow: the action's shell tests (`action/test/test-action.sh`), then the action in a job
against a real `hisar-server` and the `hisar` built from the commit (exporting secrets to later steps, running a command with
one, failing on a missing item or token, installing the pinned and an unpinned release), a second job that reads the first
job's log through the Actions API and fails if a test secret appears in it unmasked, and the pinned release's install on macOS
and Windows. It is a workflow of its own because reading a log needs `actions: read`, which the release workflows don't give
`ci.yml`; its result job, "GitHub Action result", passes when every job passed or was skipped.

`.github/workflows/caches.yml` runs on every push to `main`: it compiles every Go test and builds the Android app and both
`HisarKit` builds, so main's caches hold what pull requests restore; a pull request saves a cache only when main has none for its
key. Pushes queue rather than cancel each other, so the slowest job finishes, and the macOS HisarKit job may fail (no
`xcode-27` runner) without failing the run. `cleanup-caches.yml` deletes closed pull requests' caches, which otherwise count
against the repository's 10 GB and evict main's, daily on a schedule: GitHub refuses `pull_request_target` on public
repositories by default, so a workflow on that event never starts.
Gradle's configuration cache is saved only with the repository secret `GRADLE_ENCRYPTION_KEY` (`openssl rand -base64 16`).

The extension job installs dependencies once. Its Chromium tests build the Chrome and Firefox outputs, then the job lints
the Firefox output and packages both without rebuilding. The Chrome ZIP contains the output used by those browser tests.
The standalone `make test-extension`, `make test-extension-end-to-end` and `make build-extension` commands still install
their own dependencies.

The docs job typechecks on the host and builds the site only inside `docs/Dockerfile`. It boots that image and checks the
home page and CLI page. Local `make test-docs` still typechecks and builds; `make build-docs` and the docs release workflow
also keep their builds.

`.github/workflows/macos.yml` builds the Mac app (Touch ID and Sparkle tests, bundle and signature checks) and the iPhone app
(HisarKit, Xcode project check, unit tests, then UI tests against a local server in three parts, split by the test classes'
measured run times in `scripts/ui-test-parts.sh`: the build job runs part 1 on the simulator it booted while building, and parts
2 and 3 start alongside it, boot their simulators while the app builds and then run its build) on
GitHub's `macos-26` runners with Xcode 26.6. The iPhone jobs turn off Spotlight indexing before the simulator boots. A failed
iPhone UI test runs a second time, alone with the other failed tests, against an emptied database with a new server and
partner, and fails the job only when it fails again. The job log, the job summary and a warning or error annotation name every
test that needed the second run, and the job uploads both result bundles, so a flaky test stays visible in a green run. macOS
minutes count ten times against the plan's included minutes, so each job runs only when the pull request, compared with its base
branch on every push, changes what it builds (`scripts/detect-app-changes.sh`):

- the Mac app when `desktop/`, `cli/` (the app bundles `hisar`), `core/`, `go.work`, its packaging scripts or the workflow
  changes (`scripts/app-paths.sh` lists them);
- the iPhone app when `mobile/ios/`, `mobile/build-framework.sh`, the iPhone UI test scripts or the workflow changes; a change
  to HisarKit, `core/`, the server, the CLI or the Makefile alone does not run it (the Go job tests HisarKit, and a release
  runs every job), nor does an Android-only change;
- both, whatever changed, while the pull request has the label `run-macos`;
- not the iPhone app while the pull request has the label `skip-ios`, for changes whose iPhone build, unit tests and UI tests
  already passed locally (`make build-ios-framework build-ios test-ios test-ios-ui`). Add the label before pushing: a run
  reads the labels the pull request has when it starts. The jobs then report as skipped;
- or by hand: Actions → macOS and iOS → Run workflow, on a branch (tick "Build and test the iPhone app" to add the iPhone job).

A run takes roughly 15–25 minutes for the Mac app, and for the iPhone app about 10 minutes of build then about 5 minutes of UI
tests in each of three parts, so about 150–250 included minutes for the Mac app alone and up to about 750 with the iPhone app. A desktop release build costs
about the same as the Mac app job.

## Releases

Releases are tags without a `v`: `server-X.Y.Z`, `cli-X.Y.Z`, `desktop-X.Y.Z`, `extension-X.Y.Z` and `docs-X.Y.Z`. Each release is one run of
Actions → Release → Run workflow (or `gh workflow run release.yml -f app=server -f type=minor`), on `main`:

- **App**: `server`, `cli`, `desktop`, `extension` or `docs`.
- **Release type**: `patch`, `minor` or `major` bumps the app's newest `<app>-X.Y.Z` tag (`0.1.14` → `0.1.15`, `0.2.0`,
  `1.0.0`; an app's first release is `0.1.0`), and `custom` takes **Version** as it is: `0.2.1`, or `0.3.0-rc1` for a custom
  build that is built the same way, marked "(custom build)" and can never be published. A custom build may run on any branch.
- **Dry run**: only the plan.
- **Skip the tests**: for emergencies only. The run skips CI and the macOS tests and goes straight to the tag and the build.
  The run name, its summary, `release-evidence.json` (`tests.ci: "skipped"`) and a warning on the publish step all say that
  the release was not tested; the approver of the publication sees it there. Everything else, the attestations included, is
  unchanged.

The run then goes on by itself (`scripts/plan-release.sh` plans it):

1. **Plan**: the next version, which must be newer than the previous release and not tagged yet, and the commits since the
   previous release that change what the app is built from (`scripts/app-paths.sh`, without tests, and without Markdown
   except for the docs site, which is made of it). It refuses a
   release without such commits, and warns about a patch release with a breaking change (`feat(core)!: …` or a
   `BREAKING CHANGE:` footer). The run summary shows the plan.
2. **CI** runs, on the exact event commit, the `ci.yml` jobs that test what the released app is built from (the server image also
   runs Go and the admin dashboard, the desktop app Go and omp, the CLI Go; a nightly runs every job), plus the desktop jobs in `macos.yml` for desktop releases.
   Successful tests are mandatory, including custom builds, unless the run was started with **Skip the tests**; then both
   jobs are skipped and the evidence records it. A dry run stops after the plan.
3. **Tag**: the annotated tag on that commit; its message is the title and the changes, which the desktop app's Sparkle
   update shows as release notes. The deploy key in `RELEASE_DEPLOY_KEY` pushes it, past the tag ruleset.
4. **Build**: `release-<app>.yml`, which only the Release workflow calls. The desktop app builds the Mac DMG and Sparkle update
   and the Linux packages and Flatpak (amd64 and arm64); for a release version (not a custom build), the job "Sign the Linux
   packages for in-app updates" then writes `Hisar-X.Y.Z-linux-<arch>.<deb|rpm|AppImage|flatpak>.sig` with the Sparkle key
   (`desktop/cmd/hisar-update-key sign`), the signatures the Linux app checks before it installs an update. The server pushes
   `ghcr.io/tosunlab/hisar-server:X.Y.Z` and the
   docs site `ghcr.io/tosunlab/hisar-docs:X.Y.Z` (both amd64 and arm64). The extension builds the Chrome zip and the Firefox
   add-on, which addons.mozilla.org signs as unlisted (`web-ext sign`, with the extension's source attached for review) into
   `hisar-extension-firefox-X.Y.Z.xpi`. AMO signs each version once, even if its prerelease is never published, so the next
   release needs a new version; a custom build's Firefox package is the unsigned `hisar-extension-firefox-X.Y.Z-label-unsigned.zip`.
   Every builder checks out the immutable event SHA, not the release tag.
5. **Prerelease** contains every release file and `release-evidence.json`. The evidence binds the commit, test results (or that
   the tests were skipped), workflow run, file digests, and the server or docs image digest. Keyless GitHub artifact
   attestations cover every final file and the image index after packaging and signing. The run verifies them and rejects a moved release tag before creating the prerelease.
6. **Publish**: waits in the environment `publish-<app>` until a reviewer approves it (Review deployments on the run). A newer
   release of the app that reaches this step replaces an older one still waiting. It refuses a version older than the app's
   published release, verifies the evidence and attestations against the tag's full source SHA with the verifier from that
   commit, not from the default branch, then
   - server and docs: points `ghcr.io/tosunlab/hisar-server` or `hisar-docs` `:X.Y.Z`, `:X.Y` and `:latest` at the verified
     immutable image digest, so a version tag moved after the build is reset;
   - desktop: renames the release's `update-unpublished.json` to `update.json`, which offers the version to every Mac app as an
     automatic update;
   - extension: writes `updates.json`, naming this version's `.xpi` and its SHA-256, to the prerelease
     `extension-firefox-updates`; installed Firefox add-ons poll it (the manifest's `update_url`);
   - all: rewrites the notes to cover every change since the published release, turns the prerelease into a release and marks
     it latest.

After a CLI release is published, pin it for the [GitHub Action](../developers/ci-and-service-accounts.md#github-actions):
`scripts/pin-action-cli.sh X.Y.Z` verifies the artifact attestations of the release's `SHA256SUMS` and of every archive, then
writes `action/hisar-cli.sha256`, which the action installs by default and checks its download against. Open a pull request
with the change.

### The iPhone app

The iPhone app is not part of the Release workflow: it is archived on a Mac that holds the team's Apple Distribution
certificate and App Store profiles, and uploaded to App Store Connect by hand. Its releases are tags too, `ios-X.Y.Z`, with
their own versions. `make package-ios VERSION=<patch|minor|major|X.Y.Z>` (`scripts/package-ios.sh`) bumps the newest
`ios-*` tag or takes the version given, which must be newer; the first release names one newer than every build App Store
Connect already has. App Store Connect takes no `-label`, so there are no custom iPhone builds.

The version is `CFBundleShortVersionString` and the build number is `CFBundleVersion`, `MAJOR × 1 000 000 + MINOR × 1 000 +
PATCH` as for the desktop app (`scripts/get-build-number.sh`), the same in the app and each of its extensions. A version has
exactly one build: an upload App Store Connect rejects needs the next patch version, not a second build number. The script
refuses a working tree with changes, rebuilds HisarKit, archives, checks both versions in the archive and exports
`mobile/build/ios-release/X.Y.Z/Hisar.ipa`. Upload it with Transporter (or open the archive in Xcode's Organizer → Distribute
App), then push the tag the script prints. An archive made from Xcode's Product → Archive fails on purpose: the Hisar target
refuses an archive without the script's `HISAR_RELEASE_VERSIONED=YES`, so no build reaches App Store Connect with a number
typed by hand. The nightly workflow uses `scripts/package-ios.sh nightly <YYYYMMDD>` to export a separately signed Ad Hoc IPA
with the current iOS release version and that day's build number; it does not create an `ios-*` tag or upload to App Store
Connect.

A failed run continues with Re-run failed jobs; a new run refuses the tag it already pushed. Actions → Publish → Run workflow
publishes an existing prerelease by hand, through the same approval and attestation verification. Old prereleases without
evidence cannot use this path. Actions → Release server image (or Release docs image) → Run workflow on a branch first runs
mandatory exact-SHA CI, then pushes only `ghcr.io/tosunlab/hisar-server:sha-<commit>` (or `hisar-docs:sha-<commit>`), with
an image attestation, for testing.

### The browser extension release

A release is a run of Actions → Release with the app `extension` ([CI and releases](./ci-and-releases.md) has the steps). The workflow "Release extension" writes the version of the tag `extension-<version>` into `public/manifest.json` and `package.json` for the build, so the committed version is not bumped by hand; it builds `hisar-extension-<version>.zip` and checks that its manifest still gives the fixed ID and has that version, and the release puts it on the GitHub prerelease `extension-<version>`; approving the run's Publish job marks it as the latest release. To update an unpacked install, unzip it, remove the old Hisar extension in `chrome://extensions` and load the new folder: the `key` in the manifest keeps the ID, so pairing with the Mac app is kept. A custom build (`extension-0.2.0-test`) has the manifest version `0.2.0`, because Chrome only accepts numeric versions.

The release also has `hisar-extension-firefox-<version>.xpi`, which addons.mozilla.org signed as an unlisted add-on: opening it in Firefox installs it. Installed copies update themselves from the `updates.json` that publishing the release writes. A custom build's Firefox package is unsigned, for `about:debugging` only.

## Verify release artifacts

Use a recent GitHub CLI with `gh attestation verify`. Choose the full commit SHA from an independently reviewed source
commit, not only a downloaded evidence document or a movable tag. Set `commit` to that SHA.
For a downloaded CLI archive, desktop file, extension zip, checksum file, or `release-evidence.json`, run:

```sh
gh attestation verify <file> --repo tosunlab/hisar \
  --signer-workflow tosunlab/hisar/.github/workflows/release.yml \
  --signer-digest "$commit" --source-digest "$commit" --deny-self-hosted-runners
```

Verify every file you use. For the server, verify `release-evidence.json` with the command above, read its `image.digest`,
then verify and run that digest, not a mutable image tag:

```sh
digest=$(jq -r .image.digest release-evidence.json)
gh attestation verify "oci://ghcr.io/tosunlab/hisar-server@$digest" --repo tosunlab/hisar \
  --signer-workflow tosunlab/hisar/.github/workflows/release-server.yml \
  --signer-digest "$commit" --source-digest "$commit" --deny-self-hosted-runners
```

For the docs site, do the same with `ghcr.io/tosunlab/hisar-docs` and `release-docs.yml`.
The image signer is the reusable server or docs workflow. File signers are the release assembly workflow.
Verification constrains repository, workflow identity, source commit, and signer commit. A missing or invalid attestation
is a failure, not permission to trust a checksum instead. These checks identify the authorized workflow and its claims.
They do not prove that source, dependencies, or a compromised authorized builder are benign.

## Update pinned build images

`deploy/Dockerfile`, `docs/Dockerfile` and the build and CI workflow container images use multiarchitecture SHA-256 manifest digests.
The BuildKit builder image is pinned too. No image layers are pulled by these checks.

1. Run `python3 scripts/check-build-images.py --resolve-tags` to print current upstream tag digests.
2. Review upstream changes and replace the selected digest in every reference to that image.
   Keep the Go tag synchronized with `go.work` using `bash scripts/check-go-toolchain.sh`.
3. Run `python3 scripts/check-build-images.py --registry` to verify pinned manifest bytes and support for both
   `linux/amd64` and `linux/arm64`. Run `python3 scripts/check-build-images.py` for the offline pin check.
4. Run `bash scripts/test-app-paths.sh` and the affected image or packaging CI jobs before release.

The update process does not claim reproducible builds. Hosted runner images, package repositories, and other tools
remain separate build inputs. `scripts/app-paths.sh` includes the release workflows and evidence scripts, so changes to
these inputs select the affected releases.

## Repository secrets and environments

Repository secrets: `SPARKLE_PRIVATE_KEY`, the Sparkle EdDSA private key file's content, which also signs the Linux packages (`gh secret set SPARKLE_PRIVATE_KEY --repo
tosunlab/hisar < <key file>`); `RELEASE_DEPLOY_KEY`, the private half of the deploy key "Release workflow tags" (write
access, a bypass actor of the ruleset "tags: only maintainers create"); and, for desktop releases, the team's Developer ID
Application identity and the App Store Connect API key that notarizes the app: `MACOS_SIGNING_CERTIFICATE` (the identity as a
base64 `.p12`: `base64 -i <identity.p12> | gh secret set MACOS_SIGNING_CERTIFICATE --repo tosunlab/hisar`),
`MACOS_SIGNING_CERTIFICATE_PASSWORD` (its export password), `MACOS_PROVISIONING_PROFILE` (the base64 macOS Developer ID
provisioning profile authorizing the app's keychain access group), `APPLE_NOTARY_KEY` (the base64 `.p8`), `APPLE_NOTARY_KEY_ID` and
`APPLE_NOTARY_ISSUER_ID`; for extension releases, an addons.mozilla.org API key that signs the Firefox add-on: `AMO_JWT_ISSUER`
and `AMO_JWT_SECRET` (the JWT issuer and secret from https://addons.mozilla.org/developers/addon/api/key/). Images go to the GitHub Container Registry with the
workflow's own `GITHUB_TOKEN`. The environments `publish-server`, `publish-cli`, `publish-desktop` and `publish-extension` have
the required reviewers and accept only `main`.

Once, before the first extension release, a maintainer creates the prerelease that holds the Firefox add-on's `updates.json`
(the tag ruleset lets only maintainers create its tag): `gh release create extension-firefox-updates --repo tosunlab/hisar
--prerelease --target main --title "Firefox add-on updates" --notes "The Hisar Firefox add-on updates from updates.json here;
publishing an extension release replaces it."`. Publishing an extension release fails until it exists.

Next: [Mac and Linux app internals](./internals/desktop-app.md).
