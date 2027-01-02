---
title: "Install with Docker Compose"
description: "Run hisar-server and Postgres with Docker Compose behind nginx, and create the first admin."
---

# Install with Docker Compose

Run `hisar-server` and Postgres on your own host, put nginx with TLS in front of it, and create the first admin account.

Docker Compose runs Postgres and `hisar-server` from the container registry (linux/amd64 and linux/arm64). The server listens on `127.0.0.1:8080` only, and your nginx terminates TLS and proxies to it. Keep it that way: the server speaks plain HTTP and, behind the proxy, believes the `X-Forwarded-For` header it is sent, so nothing but the proxy may reach it.

## 1. Get the files

Copy `compose.yaml`, `.env.example`, `hisar.env.example` and `nginx.conf` from [`deploy/`](https://github.com/tosunlab/hisar/tree/main/deploy) in the repository to the server, for example to `/opt/hisar`.

The image is `ghcr.io/tosunlab/hisar-server:<version>`; each `server-<version>` release on GitHub names one. While the package is private, log in once with a GitHub personal access token (classic) that has only the `read:packages` scope:

```sh
docker login ghcr.io -u <GitHub user>     # paste the token as the password
```

## 2. Configure and start

```sh
(
  umask 077                         # only you may read the three files: they hold secrets
  cp .env.example .env              # set HISAR_DOMAIN, pin HISAR_VERSION
  openssl rand -hex 32 | tr -d '\n' > db_password.txt
  sed "s/CHANGE_ME/$(cat db_password.txt)/" hisar.env.example > hisar.env
)
chmod 600 .env db_password.txt hisar.env
docker compose up -d
curl http://127.0.0.1:8080/healthz  # ok
```

In `.env`, set `HISAR_DOMAIN` to the domain nginx serves Hisar at, and pin `HISAR_VERSION` to a release (for example `0.1.0`) so upgrades are deliberate. [Configuration reference](./configuration.md) lists every variable.

On an empty database, `hisar-server` creates `/data/hisar-secrets.json` in the `hisar-data` volume. It holds the server's sign-in keys. **Back it up with the database**: without it, nobody can sign in. See [Backups, updates and uninstalling](./backups.md).

## 3. Put nginx in front

`nginx.conf` is a site for `/etc/nginx/sites-available/`. Replace `hisar.example.com` and the certificate paths (for example from `certbot certonly --nginx -d <domain>`), and keep the port in line with `HISAR_PORT`.

```sh
sudo nginx -t && sudo systemctl reload nginx
curl https://<domain>/healthz       # ok
```

What the server needs from the proxy, all in `nginx.conf` already:

- `client_max_body_size 32m`: rotating a vault's key uploads the whole vault.
- `/api/v1/events` (instant sync) unbuffered, with a long `proxy_read_timeout`; the server sends a heartbeat every 25 seconds.
- `X-Forwarded-For` from `$proxy_add_x_forwarded_for`: the server rate-limits by its last entry, the address nginx saw.
- The `hisar` log format, which keeps invite codes, share link IDs and sign-in email addresses out of the access log. See [Hardening](./hardening.md).

## 4. Create the first admin

On an empty database, `hisar-server` logs a one-time setup URL:

```sh
docker compose logs hisar | grep 'to create the first admin'
# Open https://<domain>/admin/setup#<token> to create the first admin.
```

1. Open the URL in a browser. **Create the first admin**: name, email and master password. The account is also a normal Hisar account for the apps.
2. **Save your Secret Key**: copy it and choose **Download Emergency Kit**, then **I saved my Emergency Kit**.
3. **Check the server**: fix every failed check, then **Check again**. A warning can wait.
4. **Choose who can invite people**: anyone with an account, or admins only. **Finish setup** opens **Overview**, signed in as the new admin.

The token is in the URL's fragment, so it never reaches the access log. Each restart replaces it until the first account exists; an old link says "This setup link is no longer valid. Use the link in the latest server log."

**From the command line instead:** `docker compose exec hisar hisar-server invite` asks for an email address (the first invite is an admin) and prints an invite link. Open it in the desktop app or the iPhone app, or run `hisar signup https://<domain>/invite/<token>`. Opening `/admin/setup` as that admin finishes the remaining steps.

## 5. Sign in from the apps

On each device, choose **Use a different server…** on the sign-in screen and enter `https://<domain>`. Invite everyone else from the [admin dashboard](./admin-dashboard.md) or from the apps (**Settings → People → Invite to Hisar**). To let anyone who knows the address sign up without an invitation, turn on **Anyone can sign up** in the dashboard's **Settings → Sign-up**.

Invitations need [email](./email.md); without it, copy the link from the dashboard and send it yourself.

## Build the image yourself

From a clone of the repository:

```sh
docker compose -f compose.yaml -f compose.build.yaml up -d --build
```

Next: [Configuration reference](./configuration.md).
