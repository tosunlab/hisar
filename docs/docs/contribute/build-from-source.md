---
title: "Build from source"
description: "Build hisar-server, hisar, the Mac and Linux app, the browser extension, the iPhone app and the docs from the repository."
---

# Build from source

Build each part of Hisar from a clone of [the repository](https://github.com/tosunlab/hisar), to run your own copy or to work on it.

[CLAUDE.md](https://github.com/tosunlab/hisar/blob/main/CLAUDE.md) maps every module and package, and [CONTRIBUTING.md](https://github.com/tosunlab/hisar/blob/main/CONTRIBUTING.md) says what a pull request needs.

## Prerequisites

- **Go:** the exact toolchain `go.work` names. The Makefile selects it through `scripts/go-toolchain.sh` even when another Go is installed; the first use downloads it.
- **Node 24**, for the admin dashboard, the desktop frontend, the extension, Raycast and the docs.
- **Docker**, for the server image and Postgres in tests.
- **Xcode** with its command line tools, for the Mac and iPhone apps.

## Server and command-line tool

```sh
make build               # bin/hisar-server with the admin dashboard (needs Node 24), and bin/hisar
make build-cli-all       # hisar for every OS and architecture
docker compose -f deploy/compose.yaml -f deploy/compose.build.yaml up -d --build   # the server image, from source
```

## Mac and Linux app {#mac-and-linux}

### Build and run on macOS

Requires Go 1.26+, Node 24 and Xcode command line tools.

```sh
make install-wails          # installs the pinned wails3 CLI into ~/go/bin
make package-desktop        # builds desktop/bin/Hisar.app (ad-hoc signed)
open desktop/bin/Hisar.app
```

For development with hot reload: `cd desktop && wails3 dev`.

Touch ID wrapping keys use the macOS data-protection keychain. Ad-hoc builds can use password unlock but cannot set up
OS-protected Touch ID. For a team-signed local build, set `HISAR_SIGNING_IDENTITY` and
`HISAR_MACOS_PROVISIONING_PROFILE` to a matching macOS Developer ID profile. The profile must authorize team
`589NVZWDWZ`, the app's bundle identifier, and keychain group `589NVZWDWZ.<bundle identifier>`. An iOS profile does not work.
The signing script checks the profile, embeds it, and emits the authorized entitlements. Password unlock migrates an old
wrapper only after a protected readback succeeds. A missing profile leaves password unlock available and shows the setup
error instead of claiming that Touch ID protection is active. Enrollment changes require password fallback and fresh setup.

For the printable kit QR smoke on macOS, run `HISAR_TEST_KIT_PDF=/tmp/hisar-kit.pdf go test ./core/emergencykit -run
TestGenerateProducesSinglePagePDF -count=1` from the repository root, then
`swift scripts/test-emergency-kit-qr.swift /tmp/hisar-kit.pdf`. This renders the actual PDF and decodes its QR with Vision.
It does not verify external camera applications or signed Touch ID behavior.

#### DMG and releases

`make package-desktop-dmg VERSION=0.1.0` builds a universal (Apple silicon and Intel) `Hisar.app` with Sparkle embedded,
sets its version, and writes `desktop/bin/Hisar-0.1.0.dmg` with the usual drag-to-Applications window
(`build/darwin/dmg-settings.py`, background rendered from `build/darwin/dmg-background.html`). It needs
`pip install dmgbuild==1.6.5`. Versions are `MAJOR.MINOR.PATCH` (each part up to 999); `CFBundleVersion` is the build number
`MAJOR × 1 000 000 + MINOR × 1 000 + PATCH` (`scripts/get-build-number.sh`), so Sparkle sees every release as newer.

`make package-desktop-update VERSION=0.1.0 SPARKLE_PRIVATE_KEY=<key file> [RELEASE_NOTES=<markdown file>]` also writes the
Sparkle update: `Hisar-0.1.0.zip`, signed with the EdDSA private key, and `update.json` (signature, length, minimum macOS,
release notes). The script refuses a key that does not belong to `SUPublicEDKey` in `build/darwin/Info.plist`.

A release is a run of Actions → Release with the app `desktop` ([CI and releases](./ci-and-releases.md) has the
steps). It tags `desktop-<version>` with the changes as the message, which becomes the release notes Sparkle shows, and
builds on a GitHub-hosted macOS runner and Linux runners. The GitHub prerelease `desktop-<version>` then has
`Hisar-<version>.dmg`, `Hisar-<version>.zip`, `update-unpublished.json` and the Linux packages, a download for the team.
Nobody gets it as an automatic update until the run's Publish job is approved, which renames the file to `update.json` and
marks the release as the latest. A custom build such as `desktop-1.0.0-alpha-test` has no zip or update and can't be
published. The build needs the repository secrets `SPARKLE_PRIVATE_KEY`; `MACOS_SIGNING_CERTIFICATE` (the team's
Developer ID Application `.p12`, base64), `MACOS_SIGNING_CERTIFICATE_PASSWORD`, and `MACOS_PROVISIONING_PROFILE` (a matching
macOS Developer ID provisioning profile, base64); and the App Store Connect API key that
notarizes the app and the DMG: `APPLE_NOTARY_KEY` (the `.p8`, base64), `APPLE_NOTARY_KEY_ID` and `APPLE_NOTARY_ISSUER_ID`.

#### Automatic updates

Design: [Automatic updates (macOS)](../security/desktop-app.md#automatic-updates) Sparkle (version and SHA-256 pinned in `scripts/download-sparkle.sh`, downloaded into
`build/sparkle/` by packaged builds) checks `<server>/api/v1/desktop/updates/appcast.xml` on the server you are signed in
to, with your session, once a day, and downloads the update from the same server, which relays the published releases from
GitHub ([Self-hosting](../self-host/install.md)); if the server has updates off, checks report that updates are not configured. Settings → General → Updates shows the
version, **Check for updates**, and **Automatically check for updates**. `wails3 dev` builds have no Sparkle and say so.

The EdDSA private key lives outside the repository (kept by the maintainer and in the `SPARKLE_PRIVATE_KEY` repository secret);
losing it means existing installs can no longer verify updates, so keep a backup. It also signs each Linux package
(`<package>.sig`): Linux Hisar from an AppImage, `.deb`, `.rpm` or Flatpak installs an update only when that signature verifies
([Automatic updates (macOS)](../security/desktop-app.md#automatic-updates), "Updates (Linux)"). An AppImage replaces itself and relaunches; a `.deb`, `.rpm` or Flatpak bundle opens in the
software installer. Preview: `&settings=1&settingsSection=general`, `&updates=development` (build without Sparkle),
`&updates=signed-out`, `&updates=notify` and `&updates=available` (a Linux copy that leaves the download to the user), and
`&updates=appimage` or `&updates=deb` (one that installs it).

### Linux packages

```sh
make package-desktop-linux VERSION=0.1.0     # the .deb, .rpm and AppImage, on Linux
make package-desktop-flatpak VERSION=0.1.0   # the Flatpak
scripts/test-desktop-linux-package.sh        # installs one and checks that the app starts
```

## Browser extension

```sh
cd extension
npm ci
npm run build               # dist/ for Chromium browsers and dist-firefox/ for Firefox
```

1. `npm run build`
2. Open `chrome://extensions`, turn on Developer mode, click **Load unpacked** and choose `extension/dist`.
3. Check that the ID is `mmipiffoogblblocokimpemdopmdjghf`.

With Hisar.app installed and launched once, the extension talks to the real app: Hisar registers its native host in every installed Chromium browser and Firefox at launch. Firefox needs a desktop app newer than 0.1.15: older ones write no Firefox host manifest, and their host refuses Firefox, so the extension never reaches the app.

In Firefox, open `about:debugging#/runtime/this-firefox`, click **Load Temporary Add-on…** and choose `extension/dist-firefox/manifest.json`. A temporary add-on keeps the ID `extension@tryhisar.com`, so the native host accepts it, and Firefox removes it when it quits.

## iPhone {#iphone}

Hisar for iPhone isn't in the App Store yet, so this is how to install it on your own phone.

Requirements: Xcode 27.1 with an iOS simulator runtime, Go, and for regenerating the project XcodeGen 2.46.0
(`brew install xcodegen`).

```sh
make build-ios-framework    # gomobile → mobile/build/HisarKit.xcframework (not committed)
make build-ios              # the app with the extension and the tests, and the free personal team variant, for the simulator
make test-ios               # unit tests in a simulator (IOS_TESTS_PREBUILT=1 skips building what build-ios built)
make build                  # hisar-server, for the UI tests
HISAR_DATABASE_URL=postgres://…/hisar_ios_empty make test-ios-ui   # UI tests against a fresh server
```

### Running on your own iPhone with a free Apple ID

A free Apple ID gives a "personal team": apps run for 7 days and then have to be installed again from Xcode. A
personal team is not expected to get app groups or the AutoFill Credential Provider capability (not verified yet), so the
**Hisar Personal Team** scheme builds the app
without the extension, without an app group and without a shared keychain group. It keeps its data in its own
Application Support folder and uses its own bundle identifier (`com.tryhisar.hisar.personal`). Using a separate
identifier means the free team never registers `com.tryhisar.hisar`, which the paid team needs later.

1. Build the framework once: `make build-ios-framework`.
2. Open `mobile/ios/Hisar.xcodeproj` in Xcode.
3. Xcode → Settings → Accounts → **+** → Apple Account, and sign in with your Apple ID.
4. Select the **HisarPersonal** target → Signing & Capabilities → Team: *Your Name (Personal Team)*. To keep this
   out of git, put `DEVELOPMENT_TEAM = <your team ID>` in `mobile/ios/Configuration/Local.xcconfig` instead (the file
   is ignored; the team ID is in the build log or in Keychain Access under "Apple Development: …"). If Xcode says
   the bundle identifier is not available, change `HISAR_PERSONAL_BUNDLE_IDENTIFIER` in `Configuration/Signing.xcconfig`
   (for example to `com.yourname.hisar`).
5. Connect the iPhone with a cable and unlock it. On the iPhone, turn on Settings → Privacy & Security →
   **Developer Mode** and restart when asked (the option appears after the phone has been connected to Xcode once).
6. In Xcode choose the scheme **Hisar Personal Team** and your iPhone as the destination, then Run (⌘R).
7. The first launch fails with "Untrusted Developer". On the iPhone open Settings → General → **VPN & Device
   Management**, tap your Apple ID under "Developer App", then **Trust**. Run again.
8. Sign in with your server, email, Secret Key and master password (or scan the Emergency Kit QR code). The server
   must be reachable from the phone over `https`; `http` only works for local addresses.
9. After 7 days the app no longer opens: connect the phone and Run again. Your data stays.

Face ID should work with a personal team, because the biometric key is a normal Keychain item with an access
control and needs no entitlement. It is tested in the simulator, not yet on a device.

### The paid team (589NVZWDWZ)

The team is an individual Apple Developer account, so other members cannot get its certificates through Xcode's
automatic signing. The **Hisar** app and its AutoFill extension therefore sign manually (`TeamSigning` in
`project.yml`); the personal team build keeps automatic signing. Simulator builds sign to run locally and need none of
this.

1. The team ID is in `Configuration/Signing.xcconfig` (`DEVELOPMENT_TEAM`).
2. The developer portal has the app `com.tryhisar.hisar`, the extensions `com.tryhisar.hisar.autofill`,
   `com.tryhisar.hisar.notification-service` and `com.tryhisar.hisar.widgets` (the Live Activity of waiting approvals;
   it needs no capability), the app group `group.com.tryhisar.hisar` and the AutoFill Credential Provider capability on
   both the app and the AutoFill extension (App Store Connect rejects an upload whose app lacks its extension's
   entitlement), and a profile per target and configuration, named after the target:

   | Target | Debug (a device from Xcode) | Release (archive) |
   |---|---|---|
   | Hisar | `Hisar Development` | `Hisar App Store` |
   | HisarAutoFill | `HisarAutoFill Development` | `HisarAutoFill App Store` |
   | HisarNotificationService | `HisarNotificationService Development` | `HisarNotificationService App Store` |
   | HisarWidgets | `HisarWidgets Development` | `HisarWidgets App Store` |

   `scripts/package-ios.sh` takes the App Store profile of every extension in the archive, so an export fails until
   `HisarWidgets App Store` exists. Simulator builds and tests need none of them.

3. To build for an iPhone, install the team's Apple Development certificate (with its private key) in your keychain and
   the two Development profiles (double-click them, or Xcode → Settings → Accounts → Download Manual Profiles). Your
   iPhone's UDID must be in the Development profiles. Archiving needs the Apple Distribution certificate and the App
   Store profiles.
4. Use the **Hisar** scheme on the iPhone. AutoFill then works on the device: Settings → General → AutoFill &
   Passwords → turn on Hisar, or the button in Hisar's Settings.
5. Data from the personal team build does not carry over (different bundle identifier and keychain). Sign in again
   and delete the old app.
6. The app has the Push Notifications capability (`aps-environment` in `Hisar.entitlements`): the App ID needs Push
   Notifications enabled, and both Hisar profiles must be generated again after that, or device builds and archives
   fail to sign. Debug builds register with APNs's development environment, release builds with production
   ([Push notifications](../security/server.md#push-notifications)). The personal team build has no push.
7. A Release build signs with the App Store profiles, so it reaches a device through TestFlight or the App Store, not
   by running it from Xcode. Archive it with `make package-ios VERSION=<patch|minor|major|X.Y.Z>`, which sets the version
   and build number; Xcode's Product → Archive refuses to ([Releasing](./ci-and-releases.md#the-iphone-app)).
8. The app has the Associated Domains capability for security key unlock (`webcredentials:tryhisar.com` in
   `Hisar.entitlements`, from `HISAR_SECURITY_KEY_DOMAIN` in `Configuration/Hisar.xcconfig`). Enable Associated Domains
   on the App ID `com.tryhisar.hisar` and generate both Hisar profiles again, or device builds and archives fail to sign.
   `https://tryhisar.com/.well-known/apple-app-site-association` must serve
   `{"webcredentials": {"apps": ["589NVZWDWZ.com.tryhisar.hisar"]}}` (JSON, no redirect), or iOS refuses the security key
   requests. iOS caches it through Apple's CDN; a development build can append `?mode=developer` to the entitlement and
   turn on Settings → Developer → Associated Domains Development to read it directly.

To use another bundle identifier prefix (for example a fork), change `HISAR_BUNDLE_IDENTIFIER_PREFIX` and
`DEVELOPMENT_TEAM` in `Configuration/Signing.xcconfig`, and create the profiles above in your team under the same
names. The extension, app group and keychain group are derived from the prefix.

## The docs site

```sh
cd docs
npm ci
npm start             # http://localhost:3000, reloads on save
npm run build         # the static site in build/
npm run cli-reference # after a change to hisar's usage text: regenerates the CLI reference page
```

From the repository root, `make test-docs` typechecks, checks the CLI reference and builds; `make build-docs` builds. [docs/README.md](https://github.com/tosunlab/hisar/blob/main/docs/README.md) has the layout and the image.

## Raycast and omp

```sh
make test-raycast     # the Raycast extension: typecheck, tests, lint and build; it never installs into Raycast
make test-omp         # the omp plugin: typecheck, tests and format check (needs Bun)
```

Next: [Tests](./tests.md).
