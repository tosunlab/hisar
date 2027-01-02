package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/tryhisar/hisar/core/sshkey"
	"github.com/tryhisar/hisar/core/sshkey/sshkeytest"
	"golang.org/x/crypto/ssh"
)

// fakeSSHSecurityKeys is the desktop's security keys with SSH keys: a software security key that needs its PIN first
// when pin is set.
type fakeSSHSecurityKeys struct {
	fakeSecurityKeys
	mutex    sync.Mutex
	device   *sshkeytest.SecurityKey
	pin      string
	requests []SSHSecurityKeyRequest
}

func (keys *fakeSSHSecurityKeys) CreateSSHKey(_ context.Context, request SSHSecurityKeyRequest) (*sshkey.SecurityKey, error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.requests = append(keys.requests, request)
	if keys.pin != "" && request.PIN != keys.pin {
		return nil, ErrSecurityKeyPINRequired
	}
	flags := byte(sshkey.SecurityKeyFlagUserPresenceRequired)
	if request.IsUserVerificationRequired {
		flags |= sshkey.SecurityKeyFlagUserVerificationRequired
	}
	if request.IsResident {
		flags |= sshkey.SecurityKeyFlagResident
	}
	return keys.device.Create(request.KeyType, request.Application, flags)
}

func TestCreateSecurityKeySSHKey(t *testing.T) {
	keys := &fakeSSHSecurityKeys{device: sshkeytest.New(), pin: "4321"}
	test := createUnlockedTestService(t, func(config *Config) { config.SecurityKeys = keys })
	service := test.service
	if !service.GetStatus().SecurityKeySSHAvailable {
		t.Fatal("a device with SSH security keys does not say so")
	}
	request := CreateSecurityKeySSHKeyRequest{VaultID: test.personalID, Title: " YubiKey ", KeyType: "ecdsa", IsResident: true, IsPINRequired: true, ResidentUserName: "alper"}
	if _, err := service.CreateSecurityKeySSHKey(request); !errors.Is(err, ErrSecurityKeyPINRequired) {
		t.Fatalf("without the PIN: %v", err)
	}
	request.PIN = "4321"
	detail, err := service.CreateSecurityKeySSHKey(request)
	if err != nil {
		t.Fatal(err)
	}
	checkSSHKeyDetail(t, detail, "YubiKey", ssh.KeyAlgoSKECDSA256)
	if detail.SSHSecurityKey == nil || *detail.SSHSecurityKey != (ItemSSHSecurityKey{Application: "ssh:", IsTouchRequired: true, IsPINRequired: true, IsResident: true}) {
		t.Fatalf("security key detail %+v", detail.SSHSecurityKey)
	}
	last := keys.requests[len(keys.requests)-1]
	if last.UserName != "alper" || last.Application != sshkey.DefaultSecurityKeyApplication || !last.IsResident || !last.IsUserVerificationRequired {
		t.Fatalf("request %+v", last)
	}
	// The agent lists the new key and parses its stored file.
	listed, err := NewSSHKeySource(service).ListKeys(context.Background())
	if err != nil || len(listed) != 1 || !sshkey.IsSecurityKeyFile(listed[0].PrivateKeyPEM) {
		t.Fatalf("ListKeys: %v %d", err, len(listed))
	}
	stored, err := sshkey.ParseSecurityKey(listed[0].PrivateKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _ := stored.PublicKey()
	if ssh.FingerprintSHA256(publicKey) != detail.Fingerprint {
		t.Fatal("the stored key is not the listed one")
	}

	for name, bad := range map[string]CreateSecurityKeySSHKeyRequest{
		"no title":                {VaultID: test.personalID, Title: " "},
		"unknown type":            {VaultID: test.personalID, Title: "Key", KeyType: "rsa"},
		"user name, not resident": {VaultID: test.personalID, Title: "Key", ResidentUserName: "alper"},
		"user name over 64 bytes": {VaultID: test.personalID, Title: "Key", IsResident: true, ResidentUserName: strings.Repeat("a", 65)},
	} {
		if _, err := service.CreateSecurityKeySSHKey(bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestSecurityKeySSHKeyNeedsADesktopSecurityKey(t *testing.T) {
	test := createUnlockedTestService(t, func(config *Config) { config.SecurityKeys = &fakeSecurityKeys{} })
	if test.service.GetStatus().SecurityKeySSHAvailable {
		t.Fatal("a device whose security keys make no SSH keys offers them")
	}
	if _, err := test.service.CreateSecurityKeySSHKey(CreateSecurityKeySSHKeyRequest{VaultID: test.personalID, Title: "Key"}); err == nil {
		t.Fatal("a security key SSH key was made without an SSH security key")
	}
}

// TestImportSecurityKeySSHKeyFile: an ssh-keygen -t ed25519-sk file, with its passphrase, becomes an item whose detail
// says it is a security key SSH key, on any device.
func TestImportSecurityKeySSHKeyFile(t *testing.T) {
	test := createUnlockedTestService(t)
	contents, err := os.ReadFile("../sshkey/testdata/openssh/ed25519_sk1_pw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := test.service.ImportSSHKey(test.personalID, "YubiKey", string(contents), ""); err == nil || !strings.Contains(err.Error(), "passphrase") {
		t.Fatalf("without the passphrase: %v", err)
	}
	detail, err := test.service.ImportSSHKey(test.personalID, "YubiKey", string(contents), "mekmitasdigoat")
	if err != nil {
		t.Fatal(err)
	}
	checkSSHKeyDetail(t, detail, "YubiKey", ssh.KeyAlgoSKED25519)
	if detail.SSHSecurityKey == nil || !detail.SSHSecurityKey.IsTouchRequired || detail.SSHSecurityKey.IsPINRequired || detail.SSHSecurityKey.Application != "ssh:" {
		t.Fatalf("security key detail %+v", detail.SSHSecurityKey)
	}
	listed, err := NewSSHKeySource(test.service).ListKeys(context.Background())
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListKeys: %v", err)
	}
	if strings.Contains(listed[0].Title, "ENCRYPTED") || !sshkey.IsSecurityKeyFile(listed[0].PrivateKeyPEM) {
		t.Fatal("the stored key is not a security key file")
	}
	if _, err := sshkey.ParseSecurityKey(listed[0].PrivateKeyPEM); err != nil {
		t.Fatalf("the stored key is still encrypted: %v", err)
	}
}

// TestSecurityKeySSHKeyCannotBeACertificateAuthority: Hisar signs certificates with the authority's private key, which a
// security key SSH key keeps on the security key.
func TestSecurityKeySSHKeyCannotBeACertificateAuthority(t *testing.T) {
	keys := &fakeSSHSecurityKeys{device: sshkeytest.New()}
	test := createUnlockedTestService(t, func(config *Config) { config.SecurityKeys = keys })
	service := test.service
	detail, err := service.CreateSecurityKeySSHKey(CreateSecurityKeySSHKeyRequest{VaultID: test.personalID, Title: "YubiKey", KeyType: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetSSHCertificateAuthority(test.personalID, detail.ID, SSHCertificatePolicy{DefaultPrincipals: []string{"alper"}}); err == nil {
		t.Fatal("a security key SSH key became a certificate authority")
	}
}
