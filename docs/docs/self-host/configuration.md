---
title: "Configuration reference"
description: "Every HISAR_* variable hisar-server reads, the instance settings admins change in the dashboard, and which wins."
---

# Configuration reference

Every setting of `hisar-server`: the `HISAR_*` environment variables, and the instance settings admins change in the dashboard without a restart.

## Where settings come from

- **Instance settings** live in the database and are edited in the [admin dashboard](./admin-dashboard.md) under **Settings**: Email, Sign-up, App versions, Security and Push notifications. A save applies at once.
- **Environment variables** configure the process. Some also override an instance setting and lock its field in the dashboard: any `HISAR_SMTP_*` variable locks all of Email. An empty value leaves the field to the dashboard.

With the Compose files from `deploy/`:

- `.env` holds the variables `compose.yaml` reads: `HISAR_DOMAIN`, `HISAR_IMAGE`, `HISAR_VERSION`, `HISAR_PORT`, and the ones it passes to the server under `environment:` (the `HISAR_SMTP_*`, `HISAR_MINIMUM_VERSION_*`, `HISAR_AUTH_BURST` and `HISAR_DESKTOP_UPDATE_GITHUB_*` variables).
- `hisar.env` is passed to the server as a whole: put any other server variable there, such as `HISAR_OPEN_REGISTRATION` or `HISAR_PUSH_RELAY_URL`.

After changing either file: `chmod 600 .env hisar.env && docker compose up -d`.

## Compose variables

| Variable | Meaning | Default |
|---|---|---|
| `HISAR_DOMAIN` | The domain nginx serves Hisar at; `compose.yaml` sets `HISAR_PUBLIC_URL` to `https://<domain>` | required |
| `HISAR_IMAGE` | The server image, without a tag | `ghcr.io/tosunlab/hisar-server` |
| `HISAR_VERSION` | The image tag; pin a release | `latest` |
| `HISAR_PORT` | The localhost port nginx proxies to | `8080` |

## Server variables

| Variable | Meaning | Default |
|---|---|---|
| `HISAR_DATABASE_URL` | Postgres connection string | required (`hisar.env` sets it) |
| `HISAR_ADDR` | Listen address | `:8080` |
| `HISAR_PUBLIC_URL` | The public base URL; apps, invite links, share links and the admin dashboard use it | `https://eu.tryhisar.com` (Compose: from `HISAR_DOMAIN`) |
| `HISAR_SECRETS_FILE` | The server secrets file, created only for an empty, uninitialized database | `hisar-secrets.json` (image: `/data/hisar-secrets.json`) |
| `HISAR_TRUST_PROXY` | Trust `X-Forwarded-For` from the reverse proxy; only when nothing but the proxy reaches the server | `false` (Compose: `true`) |
| `HISAR_AUTO_MIGRATE` | Apply pending database migrations on start | `true` |
| `HISAR_AUTH_PENDING_CAPACITY` | How many sign-ins may be in progress at once | built in |
| `HISAR_LIMITER_KEY_CAPACITY` | How many rate-limit buckets one limiter keeps | built in |
| `HISAR_LIMITER_TOTAL_CAPACITY` | How many rate-limit buckets all limiters keep together | built in |
| `HISAR_DESKTOP_UPDATE_GITHUB_REPOSITORY` | The `owner/name` whose `desktop-<version>` and `server-<version>` releases the server relays as Mac app updates and reports on Overview; `off` turns both off | `tosunlab/hisar` |
| `HISAR_DESKTOP_UPDATE_GITHUB_TOKEN` | A read-only GitHub token (Contents: read), needed while that repository is private | none |
| `HISAR_DESKTOP_UPDATE_GITHUB_API_URL` | The GitHub API base URL | `https://api.github.com` |

## Variables that override instance settings

| Variable | Dashboard setting | Default |
|---|---|---|
| `HISAR_SMTP_HOST` | Settings → Email → SMTP host | none: email off |
| `HISAR_SMTP_PORT` | Port; 465 for implicit TLS, any other port must offer STARTTLS | `587` |
| `HISAR_SMTP_USERNAME` | Username | none |
| `HISAR_SMTP_PASSWORD` | Password; needed with a username | none |
| `HISAR_SMTP_FROM` | Sender, such as `Hisar <noreply@example.com>`; needed with a host | none |
| `HISAR_OPEN_REGISTRATION` | Settings → Sign-up → Anyone can sign up (`true` or `false`) | `false` |
| `HISAR_MINIMUM_VERSION_DESKTOP_MACOS` | Settings → App versions → Mac app | no minimum |
| `HISAR_MINIMUM_VERSION_IOS` | iPhone app | no minimum |
| `HISAR_MINIMUM_VERSION_ANDROID` | Android app | no minimum |
| `HISAR_MINIMUM_VERSION_CLI` | Command-line tool | no minimum |
| `HISAR_MINIMUM_VERSION_EXTENSION` | Browser extension | no minimum |
| `HISAR_AUTH_BURST` | Settings → Security → Auth burst: sign-in requests per IP address before they are limited to one per 6 seconds | `10` |
| `HISAR_PUSH_RELAY_URL` | Settings → Push notifications → the relay; `off` turns notifications off | `https://push.tryhisar.com` |

With an SMTP host, the server needs a port, a sender and, with a username, a password, and refuses to start without them. An app older than a minimum version gets "Update required".

## Settings only in the dashboard

| Setting | Meaning | Default |
|---|---|---|
| Settings → Sign-up → Who can invite people | Anyone with an account, or admins only | Anyone with an account |
| Settings → Security → Session lifetime | Days a device stays signed in without using the server | 30 days |
| Settings → Security → Keep item history | Days the server keeps earlier versions of items | 90 days |
| Settings → Security → Keep the audit log | Days the server keeps audit events, at least 30 | 365 days |
| Settings → Security → Keep expired invitations | Days expired invitations stay listed | 30 days |

Each server process reads the instance settings when it starts and after its own saves: run one process per database.

## The push relay's variables

`hisar-server push-relay` runs Hisar's push relay for iPhones, without a database. You need it only to [run your own relay](./push-notifications.md#run-your-own-relay).

| Variable | Meaning | Default |
|---|---|---|
| `HISAR_PUSH_RELAY_ADDR` | Listen address | `:8090` |
| `HISAR_PUSH_RELAY_SEALING_KEY_FILE` | 32 random bytes in base64 that seal phones' push tokens into handles | `push-relay-sealing-key` |
| `HISAR_PUSH_RELAY_APNS_KEY_FILE` | The APNs Auth Key (`.p8`) | required |
| `HISAR_PUSH_RELAY_APNS_KEY_ID` | Its key ID | required |
| `HISAR_PUSH_RELAY_APNS_TEAM_ID` | The Apple developer team ID | required |
| `HISAR_PUSH_RELAY_APNS_TOPIC` | The iPhone app's bundle ID | `com.tryhisar.hisar` |

## Desktop app updates

The Mac app checks the server it is signed in to for updates. The server reads the published `desktop-<version>` releases on GitHub and relays the appcast and the download, so apps never talk to GitHub. This needs no setup for a public repository. For a private one, or a fork with its own signed releases:

1. On GitHub, create a fine-grained token for the repository with only **Contents: Read-only**.
2. Set `HISAR_DESKTOP_UPDATE_GITHUB_TOKEN=github_pat_…` in `.env` and restart. The log says `desktop updates from the GitHub Releases of tosunlab/hisar, with a token`.

The appcast is cached for 10 minutes; if GitHub is unreachable, the last one is served. Without a usable token for a private repository, update checks fail with "the update source is unreachable".

## HTTP 507 answers

A 507 means a user's change hit a growth budget, such as the vaults one account can create or a vault's item history. It is not a server fault: the app tells the user what to remove. See [Transactional growth budgets](../security/server.md#growth-budgets).

Next: [Email](./email.md).
