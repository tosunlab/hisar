package sshkey_test

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/sshkey"
	"github.com/tryhisar/hisar/core/sshkey/sshkeytest"
	"golang.org/x/crypto/ssh"
)

// openSSHPassphrase protects OpenSSH's own *_pw test keys (regress/unittests/sshkey/testdata).
const openSSHPassphrase = "mekmitasdigoat"

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join("testdata", "openssh", name))
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

// TestSecurityKeyFilesFromOpenSSH reads the ed25519-sk and ecdsa-sk keys of OpenSSH's own tests, with and without their
// passphrase, and finds the public key and fingerprint ssh-keygen wrote beside them.
func TestSecurityKeyFilesFromOpenSSH(t *testing.T) {
	for _, name := range []string{"ed25519_sk1", "ecdsa_sk1"} {
		authorizedKey := strings.TrimSpace(string(readFixture(t, name+".pub")))
		wantedKey, wantedComment, _, _, err := ssh.ParseAuthorizedKey([]byte(authorizedKey))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint := strings.TrimSpace(string(readFixture(t, name+".fp")))
		for _, variant := range []struct {
			file       string
			passphrase string
		}{{name, ""}, {name + "_pw", openSSHPassphrase}} {
			key, comment, err := sshkey.ParseSecurityKeyWithPassphrase(readFixture(t, variant.file), []byte(variant.passphrase))
			if err != nil {
				t.Fatalf("%s: %v", variant.file, err)
			}
			publicKey, err := key.PublicKey()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(publicKey.Marshal(), wantedKey.Marshal()) || ssh.FingerprintSHA256(publicKey) != fingerprint || comment != wantedComment {
				t.Fatalf("%s: got %s %q", variant.file, ssh.FingerprintSHA256(publicKey), comment)
			}
			if key.Application != sshkey.DefaultSecurityKeyApplication || !key.IsUserPresenceRequired() || key.IsUserVerificationRequired() || len(key.KeyHandle) == 0 {
				t.Fatalf("%s: application %q, flags %#x", variant.file, key.Application, key.Flags)
			}
		}
		if _, _, err := sshkey.ParseSecurityKeyWithPassphrase(readFixture(t, name+"_pw"), nil); !errors.Is(err, sshkey.ErrPassphraseRequired) {
			t.Fatalf("%s without the passphrase: %v", name, err)
		}
		if _, _, err := sshkey.ParseSecurityKeyWithPassphrase(readFixture(t, name+"_pw"), []byte("wrong")); !errors.Is(err, sshkey.ErrWrongPassphrase) {
			t.Fatalf("%s with a wrong passphrase: %v", name, err)
		}
	}
}

// TestImportSecurityKeyFileStoresItUnencrypted: Hisar keeps the file without its passphrase, as it does other keys,
// with the item's title as the comment, and the stored file reads back as the same key.
func TestImportSecurityKeyFileStoresItUnencrypted(t *testing.T) {
	for _, name := range []string{"ed25519_sk1", "ecdsa_sk1"} {
		material, err := sshkey.ImportPrivateKey(readFixture(t, name+"_pw"), []byte(openSSHPassphrase), "YubiKey  work")
		if err != nil {
			t.Fatal(err)
		}
		wantedKey, _, _, _, _ := ssh.ParseAuthorizedKey(readFixture(t, name+".pub"))
		if !sshkey.IsSecurityKeyType(material.KeyType) || material.KeyType != wantedKey.Type() || material.Fingerprint != ssh.FingerprintSHA256(wantedKey) {
			t.Fatalf("%s: %+v", name, material)
		}
		if !strings.HasSuffix(material.AuthorizedKey, " YubiKey work") {
			t.Fatalf("%s: authorized key %q", name, material.AuthorizedKey)
		}
		stored, comment, err := sshkey.ParseSecurityKeyWithPassphrase(material.PrivateKeyPEM, nil)
		if err != nil || comment != "YubiKey work" {
			t.Fatalf("%s: the stored file: %v %q", name, err, comment)
		}
		original, _, _ := sshkey.ParseSecurityKeyWithPassphrase(readFixture(t, name), nil)
		if !bytes.Equal(stored.KeyHandle, original.KeyHandle) || stored.Flags != original.Flags || stored.Application != original.Application {
			t.Fatalf("%s: the stored file lost the key handle or flags", name)
		}
		// Older versions of Hisar skip the key in the agent rather than fail: x/crypto/ssh cannot parse it.
		if _, err := sshkey.ParseKeyMaterial(material.PrivateKeyPEM); err == nil {
			t.Fatalf("%s: ParseKeyMaterial accepted a security key file", name)
		}
	}
}

// TestSecurityKeyFileIsWhatSSHKeygenWrites: the unencrypted file Hisar writes for a key it read is, apart from the random
// check bytes, the one OpenSSH's test wrote.
func TestSecurityKeyFileIsWhatSSHKeygenWrites(t *testing.T) {
	for _, name := range []string{"ed25519_sk1", "ecdsa_sk1"} {
		original := readFixture(t, name)
		key, comment, err := sshkey.ParseSecurityKeyWithPassphrase(original, nil)
		if err != nil {
			t.Fatal(err)
		}
		written := key.MarshalPrivateKey(comment)
		again, againComment, err := sshkey.ParseSecurityKeyWithPassphrase(written, nil)
		if err != nil || againComment != comment || !bytes.Equal(again.KeyHandle, key.KeyHandle) || !bytes.Equal(again.PublicPoint, key.PublicPoint) {
			t.Fatalf("%s: %v", name, err)
		}
		// Both carry the same bytes but the 8 random check bytes at the start of the private block.
		originalBody, writtenBody := decodeOpenSSHFile(t, original), decodeOpenSSHFile(t, written)
		offset := len(originalBody) - readPrivateBlockLength(t, originalBody)
		if len(originalBody) != len(writtenBody) || !bytes.Equal(originalBody[:offset], writtenBody[:offset]) || !bytes.Equal(originalBody[offset+8:], writtenBody[offset+8:]) {
			t.Fatalf("%s: Hisar's file differs from ssh-keygen's", name)
		}
	}
}

func decodeOpenSSHFile(t *testing.T, contents []byte) []byte {
	t.Helper()
	if key, err := ssh.ParseRawPrivateKey(contents); err == nil {
		t.Fatalf("x/crypto/ssh parsed a security key file: %T", key)
	}
	block, _ := pem.Decode(contents)
	if block == nil {
		t.Fatal("not PEM")
	}
	return block.Bytes
}

func readPrivateBlockLength(t *testing.T, body []byte) int {
	t.Helper()
	var envelope struct {
		CipherName, KDFName, KDFOptions string
		KeyCount                        uint32
		PublicKey, PrivateBlock         []byte
	}
	if err := ssh.Unmarshal(body[len("openssh-key-v1\x00"):], &envelope); err != nil {
		t.Fatal(err)
	}
	return len(envelope.PrivateBlock)
}

func readSSHSig(t *testing.T, armored []byte) (*ssh.Signature, string, []byte) {
	t.Helper()
	text := strings.TrimSpace(string(armored))
	text = strings.TrimPrefix(text, "-----BEGIN SSH SIGNATURE-----")
	text = strings.TrimSuffix(text, "-----END SSH SIGNATURE-----")
	blob, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil || !bytes.HasPrefix(blob, []byte("SSHSIG")) {
		t.Fatalf("not an SSH signature: %v", err)
	}
	var wrapper struct {
		Version       uint32
		PublicKey     []byte
		Namespace     string
		Reserved      string
		HashAlgorithm string
		Signature     []byte
	}
	if err := ssh.Unmarshal(blob[len("SSHSIG"):], &wrapper); err != nil || wrapper.HashAlgorithm != "sha512" {
		t.Fatalf("SSHSIG: %v %q", err, wrapper.HashAlgorithm)
	}
	var signature ssh.Signature
	if err := ssh.Unmarshal(wrapper.Signature, &signature); err != nil {
		t.Fatal(err)
	}
	return &signature, wrapper.Namespace, wrapper.PublicKey
}

func buildSSHSigData(namespace string, message []byte) []byte {
	hash := sha512.Sum512(message)
	return append([]byte("SSHSIG"), ssh.Marshal(struct {
		Namespace     string
		Reserved      string
		HashAlgorithm string
		Hash          []byte
	}{namespace, "", "sha512", hash[:]})...)
}

// TestSecurityKeySignatureVerifiesWithXCryptoSSH signs as a security key's assertion would and checks the SSH signature
// with x/crypto/ssh's own sk verifier, for both key types; another message, or a key that was not touched, fails.
func TestSecurityKeySignatureVerifiesWithXCryptoSSH(t *testing.T) {
	device := sshkeytest.New()
	for _, keyType := range []string{ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256} {
		key, err := device.Create(keyType, sshkey.DefaultSecurityKeyApplication, sshkey.SecurityKeyFlagUserPresenceRequired)
		if err != nil {
			t.Fatal(err)
		}
		publicKey, err := key.PublicKey()
		if err != nil || publicKey.Type() != keyType {
			t.Fatalf("%s: %v", keyType, err)
		}
		message := []byte("the data ssh asks the agent to sign")
		signature, err := device.Sign(key, message, false)
		if err != nil {
			t.Fatal(err)
		}
		if signature.Format != keyType || len(signature.Rest) != 5 {
			t.Fatalf("%s: format %s, %d bytes after the signature", keyType, signature.Format, len(signature.Rest))
		}
		if err := publicKey.Verify(message, signature); err != nil {
			t.Fatalf("%s: %v", keyType, err)
		}
		if err := publicKey.Verify([]byte("another message"), signature); err == nil {
			t.Fatalf("%s: a signature verified another message", keyType)
		}
		// The parsed signature round-trips through the wire format the agent protocol carries.
		var parsed ssh.Signature
		if err := ssh.Unmarshal(ssh.Marshal(signature), &parsed); err != nil || publicKey.Verify(message, &parsed) != nil {
			t.Fatalf("%s: the marshalled signature: %v", keyType, err)
		}
		authenticatorData, rawSignature, _ := device.Assert(key.Application, key.KeyHandle, sshkey.BuildSecurityKeyClientDataHash(message), false)
		authenticatorData[32] = 0
		untouched, err := sshkey.BuildSecurityKeySignature(key, authenticatorData, rawSignature)
		if err != nil || publicKey.Verify(message, untouched) == nil {
			t.Fatalf("%s: a signature without user presence verified: %v", keyType, err)
		}
		otherApplication, otherSignature, _ := device.Assert("ssh:other", key.KeyHandle, sshkey.BuildSecurityKeyClientDataHash(message), false)
		if _, err := sshkey.BuildSecurityKeySignature(key, otherApplication, otherSignature); err == nil {
			t.Fatalf("%s: a signature for another application was accepted", keyType)
		}
	}
}

func TestNewSecurityKeyRejectsMalformedAnswers(t *testing.T) {
	for name, create := range map[string]func() (*sshkey.SecurityKey, error){
		"short Ed25519 key": func() (*sshkey.SecurityKey, error) {
			return sshkey.NewSecurityKey(ssh.KeyAlgoSKED25519, make([]byte, 31), "ssh:", 1, []byte{1})
		},
		"bad P-256 point": func() (*sshkey.SecurityKey, error) {
			return sshkey.NewSecurityKey(ssh.KeyAlgoSKECDSA256, make([]byte, 65), "ssh:", 1, []byte{1})
		},
		"web application": func() (*sshkey.SecurityKey, error) {
			return sshkey.NewSecurityKey(ssh.KeyAlgoSKED25519, make([]byte, 32), "example.com", 1, []byte{1})
		},
		"no key handle": func() (*sshkey.SecurityKey, error) {
			return sshkey.NewSecurityKey(ssh.KeyAlgoSKED25519, make([]byte, 32), "ssh:", 1, nil)
		},
		"not a security key": func() (*sshkey.SecurityKey, error) {
			return sshkey.NewSecurityKey(ssh.KeyAlgoED25519, make([]byte, 32), "ssh:", 1, []byte{1})
		},
	} {
		if _, err := create(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestSSHSigFromOpenSSHVerifies checks OpenSSH's own SSHSIG signatures by sk keys (regress/unittests/sshsig) with
// x/crypto/ssh, the verifier Hisar's agent and hisar-ssh-sign use: the signed data is the SSHSIG preamble around the
// message's SHA-512.
func TestSSHSigFromOpenSSHVerifies(t *testing.T) {
	for _, name := range []string{"ed25519_sk", "ecdsa_sk"} {
		publicKey, _, _, _, err := ssh.ParseAuthorizedKey(readFixture(t, "sshsig_"+name+".pub"))
		if err != nil {
			t.Fatal(err)
		}
		signature, namespace, signedKey := readSSHSig(t, readFixture(t, "sshsig_"+name+".sig"))
		if namespace != strings.TrimSpace(string(readFixture(t, "sshsig_namespace"))) || !bytes.Equal(signedKey, publicKey.Marshal()) {
			t.Fatalf("%s: namespace %q", name, namespace)
		}
		if err := publicKey.Verify(buildSSHSigData(namespace, readFixture(t, "sshsig_signed-data")), signature); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
