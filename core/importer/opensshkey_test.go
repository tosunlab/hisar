package importer

import (
	"errors"
	"os"
	"testing"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// TestImportSecurityKeySSHKeyFile: an ssh-keygen -t ed25519-sk file, as ~/.ssh/id_ed25519_sk, is recognised by itself
// and asks for its passphrase; the item keeps the file without it, with its comment as the title.
func TestImportSecurityKeySSHKeyFile(t *testing.T) {
	content, err := os.ReadFile("../sshkey/testdata/openssh/ed25519_sk1_pw")
	if err != nil {
		t.Fatal(err)
	}
	if format, err := DetectFormat("id_ed25519_sk", content); err != nil || format != FormatSSHPrivateKey {
		t.Fatalf("detected %q: %v", format, err)
	}
	if _, err := Parse("id_ed25519_sk", content, FormatAutomatic); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("without the passphrase: %v", err)
	}
	if _, err := ParseWithSecrets("id_ed25519_sk", content, FormatAutomatic, Secrets{Password: []byte("wrong")}); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("a wrong passphrase: %v", err)
	}
	result, err := ParseWithSecrets("id_ed25519_sk", content, FormatAutomatic, Secrets{Password: []byte("mekmitasdigoat")})
	if err != nil || len(result.Items) != 1 {
		t.Fatalf("%v", err)
	}
	imported := result.Items[0]
	if !imported.IsCategory(item.CategorySSHKey) || imported.Overview.KeyType != ssh.KeyAlgoSKED25519 || imported.Overview.Title != "ED25519-SK test key #1" {
		t.Fatalf("item %+v", imported.Overview)
	}
	if _, err := sshkey.ParseSecurityKey([]byte(imported.Details.PrivateKey)); err != nil {
		t.Fatalf("the stored key: %v", err)
	}
}

func TestImportPlainSSHKeyFileIsTitledByItsName(t *testing.T) {
	material, err := sshkey.GenerateEd25519Key("laptop")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Parse("/home/alper/.ssh/id_ed25519", material.PrivateKeyPEM, FormatAutomatic)
	if err != nil || len(result.Items) != 1 || result.Items[0].Overview.Title != "id_ed25519" || result.Items[0].Overview.Fingerprint != material.Fingerprint {
		t.Fatalf("%v %+v", err, result)
	}
}
