package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

func TestRestoreDeletedItem(t *testing.T) {
	baseURL, server, databaseURL := setupServer(t)
	attachMailRecorder(server)
	ctx := context.Background()
	alice := signUpTestAccount(t, ctx, server, baseURL, "alice@example.com", apitypes.RoleMember)
	carol := signUpTestAccount(t, ctx, server, baseURL, "carol@example.com", apitypes.RoleMember)
	work := requireValue[*session.Vault](t)(alice.CreateVault(ctx, "Work", apitypes.VaultShared))
	shareThroughInvitation(t, alice, carol, work, apitypes.VaultReader)

	github := &item.Item{Overview: item.Overview{Title: "GitHub", Username: "alice"}, Details: item.Details{Password: "github-password"}}
	if _, err := alice.SaveItem(ctx, work, github); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.DeleteItem(ctx, work, github); err != nil {
		t.Fatal(err)
	}
	if _, isFound := findTestItem(t, alice, work, github.ID); isFound {
		t.Fatal("the deleted item is still listed")
	}

	// Every member sees the trash; only a member who can write the vault restores.
	carolWork, _ := findTestVault(t, carol, work.ID)
	carolTrash := requireValue[[]session.TrashedItem](t)(carol.ListTrash(ctx, carolWork))
	if len(carolTrash) != 1 || carolTrash[0].Item.ID != github.ID || carolTrash[0].Item.Details.Password != "github-password" {
		t.Fatalf("carol's trash: %+v", carolTrash)
	}
	_, _, err := carol.RestoreItem(ctx, carolWork, &carolTrash[0])
	expectStatus(t, "a reader restores", err, http.StatusForbidden)

	trash := requireValue[[]session.TrashedItem](t)(alice.ListTrash(ctx, work))
	if len(trash) != 1 || trash[0].DeletedBy != alice.AccountID || trash[0].ExpiresAt().Sub(trash[0].DeletedAt).Hours() != 24*apitypes.TrashRetentionDays {
		t.Fatalf("alice's trash: %+v", trash)
	}
	restored, _, err := alice.RestoreItem(ctx, work, &trash[0])
	if err != nil {
		t.Fatal(err)
	}
	listed, isFound := findTestItem(t, alice, work, github.ID)
	if !isFound || listed.Revision != restored.Revision || listed.Details.Password != "github-password" {
		t.Errorf("restored item: %+v", listed)
	}
	if trash := requireValue[[]session.TrashedItem](t)(alice.ListTrash(ctx, work)); len(trash) != 0 {
		t.Errorf("trash after the restore: %+v", trash)
	}

	// Restoring again from the stale listing is a conflict with the live item.
	if _, current, err := alice.RestoreItem(ctx, work, &trash[0]); !errors.Is(err, session.ErrConflict) || current == nil || current.Revision != restored.Revision {
		t.Errorf("restoring twice: %+v %v", current, err)
	}
	gone := session.TrashedItem{Item: item.Item{ID: uuid.NewString(), Overview: item.Overview{Title: "Gone"}}, Revision: uuid.NewString()}
	if _, _, err := alice.RestoreItem(ctx, work, &gone); !errors.Is(err, session.ErrNotInTrash) {
		t.Errorf("restoring an item that is not in the trash: %v", err)
	}
	if !slices.Contains(listAuditTypes(t, databaseURL), "item_restored") {
		t.Errorf("audit events: %v", listAuditTypes(t, databaseURL))
	}
}
