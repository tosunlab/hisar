---
sidebar_position: 5
sidebar_label: iPhone and Android
---

# Hisar Mobile

The iPhone and Android apps on top of the gomobile-bound `core`. See [Design](../design.md#93-mobile--gomobile--native-ui).

- `hisarkit/`: the Go backend, built into `build/HisarKit.xcframework` with `make build-ios-framework` and into
  `build/HisarKit.aar` with `make build-android-aar`.
- `ios/`: the iOS app and AutoFill extension; see [iOS app](./ios.md).
- `android/`: the Android app, below.
- `cmd/hisar-ui-test-mac`: plays the user's Mac in the Android phone approval UI test.

On iPhone and Android, item detail, the login editor and the password generator rate a nonempty password as Weak, Fair,
Good or Strong. The four-segment meter uses the shared Go estimator. It does not reveal a masked password, and its rating
does not prevent saving an item or using a generated password.

Validation and warning text uses opaque, contrast-safe colors in every palette.
Android destructive text uses the shared `dangerText` role, separate from decorative red icons.
iPhone blocking password messages use primary text with a red warning symbol.

Signing out another device ends its server session immediately. An offline device can still unlock its downloaded vaults until it next contacts the server, when Hisar removes the account from that device. Both the device list and device-detail confirmations explain this limit.

Device sign-out and Mac-approval changes keep failures next to the initiating control. A failed change leaves the device or saved approval state unchanged and allows another attempt. A sign-out notice appears only after the server accepts revocation.

## Account setup and your Emergency Kit

On a new device, **Welcome to Hisar** offers **Create account** or **I already have an account**. Create account checks
the chosen server before asking for credentials. Open servers do not show an invitation field. Invite-only servers
ask for an invitation first. An invitation link that includes an email fixes that address in the form.

**Save later** leaves an Emergency Kit reminder at the top of Vaults. It scrolls with the list and does not cover the
toolbar or tabs. **Not now** hides it until Hisar next locks. A master-password unlock also authorizes that account's
postponed kit until the next lock. After a biometric unlock, opening the kit asks for one biometric check instead.
If Hisar locks while the kit is open, unlock to return to the same kit screen.

The kit screen shows the Secret Key and its copy button without waiting for the Emergency Kit file. If preparing the file
fails, the Secret Key stays on screen and **Try again** prepares the file again.

On iPhone, copying the Secret Key or cancelling the share sheet does not confirm delivery. **I saved my Emergency Kit**
appears after a completed Save to Files, print or share. Keep a copy you can reach without the phone.

In Settings → Account → Secret Key and Emergency Kit, entering the master password shows the Secret Key and its sign-in
QR code together. Scan it with Hisar on the new device, then enter the master password there. The QR is cleared when
the screen closes or Hisar locks.

## If Hisar cannot start

The failure screen keeps the current error selectable. **Try again** retries startup with the same configuration and no
state or keychain reset. Only one attempt runs at a time, and the initialized backend is reused. **Copy details** copies
the displayed error for support. If the problem continues, email support@tryhisar.com.

On Android, do not clear Hisar's storage unless you have your Emergency Kit. Clearing storage removes the phone's saved
Secret Key and offline vault copy.

## Android

Kotlin and Jetpack Compose on top of `HisarKit.aar`, built with the Gradle wrapper in `android/`. Android 10 (API 29)
and later, on arm64-v8a and x86_64; 32-bit ARM is out because `github.com/bytemare/ksf`, which OPAQUE uses, does not
compile for 32-bit targets. The package is `com.tryhisar.hisar`, and `com.tryhisar.hisar.debug` for debug builds.

The floating Android tab bar keeps destination names on one line. At large text sizes it gives longer names more room
and reduces its outer spacing before limiting label scaling on narrow windows. Lists clear the bar's measured height.
Global search keeps the accessible name "Search all vaults", and vault search keeps "Search" followed by the vault name,
including while a query is entered. Both fields offer the keyboard's Search action.
Vault and organization invitations share **Invitations for you** on Vaults. Accepted vault invitations remain visible
as waiting for the owner's Hisar to finish sharing, without another Accept or Decline action.

```
android/model/     :model, plain JVM: the HisarKit types, VaultBackend, the app model (com.tryhisar.hisar.app),
                   AutoFill's parser and matcher, ThemePalettes.kt; FakeBackend in src/testFixtures
android/app/       :app: HisarApplication, MainActivity, HisarKitBackend, the platform adapters (Keystore, biometrics,
                   clipboard, certificates), the Compose screens in ui/<area>, the AutoFill service in autofill/
  src/test/        JVM tests of :app
  src/androidTest/ instrumented tests: the core journeys against a real hisar-server (scripts/test-android-ui.sh), and
                   the security checks only a device can make
  src/debug/       PreviewActivity, which shows AutoFill's screens to UI tests
```

Website, admin-console and download links accept internationalized host names. The JVM model checks such a host in
its IDNA ASCII form, but Open, Share, labels and Copy keep the stored address as written and leave the conversion to
the browser: `java.net.IDN` is IDNA2003, which would turn `faß.de` into the different domain `fass.de`. Emergency Kit
server validation and invite app links share this URI parsing, and invite links keep the original server origin when
they prefill Create account.

Full-screen setup, biometric onboarding, recovery and credential import hide the underlying screen from accessibility.
Their touch barrier consumes unused pointer events while preserving the tabs' navigation state.

On Android, **Save Emergency Kit** counts only after the system file creator writes the PDF successfully.
**Share Emergency Kit** counts a non-null target selection from that PDF's chooser, not opening the chooser.
**Print Emergency Kit** stays available, but Android's print callback cannot distinguish a saved PDF from a cancelled
preview, so printing does not confirm delivery. Hisar explains when it cannot tell and asks for a file save.
Back on the kit screen performs **Save later**, never confirmation. Back from its authorization gate returns to the
vault. Save later stays above the keyboard, and file actions clear field focus before opening a system sheet.

Vaults hides Favorites until an item is starred. Its Tags row shows the number of tags and opens a separate list with each tag's item count.

### Build and test

You need Go, JDK 21 (the Gradle daemon asks for it in `android/gradle/gradle-daemon-jvm.properties`), and the Android
command-line tools in `$ANDROID_HOME/cmdline-tools/latest`. `make install-android-sdk` installs the pinned SDK
platform, build tools, NDK and emulator images, and creates the emulators `hisar-api29`, `hisar-api34` and `hisar-api37`
for this machine's architecture. Running it again changes nothing.

```sh
export ANDROID_HOME=<the Android SDK>
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/30.0.16248370
make install-android-sdk
make build-android-aar     # gomobile → mobile/build/HisarKit.aar (not committed); the Gradle build needs it
make build-android         # the debug and release APKs, the instrumented test APK, lint
make test-android          # the JVM tests of :model and :app, IosTestParityTest among them
$ANDROID_HOME/emulator/emulator -avd hisar-api37 &
HISAR_DATABASE_URL=postgres://…/hisar_android_empty make test-android-ui   # instrumented tests against a fresh server
```

`make test-android-ui` runs on the one connected emulator or device, or on `ANDROID_SERIAL`. The script builds and
starts `hisar-server` on port 18084 (`ANDROID_UI_TEST_PORT`), the SMTP sink, the sharing partner and
`hisar-ui-test-mac`, creates one invite per account the tests need, and reaches the server from the emulator through
`adb reverse`. The test orchestrator clears the app's data before each test. `ANDROID_UI_TESTS` picks tests by class or
test name (`ANDROID_UI_TESTS=HisarKitBackendTests,testAccountItemLockAndSignInFlow`), and `ANDROID_UI_TESTS=smoke` runs the
short list that the API 29 and 34 emulators get. Set `HISAR_UI_TEST_SCREENSHOT_DIRECTORY` to save each test's screenshots.
Instrumented taps and swipes scroll rows clear of both the floating tab bar and **New**, which can cover a row that is
still inside the list's visible bounds.
On an emulator, the biometric tests enroll fingerprints through the emulator console, with the token in
`~/.emulator_console_auth_token`.

The script builds both APKs before running instrumentation. It uses `--no-daemon` and
`-Pkotlin.compiler.execution.strategy=in-process` for each Gradle invocation so the build's Gradle and Kotlin JVMs
exit before tests start. Keeping those JVMs alive alongside the emulator can exhaust the CI runner's host memory.

The instrumented tests keep only the journeys a user depends on end to end and the security checks only a device can
make; the logic behind each screen is in the JVM tests of `:model`. The journeys: an account with a login and a card,
lock, unlock and signing in again (`AccountItemFlowUITests`, which also checks what the keyboard and autofill are told
about secret fields, that the invite link stays out of the saved state, that a failed unlock conceals a revealed
password, and that a long secret's full-value view offers no selection Copy and copies it as sensitive), changing the master password and Secret Key
across a process restart and deleting the account (`ui.AccountLifecycleUITests`), biometric unlock
(`ui.BiometricUITests`), sharing a vault (`SharingUITests`), organizations (`OrganizationUITests`), passkeys through
Credential Manager (`passkey.PasskeyUITests`), filling a native app and a WebView (`autofill.AutofillServiceUITests`),
answering a real request from `hisar-ui-test-mac` (`PhoneApprovalUITests`), and saving the Emergency Kit and a plain
export, whose copies go when their screens close (`FileHandoffUITests`). The device checks: the app switcher and the
provider windows follow Allow screenshots (`PrivacyUITests`), the Secret Key under a Keystore key and the state out of
every backup (`platform.KeystoreSecretKeyStoreTests`), the biometric key that a new fingerprint invalidates
(`platform.BiometricKeystoreTests`), sensitive copies that Hisar clears and never reads another app's copy
(`platform.ClipboardAdapterTests`), and HisarKit on the device with exactly the device's trusted certificates
(`backend.HisarKitBackendTests`).

`IosTestParityTest` fails when an iPhone test has no Android test of the same name, a rename or a reason. Port an iPhone
test under its Swift name and delete its line from
`android/model/src/test/resources/ios-test-parity-expected-missing.txt`, which lists the tests not ported yet.
Instrumented test method names start with `test`, so the runner can match every discovered test's logcat file to its XML result.

CI's `android-build` job (`.github/workflows/ci.yml`) builds and lints the app and runs its JVM tests.
The `android` job runs the instrumented tests in three parts on x86_64 API 36 emulators with Postgres.
These headless emulators use SwiftShader OpenGL ES with Vulkan disabled. The test script builds both APKs in a
separate Gradle invocation before running the tests. Every invocation uses `--no-daemon` and in-process Kotlin
compilation, so idle build JVMs do not retain their compiler heaps while the emulator's host memory grows with
each instrumented test. Host memory exhaustion can leave QEMU unresponsive with graphics-context errors.

### Push notifications

The Android app gets its notifications through UnifiedPush, with no Firebase or Google service
([Design](../design.md) §9.12). Install a UnifiedPush distributor on the phone or emulator, such as ntfy from F-Droid,
then turn notifications on in Settings → Notifications; Hisar registers with the distributor and gives its endpoint to
the server, which sends to it directly. Without a distributor, that screen links to UnifiedPush's list of them.
`scripts/check-android-no-firebase.sh`, which CI runs, fails if the release build depends on Firebase.

### Running the app

Install `android/app/build/outputs/apk/debug/app-debug.apk` with `adb install -r`. To reach a server on your computer,
run `adb reverse tcp:<port> tcp:<port>` and sign in to `http://127.0.0.1:<port>`. Debug builds accept `http://` servers;
release builds sign in only over `https://`. The release APK is unsigned.

If **Install the latest Hisar** cannot open a browser, the update screen shows the download URL and **Copy link**.
**Check again** remains available to ask the server whether the installed version is accepted.

To fill logins, turn on Hisar in Settings → AutoFill → **Turn on Hisar AutoFill**. Chrome fills with Google until you
choose **Autofill using another service** in Chrome's autofill settings and restart Chrome; the same screen opens them.

Focus a one-time-code field to fill only its current code, even on a form that also has a username and password.
Focus the username or password to fill the login without changing the code field.

On Android 14 and later, Credential Manager's password sheet also offers **Search Hisar** for logins that do not match
the requesting app or site. For an unlinked app, choose **Only this time** or **Always use for this app** before filling.
When the sheet has no matching credentials, Hisar returns your search choice to the sheet for you to confirm.

Matching logins appear when the lookup finishes, alongside the result count. A failed People refresh keeps the last
loaded invitations and its error, even if a background vault refresh succeeds.

Copy and action notices use Material snackbars above the tab bar. Favorite changes offer **Undo** until the
snackbar is dismissed. TalkBack announces each notice. Swipe it away or use its dismiss button to close it without undoing the action.
If a snackbar covers another field or row, dismiss it before tapping that row. Notices stay clear of pinned primary actions.

The Android icon picker announces **Automatic** and presets as mutually exclusive icon sources.
Colors form a separate selection group. **Choose photo** is an action, not a selectable preset.
Settings choices for appearance, auto-lock, export format and import destinations expose each whole row as one
radio option. TalkBack reports which option is selected within its choice group.
Busy primary and secondary actions keep their action name for TalkBack, announce the operation in progress, and
cannot be activated again until it finishes.
TalkBack's Headings reading control navigates screen titles and named form sections, without including field labels
or explanatory footnotes.
The item detail's **Copy secret reference** footer says "For hisar run and hisar read on your Mac."
Touch and hold a field for that field's **Copy secret reference** action.

Touch and hold an Android app linked to a login, then choose **Copy certificate** to copy its full signing-certificate
SHA-256. The copy uses uppercase hex bytes separated by colons, as `apksigner` and Digital Asset Links show it.

### Account passwords and exports

Change your master password or replace your Secret Key in Settings → Account on either phone.
Security contains device protection, including biometric unlock and auto-lock.

The new master password and encrypted-export passphrase forms count extended grapheme clusters for their
ten-character minimum, like the iPhone app. Combining marks, flags and joined emoji each stay with their character.
This validation does not normalize the password or change the shared Go checks.

On the iPhone, **Import from a file…** in Settings → Account reads a Hisar export or another password manager's export:
1Password (.1pux or CSV), Bitwarden (JSON, password-protected JSON or CSV), LastPass CSV, a KeePass or KeePassXC
database (.kdbx) or KeePassXC CSV, Proton Pass (.zip or .json, without PGP encryption), Dashlane (.zip of CSVs) and a
browser's CSV. Hisar detects the format. A KeePass database asks for its password, and **Choose key file…** adds its key
file; a password-protected Bitwarden export asks for the password it was exported with. Android imports Hisar exports
only, with **Import a Hisar export…**.

A Hisar export restores each source vault to its original writable vault when available, or to Personal.
Review each destination and its current members before importing.
Each source group has one destination selector. Open it to choose a writable vault; its current members remain visible
in the source group's access card.
The import's origin and access explanations use the same card insets as the destination controls.

Credential Exchange imports keep **Stop import** and system Back available while batches are saving.
Items already saved stay, and the current batch may finish, but no later batch starts.
A stopped-import report keeps the known saved count and entries to review. If you leave while the batch settles,
the result notice's **View report** action reopens it. An uncertain batch outcome is not reported as an exact saved total.

On Android, Settings rows put a long value below the setting name when both do not fit beside each other.
They keep the system text size and grow to show both strings.

### Password generator

The item editor's generator sheet scrolls its options within the available height, including in landscape.
Close and Use stay above the scrolling content. The Settings generator remains a separate scrolling screen.
Both use one labelled length slider, with its current value at the end, for whole-number lengths from 8 through 64.
TalkBack and keyboard users can adjust the same slider.
A **Password | Passphrase** segmented control above the generated value switches to a passphrase: a Words slider from
3 through 20 (5 by default), a Separator menu, **Capitalize** and **Number**, and the passphrase's entropy in bits under
the strength meter ([Design §3.1](../design.md#31-generated-passwords-and-passphrases)).
