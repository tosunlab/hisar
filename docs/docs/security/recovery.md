---
title: "Account recovery"
sidebar_label: "Account recovery"
description: "The Emergency Kit is the only way back into an account: there is no admin recovery."
---

# Account recovery

The Emergency Kit is the only way back into an account: there is no admin recovery.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

Signing in on a new device needs the email, server, Secret Key, and master password ([Login on a new device](./accounts.md#login-on-a-new-device)). The Emergency Kit ([Secret Key](./cryptography.md#secret-key)) preserves the first three.
There is no admin recovery, recovery link, or trusted-contact recovery. A security key that unlocks a device ([Security keys](./accounts.md#security-keys)) is not a recovery method either: it opens only that device's sealed copy, and only while the device is still signed in.

- **Lost Secret Key:** use the Emergency Kit or a separately recorded Secret Key. On a usable signed-in device, unlock with the master password and save another kit before signing out. The routes are Settings → Security on the Mac and Settings → Account → Secret Key and Emergency Kit on the phones. The CLI has `hisar emergency-kit`. A device that offers **Finish account setup** may resume its protected unfinished operation with the password chosen for it. A Secret Key that may have leaked is replaced from a signed-in device ([Changing the master password and replacing the Secret Key](./accounts.md#changing-credentials)).
- **Forgotten master password:** neither Hisar nor the server's admin can reset it, and the Emergency Kit does not replace it. If a device can still open Hisar, preserve the accessible items without signing out. If no device can unlock and the password cannot be found, items only that account can open cannot be recovered. Shared vaults remain accessible to their other members.
- Without a Secret Key, a usable signed-in device, or resumable protected unfinished setup, the account cannot be recovered.

The **Can't find your Secret Key?** help of the Mac, the iPhone, and Android is available from Sign in and the lock screen.
It explains these alternatives and limits without clearing entered credentials.

On the Mac, Settings → Security → Recovery also offers **Show Secret Key…**. It verifies the current master password
through the same account-unlock derivation as saving the kit, then returns the key and a sign-in QR code without writing
a PDF. Verification and delivery are bound to the same unlocked session. Leaving Recovery, locking, or changing accounts
clears the displayed key, QR code and pending response. **Copy Secret Key** uses the backend clipboard and its 90-second clearing.

On the iPhone and Android, Settings → Account → Secret Key and Emergency Kit uses one password-verified `ExportEmergencyKit` result for the key, PDF, and sign-in QR.
The QR says "Scan this with Hisar on your new device. Anyone with this code and your master password can open your vaults."
Copy and PDF delivery remain available. Closing the screen, lock, sign-out, or account change clears the result, and stale responses cannot restore it.
This is a phone-to-phone scanning option, not a claim that the Mac scans a live phone screen.

**Interrupted setup is distinct from forgotten-password recovery.** The operation journal ([Signup (new user, first device)](./accounts.md#signup)) reconciles a particular already-prepared signup or factor replacement; it cannot recover a forgotten password or bypass the independent Secret Key. Native default recovery needs the OS-wrapped operation key and password. Without that OS protection, restart needs the explicitly user-saved Emergency Kit as well as the password because no factor is persisted in the journal. The CLI exposes `hisar account pending list|resume|kit|acknowledge|discard`; discard is restricted to prepared operations for which no finish may have been sent.

On the Mac, the iPhone, and Android, **Finish account setup** handles records that need attention, not the installed account's ordinary owed kit.
A record names whether account creation or Secret Key replacement needs
finishing, followed by its email and server host. Kind-by-phase sentences describe what happened and what remains;
internal phase identifiers are never visible or spoken. **Continue** warns about an account switch only when it replaces
a different open account. **Cancel this setup** is available only before a remote finish may have been sent.
Entered recovery factors stay only in view memory through preparation, saving and confirmation for the same selected
record. Metadata refreshes do not clear them. Final acknowledgement, successful cancellation, closing the view, choosing
another record, lock, sign-out or an account change clears them. Only a coded password rejection clears the password after
a failed action; the entered Secret Keys stay. Every backend call still verifies the factors and enforces kit lifetimes.

**Admin recovery was removed.** Earlier versions let one admin hold a recovery keyset that every recoverable vault key was wrapped to, and recover other users' accounts with one-time links. Migration `00004_remove_recovery` deletes all of it: the tables `recovery_keyset`, `vault_recovery`, `recovery_tokens` and `account_recovery` and the column `vaults.recovery_opt_out`. Its down migration recreates only the empty structure; the deleted keyset, wrappings and pending recoveries cannot come back. The recovery endpoints are gone and answer 404. Older clients keep working: a 404 for the recovery keyset means "recovery is not set up" to them, so they stop wrapping vault keys to it.

Next: [Sync protocol](./sync.md).
