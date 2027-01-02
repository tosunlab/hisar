package importer

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshkey"
)

// FormatSSHPrivateKey is one SSH private key file, as ssh-keygen writes it (~/.ssh/id_ed25519, or a security key's
// ~/.ssh/id_ed25519_sk): OpenSSH or PEM, protected by a passphrase or not. It becomes one ssh-key item.
const FormatSSHPrivateKey = "ssh-private-key"

// isSSHPrivateKeyFile: the file is a PEM private key, which no password manager's export is.
func isSSHPrivateKeyFile(trimmed []byte) bool {
	firstLine, _, _ := bytes.Cut(trimmed, []byte("\n"))
	firstLine = bytes.TrimSpace(firstLine)
	return bytes.HasPrefix(firstLine, []byte("-----BEGIN ")) && bytes.HasSuffix(firstLine, []byte("PRIVATE KEY-----"))
}

// parseSSHPrivateKeyFile reads the key with its passphrase, when it has one (ErrPasswordRequired asks for it). The item's
// title is the security key file's comment, else the file's name.
func parseSSHPrivateKeyFile(fileName string, content, passphrase []byte) (*Result, error) {
	privateKey := append(bytes.Clone(bytes.TrimSpace(content)), '\n')
	defer clear(privateKey)
	title := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	if sshkey.IsSecurityKeyFile(privateKey) {
		if _, comment, err := sshkey.ParseSecurityKeyWithPassphrase(privateKey, passphrase); err == nil && strings.TrimSpace(comment) != "" {
			title = comment
		}
	}
	if strings.TrimSpace(title) == "" || title == "." {
		title = "SSH key"
	}
	material, err := sshkey.ImportPrivateKey(privateKey, passphrase, title)
	switch {
	case errors.Is(err, sshkey.ErrPassphraseRequired):
		return nil, ErrPasswordRequired
	case errors.Is(err, sshkey.ErrWrongPassphrase):
		return nil, wrongPasswordError{message: "the passphrase does not open this SSH key"}
	case errors.Is(err, sshkey.ErrUnsupportedKey):
		return nil, errors.New("this SSH key type is not supported; Hisar stores Ed25519, RSA, ECDSA and security key (sk-) keys")
	case err != nil:
		return nil, errors.New("this SSH private key could not be read")
	}
	defer clear(material.PrivateKeyPEM)
	title = strings.Join(strings.Fields(title), " ")
	return &Result{Items: []item.Item{{
		Overview: item.Overview{
			Title:       title,
			Category:    item.CategorySSHKey,
			PublicKey:   material.AuthorizedKey,
			Fingerprint: material.Fingerprint,
			KeyType:     material.KeyType,
		},
		Details: item.Details{PrivateKey: string(material.PrivateKeyPEM)},
	}}}, nil
}
