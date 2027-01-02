---
title: "Hardening"
description: "Keep a self-hosted Hisar server, its logs, backups and the pages it serves safe."
---

# Hardening

Protect the parts of a self-hosted server that end-to-end encryption doesn't: the host, the metadata, the backups and the two web pages the server serves.

A stolen database or backup doesn't open anyone's vaults. But the server holds plaintext metadata (who has an account, who shares with whom, devices, IP addresses), and it serves web pages that handle secrets. These steps protect both.

## Network

- **Only the proxy reaches the server.** `compose.yaml` binds `hisar-server` to `127.0.0.1`. With `HISAR_TRUST_PROXY=true`, the server believes `X-Forwarded-For`, and rate-limits by its last entry, so anything else that reaches the port could choose the address it is limited by.
- **HTTPS only.** Use a current TLS configuration and redirect HTTP to HTTPS; the provided `nginx.conf` does. The apps sign in only over `https://`, except to local addresses.
- **One process per database.** Rate limits, phone approvals, pending sign-ins and the event streams live in one process: a second replica would neither see nor notify the first one's clients.
- Run `bash scripts/test-nginx.sh` from the repository to check the nginx configuration in a container.

## Logs

- The provided nginx `hisar` log format logs paths without query strings, and only the route of `/invite/…`, `/s/…` and `/api/v1/public/share-links/…`, so invite codes, share link IDs and sign-in email addresses stay out of the access log. Keep it when you change the configuration.
- nginx's error log still names the whole request when it can't reach the server: keep it as private as the database.
- Failed emails are logged without the recipient's address.

## Files and backups

- Keep `.env`, `hisar.env` and `db_password.txt` readable only by the deploying user (`chmod 600`).
- Treat the database dump and `hisar-secrets.json` as sensitive: together they expose the metadata and the SMTP password. Encrypt backups before they leave the host, as [Backups](./backups.md) shows.
- Prefer the `HISAR_SMTP_*` variables if you don't want the SMTP password in the database at all.

## Accounts and sign-up

- Keep **Anyone can sign up** off unless you want an open server; invitations are the default.
- Choose **Admins only** under **Who can invite people** for a closed server.
- Keep the number of admin accounts small. Admins can't read vaults, but they can suspend and delete accounts.
- Set minimum app versions in **Settings → App versions** after a security release of an app.
- Review the **Audit log** for unexpected sign-ins, suspensions and role changes.

## The pages your server serves

Two web pages come from your server and handle secrets in the browser:

- **The admin dashboard** at `/admin`, where admins type their Secret Key and master password.
- **The share-link page** at `/s/…`, which reads a link's key from the URL and decrypts the shared item.

A compromised live server could change either page to capture what it handles. Database theft alone can't. So protect the host itself: keep the OS and Docker updated, limit who can log in to it, and pin and verify the server image. Admins who want to reduce the risk can sign in to the dashboard only when they need it.

## Updates

- Watch [server releases](https://github.com/tosunlab/hisar/releases?q=server&expanded=true); Overview also says when a newer one is published.
- Pin `HISAR_VERSION` and upgrade deliberately, after a backup.
- Releases carry GitHub artifact attestations for the image digests: [Verify release artifacts](../contribute/ci-and-releases.md#verify-release-artifacts).

What the server stores, its rate limits and its other defenses: [The server](../security/server.md#hardening).

Next: [How Hisar protects your data](../security/how-hisar-protects-your-data.md).
