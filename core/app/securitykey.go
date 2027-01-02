package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fxamacker/cbor/v2"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/localstate"
	"github.com/tryhisar/hisar/core/session"
)

// Security key unlock (docs/docs/security/accounts.md#security-keys): a FIDO2 security key, touched (and its PIN entered), unlocks this device instead
// of the master password. It is a local unlock like Touch ID, never a recovery method: the Secret Key and the master
// password still sign in on a new device.

// The errors a SecurityKeyAuthenticator returns, as the user reads them.
var (
	ErrSecurityKeyCancelled      = errors.New("the security key check was cancelled")
	ErrSecurityKeyPINRequired    = errors.New("enter your security key's PIN")
	ErrSecurityKeyPINInvalid     = errors.New("the security key's PIN is incorrect")
	ErrSecurityKeyPINBlocked     = errors.New("the security key's PIN is blocked after too many wrong tries; reset the key with its maker's tool, then add it again")
	ErrSecurityKeyNotConnected   = errors.New("connect your security key and try again")
	ErrSecurityKeyNotEnrolled    = errors.New("this security key is not set up to unlock Hisar on this device")
	ErrSecurityKeyAlreadyAdded   = errors.New("this security key is already added")
	ErrSecurityKeyUnsupported    = errors.New("this security key cannot unlock Hisar: it does not support the hmac-secret (PRF) extension")
	ErrSecurityKeyTimedOut       = errors.New("the security key was not touched in time")
	ErrSecurityKeyNotReady       = errors.New("unlock with your master password first")
	ErrSecurityKeyNotAvailable   = errors.New("security keys cannot unlock Hisar on this device")
	errSecurityKeyNotFound       = errors.New("this security key is not added")
	errSecurityKeyNameRequired   = errors.New("name the security key")
	errSecurityKeyAnswerMismatch = errors.New("the security key's answer does not match this request; try again")
)

const (
	// maxSecurityKeys bounds the enrolled keys of a device.
	maxSecurityKeys          = 10
	maxSecurityKeyNameLength = 64
	securityKeyCeremonyLimit = 2 * time.Minute

	authenticatorFlagUserPresent  = 0x01
	authenticatorFlagUserVerified = 0x04
)

// SecurityKeySummary is an enrolled security key as Settings lists it.
type SecurityKeySummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// IsUserVerified: this key asks for its PIN (or a fingerprint) at every unlock; otherwise a touch alone unlocks.
	IsUserVerified bool `json:"isUserVerified"`
	// CanApprove: the key can also approve requests; a key added before approvals only unlocks until it is added again.
	CanApprove bool      `json:"canApprove"`
	AddedAt    time.Time `json:"addedAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
}

func summarizeSecurityKey(key localstate.SecurityKey) SecurityKeySummary {
	return SecurityKeySummary{
		ID: key.ID, Name: key.Name, IsUserVerified: key.IsUserVerified, CanApprove: len(key.SealedCredentialPublicKey) > 0,
		AddedAt: key.AddedAt, LastUsedAt: key.LastUsedAt,
	}
}

func (s *Service) isSecurityKeyAvailable() bool {
	return s.config.SecurityKeys != nil && s.config.SecurityKeys.IsAvailable()
}

// isSecurityKeyReady needs the mutex: a key is added and the master password was used recently enough, under the same
// rule as biometric unlock (after launch on the desktop, and within the password interval everywhere).
func (s *Service) isSecurityKeyReady() bool {
	return s.isSecurityKeyAvailable() && len(s.state.SecurityKeys) > 0 && s.isPasswordUnlockRecent()
}

func buildSecurityKeyBinding(accountID, deviceID string, credentialID []byte) crypt.SecurityKeyBinding {
	return crypt.SecurityKeyBinding{AccountID: accountID, DeviceID: deviceID, CredentialID: credentialID}
}

// checkAuthenticatorData checks what the key signed: the relying party, the touch and, when required, the PIN. It
// returns whether the key verified the user.
func checkAuthenticatorData(authenticatorData []byte, relyingPartyID string, isUserVerificationRequired bool) (bool, error) {
	if len(authenticatorData) < 37 {
		return false, errSecurityKeyAnswerMismatch
	}
	relyingPartyHash := sha256.Sum256([]byte(relyingPartyID))
	if !bytes.Equal(authenticatorData[:32], relyingPartyHash[:]) {
		return false, errSecurityKeyAnswerMismatch
	}
	flags := authenticatorData[32]
	if flags&authenticatorFlagUserPresent == 0 {
		return false, errors.New("the security key was not touched")
	}
	isUserVerified := flags&authenticatorFlagUserVerified != 0
	if isUserVerificationRequired && !isUserVerified {
		return false, errors.New("the security key did not check its PIN; this key was added with its PIN, so it must check it to unlock Hisar")
	}
	return isUserVerified, nil
}

func normalizeSecurityKeyName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errSecurityKeyNameRequired
	}
	if utf8.RuneCountInString(name) > maxSecurityKeyNameLength {
		return "", fmt.Errorf("a security key's name can be at most %d characters", maxSecurityKeyNameLength)
	}
	return name, nil
}

// startSecurityKeyCeremony gives the ceremony a context that CancelSecurityKey, and the time limit, end.
func (s *Service) startSecurityKeyCeremony() (context.Context, func()) {
	ctx, cancel := context.WithTimeout(context.Background(), securityKeyCeremonyLimit)
	s.mutex.Lock()
	if s.cancelSecurityKeyCeremony != nil {
		s.cancelSecurityKeyCeremony()
	}
	s.securityKeyCeremony++
	ceremony := s.securityKeyCeremony
	s.cancelSecurityKeyCeremony = cancel
	s.mutex.Unlock()
	return ctx, func() {
		cancel()
		s.mutex.Lock()
		if s.securityKeyCeremony == ceremony {
			s.cancelSecurityKeyCeremony = nil
		}
		s.mutex.Unlock()
	}
}

// SetSecurityKeyAuthenticator is for apps that create the authenticator after the service (hisarkit); it must run right
// after NewService. Not a method, so the UI cannot call it.
func SetSecurityKeyAuthenticator(s *Service, authenticator SecurityKeyAuthenticator) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.config.SecurityKeys = authenticator
}

// CancelSecurityKey ends a security key check that waits for a touch or a PIN.
func (s *Service) CancelSecurityKey() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.cancelSecurityKeyCeremony != nil {
		s.cancelSecurityKeyCeremony()
	}
}

func convertSecurityKeyError(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) {
		return ErrSecurityKeyCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrSecurityKeyTimedOut
	}
	return err
}

// ListSecurityKeys returns the security keys that unlock this device.
func (s *Service) ListSecurityKeys() ([]SecurityKeySummary, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	summaries := []SecurityKeySummary{}
	for _, key := range s.state.SecurityKeys {
		summaries = append(summaries, summarizeSecurityKey(key))
	}
	return summaries, nil
}

// AddSecurityKey creates a credential on a security key and seals this device's account unlock key so that the key's
// PRF output opens it. The master password proves who adds it and gives the account unlock key. pin is the key's PIN
// after ErrSecurityKeyPINRequired, on the desktop.
func (s *Service) AddSecurityKey(password, name, pin string) (SecurityKeySummary, error) {
	name, err := normalizeSecurityKeyName(name)
	if err != nil {
		return SecurityKeySummary{}, err
	}
	s.mutex.Lock()
	if err := s.requireUnlocked(); err != nil {
		s.mutex.Unlock()
		return SecurityKeySummary{}, err
	}
	if !s.isSecurityKeyAvailable() {
		s.mutex.Unlock()
		return SecurityKeySummary{}, ErrSecurityKeyNotAvailable
	}
	if len(s.state.SecurityKeys) >= maxSecurityKeys {
		s.mutex.Unlock()
		return SecurityKeySummary{}, fmt.Errorf("at most %d security keys can unlock Hisar on a device; remove one first", maxSecurityKeys)
	}
	accountID, deviceID, email, epoch := s.state.AccountID, s.state.DeviceID, s.state.Email, s.sessionEpoch
	server, token, accountCache := s.state.Server, s.state.Token, s.unlockedSession.Cache
	userKey := bytes.Clone(s.unlockedSession.Keyset.UserKey)
	var excluded [][]byte
	for _, key := range s.state.SecurityKeys {
		excluded = append(excluded, bytes.Clone(key.CredentialID))
	}
	authenticator := s.config.SecurityKeys
	s.mutex.Unlock()
	defer clear(userKey)

	secretKey, err := s.config.SecretKeyStore.LoadSecretKey(accountID)
	if err != nil {
		return SecurityKeySummary{}, fmt.Errorf("the Secret Key is missing from the keychain: %w", err)
	}
	passwordBytes := []byte(password)
	defer clear(passwordBytes)
	deriveContext, cancelDerive := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelDerive()
	client := s.createClient(server)
	client.Token = token
	accountUnlockKey, err := session.DeriveAccountUnlockKey(deriveContext, client, accountCache, passwordBytes, secretKey)
	if err != nil {
		if errors.Is(err, session.ErrBadCredentials) {
			return SecurityKeySummary{}, errUnlockPassword
		}
		return SecurityKeySummary{}, convertError(err)
	}
	defer clear(accountUnlockKey)
	if err := s.checkSessionEpoch(epoch); err != nil {
		return SecurityKeySummary{}, err
	}

	relyingPartyID := authenticator.GetRelyingPartyID()
	salt := crypt.GenerateKey()
	userID := make([]byte, 16)
	rand.Read(userID)
	ctx, done := s.startSecurityKeyCeremony()
	defer done()
	credential, err := authenticator.CreateCredential(ctx, SecurityKeyCreationRequest{
		RelyingPartyID: relyingPartyID, UserID: userID, UserName: email, ExcludeCredentialIDs: excluded, PRFSalt: salt, PIN: pin,
	})
	if err != nil {
		return SecurityKeySummary{}, convertSecurityKeyError(ctx, err)
	}
	if len(credential.CredentialID) == 0 || slices.ContainsFunc(excluded, func(id []byte) bool { return bytes.Equal(id, credential.CredentialID) }) {
		return SecurityKeySummary{}, ErrSecurityKeyAlreadyAdded
	}
	isUserVerified, err := checkAuthenticatorData(credential.AuthenticatorData, relyingPartyID, false)
	if err != nil {
		return SecurityKeySummary{}, err
	}
	prfOutput := credential.PRFOutput
	if len(prfOutput) == 0 {
		// The desktop evaluates the PRF in an assertion right after the creation: a second touch.
		assertion, err := authenticator.GetAssertion(ctx, SecurityKeyAssertionRequest{
			RelyingPartyID: relyingPartyID,
			Credentials:    []SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt, IsUserVerificationRequired: isUserVerified}},
			PIN:            pin,
		})
		if err != nil {
			return SecurityKeySummary{}, convertSecurityKeyError(ctx, err)
		}
		if !bytes.Equal(assertion.CredentialID, credential.CredentialID) {
			return SecurityKeySummary{}, errSecurityKeyAnswerMismatch
		}
		if _, err := checkAuthenticatorData(assertion.AuthenticatorData, relyingPartyID, isUserVerified); err != nil {
			return SecurityKeySummary{}, err
		}
		prfOutput = assertion.PRFOutput
	}
	if len(prfOutput) != crypt.SecurityKeyPRFOutputSize {
		return SecurityKeySummary{}, ErrSecurityKeyUnsupported
	}
	defer clear(prfOutput)
	binding := buildSecurityKeyBinding(accountID, deviceID, credential.CredentialID)
	unlock, err := crypt.NewSecurityKeyUnlock(prfOutput, userKey, accountUnlockKey, binding)
	if err != nil {
		return SecurityKeySummary{}, err
	}
	// The credential's public key, from the creation's attested credential data, verifies the key's approvals.
	credentialPublicKey, err := readCredentialPublicKey(credential.AuthenticatorData, credential.CredentialID)
	if err != nil {
		return SecurityKeySummary{}, err
	}
	sealedCredentialPublicKey, err := crypt.SealSecurityKeyCredentialPublicKey(userKey, credentialPublicKey, binding)
	if err != nil {
		return SecurityKeySummary{}, err
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireSessionEpoch(epoch); err != nil {
		return SecurityKeySummary{}, err
	}
	if s.state.AccountID != accountID || s.state.DeviceID != deviceID {
		return SecurityKeySummary{}, errSessionEnded
	}
	idBytes := make([]byte, 8)
	rand.Read(idBytes)
	key := localstate.SecurityKey{
		ID: hex.EncodeToString(idBytes), Name: name, RelyingPartyID: relyingPartyID, CredentialID: credential.CredentialID,
		PRFSalt: salt, IsUserVerified: isUserVerified, SealedSeed: unlock.SealedSeed, SealedPublicKey: unlock.SealedPublicKey,
		SealedUnlockKey: unlock.SealedUnlockKey, SealedCredentialPublicKey: sealedCredentialPublicKey, AddedAt: s.config.Now().UTC(),
	}
	s.state.SecurityKeys = append(s.state.SecurityKeys, key)
	// The master password was just used, so it counts as a password unlock for the password interval.
	s.recordPasswordUnlock()
	if err := s.state.Save(); err != nil {
		return SecurityKeySummary{}, err
	}
	return summarizeSecurityKey(key), nil
}

// RenameSecurityKey gives an added security key a new name.
func (s *Service) RenameSecurityKey(id, name string) (SecurityKeySummary, error) {
	name, err := normalizeSecurityKeyName(name)
	if err != nil {
		return SecurityKeySummary{}, err
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return SecurityKeySummary{}, err
	}
	index := slices.IndexFunc(s.state.SecurityKeys, func(key localstate.SecurityKey) bool { return key.ID == id })
	if index < 0 {
		return SecurityKeySummary{}, errSecurityKeyNotFound
	}
	s.state.SecurityKeys[index].Name = name
	return summarizeSecurityKey(s.state.SecurityKeys[index]), s.state.Save()
}

// RemoveSecurityKey stops a security key from unlocking this device. The credential stays on the key, which cannot
// open anything without the sealed state this removes.
func (s *Service) RemoveSecurityKey(id string) (Status, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return Status{}, err
	}
	index := slices.IndexFunc(s.state.SecurityKeys, func(key localstate.SecurityKey) bool { return key.ID == id })
	if index < 0 {
		return s.buildStatus(), errSecurityKeyNotFound
	}
	s.state.SecurityKeys = slices.Delete(slices.Clone(s.state.SecurityKeys), index, index+1)
	// Without a key that approves, approvals go back to Touch ID, the fingerprint or the dialog, as Settings then shows.
	if !s.hasApprovingSecurityKey() {
		s.state.ApprovalMethod = ApprovalMethodDefault
	}
	return s.buildStatus(), s.state.Save()
}

// UnlockWithSecurityKey asks a connected security key for the PRF output that opens this device's account unlock key.
// pin is the key's PIN after ErrSecurityKeyPINRequired, on the desktop; the iPhone asks for it itself.
func (s *Service) UnlockWithSecurityKey(pin string) (Status, error) {
	return s.unlockWithSecurityKey(pin, nil)
}

// unlockWithSecurityKey unlocks with a security key's PRF output. With an approval, the same touch approves it too: the
// assertion also signs the approval's challenge, which is verified once the unlock opened K_user, and only the keys
// that can approve are asked.
func (s *Service) unlockWithSecurityKey(pin string, approval *securityKeyApproval) (Status, error) {
	s.mutex.Lock()
	if !s.state.IsLoggedIn() {
		s.mutex.Unlock()
		return Status{}, ErrSignedOut
	}
	if s.isUnlocked() {
		defer s.mutex.Unlock()
		return s.buildStatus(), nil
	}
	if !s.isSecurityKeyReady() {
		s.mutex.Unlock()
		return Status{}, ErrSecurityKeyNotReady
	}
	server, token, accountID, deviceID, epoch := s.state.Server, s.state.Token, s.state.AccountID, s.state.DeviceID, s.sessionEpoch
	keys := slices.Clone(s.state.SecurityKeys)
	accountCache := s.getCache()
	authenticator := s.config.SecurityKeys
	s.mutex.Unlock()

	relyingPartyID := authenticator.GetRelyingPartyID()
	request := SecurityKeyAssertionRequest{RelyingPartyID: relyingPartyID, PIN: pin}
	if approval != nil {
		request.Challenge = crypt.BuildSecurityKeyApprovalChallenge(accountID, deviceID, approval.requestID, approval.description)
	}
	for _, key := range keys {
		if key.RelyingPartyID == relyingPartyID && (approval == nil || len(key.SealedCredentialPublicKey) > 0) {
			request.Credentials = append(request.Credentials, SecurityKeyCredentialInput{CredentialID: key.CredentialID, PRFSalt: key.PRFSalt, IsUserVerificationRequired: key.IsUserVerified})
		}
	}
	if len(request.Credentials) == 0 {
		return Status{}, ErrSecurityKeyNotEnrolled
	}
	ctx, done := s.startSecurityKeyCeremony()
	assertion, err := authenticator.GetAssertion(ctx, request)
	done()
	if err != nil {
		return Status{}, convertSecurityKeyError(ctx, err)
	}
	defer clear(assertion.PRFOutput)
	index := slices.IndexFunc(keys, func(key localstate.SecurityKey) bool { return bytes.Equal(key.CredentialID, assertion.CredentialID) })
	if index < 0 {
		return Status{}, ErrSecurityKeyNotEnrolled
	}
	key := keys[index]
	if _, err := checkAuthenticatorData(assertion.AuthenticatorData, key.RelyingPartyID, key.IsUserVerified); err != nil {
		return Status{}, err
	}
	if len(assertion.PRFOutput) != crypt.SecurityKeyPRFOutputSize {
		return Status{}, ErrSecurityKeyUnsupported
	}
	unlock := crypt.SecurityKeyUnlock{SealedSeed: key.SealedSeed, SealedPublicKey: key.SealedPublicKey, SealedUnlockKey: key.SealedUnlockKey}
	accountUnlockKey, err := unlock.Open(assertion.PRFOutput, buildSecurityKeyBinding(accountID, deviceID, key.CredentialID))
	if err != nil {
		return Status{}, fmt.Errorf("%s answered, but its answer does not open Hisar on this device. Unlock with your master password, then remove the key and add it again in Settings, Security.", key.Name)
	}
	defer clear(accountUnlockKey)
	if !s.isSessionEpoch(epoch) {
		return Status{}, errUnlockInterrupted
	}

	apiClient := s.createClient(server)
	apiClient.Token = token
	unlockContext, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	unlocked, err := session.UnlockWithAccountUnlockKey(unlockContext, apiClient, accountCache, accountUnlockKey, accountID)
	if apiclient.IsStatus(err, http.StatusUnauthorized) {
		s.endSignedOutSession(token)
		return s.GetStatus(), nil
	}
	if errors.Is(err, session.ErrBadCredentials) {
		return Status{}, s.dropStaleSecurityKeys(accountID, keys)
	}
	if err != nil {
		return Status{}, convertError(err)
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.openUnlockedSession(unlocked, epoch); err != nil {
		return s.buildStatus(), err
	}
	if current := slices.IndexFunc(s.state.SecurityKeys, func(candidate localstate.SecurityKey) bool { return candidate.ID == key.ID }); current >= 0 {
		s.state.SecurityKeys[current].LastUsedAt = s.config.Now().UTC()
		s.state.Save()
	}
	if approval != nil {
		// Hisar is unlocked now either way: the PRF output proved the key. The approval still needs the signature.
		if err := s.verifySecurityKeyApproval(request.Challenge, assertion); err != nil {
			return s.buildStatus(), err
		}
	}
	return s.buildStatus(), nil
}

// dropStaleSecurityKeys removes the security keys whose account unlock key the account no longer has: its master
// password changed on a device that did not sign this one out yet. keys is what the failed unlock read.
func (s *Service) dropStaleSecurityKeys(accountID string, keys []localstate.SecurityKey) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.state.AccountID != accountID {
		return errUnlockInterrupted
	}
	s.state.SecurityKeys = slices.DeleteFunc(slices.Clone(s.state.SecurityKeys), func(current localstate.SecurityKey) bool {
		return slices.ContainsFunc(keys, func(stale localstate.SecurityKey) bool {
			return bytes.Equal(stale.SealedUnlockKey, current.SealedUnlockKey)
		})
	})
	s.state.Save()
	return errors.New("Your master password changed, so your security keys no longer unlock Hisar on this device. Unlock with your master password, then add them again in Settings, Security.")
}

// resealSecurityKeys needs the mutex: after a credential change it seals the new account
// unlock key to every enrolled key's public key, which needs none of the keys. A key whose public key K_user does not
// open is dropped: it was not sealed by this account.
func (s *Service) resealSecurityKeys(userKey, accountUnlockKey []byte) {
	if len(s.state.SecurityKeys) == 0 {
		return
	}
	resealed := []localstate.SecurityKey{}
	for _, key := range s.state.SecurityKeys {
		unlock := crypt.SecurityKeyUnlock{SealedSeed: key.SealedSeed, SealedPublicKey: key.SealedPublicKey, SealedUnlockKey: key.SealedUnlockKey}
		next, err := unlock.Reseal(userKey, accountUnlockKey, buildSecurityKeyBinding(s.state.AccountID, s.state.DeviceID, key.CredentialID))
		if err != nil {
			continue
		}
		key.SealedUnlockKey = next.SealedUnlockKey
		resealed = append(resealed, key)
	}
	s.state.SecurityKeys = resealed
}

// ReadAttestationAuthenticatorData returns the authenticator data of a WebAuthn attestation object, for platforms that
// hand over the attestation object of a new credential (the iPhone). Not a method, so the UI cannot call it.
func ReadAttestationAuthenticatorData(attestationObject []byte) ([]byte, error) {
	var object struct {
		AuthenticatorData []byte `cbor:"authData"`
	}
	if err := cbor.Unmarshal(attestationObject, &object); err != nil || len(object.AuthenticatorData) == 0 {
		return nil, errSecurityKeyAnswerMismatch
	}
	return object.AuthenticatorData, nil
}
