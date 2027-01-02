---
title: "What is Hisar"
description: "What Hisar keeps, how end-to-end encryption works in it, what the server can and can't see, and where it runs."
---

# What is Hisar

What Hisar keeps for you, what end-to-end encrypted means here, and which apps and servers you can use.

Hisar keeps your passwords, passkeys, one-time codes, SSH keys, API secrets, cards, identities and notes in **vaults**. It is built for people who work in a terminal: the desktop app is also your SSH agent, `hisar run` gives secrets to commands without writing them to disk, and coding agents can use secrets you approve without seeing them.

## End-to-end encrypted, in one paragraph

Your items are encrypted on your devices before anything is sent. The keys come from two things only you have: your **master password**, which you remember, and your **Secret Key**, a random key Hisar creates on your first device and keeps in that device's keychain. The server stores the encrypted items and passes them between your devices and the people you share with; it never receives your master password, your Secret Key or a key that opens a vault. Nobody can reset your master password for you, Hisar included. That is why your [Emergency Kit](./create-your-account.mdx#your-emergency-kit) matters.

## What the server can and can't see

| The server can't see | The server can see |
|---|---|
| Item contents: passwords, notes, one-time code secrets, passkeys, SSH private keys, attachments | Your name and email address, and the emails you invite or share with |
| Item titles, websites and vault names | Who can open which vault, and the names and members of organizations and teams |
| Your master password and Secret Key | How many items a vault has, their sizes, and when they change |
| Which items you starred as favorites | Your devices, when they sign in, and their IP addresses |

[How Hisar protects your data](../security/how-hisar-protects-your-data.md) explains this in more detail, including what a compromised server could still do.

## Hosted or self-hosted

- **Hosted:** create your account on `eu.tryhisar.com`, the default server in every app.
- **Self-hosted:** run `hisar-server` and Postgres with Docker Compose on your own machine, and choose **Use a different server…** when you sign in. See [Hosted or self-hosted?](../self-host/hosted-or-self-hosted.md).

The apps work the same with either.

## Platforms

| App | What it does |
|---|---|
| **Mac** | The full app: vaults, sharing, the SSH agent, approvals, Touch ID, the browser bridge and the `hisar` command-line tool. It updates itself. |
| **Linux** | The same app as on the Mac, as a `.deb`, `.rpm`, AppImage or Flatpak. |
| **iPhone** | Vaults, AutoFill for passwords, passkeys and one-time codes, Face ID, and approving your Mac's requests. |
| **Browser extension** | Fills and saves logins, passkeys, cards, identities and addresses in Chromium browsers and Firefox. It needs the desktop app. |
| **Command-line tool** | `hisar` on macOS, Linux and Windows: through the desktop app, or on its own on servers and in CI. |

Next: [Create your account](./create-your-account.mdx).
