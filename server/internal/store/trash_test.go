package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tryhisar/hisar/core/apitypes"
)

func TestTrashRetentionDaysSQL(t *testing.T) {
	if trashRetentionDaysSQL != strconv.Itoa(apitypes.TrashRetentionDays) {
		t.Errorf("trashRetentionDaysSQL is %s, want %d", trashRetentionDaysSQL, apitypes.TrashRetentionDays)
	}
}

// readTestTrash reads every page of a vault's trash as accountID sees it.
func readTestTrash(t *testing.T, database *Store, accountID, vaultID string) []apitypes.TrashedItem {
	t.Helper()
	var trashedItems []apitypes.TrashedItem
	err := database.ReadCollection(context.Background(), accountID, "device", "/vaults/"+vaultID+"/trash", func(page apitypes.CollectionPage) error {
		for _, record := range page.Records {
			var trashedItem apitypes.TrashedItem
			if err := json.Unmarshal(record.Value, &trashedItem); err != nil {
				return err
			}
			trashedItems = append(trashedItems, trashedItem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return trashedItems
}

// putTestItems writes revisions of one item in turn and returns their revisions; a nil part writes a tombstone.
func putTestItems(t *testing.T, database *Store, vaultID, itemID string, parts ...[]byte) []string {
	t.Helper()
	var revisions []string
	baseRevision := ""
	for _, part := range parts {
		storeItem := &Item{ID: itemID, Revision: uuid.NewString(), Overview: part, Details: part, UpdatedBy: "AAAAAA"}
		if part == nil {
			storeItem.Deleted, storeItem.Overview, storeItem.Details = true, []byte("t"), []byte("t")
		}
		if _, err := database.PutItem(context.Background(), vaultID, baseRevision, 0, storeItem); err != nil {
			t.Fatal(err)
		}
		baseRevision = storeItem.Revision
		revisions = append(revisions, storeItem.Revision)
	}
	return revisions
}

func TestTrashListsAndRestoresADeletedItem(t *testing.T) {
	database := createTestStore(t)
	ctx := context.Background()
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	createTestAccount(t, database, "BBBBBB", "b@example.com")
	createTestAccount(t, database, "CCCCCC", "c@example.com")
	vaultID := createTestVault(t, database, "AAAAAA")
	if err := database.SetAccess(ctx, vaultID, Member{AccountID: "BBBBBB", Role: "reader", WrappedKey: []byte{1}, GrantedBy: "AAAAAA"}); err != nil {
		t.Fatal(err)
	}
	itemID := uuid.NewString()
	revisions := putTestItems(t, database, vaultID, itemID, []byte("first"), []byte("second"), nil)
	putTestItems(t, database, vaultID, uuid.NewString(), []byte("live"))

	trashedItems := readTestTrash(t, database, "BBBBBB", vaultID)
	if len(trashedItems) != 1 {
		t.Fatalf("trash: %+v", trashedItems)
	}
	trashedItem := trashedItems[0]
	if trashedItem.ID != itemID || trashedItem.Revision != revisions[2] || trashedItem.DeletedBy != "AAAAAA" ||
		trashedItem.Item.Revision != revisions[1] || string(trashedItem.Item.Overview) != "second" || trashedItem.Item.Deleted {
		t.Errorf("trashed item: %+v", trashedItem)
	}
	if _, err := database.ReadCollectionPage(ctx, "CCCCCC", "device", "/vaults/"+vaultID+"/trash", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a stranger lists the trash: %v", err)
	}

	restore := func(accountID, baseRevision string) (*Item, *Item, error) {
		restored := &Item{ID: itemID, Revision: uuid.NewString(), Overview: []byte("restored"), Details: []byte("restored"), UpdatedBy: accountID}
		current, err := database.RestoreItem(ctx, vaultID, baseRevision, 0, restored)
		return restored, current, err
	}
	if _, _, err := restore("BBBBBB", revisions[2]); !errors.Is(err, ErrReadOnly) {
		t.Errorf("a reader restores: %v", err)
	}
	if _, _, err := restore("CCCCCC", revisions[2]); !errors.Is(err, ErrNotFound) {
		t.Errorf("a stranger restores: %v", err)
	}
	if _, current, err := restore("AAAAAA", revisions[1]); !errors.Is(err, ErrConflict) || current == nil || current.Revision != revisions[2] {
		t.Errorf("a stale restore: %+v %v", current, err)
	}
	restored, _, err := restore("AAAAAA", revisions[2])
	if err != nil {
		t.Fatal(err)
	}
	again := &Item{ID: itemID, Revision: restored.Revision, Overview: []byte("restored"), Details: []byte("restored"), UpdatedBy: "AAAAAA"}
	if _, err := database.RestoreItem(ctx, vaultID, revisions[2], 0, again); err != nil || again.Seq != restored.Seq {
		t.Errorf("resending the restore: %+v %v", again, err)
	}
	if trashedItems := readTestTrash(t, database, "AAAAAA", vaultID); len(trashedItems) != 0 {
		t.Errorf("trash after the restore: %+v", trashedItems)
	}
	changes, _, _, err := database.ListChanges(ctx, vaultID, 0, 100, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		if change.ID == itemID && (change.Deleted || change.Revision != restored.Revision) {
			t.Errorf("restored item: %+v", change)
		}
	}
	if _, _, err := restore("AAAAAA", restored.Revision); !errors.Is(err, ErrConflict) {
		t.Errorf("restoring a live item: %v", err)
	}
	if _, _, err := restore("AAAAAA", uuid.NewString()); !errors.Is(err, ErrConflict) {
		t.Errorf("restoring with an unknown base: %v", err)
	}
	unknown := &Item{ID: uuid.NewString(), Revision: uuid.NewString(), Overview: []byte("o"), Details: []byte("d"), UpdatedBy: "AAAAAA"}
	if _, err := database.RestoreItem(ctx, vaultID, uuid.NewString(), 0, unknown); !errors.Is(err, ErrNotInTrash) {
		t.Errorf("restoring an item that never existed: %v", err)
	}

	// A second delete puts the item back in the trash with the restored version.
	if _, err := database.PutItem(ctx, vaultID, restored.Revision, 0, &Item{ID: itemID, Revision: uuid.NewString(), Deleted: true, Overview: []byte("t"), Details: []byte("t"), UpdatedBy: "AAAAAA"}); err != nil {
		t.Fatal(err)
	}
	if trashedItems := readTestTrash(t, database, "AAAAAA", vaultID); len(trashedItems) != 1 || trashedItems[0].Item.Revision != restored.Revision {
		t.Errorf("trash after the second delete: %+v", trashedItems)
	}
}

func TestTrashLeavesOutExpiredMovedAndRotatedItems(t *testing.T) {
	database := createTestStore(t)
	ctx := context.Background()
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	sourceID := createTestVault(t, database, "AAAAAA")
	targetID := createTestVault(t, database, "AAAAAA")

	movedItem := &Item{ID: uuid.NewString(), Revision: uuid.NewString(), Overview: []byte("o"), Details: []byte("d"), UpdatedBy: "AAAAAA"}
	if _, err := database.PutItem(ctx, sourceID, "", 0, movedItem); err != nil {
		t.Fatal(err)
	}
	move := &ItemMove{
		SourceVaultID: sourceID, TargetVaultID: targetID, AccountID: "AAAAAA", BaseRevision: movedItem.Revision,
		Tombstone: Item{Revision: uuid.NewString(), Deleted: true, Overview: []byte("t"), Details: []byte("t")},
		Moved:     Item{ID: movedItem.ID, Revision: uuid.NewString(), Overview: []byte("o"), Details: []byte("d")},
	}
	if _, err := database.MoveItem(ctx, move); err != nil {
		t.Fatal(err)
	}
	if trashedItems := readTestTrash(t, database, "AAAAAA", sourceID); len(trashedItems) != 0 {
		t.Errorf("a moved item is in the source's trash: %+v", trashedItems)
	}

	expiredID := uuid.NewString()
	expiredRevisions := putTestItems(t, database, sourceID, expiredID, []byte("expired"), nil)
	if _, err := database.pool.Exec(ctx, `UPDATE item_trash SET deleted_at = now() - interval '31 days' WHERE id = $1`, expiredID); err != nil {
		t.Fatal(err)
	}
	if trashedItems := readTestTrash(t, database, "AAAAAA", sourceID); len(trashedItems) != 0 {
		t.Errorf("an item deleted 31 days ago is in the trash: %+v", trashedItems)
	}
	expired := &Item{ID: expiredID, Revision: uuid.NewString(), Overview: []byte("o"), Details: []byte("d"), UpdatedBy: "AAAAAA"}
	if _, err := database.RestoreItem(ctx, sourceID, expiredRevisions[1], 0, expired); !errors.Is(err, ErrNotInTrash) {
		t.Errorf("restoring an expired item: %v", err)
	}

	// A key rotation replaces the vault's history, so its trash goes with it.
	putTestItems(t, database, sourceID, uuid.NewString(), []byte("rotated"), nil)
	if _, err := database.pool.Exec(ctx, `DELETE FROM item_history WHERE vault_id = $1`, sourceID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.pool.QueryRow(ctx, `SELECT count(*) FROM item_trash WHERE vault_id = $1`, sourceID).Scan(&count); err != nil || count != 0 {
		t.Errorf("trash rows after the history was replaced: %d %v", count, err)
	}
}

func TestPruneKeepsRecentlyDeletedItems(t *testing.T) {
	database := createTestStore(t)
	ctx := context.Background()
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	vaultID := createTestVault(t, database, "AAAAAA")
	itemID := uuid.NewString()
	revisions := putTestItems(t, database, vaultID, itemID, []byte("first"), []byte("second"), nil)
	if _, err := database.pool.Exec(ctx, `UPDATE item_history SET updated_at = now() - interval '100 days'`); err != nil {
		t.Fatal(err)
	}

	// With a one-day history retention, the version the item is restored from stays; the one before it goes.
	if pruned, err := database.PruneHistory(ctx, 24*time.Hour); err != nil || pruned != 1 {
		t.Fatalf("pruned %d, %v", pruned, err)
	}
	if pruned, err := database.PruneTrash(ctx); err != nil || pruned != 0 {
		t.Fatalf("pruned %d trash entries, %v", pruned, err)
	}
	if trashedItems := readTestTrash(t, database, "AAAAAA", vaultID); len(trashedItems) != 1 || trashedItems[0].Item.Revision != revisions[1] {
		t.Errorf("trash after the history prune: %+v", trashedItems)
	}

	// Thirty days after the deletion, the trash forgets it and the history prune takes the version.
	if _, err := database.pool.Exec(ctx, `UPDATE item_trash SET deleted_at = now() - interval '30 days 1 minute'`); err != nil {
		t.Fatal(err)
	}
	if pruned, err := database.PruneTrash(ctx); err != nil || pruned != 1 {
		t.Fatalf("pruned %d trash entries, %v", pruned, err)
	}
	if pruned, err := database.PruneHistory(ctx, 24*time.Hour); err != nil || pruned != 1 {
		t.Fatalf("pruned %d, %v", pruned, err)
	}
	histories, _ := database.GetItemHistory(ctx, vaultID, itemID)
	if len(histories) != 1 || histories[0].Revision != revisions[2] {
		t.Errorf("remaining history: %+v", histories)
	}
}

func TestTrashKeepsAttachmentsUntilThePurge(t *testing.T) {
	database := createTestStore(t)
	ctx := context.Background()
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	vaultID := createTestVault(t, database, "AAAAAA")
	itemID, otherID := uuid.NewString(), uuid.NewString()
	revisionByID := map[string]string{
		itemID:  putTestItems(t, database, vaultID, itemID, []byte("first"))[0],
		otherID: putTestItems(t, database, vaultID, otherID, []byte("other"))[0],
	}
	attachmentIDs := map[string]string{itemID: uuid.NewString(), otherID: uuid.NewString()}
	for ownerID, attachmentID := range attachmentIDs {
		if err := database.CreateAttachment(ctx, "AAAAAA", &Attachment{ID: attachmentID, VaultID: vaultID, ItemID: ownerID, Size: 1}, 64); err != nil {
			t.Fatal(err)
		}
	}
	isKept := func(attachmentID string) bool {
		t.Helper()
		_, err := database.GetAttachment(ctx, vaultID, "AAAAAA", attachmentID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		return err == nil
	}

	// Deleting the items puts them in the trash with their attachments; the prune keeps both while they can be restored.
	for id, revision := range revisionByID {
		tombstone := &Item{ID: id, Revision: uuid.NewString(), Deleted: true, Overview: []byte("t"), Details: []byte("t"), UpdatedBy: "AAAAAA"}
		if _, err := database.PutItem(ctx, vaultID, revision, 0, tombstone); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.PruneTrash(ctx); err != nil {
		t.Fatal(err)
	}
	if !isKept(attachmentIDs[itemID]) || !isKept(attachmentIDs[otherID]) {
		t.Fatal("a recently deleted item's attachment is gone")
	}

	// Once the deletion is 30 days old, the purge deletes the attachment with the trash entry.
	if _, err := database.pool.Exec(ctx, `UPDATE item_trash SET deleted_at = now() - interval '30 days 1 minute' WHERE id = $1`, itemID); err != nil {
		t.Fatal(err)
	}
	if pruned, err := database.PruneTrash(ctx); err != nil || pruned != 1 {
		t.Fatalf("pruned %d trash entries, %v", pruned, err)
	}
	if isKept(attachmentIDs[itemID]) {
		t.Error("the purged item's attachment is still kept")
	}
	if !isKept(attachmentIDs[otherID]) {
		t.Error("the purge deleted another recently deleted item's attachment")
	}
}
