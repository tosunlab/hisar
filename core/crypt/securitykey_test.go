package crypt

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func countingBytes(start, count int) []byte {
	encoded := make([]byte, count)
	for index := range encoded {
		encoded[index] = byte(start + index)
	}
	return encoded
}

func TestSecurityKeyUnlockVector(t *testing.T) {
	binding := SecurityKeyBinding{AccountID: "ABC123", DeviceID: "device-1", CredentialID: countingBytes(0, 16)}
	prfOutput := countingBytes(0, 32)
	wrappingKey, err := DeriveSecurityKeyWrappingKey(prfOutput, binding)
	if err != nil || hex.EncodeToString(wrappingKey) != vectorSecurityKeyWrappingKey {
		t.Fatalf("wrapping key = %x, %v", wrappingKey, err)
	}
	unlock := SecurityKeyUnlock{
		SealedSeed:      decodeHex(t, vectorSecurityKeySealedSeed),
		SealedPublicKey: decodeHex(t, vectorSecurityKeySealedPublicKey),
		SealedUnlockKey: decodeHex(t, vectorSecurityKeySealedUnlockKey),
	}
	accountUnlockKey, err := unlock.Open(prfOutput, binding)
	if err != nil || !bytes.Equal(accountUnlockKey, countingBytes(32, 32)) {
		t.Fatalf("opened %x, %v", accountUnlockKey, err)
	}
	resealed, err := unlock.Reseal(countingBytes(64, 32), countingBytes(96, 32), binding)
	if err != nil {
		t.Fatal(err)
	}
	if accountUnlockKey, err := resealed.Open(prfOutput, binding); err != nil || !bytes.Equal(accountUnlockKey, countingBytes(96, 32)) {
		t.Fatalf("resealed opened %x, %v", accountUnlockKey, err)
	}
}

func TestSecurityKeyUnlockRefusesOtherInputs(t *testing.T) {
	binding := SecurityKeyBinding{AccountID: "ABC123", DeviceID: "device-1", CredentialID: []byte("credential")}
	prfOutput, userKey, accountUnlockKey := GenerateKey(), GenerateKey(), GenerateKey()
	unlock, err := NewSecurityKeyUnlock(prfOutput, userKey, accountUnlockKey, binding)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := unlock.Open(prfOutput, binding); err != nil || !bytes.Equal(opened, accountUnlockKey) {
		t.Fatalf("opened %x, %v", opened, err)
	}
	others := map[string]SecurityKeyBinding{
		"another account":    {AccountID: "XYZ789", DeviceID: binding.DeviceID, CredentialID: binding.CredentialID},
		"another device":     {AccountID: binding.AccountID, DeviceID: "device-2", CredentialID: binding.CredentialID},
		"another credential": {AccountID: binding.AccountID, DeviceID: binding.DeviceID, CredentialID: []byte("other")},
	}
	for name, other := range others {
		if _, err := unlock.Open(prfOutput, other); !errors.Is(err, ErrDecrypt) {
			t.Errorf("%s: opened, %v", name, err)
		}
		if _, err := unlock.Reseal(userKey, accountUnlockKey, other); !errors.Is(err, ErrDecrypt) {
			t.Errorf("%s: resealed, %v", name, err)
		}
	}
	if _, err := unlock.Open(GenerateKey(), binding); !errors.Is(err, ErrDecrypt) {
		t.Errorf("another security key opened it: %v", err)
	}
	if _, err := unlock.Reseal(GenerateKey(), accountUnlockKey, binding); !errors.Is(err, ErrDecrypt) {
		t.Errorf("resealed without K_user: %v", err)
	}
	if _, err := unlock.Open(prfOutput[:16], binding); !errors.Is(err, ErrBadSecurityKeyPRFOutput) {
		t.Errorf("short PRF output: %v", err)
	}

	// A public key a writer of the device state put in is refused: it is not sealed with K_user.
	forged, err := NewSecurityKeyUnlock(GenerateKey(), GenerateKey(), GenerateKey(), binding)
	if err != nil {
		t.Fatal(err)
	}
	unlock.SealedPublicKey = forged.SealedPublicKey
	if _, err := unlock.Reseal(userKey, accountUnlockKey, binding); !errors.Is(err, ErrDecrypt) {
		t.Errorf("resealed to a substituted public key: %v", err)
	}
}
