---
title: "Password health"
description: "Find breached, reused and weak passwords, and cards and API credentials that have expired or expire soon."
---

# Password health

Find the passwords worth changing first, and the cards and API credentials about to expire.

Password health is on the Mac and Linux app and in `hisar audit`. It checks your items on your device; your passwords aren't sent anywhere.

## What it finds

| Problem | Meaning |
|---|---|
| **Breached** | The password appears in a known data breach (only when the breach check is on, below). |
| **Reused** | Two or more items share the same password. |
| **Weak** | The password is easy to guess. |
| **Expired or expiring** | A card or an API credential has expired, or expires within 60 days. |

## Check and fix

1. In the desktop app, choose **Password health** in the sidebar.
2. Click an item to open it.
3. Change the password on the website first, then in Hisar: **Edit**, generate a new password, **Save**. For a breached or reused password, change it on every site that used it.

From the command line:

```sh
hisar audit             # by item and problem; never prints a password
hisar audit --json      # the same report as JSON
```

## The breach check

Breached passwords are checked only after you turn on **Settings → Security → Check for breached passwords**. Hisar then sends the first 5 characters of each password's SHA-1 hash to [Have I Been Pwned](https://haveibeenpwned.com) and compares the answer on your device, so the service never learns a password or even its full hash. Standalone, `hisar audit --breaches` runs the check once.

Next: [Recently deleted and item history](./recently-deleted-and-history.mdx).
