package securitykey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"math/big"
)

// PIN/UV auth protocols one and two (CTAP 2.1 §6.5): an ECDH P-256 shared secret with the authenticator, which
// encrypts the PIN hash and the hmac-secret salts and authenticates requests.

var errBadSharedSecret = errors.New("securitykey: malformed PIN protocol data")

// coseKey is an EC2 P-256 key as CTAP encodes key agreement keys.
type coseKey struct {
	KeyType   int    `cbor:"1,keyasint"`
	Algorithm int    `cbor:"3,keyasint"`
	Curve     int    `cbor:"-1,keyasint"`
	X         []byte `cbor:"-2,keyasint"`
	Y         []byte `cbor:"-3,keyasint"`
}

const (
	coseKeyTypeEC2      = 2
	coseCurveP256       = 1
	coseAlgorithmECDHES = -25
)

// sharedSecret is the platform's half of one key agreement.
type sharedSecret struct {
	protocol    int
	platformKey coseKey
	hmacKey     []byte
	aesKey      []byte
}

func encodePublicKey(publicKey *ecdh.PublicKey) coseKey {
	encoded := publicKey.Bytes() // 0x04 || X || Y
	return coseKey{KeyType: coseKeyTypeEC2, Algorithm: coseAlgorithmECDHES, Curve: coseCurveP256, X: encoded[1:33], Y: encoded[33:65]}
}

func decodePublicKey(key coseKey) (*ecdh.PublicKey, error) {
	if key.KeyType != coseKeyTypeEC2 || key.Curve != coseCurveP256 || len(key.X) > 32 || len(key.Y) > 32 {
		return nil, errBadSharedSecret
	}
	encoded := make([]byte, 65)
	encoded[0] = 4
	new(big.Int).SetBytes(key.X).FillBytes(encoded[1:33])
	new(big.Int).SetBytes(key.Y).FillBytes(encoded[33:65])
	return ecdh.P256().NewPublicKey(encoded)
}

// newSharedSecret agrees on a secret with the authenticator's key agreement key.
func newSharedSecret(protocol int, authenticatorKey coseKey) (*sharedSecret, error) {
	peer, err := decodePublicKey(authenticatorKey)
	if err != nil {
		return nil, err
	}
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	z, err := privateKey.ECDH(peer)
	if err != nil {
		return nil, err
	}
	defer clear(z)
	secret, err := deriveSharedSecret(protocol, z)
	if err != nil {
		return nil, err
	}
	secret.platformKey = encodePublicKey(privateKey.PublicKey())
	return secret, nil
}

// deriveSharedSecret is the protocol's KDF over the ECDH result z, which both sides compute.
func deriveSharedSecret(protocol int, z []byte) (*sharedSecret, error) {
	secret := &sharedSecret{protocol: protocol}
	var err error
	switch protocol {
	case 1:
		key := sha256.Sum256(z)
		secret.hmacKey, secret.aesKey = key[:], key[:]
	case 2:
		salt := make([]byte, 32)
		if secret.hmacKey, err = hkdf.Key(sha256.New, z, salt, "CTAP2 HMAC key", 32); err != nil {
			return nil, err
		}
		if secret.aesKey, err = hkdf.Key(sha256.New, z, salt, "CTAP2 AES key", 32); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("securitykey: unsupported PIN protocol")
	}
	return secret, nil
}

func (secret *sharedSecret) wipe() {
	clear(secret.hmacKey)
	clear(secret.aesKey)
}

func (secret *sharedSecret) encrypt(plaintext []byte) ([]byte, error) {
	if len(plaintext)%aes.BlockSize != 0 {
		return nil, errBadSharedSecret
	}
	block, err := aes.NewCipher(secret.aesKey)
	if err != nil {
		return nil, err
	}
	iv := make([]byte, aes.BlockSize)
	if secret.protocol == 2 {
		rand.Read(iv)
	}
	ciphertext := make([]byte, len(plaintext))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, plaintext)
	if secret.protocol == 2 {
		return append(iv, ciphertext...), nil
	}
	return ciphertext, nil
}

func (secret *sharedSecret) decrypt(ciphertext []byte) ([]byte, error) {
	iv := make([]byte, aes.BlockSize)
	if secret.protocol == 2 {
		if len(ciphertext) < aes.BlockSize {
			return nil, errBadSharedSecret
		}
		iv, ciphertext = ciphertext[:aes.BlockSize], ciphertext[aes.BlockSize:]
	}
	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errBadSharedSecret
	}
	block, err := aes.NewCipher(secret.aesKey)
	if err != nil {
		return nil, err
	}
	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)
	return plaintext, nil
}

// authenticate is the protocol's MAC of message under key: the shared secret's HMAC key, or a PIN/UV auth token.
func authenticate(protocol int, key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	sum := mac.Sum(nil)
	if protocol == 1 {
		return sum[:16]
	}
	return sum
}
