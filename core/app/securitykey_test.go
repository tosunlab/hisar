package app

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"

	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/localstate"
	"github.com/tryhisar/hisar/core/session"
)

// fakeSecurityKey is one FIDO2 key: its credentials' PRF secrets, one for ceremonies with its PIN and one without, as
// hmac-secret keeps them.
type fakeSecurityKey struct {
	pin         string
	credentials map[string][2][]byte
	// signers are the credentials' ES256 private keys, which sign assertions.
	signers map[string]*ecdsa.PrivateKey
}

// fakeSecurityKeys is a SecurityKeyAuthenticator with one connected key whose PRF output is deterministic.
type fakeSecurityKeys struct {
	mutex          sync.Mutex
	connected      *fakeSecurityKey
	isPRFEvaluated bool
	isBlocking     bool
	touches        int
	lastRequest    SecurityKeyAssertionRequest
}

func newFakeSecurityKey(pin string) *fakeSecurityKey {
	return &fakeSecurityKey{pin: pin, credentials: map[string][2][]byte{}, signers: map[string]*ecdsa.PrivateKey{}}
}

func (keys *fakeSecurityKeys) IsAvailable() bool         { return true }
func (keys *fakeSecurityKeys) GetRelyingPartyID() string { return "hisar:unlock" }

func (keys *fakeSecurityKeys) connect(key *fakeSecurityKey) {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.connected = key
}

// touch waits for the user: a blocking fake waits for the ceremony to end.
func (keys *fakeSecurityKeys) touch(ctx context.Context, pin string) (*fakeSecurityKey, bool, error) {
	keys.mutex.Lock()
	key, isBlocking := keys.connected, keys.isBlocking
	keys.touches++
	keys.mutex.Unlock()
	if isBlocking {
		<-ctx.Done()
		return nil, false, ctx.Err()
	}
	if key == nil {
		return nil, false, ErrSecurityKeyNotConnected
	}
	if key.pin == "" {
		return key, false, nil
	}
	if pin == "" {
		return nil, false, ErrSecurityKeyPINRequired
	}
	if pin != key.pin {
		return nil, false, ErrSecurityKeyPINInvalid
	}
	return key, true, nil
}

func buildFakeAuthenticatorData(relyingPartyID string, isUserVerified bool) []byte {
	hash := sha256.Sum256([]byte(relyingPartyID))
	flags := byte(authenticatorFlagUserPresent)
	if isUserVerified {
		flags |= authenticatorFlagUserVerified
	}
	return append(append(hash[:], flags), 0, 0, 0, 1)
}

// buildFakeAttestedData is a creation's authenticator data: attested credential data with the COSE ES256 public key.
func buildFakeAttestedData(relyingPartyID string, isUserVerified bool, credentialID []byte, publicKey *ecdsa.PublicKey) []byte {
	authenticatorData := buildFakeAuthenticatorData(relyingPartyID, isUserVerified)
	authenticatorData[32] |= 0x40
	authenticatorData = append(authenticatorData, make([]byte, 16)...)
	authenticatorData = binary.BigEndian.AppendUint16(authenticatorData, uint16(len(credentialID)))
	authenticatorData = append(authenticatorData, credentialID...)
	point, _ := publicKey.Bytes()
	coseKey, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	return append(authenticatorData, coseKey...)
}

func signFakeAssertion(signer *ecdsa.PrivateKey, authenticatorData, clientDataJSON []byte) []byte {
	clientDataHash := sha256.Sum256(clientDataJSON)
	signed := sha256.Sum256(append(bytes.Clone(authenticatorData), clientDataHash[:]...))
	signature, _ := ecdsa.SignASN1(rand.Reader, signer, signed[:])
	return signature
}

func evaluateFakePRF(secrets [2][]byte, isUserVerified bool, salt []byte) []byte {
	secret := secrets[0]
	if isUserVerified {
		secret = secrets[1]
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(salt)
	return mac.Sum(nil)
}

func (keys *fakeSecurityKeys) CreateCredential(ctx context.Context, request SecurityKeyCreationRequest) (SecurityKeyCredential, error) {
	key, isUserVerified, err := keys.touch(ctx, request.PIN)
	if err != nil {
		return SecurityKeyCredential{}, err
	}
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	for _, excluded := range request.ExcludeCredentialIDs {
		if _, found := key.credentials[string(excluded)]; found {
			return SecurityKeyCredential{}, ErrSecurityKeyAlreadyAdded
		}
	}
	credentialID := make([]byte, 32)
	rand.Read(credentialID)
	secrets := [2][]byte{crypt.GenerateKey(), crypt.GenerateKey()}
	key.credentials[string(credentialID)] = secrets
	signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	key.signers[string(credentialID)] = signer
	credential := SecurityKeyCredential{CredentialID: credentialID, AuthenticatorData: buildFakeAttestedData(request.RelyingPartyID, isUserVerified, credentialID, &signer.PublicKey)}
	if keys.isPRFEvaluated {
		credential.PRFOutput = evaluateFakePRF(secrets, isUserVerified, request.PRFSalt)
	}
	return credential, nil
}

func (keys *fakeSecurityKeys) GetAssertion(ctx context.Context, request SecurityKeyAssertionRequest) (SecurityKeyAssertion, error) {
	key, isUserVerified, err := keys.touch(ctx, request.PIN)
	if err != nil {
		return SecurityKeyAssertion{}, err
	}
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.lastRequest = request
	for _, credential := range request.Credentials {
		if secrets, found := key.credentials[string(credential.CredentialID)]; found {
			assertion := SecurityKeyAssertion{
				CredentialID:      credential.CredentialID,
				AuthenticatorData: buildFakeAuthenticatorData(request.RelyingPartyID, isUserVerified),
			}
			if len(credential.PRFSalt) > 0 {
				assertion.PRFOutput = evaluateFakePRF(secrets, isUserVerified, credential.PRFSalt)
			}
			if request.Challenge != nil {
				assertion.ClientDataJSON = BuildApprovalClientDataJSON(request.Challenge, request.RelyingPartyID)
				assertion.Signature = signFakeAssertion(key.signers[string(credential.CredentialID)], assertion.AuthenticatorData, assertion.ClientDataJSON)
			}
			return assertion, nil
		}
	}
	return SecurityKeyAssertion{}, ErrSecurityKeyNotEnrolled
}

const securityKeyTestPassword = "correct horse battery"

func createSecurityKeyTestService(t *testing.T) (unlockedTestService, *fakeSecurityKeys) {
	t.Helper()
	keys := &fakeSecurityKeys{}
	fixture := createUnlockedTestService(t, func(config *Config) { config.SecurityKeys = keys })
	prepareTestApprovalUnlock(t, fixture, securityKeyTestPassword)
	fixture.service.mutex.Lock()
	fixture.service.state.DeviceID = "device-1"
	fixture.service.mutex.Unlock()
	return fixture, keys
}

func TestSecurityKeyUnlocksAfterItIsAdded(t *testing.T) {
	for _, isPRFEvaluated := range []bool{false, true} {
		fixture, keys := createSecurityKeyTestService(t)
		service := fixture.service
		keys.isPRFEvaluated = isPRFEvaluated
		key := newFakeSecurityKey("")
		keys.connect(key)
		if status := service.GetStatus(); !status.SecurityKeyAvailable || status.SecurityKeyCount != 0 {
			t.Fatalf("before adding: %+v", status)
		}
		summary, err := service.AddSecurityKey(securityKeyTestPassword, "  YubiKey 5C  ", "")
		if err != nil {
			t.Fatal(err)
		}
		if summary.Name != "YubiKey 5C" || summary.IsUserVerified || summary.AddedAt.IsZero() {
			t.Fatalf("summary: %+v", summary)
		}
		// The desktop evaluates the PRF in an assertion after the creation; a platform that evaluates it at creation
		// needs one touch.
		if expected := map[bool]int{false: 2, true: 1}[isPRFEvaluated]; keys.touches != expected {
			t.Errorf("touches = %d, want %d", keys.touches, expected)
		}

		service.Lock()
		if status := service.GetStatus(); !status.SecurityKeyReady || status.SecurityKeyCount != 1 {
			t.Fatalf("locked: %+v", status)
		}
		status, err := service.UnlockWithSecurityKey("")
		if err != nil || status.State != StateUnlocked {
			t.Fatalf("unlock: %+v %v", status, err)
		}
		listed, err := service.ListSecurityKeys()
		if err != nil || len(listed) != 1 || listed[0].LastUsedAt.IsZero() {
			t.Fatalf("listed: %+v %v", listed, err)
		}
		if status.SecurityKeyReady {
			t.Error("an unlocked Hisar says a security key can unlock it")
		}
	}
}

func TestSecurityKeyStateHoldsNothingThatOpensTheVault(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	service.mutex.Lock()
	stored := service.state.SecurityKeys[0]
	accountID, deviceID := service.state.AccountID, service.state.DeviceID
	service.mutex.Unlock()
	if len(stored.PRFSalt) != 32 || stored.RelyingPartyID != "hisar:unlock" {
		t.Fatalf("stored: %+v", stored)
	}
	unlock := crypt.SecurityKeyUnlock{SealedSeed: stored.SealedSeed, SealedPublicKey: stored.SealedPublicKey, SealedUnlockKey: stored.SealedUnlockKey}
	binding := crypt.SecurityKeyBinding{AccountID: accountID, DeviceID: deviceID, CredentialID: stored.CredentialID}
	if _, err := unlock.Open(crypt.GenerateKey(), binding); err == nil {
		t.Fatal("the state file opened without the security key's PRF output")
	}
}

func TestSecurityKeyAddNeedsTheMasterPassword(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey("wrong password", "YubiKey", ""); !errors.Is(err, errUnlockPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "   ", ""); !errors.Is(err, errSecurityKeyNameRequired) {
		t.Fatalf("no name: %v", err)
	}
	if keys.touches != 0 || service.GetStatus().SecurityKeyCount != 0 {
		t.Fatalf("a refused add asked the key (%d touches) or kept it", keys.touches)
	}
	service.Lock()
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked add: %v", err)
	}
}

func TestSecurityKeyWithAPINAsksForItEveryTime(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	key := newFakeSecurityKey("123456")
	keys.connect(key)
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); !errors.Is(err, ErrSecurityKeyPINRequired) {
		t.Fatalf("add without the PIN: %v", err)
	}
	summary, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", "123456")
	if err != nil || !summary.IsUserVerified {
		t.Fatalf("add with the PIN: %+v %v", summary, err)
	}
	service.Lock()
	if _, err := service.UnlockWithSecurityKey(""); !errors.Is(err, ErrSecurityKeyPINRequired) {
		t.Fatalf("unlock without the PIN: %v", err)
	}
	if _, err := service.UnlockWithSecurityKey("000000"); !errors.Is(err, ErrSecurityKeyPINInvalid) {
		t.Fatalf("unlock with a wrong PIN: %v", err)
	}
	if !keys.lastRequest.Credentials[0].IsUserVerificationRequired && keys.lastRequest.RelyingPartyID != "" {
		t.Error("the request did not ask for the PIN")
	}
	if status, err := service.UnlockWithSecurityKey("123456"); err != nil || status.State != StateUnlocked {
		t.Fatalf("unlock with the PIN: %+v %v", status, err)
	}
	if !keys.lastRequest.Credentials[0].IsUserVerificationRequired {
		t.Error("the assertion did not require the PIN of a key added with it")
	}

	// A key added with its PIN never unlocks on a touch alone, even when the platform skipped the PIN.
	service.Lock()
	key.pin = ""
	if _, err := service.UnlockWithSecurityKey(""); err == nil || !strings.Contains(err.Error(), "did not check its PIN") {
		t.Fatalf("unlock without user verification: %v", err)
	}
	if service.GetStatus().State != StateLocked {
		t.Fatal("unlocked without the PIN")
	}
}

func TestSecurityKeyThatIsNotAddedFallsBackToThePassword(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	service.Lock()
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.UnlockWithSecurityKey(""); !errors.Is(err, ErrSecurityKeyNotEnrolled) {
		t.Fatalf("another key: %v", err)
	}
	keys.connect(nil)
	if _, err := service.UnlockWithSecurityKey(""); !errors.Is(err, ErrSecurityKeyNotConnected) {
		t.Fatalf("no key: %v", err)
	}
	if status := service.GetStatus(); status.SecurityKeyCount != 1 || !status.SecurityKeyReady {
		t.Fatalf("a failed unlock changed the keys: %+v", status)
	}
	if status, err := service.Unlock(securityKeyTestPassword); err != nil || status.State != StateUnlocked {
		t.Fatalf("password unlock: %+v %v", status, err)
	}
}

func TestSecurityKeyAnswerForAnotherRelyingPartyIsRefused(t *testing.T) {
	if _, err := checkAuthenticatorData(buildFakeAuthenticatorData("example.com", true), "hisar:unlock", false); !errors.Is(err, errSecurityKeyAnswerMismatch) {
		t.Errorf("another relying party: %v", err)
	}
	withoutTouch := buildFakeAuthenticatorData("hisar:unlock", false)
	withoutTouch[32] = 0
	if _, err := checkAuthenticatorData(withoutTouch, "hisar:unlock", false); err == nil {
		t.Error("accepted an answer without user presence")
	}
	if _, err := checkAuthenticatorData([]byte{1, 2, 3}, "hisar:unlock", false); err == nil {
		t.Error("accepted short authenticator data")
	}
}

func TestSecurityKeyCanBeCancelled(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	service.Lock()
	keys.mutex.Lock()
	keys.isBlocking = true
	keys.mutex.Unlock()
	result := make(chan error, 1)
	go func() {
		_, err := service.UnlockWithSecurityKey("")
		result <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		keys.mutex.Lock()
		touches := keys.touches
		keys.mutex.Unlock()
		if touches == 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	service.CancelSecurityKey()
	select {
	case err := <-result:
		if !errors.Is(err, ErrSecurityKeyCancelled) {
			t.Fatalf("cancelled unlock: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled check did not end")
	}
}

func TestSecurityKeyWaitsForTheMasterPasswordInterval(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	service.Lock()
	now := time.Now()
	service.mutex.Lock()
	service.config.Now = func() time.Time { return now.Add(15 * 24 * time.Hour) }
	service.mutex.Unlock()
	if status := service.GetStatus(); status.SecurityKeyReady {
		t.Fatalf("ready after the password interval: %+v", status)
	}
	if _, err := service.UnlockWithSecurityKey(""); !errors.Is(err, ErrSecurityKeyNotReady) {
		t.Fatalf("unlock after the password interval: %v", err)
	}
}

func TestSecurityKeysCanBeRenamedAndRemoved(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	primary, err := service.AddSecurityKey(securityKeyTestPassword, "Primary", "")
	if err != nil {
		t.Fatal(err)
	}
	backupKey := newFakeSecurityKey("")
	keys.connect(backupKey)
	backup, err := service.AddSecurityKey(securityKeyTestPassword, "Backup", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "Backup again", ""); !errors.Is(err, ErrSecurityKeyAlreadyAdded) {
		t.Fatalf("the same key twice: %v", err)
	}
	if renamed, err := service.RenameSecurityKey(backup.ID, "Drawer"); err != nil || renamed.Name != "Drawer" {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	if status, err := service.RemoveSecurityKey(primary.ID); err != nil || status.SecurityKeyCount != 1 {
		t.Fatalf("remove: %+v %v", status, err)
	}
	if _, err := service.RemoveSecurityKey(primary.ID); !errors.Is(err, errSecurityKeyNotFound) {
		t.Fatalf("remove twice: %v", err)
	}
	service.Lock()
	if status, err := service.UnlockWithSecurityKey(""); err != nil || status.State != StateUnlocked {
		t.Fatalf("the backup key: %+v %v", status, err)
	}
	listed, _ := service.ListSecurityKeys()
	if len(listed) != 1 || listed[0].Name != "Drawer" {
		t.Fatalf("listed: %+v", listed)
	}
	// Reloading the state file keeps the renamed key.
	reloaded, err := localstate.Load(service.config.StatePath)
	if err != nil || len(reloaded.SecurityKeys) != 1 || reloaded.SecurityKeys[0].Name != "Drawer" {
		t.Fatalf("saved: %+v %v", reloaded, err)
	}
}

// changeTestAccountUnlockKey makes the account's keyset open with a new account unlock key, as a committed master
// password change does on the server.
func changeTestAccountUnlockKey(t *testing.T, fixture unlockedTestService) []byte {
	t.Helper()
	accountUnlockKey := crypt.GenerateKey()
	fixture.service.mutex.Lock()
	encrypted, err := fixture.service.unlockedSession.Keyset.Encrypt(accountUnlockKey, fixture.accountID)
	fixture.service.mutex.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	fixture.apiServer.mutex.Lock()
	fixture.apiServer.account.EncKeyset = encrypted
	fixture.apiServer.mutex.Unlock()
	return accountUnlockKey
}

func TestMasterPasswordChangeKeepsSecurityKeysWithoutATouch(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	primary := newFakeSecurityKey("")
	keys.connect(primary)
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "Primary", ""); err != nil {
		t.Fatal(err)
	}
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "Forged", ""); err != nil {
		t.Fatal(err)
	}
	// A program that writes the state file puts a public key of its own into the second key's record: the reseal must
	// not seal the new account unlock key to it.
	forged, err := crypt.NewSecurityKeyUnlock(crypt.GenerateKey(), crypt.GenerateKey(), crypt.GenerateKey(), crypt.SecurityKeyBinding{})
	if err != nil {
		t.Fatal(err)
	}
	service.mutex.Lock()
	service.state.SecurityKeys[1].SealedPublicKey = forged.SealedPublicKey
	primaryID := service.state.SecurityKeys[0].ID
	service.mutex.Unlock()

	newAccountUnlockKey := changeTestAccountUnlockKey(t, fixture)
	touches := keys.touches
	if _, err := service.changeCredentials(securityKeyTestPassword, func(context.Context, *session.Session, []byte, crypt.SecretKey, session.StagePendingFactor) (*session.CredentialChange, error) {
		secretKey, err := service.config.SecretKeyStore.LoadSecretKey(fixture.accountID)
		return &session.CredentialChange{SecretKey: secretKey, AccountUnlockKey: bytes.Clone(newAccountUnlockKey)}, err
	}); err != nil {
		t.Fatal(err)
	}
	if keys.touches != touches {
		t.Error("the reseal asked the security keys")
	}
	listed, err := service.ListSecurityKeys()
	if err != nil || len(listed) != 1 || listed[0].ID != primaryID {
		t.Fatalf("after the change: %+v %v", listed, err)
	}

	service.Lock()
	keys.connect(primary)
	if status, err := service.UnlockWithSecurityKey(""); err != nil || status.State != StateUnlocked {
		t.Fatalf("unlock with the new account unlock key: %+v %v", status, err)
	}
}

func TestSecurityKeysWithAnOldAccountUnlockKeyAreDropped(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	// The master password changed on another device, which has not signed this one out yet.
	changeTestAccountUnlockKey(t, fixture)
	service.Lock()
	if _, err := service.UnlockWithSecurityKey(""); err == nil || !strings.Contains(err.Error(), "master password changed") {
		t.Fatalf("unlock with an old account unlock key: %v", err)
	}
	if status := service.GetStatus(); status.SecurityKeyCount != 0 || status.State != StateLocked {
		t.Fatalf("after the failed unlock: %+v", status)
	}
}

func TestSignOutForgetsSecurityKeys(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	keys.connect(newFakeSecurityKey(""))
	if _, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SignOut(); err != nil {
		t.Fatal(err)
	}
	if status := service.GetStatus(); status.SecurityKeyCount != 0 {
		t.Fatalf("after sign-out: %+v", status)
	}
	reloaded, err := localstate.Load(service.config.StatePath)
	if err != nil || len(reloaded.SecurityKeys) != 0 {
		t.Fatalf("saved after sign-out: %+v %v", reloaded.SecurityKeys, err)
	}
	if _, err := service.UnlockWithSecurityKey(""); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("unlock after sign-out: %v", err)
	}
}

func TestSecurityKeyErrorsNameTheCeremonyEnd(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := convertSecurityKeyError(cancelled, context.Canceled); !errors.Is(err, ErrSecurityKeyCancelled) {
		t.Errorf("cancelled: %v", err)
	}
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	if err := convertSecurityKeyError(expired, context.DeadlineExceeded); !errors.Is(err, ErrSecurityKeyTimedOut) {
		t.Errorf("timed out: %v", err)
	}
	if !slices.Contains([]error{ErrSecurityKeyPINRequired}, convertSecurityKeyError(context.Background(), ErrSecurityKeyPINRequired)) {
		t.Error("a platform error was changed")
	}
}
