package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/importer"
)

// TestImportPreviewOfSecurityKeySSHKey: hisar import reads an ssh-keygen -t ed25519-sk file by itself, with its
// passphrase, and previews one SSH key.
func TestImportPreviewOfSecurityKeySSHKey(t *testing.T) {
	content, err := os.ReadFile("../../../core/sshkey/testdata/openssh/ed25519_sk1_pw")
	if err != nil {
		t.Fatal(err)
	}
	result, err := importer.ParseWithSecrets("id_ed25519_sk", content, importer.FormatAutomatic, importer.Secrets{Password: []byte("mekmitasdigoat")})
	if err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	printImportPreview(&buffer, "id_ed25519_sk", result, "Personal", nil, true)
	output := buffer.String()
	for _, want := range []string{"Format:          SSH private key", "SSH keys:        1"} {
		if !strings.Contains(output, want) {
			t.Errorf("preview misses %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "PRIVATE KEY") {
		t.Errorf("preview shows the key:\n%s", output)
	}
}
