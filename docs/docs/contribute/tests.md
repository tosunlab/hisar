---
title: "Tests"
description: "How to run Hisar's Go, app, browser and end-to-end tests, and what each suite covers."
---

# Tests

How to run each test suite locally, and what the suites cover. CI runs the same targets.

## Go and the server

Database tests need a Postgres, and drop the `public` schema of the database they are given:

```sh
docker run -d --name hisar-pg -e POSTGRES_PASSWORD=hisar -e POSTGRES_DB=hisar -p 127.0.0.1:55432:5432 postgres:18
export HISAR_TEST_DATABASE_URL="postgres://postgres:hisar@127.0.0.1:55432/hisar?sslmode=disable"
make vet test            # every module; the server with -p 1 because its database tests share one schema
make vulncheck           # govulncheck on every module
make test-end-to-end     # the built server and CLI; needs HISAR_DATABASE_URL to an empty database
gofmt -l $(git ls-files '*.go')
```

- Tests create accounts with the minimum Argon2 parameters: `make test` passes the build tag `hisar_fast_test_kdf`, which no release build may carry (`scripts/check-fast-test-kdf.sh`).
- Integration tests are named `TestIntegration*` and need a running server; `scripts/test-end-to-end.sh` provides it and runs them by name.
- CI fails on any skipped test outside `TestIntegration*` and `TestRecordOpenSSHFixture`.
- After changing `hisar`'s usage text: `go test ./cli/cmd/hisar -run TestUsageGolden -update`, then `npm run cli-reference` in `docs/`.

## Mac and Linux app

```sh
make test                     # every desktop package but the Wails main package, and core/app
make test-desktop-frontend    # vue-tsc type-check and Vitest component tests
make test-end-to-end          # includes the desktop backend against a real server
```

The desktop root package needs cgo and the built frontend, so `make test` covers every other desktop package. `make test-desktop-frontend` needs Playwright's Chromium: run `npm ci` and `npx playwright install chromium` in `desktop/frontend` first.

`make test-agent-sign-in` (a Mac, not CI) and `make test-agent-sign-in-linux` (as root on Debian, as in CI) drive real browsers through website sign-in.

## Browser extension

```sh
npm ci
npm run typecheck
npm test                    # Vitest: detection, fill, frame rule, capture, popup save confirmation, inline menu, service worker, fake host
npm run build               # dist/ and dist-firefox/
npm run lint:firefox        # addons-linter on dist-firefox, as AMO checks it
npm run package             # hisar-extension-<version>.zip and hisar-extension-firefox-<version>.zip (not committed)
npx playwright install chromium
npm run test:end-to-end     # builds, then runs the Playwright tests with the fake host
```

`npm run test:end-to-end` starts Playwright's Chromium in headless mode. It uses a temporary profile, with the fake host registered in `<profile>/NativeMessagingHosts`, and a local test login page. The test loads the unpacked build, then:

- pairs with the code;
- fills a login (a cross-origin iframe stays empty);
- copies a password;
- updates a changed password and saves a new login through the extension-owned popup;
- checks that "Never for this site" works.

`end-to-end/inline-menu.spec.ts` covers the inline menu:

- the icon and the menu in the login field;
- choosing a login with the mouse and with the arrow keys;
- no icon in the cross-origin iframe;
- the not-paired, locked and not-running states;
- the suggested password on a sign-up page;
- the settings;
- the menu staying visible and usable above a transparent page and an ordinary overlay, and clicks refused through a top-layer overlay with `pointer-events: none`.

`end-to-end/survey.spec.ts` is not in `npm run test:end-to-end`: it opens real sites in the extension's browser, focuses every visible input and writes which ones got the icon, and which menu, to `HISAR_SURVEY_REPORT` (or `survey.txt` in the working directory). Run it with `npx playwright test survey.spec` after a detection change, and read the report by hand: a search box with the icon is a bug, a login field without one too.

`end-to-end/fill-reliability.spec.ts` covers login pages that used to fill nothing:

- a choice made as soon as the menu shows fills, or asks to choose again;
- a login form in a modal dialog, and a page inverted by a filter on its root element;
- fields the page renders again while the username is filled, a page that keeps its own copy of the value from key events, and a username read-only until focused;
- a form added after the page loaded;
- the first step of a sign-in without a form, beside a form that asks for an email address;
- the notice the page shows when a fill from the shortcut or the right-click menu does nothing.

`end-to-end/passkey.spec.ts` runs a relying party on `http://localhost` that verifies with `@simplewebauthn/server`; the fake host signs like the desktop (`tools/fake-passkey-authenticator.mjs`):

- registers a passkey into an existing login, signs in with it, and gets `InvalidStateError` for an excluded credential;
- conditional mediation (passkey autofill) from a `webauthn` field;
- "Use another device or browser" and an unpaired browser fall back to the browser (a CDP virtual authenticator);
- unlocking from the prompt, and closing it while locked.

`end-to-end/passkey-extensions.spec.ts` uses the same site and fake host:

- creates a passkey with `prf.eval` and signs in twice with the same salt (same output) and once with another (a different one);
- `signalUnknownCredential` with an `rpId` of another site rejects with `SecurityError`; with the site's `rpId` it removes the passkey (the login stays), and signing in no longer offers it;
- `getClientCapabilities()` answers without starting the native host, and reports Hisar's capabilities once it is connected.

`end-to-end/vault.spec.ts`, `unlock.spec.ts`, `card.spec.ts`, `identity.spec.ts` and `save.spec.ts` cover the popup's vault (search, a card's details, reveal and copy, favorites), unlocking with the master password, filling a card (lists included, never into the cross-origin payment frame, and no login offered for its security code), filling an identity with the address beside it, and saving a new login under a chosen title and vault, or creating one from the popup.

`end-to-end/address.spec.ts` uses a checkout page with an address form, a same-origin frame and a cross-origin frame:

- the inline menu on an address field lists the address and fills the form, with the street split into its lines and the country list chosen;
- the popup's Addresses tab fills the focused same-origin frame, and the cross-origin frame stays empty;
- with an app that does not announce addresses, neither the tab nor the icon appears.

To watch it run, use `HISAR_HEADED=1 npm run test:end-to-end`.

`npm run test:end-to-end-firefox` builds, then runs `end-to-end-firefox/` in Firefox. Playwright's Firefox cannot load an extension, so the tests drive a pinned Firefox (`tools/install-test-firefox.mjs` downloads it and geckodriver into `.test-browsers` on the first run) through geckodriver, and reach the inline menu and passkey prompt inside their closed shadow roots through WebDriver BiDi, which also clicks them with a real pointer. Firefox ignores `HOME` for its host manifests on the Mac, so the harness points Firefox's manifest directory at the test's fake host from Firefox's privileged context. The tests:

- pair as Firefox, fill from the popup (the cross-origin frame stays empty), and save a changed password;
- fill a login from the inline menu and copy its one-time code without an offscreen document;
- fill a card, leaving the payment form in another site's frame empty;
- ask for website access once it is taken away;
- show no icon in a login frame that another site frames, which needs the frame rule's fallback on Firefox 140;
- register a passkey and sign in with it, verified by the relying party.

They run on the extended support release by default; `HISAR_TEST_FIREFOX=esr_140.17.0esr` runs them on Firefox 140, the oldest the add-on supports, which has no `location.ancestorOrigins`. CI runs both.

`HISAR_SCREENSHOT_DIRECTORY=/tmp/shots npm run screenshots` saves the popup states, credential confirmations, and inline menu states as PNGs. Add `HISAR_CHROME_PATH="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` to use installed Chrome. The screenshot script loads the build through `Extensions.loadUnpacked`, because branded Chrome ignores `--load-extension`.

### Fake native host

`tools/fake-native-host.mjs` implements the protocol with data from a JSON state file. Edit the file while the host runs to change its state:

- `state`: `unlocked`, `locked` or `signed-out`;
- `isOffline`, `isDesktopUnavailable`;
- `pairingCode`: a fixed code, or `null` for a random one written to `pendingPairing`;
- `allLogin`: the stored logins.

After an `unlock` request, `locked` changes to `unlocked` after `unlockDelayMilliseconds`, as if the user had unlocked Hisar. URL matching follows [The browser extension](../security/browser-extension.md), but approximates the registrable domain as the last two host labels.

Register it for a separate Chrome profile:

```sh
npm run register-fake-host -- --user-data-dir /tmp/hisar-chrome-profile
open -na "Google Chrome" --args --user-data-dir=/tmp/hisar-chrome-profile
```

Then load `dist` unpacked in that profile. The host's log goes to Chrome's stderr. The state file and the launcher live in `extension/.fake-host/`, or wherever `--state` and `--host-dir` point.

For Firefox, `npm run register-fake-host -- --browser firefox --replace-hisar-registration` writes the manifest Firefox reads, which has no per-profile folder, so it always replaces the Hisar app's registration there.

**Warning:** registering the fake host in your normal browser profile (with no `--user-data-dir`) overwrites the `com.tryhisar.hisar.json` that the Hisar app installed. The script refuses unless you also pass `--replace-hisar-registration`. Hisar writes its own manifest back the next time it starts.

## iPhone

`IOS_SIMULATOR_ID=<udid>` picks the simulator; by default a numbered iPhone of the newest runtime is used
(`scripts/find-simulator.sh`), never the iPhone Duo while another iPhone exists, so the tests run in the compact layout. The UI test script starts `hisar-server` on port 18082, creates invites, and passes them
to the tests as `TEST_RUNNER_HISAR_UI_TEST_*` variables. The test classes run one after another; `IOS_UI_TEST_WORKERS=2`
runs them on two clones of the simulator at once, which is quicker on a Mac with cores to spare but a loss on the CI runners.
Set `HISAR_UI_TEST_SCREENSHOT_DIRECTORY` to save a PNG of each screen.

The sign-up tests save each Emergency Kit under a unique name because the simulator's Files folder survives between tests.
The helper waits for the Files picker to become tappable and for saving to finish, then waits for Hisar's share button
to become tappable again. A missing system activity cell requires searching the remote share sheet's entire
accessibility tree and can exhaust a wait after the sheet has already closed. The confirmation must still become enabled.
Formatted fields wait for each character's update before typing the next one.
Back navigation first selects the frontmost navigation bar, then its back button. A global `BackButton` query can
select a covered stack's button instead of the visible sheet's back button.
Scrolling to a row continues until the row ends above the floating tab bar. A row partly under the bar counts as
hittable, but taps there go to the bar. Switching between Sign in and Create account taps the mode until it is selected.

After editing `project.yml` (adding files is enough, sources are folders), run `make generate-ios-project` and commit
the project; CI fails if the committed project differs.

What the UI tests cover: only the journeys a user depends on end to end, plus the device-only security checks; the
logic behind each screen is in the unit tests. `HisarUITests` creates an account from an invite, saves the Emergency
Kit, adds a login with a one-time code (its password hidden until revealed, copied without revealing, revealed without
copying; its setup key hidden in the editor until revealed) and a card (number and security code hidden until revealed),
locks and unlocks with the master password (a revealed password conceals again when Hisar leaves the foreground and
when an unlock fails), signs out and signs in again with the Secret Key, and checks the privacy
cover. `FaceIDUITests` turns on Face ID and unlocks with it (the test enrolls a face in the simulator and posts its
"matching face" notification). `SharingUITests` shares a new vault, manages its members and invites someone from
Settings → People. `AccountLifecycleUITests` changes the master password, replaces the Secret Key and deletes the
account. `PasskeyUITests` registers a passkey into a login and signs in with it, checks the attestation and the ES256
signature with CryptoKit, then sees and deletes it in the item. `OrganizationUITests` creates an organization and gives
its team a vault. `PhoneApprovalUITests` approves a Mac's SSH request with Face ID.
`OnboardingUITests` covers a postponed kit that needs only the unlock password, the reminder at the default and the
largest accessibility text size (every toolbar and tab control stays tappable and the reminder scrolls with Vaults),
invitation-first Create account on an invite-only server, and Create account without an invitation on a server with open
registration. Its accounts come from the `ONBOARDING_POSTPONED` and `EMERGENCY_KIT_BANNER` invites that
`scripts/ui-test-partner.sh` creates, and from the open-registration server it starts beside the test server.

The icon picker keeps the last completed icon while a photo is preparing. **Done** stays disabled until it finishes.
**Cancel preparation**, selecting another icon, or dismissing the sheet cancels the pending photo.
An older photo or its error cannot replace a newer choice.

`FaceIDUITests` first launches `com.apple.LocalAuthenticationUIService`, waits for it to reach the foreground, and returns Home. A cold service can start after `coreauthd`'s five-second UI activation deadline on a CI runner. Warming it before the real account flow avoids that startup condition without retrying a failed authentication or changing the app.

`FaceIDUITests` posts matching-face notifications every 500 ms on a background timer, starting before the action that requests authentication. Slow XCTest permission and accessibility queries must not delay the simulated face. The timer stops when that step finishes, and authentication errors still fail the test.

UI tests wait for the Files picker's **Save** button to become tappable before renaming an Emergency Kit.
They wait for the filename field to disappear after saving, before continuing in Hisar.
Formatted input, concealed card numbers included, and live search are entered one character at a time, with each field update observed before the next character. A concealed field is checked by its count of dots.

`FaceIDUITests` checks that cancelling authentication leaves Hisar locked, focuses the master password field, and shows no error banner.

Notification removal runs off the main thread because the system call can wait for the notification service during a scene transition.
Returning from another app keeps the interface responsive while Hisar clears its approval reminder and refreshes setup status.

`SharingUITests` scrolls the invitation's Send again action into view before revealing its swipe actions. After a confirmation closes, a partially visible invitation label can still count as hittable while its midpoint is over the home indicator.

The sharing sheet updates its presenting UIKit controller's busy-dismissal policy directly. Updating SwiftUI's
`interactiveDismissDisabled` preference can recreate the sheet on iOS 27 and discard its form state after an
invitation succeeds. The UI test checks that the success message and chosen role survive the response.
Removing a member returns to the members through the sheet's own navigation path. Once a reload drops that member,
the member page's dismiss action can belong to a replaced view and close the whole sheet.

**Approving the Mac's requests.** The approval sheet (a Mac's SSH or command-line request, an app such as Raycast
asking to use Hisar until it locks, or that app creating one share link, approved with Face ID or the master password,
or denied) is driven through a debug-only preview with a made-up request: launch with `-HisarApprovalPreview ssh` (or
`cli`, `forwarded`, `signing`, `launcher`, `launcher-share`). Add `-HisarApprovalPreviewTouchID` for Touch ID button
copy and its symbol, or `-HisarApprovalPreviewPassword` for the master password fallback.
`-HisarApprovalBannerPreview` shows the tabs with the waiting requests as a card on Vaults and in the Approvals tab;
followed by a kind (`-HisarApprovalBannerPreview launcher-share`), it shows only that request. The simulator cannot run the Mac side; `TestIntegrationPhoneApproval` in `mobile/hisarkit` runs the
whole flow between a desktop backend and a HisarKit backend in `make test-end-to-end`.

**Waiting approvals on the Lock Screen.** Each waiting request is also a Live Activity on the Lock Screen and in the
Dynamic Island (the `HisarWidgets` extension; [Approving on the phone](../security/phone-approvals.md)): its countdown, and the approval card's
sentences only while Show Previews for Hisar is Always. **Deny** there denies at once while Hisar is unlocked, or opens
Hisar and denies after the unlock; **Approve…** opens the request's sheet, where Face ID approves it. Settings → Mac
approvals → **Show waiting approvals on the Lock Screen** turns it off. XCUITest cannot drive a Live Activity, so
`ApprovalActivityTests` covers it as unit tests; launch a debug build with `-HisarLiveActivityPreview ssh` (or
`service-account`, `generic`) to start a made-up activity and see its views in the app.

The waiting-request card has a remember switch when the Mac allows remembering. Approve sends the switch's value.
The card shows the app's warning, such as an unsigned app's or a share link's, in full between the request and the
switch, so approving from the card never skips it. The sheet puts the request summary first, shows app warnings
separately from details, and names the iPhone's biometric check on its Approve button.

**AutoFill in the simulator.** A simulator build without a development team ("Sign to Run Locally") is registered
(`pluginkit` lists the extension), but iOS 26.4 does not list it in Settings → General → AutoFill & Passwords, and
`ASSettingsHelper.requestToTurnOnCredentialProviderExtension()` fails without showing its prompt. Turning it on with
`pluginkit -e use` is not enough either: `ASCredentialIdentityStore` still reports it as off. So the UI test drives the
extension's screens and model through a debug-only preview in the app: launch with
`-HisarAutoFillPreview https://example.com/login` (passwords), `-HisarAutoFillOneTimeCodePreview <site>`,
`-HisarAutoFillPasskeyPreview example.com` (passkey sign-in) or `-HisarAutoFillPasskeyRegistrationPreview example.com`
(save passkey, with `-HisarAutoFillPasskeyUserName`, `-HisarAutoFillPasskeyUserHandle` and
`-HisarAutoFillPasskeyClientDataHash`, base64url). `-HisarAutoFillPasskeyUserVerification` accepts `required`,
`preferred` or `discouraged`, with `preferred` as the default. The simulator smoke uses `discouraged` and verifies UV=0.
The preview shows the credential ID, attestation object, authenticator data, signature and user handle for verification.
The full flow (enable Hisar in Settings or with the "Turn on Hisar
AutoFill" button in the app's Settings, open a login page in Safari, tap the password field) should work once a team
is set in `Configuration/Local.xcconfig`. That has not been verified yet, and neither has the system passkey flow
(Safari offering Hisar for a passkey sign-in or "Save passkey"): both need the paid team.

When saving a passkey, a failed destination load stops the spinner and offers **Try again** for the same request. If Hisar locked or signed out, the extension shows its authentication screen instead.

Manual run: open `Hisar.xcodeproj`, choose the **Hisar** scheme and an iPhone simulator, and Run. The simulator
reaches a server on your Mac at `http://127.0.0.1:<port>`; plain `http` is allowed for local addresses only
(`NSAllowsLocalNetworking`).

## Admin dashboard, docs, Raycast and omp

```sh
make test-admin              # the dashboard's typecheck and unit tests
make test-admin-end-to-end   # the dashboard in Chromium; needs HISAR_DATABASE_URL and Playwright's Chromium
make test-docs               # the docs' typecheck, CLI reference check and build, with broken-link checks
make test-raycast
make test-omp
```

Next: [CI and releases](./ci-and-releases.md).
