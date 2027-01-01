package importer

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/item"
	"golang.org/x/crypto/argon2"
)

// testdata/bitwarden-encrypted.json was written with Python's hashlib and the openssl command, not with Hisar's code,
// following Bitwarden's password-protected export (600000 PBKDF2-SHA256 iterations, as Bitwarden's default).
const bitwardenTestPassword = "export file password"

func TestParsePasswordProtectedBitwardenExport(t *testing.T) {
	content := readFixture(t, "bitwarden-encrypted.json", testKeySet{})
	if format, err := DetectFormat("bitwarden_encrypted_export.json", content); err != nil || format != FormatBitwardenEncryptedJSON {
		t.Fatalf("format = %q %v", format, err)
	}
	if _, err := Parse("export.json", content, FormatAutomatic); !errors.Is(err, ErrPasswordRequired) {
		t.Errorf("without a password: %v", err)
	}
	if _, err := ParseWithSecrets("export.json", content, FormatAutomatic, Secrets{Password: []byte("wrong")}); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	// Choosing plain Bitwarden JSON for this file still opens it.
	for _, format := range []string{FormatAutomatic, FormatBitwardenJSON, FormatBitwardenEncryptedJSON} {
		result, err := ParseWithSecrets("export.json", content, format, Secrets{Password: []byte(bitwardenTestPassword)})
		if err != nil {
			t.Fatalf("%q: %v", format, err)
		}
		checkBitwardenEncryptedResult(t, result)
	}
}

func checkBitwardenEncryptedResult(t *testing.T, result *Result) {
	t.Helper()
	if result.Format != FormatBitwardenEncryptedJSON {
		t.Errorf("format = %q", result.Format)
	}
	gitHub := findTestItem(t, result, "GitHub")
	want := item.Item{
		Overview: item.Overview{Title: "GitHub", Category: item.CategoryLogin, Username: "alice", URLs: []string{"https://github.com"}, Tags: []string{"Work"}},
		Details: item.Details{Password: "gh-password", Notes: "Work account", OneTimePassword: "otpauth://totp/GitHub:alice?issuer=GitHub&secret=JBSWY3DPEHPK3PXP",
			Fields: []item.Field{{Name: "Recovery codes", Value: "1111-2222", Concealed: true}}},
	}
	if !reflect.DeepEqual(gitHub.Overview, want.Overview) || !reflect.DeepEqual(gitHub.Details, want.Details) || !gitHub.IsFavorite {
		t.Errorf("GitHub = %+v", gitHub)
	}
	if note := findTestItem(t, result, "Wi-Fi"); note.Overview.Category != item.CategorySecureNote {
		t.Errorf("Wi-Fi = %+v", note)
	}
}

// sealBitwardenTestValue writes a type 2 EncString, as Bitwarden does.
func sealBitwardenTestValue(t *testing.T, key, plaintext []byte) string {
	t.Helper()
	iv := randomBytes(t, 16)
	padding := aes.BlockSize - len(plaintext)%aes.BlockSize
	padded := append(append([]byte{}, plaintext...), []byte(strings.Repeat(string(rune(padding)), padding))...)
	block, _ := aes.NewCipher(key[:32])
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)
	mac := hmac.New(sha256.New, key[32:])
	mac.Write(iv)
	mac.Write(ciphertext)
	return "2." + base64.StdEncoding.EncodeToString(iv) + "|" + base64.StdEncoding.EncodeToString(ciphertext) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// buildArgon2BitwardenExport writes a password-protected export with Argon2id, which Bitwarden uses for accounts set
// to it: the salt is hashed with SHA-256 and the memory is in MiB.
func buildArgon2BitwardenExport(t *testing.T, password string, data []byte) []byte {
	t.Helper()
	salt := base64.StdEncoding.EncodeToString(randomBytes(t, 16))
	saltHash := sha256.Sum256([]byte(salt))
	material := argon2.IDKey([]byte(password), saltHash[:], 3, 16*1024, 2, 32)
	encryptionKey, _ := hkdf.Expand(sha256.New, material, "enc", 32)
	macKey, _ := hkdf.Expand(sha256.New, material, "mac", 32)
	key := append(encryptionKey, macKey...)
	content, err := json.Marshal(map[string]any{
		"encrypted": true, "passwordProtected": true, "salt": salt, "kdfType": 1, "kdfIterations": 3, "kdfMemory": 16, "kdfParallelism": 2,
		"encKeyValidation_DO_NOT_EDIT": sealBitwardenTestValue(t, key, []byte("5f3e7a2c-4d1b-4e8f-9a6c-2b7d0e1f3a45")),
		"data":                         sealBitwardenTestValue(t, key, data),
	})
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestParseArgon2BitwardenExport(t *testing.T) {
	data := readFixture(t, "bitwarden.json", createTestKeySet(t))
	content := buildArgon2BitwardenExport(t, "argon password", data)
	plain := parseFixture(t, "plain.json", data, FormatBitwardenJSON)
	result, err := ParseWithSecrets("export.json", content, FormatAutomatic, Secrets{Password: []byte("argon password")})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(getTitles(result.Items), getTitles(plain.Items)) || len(result.Skipped) != len(plain.Skipped) {
		t.Errorf("titles = %q, want %q", getTitles(result.Items), getTitles(plain.Items))
	}
	if _, err := ParseWithSecrets("export.json", content, FormatAutomatic, Secrets{Password: []byte("argon passwor")}); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
}

func TestParseBitwardenEncryptedRejectsMalformedFiles(t *testing.T) {
	content := readFixture(t, "bitwarden-encrypted.json", testKeySet{})
	var document map[string]any
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}
	change := func(name string, value any) []byte {
		changed := map[string]any{}
		for key, original := range document {
			changed[key] = original
		}
		if value == nil {
			delete(changed, name)
		} else {
			changed[name] = value
		}
		encoded, _ := json.Marshal(changed)
		return encoded
	}
	data := document["data"].(string)
	parts := strings.Split(data, "|")
	badMAC := parts[0] + "|" + parts[1] + "|" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	cases := map[string][]byte{
		"data with a bad MAC":   change("data", badMAC),
		"truncated data":        change("data", data[:len(data)/2]),
		"data of another type":  change("data", "0."+strings.TrimPrefix(data, "2.")),
		"no salt":               change("salt", nil),
		"too few iterations":    change("kdfIterations", 1000),
		"too many iterations":   change("kdfIterations", 100_000_000),
		"an unknown KDF":        change("kdfType", 7),
		"huge Argon2 memory":    change("kdfType", 1),
		"truncated file":        content[:len(content)/2],
		"no validation":         change("encKeyValidation_DO_NOT_EDIT", nil),
		"validation not base64": change("encKeyValidation_DO_NOT_EDIT", "2.!!|!!|!!"),
	}
	for name, malformed := range cases {
		_, err := ParseWithSecrets("export.json", malformed, FormatBitwardenEncryptedJSON, Secrets{Password: []byte(bitwardenTestPassword)})
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s: reported as a wrong password: %v", name, err)
		}
		if strings.Contains(err.Error(), bitwardenTestPassword) {
			t.Errorf("%s: the error names the password", name)
		}
	}
}
