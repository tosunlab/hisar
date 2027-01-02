---
title: "Email"
description: "Let your server send invitations and sharing emails through your SMTP provider."
---

# Email

Let your server email invitations to Hisar, share invitations and account notices, through your own SMTP provider.

Without email, the server still works: inviting someone from the apps fails with "email is not configured on this server", and the admin dashboard shows the invite link for you to send yourself. Sharing with someone who already has an account still works; they see the invitation in the app.

## Set it up in the dashboard

1. From your mail provider, get SMTP credentials for a sending address such as `noreply@<domain>`, and set up SPF and DKIM for that domain so the emails are delivered.
2. Sign in to the admin dashboard at `https://<domain>/admin` and open **Settings → Email**.
3. Fill in **SMTP host**, **Port**, **Username**, **Password** and **Sender**, and choose **Save**. The change applies at once.
4. Choose **Send test email…** to check it: "Test email sent to you@example.com."

The server encrypts the SMTP password with a key derived from `hisar-secrets.json`, so a database dump alone doesn't contain it in the clear; someone with both the dump and the secrets file, or a live server, can decrypt it. Changing the host, port or username clears the saved password, so enter it again in the same save.

## Or set it in the environment

To keep the SMTP password out of the database, set the variables in `.env` on the server instead:

```sh
HISAR_SMTP_HOST=smtp.example.com
HISAR_SMTP_PORT=587                       # 465 for implicit TLS; any other port must offer STARTTLS
HISAR_SMTP_USERNAME=…
HISAR_SMTP_PASSWORD=…
HISAR_SMTP_FROM=Hisar <noreply@example.com>
```

Then `chmod 600 .env && docker compose up -d`. The log says `email through smtp.example.com port 587`.

Any `HISAR_SMTP_*` variable sets all of Email: values saved in the dashboard are ignored, an empty variable gets its default, and the dashboard shows every Email field read-only with "Email is set by HISAR_SMTP_* variables on the server." With a host, the server needs a port, a sender and, with a username, a password, and refuses to start without them.

## What the server sends

- Invitations to create a Hisar account.
- Share and organization invitations, and a note to the inviter when sharing waits for them.
- Account notices, such as an account deleted by an admin.

The server never sends credentials without TLS. The emails are plain text without tracking. A failure is logged as `email not sent: …`, without the recipient's address.

Next: [Push notifications and the push relay](./push-notifications.md).
