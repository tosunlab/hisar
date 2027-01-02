package crypt

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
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

func TestSecurityKeyApprovalVector(t *testing.T) {
	binding := SecurityKeyBinding{AccountID: "ABC123", DeviceID: "device-1", CredentialID: countingBytes(0, 16)}
	publicKey, err := OpenSecurityKeyCredentialPublicKey(countingBytes(64, 32), decodeHex(t, vectorSecurityKeySealedCredentialPublicKey), binding)
	if err != nil || hex.EncodeToString(publicKey) != vectorSecurityKeyCredentialPublicKey {
		t.Fatalf("public key = %x, %v", publicKey, err)
	}
	challenge := BuildSecurityKeyApprovalChallenge("ABC123", "device-1", "request-1", "allow \"iTerm2\" to push to github.com")
	if hex.EncodeToString(challenge) != vectorSecurityKeyApprovalChallenge {
		t.Fatalf("challenge = %x", challenge)
	}
}

func TestSecurityKeySignatureVerifies(t *testing.T) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _ := privateKey.PublicKey.Bytes()
	binding := SecurityKeyBinding{AccountID: "ABC123", DeviceID: "device-1", CredentialID: []byte("credential")}
	userKey := GenerateKey()
	sealed, err := SealSecurityKeyCredentialPublicKey(userKey, publicKey, binding)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSecurityKeyCredentialPublicKey(GenerateKey(), sealed, binding); !errors.Is(err, ErrDecrypt) {
		t.Errorf("opened without K_user: %v", err)
	}
	if _, err := OpenSecurityKeyCredentialPublicKey(userKey, sealed, SecurityKeyBinding{AccountID: "ABC123", DeviceID: "device-2", CredentialID: []byte("credential")}); !errors.Is(err, ErrDecrypt) {
		t.Errorf("opened for another device: %v", err)
	}
	if _, err := SealSecurityKeyCredentialPublicKey(userKey, []byte("not a point"), binding); err == nil {
		t.Error("sealed a malformed public key")
	}

	authenticatorData := []byte("authenticator data")
	clientDataHash := BuildSecurityKeyApprovalChallenge("ABC123", "device-1", "request-1", "approve")
	signed := sha256.Sum256(append(bytes.Clone(authenticatorData), clientDataHash...))
	signature, err := ecdsa.SignASN1(rand.Reader, privateKey, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySecurityKeySignature(publicKey, authenticatorData, clientDataHash, signature); err != nil {
		t.Fatalf("verify: %v", err)
	}
	other := BuildSecurityKeyApprovalChallenge("ABC123", "device-1", "request-2", "approve")
	if err := VerifySecurityKeySignature(publicKey, authenticatorData, other, signature); !errors.Is(err, ErrBadSecurityKeySignature) {
		t.Errorf("a signature for another request verified: %v", err)
	}
	otherKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	otherPublicKey, _ := otherKey.PublicKey.Bytes()
	if err := VerifySecurityKeySignature(otherPublicKey, authenticatorData, clientDataHash, signature); !errors.Is(err, ErrBadSecurityKeySignature) {
		t.Errorf("another key's public key verified: %v", err)
	}
}
