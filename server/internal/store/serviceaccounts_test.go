package store

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func createTestServiceAccount(t *testing.T, database *Store, createdBy string) string {
	t.Helper()
	serviceAccountID := uuid.NewString()
	if err := database.CreateServiceAccount(context.Background(), &ServiceAccount{
		ID: serviceAccountID, CreatedBy: createdBy, EncName: []byte{1}, Verifier: bytes.Repeat([]byte{1}, 32), EncKeyset: []byte{1},
		KEMPub: []byte{1}, SignPub: bytes.Repeat([]byte{1}, 32), KEMSig: bytes.Repeat([]byte{1}, 64), CreatorSig: bytes.Repeat([]byte{1}, 64),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	return serviceAccountID
}

func TestServiceAccountGrantIsLiveOnlyWhileItsCreatorOwnsTheVault(t *testing.T) {
	database := createTestStore(t)
	ctx := context.Background()
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	createTestAccount(t, database, "BBBBBB", "b@example.com")
	vaultID := createTestVault(t, database, "AAAAAA")
	serviceAccountID := createTestServiceAccount(t, database, "AAAAAA")

	if err := database.GrantServiceAccountVault(ctx, "BBBBBB", serviceAccountID, vaultID, []byte{1}, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("another account granted: %v", err)
	}
	if err := database.GrantServiceAccountVault(ctx, "AAAAAA", serviceAccountID, vaultID, []byte{1}, 2); !errors.Is(err, ErrStaleKeyGeneration) {
		t.Errorf("wrong generation: %v", err)
	}
	if err := database.GrantServiceAccountVault(ctx, "AAAAAA", serviceAccountID, vaultID, []byte{1}, 1); err != nil {
		t.Fatal(err)
	}
	vaults, err := database.ListServiceAccountVaults(ctx, serviceAccountID)
	if err != nil || len(vaults) != 1 {
		t.Fatalf("vaults: %+v, %v", vaults, err)
	}
	if _, err := database.pool.Exec(ctx, `UPDATE vault_access SET role = 'reader' WHERE vault_id = $1 AND account_id = 'AAAAAA'`, vaultID); err != nil {
		t.Fatal(err)
	}
	if vaults, err := database.ListServiceAccountVaults(ctx, serviceAccountID); err != nil || len(vaults) != 0 {
		t.Fatalf("grant of a demoted creator is served: %+v, %v", vaults, err)
	}
	if _, _, _, _, err := database.ListServiceAccountChanges(ctx, serviceAccountID, vaultID, 0, 10, 1<<20); !errors.Is(err, ErrNotFound) {
		t.Errorf("changes through a dead grant: %v", err)
	}
}

func TestServiceAccountBudget(t *testing.T) {
	database := createTestStore(t)
	createTestAccount(t, database, "AAAAAA", "a@example.com")
	if _, err := database.pool.Exec(context.Background(), `
		INSERT INTO service_accounts (id, created_by, enc_name, verifier, enc_keyset, kem_pub, sign_pub, kem_sig, creator_sig, expires_at)
		SELECT gen_random_uuid(), 'AAAAAA', '\x01', decode(repeat('01', 32), 'hex'), '\x01', '\x01', decode(repeat('01', 32), 'hex'),
			decode(repeat('01', 64), 'hex'), decode(repeat('01', 64), 'hex'), now() + interval '1 day'
		FROM generate_series(1, $1)`, MaxServiceAccountsPerCreator); err != nil {
		t.Fatal(err)
	}
	err := database.CreateServiceAccount(context.Background(), &ServiceAccount{ID: uuid.NewString(), CreatedBy: "AAAAAA"})
	if !errors.Is(err, ErrServiceAccountBudget) || ExceededResource(err) != "service accounts" {
		t.Errorf("past the budget: %v", err)
	}
}
