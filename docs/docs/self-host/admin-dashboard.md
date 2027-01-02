---
title: "The admin dashboard"
description: "Manage your Hisar server at /admin: the overview and its checks, accounts, invites, settings and the audit log."
---

# The admin dashboard

Manage your server from a browser at `https://<domain>/admin`: check its health, manage accounts and invites, change settings and read the audit log.

The dashboard is for admins of the Hisar server; the apps never show it or link to it. It manages accounts, not their contents: it has no way to read items, reset a master password or recover an account.

## Sign in

Open `https://<domain>/admin` and sign in with the email, Secret Key and master password of an admin account. The first admin is created by the [setup URL](./install.md#4-create-the-first-admin). An account whose role is member gets "This account is not an admin on the Hisar server."

Sign-in runs Hisar's cryptography in your browser, in WebAssembly, so the dashboard's API never receives your master password. The page itself comes from the server, though: see [Hardening](./hardening.md#the-pages-your-server-serves).

## Sections

| Section | What it does |
|---|---|
| **Overview** | The server's version ("Version 10.0.0 is available" when a newer release is published), the database and its migrations, usage counts, and **Checks**: Public URL, HTTPS, Reverse proxy, Database migrations, Secrets backup and Email, each **OK**, **Warning** or **Failed** with what to change |
| **Accounts** | Every account with its role, state, sign-up date, last activity, devices and vaults. An account's page offers **Suspend…**, **Reactivate**, **Change role…**, **Sign out everywhere…** and **Delete account…**, and signs out single devices |
| **Invites** | **Invite to Hisar…** as **Member** or **Admin**; pending invites with **Resend** and **Revoke** |
| **Settings** | **Email**, **Sign-up**, **App versions**, **Security** and **Push notifications**: see the [Configuration reference](./configuration.md) |
| **Audit log** | Sign-ins, account, vault, sharing, organization and admin events, with the account, details and IP address; filter by account, type and dates, and **Export CSV** |

## Accounts

- **Suspend…** stops the account from signing in. Its devices stay signed in but can't reach the server, and its share links stop opening, until you **Reactivate** it. Its vaults and items stay as they are.
- **Sign out everywhere…** signs out every device of the account. They sign in again with their master password and Secret Key.
- **Change role…** makes the account an admin, who can sign in to this dashboard, or a member, who uses the apps only. The server needs at least one admin.
- **Delete account…** deletes the account with the vaults that have no other owner and their items, its access to other vaults, its organization memberships, devices, share links and invitations. Hisar emails the person that an admin deleted it. Nobody can undo this.

**Change role…** and **Delete account…** ask for your own Secret Key and master password to confirm it's you. For your own account, use **Settings → Account** in the Hisar app.

## Invites

**Invite to Hisar…** creates an invite for an email address. With [email](./email.md) set up, Hisar emails it; otherwise, or if sending fails, copy the link and send it yourself. The link is shown only once: **Resend** makes a new one.

Whether members can invite people from the apps is set in **Settings → Sign-up → Who can invite people**.

## The Secrets backup check

Overview warns until an admin confirms a backup of `hisar-secrets.json`: "Back up hisar-secrets.json. Nobody can sign in without it." Back it up as [Backups](./backups.md) describes, then choose **I have a backup**.

Next: [Backups, updates and uninstalling](./backups.md).
