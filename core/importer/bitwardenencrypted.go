package importer

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Bitwarden's password-protected export: the vault's plain JSON export sealed with a key derived from the file
// password. The key is the KDF's 32 bytes (PBKDF2-SHA256, or Argon2id over the SHA-256 of the salt), stretched with
// HKDF-Expand-SHA256 into an AES-256-CBC key ("enc") and an HMAC-SHA256 key ("mac"). The salt is the UTF-8 of the
// base64 text in the file, as Bitwarden uses it. Each value is an EncString of type 2: "2.<iv>|<ciphertext>|<mac>",
// base64, with the MAC over the IV and the ciphertext.
const (
	bitwardenKDFPBKDF2   = 0
	bitwardenKDFArgon2id = 1
)

// Bitwarden's own limits for an imported file (password-protected-kdf-config.ts and the SDK's kdf.rs), so a file cannot
// make Hisar work for hours or allocate gigabytes.
const (
	bitwardenMinPBKDF2Iterations   = 5000
	bitwardenMaxPBKDF2Iterations   = 2_000_000
	bitwardenMinArgon2Iterations   = 2
	bitwardenMaxArgon2Iterations   = 10
	bitwardenMinArgon2MemoryMiB    = 16
	bitwardenMaxArgon2MemoryMiB    = 1024
	bitwardenMaxArgon2Parallelism  = 16
	bitwardenEncStringAESCBCHMAC   = "2"
	bitwardenEncryptedExportReason = "this Bitwarden export is damaged; export it from Bitwarden again"
)

var errPasswordProtectedBitwarden = errors.New("importer: password-protected Bitwarden export")

var errDamagedBitwardenEncryptedExport = errors.New(bitwardenEncryptedExportReason)

type bitwardenEncryptedExport struct {
	Encrypted         bool   `json:"encrypted"`
	PasswordProtected bool   `json:"passwordProtected"`
	Salt              string `json:"salt"`
	KDFType           *int   `json:"kdfType"`
	KDFIterations     int    `json:"kdfIterations"`
	KDFMemory         int    `json:"kdfMemory"`
	KDFParallelism    int    `json:"kdfParallelism"`
	KeyValidation     string `json:"encKeyValidation_DO_NOT_EDIT"`
	Data              string `json:"data"`
}

func parseBitwardenEncryptedJSON(content []byte, password []byte) (*Result, error) {
	var export bitwardenEncryptedExport
	if err := json.Unmarshal(content, &export); err != nil {
		return nil, errors.New("the Bitwarden export could not be read; export it from Bitwarden again")
	}
	if !export.Encrypted {
		return nil, errors.New("this Bitwarden export is not password protected; choose “Bitwarden JSON (not encrypted)”")
	}
	if !export.PasswordProtected {
		return nil, ErrEncryptedExport
	}
	if export.Salt == "" || export.KeyValidation == "" || export.Data == "" || export.KDFType == nil {
		return nil, errDamagedBitwardenEncryptedExport
	}
	if len(password) == 0 {
		return nil, ErrPasswordRequired
	}
	key, err := deriveBitwardenExportKey(export, password)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	validation, err := openBitwardenEncString(export.KeyValidation, key)
	if err != nil {
		return nil, err
	}
	clear(validation)
	plaintext, err := openBitwardenEncString(export.Data, key)
	if errors.Is(err, ErrWrongPassword) {
		// The key opened the validation value, so the data itself was changed.
		return nil, errDamagedBitwardenEncryptedExport
	}
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(plaintext, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("this password-protected Bitwarden export does not hold a JSON export; export it from Bitwarden again as “.json (Encrypted)”")
	}
	result, err := parseBitwardenJSON(trimmed)
	if errors.Is(err, errPasswordProtectedBitwarden) || errors.Is(err, ErrEncryptedExport) {
		return nil, errDamagedBitwardenEncryptedExport
	}
	return result, err
}

// deriveBitwardenExportKey returns the 64 bytes of the AES key and the MAC key.
func deriveBitwardenExportKey(export bitwardenEncryptedExport, password []byte) ([]byte, error) {
	var material []byte
	switch *export.KDFType {
	case bitwardenKDFPBKDF2:
		if export.KDFIterations < bitwardenMinPBKDF2Iterations || export.KDFIterations > bitwardenMaxPBKDF2Iterations {
			return nil, fmt.Errorf("this Bitwarden export uses %d PBKDF2 iterations; Hisar opens exports with %d to %d", export.KDFIterations, bitwardenMinPBKDF2Iterations, bitwardenMaxPBKDF2Iterations)
		}
		derived, err := pbkdf2.Key(sha256.New, string(password), []byte(export.Salt), export.KDFIterations, 32)
		if err != nil {
			return nil, errDamagedBitwardenEncryptedExport
		}
		material = derived
	case bitwardenKDFArgon2id:
		if export.KDFIterations < bitwardenMinArgon2Iterations || export.KDFIterations > bitwardenMaxArgon2Iterations ||
			export.KDFMemory < bitwardenMinArgon2MemoryMiB || export.KDFMemory > bitwardenMaxArgon2MemoryMiB ||
			export.KDFParallelism < 1 || export.KDFParallelism > bitwardenMaxArgon2Parallelism {
			return nil, errors.New("this Bitwarden export uses Argon2id settings outside the ones Bitwarden allows; export it from Bitwarden again")
		}
		saltHash := sha256.Sum256([]byte(export.Salt))
		material = argon2.IDKey(password, saltHash[:], uint32(export.KDFIterations), uint32(export.KDFMemory)*1024, uint8(export.KDFParallelism), 32)
	default:
		return nil, errors.New("this Bitwarden export uses a key derivation Hisar does not know; export it from Bitwarden again")
	}
	defer clear(material)
	encryptionKey, err := hkdf.Expand(sha256.New, material, "enc", 32)
	if err != nil {
		return nil, errDamagedBitwardenEncryptedExport
	}
	macKey, err := hkdf.Expand(sha256.New, material, "mac", 32)
	if err != nil {
		return nil, errDamagedBitwardenEncryptedExport
	}
	key := append(encryptionKey, macKey...)
	clear(macKey)
	return key, nil
}

// openBitwardenEncString checks the MAC before decrypting; a MAC that does not match means the wrong password.
func openBitwardenEncString(text string, key []byte) ([]byte, error) {
	kind, rest, isFound := strings.Cut(text, ".")
	if !isFound || kind != bitwardenEncStringAESCBCHMAC {
		return nil, errors.New("this Bitwarden export uses an encryption Hisar does not read; export it from Bitwarden again")
	}
	parts := strings.Split(rest, "|")
	if len(parts) != 3 {
		return nil, errDamagedBitwardenEncryptedExport
	}
	iv, ivErr := base64.StdEncoding.DecodeString(parts[0])
	ciphertext, ciphertextErr := base64.StdEncoding.DecodeString(parts[1])
	tag, tagErr := base64.StdEncoding.DecodeString(parts[2])
	if ivErr != nil || ciphertextErr != nil || tagErr != nil || len(iv) != aes.BlockSize || len(tag) != sha256.Size ||
		len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errDamagedBitwardenEncryptedExport
	}
	mac := hmac.New(sha256.New, key[32:])
	mac.Write(iv)
	mac.Write(ciphertext)
	if !hmac.Equal(mac.Sum(nil), tag) {
		return nil, wrongPasswordError{"the password does not open this Bitwarden export; enter the password you chose when you exported it"}
	}
	block, err := aes.NewCipher(key[:32])
	if err != nil {
		return nil, errDamagedBitwardenEncryptedExport
	}
	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)
	unpadded, err := removePKCS7Padding(plaintext)
	if err != nil {
		clear(plaintext)
		return nil, errDamagedBitwardenEncryptedExport
	}
	return unpadded, nil
}

func removePKCS7Padding(plaintext []byte) ([]byte, error) {
	if len(plaintext) == 0 {
		return nil, errors.New("importer: empty plaintext")
	}
	padding := int(plaintext[len(plaintext)-1])
	if padding == 0 || padding > aes.BlockSize || padding > len(plaintext) {
		return nil, errors.New("importer: bad padding")
	}
	for _, value := range plaintext[len(plaintext)-padding:] {
		if int(value) != padding {
			return nil, errors.New("importer: bad padding")
		}
	}
	return plaintext[:len(plaintext)-padding], nil
}
