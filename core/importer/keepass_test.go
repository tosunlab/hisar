package importer

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/item"
	"golang.org/x/crypto/chacha20"
)

// keePassFixture describes a KDBX file to build from testdata/keepass.xml, the way KeePass and KeePassXC write one.
type keePassFixture struct {
	version   int
	cipherID  []byte
	kdfID     []byte
	stream    uint32
	password  string
	keyFile   []byte
	blockSize int
}

const keePassTestPassword = "correct horse battery staple"

// fastArgon2 keeps the tests quick; real databases use far more memory and passes.
const (
	keePassTestArgon2Memory     = 64 * 1024
	keePassTestArgon2Iterations = 2
	keePassTestAESRounds        = 1000
)

var protectedValuePattern = regexp.MustCompile(`(?s)<Value Protected="True">(.*?)</Value>`)

// protectKeePassXML replaces the text of each protected value with its encryption under stream, in document order.
func protectKeePassXML(t *testing.T, document []byte, stream cipher.Stream) []byte {
	t.Helper()
	return protectedValuePattern.ReplaceAllFunc(document, func(match []byte) []byte {
		inner := protectedValuePattern.FindSubmatch(match)[1]
		var text string
		if err := xml.Unmarshal(append(append([]byte("<v>"), inner...), []byte("</v>")...), &text); err != nil {
			t.Fatal(err)
		}
		value := []byte(text)
		stream.XORKeyStream(value, value)
		return []byte(`<Value Protected="True">` + base64.StdEncoding.EncodeToString(value) + `</Value>`)
	})
}

func writeKeePassVariantDictionary(entries ...any) []byte {
	var buffer bytes.Buffer
	buffer.Write([]byte{0x00, 0x01})
	for index := 0; index < len(entries); index += 2 {
		name := entries[index].(string)
		var valueType byte
		var value []byte
		switch typed := entries[index+1].(type) {
		case uint32:
			valueType, value = 0x04, binary.LittleEndian.AppendUint32(nil, typed)
		case uint64:
			valueType, value = 0x05, binary.LittleEndian.AppendUint64(nil, typed)
		case []byte:
			valueType, value = 0x42, typed
		}
		buffer.WriteByte(valueType)
		buffer.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(name))))
		buffer.WriteString(name)
		buffer.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(value))))
		buffer.Write(value)
	}
	buffer.WriteByte(0)
	return buffer.Bytes()
}

func randomBytes(t *testing.T, size int) []byte {
	t.Helper()
	data := make([]byte, size)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	return data
}

// buildKeePassDatabase writes a KDBX file of document with fixture's settings.
func buildKeePassDatabase(t *testing.T, document []byte, fixture keePassFixture) []byte {
	t.Helper()
	masterSeed, iv := randomBytes(t, 32), randomBytes(t, 16)
	if bytes.Equal(fixture.cipherID, keePassCipherChaCha) {
		iv = randomBytes(t, 12)
	}
	streamKey := randomBytes(t, 64)
	if fixture.stream == keePassStreamSalsa20 {
		streamKey = randomBytes(t, 32)
	}
	compositeKey, err := buildKeePassCompositeKey(Secrets{Password: []byte(fixture.password), KeyFile: fixture.keyFile})
	if err != nil {
		t.Fatal(err)
	}
	var header bytes.Buffer
	header.Write(binary.LittleEndian.AppendUint32(nil, keePassSignature1))
	header.Write(binary.LittleEndian.AppendUint32(nil, keePassSignature2))
	header.Write(binary.LittleEndian.AppendUint16(nil, 1))
	header.Write(binary.LittleEndian.AppendUint16(nil, uint16(fixture.version)))
	writeField := func(fieldID byte, data []byte) {
		header.WriteByte(fieldID)
		if fixture.version == 3 {
			header.Write(binary.LittleEndian.AppendUint16(nil, uint16(len(data))))
		} else {
			header.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data))))
		}
		header.Write(data)
	}
	writeField(keePassHeaderCipherID, fixture.cipherID)
	writeField(keePassHeaderCompression, binary.LittleEndian.AppendUint32(nil, 1))
	writeField(keePassHeaderMasterSeed, masterSeed)
	var transformedKey []byte
	streamStart := randomBytes(t, 32)
	if fixture.version == 3 {
		transformSeed := randomBytes(t, 32)
		writeField(keePassHeaderTransformSeed, transformSeed)
		writeField(keePassHeaderTransformRounds, binary.LittleEndian.AppendUint64(nil, keePassTestAESRounds))
		writeField(keePassHeaderEncryptionIV, iv)
		writeField(keePassHeaderProtectedStreamKey, streamKey)
		writeField(keePassHeaderStreamStartBytes, streamStart)
		writeField(keePassHeaderInnerRandomStreamID, binary.LittleEndian.AppendUint32(nil, fixture.stream))
		transformedKey, err = transformKeePassAESKey(transformSeed, keePassTestAESRounds, compositeKey)
	} else {
		writeField(keePassHeaderEncryptionIV, iv)
		salt := randomBytes(t, 32)
		var parameters []byte
		if bytes.Equal(fixture.kdfID, keePassKDFAES) {
			parameters = writeKeePassVariantDictionary("$UUID", fixture.kdfID, "R", uint64(keePassTestAESRounds), "S", salt)
			transformedKey, err = transformKeePassAESKey(salt, keePassTestAESRounds, compositeKey)
		} else {
			parameters = writeKeePassVariantDictionary("$UUID", fixture.kdfID, "S", salt, "P", uint32(2),
				"M", uint64(keePassTestArgon2Memory*1024), "I", uint64(keePassTestArgon2Iterations), "V", uint32(0x13))
			variant := crypt.Argon2d
			if bytes.Equal(fixture.kdfID, keePassKDFArgon2id) {
				variant = crypt.Argon2id
			}
			transformedKey, err = crypt.DeriveArgon2(crypt.Argon2Input{Variant: variant, Version: 0x13, Password: compositeKey, Salt: salt,
				Time: keePassTestArgon2Iterations, MemoryKiB: keePassTestArgon2Memory, Threads: 2, KeyLength: 32})
		}
		writeField(keePassHeaderKDFParameters, parameters)
	}
	if err != nil {
		t.Fatal(err)
	}
	writeField(keePassHeaderEnd, []byte("\r\n\r\n"))
	seeded := append(bytes.Clone(masterSeed), transformedKey...)
	encryptionKey := sha256.Sum256(seeded)

	var stream cipher.Stream
	if fixture.stream == keePassStreamSalsa20 {
		stream, _ = createKeePassStream(keePassStreamSalsa20, streamKey)
	} else {
		stream, _ = createKeePassStream(keePassStreamChaCha, streamKey)
	}
	protected := protectKeePassXML(t, document, stream)

	var plain bytes.Buffer
	if fixture.version == 4 {
		writeInner := func(fieldID byte, data []byte) {
			plain.WriteByte(fieldID)
			plain.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data))))
			plain.Write(data)
		}
		writeInner(keePassInnerHeaderStreamID, binary.LittleEndian.AppendUint32(nil, fixture.stream))
		writeInner(keePassInnerHeaderStreamKey, streamKey)
		writeInner(keePassInnerHeaderBinary, append([]byte{1}, []byte("%PDF-1.7 attachment")...))
		writeInner(keePassInnerHeaderEnd, nil)
	}
	plain.Write(protected)
	var compressed bytes.Buffer
	gzipWriter := gzip.NewWriter(&compressed)
	gzipWriter.Write(plain.Bytes())
	gzipWriter.Close()

	payload := compressed.Bytes()
	if fixture.version == 3 {
		// The hashed block stream, after the start bytes.
		var blocks bytes.Buffer
		blocks.Write(streamStart)
		index := uint32(0)
		for offset := 0; offset < len(payload); offset += fixture.blockSize {
			data := payload[offset:min(offset+fixture.blockSize, len(payload))]
			hash := sha256.Sum256(data)
			blocks.Write(binary.LittleEndian.AppendUint32(nil, index))
			blocks.Write(hash[:])
			blocks.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data))))
			blocks.Write(data)
			index++
		}
		blocks.Write(binary.LittleEndian.AppendUint32(nil, index))
		blocks.Write(make([]byte, 32))
		blocks.Write(binary.LittleEndian.AppendUint32(nil, 0))
		payload = blocks.Bytes()
	}
	ciphertext := encryptKeePassTestPayload(t, fixture.cipherID, encryptionKey[:], iv, payload)

	output := bytes.Clone(header.Bytes())
	if fixture.version == 3 {
		return append(output, ciphertext...)
	}
	headerHash := sha256.Sum256(header.Bytes())
	output = append(output, headerHash[:]...)
	hmacBase := sha512.Sum512(append(bytes.Clone(seeded), 1))
	output = append(output, computeKeePassBlockHMAC(hmacBase[:], ^uint64(0), header.Bytes())...)
	index := uint64(0)
	for offset := 0; ; offset += fixture.blockSize {
		data := ciphertext[min(offset, len(ciphertext)):min(offset+fixture.blockSize, len(ciphertext))]
		prefix := binary.LittleEndian.AppendUint64(nil, index)
		prefix = binary.LittleEndian.AppendUint32(prefix, uint32(len(data)))
		output = append(output, computeKeePassBlockHMAC(hmacBase[:], index, data, prefix...)...)
		output = binary.LittleEndian.AppendUint32(output, uint32(len(data)))
		output = append(output, data...)
		if len(data) == 0 {
			return output
		}
		index++
	}
}

func encryptKeePassTestPayload(t *testing.T, cipherID, key, iv, payload []byte) []byte {
	t.Helper()
	if bytes.Equal(cipherID, keePassCipherChaCha) {
		stream, err := chacha20.NewUnauthenticatedCipher(key, iv)
		if err != nil {
			t.Fatal(err)
		}
		ciphertext := make([]byte, len(payload))
		stream.XORKeyStream(ciphertext, payload)
		return ciphertext
	}
	padding := aes.BlockSize - len(payload)%aes.BlockSize
	padded := append(bytes.Clone(payload), bytes.Repeat([]byte{byte(padding)}, padding)...)
	block, _ := aes.NewCipher(key)
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)
	return ciphertext
}

func buildKeePassTestDatabase(t *testing.T, fixture keePassFixture) []byte {
	t.Helper()
	if fixture.blockSize == 0 {
		fixture.blockSize = 1 << 20
	}
	return buildKeePassDatabase(t, readFixture(t, "keepass.xml", testKeySet{}), fixture)
}

func TestParseKeePassDatabase(t *testing.T) {
	fixtures := map[string]keePassFixture{
		"KDBX 4, Argon2d, AES-256":       {version: 4, cipherID: keePassCipherAES, kdfID: keePassKDFArgon2d, stream: keePassStreamChaCha},
		"KDBX 4, Argon2id, ChaCha20":     {version: 4, cipherID: keePassCipherChaCha, kdfID: keePassKDFArgon2id, stream: keePassStreamChaCha, blockSize: 100},
		"KDBX 4, AES-KDF, AES-256":       {version: 4, cipherID: keePassCipherAES, kdfID: keePassKDFAES, stream: keePassStreamChaCha},
		"KDBX 3.1, AES-KDF, Salsa20":     {version: 3, cipherID: keePassCipherAES, stream: keePassStreamSalsa20, blockSize: 64},
		"KDBX 3.1, AES-KDF, ChaCha20":    {version: 3, cipherID: keePassCipherChaCha, stream: keePassStreamChaCha},
		"KDBX 4, password and key file":  {version: 4, cipherID: keePassCipherAES, kdfID: keePassKDFArgon2d, stream: keePassStreamChaCha, keyFile: []byte("any file can be a key file\n")},
		"KDBX 4, key file only (XML v2)": {version: 4, cipherID: keePassCipherAES, kdfID: keePassKDFArgon2id, stream: keePassStreamChaCha, keyFile: []byte(testKeyFileXML)},
	}
	for name, fixture := range fixtures {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(name, "key file only") {
				fixture.password = keePassTestPassword
			}
			content := buildKeePassTestDatabase(t, fixture)
			if format, err := DetectFormat("Passwords.kdbx", content); err != nil || format != FormatKeePass {
				t.Fatalf("format = %q %v", format, err)
			}
			if _, err := Parse("Passwords.kdbx", content, FormatAutomatic); !errors.Is(err, ErrPasswordRequired) {
				t.Errorf("without a password: %v", err)
			}
			if _, err := ParseWithSecrets("Passwords.kdbx", content, FormatAutomatic, Secrets{Password: []byte("wrong password")}); !errors.Is(err, ErrWrongPassword) {
				t.Errorf("wrong password: %v", err)
			}
			result, err := ParseWithSecrets("Passwords.kdbx", content, FormatAutomatic, Secrets{Password: []byte(fixture.password), KeyFile: fixture.keyFile})
			if err != nil {
				t.Fatal(err)
			}
			checkKeePassResult(t, result)
		})
	}
}

// testKeyFileXML is a KeePass 2.x XML key file (version 2.0) with its hash, as KeePassXC creates one.
const testKeyFileXML = `<?xml version="1.0" encoding="utf-8"?>
<KeyFile>
	<Meta>
		<Version>2.0</Version>
	</Meta>
	<Key>
		<Data Hash="7FC97C89">
			6B65792D 66696C65 2D6B6579 2D666F72 2D746573 74732D30 30303030 30303031
		</Data>
	</Key>
</KeyFile>
`

func checkKeePassResult(t *testing.T, result *Result) {
	t.Helper()
	if result.Format != FormatKeePass {
		t.Errorf("format = %q", result.Format)
	}
	if titles := getTitles(result.Items); !reflect.DeepEqual(titles, []string{"GitHub", "House notes", "Example passkey", "Database"}) {
		t.Errorf("titles = %q", titles)
	}
	gitHub := findTestItem(t, result, "GitHub")
	wantGitHub := item.Item{
		Overview: item.Overview{Title: "GitHub", Category: item.CategoryLogin, Username: "alice", URLs: []string{"https://github.com/login", "https://gist.github.com"}, Tags: []string{"code", "dev"}},
		Details: item.Details{
			Password: "gh-current-password", Notes: "Work account",
			OneTimePassword: "otpauth://totp/GitHub:alice?issuer=GitHub&secret=JBSWY3DPEHPK3PXP",
			Fields: []item.Field{
				{Name: "Recovery codes", Value: "1111-2222 3333-4444", Concealed: true},
				{Name: "Team", Value: "Platform"},
				{Name: "Expires", Value: "2027-06-30"},
				{Name: "Previous password (2024-05-01)", Value: "gh-old-password", Concealed: true},
			},
		},
	}
	gitHub.Overview.Tags = slices.Sorted(slices.Values(gitHub.Overview.Tags))
	if !reflect.DeepEqual(gitHub.Overview, wantGitHub.Overview) || !reflect.DeepEqual(gitHub.Details, wantGitHub.Details) {
		t.Errorf("GitHub = %+v\nwant %+v", gitHub, wantGitHub)
	}
	if notes := findTestItem(t, result, "House notes"); notes.Overview.Category != item.CategorySecureNote || notes.Details.Notes != "Gate code is on the fridge." {
		t.Errorf("House notes = %+v", notes)
	}
	if passkey := findTestItem(t, result, "Example passkey"); len(passkey.Details.Fields) != 0 {
		t.Errorf("the passkey's private key became a field: %+v", passkey.Details.Fields)
	}
	database := findTestItem(t, result, "Database")
	if database.Details.Password != "db & <root> pass" || !reflect.DeepEqual(database.Overview.Tags, []string{"Work/Servers"}) ||
		database.Details.OneTimePassword != "otpauth://totp/?algorithm=SHA256&digits=8&secret=GEZDGNBVGY3TQOJQ" || len(database.Details.Fields) != 0 {
		t.Errorf("Database = %+v %+v", database.Overview, database.Details)
	}
	checkSkipped(t, result, map[string]string{
		"Old router":      "in the KeePass recycle bin",
		"GitHub":          "“recovery.pdf” was not imported",
		"Example passkey": "passkey was not imported",
	})
}

func TestParseKeePassRejectsDamagedFiles(t *testing.T) {
	fixture := keePassFixture{version: 4, cipherID: keePassCipherAES, kdfID: keePassKDFAES, stream: keePassStreamChaCha, password: keePassTestPassword, blockSize: 256}
	content := buildKeePassTestDatabase(t, fixture)
	secrets := Secrets{Password: []byte(keePassTestPassword)}
	// A changed payload byte fails its block's HMAC; a changed header fails the header hash.
	changedPayload := bytes.Clone(content)
	changedPayload[len(changedPayload)-100] ^= 1
	changedHeader := bytes.Clone(content)
	changedHeader[20] ^= 1
	for name, damaged := range map[string][]byte{
		"payload": changedPayload, "header": changedHeader, "truncated": content[:len(content)/2], "only the signature": content[:12],
	} {
		_, err := ParseWithSecrets("Passwords.kdbx", damaged, FormatKeePass, secrets)
		if err == nil || errors.Is(err, ErrWrongPassword) && name != "header" {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), keePassTestPassword) {
			t.Errorf("%s: the error names the password", name)
		}
	}
	for offset := 0; offset < len(content); offset += 7 {
		ParseWithSecrets("Passwords.kdbx", content[:offset], FormatKeePass, secrets)
	}
	kdb := append(binary.LittleEndian.AppendUint32(nil, keePassSignature1), binary.LittleEndian.AppendUint32(nil, keePassSignatureKDB)...)
	if _, err := ParseWithSecrets("old.kdb", append(kdb, make([]byte, 120)...), FormatAutomatic, secrets); err == nil || !strings.Contains(err.Error(), "KeePass 1") {
		t.Errorf("KeePass 1: %v", err)
	}
}

func TestParseKeePassXCCSV(t *testing.T) {
	result := parseFixture(t, "KeePassXC.csv", readFixture(t, "keepassxc.csv", testKeySet{}), FormatAutomatic)
	if result.Format != FormatKeePassXCCSV {
		t.Fatalf("format = %q", result.Format)
	}
	if titles := getTitles(result.Items); !reflect.DeepEqual(titles, []string{"GitHub", "Database"}) {
		t.Errorf("titles = %q", titles)
	}
	gitHub := findTestItem(t, result, "GitHub")
	if gitHub.Details.OneTimePassword != "otpauth://totp/GitHub:alice?issuer=GitHub&secret=JBSWY3DPEHPK3PXP" || len(gitHub.Overview.Tags) != 0 ||
		gitHub.Details.Password != `pass"word` || len(gitHub.Details.Fields) != 0 {
		t.Errorf("GitHub = %+v %+v", gitHub.Overview, gitHub.Details)
	}
	if database := findTestItem(t, result, "Database"); !reflect.DeepEqual(database.Overview.Tags, []string{"Work/Servers"}) || database.Details.Notes != "line one\nline two" {
		t.Errorf("Database = %+v %+v", database.Overview, database.Details)
	}
}

// testdata/keepass-keyfile.kdbx is a committed KDBX 4 file (Argon2d, AES-256, ChaCha20 inner stream) that needs both
// its password and testdata/keepass-keyfile.keyx, so the reader stays compatible with files written before.
func TestParseCommittedKeePassDatabase(t *testing.T) {
	content := readFixture(t, "keepass-keyfile.kdbx", testKeySet{})
	keyFile := readFixture(t, "keepass-keyfile.keyx", testKeySet{})
	for name, secrets := range map[string]Secrets{
		"password only": {Password: []byte(keePassTestPassword)},
		"key file only": {KeyFile: keyFile},
	} {
		if _, err := ParseWithSecrets("Passwords.kdbx", content, FormatAutomatic, secrets); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s: %v", name, err)
		}
	}
	result, err := ParseWithSecrets("Passwords.kdbx", content, FormatAutomatic, Secrets{Password: []byte(keePassTestPassword), KeyFile: keyFile})
	if err != nil {
		t.Fatal(err)
	}
	checkKeePassResult(t, result)
}
