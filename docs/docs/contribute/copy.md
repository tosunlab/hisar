---
sidebar_label: "Copy glossary"
---

# Hisar copy glossary

One name for each thing, the same on the Mac, the iPhone, the Android app, the browser extension, the CLI and the server's pages and emails. Check here before adding or renaming user-facing text.

## Product

| Use | Not | Where |
|---|---|---|
| End-to-end encrypted password, SSH key and secrets manager for developers. | self-hosted, family password manager | App descriptions, Info.plist, Linux `.desktop`, store listing, share link page |
| Passwords, SSH keys and secrets for developers, end-to-end encrypted. | Two taglines, exclamation marks | The one tagline: Mac sign-in, iPhone About |
| `eu.tryhisar.com` | `tryhisar.com` (serves no page yet), `hisar.example.com` as a suggestion | Default server, links, privacy policy URL (`https://eu.tryhisar.com/privacy`) |
| Use a different server… | A required Server field | Sign in, Mac, iPhone and Android |
| the Hisar server | your Hisar server, your family's server | Explanations |

## Accounts and secrets

| Use | Not |
|---|---|
| master password | password (when the master password is meant), passphrase |
| Secret Key | secret key, account key |
| Emergency Kit: "The Emergency Kit holds your Secret Key and has a space to write your master password." | "has both places to keep them", sign-in address (use server) |
| Secret Key (phone section header); Your Secret Key (Mac block) · Copy Secret Key · "Copied · clears in 90 seconds" (iPhone), "Copied · clears in about 2 minutes" (Android) | An unlabelled key; copying the key as proof that the Emergency Kit was saved |
| "Hisar keeps a copy on this Mac / this iPhone / this device. The Hisar server does not have it. Anyone with your Secret Key and master password can open your vaults." (Settings only, not on the kit screen) | nobody else has a copy; the only copy is on this device |
| Unlock with Touch ID / Unlock with Face ID; Turn on Touch ID, Not now (Mac, iPhone) · Unlock with biometrics; Turn on biometrics, Not now (Android) | Biometrics (on the Mac or iPhone), fingerprint unlock; Use Touch ID (the Mac retry button and tooltip use Unlock with Touch ID) |
| Security keys (the Settings block) · Add a security key… (Mac) / Add a security key (iPhone) · Unlock with security key · "Touch your security key." · "Touch your security key once more to finish." · Security key PIN · Asks for its PIN / Touch only · Rename, Remove · "\<Name> can now unlock Hisar on this Mac / this iPhone." · "\<Name> no longer unlocks Hisar on …" | YubiKey (except as an example), hardware token, FIDO key, passkey (a security key is not a passkey), 2FA key; a security key as a way to recover an account |
| Security key (New SSH key tab) · Ed25519-SK / ECDSA-SK · Require the key's PIN to sign · Store the key on the security key · Create on security key · "Security key SSH key created" · On your security key · "Signs after a touch / after its PIN and a touch. It must be plugged into this computer." · "This key is on a security key: after you approve, touch it to sign." · Enter your security key's PIN / Touch your security key / Connect your security key (the notice after an approval) · "iPhone does not sign with it." | hardware SSH key, FIDO SSH key, U2F key, "resident credential", "tap"; saying the private key is in Hisar |
| Approve requests with: Touch ID / Fingerprint / Approve button · Security key · Touch ID or security key (Fingerprint or security key) · "Touch your security key to approve" / "… to unlock and approve" · "or use your security key" · "Use your security key instead" · "Unlocks only. Remove it and add it again to approve requests with it." · Approve with security key (iPhone sheet) | "Verify with YubiKey", "Tap your key"; calling a key touch Touch ID; offering the key for passkey verification |
| Explain enabled biometric unlock that needs the master password separately from unavailable hardware. Keep the offline explanation visible too. | Treat every not-ready state as biometric unlock being turned off |
| Sign in, Sign out, Create account; Sign out… then Sign out device (Mac Settings → Devices) | Log in, Register, Revoke (a device session) |
| Change master password…, Replace Secret Key… | Reset password, Rotate key, Regenerate Secret Key |
| "Your other devices will be signed out. Sign in on them with the new master password." / "…with your master password and the new Secret Key from the new Emergency Kit." | Logged out, session invalidated |
| "This device was signed out. If your master password or Secret Key was changed on another device, sign in with the new one." | Session expired, unauthorized |
| The master password is incorrect. | incorrect email, master password or Secret Key (on the password-only lock screen) |
| Hisar can't reach \<server>. Check your internet connection and the server address. | changes can be saved once you are back online (before signing in or creating an account) |
| Delete account…, Delete account (the confirm button, after typing the email) | Close account, Remove account, Deactivate |
| "Export your items first in Settings → Import & Export." (Mac), "… in Settings → Account → Export data." (iPhone, Android), "… with `hisar export`" (CLI) | Back up your data |

### Onboarding on the Mac, iPhone and Android

In this section, \<device> is "this Mac" on macOS, "this computer" on Linux, "this iPhone" on the iPhone, and "this device" on Android.
These strings describe the installed account's owed kit, not an unrelated operation in **Finish account setup**.

| Where | Copy |
|---|---|
| Fresh installation | Welcome to Hisar · Create account · I already have an account |
| Mac Sign in | Or enter the details. All fields are required. |
| Mac Create account | All account fields are required. |
| iPhone Sign in and Create account | All fields are required. |
| Android Create account | Email, name and both master password fields are required. |
| Create account field order | Email, then Name on the iPhone and Android; Name, then Email on the Mac. Keep a field between Email and the master password on the iPhone: directly above them, the email makes iOS offer a generated password ([Signup (new user, first device)](../security/accounts.md#signup)). |
| Required fields on submit | Enter your name. · Enter your email. · Enter your Secret Key. · Enter your master password. |
| Required invitation on submit | Enter your invite link or code. (Mac); Enter an invite link or code. (iPhone, Android) |
| Master password on Create account | Choose a master password you can remember. Hisar never sends it to the server, so nobody can reset it for you. |
| Secret Key on Create account | Next, Hisar creates your Secret Key. You don't choose one. |
| Kit title | Save your Emergency Kit |
| Replacement kit title | Save your new Emergency Kit |
| New-account kit body | Hisar created a Secret Key for your account. You need it and your master password to sign in on a new device. You don't need to remember it. |
| Replacement kit body | Your Secret Key changed, so your old Emergency Kit no longer works. Save the new one. |
| Kit authorization | Enter your master password to show your Secret Key. · Continue · Continue with Touch ID (Mac), Continue with Face ID or Touch ID (iPhone), Continue with biometrics (Android) · Use master password · Cancel |
| Kit storage guidance | Keep it where you can get to it without \<device>: print it, or save it to storage you can open from another device. Don't keep the only copy in Hisar. |
| Delivery actions | Save Emergency Kit… and Save another copy… (Mac); Save or print Emergency Kit (iPhone); Save Emergency Kit, Print Emergency Kit, Share Emergency Kit (Android) |
| Recorded file delivery | Emergency Kit saved. |
| Recorded print delivery | Emergency Kit sent to the printer. |
| Recorded share delivery | Emergency Kit shared. |
| After delivery | A copy saved only on \<device> is lost with it. Print it, or keep another copy somewhere else. |
| Acknowledge recorded delivery | I saved my Emergency Kit |
| Postpone | Save later |
| Save later explanation and initial reminder body | Save a copy you can reach without \<device>. Losing access to your signed-in devices before you save it could lock you out. |
| Cancelled file save | The Emergency Kit wasn't saved. |
| Unconfirmed Android Share or Print | Hisar can't tell whether the other app kept the kit. Save it to a file to finish. |

The saved sentences describe the backend's recorded `savedBy`, not an open sheet or a temporary PDF.
The iPhone records `file` for Save to Files, `print` for Print, and `share` for any other completed activity except Copy.
Android records `file` only after a successful Storage Access Framework write and `share` only after the PDF chooser reports a non-null chosen component.
Android Print never records delivery or enables **I saved my Emergency Kit**. A chosen share target is not proof that the receiving app kept the file.
Copy never counts. Do not reintroduce the Mac's saved-kit checkbox or "only on this device" warnings.

### Emergency Kit reminders

The Mac, the iPhone and Android show the following copy in the vault list's normal flow, not over content or controls.
The age starts at the first **Save later**, or the first unlock that finds the kit still owed.
Recorded delivery awaiting acknowledgement takes precedence over the age and replacement warnings.

| State | Heading | Body |
|---|---|---|
| Unsaved sign-up kit, less than 3 days | Save your Emergency Kit | Save a copy you can reach without \<device>. Losing access to your signed-in devices before you save it could lock you out. |
| Unsaved sign-up kit, at least 3 days | Your Emergency Kit still isn't saved | You haven't saved an Emergency Kit yet. Losing access to your signed-in devices could lock you out. |
| Unsaved sign-up kit, at least 14 days | Save your Emergency Kit now | It's been at least 2 weeks. Save a copy you can reach without \<device> so losing your devices doesn't mean losing access. |
| Unsaved replacement kit | Save your new Emergency Kit | Your old Emergency Kit no longer works. Save the new one where you can reach it without \<device>. |
| Delivered, not acknowledged | Confirm your Emergency Kit | The recorded delivery sentence above, then "A copy saved only on \<device> is lost with it. Print it, or keep another copy somewhere else." |

The unsaved action is **Save Emergency Kit…** on the Mac or **Save Emergency Kit** on the iPhone and Android.
A delivered kit uses **Continue to confirmation**. Both states offer **Not now**, with the accessible action label "Hide until Hisar locks" on the Mac and Android and the accessibility hint "Hides until Hisar locks" on the iPhone.
Both actions stay fully readable at the largest text sizes. A long label wraps instead of truncating.
The locked screen has static text, not an action that opens recovery over Unlock.

| Locked state | Copy |
|---|---|
| Unsaved kit | Your Emergency Kit isn't saved yet. Unlock Hisar to save it. |
| Delivered kit, Mac | Your Emergency Kit needs confirmation. Unlock Hisar to continue. |
| Delivered kit, iPhone | Your Emergency Kit still needs confirming. Unlock Hisar to continue. |
| Delivered kit, Android | Your Emergency Kit isn't confirmed yet. Unlock Hisar to confirm it. |
| Kit interrupted by lock | Hisar locked while you were saving your Emergency Kit. Unlock to continue. |

### Lost Secret Key help

On the Mac, the iPhone and Android, **Can't find your Secret Key?** opens the same help from Sign in and the lock screen.
Closing it with **Done** preserves the form. The paragraphs are:

> It's on your Emergency Kit, the PDF or printout you saved when you created your account. If you saved the Secret Key separately, you can use that too.
>
> Still signed in on another device? Unlock Hisar there with your master password and save a new Emergency Kit: on a Mac in Settings, Security; on an iPhone in Settings, Account, Secret Key and Emergency Kit; on Android in Settings, Account, Secret Key and Emergency Kit. Don't sign out of that device first.
>
> If this device offers Finish account setup for an unfinished operation, try that with the master password you chose for it.
>
> Without your Secret Key, a usable signed-in device or a protected unfinished setup you can resume, neither Hisar nor the server's admin can recover your account.

Under **Forgot your master password?**, the help says:

> Hisar can't reset it, and neither can the server's admin. The Emergency Kit doesn't replace it. If you can still open Hisar on a device, don't sign out; preserve the items you can access. If you can no longer unlock any device and cannot find your master password, items only your account can open cannot be recovered. Shared vaults remain accessible to their other members.

The iPhone's and Android's Settings → Account → Secret Key and Emergency Kit show the sign-in QR only after the master password.
Its caption is "Scan this with Hisar on your new device. Anyone with this code and your master password can open your vaults."
Copy and PDF delivery remain alternatives.

### Sign-out confirmations

The Account and locked-screen confirmations share this table. The title is "Sign out of Hisar on \<device>?"
The message is "Hisar removes \<device>'s saved Secret Key and offline copy of your vaults. To sign in again, you need your master password and the Secret Key from your Emergency Kit or another signed-in device."

| Platform | Device | Emergency Kit route |
|---|---|---|
| Mac | this Mac | Settings, Security |
| Linux | this computer | Settings, Security |
| iPhone | this iPhone | Settings, Account, Secret Key and Emergency Kit |
| Android | this device | Settings, Account, Secret Key and Emergency Kit |

Without an owed kit, the locked-screen confirmation adds "If you have not saved an Emergency Kit, cancel, unlock Hisar and save one in \<route>."
On the Mac, the iPhone and Android, an owed kit changes the copy without dropping the full local-removal and sign-in disclosure above:

| State | Additional copy |
|---|---|
| No recorded delivery | Prepend "You haven't saved this account's Emergency Kit yet." |
| Delivered but not acknowledged | Prepend "You haven't confirmed this account's Emergency Kit yet." |
| Either owed-kit state | Append "The protected unfinished setup stays on \<device>. Don't rely on it as your only recovery copy." |
| Locked Mac | Append "Cancel, unlock Hisar and finish saving your Emergency Kit." or, after delivery, "Cancel, unlock Hisar and finish confirming your Emergency Kit." |
| Locked iPhone and Android | Append "Cancel, unlock Hisar and finish saving or confirming your Emergency Kit." |

Keep **Cancel** as the safe choice and destructive **Sign out**.
Unlocked Mac Account also offers **Save Emergency Kit…**. The iPhone and Android offer **Save Emergency Kit** when a kit is owed.
These open the owed kit without signing out. Without an owed kit, the Mac opens the Security kit form.
Sign-out removes the active account's local data, not separately protected unfinished-setup recovery records.

## People and sharing

| Use | Meaning |
|---|---|
| Invite to Hisar | Creates a Hisar account: the server emails a sign-up link. Settings → People. Never "+ Invite" alone. |
| Share, Invite by email, Send invitation | Gives someone a vault. Share opens the panel (Mac) or sheet (iPhone and Android). Send invitation submits the email invitation. |
| invitation | A pending vault share ("Invitations for you", "Invitations you sent"). |
| Review recipient · Give this person access? · Give access | Confirms the concrete account, security code, vault, and role before delivering a key to an identity not bound by the original invitation. Available on Mac, iPhone, and Android. |
| Codes don't match | Cancels the reviewed invitation, without confirming its recipient or resetting a key pin. Keep the review open if cancellation fails. On success, "Cancelled the invitation to \<email>." |
| Review recipients | Accepted first shares waiting for the owner's identity review. Shown above received invitations on Vaults on both phones and included in the People badge. |
| "\<name> accepted your invitation to a vault. Unlock to continue sharing." | Locked notice. Unlocking may still require Review recipient before the vault key is shared. |
| share link | An end-to-end encrypted link for anyone, with expiry and view limits. |
| Owner, Editor, Reader | Vault roles. Never "admin" for a vault role. The Mac shows one visible legend per panel: "Readers view items, editors also change them, owners also share, rename and delete the vault." Phones describe the chosen role: "Readers view items but can't change them.", "Editors view and change items.", or "Owners view and change items, share, rename and delete the vault, change roles and remove people." |
| Make Ada an owner of Work? · Change Ada's role from Owner to Editor? | Confirm granting or removing Owner before submitting. Name the vault's management rights, including rename and delete. Team changes preview each person's strongest role through all remaining teams. Cancel leaves the saved role unchanged. |
| security code | The 16-digit code to compare a person's keys. Not fingerprint. |
| "Ask \<name> for the security code Hisar shows for their own account (Settings → People, the row marked you), in person or over a channel you trust. It must match this code." | Another person's code. Compare the code for one identity, not the codes each person sees for the other. |
| "This is your security code. Read it to someone who is checking the code they see for you." | Your own code. Comparison is optional and does not prove the server is honest. |
| "\<name> is removed from \<vault>, and Hisar encrypts the vault again with a new key for the people who remain. \<name> can still read copies their devices already downloaded. Change any password or secret they should no longer know." | Removal confirmations name the person, falling back to email. Both removal entry points use the same wording. Never imply downloaded copies can be revoked or infer pronouns from a name. |
| Key changed. Hisar stopped sharing with them. | Compact changed-key warning. The full warning names the person and this Mac, iPhone or device, asks them to make contact over a trusted channel, and says "Comparing security codes does not restore sharing." Never present comparison as recovery. |
| Loading members… | The sharing panel omits its member count until members have loaded. |
| Cancel invitation · Keep invitation | The phones' cancellation confirmation says "Their invitation link stops working. You can invite them again later." |

## Organizations

| Use | Meaning |
|---|---|
| organization, team | A group of accounts, and a group inside it. Not company, workspace, group. |
| Admin, Member | Organization roles. Admins manage members, teams and which teams have which vaults; being an admin gives no vault. |
| Members, Teams, Invitations | The segments of the Mac's organization page. |
| organization vault | A vault that belongs to an organization and reaches people through its teams. |
| Create organization…, New team…, Invite by email, Send invitation, Give a vault…, Give to a team…, Take back, Add member, Remove, Make admin, Make member | Actions (Settings → Organizations, the organization screen, an organization vault's sharing panel). |
| "Owners view and change items, share, rename and delete the vault. Access is managed through the organization's teams." | Owner ability in team grants. Prefix the Give sheet footer with the selected role's ability, then "Everyone in the team gets the vault with this role. Someone in several teams gets the strongest of their roles." |
| Add member choices show the name and email, or only the email when there is no distinct name. The current account keeps "(you)". | Distinguishes people before granting all the team's vaults. |
| "Ada invited you to Acme as a member" · Accept · Decline | A received organization invitation in Settings → Organizations. The Mac's Inbox row leads there; the phones also show it above the vaults. |
| Remove from Acme…, Leave Acme…, Rename organization…, Delete organization…, Rename…, Delete team… | Confirmed actions; each confirmation names what goes: "Bob loses the vaults they have through Acme's teams." · "Its members lose the vaults they have only through Platform." · "Leave Acme?" / "You lose the vaults you have through Acme's teams." · "Delete Acme?" / "Its teams and pending invitations are deleted with it." · "Everyone in Acme sees the new name." |
| "You joined Acme. Its vaults appear once an admin adds you to a team." | After accepting an organization invitation. |
| "Platform's members get this vault. Manage it in Settings → Organizations." | The new-vault Where footer for a team. |
| Admin · 3 members · Organization · Editor | An organization's row; an organization vault's row (iPhone). |
| "Hisar couldn't give every vault key: …" · "Hisar couldn't re-encrypt every vault that needs a new key: …" | Warnings above the vaults when a key delivery or a rotation failed. |
| Shared through teams in Acme · Ask an admin of Acme to change who has this vault. | An organization vault's sharing panel. |
| A vault you can't open | An organization's vault this device has no key for. Give a vault choices append the teams that have it, and the first six characters of its ID if the labels still match. An unopened first choice is not selected automatically. |
| Give a vault · To: Observers, Acme · Give to a team · Vault: “Deploy” | Android grant sheets keep the full team, organization and fixed vault identity in the scrolling form, separate from Cancel and Give. Sheet headings wrap below the action row. |
| Couldn't take Deploy keys back from Ops · Couldn't remove Elif from Ops · Couldn't delete Acme | Organization refusal headings name the failed action and its targets. The body keeps the server's refusal sentence. |
| Waiting for an owner of a vault in Acme to give you its key · Waiting for the owners of N vaults in Acme to give you their keys | One line per organization in Settings → Organizations on the Mac, above the vaults on the phones. A team gives you a vault that no owner's Hisar has delivered yet. |
| Acme is deleted with your account · Ada becomes an admin of Acme · You leave Acme | Account deletion. |

## Items

| Use | Not |
|---|---|
| vault, Personal vault, shared vault | folder, collection |
| item, login, SSH key | entry, record |
| one-time code | TOTP, 2FA code, verification code |
| Other fields (custom fields below username and password) | Fields, Custom fields, Extra fields |
| One-time code setup key (Mac editor field) | One-time password |
| AutoFill with no matches and an empty search: "No logins saved for this site. Search all logins to choose one." / "No login for this site has a one-time code. Search all logins to choose one." | Search above, one-time password |
| Discard changes to “X”? · Keep editing · Discard (Esc on a changed Mac draft) | Losing an unsaved draft without asking |
| Item actions (the ⋯ button in the Mac's item header) | Unlabelled ⋯ |
| Secret (a field hidden until revealed) | Concealed, Hidden |
| Delete item · "It is removed from all your devices. You can restore it from Recently deleted for 30 days." for Personal · "It is removed from \<vault name> for everyone with access to the vault. You can restore it from Recently deleted for 30 days." for shared and organization vaults (Mac and iPhone; Android still says "It can't be undone." until it shows Recently deleted) | A device-only deletion, or "all your devices" for an unresolved vault |
| History… (the Mac's item action), History (the iPhone item's row) · "History of “X”" · Current · "Changed Password, Notes" · Oldest version kept · "Saved with a vault key you don't have" · Restore this version… · "Restore this version? It becomes the current version of “X” on all devices with access. The current version stays in the history." · Version restored (Mac) · Version restored. (iPhone) · "Restoring a version keeps the item's current passkeys and attachments." · "Only owners and editors of this vault can restore a version." | Revisions, Undo, Roll back, Revert |
| Recently deleted (Recently deleted… in the Mac's vault menu) · "Items deleted in the last 30 days." · Restore · "Restored \<title>." (iPhone notice) · "Deleted \<date> · 12 days left to restore" · "1 day left to restore" · "No recently deleted items" · "Readers can't restore items. Ask an owner or editor of the vault." | Trash, Bin, Recover, Undelete |
| secret reference | secret URI, reference link |
| "Copied \<reference>." (secret-reference copy notices on all three apps) | "Secret reference copied.", repeated command-line instructions |
| "\<Field> copied. It clears in 90 seconds." (Mac and iPhone copy notices) | "\<Field> copied, clears in 90 seconds" |
| Favorites (the list at the top of the sidebar and of Vaults), favorite, star (the icon) | Starred, Pinned, Bookmarks |
| Add to Favorites, Remove from Favorites (the star's label, the context menu, swipe actions; ⌘D on the Mac) | Favorite, Unfavorite, Star (as a button label) |
| Added to Favorites · Removed from Favorites (notices; the iPhone ends them with a period) · `Added "GitHub" (Personal) to Favorites.` (`hisar favorite`) | Starred!, Pinned |
| "No favorites yet" · "Star an item with ★ or ⌘D to keep it here, across all your vaults and devices. Only you see your favorites." (Mac) · "Star an item to keep it here, on all your devices. Only you see your favorites." (Android) · "No favorites yet. Add one with: hisar favorite \<item> [-v vault]" (CLI) | Shared favorites, favorites for the vault |
| Search all items · Search Hisar · Find items in every vault. (iPhone empty-state description only) | Logins, keys and notes |
| Offline. Showing items saved on this iPhone; changes need a connection. (iPhone) · Offline. Showing items saved on this device; changes need a connection. (Android) | Destination-specific offline wording |
| Attachments (the item's section) · Attach a file… · Choose file… · Choose photo… (iPhone) · File attached (Mac) · File attached. (iPhone) · Attachment removed · Remove attachment · "Remove \<name>?" with the Delete item consequence sentences · "Files of up to 100 MB, encrypted like the rest of the item." · Show in Finder (Mac; Show in folder on Linux) | Documents, files (as the section name), Upload, Delete file |

The one-time code setup and failure copy is shared across the apps.

| Surface | Mac | iPhone and Android |
|---|---|---|
| Editor heading or field label | One-time code setup key | One-time code |
| Setup placeholder | Setup key or otpauth:// link | Setup key or otpauth:// link |
| Unreadable code | The one-time code could not be read. | The one-time code could not be read. |

## Vaults and your data

| Use | Not |
|---|---|
| Rename…, Delete vault…, Leave vault… (the vault's menu; ⋯ is labelled "Vault actions") | Remove vault, Archive, Exit vault |
| Secret references that use Work need the new name after you rename this vault. · Renamed Work to Engineering. Secret references that use Work need the new name. | Every vault rename warns about name-based references. Shared and organization vaults also say "Everyone who has this vault sees the new name." Stable-ID references are unchanged. |
| Delete “Work”? · These people lose access: · Move its N items to [vault] · Delete the vault and its N items · Type Work to confirm · Delete vault | Are you sure?, Destroy, Wipe |
| Share links are separate copies. Deleting this vault doesn't revoke them. Review them in Shared links. | Mac deletion disclosure, with Review shared links leaving deletion unsubmitted. Phones name the Mac's Shared links and `hisar share-links`, and refer only to links you created. Item deletion uses the same disclosure with "item". |
| Leave “Work”? · You lose access to its items on all your devices. An owner can invite you again. · Leave vault | Unsubscribe, Quit vault |
| Your Personal vault can't be deleted. It is the vault Hisar keeps for you alone, and logins saved from the browser and your phone go there. | Cannot delete default vault |
| “Work” is no longer available: it was deleted, or you no longer have access to it. | Vault removed by admin |
| Moved N items to Personal and deleted Work. · Deleted Work. · You left Work. | — |
| Import & Export (Settings section on the Mac), Export data… (iPhone and Android, Settings → Account), `hisar export` | Backup, Download my data, Takeout |
| Hisar import help names each export path: Settings → Import & Export on a Mac, Settings → Account → Export data… on an iPhone or Android phone, or `hisar export`. | Settings → Export your data on any device |
| encrypted export, export passphrase ("at least 10 characters"; Hisar can't recover it) | export password, backup key, master password (for the export's own passphrase) |
| Plain JSON, with the warning "Plain JSON is not encrypted. Anyone who gets the file can read every password, one-time code secret and SSH private key in it. Delete it when you are done." | unencrypted backup, raw export |
| Export with Touch ID… / Export with Face ID / Export with biometrics (Android) · Exported N items from M vaults to \<path>. | — |
| that passphrase doesn't open this export | wrong password, decryption failed |
| `.env` import: "Store N values in Personal › shop", "Kept as they are: PORT", "Run a command with them: hisar run --env-file .env -- \<command>" | migrate, vault-ify |

### Read recovery

The apps explain read failures with this table. Item and vault IDs appear only under **Details**.

| Read issue kind | Explanation |
|---|---|
| `vault-name` | Vault name could not be opened. Its readable items remain available. |
| `vault-key` | Vault key could not be opened. Items in this vault cannot be displayed. |
| `item` | Item could not be opened. It remains saved. |

The summary counts known unreadable items and affected vaults with singular or plural nouns, for example "1 known unreadable item in 1 affected vault." A failed vault key does not establish an item count. Its summary adds "Items behind unopened vault keys are not counted." Show **Retry reads** once above the issue list.

## Developer tools

| Use | Not |
|---|---|
| the hisar command-line tool (`hisar`) | the CLI (in app copy), the binary |
| SSH agent, Use Hisar for SSH | key agent |
| certificate authority, Use as certificate authority, Stop being a certificate authority, Edit policy; certificate, Issue certificate, Certificate issued; principals ("Sign in as" in the issue dialog), Also allowed, Valid for, At most, Only this command, Only from; Terminal, Port forwarding, Agent forwarding, X11 forwarding, `~/.ssh/rc` | CA (in app copy, except a key's title), cert, signing key, revoke (a certificate can't be revoked; it expires) |
| "On servers, in the file `TrustedUserCAKeys` names" · "On computers, in `~/.ssh/known_hosts`, to trust host certificates" · "Everyone who may edit “\<vault>” can issue certificates with it." · "Expires in 7 hours (18:42)" | Install the CA, trust store |
| iPhone: Trust it on servers, Trust host certificates, Hosts ("* or *.example.com"), "Host certificates are issued on a computer, with hisar ssh host-cert issue." · "Give host patterns without spaces, such as *.example.com." · "Choose at least one principal to sign in as." · "The certificate authority's policy sets these for every certificate." · "Hisar saved it on this key: Hisar's SSH agent on your computers now offers it with the key, and ssh uses it on its own." · Copy certificate, Share · notices "This key is now a certificate authority.", "Policy saved.", "This key is no longer a certificate authority.", "Certificate issued." | Install, Sign |
| Approval (Mac, Touch ID, phone): "issue a certificate for “\<key>” as \<principals>, valid for \<validity>, signed by “\<authority>”", detail "Allows terminal, port forwarding, ~/.ssh/rc · Only from \<addresses> · Runs only \<command>" (or "No terminal or forwarding"), warning "This key can then sign in as \<principals> on every server that trusts “\<authority>”, until the certificate expires; it can't be taken back sooner." · host: "issue a host certificate for \<names>, valid for \<validity>, signed by “\<authority>”", "Host key \<fingerprint>", "Computers that trust “\<authority>” will accept this host key as \<names> until the certificate expires." | use Hisar, sign a key |
| Approve requests on my smart device (Mac) / Approve requests from my Mac (iPhone, Android) · or approve on your smart device (Mac approval window) · Your smart device can now approve requests | Approve requests on my iPhone, Allow approvals from my iPhone, Allow approving Mac requests |
| Set up Mac approvals (empty Approvals list) · "On your Mac, turn on Settings → SSH & Git → Approve requests on my smart device." (phone settings) · "On your phone, turn on Settings → Mac approvals → Approve requests from my Mac." (Mac settings) | Claiming to know the other device's switch |
| SSH keys, the command-line tool, coding agents and apps | The request kinds listed in Mac approvals settings on all three apps. Notifications use "an SSH key, the command-line tool, a coding agent or an app". |
| Approve, Deny | Allow, Reject |
| "Approving lets this one request continue; it does not unlock Hisar on your Mac." (phone approval sheet, for a request approved once) · "Approving also lets \<app> use Hisar without asking until then. It does not unlock Hisar on your Mac." (phone approval sheet for a command-line request, under its **Lasts** row: "Until 10 minutes after this terminal’s last command, or until Hisar locks", "Until 10 minutes after the last request from \<app>, or until Hisar locks", "For this connection only, at most until 10 minutes after its last request or until Hisar locks", which the Mac's dialog says after "Lasts") · "Approving lets \<app> use Hisar until it locks on your Mac; it does not unlock Hisar there." (iPhone launcher approval that lasts until lock) | Repeating it in cards, the Approvals tab or Settings |
| Coding agents, Available to agents | AI, MCP (except in the `hisar mcp` command) |
| service account, Service accounts (Mac Settings → Developer tools, iPhone Settings) · Create service account… (Mac), Create service account (iPhone) · Give vault…, Take back · Delete…, then Delete (Mac); Delete service account (iPhone) | machine user, bot, API key, machine token (in app copy); Share, Remove access (for a service account's vault) |
| Token · "Anyone with this token can read these vaults until it expires. Hisar shows it only now." · "Store it as the CI secret HISAR_SERVICE_ACCOUNT_TOKEN." · Copy · Done | Secret, password, key (for the token); showing the token again |
| Require approval · Requires approval (list tag) · "Each sign-in waits until you approve it on your iPhone or here. A leaked token alone reads nothing. This can't be turned off later." (Mac; iPhone says "here or on your Mac") | Require 2FA, MFA, confirm access |
| Command-line approval (Mac dialog and phone): "create the service account “\<name>” that expires in \<N> days" · "give the service account “\<name>” the vault “\<vault>”" · warning "Its token can read every vault you give it, without you, until it expires or is deleted." (create) or "Its token can then read \<vault> without you until it expires or is deleted." (grant), then "Each of its sign-ins waits for your approval." or "Its sign-ins don't wait for your approval." | "use Hisar" for these requests; any wording that makes a new token look like routine access |
| \<name> wants to sign in (Mac) · \<name> wants to sign in and read secrets (iPhone) · Service account “\<name>” is asking to sign in (iPhone card) · "Reported by the runner: …" · "Approving lets this one sign-in read these vaults for up to 1 hour. Deny it if you did not start it." | Presenting the runner's description as verified |

## Notifications

Both phones open their privacy explanation with "Approval requests and security alerts don't name items or people. Sharing invitations show who invited you and, for an organization, its name, even while Hisar is locked."

The iPhone continues with "To keep them off the lock screen, set Show Previews for Hisar to When Unlocked or Never in iOS Settings. Hisar's push relay and Apple see only the kind of notification; its details are encrypted for this phone."

Android continues with "To keep them off the lock screen, hide sensitive notification content in Android's notification settings. Your UnifiedPush app sees only the kind of notification; its details are encrypted for this phone."

The Hisar server knows the invitation details it encrypts. Do not say that sharing identities need a Hisar unlock or that the server cannot see them.

## Invites and updates

| Use | Not | Where |
|---|---|---|
| "Ada invited you to Hisar"; Download for Mac; Open in Hisar; invite code | sign-up token, registration link | Invite page and invite email |
| This invite isn't valid | expired, already used, not found (never say which) | Invite page for any code that does not work |
| Need Hisar? See how to build and install it on your phone. · iPhone build instructions / Android build instructions · Other downloads | App Store, TestFlight or APK download claims | Phone invite page, after its primary Open in Hisar action; build links use the repository's platform instructions |
| You need an invitation to create an account on \<host>. Ask someone with an account there to invite you. | An optional invitation on a confirmed invite-only server | Mac, iPhone and Android Create account |
| \<host> is still being set up. You need an invitation from its admin. | Claiming that anyone can create its first account | Mac, iPhone and Android Create account |
| This server doesn't say whether it needs an invitation. If it does, Hisar tells you when you create the account. | Assuming a missing policy route means open registration | Mac, iPhone and Android, unknown sign-up policy |
| Checking sign-up options on \<host>… · Try again | Sign-ups unavailable (on a discovery error) | Policy discovery |
| Invite link or code; Invite link or code (if you have one) | A required field on confirmed open registration | Required on invite/setup servers; optional when unknown |
| Invitation for \<email> · on \<host> · Remove invitation · This invitation is for this address. | Editable email for an email-bound invitation | Invitation card and fixed Email field; without email, the card says Invitation (Mac), Invitation then on \<host> (iPhone) or Invitation on \<host> (Android) |
| Update required (screen title); This server needs Hisar 0.2.0 or later. This Mac has 0.1.0. (This computer has 0.1.0. on Linux; This device has 0.1.0. on Android) | Your app is outdated, unsupported version | Mac, Linux, iPhone and Android blocking screen |
| Update now (Mac, Sparkle); Install the latest Hisar (iPhone and Android, until the stores have Hisar); Check again | Upgrade | Blocking screen buttons |
| Hisar needs an update | update required error, 426 | What the SSH agent, the command-line tool, coding agents and the extension are told |
| Update the Hisar extension | | Extension popup when the extension itself is too old |

## Admin dashboard

The web page at `/admin` where admins of the Hisar server manage it. The apps never show it or link to it.

| Use | Not | Where |
|---|---|---|
| Admin dashboard; "Hisar · Admin dashboard"; Hisar admin dashboard (the page title) | admin panel, console, back office | Page title, sign-in screen, sidebar |
| Sign in to the admin dashboard · "Use the email, Secret Key and master password of an admin account on the Hisar server." · Sign in, Signing in… · Show, Hide (the Secret Key) | Log in, admin login | Sign-in screen |
| "This account is not an admin on the Hisar server." | Access denied, Forbidden, Unauthorized | Sign-in screen, for an account whose role is member |
| incorrect email, master password or Secret Key | wrong password, login failed | Sign-in screen; the Mac's sign-in message without its "for \<server>; check that this is your account's server" suffix, since the dashboard is on its server |
| Overview · Signed in as · Server · Version · Database · Usage · Checks | Home, Dashboard, Status, Health | The first section |
| Version 10.0.0 is available · 48.2 MB · All 8 migrations applied, 7 of 8 migrations applied · Accounts, Suspended accounts, Vaults, Items, Share links, Pending invites (Account, Suspended account, Vault, Item, Share link, Pending invite for 1) · "The item count may be up to a minute old." | Update now, Upgrade, DB | Overview |
| Public URL, HTTPS, Reverse proxy, Database migrations, Secrets backup, Email (check titles) · OK, Warning, Failed (status marks) · "Back up hisar-secrets.json. Nobody can sign in without it." · "Email is not set up. Invites from the apps will fail." · "The server could not reach its public URL from inside: <the error>. This is common in Docker or behind a router; open \<URL>/healthz from another device and check that it shows ok." | Error, Critical, Healthy | Overview checks; each message is one or two plain sentences that name the setting to change |
| I have a backup, Saving… · "An admin confirmed a backup of hisar-secrets.json on 2026-10-17." | Acknowledge, Dismiss, Done | Overview, the Secrets backup check |
| Sign out, Signing out… | Log out | Sidebar |
| Settings · Email, Sign-up, App versions, Security (the groups) · Save, Saving…, Saved · Unsaved changes | Configuration, Preferences, Apply | The Settings section |
| SMTP host, Port, Username, Password, Sender · "Saved; type to replace" (a saved password) · "Enter the password again: changing the host, port or username clears the saved one." (under Password) · Send test email…, Send to, Send, Sending…, Close · "Hisar sends one email with the saved settings." · "Test email sent to you@example.com." · "The test email was not sent: <the SMTP error>" · "Email is not set up. Save the SMTP settings first." · "Too many test emails. Wait a minute and try again." | Mail server, From address, Test connection | Settings → Email |
| "Test email from Hisar" (subject) · "This is a test email from the Hisar server at \<origin>. Email works: the server can send invites and sharing notifications." | — | The test email |
| Who can invite people: Anyone with an account, Admins only · "Only admins can invite people to the Hisar server." (the apps show it when a member invites under Admins only) | Invite permission, Restrict invites | Settings → Sign-up; the apps' invite error |
| Mac app, iPhone app, Android app, Command-line tool, Browser extension · No minimum | macOS client, CLI | Settings → App versions |
| Audit log · Account ("Email or account ID"), Type, From, To (the filters) · All events, All \<group> (All admin actions) · Load more · Export CSV, Exporting… · Time, Event, Account, Details, IP address (the columns) · Deleted account, No account · "No events match these filters." · Loading… · 120 events, 1 event (how many are shown) · "Filter by one type or one group, not both." · "The start of the date range must be before its end." · "This page of the audit log is no longer valid. Load the audit log again." | Activity, History, Logs, Download | The Audit log section |
| Signed in, Account suspended, Settings changed … (one label per audit event type, from `auditTypes` in `server/internal/service/audit.go`) · Accounts and sign-in, Vaults and items, Sharing, Organizations and teams, Admin actions (the groups) | login, admin_account_suspended (the stored names) | Audit log, the Event column and the Type filter |
| Session lifetime, Auth burst, Keep item history, Keep the audit log, Keep expired invitations · Days, "Days, at least 30" (the audit log) | Session TTL, Rate limit, Retention policy | Settings → Security |
| Set by HISAR_SMTP_HOST (a field the server's environment sets; read-only) · "Email is set by HISAR_SMTP_* variables on the server. Change them there and restart the server." (all of Email) | Locked, Managed by environment | Under the field; under the Email description |
| Accounts · Search ("Email or name") · Account, Role, State, Signed up, Last activity, Devices, Vaults (columns) · Admin, Member · Active, Suspended · "5 minutes ago", "yesterday", Just now, Never (last activity) · "2 suspended" (devices of a suspended account) · Show more · "No account matches the search." | Users, Members list, Status, Enabled/Disabled, Banned | The Accounts section |
| ← Accounts · Suspend…, Reactivate, Change role…, Sign out everywhere…, Delete account… · Devices, Sign out (one device), "Suspended · last activity 5 minutes ago" (a device of a suspended account) · "Use Settings → Account in the Hisar app for your own account." | Ban, Disable, Lock account, Kick, Remove user | An account's page |
| Suspend \<name>? · "\<email> cannot sign in, and their devices stay signed in but cannot reach the server until you reactivate the account. Their share links stop opening until then. Their vaults, items and organizations stay as they are. To remove the devices, use Sign out everywhere." · Suspend, Suspending… | Ban, Block | The Suspend… dialog |
| Sign out \<name> everywhere? · "Every device of \<email> is signed out. They can sign in again with their master password and Secret Key." · Sign out everywhere, Signing out… | Log out all sessions, Kill sessions | The Sign out everywhere… dialog |
| Change the role of \<name> · Role on the Hisar server · "Admin: manages the Hisar server from this dashboard", "Member: uses the Hisar apps only" · Change role, Saving… | Promote, Demote, Grant admin | The Change role… dialog |
| Delete \<name>? · "The account is deleted with its vaults that have no other owner and their items, its access to other vaults, its organization memberships, devices, share links and invitations. Nobody can undo this. Hisar emails \<email> that an admin deleted it." · Type \<email> to confirm · Delete account, Deleting… | Remove user, Purge | The Delete account… dialog |
| "Enter your own Secret Key and master password to confirm it's you." · Your Secret Key, Your master password · Checking master password… | Re-enter credentials, Verify identity, Sudo | Change role… and Delete account… |
| "The Hisar server needs at least one admin." · "This account is suspended. Contact the admin of the Hisar server." (sign-in on the Mac, the iPhone, `hisar login` and the dashboard, only after the right master password; unlocking a device of a suspended account and every `hisar` command on it) | Last admin, Account disabled, Account locked | A refused change; signing in to or using a suspended account |
| "Your Hisar account \<email> was deleted by an admin of the Hisar server on \<date>." · "If you have questions, contact the admin of the Hisar server." | Your account was removed | The deletion email after an admin deleted the account |
| Invites · Invite to Hisar…, Email, Role: Member, Admin · "An admin can also sign in to this dashboard." · Create invite, Creating…, Cancel · Email, Role, Sent by, Sent, Expires (columns) · hisar-server invite (the sender of an operator's invite) · Resend, Revoke · No pending invites. | Invite user, Pending invitations, Delete, Cancel invite, Reissue | The Invites section |
| "Hisar emailed the invite to carol@example.com." · "Email is not set up on the server, so nobody was emailed. Copy the link and send it to carol@example.com yourself." · "The email was not sent: <the SMTP error>. Copy the link and send it to carol@example.com yourself." · Copy link, Copied, "Select the link and copy it." · "The link is shown only now. Resend the invite for a new one." · Done | Token, Invite code, Share | Invites, after Create invite or Resend |
| "An account with this email already exists." · "This invite no longer exists. It was used, revoked or has expired." · "Choose admin or member." | Duplicate, Not found, Invalid role | Invites errors |
| "Hisar · Set up the server" · Step 1 of 4 · Create the first admin · "This account manages the Hisar server from this dashboard. It is also a normal Hisar account for the apps." · Name, Email, Master password, Repeat master password · Create account, Creating account… | Register admin, Bootstrap, Onboarding wizard | `/admin/setup`, the first step |
| "This setup link is no longer valid. Use the link in the latest server log." | Invalid token, Invite expired | `/admin/setup`, for a used or replaced setup invite or a URL without one |
| "Open \<url>/admin/setup#\<token> to create the first admin." | Setup token, Bootstrap URL | The server log on a server without accounts |
| Save your Secret Key · Copy · Download Emergency Kit · I saved my Emergency Kit · Continue · "The Emergency Kit could not be created (…). Write down the Secret Key above." · I wrote down my Secret Key | Download PDF, Recovery kit | `/admin/setup`, the second step |
| "Your account was created, but the Personal vault could not be created (…). You can create a vault later from the Hisar apps. Save your Secret Key now." | Sign-up failed, Vault error | `/admin/setup`, the second step, when the Personal vault failed after the account exists |
| Check the server · "Fix every failed check before you continue. A warning can wait, and Overview keeps showing it." · Check again · "Fix \<check> first, then check again." | Health check, Preflight | `/admin/setup`, the third step |
| Choose who can invite people · Finish setup, Finishing… | Invite settings | `/admin/setup`, the last step |
| an admin on the Hisar server, admin, member (account roles) | administrator, superuser, root | Copy about server roles; say "on the Hisar server" where an organization admin could be meant |

## Help

| Use | Not |
|---|---|
| Help (Settings section on the Mac, row on the iPhone) | About & support, Feedback |
| Contact support, `support@tryhisar.com` · Copy address | — |
| Copy diagnostics: app version and build, OS version and device model, server URL, this device's ID. Diagnostics are optional and are not attached when opening a support message. | Anything secret, item names, other people's emails |

On the iPhone, **Contact support** opens a mailto message. **Copy address** remains available when no mail app can open it.

## Android

The Android app uses the iPhone's copy with these changes. Shared sentences from Go take the word "biometric" from the app (`BiometricName`), so Kotlin needs no table of replacements.

| Use | Not | Where |
|---|---|---|
| this device ("Sign out of Hisar on this device?", "…while Hisar is open and unlocked on this device.") | this iPhone | Everywhere |
| biometrics, biometric unlock ("Unlock with biometrics", "Approve with biometrics", "Biometric unlock is on", "Biometrics are not available, so Hisar checks your master password instead.") | Face ID, Touch ID, fingerprint | Lock screen, the offer after the new Secret Key, Settings → Security, the approval sheet, export |
| "\<Field> copied. It clears in about 2 minutes." · "Hisar locks after this long without activity. Copied values are cleared after about 2 minutes." · "One-time code copied. It clears in about 2 minutes." | "It clears in 90 seconds.", "…cleared after 90 seconds." (the Mac's and iPhone's copy) | Copy notices, Settings → Security footer, AutoFill. Android's clear alarm is inexact: measured on emulators, it lands 90 to about 160 seconds after the copy ([The iPhone app](../security/iphone-app.md)), so the copy never promises 90 seconds |
| Approve requests on my smart device (the Mac's setting; see Developer tools) | Approve requests on my iPhone | Mac Settings → SSH & Git |
| Save Emergency Kit · Print Emergency Kit · Share Emergency Kit · Save export · Share export · Emergency Kit saved · Open · Export saved | Save or print Emergency Kit, Save or share export | Settings; Android saves through the system's file creator, offers Open for a saved Emergency Kit, prints through its print dialog and shares through its share sheet |
| Open Settings (Settings → AutoFill before API 34, which opens the Settings app) | Open AutoFill & Passwords | Settings → AutoFill |
| Allow screenshots · "Off, screenshots, screen recordings and the app switcher show nothing of Hisar." | Block screenshots, Secure mode | Settings → Security (Android only) |
| Unlock Hisar · Sign in to Hisar · Search Hisar · "Fill a login for \<site>" · Always use for this app, Only this time · Turn on Hisar AutoFill | Unlock vault, Log in, Remember this app | AutoFill suggestions, the AutoFill screen, Settings → AutoFill |
| Autofill using another service (Chrome's own label, quoted as Chrome writes it) | AutoFill using another service | Settings → AutoFill, Chrome section |

## Linux desktop

| Use | Not | Where |
|---|---|---|
| fingerprint, fingerprint unlock ("Unlock with fingerprint", "Turn on fingerprint unlock", "Scan your finger to approve", "Try fingerprint again", "Fingerprint unlock is on", "Fingerprint not recognized. Try again, or use your master password.") | Touch ID, biometrics | Lock screen, the offer after the new Secret Key, Settings → Security, the approval window, export; the Mac keeps "Touch ID" |

## Style

- Plain sentences: no exclamation marks, no comma splices, and only claims the code keeps ("private keys never leave Hisar"; the command-line tool reads passwords and one-time codes but never private keys).
- Desktop prose errors capitalize the first character for iPhone parity. They also end in a period unless they already end in a period, question mark or exclamation mark. The final period is a desktop copy-style choice; the iPhone converter only capitalizes.
- Developer features lead; sharing with other people is described as person-to-person, never as family sharing.
- Sentence case for buttons, labels and menu items ("Copy one-time code"), title case only for product names (Secret Key, Emergency Kit, Touch ID). Generated action labels preserve user-authored custom field names and acronyms.
- An ellipsis (…) on an action that opens more input; "…" while busy ("Signing in…").
- Settings paths in prose: Settings, Security (in a sentence) or Settings → Security (in docs).

Next: [Hisar logo](./logo.md).
