---
title: "Backups, updates and uninstalling"
description: "Back up the database and the secrets file together, test a restore, upgrade hisar-server, and remove it."
---

# Backups, updates and uninstalling

Keep a recovery set you have tested, upgrade without surprises, and remove the server cleanly.

## What to back up

A recovery set is two things that belong together:

- **The database dump.** It holds encrypted vault payloads, but also plaintext account and sharing metadata, audit events and instance settings: it is sensitive, not ciphertext only.
- **`hisar-secrets.json`**, in the `hisar-data` volume. It holds the server's sign-in keys and the key that encrypts the SMTP password. Without the matching file, nobody can sign in, and new keys can't recover existing accounts.

Also keep the deployment's `.env`, `hisar.env` and `db_password.txt`. A server secrets file doesn't open any vault.

A device's offline copy of your vaults is not a backup of the server: it holds only what that device has downloaded.

## Take a backup

Back up nightly, after configuration changes and before upgrades. Stop the server while taking the pair; Postgres keeps running:

```sh
umask 077
mkdir backup
docker compose stop hisar
docker compose exec -T postgres pg_dump -U hisar -Fc hisar > backup/database.dump
docker cp "$(docker compose ps -aq hisar):/data/hisar-secrets.json" - > backup/secrets.tar
docker compose start hisar
```

The tar archive keeps the secrets file's owner and private permissions. Encrypt the set before copying it off the server, for example with `age`, and keep its decryption key elsewhere. Keep several dated sets, including a known-good one from before each upgrade. Then choose **I have a backup** on the dashboard's Overview.

## Test a restore

Restore into a fresh directory with an isolated Compose project, never into the running project's volumes, and pin the original server version:

1. Copy the deployment files and configuration to a new directory, and decrypt a recovery set into `backup/` there.
2. Set `HISAR_PORT=18080` in the copied `.env`, or another unused port. Keep `HISAR_DOMAIN` unchanged, and reach the copy through a private TLS proxy, not publicly.
3. Restore:

   ```sh
   docker compose -p hisar-restore up -d postgres
   docker compose -p hisar-restore exec -T postgres pg_restore --clean --if-exists -U hisar -d hisar < backup/database.dump
   docker compose -p hisar-restore create hisar
   docker cp -a - "$(docker compose -p hisar-restore ps -aq hisar):/data" < backup/secrets.tar
   docker compose -p hisar-restore start hisar
   curl http://127.0.0.1:18080/healthz
   ```

4. Sign in with a test account's master password and Secret Key, and open a known item. Send a test email to a disposable address.

A healthy `/healthz` alone doesn't prove that accounts were recovered. Test quarterly, and after upgrades.

If startup reports missing or mismatched secrets, stop and restore the matching archive. Don't delete account data or replace keys to silence the error.

## Upgrade

1. Take a backup.
2. Read the release notes of every `server-<version>` release since yours on [GitHub Releases](https://github.com/tosunlab/hisar/releases?q=server&expanded=true).
3. Set `HISAR_VERSION` in `.env` to the new release, then:

   ```sh
   docker compose pull && docker compose up -d
   ```

The server applies pending database migrations on start. To run them first, or roll the latest one back:

```sh
docker compose run --rm hisar migrate status
docker compose run --rm hisar migrate up
docker compose run --rm hisar migrate down
```

Stop every server process running an older version before a migration runs. Some migrations can't be rolled back once they ran: to go back to an older version, restore its matching database and secrets backup into an isolated instance. Notes on specific migrations:

- `00013_invitation_sources` invalidates every unused sign-up invite, from `hisar-server invite`, the dashboard, or a share or organization invitation to someone without an account. Resend the ones still needed.
- `00016_operational_secrets` records a fingerprint of the server's sign-in keys, and `00018_smtp_password_encryption` encrypts a saved SMTP password, on the next start. After that, the server refuses a different secrets file, and `migrate down` refuses both. The first upgrade of an older database can't detect a wrong secrets file supplied before then, so check you have the original volume before upgrading.

## Uninstall

1. Tell your users, and give them time to [export their data](../security/import-and-export.md#export) or move to another server: their items exist only on this server and their devices.
2. Take a final backup and keep it as long as your retention policy says.
3. Remove the containers and volumes, which deletes every account:

   ```sh
   docker compose down --volumes
   ```

4. Remove the nginx site, its certificate, and the deployment directory with its `.env`, `hisar.env` and `db_password.txt`.

Next: [Hardening](./hardening.md).
