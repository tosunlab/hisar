---
title: "Organizations and teams"
description: "Give vaults to teams in an organization, so people get the vaults of the teams they join and lose them when they leave."
---

# Organizations and teams

Share vaults with a group, such as a company or a project, through teams: people get the vaults of the teams they are in, and lose them when they leave.

## How it fits together

- An **organization** is a group of accounts. Each member is an **Admin** or a **Member**. Anyone can create one and becomes its first admin.
- A **team** is a group of members inside the organization, such as "Platform" or "Support". Admins create teams and choose who is in them.
- An **organization vault** belongs to the organization and is given to one or more teams, each with a role: **Reader**, **Editor** or **Owner**. Someone in several teams gets the strongest of their roles.

Being an admin gives no vault: admins manage people and teams. An admin who adds themselves to a team gets its vaults like anyone else, which every member sees in the team and the audit log records.

## Set one up

1. **Create the organization:** **Settings → Organizations → Create organization…** on the Mac, **Settings → Organizations** on the iPhone, or `hisar org create "Acme"`.
2. **Invite people:** open the organization and choose **Invite by email**, as **Admin** or **Member**. They get "Ada invited you to Acme as a member" with **Accept** and **Decline**, in **Settings → Organizations**. Someone without a Hisar account gets an invitation to create one.
3. **Create teams:** **New team…**, then **Add member** for each person.
4. **Create organization vaults:** **New vault**, and under **Where** choose the team. Or give an existing organization vault to a team with **Give a vault…**, and choose the role.

From the command line:

```sh
hisar org invite Acme ada@example.com -r member
hisar team create Acme Platform
hisar team add Acme Platform ada@example.com
hisar vault create Deploy --org Acme --team Platform
hisar vault give Deploy --org Acme --team Support -r reader
```

## How people get the vault keys

The server never holds a vault key, so it can't give one to a new team member. Instead, the Hisar app of someone who owns the vault does, the next time it syncs while unlocked. Until then the new member sees "Waiting for an owner of a vault in Acme to give you its key". Keep at least one owner's Hisar running and unlocked now and then, or the wait is longer.

When someone leaves a team or the organization, or a team loses a vault, an owner's app encrypts the vault again with a new key. As with any sharing, they can still read copies their devices already downloaded, so change secrets they should no longer know.

## Manage

In the organization's screen:

- **Members:** **Make admin**, **Make member**, **Remove from Acme…**. An organization always keeps at least one admin.
- **Teams:** **Rename…**, **Delete team…**, **Add member**, **Remove**, and a team's vaults with **Give a vault…** and **Take back**.
- **Leave Acme…** leaves it; you lose the vaults you have through its teams. **Delete organization…** works once it has no vaults.

Every confirmation says who loses which vault before anything changes. An organization vault's sharing panel says "Shared through teams in Acme": its access is managed here, not with **Invite by email**.

Next: [Approve requests on your iPhone](./approve-on-iphone.md).
