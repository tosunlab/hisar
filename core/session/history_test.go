package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/item"
)

// historyTestServer serves an offline test account and the history of one item, which the test replaces.
type historyTestServer struct {
	account      offlineTestAccount
	history      atomic.Pointer[[]apitypes.Item]
	historyCalls atomic.Int32
}

func startHistoryTestServer(t *testing.T) (*historyTestServer, *Session) {
	t.Helper()
	server := &historyTestServer{account: createOfflineTestAccount(t)}
	server.history.Store(&[]apitypes.Item{})
	base := server.account.server.createHandler()
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && request.URL.Path == "/api/v1/vaults/"+server.account.vaultID+"/items/item-1/history" {
			server.historyCalls.Add(1)
			writeTestJSON(writer, http.StatusOK, *server.history.Load())
			return
		}
		base.ServeHTTP(writer, request)
	}))
	t.Cleanup(httpServer.Close)
	server.account.apiClient.BaseURL = httpServer.URL
	unlocked, err := Unlock(context.Background(), server.account.apiClient, nil, server.account.password, server.account.secretKey)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlocked.Lock)
	return server, unlocked
}

// sealHistoryVersion seals vaultItem as the item's version under vaultKey, written at updatedAt.
func sealHistoryVersion(t *testing.T, vaultKey []byte, vaultID string, vaultItem item.Item, isDeleted bool, updatedAt time.Time) apitypes.Item {
	t.Helper()
	revision := uuid.Must(uuid.NewV7()).String()
	overview, err := json.Marshal(vaultItem.Overview)
	if err != nil {
		t.Fatal(err)
	}
	details, err := json.Marshal(vaultItem.Details)
	if err != nil {
		t.Fatal(err)
	}
	sealedOverview, sealedDetails, err := sealItemParts(vaultKey, vaultID, "item-1", revision, overview, details)
	if err != nil {
		t.Fatal(err)
	}
	return apitypes.Item{ID: "item-1", Revision: revision, Deleted: isDeleted, Overview: sealedOverview, Details: sealedDetails, UpdatedAt: updatedAt, UpdatedBy: "AAAAAA"}
}

func buildHistoryItem(password string) item.Item {
	return item.Item{Overview: item.Overview{Title: "GitHub", Username: "ada"}, Details: item.Details{Password: password}}
}

func TestItemHistoryOpensEachVersionNewestFirst(t *testing.T) {
	server, unlocked := startHistoryTestServer(t)
	ctx := context.Background()
	vaults, err := unlocked.ListVaults(ctx)
	if err != nil || len(vaults) != 1 {
		t.Fatalf("vaults: %+v %v", vaults, err)
	}
	vault := &vaults[0]
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	server.history.Store(&[]apitypes.Item{
		sealHistoryVersion(t, vault.Key, vault.ID, buildHistoryItem("first"), false, start),
		sealHistoryVersion(t, vault.Key, vault.ID, item.Item{}, true, start.Add(2*time.Hour)),
		sealHistoryVersion(t, vault.Key, vault.ID, buildHistoryItem("second"), false, start.Add(time.Hour)),
	})
	versions, err := unlocked.GetItemHistory(ctx, vault, "item-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 3 || !versions[0].IsDeleted || versions[0].Item != nil {
		t.Fatalf("the deletion is not the newest version: %+v", versions)
	}
	if versions[1].Item == nil || versions[1].Item.Details.Password != "second" || versions[2].Item == nil || versions[2].Item.Details.Password != "first" {
		t.Fatalf("versions did not open newest first: %+v", versions)
	}
	if versions[1].UpdatedBy != "AAAAAA" || !versions[1].UpdatedAt.Equal(start.Add(time.Hour)) || versions[1].Item.Revision != versions[1].Revision {
		t.Fatalf("version metadata: %+v", versions[1])
	}
	if !slices.Equal(versions[1].ChangedFields, []string{"Password"}) || len(versions[0].ChangedFields) != 0 || len(versions[2].ChangedFields) != 0 {
		t.Fatalf("changed fields: %q %q %q", versions[0].ChangedFields, versions[1].ChangedFields, versions[2].ChangedFields)
	}
	if server.historyCalls.Load() != 1 {
		t.Fatalf("history fetched %d times for versions that all opened", server.historyCalls.Load())
	}
}

// TestItemHistoryAfterKeyRotation: another device rotated the vault key after this one listed the vault. The server
// replaced the history with versions under the new key; one version sealed with a key this member never held stays
// unavailable while the others open.
func TestItemHistoryAfterKeyRotation(t *testing.T) {
	server, unlocked := startHistoryTestServer(t)
	ctx := context.Background()
	vaults, err := unlocked.ListVaults(ctx)
	if err != nil || len(vaults) != 1 {
		t.Fatalf("vaults: %+v %v", vaults, err)
	}
	vault := &vaults[0]
	oldKey := append([]byte{}, vault.Key...)

	rotatedKey, neverHeldKey := make([]byte, 32), make([]byte, 32)
	rand.Read(rotatedKey)
	rand.Read(neverHeldKey)
	account := server.account.server
	wrappedKey, err := crypt.WrapVaultKey(account.account.PublicKeys.KEM, vault.ID, account.account.AccountID, rotatedKey)
	if err != nil {
		t.Fatal(err)
	}
	encryptedName, err := crypt.SealVaultName(rotatedKey, vault.ID, []byte("Family"))
	if err != nil {
		t.Fatal(err)
	}
	account.mutex.Lock()
	account.vaults[0].WrappedKey, account.vaults[0].EncName, account.vaults[0].KeyGeneration = wrappedKey, encryptedName, 2
	account.mutex.Unlock()
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	server.history.Store(&[]apitypes.Item{
		sealHistoryVersion(t, neverHeldKey, vault.ID, buildHistoryItem("before you joined"), false, start),
		sealHistoryVersion(t, rotatedKey, vault.ID, buildHistoryItem("rotated"), false, start.Add(time.Hour)),
		sealHistoryVersion(t, rotatedKey, vault.ID, buildHistoryItem("after rotation"), false, start.Add(2*time.Hour)),
	})

	versions, err := unlocked.GetItemHistory(ctx, vault, "item-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 3 {
		t.Fatalf("versions: %+v", versions)
	}
	if versions[0].Item == nil || versions[0].Item.Details.Password != "after rotation" || versions[1].Item == nil || versions[1].Item.Details.Password != "rotated" {
		t.Fatalf("versions under the rotated key did not open: %+v", versions)
	}
	if !versions[2].IsUnavailable || versions[2].Item != nil || versions[2].IsDeleted {
		t.Fatalf("a version under a key this member never held was not reported unavailable: %+v", versions[2])
	}
	if vault.KeyGeneration != 2 || string(vault.Key) == string(oldKey) {
		t.Fatalf("the vault was not reloaded with the rotated key: generation %d", vault.KeyGeneration)
	}
	if server.historyCalls.Load() != 2 {
		t.Fatalf("history fetched %d times; want once with the stale key and once after reloading", server.historyCalls.Load())
	}
}
