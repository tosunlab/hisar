---
title: "Share links"
description: "Send an item or a piece of text to anyone, even without a Hisar account, through an end-to-end encrypted link that expires."
---

# Share links

Send a login or a piece of text to someone who doesn't use Hisar, through a link that expires on its own.

A share link looks like `https://eu.tryhisar.com/s/<id>#<key>`. Hisar encrypts the content on your device; the key is the part after `#`, which browsers don't send to the server. Anyone with the whole link can open it, in any browser, until it expires or runs out of views.

## Create a share link

1. **In the Mac or Linux app:** right-click an item and choose **Share link…**. For text that isn't an item, open **Shared links** in the sidebar and choose **Share text…**. **Command line:** `hisar share-link "Wi-Fi"`, or `hisar share-link --text`. The iPhone app doesn't create share links yet.
2. Under **Fields to share**, pick what the link shows. The username and password are selected by default. SSH private keys, passkeys and one-time code secrets are never shared.
3. Choose when it **Expires after** (1 hour, 1 day, 7 days or 30 days) and how many **Views** it allows (1 to 100, or unlimited until it expires).
4. Optional: turn on **Require a passphrase**, of at least 8 characters. Then both the link and the passphrase are needed: send the passphrase another way than the link, such as by phone.
5. Choose **Create link**, then **Copy**, and send it.

The link holds a copy of the fields as they were when you created it: editing the item later doesn't change it.

## Manage your links

- **Shared links** in the Mac's sidebar lists your live links and what each shares, with **Copy link**, **Revoke link** and, for an item, **Open source item**. `hisar share-links` lists them too, and `hisar share-link revoke <id>` revokes one.
- A link stops opening when it expires or reaches its view limit.
- Deleting the item or its vault doesn't revoke its links: they are separate copies. Revoke them in **Shared links** or with `hisar share-link revoke`.

## What to keep in mind

- **The link is the secret.** Anyone who gets the whole link, for example from a chat log, can open it until it expires. Use a short expiry, a view limit of 1, and a passphrase for anything important.
- **You trust the page.** The recipient's browser decrypts the link with the page the Hisar server serves. A compromised server could change that page to capture what it decrypts; see [How Hisar protects your data](../security/how-hisar-protects-your-data.md#known-limits).
- **Change what you no longer want them to know.** Revoking a link stops new views, not what someone already saw or copied.

How the link is encrypted, and what the server stores: [Sharing vaults and share links](../security/sharing.md#share-links).

Next: [Organizations and teams](./organizations.md).
