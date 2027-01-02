---
title: "Raycast"
description: "Search Hisar, copy and paste passwords and one-time codes, and generate passwords from Raycast on the Mac."
---

# Raycast

Search your vaults, copy or paste usernames, passwords and one-time codes, and generate passwords without leaving [Raycast](https://www.raycast.com).

The Hisar extension for Raycast talks to the running Hisar app on your Mac, the same way `hisar` does. It isn't in the Raycast Store yet: install it in Raycast's development mode from the repository.

## Install

You need the Hisar app with **Settings → Developer tools → Let the command-line tool use Hisar** on, Node 24, and a clone of [the repository](https://github.com/tosunlab/hisar).

```sh
cd raycast
npm ci
npm run dev      # registers "Hisar" in Raycast; it stays installed after you stop it with Ctrl-C
```

## Commands

| Command | What it does |
|---|---|
| **Search Hisar** | Search every vault; copy or paste the username, password or one-time code, open or edit the item in Hisar, or share it |
| **My Vaults** | Browse by vault |
| **One-Time Codes** | The logins with a one-time code, with the current code |
| **Generate Password** | A password, quickly or with options |
| **Lock Hisar** | Lock the app |

## Approve Raycast once

The first search after Hisar unlocks opens Hisar's approval window: "Raycast wants to search Hisar and copy or paste passwords and one-time codes". Approve with Touch ID, your master password or your iPhone. The approval lasts until Hisar locks. **Settings → Developer tools → Launchers** lists approved apps, with **Revoke**.

- Copies come from Hisar itself: they are cleared after 90 seconds and kept out of clipboard managers' history.
- **Paste** reads the value into Raycast for that one paste.
- **Share Item…** creates a [share link](../everyday/share-links.md), and asks in Hisar every time.
- **Open in Hisar** brings Hisar's window forward on the item.

The extension's preferences choose the actions of Return and ⌘↩, whether Raycast closes after a copy, and the socket, `~/.hisar/cli.sock` by default.

Next: [CLI reference](./cli-reference.md).
