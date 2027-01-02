package crypt

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func createSeededKeyset(t *testing.T, first byte) *Keyset {
	t.Helper()
	seeds := make([]byte, 3*seedSize)
	for index := range seeds {
		seeds[index] = first + byte(index)
	}
	keyset, err := decodeKeyset(seeds)
	if err != nil {
		t.Fatal(err)
	}
	return keyset
}

func TestServiceAccountVectors(t *testing.T) {
	secret := decodeHex(t, "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	keys, err := DeriveServiceAccountKeys(secret, vectorServiceAccountID)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(keys.AuthKey); got != vectorServiceAccountAuthKey {
		t.Errorf("AuthKey = %s", got)
	}
	if got := hex.EncodeToString(keys.UnlockKey); got != vectorServiceAccountUnlockKey {
		t.Errorf("UnlockKey = %s", got)
	}
	if got := hex.EncodeToString(ComputeServiceAccountVerifier(vectorServiceAccountID, keys.AuthKey)); got != vectorServiceAccountVerifier {
		t.Errorf("verifier = %s", got)
	}
	keyset, err := DecryptServiceAccountKeyset(keys.UnlockKey, vectorServiceAccountID, decodeHex(t, vectorServiceAccountKeyset))
	if err != nil {
		t.Fatal(err)
	}
	expected := createSeededKeyset(t, 0)
	if !bytes.Equal(keyset.encode(), expected.encode()) {
		t.Error("the sealed keyset is not the seeded one")
	}
	creator := createSeededKeyset(t, 96)
	publicKeys := keyset.GetPublicKeys(vectorServiceAccountID)
	if got := hex.EncodeToString(creator.SignServiceAccountKeys(vectorServiceAccountID, "ABC123", publicKeys)); got != vectorServiceAccountKeysSignature {
		t.Errorf("creator signature = %s", got)
	}
	if name, err := OpenServiceAccountName(secret, "ABC123", vectorServiceAccountID, decodeHex(t, vectorServiceAccountName)); err != nil || string(name) != "deploy" {
		t.Errorf("name: %q, %v", name, err)
	}
}

func TestServiceAccountKeysAreBoundToTheirContext(t *testing.T) {
	secret := GenerateServiceAccountSecret()
	keys, err := DeriveServiceAccountKeys(secret, "sa-1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(keys.AuthKey, keys.UnlockKey) {
		t.Fatal("the auth key is the unlock key")
	}
	otherKeys, _ := DeriveServiceAccountKeys(secret, "sa-2")
	if bytes.Equal(keys.AuthKey, otherKeys.AuthKey) {
		t.Error("the ID does not salt the derivation")
	}
	if _, err := DeriveServiceAccountKeys(secret[:16], "sa-1"); !errors.Is(err, ErrBadServiceAccountSecret) {
		t.Errorf("short secret: %v", err)
	}

	keyset, _ := GenerateKeyset()
	sealed, err := keyset.EncryptForServiceAccount(keys.UnlockKey, "sa-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecryptServiceAccountKeyset(keys.UnlockKey, "sa-2", sealed); err == nil {
		t.Error("opened under another service account ID")
	}
	if _, err := DecryptKeyset(keys.UnlockKey, "sa-1", sealed); err == nil {
		t.Error("opened as an account keyset")
	}
	if _, err := DecryptServiceAccountKeyset(keys.AuthKey, "sa-1", sealed); err == nil {
		t.Error("opened with the auth key")
	}

	creator, _ := GenerateKeyset()
	publicKeys := keyset.GetPublicKeys("sa-1")
	signature := creator.SignServiceAccountKeys("sa-1", "ABC123", publicKeys)
	if err := VerifyServiceAccountKeys(creator.GetSigningPublicKey(), "sa-1", "ABC123", publicKeys, signature); err != nil {
		t.Fatal(err)
	}
	substituted, _ := GenerateKeyset()
	if err := VerifyServiceAccountKeys(creator.GetSigningPublicKey(), "sa-1", "ABC123", substituted.GetPublicKeys("sa-1"), signature); !errors.Is(err, ErrBadSignature) {
		t.Errorf("substituted keys: %v", err)
	}
	if err := VerifyServiceAccountKeys(creator.GetSigningPublicKey(), "sa-1", "XYZ789", publicKeys, signature); !errors.Is(err, ErrBadSignature) {
		t.Errorf("another creator: %v", err)
	}

	// A vault key wrapped to the service account opens only with its own ID, as for a member (docs/docs/security/cryptography.md#vault-keys).
	vaultKey := GenerateKey()
	wrapped, err := WrapVaultKey(publicKeys.KEM, "vault-1", "sa-1", vaultKey)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := keyset.UnwrapVaultKey("vault-1", "sa-1", wrapped); err != nil || !bytes.Equal(opened, vaultKey) {
		t.Fatalf("unwrap: %v", err)
	}
	if _, err := keyset.UnwrapVaultKey("vault-1", "ABC123", wrapped); err == nil {
		t.Error("unwrapped for another recipient")
	}
}
