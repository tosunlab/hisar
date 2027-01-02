---
title: "Lost a device or forgot something?"
description: "What to do when you lose a device, can't find your Secret Key, forget your master password, or think one of them leaked."
---

# Lost a device or forgot something?

What to do when a device is lost or stolen, when you can't find your Secret Key, when you forget your master password, or when one of them may have leaked.

There is no account recovery by email, by the server's admin, or by Hisar: that is what keeps a stolen database or a compromised server from opening your vaults. Your way back is your **master password** plus your **Secret Key**, which is on your [Emergency Kit](../get-started/create-your-account.mdx#your-emergency-kit) and on every signed-in device.

## You lost a device, or it was stolen

1. On another signed-in device, open **Settings → Devices**, choose the lost device and **Sign out…**, then **Sign out device**. From the command line: `hisar devices`, then `hisar revoke-device <id>`.
2. Its server session ends at once. If the device is offline, it can still unlock the vaults it downloaded, with your master password or its biometric unlock, until it next reaches the server; then Hisar removes your account from it.
3. If you think someone may know your master password, [change it](#change-your-master-password-or-secret-key). If the device could be unlocked, change the passwords that matter most.

## You can't find your Secret Key

- It is on your **Emergency Kit**, the PDF or printout you saved when you created your account.
- **Still signed in on another device?** Unlock Hisar there with your master password and save a new Emergency Kit: on a Mac in **Settings → Security → Emergency Kit** (**Show Secret Key…** shows it without a PDF), on an iPhone in **Settings → Account → Secret Key and Emergency Kit**, or with `hisar emergency-kit`. Don't sign out of that device first.
- **Setting up a new iPhone from a signed-in one:** the iPhone's **Secret Key and Emergency Kit** screen shows a sign-in QR code after your master password. Scan it with Hisar on the new device, then enter your master password there.
- If this device offers **Finish account setup** for an unfinished operation, try it with the master password you chose for that operation.

Without your Secret Key, a usable signed-in device, or an unfinished setup you can resume, neither Hisar nor the server's admin can recover your account.

## You forgot your master password

Hisar can't reset it, and neither can the server's admin. The Emergency Kit doesn't replace it.

- **If you can still open Hisar on a device** (Touch ID, Face ID or a fingerprint still works), don't sign out: biometric unlock works only until the next master password check, at most 14 days after the last one. Export your data now (**Settings → Import & Export** on the Mac, **Settings → Account → Export data…** on the iPhone), then try to remember the password.
- **If no device can unlock** and you can't find the password, the items only your account can open can't be recovered. Vaults you shared remain with their other members, who can share them with a new account of yours.

## Change your master password or Secret Key

Do this when you think the master password or the Secret Key leaked.

1. On a signed-in device, open **Settings → Security** on the Mac (**Settings → Account** on the iPhone) and choose **Change master password…** or **Replace Secret Key…**. From the command line: `hisar account change-password` or `hisar account replace-secret-key`.
2. After replacing the Secret Key, save the new Emergency Kit: your old one no longer works.
3. Your other devices are signed out. Sign in on them with the new master password, or the new Secret Key from the new kit.

Replacing your credentials protects what you store from now on. Someone who already had both your old master password and Secret Key could have copied what they could read then, so change those passwords too.

Next: [Use Hisar as your SSH agent](../ssh-and-git/ssh-agent.mdx).
