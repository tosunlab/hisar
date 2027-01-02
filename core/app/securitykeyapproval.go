package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"

	"github.com/fxamacker/cbor/v2"

	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/localstate"
)

// Approving with a security key (docs/docs/security/accounts.md#approving-with-a-security-key): a touch on an added security key (and its PIN where it was added with
// one) confirms an approval dialog instead of Touch ID, the fingerprint or a click. The key signs a fresh challenge that
// names the request and what the dialog asked, and core verifies the signature with the credential's public key, which
// only K_user opens. A key that merely answers approves nothing.

// The approval methods of Settings → Security → "Approve requests with" (ApprovalPreference).
const (
	// ApprovalMethodDefault is Touch ID or the fingerprint where ready, and otherwise the dialog, as without keys.
	ApprovalMethodDefault = ""
	// ApprovalMethodSecurityKey asks a security key first; with none connected, Touch ID or the fingerprint where ready,
	// otherwise the master password. A click alone never approves.
	ApprovalMethodSecurityKey = "security-key"
	// ApprovalMethodEither starts Touch ID or the fingerprint, and the dialog offers the security key as well.
	ApprovalMethodEither = "either"
)

// The reasons a security key approval failed that the approval dialog acts on (SecurityKeyApprovalError).
const (
	SecurityKeyReasonPIN       = "pin"
	SecurityKeyReasonMissing   = "missing"
	SecurityKeyReasonCancelled = "cancelled"
)

var (
	errSecurityKeyApprovalNotReady = errors.New("no security key can approve requests on this device; add one in Settings, Security")
	errSecurityKeyApprovalRemoved  = errors.New("this security key no longer approves requests on this device")
	errSecurityKeyCannotApprove    = errors.New("this security key was added before security keys could approve; remove it and add it again in Settings, Security")
	errApprovalMethodUnknown       = errors.New("choose an approval method Settings offers")
)

// SecurityKeyApprovalError is a failed security key approval with the reason the dialog acts on: it asks for the PIN,
// falls back to Touch ID or the master password when no key is connected, and says nothing about a cancel.
type SecurityKeyApprovalError struct {
	Reason string
	Err    error
}

func (err SecurityKeyApprovalError) Error() string                { return err.Err.Error() }
func (err SecurityKeyApprovalError) Unwrap() error                { return err.Err }
func (err SecurityKeyApprovalError) GetSecurityKeyReason() string { return err.Reason }

func classifySecurityKeyApprovalError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrSecurityKeyPINRequired), errors.Is(err, ErrSecurityKeyPINInvalid):
		return SecurityKeyApprovalError{Reason: SecurityKeyReasonPIN, Err: err}
	case errors.Is(err, ErrSecurityKeyNotConnected), errors.Is(err, ErrSecurityKeyNotEnrolled):
		return SecurityKeyApprovalError{Reason: SecurityKeyReasonMissing, Err: err}
	case errors.Is(err, ErrSecurityKeyCancelled):
		return SecurityKeyApprovalError{Reason: SecurityKeyReasonCancelled, Err: err}
	}
	return err
}

// securityKeyApproval is what a security key approves: the request and the sentence the dialog asked about.
type securityKeyApproval struct {
	requestID   string
	description string
}

// hasApprovingSecurityKey needs the mutex: an added key has the public key that verifies approvals.
func (s *Service) hasApprovingSecurityKey() bool {
	return slices.ContainsFunc(s.state.SecurityKeys, func(key localstate.SecurityKey) bool { return len(key.SealedCredentialPublicKey) > 0 })
}

// isSecurityKeyApprovalReady needs the mutex: a key can approve now, unlocked, or locked when the same touch can unlock.
func (s *Service) isSecurityKeyApprovalReady() bool {
	if !s.isSecurityKeyAvailable() || !s.state.IsLoggedIn() || !s.hasApprovingSecurityKey() {
		return false
	}
	return s.isUnlocked() || s.isSecurityKeyReady()
}

// getApprovalMethod needs the mutex: the stored choice while a key can approve, otherwise the default.
func (s *Service) getApprovalMethod() string {
	if !s.isSecurityKeyAvailable() || !s.hasApprovingSecurityKey() {
		return ApprovalMethodDefault
	}
	switch s.state.ApprovalMethod {
	case ApprovalMethodSecurityKey, ApprovalMethodEither:
		return s.state.ApprovalMethod
	}
	return ApprovalMethodDefault
}

// GetApprovalMethod is the approval method in effect: ApprovalMethodDefault unless a key that approves is added.
func (preference *ApprovalPreference) GetApprovalMethod() string {
	s := preference.service
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.getApprovalMethod()
}

// IsSecurityKeyApprovalAvailable: an added security key can approve, so Settings offers the choice.
func (preference *ApprovalPreference) IsSecurityKeyApprovalAvailable() bool {
	s := preference.service
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.isSecurityKeyAvailable() && s.hasApprovingSecurityKey()
}

// SetApprovalMethod stores the Settings choice; a security key choice needs an added key that can approve.
func (preference *ApprovalPreference) SetApprovalMethod(method string) error {
	if method != ApprovalMethodDefault && method != ApprovalMethodSecurityKey && method != ApprovalMethodEither {
		return errApprovalMethodUnknown
	}
	s := preference.service
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if method != ApprovalMethodDefault && (!s.isSecurityKeyAvailable() || !s.hasApprovingSecurityKey()) {
		return errSecurityKeyApprovalNotReady
	}
	s.state.ApprovalMethod = method
	return s.state.Save()
}

// GetApprovalMethod is the approval method in effect (agent.SecurityKeyConfirmer).
func (unlocker *ApprovalUnlocker) GetApprovalMethod() string {
	return NewApprovalPreference(unlocker.service).GetApprovalMethod()
}

// IsSecurityKeyApprovalReady: a security key can confirm an approval now; while locked, only when the same touch can
// also unlock (security key unlock is ready).
func (unlocker *ApprovalUnlocker) IsSecurityKeyApprovalReady() bool {
	s := unlocker.service
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.isSecurityKeyApprovalReady()
}

// ConfirmWithSecurityKey asks a connected security key to sign the approval of requestID described as description, and
// verifies the signature; a locked Hisar is unlocked by the same touch. pin is the key's PIN after a
// SecurityKeyApprovalError with SecurityKeyReasonPIN. Failures the dialog acts on are SecurityKeyApprovalError.
func (unlocker *ApprovalUnlocker) ConfirmWithSecurityKey(requestID, description, pin string) error {
	s := unlocker.service
	s.mutex.Lock()
	isLocked := !s.isUnlocked()
	s.mutex.Unlock()
	if isLocked {
		if _, err := s.unlockWithSecurityKey(pin, &securityKeyApproval{requestID: requestID, description: description}); err != nil {
			return classifySecurityKeyApprovalError(err)
		}
		if unlocker.service.GetStatus().State != StateUnlocked {
			return ErrLocked
		}
		unlocker.notifyUnlock()
		return nil
	}
	return classifySecurityKeyApprovalError(s.confirmWithSecurityKey(securityKeyApproval{requestID: requestID, description: description}, pin))
}

// CancelSecurityKey ends the security key check an approval waits on.
func (unlocker *ApprovalUnlocker) CancelSecurityKey() {
	unlocker.service.CancelSecurityKey()
}

// ConfirmPhoneApprovalWithSecurityKey is the iPhone's security key check before it signs its approval of a Mac's
// request, instead of Face ID: the key signs a challenge naming that request. Not a method, so the UI cannot call it.
func ConfirmPhoneApprovalWithSecurityKey(s *Service, requestID string) error {
	return s.confirmWithSecurityKey(securityKeyApproval{requestID: requestID, description: "approve this request from your Mac"}, "")
}

// confirmWithSecurityKey runs the approval of an unlocked Hisar: an assertion without the PRF over the challenge, from
// any added key that can approve, then the checks of verifySecurityKeyApproval.
func (s *Service) confirmWithSecurityKey(approval securityKeyApproval, pin string) error {
	s.mutex.Lock()
	if err := s.requireUnlocked(); err != nil {
		s.mutex.Unlock()
		return err
	}
	if !s.isSecurityKeyApprovalReady() {
		s.mutex.Unlock()
		return errSecurityKeyApprovalNotReady
	}
	accountID, deviceID, epoch := s.state.AccountID, s.state.DeviceID, s.sessionEpoch
	authenticator := s.config.SecurityKeys
	relyingPartyID := authenticator.GetRelyingPartyID()
	request := SecurityKeyAssertionRequest{
		RelyingPartyID: relyingPartyID, PIN: pin,
		Challenge: crypt.BuildSecurityKeyApprovalChallenge(accountID, deviceID, approval.requestID, approval.description),
	}
	for _, key := range s.state.SecurityKeys {
		if key.RelyingPartyID == relyingPartyID && len(key.SealedCredentialPublicKey) > 0 {
			request.Credentials = append(request.Credentials, SecurityKeyCredentialInput{CredentialID: bytes.Clone(key.CredentialID), IsUserVerificationRequired: key.IsUserVerified})
		}
	}
	s.mutex.Unlock()
	if len(request.Credentials) == 0 {
		return ErrSecurityKeyNotEnrolled
	}

	ctx, done := s.startSecurityKeyCeremony()
	assertion, err := authenticator.GetAssertion(ctx, request)
	done()
	if err != nil {
		return convertSecurityKeyError(ctx, err)
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireSessionEpoch(epoch); err != nil {
		return err
	}
	return s.verifySecurityKeyApproval(request.Challenge, assertion)
}

// verifySecurityKeyApproval needs the mutex and an unlocked Hisar. It checks a security key's answer against the key
// as this device has it now (a removed key approves nothing): a credential of this device that can approve, the
// relying party, the touch and, for a key added with its PIN, the PIN; the client data's type and challenge; and the
// signature, with the public key K_user opens.
func (s *Service) verifySecurityKeyApproval(challenge []byte, assertion SecurityKeyAssertion) error {
	index := slices.IndexFunc(s.state.SecurityKeys, func(key localstate.SecurityKey) bool { return bytes.Equal(key.CredentialID, assertion.CredentialID) })
	if index < 0 {
		return errSecurityKeyApprovalRemoved
	}
	key := s.state.SecurityKeys[index]
	if len(key.SealedCredentialPublicKey) == 0 {
		return errSecurityKeyCannotApprove
	}
	if _, err := checkAuthenticatorData(assertion.AuthenticatorData, key.RelyingPartyID, key.IsUserVerified); err != nil {
		return err
	}
	if !isApprovalClientData(assertion.ClientDataJSON, challenge) {
		return errSecurityKeyAnswerMismatch
	}
	publicKey, err := crypt.OpenSecurityKeyCredentialPublicKey(s.unlockedSession.Keyset.UserKey, key.SealedCredentialPublicKey, buildSecurityKeyBinding(s.state.AccountID, s.state.DeviceID, key.CredentialID))
	if err != nil {
		return errSecurityKeyCannotApprove
	}
	clientDataHash := sha256.Sum256(assertion.ClientDataJSON)
	if err := crypt.VerifySecurityKeySignature(publicKey, assertion.AuthenticatorData, clientDataHash[:], assertion.Signature); err != nil {
		return errSecurityKeyAnswerMismatch
	}
	return nil
}

// isApprovalClientData checks WebAuthn client data for an assertion over challenge. The relying party is checked in the
// authenticator data the key signed; the origin is the platform's own, so it is not compared.
func isApprovalClientData(clientDataJSON, challenge []byte) bool {
	var clientData struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
	}
	if err := json.Unmarshal(clientDataJSON, &clientData); err != nil || clientData.Type != "webauthn.get" {
		return false
	}
	signed, err := base64.RawURLEncoding.DecodeString(clientData.Challenge)
	return err == nil && len(challenge) > 0 && bytes.Equal(signed, challenge)
}

// BuildApprovalClientDataJSON is the WebAuthn client data a platform without its own (the desktop's CTAP2 client) puts
// around an approval's challenge; the key signs SHA-256 of it.
func BuildApprovalClientDataJSON(challenge []byte, origin string) []byte {
	encoded, _ := json.Marshal(struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}{Type: "webauthn.get", Challenge: base64.RawURLEncoding.EncodeToString(challenge), Origin: origin})
	return encoded
}

// readCredentialPublicKey reads a new credential's ES256 public key, as an uncompressed P-256 point, from the attested
// credential data of its creation's authenticator data.
func readCredentialPublicKey(authenticatorData, credentialID []byte) ([]byte, error) {
	const header = 32 + 1 + 4 + 16
	const flagAttestedData = 0x40
	if len(authenticatorData) < header+2 || authenticatorData[32]&flagAttestedData == 0 {
		return nil, errSecurityKeyAnswerMismatch
	}
	length := int(binary.BigEndian.Uint16(authenticatorData[header:]))
	start := header + 2
	if len(authenticatorData) < start+length || !bytes.Equal(authenticatorData[start:start+length], credentialID) {
		return nil, errSecurityKeyAnswerMismatch
	}
	var key struct {
		KeyType   int    `cbor:"1,keyasint"`
		Algorithm int    `cbor:"3,keyasint"`
		Curve     int    `cbor:"-1,keyasint"`
		X         []byte `cbor:"-2,keyasint"`
		Y         []byte `cbor:"-3,keyasint"`
	}
	if _, err := cbor.UnmarshalFirst(authenticatorData[start+length:], &key); err != nil {
		return nil, errSecurityKeyAnswerMismatch
	}
	// COSE: EC2 key type, ES256, P-256.
	if key.KeyType != 2 || key.Algorithm != -7 || key.Curve != 1 || len(key.X) != 32 || len(key.Y) != 32 {
		return nil, errors.New("this security key did not create an ES256 credential, which Hisar needs")
	}
	return append(append([]byte{4}, key.X...), key.Y...), nil
}
