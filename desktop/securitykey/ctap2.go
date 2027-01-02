package securitykey

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// CTAP2 commands (CTAP 2.1 §6) that security key unlock needs.
const (
	ctapMakeCredential = 0x01
	ctapGetAssertion   = 0x02
	ctapGetInfo        = 0x04
	ctapClientPIN      = 0x06

	pinGetRetries                  = 0x01
	pinGetKeyAgreement             = 0x02
	pinGetToken                    = 0x05
	pinGetTokenWithPINPermissions  = 0x09
	permissionMakeCredential       = 0x01
	permissionGetAssertion         = 0x02
	coseAlgorithmES256             = -7
	hmacSecretExtension            = "hmac-secret"
	authenticatorFlagAttestedData  = 0x40
	authenticatorFlagExtensionData = 0x80

	quickCommandLimit = 5 * time.Second
	touchCommandLimit = 35 * time.Second
)

var (
	encoding, _ = cbor.CTAP2EncOptions().EncMode()
	decoding, _ = cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, MaxArrayElements: 1024, MaxMapPairs: 1024}.DecMode()
)

type info struct {
	Versions     []string        `cbor:"1,keyasint"`
	Extensions   []string        `cbor:"2,keyasint"`
	Options      map[string]bool `cbor:"4,keyasint"`
	PINProtocols []int           `cbor:"6,keyasint"`
}

func (info info) hasExtension(name string) bool { return slices.Contains(info.Extensions, name) }

// isPINSet: the key has a PIN, so Hisar asks for it (user verification) whenever it adds the key.
func (info info) isPINSet() bool { return info.Options["clientPin"] }

func (info info) getPINProtocol() int {
	if slices.Contains(info.PINProtocols, 2) {
		return 2
	}
	return 1
}

// authenticator is one connected CTAP2 key.
type authenticator struct {
	channel *channel
	info    info
}

func openAuthenticator(device device) (*authenticator, error) {
	channel, err := openChannel(device)
	if err != nil {
		return nil, err
	}
	key := &authenticator{channel: channel}
	answer, err := channel.transact(context.Background(), ctapGetInfo, nil, quickCommandLimit)
	if err != nil {
		return nil, err
	}
	if err := decoding.Unmarshal(answer, &key.info); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(key.info.Versions, func(version string) bool {
		return version == "FIDO_2_0" || version == "FIDO_2_1" || version == "FIDO_2_1_PRE"
	}) {
		return nil, errNotCTAP2
	}
	return key, nil
}

var errNotCTAP2 = errors.New("securitykey: not a FIDO2 key")

func (key *authenticator) call(ctx context.Context, command byte, request any, answer any, limit time.Duration) error {
	var encoded []byte
	if request != nil {
		var err error
		if encoded, err = encoding.Marshal(request); err != nil {
			return err
		}
	}
	response, err := key.channel.transact(ctx, command, encoded, limit)
	if err != nil {
		return err
	}
	if answer == nil {
		return nil
	}
	return decoding.Unmarshal(response, answer)
}

func (key *authenticator) getSharedSecret(ctx context.Context) (*sharedSecret, error) {
	protocol := key.info.getPINProtocol()
	var answer struct {
		KeyAgreement coseKey `cbor:"1,keyasint"`
	}
	if err := key.call(ctx, ctapClientPIN, map[int]any{1: protocol, 2: pinGetKeyAgreement}, &answer, quickCommandLimit); err != nil {
		return nil, err
	}
	return newSharedSecret(protocol, answer.KeyAgreement)
}

func (key *authenticator) getPINRetries(ctx context.Context) (int, error) {
	var answer struct {
		Retries int `cbor:"3,keyasint"`
	}
	err := key.call(ctx, ctapClientPIN, map[int]any{1: key.info.getPINProtocol(), 2: pinGetRetries}, &answer, quickCommandLimit)
	return answer.Retries, err
}

// getPINToken trades the PIN for a PIN/UV auth token, with the permissions for relyingPartyID on a CTAP 2.1 key.
func (key *authenticator) getPINToken(ctx context.Context, pin string, permissions int, relyingPartyID string) ([]byte, int, error) {
	secret, err := key.getSharedSecret(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer secret.wipe()
	pinHash := sha256.Sum256([]byte(pin))
	defer clear(pinHash[:])
	pinHashEncrypted, err := secret.encrypt(pinHash[:16])
	if err != nil {
		return nil, 0, err
	}
	request := map[int]any{1: secret.protocol, 2: pinGetToken, 3: secret.platformKey, 6: pinHashEncrypted}
	if key.info.Options["pinUvAuthToken"] {
		request[2] = pinGetTokenWithPINPermissions
		request[9] = permissions
		request[10] = relyingPartyID
	}
	var answer struct {
		Token []byte `cbor:"2,keyasint"`
	}
	if err := key.call(ctx, ctapClientPIN, request, &answer, quickCommandLimit); err != nil {
		return nil, 0, err
	}
	token, err := secret.decrypt(answer.Token)
	if err != nil {
		return nil, 0, err
	}
	return token, secret.protocol, nil
}

type credentialDescriptor struct {
	Type string `cbor:"type"`
	ID   []byte `cbor:"id"`
}

// makeCredential creates a non-discoverable ES256 credential with hmac-secret and returns its ID and authenticator
// data. token is nil for a key without a PIN.
func (key *authenticator) makeCredential(ctx context.Context, relyingPartyID string, userID []byte, userName string, excluded [][]byte, token []byte, protocol int) ([]byte, []byte, error) {
	clientDataHash := sha256.Sum256(userID)
	exclude := []credentialDescriptor{}
	for _, id := range excluded {
		exclude = append(exclude, credentialDescriptor{Type: "public-key", ID: id})
	}
	request := map[int]any{
		1: clientDataHash[:],
		2: map[string]string{"id": relyingPartyID, "name": "Hisar"},
		3: map[string]any{"id": userID, "name": userName, "displayName": userName},
		4: []map[string]any{{"alg": coseAlgorithmES256, "type": "public-key"}},
		6: map[string]bool{hmacSecretExtension: true},
	}
	if len(exclude) > 0 {
		request[5] = exclude
	}
	if token != nil {
		request[8] = authenticate(protocol, token, clientDataHash[:])
		request[9] = protocol
	}
	var answer struct {
		AuthenticatorData []byte `cbor:"2,keyasint"`
	}
	if err := key.call(ctx, ctapMakeCredential, request, &answer, touchCommandLimit); err != nil {
		return nil, nil, err
	}
	credentialID, err := readCredentialID(answer.AuthenticatorData)
	if err != nil {
		return nil, nil, err
	}
	return credentialID, answer.AuthenticatorData, nil
}

// readCredentialID reads the credential ID from authenticator data with attested credential data.
func readCredentialID(authenticatorData []byte) ([]byte, error) {
	const header = 32 + 1 + 4 + 16
	if len(authenticatorData) < header+2 || authenticatorData[32]&authenticatorFlagAttestedData == 0 {
		return nil, errors.New("securitykey: the key sent no credential")
	}
	length := int(binary.BigEndian.Uint16(authenticatorData[header:]))
	if length == 0 || len(authenticatorData) < header+2+length {
		return nil, errors.New("securitykey: the key sent a malformed credential")
	}
	return slices.Clone(authenticatorData[header+2 : header+2+length]), nil
}

// hasCredential asks without a touch (up=false) whether this key holds the credential for relyingPartyID.
func (key *authenticator) hasCredential(ctx context.Context, relyingPartyID string, credentialID []byte) (bool, error) {
	clientDataHash := sha256.Sum256(credentialID)
	request := map[int]any{
		1: relyingPartyID,
		2: clientDataHash[:],
		3: []credentialDescriptor{{Type: "public-key", ID: credentialID}},
		5: map[string]bool{"up": false},
	}
	err := key.call(ctx, ctapGetAssertion, request, nil, quickCommandLimit)
	if hasStatus(err, statusNoCredentials) {
		return false, nil
	}
	return err == nil, err
}

// assertionAnswer is what getAssertion returns: the authenticator data, the signature over it and the client data hash,
// and the decrypted hmac-secret output when one was asked for.
type assertionAnswer struct {
	authenticatorData []byte
	signature         []byte
	prfOutput         []byte
}

// getAssertion asks for an assertion with credentialID. It evaluates hmac-secret on salt, the PRF input already
// transformed for hmac-secret, when salt is set; the key signs SHA-256 of clientDataJSON when that is set (an approval),
// else of the salt. token is nil unless the credential needs the PIN.
func (key *authenticator) getAssertion(ctx context.Context, relyingPartyID string, credentialID, salt, clientDataJSON, token []byte, protocol int) (assertionAnswer, error) {
	clientDataHash := sha256.Sum256(salt)
	if clientDataJSON != nil {
		clientDataHash = sha256.Sum256(clientDataJSON)
	}
	request := map[int]any{
		1: relyingPartyID,
		2: clientDataHash[:],
		3: []credentialDescriptor{{Type: "public-key", ID: credentialID}},
	}
	var secret *sharedSecret
	if salt != nil {
		var err error
		if secret, err = key.getSharedSecret(ctx); err != nil {
			return assertionAnswer{}, err
		}
		defer secret.wipe()
		saltEncrypted, err := secret.encrypt(salt)
		if err != nil {
			return assertionAnswer{}, err
		}
		hmacSecret := map[int]any{1: secret.platformKey, 2: saltEncrypted, 3: authenticate(secret.protocol, secret.hmacKey, saltEncrypted)}
		if secret.protocol != 1 {
			hmacSecret[4] = secret.protocol
		}
		request[4] = map[string]any{hmacSecretExtension: hmacSecret}
	}
	if token != nil {
		request[6] = authenticate(protocol, token, clientDataHash[:])
		request[7] = protocol
	}
	var answer struct {
		AuthenticatorData []byte `cbor:"2,keyasint"`
		Signature         []byte `cbor:"3,keyasint"`
	}
	if err := key.call(ctx, ctapGetAssertion, request, &answer, touchCommandLimit); err != nil {
		return assertionAnswer{}, err
	}
	result := assertionAnswer{authenticatorData: answer.AuthenticatorData, signature: answer.Signature}
	if secret == nil {
		return result, nil
	}
	encryptedOutput, err := readHMACSecretOutput(answer.AuthenticatorData)
	if err != nil {
		return assertionAnswer{}, err
	}
	output, err := secret.decrypt(encryptedOutput)
	if err != nil || len(output) != 32 {
		return assertionAnswer{}, errors.New("securitykey: the key sent a malformed hmac-secret output")
	}
	result.prfOutput = output
	return result, nil
}

// readHMACSecretOutput reads the encrypted hmac-secret output from an assertion's authenticator data, which has no
// attested credential data.
func readHMACSecretOutput(authenticatorData []byte) ([]byte, error) {
	if len(authenticatorData) < 37 || authenticatorData[32]&authenticatorFlagExtensionData == 0 {
		return nil, errNoHMACSecretOutput
	}
	var extensions map[string]cbor.RawMessage
	if err := decoding.Unmarshal(authenticatorData[37:], &extensions); err != nil {
		return nil, errNoHMACSecretOutput
	}
	var output []byte
	if err := decoding.Unmarshal(extensions[hmacSecretExtension], &output); err != nil || len(output) == 0 {
		return nil, errNoHMACSecretOutput
	}
	return output, nil
}

var errNoHMACSecretOutput = errors.New("securitykey: the key did not evaluate hmac-secret")
