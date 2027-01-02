---
title: "Hosted or self-hosted?"
description: "Choose between the hosted server at eu.tryhisar.com and running hisar-server yourself."
---

# Hosted or self-hosted?

Decide whether to use the hosted Hisar server or run your own, and what running your own involves.

Every Hisar app works with any Hisar server: the hosted one at `eu.tryhisar.com` is the default, and **Use a different server…** on the sign-in screen points an app at yours. End-to-end encryption is the same either way: the server stores what your devices encrypted, and never gets a key that opens a vault.

## What changes when you host it

| | Hosted (`eu.tryhisar.com`) | Self-hosted |
|---|---|---|
| Setup | None | A Linux host with Docker Compose, a domain, TLS through your reverse proxy |
| Who runs the server | Hisar | You: upgrades, backups, monitoring |
| Who sees the metadata | Hisar: account emails, who shares with whom, devices, IP addresses ([what the server sees](../security/how-hisar-protects-your-data.md#what-is-stored-where)) | You, and whoever can reach your host and backups |
| Sign-up | Needs an invitation, unless the server says otherwise | Your choice: by invitation (from anyone with an account, or from admins only), or open to anyone who knows the address |
| Email | Sent by the server | Your SMTP provider, optional |
| iPhone notifications | Through Hisar's push relay | Through Hisar's push relay by default, or off |
| Admin dashboard | Hisar's | Yours, at `https://<your domain>/admin` |

## What self-hosting doesn't change

- **Your vaults stay end-to-end encrypted.** Being the server's admin gives you no way to read anyone's items, reset a master password or recover an account.
- **You still depend on the apps you install.** The apps come from Hisar's GitHub Releases. Your server relays the Mac app's updates, but can't change them: each update is signed, and the app checks the signature.
- **Your server serves two web pages that handle secrets**: the admin dashboard and the share-link page. Whoever controls the server controls those pages. See [Hardening](./hardening.md).

## What you need

- A Linux host (amd64 or arm64) with Docker and Docker Compose, reachable from your devices over HTTPS.
- A domain, and a TLS certificate through a reverse proxy such as nginx.
- Backups of the database and of one secrets file, kept together.
- Optional: an SMTP account for invitations and sharing emails.

One `hisar-server` process serves one database; run exactly one replica.

Next: [Install with Docker Compose](./install.md).
