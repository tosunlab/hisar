---
title: "How Hisar protects your data"
description: "A plain-language overview of Hisar's security: where your data is stored, who is trusted with what, and the known limits."
---

# How Hisar protects your data

A plain-language overview of what Hisar encrypts, where your data lives, who is trusted with what, and what Hisar can't protect you from.

The pages after this one are the technical design: the exact formats, protocols and decisions. This page is the version to read first.

## The idea

Hisar is end-to-end encrypted: your devices encrypt your items before they leave, and only your devices, and the devices of the people you share with, can decrypt them. The server stores ciphertext and passes it between devices. It never receives a key that opens a vault.

Two secrets protect your account:

- **Your master password**, which you remember. Hisar never sends it anywhere, not even to the server when you sign in: sign-in uses OPAQUE, a protocol that proves you know the password without revealing it.
- **Your Secret Key**, 128 random bits created on your first device. It stays in each device's keychain and on your Emergency Kit. The server never receives it.

Your devices combine the two into the key that opens your **keyset**: your personal keys. The keyset opens a **vault key** for each vault you can use, and vault keys open items. Someone who copies the server's database gets neither secret, so they would have to guess your master password and your 128-bit Secret Key together, which isn't feasible.

## What is stored where

| Where | What it holds | Protected by |
|---|---|---|
| **Your devices** | Your Secret Key in the OS keychain; an encrypted copy of the vaults the device has downloaded; settings | The OS keychain and disk encryption; the copy is encrypted like on the server |
| **Your memory and Emergency Kit** | Your master password (memory), your Secret Key, email and server (the kit) | You |
| **The server** | Encrypted items, attachments, vault names and favorites; your encrypted keyset; your public keys | Encryption with keys only devices have |
| **The server, in plaintext** | Your name and email; the emails you invite or share with; who can open which vault; organization and team names and members; item and vault counts, sizes and change times; devices, sign-in times and IP addresses; the audit log | Access to the server and its backups |
| **Third parties** | Push services see the kind and timing of a notification (Hisar's push relay and Apple); websites see your device fetch their icon (can be turned off); Have I Been Pwned sees 5 characters of a password hash if you turn on the breach check | What each sees is limited by design |

Item titles, usernames, websites and notes are encrypted like passwords: the server doesn't know which sites you have accounts on.

## Who is trusted with what

| Actor | Trusted with | Must not reach |
|---|---|---|
| **You** | Your master password and Emergency Kit | — |
| **Your unlocked device and its OS** | Everything in the vaults it opens, while unlocked | Vaults of accounts it isn't signed in to |
| **The Hisar apps** (from GitHub Releases, signed) | Your decrypted items while unlocked | Sending your master password, Secret Key or vault keys to the server |
| **The Hisar server and its operator** | Storing ciphertext, metadata, delivering invitations | Your master password, Secret Key, vault keys and item contents |
| **Someone with a database dump or backup** | Nothing | Item contents, titles and vault names; a practical way to guess your credentials |
| **A network attacker** | Nothing | Anything: TLS and OPAQUE protect sign-in and sync |
| **People you share a vault with** | That vault's items, with their role | Your other vaults; whether an email has a Hisar account |
| **Organization admins** | Who is in the organization and its teams | Vault keys, by being admin |
| **Coding agents and other apps on your computer** | What you approve: a command run with named secrets, a sign-in | Vaults you didn't make available to agents; values you didn't approve |
| **The browser extension** | Filling and saving items in pages you use, while Hisar is unlocked | SSH private keys, passkeys' private keys, your keys |
| **Push relay and Apple** | Delivering a notification's kind | Vault contents, approval details, your account |

## How the pieces keep it that way

- **Sharing.** Your app encrypts a vault key for each member's public key. The first time you share with someone, your app remembers their key and refuses if it later changes; comparing the 16-digit **security code** in person proves the server didn't substitute a key. Removing someone makes your app encrypt the vault again with a new key.
- **Sync.** Every record is authenticated, so the server can't change one or move it to another vault or item without detection. Devices also refuse a server that rolls the sync counter back.
- **Approvals.** The SSH agent, the command-line tool, coding agents and other apps get secrets only after you approve with Touch ID, Face ID, a fingerprint, your master password or your iPhone, never a click alone.
- **Local protection.** Hisar locks after the idle time you choose, clears copied values after 90 seconds, and keeps copies out of clipboard managers' history.
- **Recovery without a back door.** There is no admin recovery, password reset or recovery email. That is why nobody can open your vaults by attacking the server, and why your Emergency Kit matters.
- **One implementation.** The cryptography is one Go library, used by every app, with frozen test vectors for every format. It uses standard primitives only: Argon2id, HKDF-SHA256, XChaCha20-Poly1305, HPKE with a hybrid post-quantum key exchange (ML-KEM-768 with X25519), Ed25519 and OPAQUE.

## Known limits

No security design protects against everything. These are the limits Hisar documents rather than hides:

- **A compromised device.** Malware on an unlocked device can read what Hisar shows and what you type. Auto-lock shortens the window; nothing closes it.
- **A compromised live server can change the pages it serves.** The admin dashboard and the share-link page are web pages served by the server. A server under an attacker's control could change them to capture an admin's credentials or a share link's contents. It can't change the native apps.
- **A compromised server can misreport who is who.** It could claim that an invitation was accepted by someone else, or add an account to a team, so that owners' apps deliver a vault key to it. Key pinning and comparing security codes detect a changed key; an organization's members see every roster change, and the audit log records it.
- **A compromised server can withhold or replay.** Devices detect a rolled-back sync counter, but not a server that hides newer changes or replays old ones consistently.
- **Metadata is visible to the server.** See the table above: who you share with, when and from where you sign in.
- **Removing someone doesn't remove what they saw.** People removed from a vault keep copies their devices downloaded. Change the secrets they should no longer know.
- **Approved commands get real secrets.** A command you let run with secrets can send them anywhere; masking its output catches accidents, not intent.
- **Agent sign-in types into a real browser.** Page scripts, screenshots and recordings can still see what Hisar enters.
- **Forgetting your master password loses your data.** Hisar can't reset it, by design.
- **The hosted server's operator is trusted with availability and metadata**, and self-hosting moves that trust to you.

## Read on

- [Threat model](./threat-model.md): the adversaries, what each can do, and the metadata the server sees.
- [Cryptography and keys](./cryptography.md): the primitives and the key hierarchy.
- [Accounts and devices](./accounts.md), [Sync](./sync.md), [The server](./server.md): the protocols.
- [Decisions](./decisions.md): the choices made, with the reasons.
- [Report a vulnerability](./vulnerability-disclosure.md).

Next: [Threat model](./threat-model.md).
