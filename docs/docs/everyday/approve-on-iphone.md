---
title: "Approve requests on your iPhone"
description: "Approve or deny your Mac's SSH, command-line, coding agent and app requests, and service account sign-ins, from your iPhone."
---

# Approve requests on your iPhone

Answer the approvals your Mac asks for, such as an SSH key use or a coding agent's command, from your iPhone when you are away from the Mac's keyboard.

## What the iPhone can approve

- **SSH keys:** a `ssh` or `git` connection, or a commit signature, that uses a key in Hisar.
- **The command-line tool, coding agents and apps:** a terminal that wants to use Hisar, a command that needs secrets, an app such as Raycast.
- **Service account sign-ins** that require approval (see [CI and service accounts](../developers/ci-and-service-accounts.md)).

The iPhone approves one request at a time. It never unlocks Hisar on your Mac, and no password or key leaves either device: the answer is a decision signed by the phone. While Hisar on the Mac is locked, requests wait for Touch ID or your master password on the Mac.

## Turn it on

1. **On the Mac:** **Settings → SSH & Git → Approve requests on my smart device** (on by default).
2. **On the iPhone:** **Settings → Mac approvals → Approve requests from my Mac**.
3. **Notifications:** **Settings → Notifications → Turn on notifications** on the iPhone, so a request reaches you when Hisar isn't open. See [Notifications](#notifications) for what they show.

The Mac's approval window then says "or approve on your smart device".

## Approve or deny

1. A notification says a request is waiting. Open Hisar on the iPhone and unlock it.
2. The request appears at the top of **Vaults** and in the **Approvals** tab. Tap it to open the approval sheet: it says what is asking, for what, and for how long approving covers it, for example "Until 10 minutes after this terminal's last command, or until Hisar locks".
3. Tap **Approve** and confirm with Face ID, or tap **Deny**.

Whichever answers first wins: the Mac or the phone. A request the phone can answer waits 2 minutes. When the Mac shows a switch to remember the approval for a while, the phone shows it too, and only the phone's choice counts for an answer from the phone. A request forwarded from another computer with `ssh -A` can only be approved once.

## On the Lock Screen

Each waiting request also shows as a Live Activity on the Lock Screen and in the Dynamic Island, with a countdown and **Deny** and **Approve…**:

- **Deny** denies at once while Hisar is unlocked, or opens Hisar and denies after you unlock.
- **Approve…** opens the request in Hisar, where Face ID approves it.

The activity shows the request's details only while iOS **Show Previews** for Hisar is **Always**. Otherwise it says "Approval requested" and counts down. Turn Live Activities off with **Settings → Mac approvals → Show waiting approvals on the Lock Screen**.

## Notifications

Hisar on the iPhone also notifies you when a device signs in to your account and when someone shares a vault with you. Approval requests and security alerts don't name items or people. Sharing invitations show who invited you and, for an organization, its name, even while Hisar is locked. To keep them off the Lock Screen, set **Show Previews** for Hisar to **When Unlocked** or **Never** in iOS Settings. Hisar's push relay and Apple see only the kind of notification; its details are encrypted for your phone.

Next: [Lock and unlock](./lock-and-unlock.mdx).
