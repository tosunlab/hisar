---
title: "Decisions"
sidebar_label: "Decisions"
description: "The design questions Hisar settled, each with its decision and the reason."
---

# Decisions

The design questions Hisar settled, each with its decision and the reason.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

| # | Question | Decision |
|---|---|---|
| 1 | Argon2id parameters | t=24, m=64 MiB, p=4 (≈ 270 ms on M2 Pro); re-check on phones in Phase 4. Target ≈ 0.5–1 s on the slowest device |
| 2 | Wails version | v3, pinned beta (`v3.0.0-beta.23`; no stable v3 exists yet). Upgrade deliberately, one beta at a time, with the macOS and Linux CI builds as the gate |
| 3 | Server domain | `eu.tryhisar.com`, public: API, invite and share links, and hosted privacy policy. `tryhisar.com` serves the website, app privacy overview and `/contact` support page |
| 4 | Account recovery | Emergency Kit only ([Account recovery](./recovery.md)). Admin recovery was removed; a forgotten master password is unrecoverable |
| 5 | Item history retention | 90 days |
| 6 | Fingerprint check ([Public key authenticity](./accounts.md#public-key-authenticity)) | Optional: a 16-hex-digit security code per person, shown in the desktop app's sharing panel and Settings → People. Key pinning and key-change refusals are always on |
| 7 | Apple Developer Program membership (code signing and notarization; required for biometric Keychain items and Gatekeeper) | Team 589NVZWDWZ signs and notarizes desktop releases with Developer ID ([Automatic updates (macOS)](./desktop-app.md#automatic-updates)). The biometric implementation and build wiring now require a matching macOS Developer ID provisioning profile with a keychain access group ([Unlock (known device)](./accounts.md#unlock)). Profile installation and signed Touch ID hardware verification remain external prerequisites. Universal links remain separate work |
| 8 | Product model | A hosted service, not one family per server: person-to-person sharing by email that the recipient accepts, no account enumeration, invites emailed by the server over SMTP, sign-up stays invite-only. Any user may create an organization and share vaults through its teams ([Organizations, teams and organization vaults](./organizations.md)); organization and team names are visible to the server. Admins manage the server from the admin dashboard at `/admin` ([Invites](./accounts.md#invites)), never from the apps. Account recovery is only through the Emergency Kit ([Account recovery](./recovery.md)) |
| 9 | Favorites: per item for everyone in the vault, or per user | Per user, synced across the user's devices and end-to-end encrypted in the account preferences record ([Favorites (the account preferences record)](./items.md#favorites)): starring a shared item must not change other people's sidebars, and a device-only list would not carry from the Mac to the iPhone |
| 10 | Organization vault keys: a team keypair (wrapped to each member, vault keys wrapped to the team) or per-member wraps | Per-member wraps, as for every vault ([Vault keys](./cryptography.md#vault-keys), [Organizations, teams and organization vaults](./organizations.md)): no new primitive, label or trust root, unlock and sync unchanged; adding a member needs an owner's app to wrap each vault key, removing one rotates each vault. Admins manage rosters only and get no key by being admins |

Next: [Report a vulnerability](./vulnerability-disclosure.md).
