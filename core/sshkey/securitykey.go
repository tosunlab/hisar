package sshkey

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Security key SSH keys (OpenSSH's PROTOCOL.u2f): the private key stays on a FIDO2 security key, and the key file holds
// only what finds it there again, the application (the relying party ID) and the key handle (the credential ID).
const (
	// DefaultSecurityKeyApplication is ssh-keygen's application, which a security key SSH key is created for unless
	// another "ssh:…" one is asked for.
	DefaultSecurityKeyApplication = "ssh:"

	// The flags of a security key SSH key, as ssh-keygen stores them: user presence (a touch) is required unless the key
	// was made with no-touch-required; user verification (the key's PIN) with verify-required; resident keys live on the
	// security key and ssh-keygen -K can download them.
	SecurityKeyFlagUserPresenceRequired     = 0x01
	SecurityKeyFlagUserVerificationRequired = 0x04
	SecurityKeyFlagResident                 = 0x20

	openSSHPrivateKeyMagic = "openssh-key-v1\x00"
	nistP256Name           = "nistp256"
	// maxBcryptRounds caps the key file's KDF rounds as x/crypto/ssh does: 128 times ssh-keygen's default.
	maxBcryptRounds = 1 << 11
)

var errNotSecurityKey = errors.New("sshkey: not a security key SSH key")

// IsSecurityKeyType reports whether keyType (an SSH public key algorithm) is a security key one, sk-ssh-ed25519 or
// sk-ecdsa-sha2-nistp256.
func IsSecurityKeyType(keyType string) bool {
	return keyType == ssh.KeyAlgoSKED25519 || keyType == ssh.KeyAlgoSKECDSA256
}

// SecurityKey is a security key SSH key as an OpenSSH private key file holds it.
type SecurityKey struct {
	// Type is ssh.KeyAlgoSKED25519 or ssh.KeyAlgoSKECDSA256.
	Type string
	// PublicPoint is the Ed25519 public key (32 bytes), or the uncompressed P-256 point (65 bytes).
	PublicPoint []byte
	Application string
	Flags       byte
	// KeyHandle is the credential ID the security key made; without the security key it signs nothing.
	KeyHandle []byte
	// Reserved is kept as the file had it.
	Reserved []byte
}

// NewSecurityKey checks a security key's answer to a key creation.
func NewSecurityKey(keyType string, publicPoint []byte, application string, flags byte, keyHandle []byte) (*SecurityKey, error) {
	key := &SecurityKey{Type: keyType, PublicPoint: bytes.Clone(publicPoint), Application: application, Flags: flags, KeyHandle: bytes.Clone(keyHandle)}
	if err := key.validate(); err != nil {
		return nil, err
	}
	return key, nil
}

func (key *SecurityKey) validate() error {
	switch key.Type {
	case ssh.KeyAlgoSKED25519:
		if len(key.PublicPoint) != ed25519.PublicKeySize {
			return fmt.Errorf("%w: the Ed25519 public key has %d bytes", ErrInvalidKey, len(key.PublicPoint))
		}
	case ssh.KeyAlgoSKECDSA256:
		if _, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), key.PublicPoint); err != nil {
			return fmt.Errorf("%w: the P-256 public key: %v", ErrInvalidKey, err)
		}
	default:
		return errNotSecurityKey
	}
	if !strings.HasPrefix(key.Application, "ssh:") {
		return fmt.Errorf("%w: the application %q does not start with ssh:", ErrInvalidKey, key.Application)
	}
	if len(key.KeyHandle) == 0 || len(key.KeyHandle) > 1024 {
		return fmt.Errorf("%w: the key handle has %d bytes", ErrInvalidKey, len(key.KeyHandle))
	}
	return nil
}

func (key *SecurityKey) IsUserPresenceRequired() bool {
	return key.Flags&SecurityKeyFlagUserPresenceRequired != 0
}

func (key *SecurityKey) IsUserVerificationRequired() bool {
	return key.Flags&SecurityKeyFlagUserVerificationRequired != 0
}

func (key *SecurityKey) IsResident() bool { return key.Flags&SecurityKeyFlagResident != 0 }

// IsEd25519 says which COSE algorithm the security key signs with: EdDSA for sk-ssh-ed25519, else ES256.
func (key *SecurityKey) IsEd25519() bool { return key.Type == ssh.KeyAlgoSKED25519 }

// marshalPublicKey is the key's SSH wire format, as authorized_keys and the agent carry it.
func (key *SecurityKey) marshalPublicKey() []byte {
	if key.IsEd25519() {
		return ssh.Marshal(struct {
			Type        string
			PublicKey   []byte
			Application string
		}{key.Type, key.PublicPoint, key.Application})
	}
	return ssh.Marshal(struct {
		Type        string
		Curve       string
		PublicKey   []byte
		Application string
	}{key.Type, nistP256Name, key.PublicPoint, key.Application})
}

// PublicKey is the key as x/crypto/ssh verifies its signatures.
func (key *SecurityKey) PublicKey() (ssh.PublicKey, error) {
	return ssh.ParsePublicKey(key.marshalPublicKey())
}

// marshalPrivateFields are the fields after the key type in the file's private section.
func (key *SecurityKey) marshalPrivateFields() []byte {
	fields := struct {
		Application string
		Flags       uint8
		KeyHandle   []byte
		Reserved    []byte
	}{key.Application, key.Flags, key.KeyHandle, key.Reserved}
	if key.IsEd25519() {
		return append(ssh.Marshal(struct{ PublicKey []byte }{key.PublicPoint}), ssh.Marshal(fields)...)
	}
	return append(ssh.Marshal(struct {
		Curve     string
		PublicKey []byte
	}{nistP256Name, key.PublicPoint}), ssh.Marshal(fields)...)
}

// MarshalPrivateKey is the unencrypted OpenSSH private key file ssh-keygen -t ed25519-sk (or ecdsa-sk) writes without a
// passphrase, with comment.
func (key *SecurityKey) MarshalPrivateKey(comment string) []byte {
	var check [4]byte
	rand.Read(check[:])
	private := ssh.Marshal(struct {
		Check1 uint32
		Check2 uint32
		Type   string
	}{binary.BigEndian.Uint32(check[:]), binary.BigEndian.Uint32(check[:]), key.Type})
	private = append(private, key.marshalPrivateFields()...)
	private = append(private, ssh.Marshal(struct{ Comment string }{comment})...)
	for padding := byte(1); len(private)%8 != 0; padding++ {
		private = append(private, padding)
	}
	body := ssh.Marshal(struct {
		CipherName   string
		KDFName      string
		KDFOptions   string
		KeyCount     uint32
		PublicKey    []byte
		PrivateBlock []byte
	}{"none", "none", "", 1, key.marshalPublicKey(), private})
	return pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: append([]byte(openSSHPrivateKeyMagic), body...)})
}

type openSSHKeyFile struct {
	CipherName   string
	KDFName      string
	KDFOptions   string
	KeyCount     uint32
	PublicKey    []byte
	PrivateBlock []byte
}

// readOpenSSHKeyFile reads an OpenSSH private key file's envelope, whose public key is never encrypted.
func readOpenSSHKeyFile(pemBytes []byte) (openSSHKeyFile, bool) {
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "OPENSSH PRIVATE KEY" || !bytes.HasPrefix(block.Bytes, []byte(openSSHPrivateKeyMagic)) {
		return openSSHKeyFile{}, false
	}
	var file openSSHKeyFile
	if err := ssh.Unmarshal(block.Bytes[len(openSSHPrivateKeyMagic):], &file); err != nil || file.KeyCount != 1 {
		return openSSHKeyFile{}, false
	}
	return file, true
}

// IsSecurityKeyFile reports whether pemBytes is an OpenSSH private key file of a security key SSH key, encrypted or not.
func IsSecurityKeyFile(pemBytes []byte) bool {
	file, isFile := readOpenSSHKeyFile(pemBytes)
	if !isFile {
		return false
	}
	var public struct {
		Type string
		Rest []byte `ssh:"rest"`
	}
	return ssh.Unmarshal(file.PublicKey, &public) == nil && IsSecurityKeyType(public.Type)
}

// ParseSecurityKey reads an unencrypted security key SSH key file, as Hisar stores one.
func ParseSecurityKey(pemBytes []byte) (*SecurityKey, error) {
	key, _, err := ParseSecurityKeyWithPassphrase(pemBytes, nil)
	return key, err
}

// ParseSecurityKeyWithPassphrase reads a security key SSH key file and its comment, decrypting it with passphrase when
// ssh-keygen protected it with one (bcrypt and aes256-ctr, its default).
func ParseSecurityKeyWithPassphrase(pemBytes, passphrase []byte) (*SecurityKey, string, error) {
	if !IsSecurityKeyFile(pemBytes) {
		return nil, "", errNotSecurityKey
	}
	file, _ := readOpenSSHKeyFile(pemBytes)
	private, err := decryptOpenSSHPrivateBlock(file, passphrase)
	if err != nil {
		return nil, "", err
	}
	defer clear(private)
	var header struct {
		Check1 uint32
		Check2 uint32
		Type   string
		Rest   []byte `ssh:"rest"`
	}
	if err := ssh.Unmarshal(private, &header); err != nil || header.Check1 != header.Check2 {
		if file.CipherName != "none" {
			return nil, "", ErrWrongPassphrase
		}
		return nil, "", fmt.Errorf("%w: malformed OpenSSH key", ErrInvalidKey)
	}
	key := &SecurityKey{Type: header.Type}
	var tail struct {
		Application string
		Flags       uint8
		KeyHandle   []byte
		Reserved    []byte
		Comment     string
		Padding     []byte `ssh:"rest"`
	}
	switch header.Type {
	case ssh.KeyAlgoSKED25519:
		var fields struct {
			PublicKey []byte
			Rest      []byte `ssh:"rest"`
		}
		if err := ssh.Unmarshal(header.Rest, &fields); err != nil {
			return nil, "", fmt.Errorf("%w: %v", ErrInvalidKey, err)
		}
		key.PublicPoint = fields.PublicKey
		err = ssh.Unmarshal(fields.Rest, &tail)
	case ssh.KeyAlgoSKECDSA256:
		var fields struct {
			Curve     string
			PublicKey []byte
			Rest      []byte `ssh:"rest"`
		}
		if err := ssh.Unmarshal(header.Rest, &fields); err != nil || fields.Curve != nistP256Name {
			return nil, "", fmt.Errorf("%w: not a P-256 key", ErrInvalidKey)
		}
		key.PublicPoint = fields.PublicKey
		err = ssh.Unmarshal(fields.Rest, &tail)
	default:
		return nil, "", errNotSecurityKey
	}
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	for index, padding := range tail.Padding {
		if int(padding) != index+1 {
			return nil, "", fmt.Errorf("%w: malformed padding", ErrInvalidKey)
		}
	}
	key.Application, key.Flags = tail.Application, tail.Flags
	key.KeyHandle, key.Reserved = bytes.Clone(tail.KeyHandle), bytes.Clone(tail.Reserved)
	key.PublicPoint = bytes.Clone(key.PublicPoint)
	if err := key.validate(); err != nil {
		return nil, "", err
	}
	// The unencrypted public key must be this key: a file whose halves differ is no key ssh-keygen wrote.
	if !bytes.Equal(file.PublicKey, key.marshalPublicKey()) {
		return nil, "", fmt.Errorf("%w: the public and private halves differ", ErrInvalidKey)
	}
	return key, tail.Comment, nil
}

func decryptOpenSSHPrivateBlock(file openSSHKeyFile, passphrase []byte) ([]byte, error) {
	if file.CipherName == "none" && file.KDFName == "none" {
		return bytes.Clone(file.PrivateBlock), nil
	}
	if len(passphrase) == 0 {
		return nil, ErrPassphraseRequired
	}
	if file.KDFName != "bcrypt" {
		return nil, fmt.Errorf("%w: unknown key derivation %q", ErrInvalidKey, file.KDFName)
	}
	keyLength := map[string]int{"aes128-ctr": 16, "aes192-ctr": 24, "aes256-ctr": 32}[file.CipherName]
	if keyLength == 0 {
		return nil, fmt.Errorf("%w: unsupported cipher %q; change the passphrase with ssh-keygen -p to use aes256-ctr", ErrInvalidKey, file.CipherName)
	}
	var options struct {
		Salt   string
		Rounds uint32
	}
	if err := ssh.Unmarshal([]byte(file.KDFOptions), &options); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	if options.Rounds > maxBcryptRounds {
		return nil, fmt.Errorf("%w: %d key derivation rounds", ErrInvalidKey, options.Rounds)
	}
	if len(file.PrivateBlock)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("%w: malformed encrypted key", ErrInvalidKey)
	}
	derived, err := deriveBcryptPBKDF(passphrase, []byte(options.Salt), int(options.Rounds), keyLength+aes.BlockSize)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	defer clear(derived)
	block, err := aes.NewCipher(derived[:keyLength])
	if err != nil {
		return nil, err
	}
	private := make([]byte, len(file.PrivateBlock))
	cipher.NewCTR(block, derived[keyLength:]).XORKeyStream(private, file.PrivateBlock)
	return private, nil
}

// BuildSecurityKeyMaterial is KeyMaterial for a security key SSH key: its file with comment, unencrypted, since the
// vault encryption protects it as it does other keys.
func BuildSecurityKeyMaterial(key *SecurityKey, comment string) (*KeyMaterial, error) {
	comment = strings.Join(strings.Fields(comment), " ")
	publicKey, err := key.PublicKey()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	authorizedKey := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(publicKey)))
	if comment != "" {
		authorizedKey += " " + comment
	}
	return &KeyMaterial{
		PrivateKeyPEM: key.MarshalPrivateKey(comment),
		AuthorizedKey: authorizedKey,
		Fingerprint:   ssh.FingerprintSHA256(publicKey),
		KeyType:       key.Type,
	}, nil
}

// BuildSecurityKeyClientDataHash is the client data hash of the assertion that signs message (PROTOCOL.u2f): the
// platform asks with rpId = Application and clientDataHash = SHA-256(message), and the key signs its authenticator
// data (SHA-256(application) || flags || counter) followed by that hash.
func BuildSecurityKeyClientDataHash(message []byte) []byte {
	hash := sha256.Sum256(message)
	return hash[:]
}

// BuildSecurityKeySignature turns a security key's assertion into the SSH signature of PROTOCOL.u2f: the key's
// signature (ES256 in ASN.1 DER, or the 64 bytes of EdDSA), then the flags and the counter of its authenticator data.
// It checks that the authenticator data is for the key's application and carries no extensions.
func BuildSecurityKeySignature(key *SecurityKey, authenticatorData, signature []byte) (*ssh.Signature, error) {
	if len(authenticatorData) != 37 {
		return nil, fmt.Errorf("sshkey: the security key sent %d bytes of authenticator data", len(authenticatorData))
	}
	applicationHash := sha256.Sum256([]byte(key.Application))
	if !bytes.Equal(authenticatorData[:32], applicationHash[:]) {
		return nil, errors.New("sshkey: the security key signed for another application")
	}
	flags, counter := authenticatorData[32], binary.BigEndian.Uint32(authenticatorData[33:37])
	blob := bytes.Clone(signature)
	if !key.IsEd25519() {
		var parsed struct{ R, S *big.Int }
		if rest, err := asn1.Unmarshal(signature, &parsed); err != nil || len(rest) != 0 || parsed.R.Sign() <= 0 || parsed.S.Sign() <= 0 {
			return nil, errors.New("sshkey: the security key sent a malformed ECDSA signature")
		}
		blob = ssh.Marshal(parsed)
	} else if len(signature) != ed25519.SignatureSize {
		return nil, errors.New("sshkey: the security key sent a malformed Ed25519 signature")
	}
	return &ssh.Signature{
		Format: key.Type,
		Blob:   blob,
		Rest: ssh.Marshal(struct {
			Flags   uint8
			Counter uint32
		}{flags, counter}),
	}, nil
}
