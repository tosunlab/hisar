package api

import (
	"bytes"
	"context"
	"testing"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

// TestItemHistoryAcrossKeyRotation opens an item's history before and after an owner rotates the vault key, from a
// member whose copy of the vault still holds the old key.
func TestItemHistoryAcrossKeyRotation(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	ctx := context.Background()
	aliceInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "alice@example.com", apitypes.RoleAdmin, nil))
	alice, _, err := session.SignUp(ctx, apiclient.New(baseURL), aliceInvite.Token, "alice@example.com", "Alice", []byte("alice password"), testDevice)
	if err != nil {
		t.Fatal(err)
	}
	recorder := attachMailRecorder(server)
	requireValue[*apitypes.InvitationSentResponse](t)(alice.Client.Invite(ctx, &apitypes.InviteRequest{Email: "bob@example.com"}))
	bob, _, err := session.SignUp(ctx, apiclient.New(baseURL), findInviteToken(t, server, recorder, "bob@example.com"), "bob@example.com", "Bob", []byte("bob password"), testDevice)
	if err != nil {
		t.Fatal(err)
	}

	family := requireValue[*session.Vault](t)(alice.CreateVault(ctx, "Family", apitypes.VaultShared))
	netflix := &item.Item{Overview: item.Overview{Title: "Netflix"}, Details: item.Details{Password: "first"}}
	requireValue[*item.Item](t)(alice.SaveItem(ctx, family, netflix))
	netflix.Details.Password = "second"
	requireValue[*item.Item](t)(alice.SaveItem(ctx, family, netflix))
	shareThroughInvitation(t, alice, bob, family, apitypes.VaultReader)
	bobFamily := requireValue[*session.Vault](t)(bob.FindVault(ctx, "Family"))

	versions := requireValue[[]session.ItemVersion](t)(bob.GetItemHistory(ctx, bobFamily, netflix.ID))
	if len(versions) != 2 || versions[0].Item == nil || versions[0].Item.Details.Password != "second" || versions[1].Item == nil || versions[1].Item.Details.Password != "first" {
		t.Fatalf("history before the rotation: %+v", versions)
	}
	if versions[0].UpdatedBy != alice.AccountID || bob.NameVersionAuthors(ctx, versions)[alice.AccountID] != "Alice" {
		t.Errorf("author of %+v", versions[0])
	}
	if _, err := bob.RestoreItemVersion(ctx, bobFamily, versions[0].Item, versions[1].Revision); err != session.ErrRestoreNotAllowed {
		t.Errorf("a reader restored a version: %v", err)
	}

	staleKey := append([]byte{}, bobFamily.Key...)
	if err := alice.RotateVaultKey(ctx, family, []session.AccessGrant{{AccountID: alice.AccountID, Role: apitypes.VaultOwner}, {AccountID: bob.AccountID, Role: apitypes.VaultReader}}); err != nil {
		t.Fatal(err)
	}
	rotatedItems := requireValue[[]item.Item](t)(alice.ListItems(ctx, family))
	if len(rotatedItems) != 1 {
		t.Fatalf("items after the rotation: %+v", rotatedItems)
	}
	netflix = &rotatedItems[0]
	netflix.Details.Password = "third"
	requireValue[*item.Item](t)(alice.SaveItem(ctx, family, netflix))

	// The rotation replaced the history with one version under the new key; Bob's copy still has the old key.
	versions = requireValue[[]session.ItemVersion](t)(bob.GetItemHistory(ctx, bobFamily, netflix.ID))
	if len(versions) != 2 || versions[0].Item == nil || versions[0].Item.Details.Password != "third" || versions[1].Item == nil || versions[1].Item.Details.Password != "second" {
		t.Fatalf("history after the rotation: %+v", versions)
	}
	if bytes.Equal(bobFamily.Key, staleKey) || bobFamily.KeyGeneration != family.KeyGeneration {
		t.Errorf("Bob's vault was not reloaded with the rotated key: generation %d, want %d", bobFamily.KeyGeneration, family.KeyGeneration)
	}

	current := *netflix
	restored := requireValue[*item.Item](t)(alice.RestoreItemVersion(ctx, family, &current, versions[1].Revision))
	if restored.Details.Password != "second" {
		t.Errorf("restored %+v", restored)
	}
	items := requireValue[[]item.Item](t)(bob.ListItems(ctx, bobFamily))
	if len(items) != 1 || items[0].Details.Password != "second" || items[0].Revision != restored.Revision {
		t.Errorf("Bob's items after the restore: %+v", items)
	}
	versions = requireValue[[]session.ItemVersion](t)(bob.GetItemHistory(ctx, bobFamily, netflix.ID))
	if len(versions) != 3 || versions[0].Revision != restored.Revision || len(versions[0].ChangedFields) != 1 || versions[0].ChangedFields[0] != "Password" {
		t.Errorf("history after the restore: %+v", versions)
	}
}
