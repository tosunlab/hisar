package securitykey

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"sync"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// softwareKey is a FIDO2 authenticator in memory behind CTAPHID reports, for tests: PIN protocols one and two,
// non-discoverable credentials with hmac-secret, user presence that a test can withhold, and cancel.
type softwareKey struct {
	mutex        sync.Mutex
	protocols    []int
	pin          string
	pinRetries   int
	isCTAP21     bool
	noHMACSecret bool
	isTouchHeld  bool
	keyAgreement *ecdh.PrivateKey
	token        []byte
	credentials  map[string][2][]byte
	signers      map[string]*ecdsa.PrivateKey
	edSigners    map[string]ed25519.PrivateKey
	noEdDSA      bool
	// lastMakeCredential is the last creation's user, options and extensions, as the key read them.
	lastMakeCredential makeCredentialParameters
	relyingParty       map[string]string
	answers            [][]byte
	incoming           []byte
	incomingCID        uint32
	incomingCmd        byte
	expected           int
	cancelled          bool
	waiting            []byte
	waitingCID         uint32
	keepalives         int
	commands           []byte
	lastUVFlags        byte
	closed             bool
	nextChannelID      uint32
}

func newSoftwareKey(pin string, protocols ...int) *softwareKey {
	key := &softwareKey{pin: pin, pinRetries: 8, protocols: protocols, credentials: map[string][2][]byte{}, signers: map[string]*ecdsa.PrivateKey{}, edSigners: map[string]ed25519.PrivateKey{}, relyingParty: map[string]string{}, nextChannelID: 0x01020304}
	if len(protocols) == 0 {
		key.protocols = []int{2, 1}
	}
	key.isCTAP21 = key.protocols[0] == 2
	key.keyAgreement, _ = ecdh.P256().GenerateKey(rand.Reader)
	return key
}

func (key *softwareKey) WriteReport(report []byte) error {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	if len(report) != reportSize {
		panic("a report must be 64 bytes")
	}
	cid := binary.BigEndian.Uint32(report)
	if report[4]&0x80 != 0 {
		key.incomingCID, key.incomingCmd = cid, report[4]
		key.expected = int(binary.BigEndian.Uint16(report[5:]))
		key.incoming = append([]byte(nil), report[7:min(reportSize, 7+key.expected)]...)
	} else {
		key.incoming = append(key.incoming, report[5:min(reportSize, 5+key.expected-len(key.incoming))]...)
	}
	if len(key.incoming) < key.expected {
		return nil
	}
	key.handle(key.incomingCID, key.incomingCmd, key.incoming)
	return nil
}

func (key *softwareKey) queue(cid uint32, command byte, payload []byte) {
	report := make([]byte, reportSize)
	binary.BigEndian.PutUint32(report, cid)
	report[4] = command
	binary.BigEndian.PutUint16(report[5:], uint16(len(payload)))
	sent := copy(report[7:], payload)
	key.answers = append(key.answers, report)
	for sequence := byte(0); sent < len(payload); sequence++ {
		report = make([]byte, reportSize)
		binary.BigEndian.PutUint32(report, cid)
		report[4] = sequence
		sent += copy(report[5:], payload[sent:])
		key.answers = append(key.answers, report)
	}
}

func (key *softwareKey) ReadReport(timeout time.Duration) ([]byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		key.mutex.Lock()
		if len(key.answers) > 0 {
			report := key.answers[0]
			key.answers = key.answers[1:]
			key.mutex.Unlock()
			return report, nil
		}
		// A request that waits for a touch says so with keepalives until the test lets go or the platform cancels.
		if key.waiting != nil {
			if key.cancelled {
				key.waiting = nil
				key.queue(key.waitingCID, commandCBOR, []byte{statusKeepaliveCancel})
			} else if !key.isTouchHeld {
				answer := key.waiting
				key.waiting = nil
				key.queue(key.waitingCID, commandCBOR, answer)
			} else {
				key.keepalives++
				key.queue(key.waitingCID, commandKeepalive, []byte{keepaliveUserPresence})
			}
			key.mutex.Unlock()
			continue
		}
		key.mutex.Unlock()
		if time.Now().After(deadline) {
			return nil, errReadTimeout
		}
		time.Sleep(time.Millisecond)
	}
}

func (key *softwareKey) Close() error {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	key.closed = true
	return nil
}

func (key *softwareKey) touch() {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	key.isTouchHeld = false
}

func (key *softwareKey) handle(cid uint32, command byte, payload []byte) {
	switch command {
	case commandInit:
		answer := append(append([]byte(nil), payload[:8]...), 0, 0, 0, 0, 2, 5, 0, 0, 0x04|0x01)
		binary.BigEndian.PutUint32(answer[8:], key.nextChannelID)
		key.queue(cid, commandInit, answer)
	case commandCancel:
		key.cancelled = true
	case commandCBOR:
		key.commands = append(key.commands, payload[0])
		status, answer, needsTouch := key.handleCBOR(payload[0], payload[1:])
		response := append([]byte{status}, answer...)
		if needsTouch && status == 0 {
			key.cancelled = false
			key.waiting, key.waitingCID = response, cid
			return
		}
		key.queue(cid, commandCBOR, response)
	default:
		key.queue(cid, commandError, []byte{0x01})
	}
}

func mustEncode(value any) []byte {
	encoded, err := encoding.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}

func (key *softwareKey) sharedSecret(protocol int, platformKey coseKey) *sharedSecret {
	peer, err := decodePublicKey(platformKey)
	if err != nil {
		return nil
	}
	z, err := key.keyAgreement.ECDH(peer)
	if err != nil {
		return nil
	}
	secret, _ := deriveSharedSecret(protocol, z)
	return secret
}

func (key *softwareKey) isPINAuthValid(protocol int, clientDataHash, pinAuth []byte) bool {
	return key.token != nil && hmac.Equal(authenticate(protocol, key.token, clientDataHash), pinAuth)
}

func (key *softwareKey) handleCBOR(command byte, request []byte) (byte, []byte, bool) {
	switch command {
	case ctapGetInfo:
		extensions := []string{hmacSecretExtension, credProtectExtension}
		if key.noHMACSecret {
			extensions = []string{credProtectExtension}
		}
		versions := []string{"U2F_V2", "FIDO_2_0"}
		options := map[string]bool{"clientPin": key.pin != "", "up": true, "rk": true}
		if key.isCTAP21 {
			versions = append(versions, "FIDO_2_1")
			options["pinUvAuthToken"] = true
		}
		return 0, mustEncode(map[int]any{1: versions, 2: extensions, 3: make([]byte, 16), 4: options, 6: key.protocols}), false
	case ctapClientPIN:
		var parameters struct {
			Protocol     int     `cbor:"1,keyasint"`
			Subcommand   int     `cbor:"2,keyasint"`
			KeyAgreement coseKey `cbor:"3,keyasint"`
			PINHash      []byte  `cbor:"6,keyasint"`
			Permissions  int     `cbor:"9,keyasint"`
		}
		if err := decoding.Unmarshal(request, &parameters); err != nil {
			return statusInvalidParameter, nil, false
		}
		switch parameters.Subcommand {
		case pinGetRetries:
			return 0, mustEncode(map[int]any{3: key.pinRetries}), false
		case pinGetKeyAgreement:
			return 0, mustEncode(map[int]any{1: encodePublicKey(key.keyAgreement.PublicKey())}), false
		case pinGetToken, pinGetTokenWithPINPermissions:
			if parameters.Subcommand == pinGetTokenWithPINPermissions && (!key.isCTAP21 || parameters.Permissions == 0) {
				return statusInvalidParameter, nil, false
			}
			if key.pinRetries == 0 {
				return statusPINBlocked, nil, false
			}
			secret := key.sharedSecret(parameters.Protocol, parameters.KeyAgreement)
			pinHash, err := secret.decrypt(parameters.PINHash)
			expected := sha256.Sum256([]byte(key.pin))
			if err != nil || !bytes.Equal(pinHash, expected[:16]) {
				key.pinRetries--
				return statusPINInvalid, nil, false
			}
			key.token = make([]byte, 32)
			rand.Read(key.token)
			encrypted, _ := secret.encrypt(key.token)
			return 0, mustEncode(map[int]any{2: encrypted}), false
		}
		return statusInvalidParameter, nil, false
	case ctapMakeCredential:
		var parameters makeCredentialParameters
		if err := decoding.Unmarshal(request, &parameters); err != nil {
			return statusInvalidParameter, nil, false
		}
		key.lastMakeCredential = parameters
		isEdDSA := len(parameters.Algorithms) > 0 && parameters.Algorithms[0].Algorithm == coseAlgorithmEdDSA
		if isEdDSA && key.noEdDSA {
			return statusUnsupportedAlgorithm, nil, false
		}
		isUserVerified := false
		if key.pin != "" {
			if parameters.PINAuth == nil {
				return statusPINRequired, nil, false
			}
			if !key.isPINAuthValid(parameters.Protocol, parameters.ClientDataHash, parameters.PINAuth) {
				return statusPINAuthInvalid, nil, false
			}
			isUserVerified = true
		}
		for _, excluded := range parameters.Exclude {
			if _, found := key.credentials[string(excluded.ID)]; found {
				return statusCredentialExcluded, nil, true
			}
		}
		credentialID := make([]byte, 48)
		rand.Read(credentialID)
		key.credentials[string(credentialID)] = [2][]byte{randomBytes(32), randomBytes(32)}
		key.relyingParty[string(credentialID)] = parameters.RelyingParty["id"]
		relyingPartyHash := sha256.Sum256([]byte(parameters.RelyingParty["id"]))
		flags := byte(0x01 | authenticatorFlagAttestedData)
		if isUserVerified {
			flags |= 0x04
		}
		authenticatorData := append(relyingPartyHash[:], flags, 0, 0, 0, 1)
		authenticatorData = append(authenticatorData, make([]byte, 16)...)
		authenticatorData = binary.BigEndian.AppendUint16(authenticatorData, uint16(len(credentialID)))
		authenticatorData = append(authenticatorData, credentialID...)
		if isEdDSA {
			publicKey, privateKey, _ := ed25519.GenerateKey(rand.Reader)
			key.edSigners[string(credentialID)] = privateKey
			authenticatorData = append(authenticatorData, mustEncode(map[int]any{1: coseKeyTypeOKP, 3: coseAlgorithmEdDSA, -1: coseCurveEd25519, -2: []byte(publicKey)})...)
		} else {
			signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			key.signers[string(credentialID)] = signer
			point, _ := signer.PublicKey.Bytes()
			authenticatorData = append(authenticatorData, mustEncode(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})...)
		}
		if parameters.Extensions[hmacSecretExtension] == true && !key.noHMACSecret {
			authenticatorData[32] |= authenticatorFlagExtensionData
			authenticatorData = append(authenticatorData, mustEncode(map[string]bool{hmacSecretExtension: true})...)
		}
		return 0, mustEncode(map[int]any{1: "none", 2: authenticatorData, 3: map[string]any{}}), true
	case ctapGetAssertion:
		var parameters struct {
			RelyingPartyID string                             `cbor:"1,keyasint"`
			ClientDataHash []byte                             `cbor:"2,keyasint"`
			Allow          []credentialDescriptor             `cbor:"3,keyasint"`
			Extensions     map[string]map[int]cbor.RawMessage `cbor:"4,keyasint"`
			Options        map[string]bool                    `cbor:"5,keyasint"`
			PINAuth        []byte                             `cbor:"6,keyasint"`
			Protocol       int                                `cbor:"7,keyasint"`
		}
		if err := decoding.Unmarshal(request, &parameters); err != nil {
			return statusInvalidParameter, nil, false
		}
		var credentialID []byte
		var secrets [2][]byte
		for _, allowed := range parameters.Allow {
			if found, isFound := key.credentials[string(allowed.ID)]; isFound && key.relyingParty[string(allowed.ID)] == parameters.RelyingPartyID {
				credentialID, secrets = allowed.ID, found
			}
		}
		if credentialID == nil {
			return statusNoCredentials, nil, false
		}
		relyingPartyHash := sha256.Sum256([]byte(parameters.RelyingPartyID))
		if up, isSet := parameters.Options["up"]; isSet && !up {
			return 0, mustEncode(map[int]any{1: credentialDescriptor{Type: "public-key", ID: credentialID}, 2: append(relyingPartyHash[:], 0, 0, 0, 0, 2), 3: []byte{1}}), false
		}
		isUserVerified := false
		if parameters.PINAuth != nil {
			if !key.isPINAuthValid(parameters.Protocol, parameters.ClientDataHash, parameters.PINAuth) {
				return statusPINAuthInvalid, nil, false
			}
			isUserVerified = true
		}
		flags := byte(0x01)
		if isUserVerified {
			flags |= 0x04
		}
		key.lastUVFlags = flags
		authenticatorData := append(relyingPartyHash[:], flags, 0, 0, 0, 2)
		if hmacSecret, isAsked := parameters.Extensions[hmacSecretExtension]; isAsked && !key.noHMACSecret {
			var platformKey coseKey
			var saltEncrypted, saltAuth []byte
			protocol := 1
			decoding.Unmarshal(hmacSecret[1], &platformKey)
			decoding.Unmarshal(hmacSecret[2], &saltEncrypted)
			decoding.Unmarshal(hmacSecret[3], &saltAuth)
			if raw, isSet := hmacSecret[4]; isSet {
				decoding.Unmarshal(raw, &protocol)
			}
			secret := key.sharedSecret(protocol, platformKey)
			if secret == nil || !hmac.Equal(authenticate(protocol, secret.hmacKey, saltEncrypted), saltAuth) {
				return statusPINAuthInvalid, nil, false
			}
			salt, err := secret.decrypt(saltEncrypted)
			if err != nil || len(salt) != 32 {
				return statusInvalidParameter, nil, false
			}
			secretForUV := secrets[0]
			if isUserVerified {
				secretForUV = secrets[1]
			}
			mac := hmac.New(sha256.New, secretForUV)
			mac.Write(salt)
			output, _ := secret.encrypt(mac.Sum(nil))
			authenticatorData[32] |= authenticatorFlagExtensionData
			authenticatorData = append(authenticatorData, mustEncode(map[string][]byte{hmacSecretExtension: output})...)
		}
		var signature []byte
		if edSigner, isEdDSA := key.edSigners[string(credentialID)]; isEdDSA {
			signature = ed25519.Sign(edSigner, append(bytes.Clone(authenticatorData), parameters.ClientDataHash...))
		} else {
			signed := sha256.Sum256(append(bytes.Clone(authenticatorData), parameters.ClientDataHash...))
			signature, _ = ecdsa.SignASN1(rand.Reader, key.signers[string(credentialID)], signed[:])
		}
		return 0, mustEncode(map[int]any{1: credentialDescriptor{Type: "public-key", ID: credentialID}, 2: authenticatorData, 3: signature}), true
	}
	return statusInvalidCommand, nil, false
}

// makeCredentialParameters is what the software key reads of a makeCredential request.
type makeCredentialParameters struct {
	ClientDataHash []byte                 `cbor:"1,keyasint"`
	RelyingParty   map[string]string      `cbor:"2,keyasint"`
	User           map[string]any         `cbor:"3,keyasint"`
	Algorithms     []credentialAlgorithm  `cbor:"4,keyasint"`
	Exclude        []credentialDescriptor `cbor:"5,keyasint"`
	Extensions     map[string]any         `cbor:"6,keyasint"`
	Options        map[string]bool        `cbor:"7,keyasint"`
	PINAuth        []byte                 `cbor:"8,keyasint"`
	Protocol       int                    `cbor:"9,keyasint"`
}

type credentialAlgorithm struct {
	Algorithm int    `cbor:"alg"`
	Type      string `cbor:"type"`
}

func randomBytes(count int) []byte {
	encoded := make([]byte, count)
	rand.Read(encoded)
	return encoded
}

// expectedPRF is what the software key's credential answers for the PRF input salt.
func (key *softwareKey) expectedPRF(credentialID, prfSalt []byte, isUserVerified bool) []byte {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	secrets := key.credentials[string(credentialID)]
	secret := secrets[0]
	if isUserVerified {
		secret = secrets[1]
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(transformSalt(prfSalt))
	return mac.Sum(nil)
}

// publicKey is the ES256 public key of one of the software key's credentials, as an uncompressed point.
func (key *softwareKey) publicKey(credentialID []byte) []byte {
	key.mutex.Lock()
	defer key.mutex.Unlock()
	point, _ := key.signers[string(credentialID)].PublicKey.Bytes()
	return point
}
