package app

import (
	"errors"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/session"
)

func TestRestoreItemBringsBackADeletedItemWithItsID(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "GitHub", Username: "alice", Password: "github-password"})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetItemFavorite(test.personalID, saved.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteItem(test.personalID, saved.ID); err != nil {
		t.Fatal(err)
	}
	if _, isListed := listItemsByTitle(t, service, test.personalID)["GitHub"]; isListed {
		t.Fatal("the deleted item is still listed")
	}

	trashedItems, err := service.ListTrash(test.personalID)
	if err != nil {
		t.Fatal(err)
	}
	if len(trashedItems) != 1 || trashedItems[0].Item.ID != saved.ID || trashedItems[0].Item.Title != "GitHub" || trashedItems[0].Item.Password != "" {
		t.Fatalf("trash = %+v", trashedItems)
	}
	deletedAt, _ := time.Parse(time.RFC3339, trashedItems[0].DeletedAt)
	expiresAt, _ := time.Parse(time.RFC3339, trashedItems[0].ExpiresAt)
	if expiresAt.Sub(deletedAt) != 30*24*time.Hour {
		t.Errorf("deleted at %s, expires at %s", trashedItems[0].DeletedAt, trashedItems[0].ExpiresAt)
	}

	restored, err := service.RestoreItem(test.personalID, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != saved.ID || restored.Password != "github-password" || restored.Revision == saved.Revision || !restored.IsFavorite {
		t.Errorf("restored = %+v", restored)
	}
	if listed := listItemsByTitle(t, service, test.personalID)["GitHub"]; listed.ID != saved.ID {
		t.Errorf("Personal lists %+v", listed)
	}
	if trashedItems, err := service.ListTrash(test.personalID); err != nil || len(trashedItems) != 0 {
		t.Errorf("trash after the restore = %+v, %v", trashedItems, err)
	}
	if _, err := service.RestoreItem(test.personalID, saved.ID); !errors.Is(err, session.ErrNotInTrash) {
		t.Errorf("restoring twice: %v", err)
	}
}

func TestMovedItemIsNotInTheTrash(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "GitHub"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.MoveItem(test.personalID, saved.ID, test.familyID); err != nil {
		t.Fatal(err)
	}
	if trashedItems, err := service.ListTrash(test.personalID); err != nil || len(trashedItems) != 0 {
		t.Errorf("trash = %+v, %v", trashedItems, err)
	}
}

func TestListTrashOnAServerWithoutIt(t *testing.T) {
	test := createUnlockedTestService(t)
	test.apiServer.mutex.Lock()
	test.apiServer.isTrashUnsupported = true
	test.apiServer.mutex.Unlock()
	if _, err := test.service.ListTrash(test.personalID); !errors.Is(err, session.ErrTrashUnsupported) {
		t.Errorf("ListTrash = %v", err)
	}
}
