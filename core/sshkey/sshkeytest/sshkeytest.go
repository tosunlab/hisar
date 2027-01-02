// Package sshkeytest is a security key in memory for tests of security key SSH keys: it makes sk-ssh-ed25519 and
// sk-ecdsa-sha2-nistp256 keys and signs as a FIDO2 key's assertion would, over its authenticator data and the client
// data hash.
package sshkeytest

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sync"

	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// SecurityKey holds the private halves of the keys it made, by key handle.
type SecurityKey struct {
	mutex    sync.Mutex
	counter  uint32
	ed25519  map[string]ed25519.PrivateKey
	ecdsa    map[string]*ecdsa.PrivateKey
	Signings int
}

func New() *SecurityKey {
	return &SecurityKey{ed25519: map[string]ed25519.PrivateKey{}, ecdsa: map[string]*ecdsa.PrivateKey{}}
}

// Create makes a key of keyType (ssh.KeyAlgoSKED25519 or ssh.KeyAlgoSKECDSA256) for application with flags.
func (key *SecurityKey) Create(keyType, application string, flags byte) (*sshkey.SecurityKey, error) {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	handle := make([]byte, 64)
	rand.Read(handle)
	var point []byte
	switch keyType {
	case ssh.KeyAlgoSKED25519:
		publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		key.ed25519[string(handle)] = privateKey
		point = publicKey
	case ssh.KeyAlgoSKECDSA256:
		privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		key.ecdsa[string(handle)] = privateKey
		if point, err = privateKey.PublicKey.Bytes(); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("sshkeytest: unknown key type")
	}
	return sshkey.NewSecurityKey(keyType, point, application, flags, handle)
}

// Assert answers an assertion for application and the key handle: its authenticator data (with the flags, user present
// and, when isUserVerified, user verified) and the signature over it and clientDataHash, ES256 in ASN.1 DER or EdDSA.
func (key *SecurityKey) Assert(application string, keyHandle, clientDataHash []byte, isUserVerified bool) ([]byte, []byte, error) {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	key.counter++
	key.Signings++
	applicationHash := sha256.Sum256([]byte(application))
	flags := byte(0x01)
	if isUserVerified {
		flags |= 0x04
	}
	authenticatorData := append(applicationHash[:], flags)
	authenticatorData = binary.BigEndian.AppendUint32(authenticatorData, key.counter)
	signed := append(append([]byte(nil), authenticatorData...), clientDataHash...)
	if privateKey, isFound := key.ed25519[string(keyHandle)]; isFound {
		return authenticatorData, ed25519.Sign(privateKey, signed), nil
	}
	if privateKey, isFound := key.ecdsa[string(keyHandle)]; isFound {
		digest := sha256.Sum256(signed)
		signature, err := ecdsa.SignASN1(rand.Reader, privateKey, digest[:])
		return authenticatorData, signature, err
	}
	return nil, nil, errors.New("sshkeytest: no such key handle")
}

// Sign is the SSH signature of message with an sk key this security key made.
func (key *SecurityKey) Sign(securityKey *sshkey.SecurityKey, message []byte, isUserVerified bool) (*ssh.Signature, error) {
	authenticatorData, signature, err := key.Assert(securityKey.Application, securityKey.KeyHandle, sshkey.BuildSecurityKeyClientDataHash(message), isUserVerified)
	if err != nil {
		return nil, err
	}
	return sshkey.BuildSecurityKeySignature(securityKey, authenticatorData, signature)
}
