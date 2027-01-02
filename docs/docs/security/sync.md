---
title: "Sync protocol"
sidebar_label: "Sync"
description: "How devices pull and push encrypted records, resolve conflicts, detect rollback, and keep recently deleted items."
---

# Sync protocol

How devices pull and push encrypted records, resolve conflicts, detect rollback, and keep recently deleted items.

This page is part of the design reference: it specifies what the code does, and a change to the security model, the data model or the protocols changes it first. For the plain-language overview, read [How Hisar protects your data](./how-hisar-protects-your-data.md).

## Model {#model}

- Each vault has a monotonic `seq` counter on the server.
- Each item has an `id` (UUIDv7, client generated), a `revision` (UUIDv7, client generated per edit), a `seq` (assigned by the server on write) and a `deleted` flag (tombstone).
- The server stores the current version and keeps item versions as history for 90 days. The version a delete replaced stays at least 30 days after the deletion, so the item can be restored ([Recently deleted items](#recently-deleted-items)).
- Every member of a vault can read an item's history (`GET /vaults/{id}/items/{itemID}/history`); the apps open it with the vault key, list when each version was saved, by whom and which fields changed, and show a version's values with the usual reveal and copy. Each version is sealed with the vault key that was current when it was written, and a rotation replaces the vault's history with one version per item under the new key, so the client opens every version with the current key. A version that does not open, after one reload of the vault in case another device rotated it, is shown as unavailable and the rest stay readable. **Restore this version** (owners and editors only) is an ordinary item save of the old values based on the current revision, so it syncs, conflicts and joins the history like any edit; the item keeps its current passkeys and attachments. The Mac shows it from **History…** in the item's actions and the iPhone from the item's **History** row (HisarKit's `ListAllItemVersion`, `GetItemVersion` and `RestoreItemVersion`); Android does not show item history yet. `hisar history <item>` lists versions, `--show <n>` prints one with secrets hidden unless `--reveal`, and `--restore <n>` restores one after a confirmation. In app mode these are the `items.history*` requests behind the terminal session's approval, announced as the `item-history` feature; agent sessions are refused.

## Pull {#pull}

```
GET /api/v1/vaults/{vaultID}/changes?since={seq}&limit=500
→ { items: [ {id, revision, seq, deleted, overview, details, updatedAt, updatedBy} ], nextSeq, more }
```

A page ends after `limit` items or once its sealed overviews and details reach the soft 16 MiB ciphertext budget. The query checks the total before each item, so one item can cross the budget and the first item always fits. Current per-item limits keep ciphertext below 17.0625 MiB. Base64 and bounded JSON metadata keep the response below the apps' 64 MiB read limit. When a page ends at either bound, it answers `more: true` and `nextSeq` is its last item's `seq`.

The client applies changes to its local SQLite cache and stores `nextSeq`. Changes arrive in two ways: server push, and polling (every 60 s and on focus) as a fallback.

**Push (server-sent events).** `GET /api/v1/events` (session required) is a `text/event-stream` that tells clients when to sync. It carries no vault data, only IDs and sequence numbers.

- `event: vault-changed` with `{"vaultID", "seq"}` goes to every member of a vault after an item is written (with the new `seq`) or the key is rotated (`seq` 0).
- `event: vaults-changed` with `{}` tells an account that its list of vaults changed: it was given or lost access, created a vault, or was part of a vault before a rotation, a rename or a deletion, or that someone left it ([Renaming, deleting and leaving vaults](./sharing.md#renaming-deleting-and-leaving-vaults)).
- `event: share-invitations-changed` with `{}` tells an account that its received or sent share invitations changed ([Sharing a vault by email](./sharing.md#sharing-by-email)): one was sent to it or withdrawn, or one it can complete was accepted or declined. The desktop backend then completes the accepted shares whose signed intent names the recipient, lists the others for review, and refreshes the UI.
- `event: organizations-changed` with `{}` tells an account that an organization it belongs to changed (members, roles, teams, team vaults, name) or that an invitation to one was sent to it or withdrawn ([Organizations, teams and organization vaults](./organizations.md)).
- `event: share-links-changed` with `{}` tells an account that one of its share links was created, viewed, used up or revoked ([Share links](./sharing.md#share-links)).
- `event: account-preferences-changed` with `{}` tells an account that one of its devices saved the preferences record, such as a new favorite ([Favorites (the account preferences record)](./items.md#favorites)).
- `event: approval-requested`, `approval-answered` and `approval-resolved` with `{"requestId"}` go to every stream of the account for phone approvals ([Approving on the phone](./phone-approvals.md)). They carry no request or answer, only the ID.
- The server sends a `: heartbeat` comment every 25 s and re-checks the stream's session each time, so logging out or revoking the device ends the stream.
- Each write pushes the connection's write deadline forward, so the server's 30 s response write timeout does not cut the stream.
- An account may hold 8 streams. A subscriber whose 32-event buffer fills is closed, so the client reconnects and resyncs.
- The broker lives in one server process, which is what the deployment runs; several processes would need Postgres `LISTEN/NOTIFY`.
- The desktop backend keeps one stream open while unlocked. Its client has no overall request timeout, but closes a stream that sends nothing, not even a heartbeat, for 90 s. It reconnects with backoff from 1 s to 60 s, and stops on 401.
- The iOS app runs the same backend. iOS suspends it in the background, after which the old stream can be dead without the client noticing for up to 90 s, and the backoff may have grown to 60 s. So on returning to the foreground the app calls `ReconnectEvents`, which drops the stream and opens a new one at once with the backoff reset.
- On an event the backend syncs every vault incrementally (bursts collapse into one sync), so the SSH agent and the browser bridge see the change even when the window is hidden. It then emits `remote-change`, and the UI runs its background refresh.

## Push {#push}

```
PUT /api/v1/vaults/{vaultID}/items/{itemID}
If-Match: <base revision>    (absent for new items)
{ revision, overview, details, deleted, keyGeneration }
→ 200 { seq } | 409 { current item } | 409 { error, keyChanged: true } | 400 { error }
```

On `409 { current item }` the client merges ([Conflict resolution (client side)](#conflict-resolution)) and retries with the current revision as the new base. A tombstone (`deleted: true`) replaces an existing item, so one without `If-Match` is refused with 400 "invalid item".

`keyGeneration` identifies the vault key used for ciphertext. The server accepts an omitted or zero generation only for a never-rotated nonorganization vault at generation 1. Organization vaults and every rotated vault require the explicit current generation. This applies to item writes and tombstones, both halves of a move, rename, grants, rotation, the source of a deletion and its destination items. The reviewed import write uses the same generation check under its vault lock.

An omitted generation where one is required returns `400 { error: "update Hisar to change data in this vault" }` and stores nothing. Desktop versions through 0.1.12 and CLI versions through 0.1.6 must be updated to change rotated vaults, even after reloading their current key. They can still read existing ciphertext. Explicit stale generations return a key-changed 409. Current clients reload and seal again; a real concurrent item edit remains a conflict and the user's edit is retained. No client-version header substitutes for the generation check, and no staging error authorizes a legacy fallback.

While `needs_rotation` is set, even a current generation cannot authorize new exposed-key ciphertext or a new key grant. Reads and the owner action needed to complete staged rotation remain available. Voluntary leave does not set that marker.

## Conflict resolution (client side) {#conflict-resolution}

The server cannot read items, so merging happens on the client:

1. Three-way merge per field using the local base version (from local history).
2. If the same field changed on both sides: keep the remote value as current and the local value in the item's field history, and show a "conflict resolved" badge.
3. If the merge cannot be done (e.g. one side deleted): keep both — restore the item and add a "(conflicted copy)" item.

## Sequence rollback checks and their limits {#sequence-rollback-checks}

- [`forEachChangePage`](https://github.com/tosunlab/hisar/blob/main/core/session/sync.go) rejects a page whose `nextSeq` is below the requested sequence. `recordSeq` compares the completed pull with the highest sequence held by `SeqStore`, when configured.
- Cached pages are applied before the final `recordSeq` comparison. A rejected pull does not prove that its pages never reached the cache.
- These checks do not authenticate a complete vault snapshot or establish that the server supplied the latest one. A malicious server can omit writes, replay valid old item ciphertext or misrepresent deletion without lowering the reported sequence. A fresh device has no prior high-water mark.

## Recently deleted items {#recently-deleted-items}

Deleting an item can be undone for 30 days (`apitypes.TrashRetentionDays`).

- **A delete stays the tombstone.** `PUT /vaults/{id}/items/{itemID}` with `deleted: true` is unchanged, and so is what every app and CLI version syncs: a deleted record that no app lists. Released apps therefore never show a recently deleted item as a live one, and they keep deleting the way they always did. The recoverable copy is not a new kind of record in the vault's changes; it is the item's last version, which the server already keeps in `item_history`, sealed under the vault key with the revision's AAD as it was saved.
- **The server remembers which version.** When a write turns a live item into a tombstone (`putItem`, whichever app sent it), the same transaction inserts a row into `item_trash` (migration `00025_item_trash`): the vault, the item, the tombstone's revision, the revision it replaced, the deletion time and who deleted it. Any later write of the item (a restore, a move back into the vault, another delete) deletes the row first. `MoveItem`'s source tombstone records nothing: a moved item is not deleted. The row has a foreign key to the history row with `ON DELETE CASCADE`, so it goes with that version: deleting the item or the vault, and a key rotation or vault transition, which replace the vault's history ([Vault keys](./cryptography.md#vault-keys), [Renaming, deleting and leaving vaults](./sharing.md#renaming-deleting-and-leaving-vaults)), empty the vault's recently deleted items. Their copies are sealed with the replaced key, which a removed member may hold, so they are not kept.
- **Retention.** The daily prune (`pruneOldRecords`) first deletes `item_trash` rows older than 30 days (`PruneTrash`), then prunes history. `PruneHistory` never deletes a version an unexpired `item_trash` row names, whatever the history retention (1–3650 days), so the 30 days hold even with a one-day history retention. The kept version was already charged to the vault's history budget ([API surface (v1)](./server.md#api)) when it was written; keeping it longer adds nothing, and the history usage sum still counts it until it is pruned. `item_trash` holds no ciphertext and at most one row per item.
- **Attachments.** A deleted item's files ([Attachments](./items.md#attachments)) stay on the server while it is in Recently deleted, so a restore brings them back: the restored version names them and their `K_file`. They keep counting against the vault's attachment budget ([Transactional growth budgets](./server.md#growth-budgets)), and nothing can be uploaded to the deleted item. `PruneTrash` deletes the attachments of every deleted item that is no longer in the trash: expired, or whose trash row went with a key rotation. A tombstone that records no trash row (a version older than the history table) deletes them at once, as before.
- **Listing.** `GET /vaults/{id}/trash` (any member) is a collection ([API surface (v1)](./server.md#api) pages, keyed and sized like history): `{id, revision, deletedAt, deletedBy, item}`, where `revision` is the tombstone's and `item` the sealed version the delete replaced. A row counts only while its tombstone is still the item's current revision and it is younger than 30 days. The app opens each version with the vault key and leaves out one that does not open.
- **Restoring.** `POST /vaults/{id}/items/{itemID}/restore {baseRevision, revision, overview, details, keyGeneration}`: the app seals the opened version again as a new revision with the vault's current key; the server never sees plaintext. Under the vault lock the server requires a member who can write the vault (403 for a reader), the vault's key generation, the item to still be the tombstone `baseRevision` (409 with the current item otherwise) and an unexpired `item_trash` row (404 "This item is no longer in Recently deleted."). It writes the revision like any item write (history row, budget check, `vault-changed`), deletes the trash row and records `item_restored`. Re-sending the same revision is a no-op. The item keeps its ID, so favorites, secret references and server SSH key links find it again. Old apps see an ordinary new revision of an item they had as deleted and list it again.
- **Apps.** `session.ListTrash` and `session.RestoreItem`; `app.Service.ListTrash` and `RestoreItem`. A server without the route answers 404 with a body other than the API's own, which the apps show as "update the Hisar server to restore deleted items". The Mac opens **Recently deleted…** from a vault's menu and offers **Undo** on the Deleted notice; the CLI has `hisar trash` and `hisar restore <item>`, which need the app to announce the `trash` cliprotocol feature (`items.trash`, `items.restore`) or `--standalone`. The iPhone opens **Recently deleted** from a vault's item list (through HisarKit's `ListTrash` and `RestoreItem`, JSON strings); readers see the list but cannot restore. Android does not show recently deleted items yet; what it deletes can be restored from the Mac, the iPhone or the CLI.

Next: [The server](./server.md).
