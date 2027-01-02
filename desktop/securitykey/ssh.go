package securitykey

import (
	"context"
	"crypto/rand"
	"errors"
	"runtime"
	"slices"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// Security key SSH keys (docs/docs/security/ssh-agent.md#security-key-ssh-keys), as OpenSSH's sk-usbhid middleware makes and uses them: the relying party ID is
// the key's application ("ssh:"), creation signs a random challenge, and a signature is an assertion whose client data
// hash is SHA-256 of the data ssh signs (PROTOCOL.u2f).
const (
	coseAlgorithmEdDSA          = -8
	coseKeyTypeOKP              = 1
	coseCurveEd25519            = 6
	credProtectExtension        = "credProtect"
	credProtectOptionalWithList = 2
	statusUnsupportedAlgorithm  = 0x26
	sshUserIDSize               = 32
)

// CreateSSHKey makes a security key SSH key on the one connected key, as ssh-keygen -t ed25519-sk (or ecdsa-sk) would:
// a resident key keeps the user name, and a resident or verify-required key is protected with credProtect so no one
// without the key handle (or the PIN) lists it. The key waits for a touch, and asks for its PIN through
// app.ErrSecurityKeyPINRequired when it has one.
func (keys *Keys) CreateSSHKey(ctx context.Context, request app.SSHSecurityKeyRequest) (*sshkey.SecurityKey, error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	// The Mac schedules a key on the run loop of the thread that opened it, and reads it there.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	authenticators, closeAll, err := keys.openAuthenticators()
	if err != nil {
		return nil, err
	}
	defer closeAll()
	if len(authenticators) > 1 {
		return nil, errors.New("more than one security key is connected; connect only the one to make the SSH key on")
	}
	key := authenticators[0]
	var token []byte
	var protocol int
	switch {
	case request.IsUserVerificationRequired && !key.info.isPINSet():
		return nil, app.ErrSecurityKeyPINNotSet
	case request.PIN != "":
		if token, protocol, err = key.usePIN(ctx, request.PIN, permissionMakeCredential, request.Application); err != nil {
			return nil, err
		}
		defer clear(token)
	case request.IsUserVerificationRequired:
		return nil, app.ErrSecurityKeyPINRequired
	}
	algorithm := coseAlgorithmES256
	if request.KeyType == ssh.KeyAlgoSKED25519 {
		algorithm = coseAlgorithmEdDSA
	}
	userID := make([]byte, sshUserIDSize)
	copy(userID, request.UserName)
	challenge := make([]byte, 32)
	rand.Read(challenge)
	makeRequest := map[int]any{
		1: challenge,
		2: map[string]string{"id": request.Application},
		3: map[string]any{"id": userID, "name": request.UserName},
		4: []map[string]any{{"alg": algorithm, "type": "public-key"}},
	}
	if (request.IsResident || request.IsUserVerificationRequired) && key.info.hasExtension(credProtectExtension) {
		makeRequest[6] = map[string]int{credProtectExtension: credProtectOptionalWithList}
	}
	if request.IsResident {
		makeRequest[7] = map[string]bool{"rk": true}
	}
	if token != nil {
		makeRequest[8] = authenticate(protocol, token, challenge)
		makeRequest[9] = protocol
	}
	var answer struct {
		AuthenticatorData []byte `cbor:"2,keyasint"`
	}
	if err := key.call(ctx, ctapMakeCredential, makeRequest, &answer, touchCommandLimit); err != nil {
		if hasStatus(err, statusUnsupportedAlgorithm) {
			return nil, app.ErrSecurityKeyAlgorithmUnsupported
		}
		return nil, convertStatus(err)
	}
	credentialID, publicPoint, err := readSSHCredential(answer.AuthenticatorData, request.KeyType)
	if err != nil {
		return nil, err
	}
	flags := byte(sshkey.SecurityKeyFlagUserPresenceRequired)
	if request.IsUserVerificationRequired {
		flags |= sshkey.SecurityKeyFlagUserVerificationRequired
	}
	if request.IsResident {
		flags |= sshkey.SecurityKeyFlagResident
	}
	return sshkey.NewSecurityKey(request.KeyType, publicPoint, request.Application, flags, credentialID)
}

// readSSHCredential reads the credential ID and public key of a creation's authenticator data: an Ed25519 key for
// sk-ssh-ed25519, an uncompressed P-256 point for sk-ecdsa.
func readSSHCredential(authenticatorData []byte, keyType string) ([]byte, []byte, error) {
	credentialID, err := readCredentialID(authenticatorData)
	if err != nil {
		return nil, nil, err
	}
	const header = 32 + 1 + 4 + 16 + 2
	var publicKey coseKey
	if _, err := decoding.UnmarshalFirst(authenticatorData[header+len(credentialID):], &publicKey); err != nil {
		return nil, nil, errors.New("securitykey: the key sent a malformed public key")
	}
	switch {
	case keyType == ssh.KeyAlgoSKED25519 && publicKey.KeyType == coseKeyTypeOKP && publicKey.Algorithm == coseAlgorithmEdDSA && publicKey.Curve == coseCurveEd25519 && len(publicKey.X) == 32:
		return credentialID, slices.Clone(publicKey.X), nil
	case keyType == ssh.KeyAlgoSKECDSA256 && publicKey.KeyType == coseKeyTypeEC2 && publicKey.Algorithm == coseAlgorithmES256 && publicKey.Curve == coseCurveP256 && len(publicKey.X) == 32 && len(publicKey.Y) == 32:
		return credentialID, append(append([]byte{4}, publicKey.X...), publicKey.Y...), nil
	}
	return nil, nil, errors.New("securitykey: the key made another kind of key than the one asked for")
}

// SignSSH signs data with a security key SSH key on whichever connected key holds it: an assertion for its application
// with its key handle and SHA-256(data) as the client data hash, with the PIN for a verify-required key. onTouchNeeded
// runs when the key waits for the touch. Errors are app.ErrSecurityKeyNotConnected, app.ErrSecurityKeySSHKeyNotFound,
// app.ErrSecurityKeyPINRequired and the others the UI can act on.
func (keys *Keys) SignSSH(ctx context.Context, securityKey *sshkey.SecurityKey, data []byte, pin string, onTouchNeeded func()) (*ssh.Signature, error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	authenticators, closeAll, err := keys.openAuthenticatorsNotifying(onTouchNeeded)
	if err != nil {
		return nil, err
	}
	defer closeAll()
	for _, key := range authenticators {
		// Find, without a touch, the key that holds the key handle.
		isHeld, err := key.hasCredential(ctx, securityKey.Application, securityKey.KeyHandle)
		if err != nil || !isHeld {
			continue
		}
		var token []byte
		var protocol int
		if securityKey.IsUserVerificationRequired() {
			if token, protocol, err = key.usePIN(ctx, pin, permissionGetAssertion, securityKey.Application); err != nil {
				return nil, err
			}
			defer clear(token)
		}
		// getAssertion signs SHA-256 of its client data: here the data itself, as PROTOCOL.u2f has it.
		answer, err := key.getAssertion(ctx, securityKey.Application, securityKey.KeyHandle, nil, data, token, protocol)
		if err != nil {
			return nil, convertStatus(err)
		}
		return sshkey.BuildSecurityKeySignature(securityKey, answer.authenticatorData, answer.signature)
	}
	return nil, app.ErrSecurityKeySSHKeyNotFound
}
