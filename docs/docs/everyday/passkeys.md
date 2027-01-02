---
title: "Passkeys"
description: "Create and use passkeys with Hisar in your browser and on your iPhone, and move passkeys from another manager."
---

# Passkeys

Save passkeys in Hisar and sign in with them in your browser and on your iPhone; they sync to your devices like any other item.

A passkey is stored in a **login** item, next to its username and password, and is synced end-to-end encrypted. Its private key never leaves Hisar: the browser extension and the apps ask Hisar to sign, and Hisar confirms each use with you.

## In the browser

The [browser extension](/get-started/install/?platform=browser) answers websites' passkey requests while the desktop app runs and the browser is paired.

**Create a passkey**

1. On the website, choose to create a passkey (often in its security settings).
2. Hisar's prompt opens at the top right of the page: **Save passkey** for that user name and site. Choose an existing login for the site, or **New login**.
3. Confirm. When the website asks for verification, Hisar checks with Touch ID or your master password.

**Sign in with a passkey**

1. Choose the website's passkey sign-in, or focus a username field that offers passkeys.
2. Hisar lists its passkeys for that site. Choose one and confirm.

If Hisar is locked, the prompt shows **Unlock Hisar** and continues after you unlock. **Use another device or browser** hands the request back to the browser, for a passkey on your phone or a security key. When Hisar has no passkey for the site, or isn't running, the browser handles the request as if Hisar weren't there.

## On the iPhone

With Hisar AutoFill turned on (**Settings → AutoFill**), Hisar is a passkey provider for Safari and apps.

- **Create:** when a site or app offers to save a passkey, choose Hisar. **Save passkey** shows the user name and site; choose a login for it, or **New login**.
- **Sign in:** choose the Hisar passkey that iOS suggests, and confirm with Face ID.

## See and delete passkeys

An item's view lists its passkeys with the site, user name and when each was created. **Delete** removes one after a confirmation; you can then no longer sign in to that site with it, so make sure you have another way to sign in first. The item editor doesn't change passkeys, and **Duplicate** leaves them out.

## Move passkeys from another manager

Most export files don't include passkeys; 1Password's `.1pux` and CSV leave them out. On the iPhone, a manager that supports Credential Exchange sends them directly: see [Move from another manager](../get-started/move-from-another-manager.mdx). Keep the old manager until you have checked that your passkeys work from Hisar.

How the authenticator works, which origins it accepts and what it signs: [Passkeys (WebAuthn)](../security/passkeys.md).

Next: [One-time codes](./one-time-codes.md).
