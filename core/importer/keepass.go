package importer

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tryhisar/hisar/core/crypt"
	"golang.org/x/crypto/chacha20"
	"golang.org/x/crypto/salsa20/salsa"
)

// KeePass databases (KDBX 3.1 and 4, as KeePass 2 and KeePassXC write them). The file is an outer header, then the
// XML document encrypted with a key derived from the composite key (the SHA-256 of the password, followed by the key
// file's key) by AES-KDF or Argon2. KDBX 4 authenticates the header and each block of the payload with HMAC-SHA256;
// KDBX 3.1 checks the first 32 decrypted bytes and the SHA-256 of each block. Protected values inside the XML (the
// passwords, and fields marked protected) are XORed with a ChaCha20 or Salsa20 key stream in document order.
const (
	keePassSignature1      = 0x9AA2D903
	keePassSignature2      = 0xB54BFB67
	keePassSignatureKDB    = 0xB54BFB65
	keePassSignatureBeta   = 0xB54BFB66
	keePassMaxDocumentSize = 256 << 20
)

const (
	keePassHeaderEnd                 = 0
	keePassHeaderCipherID            = 2
	keePassHeaderCompression         = 3
	keePassHeaderMasterSeed          = 4
	keePassHeaderTransformSeed       = 5
	keePassHeaderTransformRounds     = 6
	keePassHeaderEncryptionIV        = 7
	keePassHeaderProtectedStreamKey  = 8
	keePassHeaderStreamStartBytes    = 9
	keePassHeaderInnerRandomStreamID = 10
	keePassHeaderKDFParameters       = 11
)

const (
	keePassInnerHeaderEnd       = 0
	keePassInnerHeaderStreamID  = 1
	keePassInnerHeaderStreamKey = 2
	keePassInnerHeaderBinary    = 3
)

const (
	keePassStreamNone    = 0
	keePassStreamSalsa20 = 2
	keePassStreamChaCha  = 3
)

var (
	keePassCipherAES     = mustDecodeHex("31c1f2e6bf714350be5805216afc5aff")
	keePassCipherChaCha  = mustDecodeHex("d6038a2b8b6f4cb5a524339a31dbb59a")
	keePassCipherTwofish = mustDecodeHex("ad68f29f576f4bb9a36ad47af965346c")
	keePassKDFAES        = mustDecodeHex("c9d9f39a628a4460bf740d08c18a4fea")
	keePassKDFAESKDBX4   = mustDecodeHex("7c02bb8279a74ac0927d114a00648238")
	keePassKDFArgon2d    = mustDecodeHex("ef636ddf8c29444b91f7a9a403e30a0c")
	keePassKDFArgon2id   = mustDecodeHex("9e298b1956db4773b23dfc3ec6f0a1e6")
	keePassSalsa20Nonce  = []byte{0xE8, 0x30, 0x09, 0x4B, 0x97, 0x20, 0x5D, 0x2A}
)

// Limits on the key derivation a file asks for, so a crafted file cannot make Hisar work for hours or allocate more
// memory than a computer has. KeePassXC's own settings stay well inside them.
const (
	keePassMaxAESRounds        = 1_000_000_000
	keePassMaxArgon2Memory     = 2 << 30
	keePassMaxArgon2Iterations = 10_000
	keePassMaxArgon2Work       = 1 << 46
	keePassMaxArgon2Lanes      = 256
)

var (
	errDamagedKeePass  = errors.New("this KeePass database is damaged; open it in KeePass or KeePassXC and save it again")
	errWrongKeePassKey = wrongPasswordError{"the password or key file does not open this KeePass database; check both, and that the database is not damaged"}
)

func mustDecodeHex(text string) []byte {
	decoded, err := hex.DecodeString(text)
	if err != nil {
		panic(err)
	}
	return decoded
}

func isKeePassDatabase(content []byte) bool {
	if len(content) < 8 || binary.LittleEndian.Uint32(content[0:4]) != keePassSignature1 {
		return false
	}
	switch binary.LittleEndian.Uint32(content[4:8]) {
	case keePassSignature2, keePassSignatureKDB, keePassSignatureBeta:
		return true
	}
	return false
}

type keePassHeader struct {
	major               uint16
	cipherID            []byte
	compression         uint32
	masterSeed          []byte
	encryptionIV        []byte
	transformSeed       []byte
	transformRounds     uint64
	protectedStreamKey  []byte
	streamStartBytes    []byte
	innerRandomStreamID uint32
	kdfParameters       map[string][]byte
	kdfTypes            map[string]byte
	length              int
}

func readKeePassHeader(content []byte) (*keePassHeader, error) {
	if !isKeePassDatabase(content) {
		return nil, errors.New("this file is not a KeePass database")
	}
	switch binary.LittleEndian.Uint32(content[4:8]) {
	case keePassSignatureKDB:
		return nil, errors.New("this is a KeePass 1 database (.kdb), which Hisar does not read; open it in KeePassXC or KeePass 2 and save it as .kdbx")
	case keePassSignatureBeta:
		return nil, errors.New("this KeePass database is from a test version of KeePass 2; open it in KeePass 2 and save it again")
	}
	if len(content) < 12 {
		return nil, errDamagedKeePass
	}
	header := &keePassHeader{major: binary.LittleEndian.Uint16(content[10:12])}
	if header.major == 2 {
		// KDBX 2 (KeePass 2.0 to 2.19) has the layout of 3.1.
		header.major = 3
	}
	if header.major != 3 && header.major != 4 {
		return nil, fmt.Errorf("this KeePass database has version %d, which Hisar does not read; open it in KeePassXC and save it again", header.major)
	}
	position := 12
	for {
		sizeLength := 4
		if header.major == 3 {
			sizeLength = 2
		}
		if position+1+sizeLength > len(content) {
			return nil, errDamagedKeePass
		}
		fieldID := content[position]
		position++
		var size int
		if header.major == 3 {
			size = int(binary.LittleEndian.Uint16(content[position:]))
		} else {
			size = int(binary.LittleEndian.Uint32(content[position:]))
		}
		position += sizeLength
		if size < 0 || size > len(content)-position {
			return nil, errDamagedKeePass
		}
		data := content[position : position+size]
		position += size
		switch fieldID {
		case keePassHeaderEnd:
			header.length = position
			return header, header.check()
		case keePassHeaderCipherID:
			header.cipherID = data
		case keePassHeaderCompression:
			if len(data) != 4 {
				return nil, errDamagedKeePass
			}
			header.compression = binary.LittleEndian.Uint32(data)
		case keePassHeaderMasterSeed:
			header.masterSeed = data
		case keePassHeaderTransformSeed:
			header.transformSeed = data
		case keePassHeaderTransformRounds:
			if len(data) != 8 {
				return nil, errDamagedKeePass
			}
			header.transformRounds = binary.LittleEndian.Uint64(data)
		case keePassHeaderEncryptionIV:
			header.encryptionIV = data
		case keePassHeaderProtectedStreamKey:
			header.protectedStreamKey = data
		case keePassHeaderStreamStartBytes:
			header.streamStartBytes = data
		case keePassHeaderInnerRandomStreamID:
			if len(data) != 4 {
				return nil, errDamagedKeePass
			}
			header.innerRandomStreamID = binary.LittleEndian.Uint32(data)
		case keePassHeaderKDFParameters:
			parameters, types, err := readKeePassVariantDictionary(data)
			if err != nil {
				return nil, err
			}
			header.kdfParameters, header.kdfTypes = parameters, types
		}
	}
}

func (header *keePassHeader) check() error {
	if len(header.masterSeed) != 32 || header.compression > 1 {
		return errDamagedKeePass
	}
	switch {
	case bytes.Equal(header.cipherID, keePassCipherAES):
		if len(header.encryptionIV) != aes.BlockSize {
			return errDamagedKeePass
		}
	case bytes.Equal(header.cipherID, keePassCipherChaCha):
		if len(header.encryptionIV) != chacha20.NonceSize {
			return errDamagedKeePass
		}
	case bytes.Equal(header.cipherID, keePassCipherTwofish):
		return errors.New("this KeePass database is encrypted with Twofish, which Hisar does not read; in KeePassXC choose AES-256 or ChaCha20 under Database → Database Security → Encryption Settings, save, and import again")
	default:
		return errors.New("this KeePass database uses a cipher Hisar does not read; choose AES-256 or ChaCha20 in KeePassXC and save it again")
	}
	if header.major == 3 {
		if len(header.transformSeed) != 32 || len(header.streamStartBytes) != 32 || len(header.protectedStreamKey) == 0 {
			return errDamagedKeePass
		}
		return nil
	}
	if header.kdfParameters == nil {
		return errDamagedKeePass
	}
	return nil
}

// readKeePassVariantDictionary reads KDBX 4's typed key-value list: a version (major 1), then entries of a type byte,
// an int32 key length, the key, an int32 value length and the value, until a type 0.
func readKeePassVariantDictionary(data []byte) (map[string][]byte, map[string]byte, error) {
	if len(data) < 2 || data[1] != 1 {
		return nil, nil, errDamagedKeePass
	}
	values, types := map[string][]byte{}, map[string]byte{}
	position := 2
	for {
		if position >= len(data) {
			return nil, nil, errDamagedKeePass
		}
		valueType := data[position]
		position++
		if valueType == 0 {
			return values, types, nil
		}
		var fields [2][]byte
		for index := range fields {
			if position+4 > len(data) {
				return nil, nil, errDamagedKeePass
			}
			size := int(int32(binary.LittleEndian.Uint32(data[position:])))
			position += 4
			if size < 0 || size > len(data)-position {
				return nil, nil, errDamagedKeePass
			}
			fields[index] = data[position : position+size]
			position += size
		}
		values[string(fields[0])], types[string(fields[0])] = fields[1], valueType
	}
}

// buildKeePassCompositeKey hashes the password and appends the key file's key, then hashes them together.
func buildKeePassCompositeKey(secrets Secrets) ([]byte, error) {
	composite := sha256.New()
	if len(secrets.Password) > 0 || len(secrets.KeyFile) == 0 {
		passwordHash := sha256.Sum256(secrets.Password)
		composite.Write(passwordHash[:])
		clear(passwordHash[:])
	}
	if len(secrets.KeyFile) > 0 {
		key, err := readKeePassKeyFile(secrets.KeyFile)
		if err != nil {
			return nil, err
		}
		composite.Write(key)
		clear(key)
	}
	return composite.Sum(nil), nil
}

// readKeePassKeyFile returns a key file's 32 bytes: the key of an XML key file (version 1.0 in base64, 2.0 in hex with
// a hash to check), a file of exactly 32 bytes, or of 64 hexadecimal digits, as they are, and any other file's SHA-256.
func readKeePassKeyFile(content []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")))
	if bytes.HasPrefix(trimmed, []byte("<?xml")) || bytes.HasPrefix(trimmed, []byte("<KeyFile")) {
		var keyFile struct {
			Version string `xml:"Meta>Version"`
			Data    struct {
				Hash string `xml:"Hash,attr"`
				Text string `xml:",chardata"`
			} `xml:"Key>Data"`
		}
		if err := xml.Unmarshal(trimmed, &keyFile); err == nil && keyFile.Data.Text != "" {
			switch {
			case strings.HasPrefix(keyFile.Version, "1."):
				key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyFile.Data.Text))
				if err != nil {
					return nil, errors.New("this KeePass key file is damaged")
				}
				return key, nil
			case strings.HasPrefix(keyFile.Version, "2."):
				key, err := hex.DecodeString(strings.Join(strings.Fields(keyFile.Data.Text), ""))
				if err != nil {
					return nil, errors.New("this KeePass key file is damaged")
				}
				if keyFile.Data.Hash != "" {
					hash := sha256.Sum256(key)
					expected, err := hex.DecodeString(keyFile.Data.Hash)
					if err != nil || len(expected) > len(hash) || !bytes.Equal(hash[:len(expected)], expected) {
						return nil, errors.New("this KeePass key file is damaged; its key does not match its hash")
					}
				}
				return key, nil
			}
		}
	}
	if len(content) == 32 {
		return bytes.Clone(content), nil
	}
	if len(content) == 64 {
		if key, err := hex.DecodeString(string(content)); err == nil {
			return key, nil
		}
	}
	hash := sha256.Sum256(content)
	return hash[:], nil
}

func transformKeePassKey(header *keePassHeader, compositeKey []byte) ([]byte, error) {
	if header.major == 3 {
		return transformKeePassAESKey(header.transformSeed, header.transformRounds, compositeKey)
	}
	kdfID := header.kdfParameters["$UUID"]
	switch {
	case bytes.Equal(kdfID, keePassKDFAES) || bytes.Equal(kdfID, keePassKDFAESKDBX4):
		rounds, roundsOK := readKeePassUint(header, "R")
		if !roundsOK {
			return nil, errDamagedKeePass
		}
		return transformKeePassAESKey(header.kdfParameters["S"], rounds, compositeKey)
	case bytes.Equal(kdfID, keePassKDFArgon2d) || bytes.Equal(kdfID, keePassKDFArgon2id):
		variant := crypt.Argon2d
		if bytes.Equal(kdfID, keePassKDFArgon2id) {
			variant = crypt.Argon2id
		}
		memory, memoryOK := readKeePassUint(header, "M")
		iterations, iterationsOK := readKeePassUint(header, "I")
		lanes, lanesOK := readKeePassUint(header, "P")
		version, versionOK := readKeePassUint(header, "V")
		if !memoryOK || !iterationsOK || !lanesOK || !versionOK || len(header.kdfParameters["S"]) == 0 {
			return nil, errDamagedKeePass
		}
		if memory < 8*1024 || memory > keePassMaxArgon2Memory || iterations < 1 || iterations > keePassMaxArgon2Iterations ||
			lanes < 1 || lanes > keePassMaxArgon2Lanes || iterations*(memory/1024) > keePassMaxArgon2Work {
			return nil, errors.New("this KeePass database asks for more Argon2 memory or time than Hisar allows (2 GB); lower them in KeePassXC under Database → Database Security, save, and import again")
		}
		key, err := crypt.DeriveArgon2(crypt.Argon2Input{
			Variant: variant, Version: uint32(version), Password: compositeKey, Salt: header.kdfParameters["S"],
			Secret: header.kdfParameters["K"], AssociatedData: header.kdfParameters["A"],
			Time: uint32(iterations), MemoryKiB: uint32(memory / 1024), Threads: uint32(lanes), KeyLength: 32,
		})
		if err != nil {
			return nil, errDamagedKeePass
		}
		return key, nil
	}
	return nil, errors.New("this KeePass database uses a key derivation Hisar does not read; choose Argon2 or AES-KDF in KeePassXC and save it again")
}

// readKeePassUint reads a UInt32 (type 0x04) or UInt64 (type 0x05) KDF parameter.
func readKeePassUint(header *keePassHeader, name string) (uint64, bool) {
	value := header.kdfParameters[name]
	switch header.kdfTypes[name] {
	case 0x04:
		if len(value) == 4 {
			return uint64(binary.LittleEndian.Uint32(value)), true
		}
	case 0x05:
		if len(value) == 8 {
			return binary.LittleEndian.Uint64(value), true
		}
	}
	return 0, false
}

// transformKeePassAESKey is AES-KDF: the composite key's two halves encrypted rounds times with AES-256-ECB under seed,
// then hashed.
func transformKeePassAESKey(seed []byte, rounds uint64, compositeKey []byte) ([]byte, error) {
	if len(seed) != 32 {
		return nil, errDamagedKeePass
	}
	if rounds > keePassMaxAESRounds {
		return nil, errors.New("this KeePass database asks for more AES-KDF rounds than Hisar allows; lower them in KeePassXC under Database → Database Security, save, and import again")
	}
	block, err := aes.NewCipher(seed)
	if err != nil {
		return nil, errDamagedKeePass
	}
	key := bytes.Clone(compositeKey)
	defer clear(key)
	for round := uint64(0); round < rounds; round++ {
		block.Encrypt(key[0:16], key[0:16])
		block.Encrypt(key[16:32], key[16:32])
	}
	hash := sha256.Sum256(key)
	return hash[:], nil
}

// keePassDocument is the decrypted XML and the key stream of its protected values.
type keePassDocument struct {
	xml    []byte
	stream cipher.Stream
}

func openKeePass(content []byte, secrets Secrets) (*keePassDocument, error) {
	header, err := readKeePassHeader(content)
	if err != nil {
		return nil, err
	}
	if len(secrets.Password) == 0 && len(secrets.KeyFile) == 0 {
		return nil, ErrPasswordRequired
	}
	compositeKey, err := buildKeePassCompositeKey(secrets)
	if err != nil {
		return nil, err
	}
	defer clear(compositeKey)
	transformedKey, err := transformKeePassKey(header, compositeKey)
	if err != nil {
		return nil, err
	}
	defer clear(transformedKey)
	seeded := append(bytes.Clone(header.masterSeed), transformedKey...)
	defer clear(seeded)
	encryptionKey := sha256.Sum256(seeded)
	defer clear(encryptionKey[:])
	var payload []byte
	if header.major == 3 {
		payload, err = readKeePass3Payload(header, content[header.length:], encryptionKey[:])
	} else {
		payload, err = readKeePass4Payload(header, content, seeded)
	}
	if err != nil {
		return nil, err
	}
	defer clear(payload)
	if header.compression == 1 {
		decompressed, err := gunzipKeePass(payload)
		if err != nil {
			return nil, err
		}
		clear(payload)
		payload = decompressed
	}
	streamID, streamKey := header.innerRandomStreamID, header.protectedStreamKey
	document := payload
	if header.major == 4 {
		streamID, streamKey, document, err = readKeePassInnerHeader(payload)
		if err != nil {
			return nil, err
		}
	}
	stream, err := createKeePassStream(streamID, streamKey)
	if err != nil {
		return nil, err
	}
	return &keePassDocument{xml: bytes.Clone(document), stream: stream}, nil
}

func readKeePass4Payload(header *keePassHeader, content, seeded []byte) ([]byte, error) {
	headerBytes := content[:header.length]
	if len(content) < header.length+64 {
		return nil, errDamagedKeePass
	}
	headerHash := sha256.Sum256(headerBytes)
	if subtle.ConstantTimeCompare(headerHash[:], content[header.length:header.length+32]) != 1 {
		return nil, errDamagedKeePass
	}
	hmacBase := sha512.Sum512(append(bytes.Clone(seeded), 1))
	defer clear(hmacBase[:])
	if !hmac.Equal(computeKeePassBlockHMAC(hmacBase[:], ^uint64(0), headerBytes), content[header.length+32:header.length+64]) {
		return nil, errWrongKeePassKey
	}
	ciphertext := []byte{}
	position := header.length + 64
	for blockIndex := uint64(0); ; blockIndex++ {
		if position+36 > len(content) {
			return nil, errDamagedKeePass
		}
		blockHMAC := content[position : position+32]
		size := int(int32(binary.LittleEndian.Uint32(content[position+32:])))
		position += 36
		if size < 0 || size > len(content)-position {
			return nil, errDamagedKeePass
		}
		data := content[position : position+size]
		position += size
		var prefix [12]byte
		binary.LittleEndian.PutUint64(prefix[0:8], blockIndex)
		binary.LittleEndian.PutUint32(prefix[8:12], uint32(size))
		if !hmac.Equal(computeKeePassBlockHMAC(hmacBase[:], blockIndex, data, prefix[:]...), blockHMAC) {
			return nil, errDamagedKeePass
		}
		if size == 0 {
			break
		}
		ciphertext = append(ciphertext, data...)
	}
	encryptionKey := sha256.Sum256(seeded)
	defer clear(encryptionKey[:])
	return decryptKeePassPayload(header, ciphertext, encryptionKey[:])
}

// computeKeePassBlockHMAC is HMAC-SHA256 under the block's key, SHA-512 of the block index and the HMAC base, over
// prefix (the index and size of a payload block) and then data.
func computeKeePassBlockHMAC(hmacBase []byte, blockIndex uint64, data []byte, prefix ...byte) []byte {
	var indexBytes [8]byte
	binary.LittleEndian.PutUint64(indexBytes[:], blockIndex)
	blockKey := sha512.Sum512(append(indexBytes[:], hmacBase...))
	defer clear(blockKey[:])
	mac := hmac.New(sha256.New, blockKey[:])
	mac.Write(prefix)
	mac.Write(data)
	return mac.Sum(nil)
}

func readKeePass3Payload(header *keePassHeader, ciphertext, encryptionKey []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, errDamagedKeePass
	}
	plaintext, err := decryptKeePassPayload(header, ciphertext, encryptionKey)
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)
	if len(plaintext) < 32 || subtle.ConstantTimeCompare(plaintext[:32], header.streamStartBytes) != 1 {
		return nil, errWrongKeePassKey
	}
	// The hashed block stream: a block index, the SHA-256 of the data, its size and the data, until a block of size 0.
	payload := []byte{}
	position := 32
	for blockIndex := uint32(0); ; blockIndex++ {
		if position+40 > len(plaintext) {
			return nil, errDamagedKeePass
		}
		hash := plaintext[position+4 : position+36]
		size := int(int32(binary.LittleEndian.Uint32(plaintext[position+36:])))
		position += 40
		if binary.LittleEndian.Uint32(plaintext[position-40:]) != blockIndex || size < 0 || size > len(plaintext)-position {
			return nil, errDamagedKeePass
		}
		if size == 0 {
			return payload, nil
		}
		data := plaintext[position : position+size]
		position += size
		if actual := sha256.Sum256(data); !bytes.Equal(actual[:], hash) {
			return nil, errDamagedKeePass
		}
		payload = append(payload, data...)
	}
}

// decryptKeePassPayload decrypts with AES-256-CBC (PKCS #7 padding) or ChaCha20. A KDBX 3.1 file with the wrong key
// usually fails here, at the padding.
func decryptKeePassPayload(header *keePassHeader, ciphertext, encryptionKey []byte) ([]byte, error) {
	plaintext := make([]byte, len(ciphertext))
	if bytes.Equal(header.cipherID, keePassCipherChaCha) {
		stream, err := chacha20.NewUnauthenticatedCipher(encryptionKey, header.encryptionIV)
		if err != nil {
			return nil, errDamagedKeePass
		}
		stream.XORKeyStream(plaintext, ciphertext)
		return plaintext, nil
	}
	if len(ciphertext)%aes.BlockSize != 0 {
		return nil, errDamagedKeePass
	}
	block, err := aes.NewCipher(encryptionKey)
	if err != nil {
		return nil, errDamagedKeePass
	}
	cipher.NewCBCDecrypter(block, header.encryptionIV).CryptBlocks(plaintext, ciphertext)
	unpadded, err := removePKCS7Padding(plaintext)
	if err != nil {
		clear(plaintext)
		if header.major == 3 {
			return nil, errWrongKeePassKey
		}
		return nil, errDamagedKeePass
	}
	return unpadded, nil
}

func gunzipKeePass(payload []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return nil, errDamagedKeePass
	}
	defer reader.Close()
	decompressed, err := io.ReadAll(io.LimitReader(reader, keePassMaxDocumentSize+1))
	if err != nil {
		clear(decompressed)
		return nil, errDamagedKeePass
	}
	if len(decompressed) > keePassMaxDocumentSize {
		clear(decompressed)
		return nil, errors.New("this KeePass database holds more than 256 MB; remove large attachments and try again")
	}
	return decompressed, nil
}

// readKeePassInnerHeader reads KDBX 4's inner header (the protected-value stream and the attachments' data) and returns
// the XML after it.
func readKeePassInnerHeader(payload []byte) (uint32, []byte, []byte, error) {
	var streamID uint32
	var streamKey []byte
	position := 0
	for {
		if position+5 > len(payload) {
			return 0, nil, nil, errDamagedKeePass
		}
		fieldID := payload[position]
		size := int(int32(binary.LittleEndian.Uint32(payload[position+1:])))
		position += 5
		if size < 0 || size > len(payload)-position {
			return 0, nil, nil, errDamagedKeePass
		}
		data := payload[position : position+size]
		position += size
		switch fieldID {
		case keePassInnerHeaderEnd:
			return streamID, streamKey, payload[position:], nil
		case keePassInnerHeaderStreamID:
			if len(data) != 4 {
				return 0, nil, nil, errDamagedKeePass
			}
			streamID = binary.LittleEndian.Uint32(data)
		case keePassInnerHeaderStreamKey:
			streamKey = bytes.Clone(data)
		case keePassInnerHeaderBinary:
			// Attachments are not imported.
		}
	}
}

func createKeePassStream(streamID uint32, key []byte) (cipher.Stream, error) {
	switch streamID {
	case keePassStreamNone:
		return nil, nil
	case keePassStreamChaCha:
		hash := sha512.Sum512(key)
		defer clear(hash[:])
		stream, err := chacha20.NewUnauthenticatedCipher(hash[:32], hash[32:44])
		if err != nil {
			return nil, errDamagedKeePass
		}
		return stream, nil
	case keePassStreamSalsa20:
		hash := sha256.Sum256(key)
		stream := &salsa20Stream{key: hash}
		copy(stream.counter[:8], keePassSalsa20Nonce)
		clear(hash[:])
		return stream, nil
	}
	return nil, errors.New("this KeePass database protects its values with a stream cipher Hisar does not read; save it again in KeePassXC")
}

// salsa20Stream is Salsa20 with a 64-bit nonce as a cipher.Stream, which golang.org/x/crypto/salsa20 does not offer.
type salsa20Stream struct {
	key       [32]byte
	counter   [16]byte
	keyStream [64]byte
	used      int
}

func (stream *salsa20Stream) XORKeyStream(dst, src []byte) {
	for index := range src {
		if stream.used == 0 || stream.used == len(stream.keyStream) {
			var zero [64]byte
			salsa.XORKeyStream(stream.keyStream[:], zero[:], &stream.counter, &stream.key)
			for position := 8; position < 16; position++ {
				stream.counter[position]++
				if stream.counter[position] != 0 {
					break
				}
			}
			stream.used = 0
		}
		dst[index] = src[index] ^ stream.keyStream[stream.used]
		stream.used++
	}
}
