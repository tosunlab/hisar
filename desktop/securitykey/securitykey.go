// Package securitykey is security key unlock's FIDO2 client on the desktop: CTAP2 over CTAPHID on USB HID (IOKit on
// the Mac, hidraw on Linux), with the hmac-secret extension and the PIN protocols, for app.SecurityKeyAuthenticator.
package securitykey

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/passkey"
)

// RelyingPartyID is what the desktop's credentials belong to. Like OpenSSH's "ssh:", it is no web origin, so no website
// can ask a key for these credentials; only a native program can, as it can for any FIDO2 credential.
const RelyingPartyID = "hisar:unlock"

// Keys talks to the security keys connected over USB.
type Keys struct {
	openDevices func() ([]device, error)
	// onTouchNeeded runs when a key waits for a touch; the UI then says "Touch your security key".
	onTouchNeeded func()
	// mutex keeps one ceremony at a time: a key serves one channel's request at a time anyway.
	mutex sync.Mutex
}

// New returns the platform's security key client; onTouchNeeded may be nil.
func New(onTouchNeeded func()) *Keys {
	return &Keys{openDevices: openPlatformDevices, onTouchNeeded: onTouchNeeded}
}

func (keys *Keys) IsAvailable() bool { return isPlatformSupported }

func (keys *Keys) GetRelyingPartyID() string { return RelyingPartyID }

// openAuthenticators opens every connected FIDO2 key; close closes them.
func (keys *Keys) openAuthenticators() ([]*authenticator, func(), error) {
	return keys.openAuthenticatorsNotifying(keys.onTouchNeeded)
}

// openAuthenticatorsNotifying runs onTouchNeeded when a key waits for a touch.
func (keys *Keys) openAuthenticatorsNotifying(onTouchNeeded func()) ([]*authenticator, func(), error) {
	devices, err := keys.openDevices()
	if err != nil {
		return nil, nil, err
	}
	var authenticators []*authenticator
	closeAll := func() {
		for _, device := range devices {
			device.Close()
		}
	}
	for _, device := range devices {
		key, err := openAuthenticator(device)
		if err != nil {
			continue
		}
		key.channel.onUserPresenceNeeded = onTouchNeeded
		authenticators = append(authenticators, key)
	}
	if len(authenticators) == 0 {
		closeAll()
		return nil, nil, app.ErrSecurityKeyNotConnected
	}
	return authenticators, closeAll, nil
}

func (keys *Keys) CreateCredential(ctx context.Context, request app.SecurityKeyCreationRequest) (app.SecurityKeyCredential, error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	// The Mac schedules a key on the run loop of the thread that opened it, and reads it there.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	authenticators, closeAll, err := keys.openAuthenticators()
	if err != nil {
		return app.SecurityKeyCredential{}, err
	}
	defer closeAll()
	if len(authenticators) > 1 {
		return app.SecurityKeyCredential{}, errors.New("more than one security key is connected; connect only the one you want to add")
	}
	key := authenticators[0]
	if !key.info.hasExtension(hmacSecretExtension) {
		return app.SecurityKeyCredential{}, app.ErrSecurityKeyUnsupported
	}
	var token []byte
	var protocol int
	if key.info.isPINSet() {
		if token, protocol, err = key.usePIN(ctx, request.PIN, permissionMakeCredential, request.RelyingPartyID); err != nil {
			return app.SecurityKeyCredential{}, err
		}
		defer clear(token)
	}
	credentialID, authenticatorData, err := key.makeCredential(ctx, request.RelyingPartyID, request.UserID, request.UserName, request.ExcludeCredentialIDs, token, protocol)
	if err != nil {
		return app.SecurityKeyCredential{}, convertStatus(err)
	}
	return app.SecurityKeyCredential{CredentialID: credentialID, AuthenticatorData: authenticatorData}, nil
}

func (keys *Keys) GetAssertion(ctx context.Context, request app.SecurityKeyAssertionRequest) (app.SecurityKeyAssertion, error) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	// The Mac schedules a key on the run loop of the thread that opened it, and reads it there.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	authenticators, closeAll, err := keys.openAuthenticators()
	if err != nil {
		return app.SecurityKeyAssertion{}, err
	}
	defer closeAll()
	// Find, without a touch, which connected key holds which added credential.
	for _, key := range authenticators {
		for _, credential := range request.Credentials {
			isHeld, err := key.hasCredential(ctx, request.RelyingPartyID, credential.CredentialID)
			if err != nil || !isHeld {
				continue
			}
			if len(credential.PRFSalt) > 0 && !key.info.hasExtension(hmacSecretExtension) {
				return app.SecurityKeyAssertion{}, app.ErrSecurityKeyUnsupported
			}
			var token []byte
			var protocol int
			if credential.IsUserVerificationRequired {
				if !key.info.isPINSet() {
					return app.SecurityKeyAssertion{}, errors.New("this security key has no PIN any more; unlock with your master password, then add the key again")
				}
				if token, protocol, err = key.usePIN(ctx, request.PIN, permissionGetAssertion, request.RelyingPartyID); err != nil {
					return app.SecurityKeyAssertion{}, err
				}
				defer clear(token)
			}
			// An approval signs WebAuthn client data around its challenge, as a browser would build it; an unlock signs
			// nothing that is checked.
			var clientDataJSON []byte
			if request.Challenge != nil {
				clientDataJSON = app.BuildApprovalClientDataJSON(request.Challenge, request.RelyingPartyID)
			}
			var salt []byte
			if len(credential.PRFSalt) > 0 {
				salt = passkey.TransformPRFSalt(credential.PRFSalt)
			}
			answer, err := key.getAssertion(ctx, request.RelyingPartyID, credential.CredentialID, salt, clientDataJSON, token, protocol)
			if err != nil {
				return app.SecurityKeyAssertion{}, convertStatus(err)
			}
			return app.SecurityKeyAssertion{
				CredentialID: credential.CredentialID, AuthenticatorData: answer.authenticatorData, PRFOutput: answer.prfOutput,
				ClientDataJSON: clientDataJSON, Signature: answer.signature,
			}, nil
		}
	}
	return app.SecurityKeyAssertion{}, app.ErrSecurityKeyNotEnrolled
}

// usePIN returns a PIN/UV auth token for the key's PIN, or ErrSecurityKeyPINRequired so the UI asks for it.
func (key *authenticator) usePIN(ctx context.Context, pin string, permissions int, relyingPartyID string) ([]byte, int, error) {
	if pin == "" {
		return nil, 0, app.ErrSecurityKeyPINRequired
	}
	token, protocol, err := key.getPINToken(ctx, pin, permissions, relyingPartyID)
	switch {
	case hasStatus(err, statusPINInvalid):
		if retries, retriesErr := key.getPINRetries(ctx); retriesErr == nil {
			return nil, 0, fmt.Errorf("%w: %d tries left before the key blocks it", app.ErrSecurityKeyPINInvalid, retries)
		}
		return nil, 0, app.ErrSecurityKeyPINInvalid
	case hasStatus(err, statusPINBlocked):
		return nil, 0, app.ErrSecurityKeyPINBlocked
	case hasStatus(err, statusPINAuthBlocked):
		return nil, 0, errors.New("too many wrong PINs in a row; unplug the security key, plug it in again and try again")
	case err != nil:
		return nil, 0, convertStatus(err)
	}
	return token, protocol, nil
}

// convertStatus names the CTAP2 answers a user can act on.
func convertStatus(err error) error {
	switch {
	case hasStatus(err, statusKeepaliveCancel):
		return app.ErrSecurityKeyCancelled
	case hasStatus(err, statusCredentialExcluded):
		return app.ErrSecurityKeyAlreadyAdded
	case hasStatus(err, statusNoCredentials):
		return app.ErrSecurityKeyNotEnrolled
	case hasStatus(err, statusUserActionTimeout), hasStatus(err, statusActionTimeout), errors.Is(err, errReadTimeout):
		return app.ErrSecurityKeyTimedOut
	case hasStatus(err, statusUnsupportedExt), errors.Is(err, errNoHMACSecretOutput):
		return app.ErrSecurityKeyUnsupported
	case hasStatus(err, statusOperationDenied), hasStatus(err, statusNotAllowed):
		return errors.New("the security key refused")
	case hasStatus(err, statusPINRequired), hasStatus(err, statusPINAuthInvalid):
		return app.ErrSecurityKeyPINRequired
	}
	return err
}
