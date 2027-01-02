package sshagent

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/tryhisar/hisar/core/sshkey"
	"github.com/tryhisar/hisar/core/sshkey/sshkeytest"
	"golang.org/x/crypto/ssh"
)

// fakeSecurityKeySigner signs with a software security key, as the desktop's signer would after the touch.
type fakeSecurityKeySigner struct {
	mutex    sync.Mutex
	device   *sshkeytest.SecurityKey
	requests []SecurityKeySignRequest
	err      error
	// sign, when set, answers instead of the device.
	sign func(request SecurityKeySignRequest) (*ssh.Signature, error)
}

func (signer *fakeSecurityKeySigner) SignWithSecurityKey(_ context.Context, request SecurityKeySignRequest) (*ssh.Signature, error) {
	signer.mutex.Lock()
	defer signer.mutex.Unlock()
	signer.requests = append(signer.requests, request)
	if signer.err != nil {
		return nil, signer.err
	}
	if signer.sign != nil {
		return signer.sign(request)
	}
	return signer.device.Sign(request.Key, request.Data, request.Key.IsUserVerificationRequired())
}

func (signer *fakeSecurityKeySigner) countRequests() int {
	signer.mutex.Lock()
	defer signer.mutex.Unlock()
	return len(signer.requests)
}

func createSecurityKey(t *testing.T, device *sshkeytest.SecurityKey, keyType string, flags byte) (Key, ssh.PublicKey) {
	t.Helper()
	securityKey, err := device.Create(keyType, sshkey.DefaultSecurityKeyApplication, flags)
	if err != nil {
		t.Fatal(err)
	}
	material, err := sshkey.BuildSecurityKeyMaterial(securityKey, "YubiKey")
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _ := securityKey.PublicKey()
	return Key{ID: "sk-" + keyType, VaultID: "personal", Title: "YubiKey", PrivateKeyPEM: material.PrivateKeyPEM}, publicKey
}

// TestSecurityKeySSHLoginThroughTheAgent: an x/crypto/ssh server accepts a login with each sk key type, signed through
// Hisar's agent by the security key after the approval.
func TestSecurityKeySSHLoginThroughTheAgent(t *testing.T) {
	device := sshkeytest.New()
	for _, keyType := range []string{ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256} {
		t.Run(keyType, func(t *testing.T) {
			key, publicKey := createSecurityKey(t, device, keyType, sshkey.SecurityKeyFlagUserPresenceRequired)
			fixture := startAgent(t, []Key{key})
			signer := &fakeSecurityKeySigner{device: device}
			fixture.server.SetSecurityKeySigner(signer)
			listed, err := fixture.dialAgent(t).List()
			if err != nil || len(listed) != 1 || listed[0].Format != keyType || string(listed[0].Blob) != string(publicKey.Marshal()) {
				t.Fatalf("List: %v %+v", err, listed)
			}
			if err := fixture.connectSSH(t, startSSHServer(t, publicKey)); err != nil {
				t.Fatalf("ssh login: %v", err)
			}
			request := fixture.approver.getLastRequest(t)
			if !request.IsSecurityKey || request.IsSecurityKeyPINRequired || request.KeyID != key.ID {
				t.Fatalf("approval request %+v", request)
			}
			if signer.countRequests() != 1 || signer.requests[0].Approval.KeyTitle != "YubiKey" {
				t.Fatalf("the security key was asked %d times", signer.countRequests())
			}
		})
	}
}

// TestSecurityKeyIsNotAskedWithoutApproval: a denied request never reaches the security key, and a key a device cannot
// sign with fails before anyone is asked.
func TestSecurityKeyIsNotAskedWithoutApproval(t *testing.T) {
	device := sshkeytest.New()
	key, publicKey := createSecurityKey(t, device, ssh.KeyAlgoSKED25519, sshkey.SecurityKeyFlagUserPresenceRequired|sshkey.SecurityKeyFlagUserVerificationRequired)
	fixture := startAgent(t, []Key{key})
	signer := &fakeSecurityKeySigner{device: device}
	fixture.server.SetSecurityKeySigner(signer)
	fixture.approver.setApproving(false)
	if _, err := fixture.dialAgent(t).Sign(publicKey, []byte("data")); err == nil {
		t.Fatal("a denied request was signed")
	}
	if signer.countRequests() != 0 {
		t.Fatal("the security key was asked although the request was denied")
	}
	if request := fixture.approver.getLastRequest(t); !request.IsSecurityKeyPINRequired {
		t.Fatal("the approval did not say the key asks for its PIN")
	}
	fixture.approver.setApproving(true)
	signature, err := fixture.dialAgent(t).Sign(publicKey, []byte("data"))
	if err != nil || publicKey.Verify([]byte("data"), signature) != nil {
		t.Fatalf("approved: %v", err)
	}

	withoutSigner := startAgent(t, []Key{key})
	if _, err := withoutSigner.dialAgent(t).Sign(publicKey, []byte("data")); err == nil {
		t.Fatal("an agent without a security key signer signed")
	}
	if withoutSigner.approver.countRequest() != 0 {
		t.Fatal("the approver was asked for a key that cannot sign here")
	}
}

// TestSecurityKeySignatureIsChecked: the agent hands out only a signature that verifies for the listed key.
func TestSecurityKeySignatureIsChecked(t *testing.T) {
	device := sshkeytest.New()
	key, publicKey := createSecurityKey(t, device, ssh.KeyAlgoSKECDSA256, sshkey.SecurityKeyFlagUserPresenceRequired)
	other, _ := createSecurityKey(t, device, ssh.KeyAlgoSKECDSA256, sshkey.SecurityKeyFlagUserPresenceRequired)
	otherKey, _ := sshkey.ParseSecurityKey(other.PrivateKeyPEM)
	fixture := startAgent(t, []Key{key})
	signer := &fakeSecurityKeySigner{device: device, sign: func(request SecurityKeySignRequest) (*ssh.Signature, error) {
		return device.Sign(otherKey, request.Data, false)
	}}
	fixture.server.SetSecurityKeySigner(signer)
	if _, err := fixture.dialAgent(t).Sign(publicKey, []byte("data")); err == nil {
		t.Fatal("the agent returned another key's signature")
	}
	signer.sign, signer.err = nil, errors.New("the security key was not touched in time")
	if _, err := fixture.dialAgent(t).Sign(publicKey, []byte("data")); err == nil {
		t.Fatal("the agent signed although the security key failed")
	}
}
