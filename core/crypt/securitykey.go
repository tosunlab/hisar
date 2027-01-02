package crypt

import (
	"crypto/hkdf"
	"crypto/hpke"
	"crypto/sha256"
	"errors"
)

// Security key unlock (docs/docs/security/accounts.md#security-keys): a FIDO2 security key's PRF output opens a device-local copy of the account unlock
// key. Each enrolled key has a hybrid KEM key pair of its own. The PRF output wraps its seed; the account unlock key is
// sealed to its public key, so a new account unlock key (a master password change) is sealed again without a touch of
// every key; and the public key is sealed with K_user, so a program that can write the device state cannot substitute
// a public key of its own for that reseal.
const (
	securityKeyWrappingLabel  = "hisar/v1/security-key-wrapping"
	securityKeySeedLabel      = "hisar/v1/security-key-seed"
	securityKeyPublicKeyLabel = "hisar/v1/security-key-public-key"
	securityKeyUnlockKeyLabel = "hisar/v1/security-key-unlock-key"

	// SecurityKeyPRFOutputSize is the size of a PRF (hmac-secret) output.
	SecurityKeyPRFOutputSize = 32
)

var ErrBadSecurityKeyPRFOutput = errors.New("crypt: security key PRF output must be 32 bytes")

// SecurityKeyBinding names what an enrollment belongs to: the account, this device and the credential on the key.
type SecurityKeyBinding struct {
	AccountID    string
	DeviceID     string
	CredentialID []byte
}

func (binding SecurityKeyBinding) encode(label string) []byte {
	return encodeContext(label, binding.AccountID, binding.DeviceID, string(binding.CredentialID))
}

// SecurityKeyUnlock is what the device keeps for one enrolled security key.
type SecurityKeyUnlock struct {
	// SealedSeed is the KEM key pair's seed, sealed with the key derived from the PRF output.
	SealedSeed []byte
	// SealedPublicKey is the KEM public key, sealed with K_user.
	SealedPublicKey []byte
	// SealedUnlockKey is the account unlock key, sealed to the KEM public key.
	SealedUnlockKey []byte
}

// DeriveSecurityKeyWrappingKey turns a security key's PRF output into the key that seals its enrollment's seed.
func DeriveSecurityKeyWrappingKey(prfOutput []byte, binding SecurityKeyBinding) ([]byte, error) {
	if len(prfOutput) != SecurityKeyPRFOutputSize {
		return nil, ErrBadSecurityKeyPRFOutput
	}
	return hkdf.Key(sha256.New, prfOutput, nil, string(binding.encode(securityKeyWrappingLabel)), KeySize)
}

// NewSecurityKeyUnlock makes an enrollment for the security key whose PRF output is prfOutput.
func NewSecurityKeyUnlock(prfOutput, userKey, accountUnlockKey []byte, binding SecurityKeyBinding) (SecurityKeyUnlock, error) {
	if len(userKey) != KeySize || len(accountUnlockKey) != KeySize {
		return SecurityKeyUnlock{}, ErrBadKeySize
	}
	wrappingKey, err := DeriveSecurityKeyWrappingKey(prfOutput, binding)
	if err != nil {
		return SecurityKeyUnlock{}, err
	}
	defer clear(wrappingKey)
	seed := GenerateKey()
	defer clear(seed)
	privateKey, err := hybridKeyEncapsulation.DeriveKeyPair(seed)
	if err != nil {
		return SecurityKeyUnlock{}, err
	}
	publicKey := privateKey.PublicKey().Bytes()
	wipeKEMPrivateKey(privateKey)
	var unlock SecurityKeyUnlock
	if unlock.SealedSeed, err = Seal(wrappingKey, seed, binding.encode(securityKeySeedLabel)); err != nil {
		return SecurityKeyUnlock{}, err
	}
	if unlock.SealedPublicKey, err = Seal(userKey, publicKey, binding.encode(securityKeyPublicKeyLabel)); err != nil {
		return SecurityKeyUnlock{}, err
	}
	if unlock.SealedUnlockKey, err = sealToAccount(publicKey, binding.encode(securityKeyUnlockKeyLabel), accountUnlockKey); err != nil {
		return SecurityKeyUnlock{}, err
	}
	return unlock, nil
}

// Reseal seals a new account unlock key to the enrollment's public key, which only K_user opens, without the security
// key. An enrollment whose public key does not open fails with ErrDecrypt and must be dropped.
func (unlock SecurityKeyUnlock) Reseal(userKey, accountUnlockKey []byte, binding SecurityKeyBinding) (SecurityKeyUnlock, error) {
	if len(accountUnlockKey) != KeySize {
		return SecurityKeyUnlock{}, ErrBadKeySize
	}
	publicKey, err := Open(userKey, unlock.SealedPublicKey, binding.encode(securityKeyPublicKeyLabel))
	if err != nil {
		return SecurityKeyUnlock{}, err
	}
	sealedUnlockKey, err := sealToAccount(publicKey, binding.encode(securityKeyUnlockKeyLabel), accountUnlockKey)
	if err != nil {
		return SecurityKeyUnlock{}, err
	}
	return SecurityKeyUnlock{SealedSeed: unlock.SealedSeed, SealedPublicKey: unlock.SealedPublicKey, SealedUnlockKey: sealedUnlockKey}, nil
}

// Open returns the account unlock key the enrollment keeps, with the security key's PRF output.
func (unlock SecurityKeyUnlock) Open(prfOutput []byte, binding SecurityKeyBinding) ([]byte, error) {
	wrappingKey, err := DeriveSecurityKeyWrappingKey(prfOutput, binding)
	if err != nil {
		return nil, err
	}
	defer clear(wrappingKey)
	seed, err := Open(wrappingKey, unlock.SealedSeed, binding.encode(securityKeySeedLabel))
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	privateKey, err := hybridKeyEncapsulation.DeriveKeyPair(seed)
	if err != nil {
		return nil, err
	}
	defer wipeKEMPrivateKey(privateKey)
	sealed := unlock.SealedUnlockKey
	if len(sealed) < 1 {
		return nil, ErrShortCipher
	}
	if sealed[0] != version1 {
		return nil, ErrBadVersion
	}
	accountUnlockKey, err := hpke.Open(privateKey, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), binding.encode(securityKeyUnlockKeyLabel), sealed[1:])
	if err != nil {
		return nil, ErrDecrypt
	}
	if len(accountUnlockKey) != KeySize {
		clear(accountUnlockKey)
		return nil, ErrDecrypt
	}
	return accountUnlockKey, nil
}

// wipeKEMPrivateKey clears the derived seed the hybrid HPKE key keeps apart from the seed it came from.
func wipeKEMPrivateKey(privateKey hpke.PrivateKey) {
	if seed, err := privateKey.Bytes(); err == nil {
		clear(seed)
	}
}
