package crypt

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// ServiceAccountSecretSize is the size of a service account token's secret: 256 bits, so the server can check a
// derived credential directly, without OPAQUE or password stretching (docs/docs/security/service-accounts.md).
const ServiceAccountSecretSize = 32

const (
	serviceAccountAuthLabel     = "hisar/v1/service-account-auth"
	serviceAccountUnlockLabel   = "hisar/v1/service-account-unlock"
	serviceAccountVerifierLabel = "hisar/v1/service-account-verifier"
	serviceAccountKeysetLabel   = "hisar/v1/service-account-keyset"
	serviceAccountKeyLabel      = "hisar/v1/service-account-key"
	serviceAccountNameLabel     = "hisar/v1/service-account-name"
)

var ErrBadServiceAccountSecret = errors.New("crypt: service account secret must be 32 bytes")

// ServiceAccountKeys are derived from a token's secret: AuthKey proves the token to the server, which stores only its
// verifier; UnlockKey opens the service account's keyset and never leaves the client.
type ServiceAccountKeys struct {
	AuthKey   []byte
	UnlockKey []byte
}

func (keys *ServiceAccountKeys) Wipe() {
	clear(keys.AuthKey)
	clear(keys.UnlockKey)
}

// GenerateServiceAccountSecret returns a new token secret from the OS CSPRNG.
func GenerateServiceAccountSecret() []byte {
	secret := make([]byte, ServiceAccountSecretSize)
	rand.Read(secret)
	return secret
}

// DeriveServiceAccountKeys derives the two independent keys of a service account token, salted with its ID.
func DeriveServiceAccountKeys(secret []byte, serviceAccountID string) (*ServiceAccountKeys, error) {
	if len(secret) != ServiceAccountSecretSize {
		return nil, ErrBadServiceAccountSecret
	}
	authKey, err := hkdf.Key(sha256.New, secret, []byte(serviceAccountID), serviceAccountAuthLabel, KeySize)
	if err != nil {
		return nil, err
	}
	unlockKey, err := hkdf.Key(sha256.New, secret, []byte(serviceAccountID), serviceAccountUnlockLabel, KeySize)
	if err != nil {
		clear(authKey)
		return nil, err
	}
	return &ServiceAccountKeys{AuthKey: authKey, UnlockKey: unlockKey}, nil
}

// ComputeServiceAccountVerifier is what the server stores and compares, in constant time, with the verifier of the
// AuthKey a sign-in presents. AuthKey has 256 bits, so a stolen verifier cannot be inverted by guessing.
func ComputeServiceAccountVerifier(serviceAccountID string, authKey []byte) []byte {
	digest := sha256.Sum256(encodeContext(serviceAccountVerifierLabel, serviceAccountID, string(authKey)))
	return digest[:]
}

// EncryptForServiceAccount seals the keyset with a service account's UnlockKey, bound to its ID.
func (keyset *Keyset) EncryptForServiceAccount(unlockKey []byte, serviceAccountID string) ([]byte, error) {
	plaintext := keyset.encode()
	defer clear(plaintext)
	return Seal(unlockKey, plaintext, encodeContext(serviceAccountKeysetLabel, serviceAccountID))
}

func DecryptServiceAccountKeyset(unlockKey []byte, serviceAccountID string, ciphertext []byte) (*Keyset, error) {
	plaintext, err := Open(unlockKey, ciphertext, encodeContext(serviceAccountKeysetLabel, serviceAccountID))
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)
	return decodeKeyset(plaintext)
}

func encodeServiceAccountKeys(serviceAccountID, creatorID string, publicKeys PublicKeys) []byte {
	return encodeContext(serviceAccountKeyLabel, serviceAccountID, creatorID, string(publicKeys.KEM), string(publicKeys.Sign))
}

// SignServiceAccountKeys is the creator's signature over a service account's public keys, so the creator's devices
// wrap vault keys only to the keys they generated, never to keys a server substituted.
func (keyset *Keyset) SignServiceAccountKeys(serviceAccountID, creatorID string, publicKeys PublicKeys) []byte {
	return ed25519.Sign(keyset.signingPrivateKey, encodeServiceAccountKeys(serviceAccountID, creatorID, publicKeys))
}

// VerifyServiceAccountKeys checks the creator's signature and the service account's own KEM key signature.
func VerifyServiceAccountKeys(creatorSigningKey []byte, serviceAccountID, creatorID string, publicKeys PublicKeys, signature []byte) error {
	if len(creatorSigningKey) != ed25519.PublicKeySize || !ed25519.Verify(creatorSigningKey, encodeServiceAccountKeys(serviceAccountID, creatorID, publicKeys), signature) {
		return ErrBadSignature
	}
	return publicKeys.Verify(serviceAccountID)
}

// SealServiceAccountName seals a service account's name with the creator's K_user: only the creator reads it.
func SealServiceAccountName(userKey []byte, accountID, serviceAccountID string, name []byte) ([]byte, error) {
	return Seal(userKey, name, encodeContext(serviceAccountNameLabel, accountID, serviceAccountID))
}

func OpenServiceAccountName(userKey []byte, accountID, serviceAccountID string, ciphertext []byte) ([]byte, error) {
	return Open(userKey, ciphertext, encodeContext(serviceAccountNameLabel, accountID, serviceAccountID))
}
