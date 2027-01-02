---
sidebar_label: "iOS app"
---

# iPhone app internals

How the SwiftUI app and its extensions sit on HisarKit, and the behaviors of its screens, for people working on it.

SwiftUI app and AutoFill Credential Provider extension on top of `HisarKit.xcframework`, the Go backend from
`mobile/hisarkit` (see [The iPhone app](../../security/iphone-app.md)). Deployment target iOS 26.

```
project.yml              XcodeGen spec; Hisar.xcodeproj is generated from it and committed
Configuration/           Signing.xcconfig (team and bundle identifiers), Hisar.xcconfig, entitlements
App/                     the app: AppModel (state, calls Go off the main thread) and the SwiftUI screens
AutoFill/                CredentialProviderViewController, the extension's entry point
Shared/                  compiled into both: Go wrapper (VaultBackend, HisarKitBackend), Keychain, Face ID,
                         pasteboard, AutoFill model and screens, theme
Tests/Unit/              XCTest with a fake backend, plus Keychain, pasteboard and Go adapter tests
Tests/UI/                XCUITests against a real hisar-server (scripts/test-ios-ui.sh)
```

Item icons ([Items](../../security/items.md#items)): the editor's icon opens `IconPickerView` (Automatic, presets, colors, Choose photo); `ItemIcon`
draws the chosen icon, else a login's website icon, which `AppModel.loadWebsiteIcon` loads once per domain through HisarKit.
Presets map to SF Symbols in `ChosenIcon.symbolByPreset`; `mobile/hisarkit/iconpresets_test.go` keeps the list on core's.
At accessibility text sizes, item-detail headers stack a capped decorative icon above the full-width title.
The icon picker's preset grid adapts its column count to the scaled tiles instead of fixing six columns.
Color swatches, the editor's **Change icon**, and removed-vault dismiss buttons each have at least a 44-point target.
Dismiss buttons name their vault so VoiceOver distinguishes notices. Each notice keeps its dismiss action separate from
the message. The empty Approvals screen likewise keeps its setup link separate from its explanation.
The Mac approvals page shows both the iPhone's approval explanation and the Mac settings needed to turn requests on.

An empty writable vault says "Tap + to add your first item." Its **+** menu offers every item type.
An empty Reader vault instead says "Items appear here once an editor adds them." It has no **+** menu.
At accessibility text sizes, browsing rows wrap the full title and username, put the vault name on its own line,
and cap the decorative tile at 44 points. Ordinary text sizes keep the compact row.

New items have a **Vault** picker that lists writable vaults and starts with the vault the editor opened from.
Saving stores the item in the chosen vault. Canceling or swiping down with unsaved edits asks whether to discard them.
Text and secret fields retain visible labels above their values, including populated identity, address, credential,
license, server and database editors. Labels and inputs stay vertically stacked at larger text sizes.
Organization vault role pickers announce the team, vault, and current role to VoiceOver.
The Search tab keeps its search field visible in compact and wide layouts without a pull-down gesture.
Nonempty item passwords show their strength below the field in detail, the editor, and the generator,
without revealing the password.
Account settings group the master password, Secret Key, Emergency Kit, imports, exports, account deletion, and sign out.
**Sign out** has its own final section below **Delete account** and still asks for confirmation.
Help and About remain informational destinations on the Settings root.
Security settings hold biometric unlock, auto-lock, and **Lock Hisar now**.
Section headings and explanations use the palette's solid secondary text color, including recovery, export and
account-change instructions. The color keeps at least 4.5:1 contrast on grouped backgrounds in Light and Dark appearance.

At accessibility text sizes, the lock screen keeps the account email on one line, shrinking it or truncating its middle.
VoiceOver reads the full address.
Sign-in and create-account failures appear immediately above their submit button, without clearing the entered fields.
At accessibility text sizes, sign-in modes use stacked buttons and a wrapping heading instead of a segmented control.
The Emergency Kit scanner explains denied or restricted camera access. **Open Settings** is available for denied access.
Returning from Settings rechecks permission before starting the camera.
If preparing the Emergency Kit fails, the kit screen offers **Try again**, which uses a fresh temporary folder. The Secret Key
and **Copy** appear without waiting for the kit and stay when preparing it fails. Only a completed non-copy handoff records
delivery and shows **I saved my Emergency Kit**.
Devices distinguishes a failed first fetch from a successful empty list and offers **Retry**.
A failed refresh keeps the last loaded list with a warning that it has not refreshed; pull-to-refresh remains available.
Vaults and item lists show failed favorite, rename, and invitation actions on the screen where they began.
A failed refresh keeps the last readable list and offers **Retry**. A failed rename keeps the entered name when
**Rename** is opened again. Background successes do not dismiss these failures.
At accessibility text sizes, tag counts move below their names and the tag symbol stays at most 32 points wide.
Ordinary text sizes keep the native count badge.

Sign in keeps the server behind **Use a different server…**. The expanded editor labels the URL **Server** and
keeps **Signs in to \<server>.** visible as the value changes. **Use eu.tryhisar.com** explicitly restores the
default server and closes the editor. Remembered and scanned servers remain unchanged until the user edits or resets them.

The logo-only privacy cover uses the selected appearance and palette, including its grouped background.
Each new cover window receives the theme before becoming visible above sheets and alerts.

An organization vault's **Members** sheet lists its teams with member counts and each team's role for that vault.
Open a team to see its members' names and emails, then open a person to compare their security code.
The person's Admin or Member role belongs to the organization, not the vault.
In Settings → People, open your own row to use **Share my security code**.
Other people's rows show their selectable code without this action.

Account deletion carries the `planVersion` of the preview the user reviewed into `DeleteAccountWithPlan`.
A failed deletion clears the password and email confirmation, reloads the preview, and requires another confirmation.
An absent plan version never enables the delete button.

`RootView` presents pending account recovery independently of the signed-in, locked, and signed-out screens.
`ListPendingRecovery` supplies account metadata, not the new Secret Key. The user chooses a record and enters its
master password to resume setup or prepare an Emergency Kit. The kit and Secret Key remain visible until the user
closes recovery, changes accounts, or locks the app. Closing removes the temporary PDF but keeps the protected journal.
Only an explicit saved confirmation calls `AcknowledgePendingRecovery`. Without the OS keychain, setup stops before
the remote change until the user saves and confirms the new kit. After a restart, the user supplies the saved kit's
Secret Key through `ResumePendingRecoveryWithSecretKey`. Metadata-only manual-unlock records remain visible for
future sign-ins. `DiscardPreparedRecovery` removes only a setup for which no remote change was sent.
The installed account's own owed kit is never in this list; it opens the Emergency Kit screen below.

## Security keys {#security-keys}

On iOS 26.4 and later, Settings → Security → Security keys adds a FIDO2 security key that unlocks Hisar instead of the
master password, held near the top of the iPhone (NFC) or plugged in (USB-C or Lightning). iOS shows its own sheet for
the touch and the key's PIN. The lock screen then has **Unlock with security key**. It goes through AuthenticationServices'
security key provider with the PRF extension (`App/SecurityKeyAuthenticator.swift`), whose relying party is
`tryhisar.com`, an associated domain of the app ([Security keys](../../security/accounts.md#security-keys)). The section
is hidden on older iOS and in the personal team build, which cannot have associated domains.
`-HisarSecurityKeyPreview settings|add|lock` shows the screens with made-up keys in a debug build.

An added key also approves a Mac's request: the approval sheet offers **Approve with security key** below Approve with
Face ID. The key signs a challenge that names the request, Go verifies the signature with the key's public key, and only
then does the iPhone sign its answer, as with Face ID (`ApproveApprovalWithSecurityKey`;
[Approving with a security key](../../security/accounts.md#approving-with-a-security-key)). A key added before this
release only unlocks, and Settings says "Unlocks only".

## Attachments

The item view's **Attachments** section lists files with their size and date. Tapping one downloads and verifies it into
a temporary file and opens it in Quick Look, whose share button saves or sends it; the file is deleted when Quick Look
closes, and every such file when Hisar locks or launches. **Attach a file…** offers **Choose file…** (the document picker)
and **Choose photo…** (the photo picker); a file is copied into the app's own temporary directory, attached under its
original name, and the copy deleted. A file is at most 100 MB and an item has at most 64. Readers see and open
attachments but cannot add or remove them. Design: [Attachments](../../security/items.md#attachments)

## History

The item view's **History** row lists the versions the server keeps of the item, newest first: when each was saved, by
whom, and which fields changed (**Current** marks the item as it is now). A version sealed with a vault key this account
doesn't have, and a deletion, are listed but don't open. Tapping a version shows its values, hidden, revealed and copied
as on the item view. **Restore this version…** asks first, then saves the version as the item's current version on all
devices with access; the version it replaces stays in the history, and the item keeps its current passkeys and
attachments. Readers see versions but cannot restore them. Design: [Model](../../security/sync.md#model)

## Recently deleted

A vault's **⋯** menu opens **Recently deleted** (`RecentlyDeletedView`): the items deleted from the vault in the last 30
days, each with when it was deleted and how many days are left to restore it. Owners and editors tap **Restore** to
bring an item back with its ID, so favorites and secret references find it again; readers see the list only. Deleting an
item says "You can restore it from Recently deleted for 30 days." HisarKit's `ListAllTrashedItem` and `RestoreItem`
carry the list and the restored item as JSON. Design: [Recently deleted items](../../security/sync.md#recently-deleted-items)

## Security key SSH keys {#security-key-ssh-keys}

An SSH key made on a security key (`sk-ssh-ed25519`, `sk-ecdsa-sha2-nistp256`, [Security key SSH keys](../../security/ssh-agent.md#security-key-ssh-keys))
shows its type as Ed25519-SK or ECDSA-SK, **On your security key** with what signing takes, and that the iPhone does not
sign with it: only a Mac or Linux computer with the key plugged in does. Its public key and fingerprint copy as for any key.
The iPhone makes and imports no SSH keys. `VaultLogicTests.testSecurityKeySSHKeyDecodesAndSaysWhereItSigns` checks the
decoding and the sentence.

## SSH certificates

An SSH key's page shows what the Mac's does ([SSH certificates](../../security/ssh-agent.md#ssh-certificates), [Mac app](./desktop-app.md#ssh-certificates)).
Under the key, **Certificates** lists its current certificates: the principals and the certificate authority ("as alper,
deploy · by Prod CA", or the authority's fingerprint when this account can't see it), the expiry ("Expires in 7 hours
(18:42)"), what it allows, its source addresses and forced command, and its key ID. Tapping a row copies the certificate;
its context menu also shares it. A key in a vault the user may edit offers **Use as certificate authority**.

A certificate authority's page shows its policy (principals, also allowed, validity and the longest, what certificates
allow, the only source addresses and command), **Edit policy** and **Stop being a certificate authority**, which asks
first and says that certificates already issued stay valid until they expire. Below are the line for the file
`TrustedUserCAKeys` names, with Copy, and the `@cert-authority` line for `~/.ssh/known_hosts`: its **Hosts** field puts a
pattern such as `*.example.com` in place of `*`. Host certificates stay on the command line (`hisar ssh host-cert issue`);
the phone has no screen for them.

The policy editor (`SSHCertificatePolicyEditorView`) has the Mac's fields and defaults (8 hours, at most 1 day; terminal,
port forwarding and `~/.ssh/rc`) and checks them as `core/sshcert` does before saving (`SSHCertificatePolicyDraft`): at
least one principal, principals without spaces, commas or control characters (at most 32), the longest validity at most
31 days, a one-line command and IP addresses or CIDR ranges.

**Issue certificate** (`SSHCertificateIssueView`) lists only the authorities the user may issue with, starts from the
chosen one's policy, and offers its principals ("Sign in as"), validities up to its longest, the extensions it grants and,
unless the policy fixes them, a command and source addresses. It shows the sentence the certificate is issued as ("A
certificate for “laptop” as alper, deploy, valid for 8 hours, signed by “Prod CA”.") and the warning that it can't be
taken back before it expires. Issuing asks for nothing more, as on the Mac: it is the user's own action in the unlocked
app, like editing an item, and the phone asks for Face ID only for approvals, exports and the Emergency Kit. The issued
certificate then shows with **Copy certificate** and **Share**; the key keeps it when the user may edit its vault, and the
computers' SSH agents offer it once the key syncs.

HisarKit's `SetSSHCertificateAuthority`, `RemoveSSHCertificateAuthority`, `ListAllSSHCertificateAuthority` and
`IssueSSHCertificate` carry policies, authorities and certificates as JSON. Screenshots:
`-HisarSSHCertificatesPreview key|authority|authority-lines|policy|issue|issue-summary|issued`.

## Account setup and the Emergency Kit

`SignInView` shows **Welcome to Hisar** on a fresh installation. Create account (`SignUpForm`) checks the server's
sign-up policy before asking for account fields, binds an invitation and its email to the invitation's server, and
focuses the first missing field on submit. Its fields are Email, then Name, then the master password twice. With the
email directly above the new-password fields, iOS takes the form for a website sign-up and offers **Use Strong
Password?**; while that offer is up, every keystroke goes into both password fields. A master password must be one the
user can remember, so Hisar never offers a generated one, and the Name field between them stops the offer.

`NewSecretKeyView` is the one screen for the installed account's owed kit, after sign-up and after a Secret Key
replacement, driven by `status.emergencyKit`. `EmergencyKitShareButton.deliveryMethod` turns the activity sheet's
completion into `file` (Save to Files), `print` or `share`; Copy, cancellation and errors record nothing. **Save later**
leaves the reminder at the top of Vaults (`EmergencyKitBanner`), and the lock screen shows a static line instead. If
Hisar locks while the kit screen is open, `AppModel.interruptedKitOperationID` reopens the same kit after unlock. The
kit screens count appearing and scrolling as activity for auto-lock through `reportsActivity`. It adds no tap gesture:
one on the list takes the taps of its rows' buttons, such as **Save later** and **Copy Secret Key**.

## iPhone Duo

The open iPhone Duo is regular in both size classes, like an iPad; closed, it is a compact iPhone, and the app resizes as
the phone opens and closes. The layout follows the size class, never the device or the orientation: Vaults, Search and
Settings are `NavigationSplitView`s, which show the list beside what it opens on the open phone and collapse into the one
stack every other iPhone shows. The system does the rest: sheets center on the inner display, toolbars and tabs move to
the side next to the camera on the outer display, and sheets, alerts and menus keep away from the fold. Nothing reads
`UIScreen.main`, which is ambiguous on two displays.

Vaults keeps one **Tags** row. Its tag list and each tag's items open in the detail column. Choosing another vault,
item type, favorite, or **Tags** replaces that column's navigation stack.
Saving a new item opens it in the vault chosen in the editor.

![The open iPhone Duo in landscape: the Vaults list on the left, the GitHub login on the right, the toolbar buttons and the tabs in a column beside the camera.](/img/iphone-duo/vaults-and-item.png)

![Settings beside its Security screen on the open iPhone Duo.](/img/iphone-duo/settings-and-security.png)

The whole inner display is only used by a build with the iOS 27.1 SDK (Xcode 27.1); an older build runs letterboxed.
CI builds and tests the app on the `xcode-27` runner image for that reason, while the Mac app stays on `macos-26`. To try
a layout, run the app on the iPhone Duo simulator (Xcode 27.1 with the iOS 27.1 runtime: `xcodebuild -downloadPlatform iOS`)
and check every pose from Device Hub's buttons: open and closed, both orientations, half folded, and Split View on
either side.

## More of the phone app

On the iPhone, item detail, the login editor and the password generator rate a nonempty password as Weak, Fair,
Good or Strong. The four-segment meter uses the shared Go estimator. It does not reveal a masked password, and its rating
does not prevent saving an item or using a generated password.

Validation and warning text uses opaque, contrast-safe colors in every palette.
iPhone blocking password messages use primary text with a red warning symbol.

Signing out another device ends its server session immediately. An offline device can still unlock its downloaded vaults until it next contacts the server, when Hisar removes the account from that device. Both the device list and device-detail confirmations explain this limit.

Device sign-out and Mac-approval changes keep failures next to the initiating control. A failed change leaves the device or saved approval state unchanged and allows another attempt. A sign-out notice appears only after the server accepts revocation.

### Emergency Kit reminders and the sign-in QR code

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

### If Hisar cannot start

The failure screen keeps the current error selectable. **Try again** retries startup with the same configuration and no
state or keychain reset. Only one attempt runs at a time, and the initialized backend is reused. **Copy details** copies
the displayed error for support. If the problem continues, email support@tryhisar.com.

Secret Key and offline vault copy.

Next: [Browser extension internals](./browser-extension.md).
