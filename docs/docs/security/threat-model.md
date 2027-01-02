---
title: "Threat model"
sidebar_label: "Threat model"
description: "What Hisar protects, from whom, and what the server can still see."
---

# Threat model

What Hisar protects, from whom, and what the server can still see.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

## Assets {#assets}

Item contents (passwords, notes, TOTP seeds, passkeys, attachments), item metadata (titles, URLs), vault names, and the users' master passwords and Secret Keys.

## Adversaries and expected outcome {#adversaries}

| Adversary | Capability | Expected outcome |
|---|---|---|
| Network attacker | Reads/modifies traffic | TLS + OPAQUE: learns nothing, cannot impersonate either side |
| Server breach (DB dump) | Full copy of DB and database backups | Encrypted item contents, titles, URLs and vault names, plus plaintext account, sharing, organization, device and audit metadata ([Accepted metadata leakage](#accepted-metadata-leakage)) and instance settings ([Hardening](./server.md#hardening)). The dump alone does not supply vault decryption keys. An absent random Secret Key adds 128 bits of resistance to offline credential guessing |
| Malicious/compromised server (live) | Arbitrary responses and server-served browser code | Cannot directly open or fabricate authenticated vault ciphertext without a vault key, but AEAD does not prove freshness or completeness ([Sequence rollback checks and their limits](./sync.md#sequence-rollback-checks)). A changed admin page can capture factors entered there; a changed share-link page can capture the fragment key, passphrase and plaintext ([Invites](./accounts.md#invites), [Share links](./sharing.md#share-links)). Can substitute public keys during sharing (mitigated by fingerprint verification, [Public key authenticity](./accounts.md#public-key-authenticity)). Can claim an invitation was accepted ([Sharing a vault by email](./sharing.md#sharing-by-email)) or an account is in a team ([Organizations, teams and organization vaults](./organizations.md)), so that owners' apps wrap vault keys to an account it controls: apps trust the server's records of who accepted and who is in which team, and only pin and show the keys they wrap to |
| Stolen locked device | Disk image | Needs master password; Secret Key on disk alone is not enough |
| Stolen unlocked device / local malware | Memory, keystrokes | Out of scope. Minimised by auto-lock and short key lifetime |
| Phishing site | Lures user to another host | Login matching uses the registrable domain by default, with scheme and port checks. Exact-host matching is optional, not exact-origin matching ([The browser extension](./browser-extension.md)). Sibling hosts can match, and manual selection of another login is not phishing protection |
| Another user | Legit account | Sees only vaults shared with them or given to their teams, and only the people they share a vault with, who invited them, or who are in an organization with them ([Sharing a vault by email](./sharing.md#sharing-by-email), [Organizations, teams and organization vaults](./organizations.md)). Cannot learn whether an email has an account. An organization admin manages its rosters and gets no vault key for that; an admin who adds themselves to a team gets its vaults like any member, a roster change every member of the organization sees and the audit log records |

The ciphertext authentication boundary is in [`crypt.OpenItemPart`](https://github.com/tosunlab/hisar/blob/main/core/crypt/item.go). The browser trust boundaries are visible in the admin's [`callHisar`](https://github.com/tosunlab/hisar/blob/main/admin/src/bridge/worker.ts) and the share page's [fragment-key and decryption code](https://github.com/tosunlab/hisar/blob/main/server/internal/api/sharelinkpage/page.js). Database theft does not by itself replace those pages. A live server compromise can.

## Accepted metadata leakage {#accepted-metadata-leakage}

The server sees account names and emails, the emails people invite or share with, which users can access which vaults, item IDs and revisions, deletion flags, number of items per vault, ciphertext sizes, timestamps, device names and platforms, and audit events with IP addresses. Item titles, URLs and vault names are encrypted. Organizations and teams have plaintext names, rosters, roles, invited emails and vault assignments. These fields are defined in the [base schema](https://github.com/tosunlab/hisar/blob/main/server/internal/store/migrations/00001_init.sql), [share-invitation schema](https://github.com/tosunlab/hisar/blob/main/server/internal/store/migrations/00003_share_invitations.sql) and [organization schema](https://github.com/tosunlab/hisar/blob/main/server/internal/store/migrations/00008_organizations.sql).

For service accounts ([Service accounts (machine tokens for CI)](./service-accounts.md)), the server sees who created them, their expiry and last use, which vaults each can read, and the times and IP addresses of their sign-ins; not their names, tokens or keys.

For attachments ([Attachments](./items.md#attachments)), the server sees which item each file belongs to, its size (the plaintext size follows from the sealed size), when it was added and removed, and who added it; not its name, type or content.

For favorites ([Favorites (the account preferences record)](./items.md#favorites)), the server sees that an account saved its preferences record, when and how large it is, not which items are starred. For share links ([Share links](./sharing.md#share-links)), the stored record exposes the creator, size, expiry, view limit, views and passphrase parameters, not the shared plaintext or link key. That storage property does not protect keys from a malicious serving page ([Adversaries and expected outcome](#adversaries)). Website icons ([Items](./items.md#items)) are fetched by each device from the website itself, so the websites see the device's IP address asking for their icon. Settings → Appearance turns that off. Password health's breach check ([Items](./items.md#items)), off by default, sends the first five hex characters of each password's SHA-1 to haveibeenpwned.com, which with Cloudflare sees the device's IP address and those prefixes, not the passwords.

Push notifications ([Push notifications](./server.md#push-notifications)) expose their kind (approval, security or sharing), delivery timing and size to delivery providers, but not vault contents. For an iPhone, the server stores a relay handle and requested kinds, not the APNs token. Hisar's relay and Apple process that token and the notification kind; optional sharing details are encrypted to the phone. Relay bodies do not identify the account, but the relay and proxy still process network metadata. For Android, the server stores the chosen UnifiedPush endpoint and subscription keys and sends encrypted Web Push directly. The body is encrypted, but the HTTP `Topic` header exposes the notification kind to the distributor. These notifications do not use Firebase. Turning off all kinds removes the server registration once the update succeeds, not the OS token or distributor registration.

## Goals and non-goals {#goals-and-non-goals}

**Goals**

- End-to-end encrypted password manager for developers, run as a hosted service (`eu.tryhisar.com`): one server binary + Postgres.
- Person-to-person sharing by email: anyone can share a vault they own with anyone else, and nobody can list the accounts on the server.
- Encrypted vault payloads. Normal client protocols do not send the master password, the Secret Key or vault decryption keys to the server. Plaintext metadata is listed in [Accepted metadata leakage](#accepted-metadata-leakage). Server-served browser code has a different trust boundary ([Adversaries and expected outcome](#adversaries)).
- Offline-first native clients keep an encrypted copy of records they have synced. Offline reads and exports use that subset, which can be stale or incomplete ([The desktop app](./desktop-app.md), [Export](./import-and-export.md#export)).
- Shared vaults between people. Signing in from an Emergency Kit still requires the master password ([Account recovery](./recovery.md)). Replacing credentials is not recovery from a compromised old keyset ([Changing the master password and replacing the Secret Key](./accounts.md#changing-credentials)).
- An admin dashboard on every server at `/admin` ([Invites](./accounts.md#invites)). Its normal API offers no vault-content reader, password reset or recovery bypass. Its browser code handles admin factors and is served by the server, so users must trust that code when entering them.
- Clients: desktop (first), browser extension, mobile (iPhone and Android), CLI.
- One implementation of the crypto, written in Go, shared by all clients.

**Non-goals (for now)**

- Billing, SSO/SCIM, enterprise policy. Organizations and teams exist ([Organizations, teams and organization vaults](./organizations.md)), without any of these.
- Protecting an unlocked device from local malware (out of scope for every password manager).
- Hiding metadata from the server completely (see [Accepted metadata leakage](#accepted-metadata-leakage)).

Next: [Cryptography and keys](./cryptography.md).
