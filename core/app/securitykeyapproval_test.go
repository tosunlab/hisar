package app

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/tryhisar/hisar/core/crypt"
)

// replayingSecurityKeys answers every assertion with the one it recorded first: a key answer for another request.
type replayingSecurityKeys struct {
	*fakeSecurityKeys
	recorded *SecurityKeyAssertion
}

func (keys *replayingSecurityKeys) GetAssertion(ctx context.Context, request SecurityKeyAssertionRequest) (SecurityKeyAssertion, error) {
	if keys.recorded != nil {
		return *keys.recorded, nil
	}
	assertion, err := keys.fakeSecurityKeys.GetAssertion(ctx, request)
	if err == nil {
		keys.recorded = &assertion
	}
	return assertion, err
}

func addApprovingSecurityKey(t *testing.T, service *Service, keys *fakeSecurityKeys, pin string) *fakeSecurityKey {
	t.Helper()
	key := newFakeSecurityKey(pin)
	keys.connect(key)
	summary, err := service.AddSecurityKey(securityKeyTestPassword, "YubiKey", pin)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.CanApprove {
		t.Fatalf("a new key cannot approve: %+v", summary)
	}
	return key
}

func getSecurityKeyReason(err error) string {
	var reasoned SecurityKeyApprovalError
	if errors.As(err, &reasoned) {
		return reasoned.Reason
	}
	return ""
}

func TestSecurityKeyApprovalSignsTheRequestsChallenge(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	unlocker := NewApprovalUnlocker(service, nil)
	if !unlocker.IsSecurityKeyApprovalReady() || !service.GetStatus().SecurityKeyApprovalReady {
		t.Fatal("an added key is not ready to approve")
	}
	touches := keys.touches
	if err := unlocker.ConfirmWithSecurityKey("request-1", `allow "iTerm2" to push to github.com`, ""); err != nil {
		t.Fatal(err)
	}
	if keys.touches != touches+1 {
		t.Errorf("touches = %d, want one more than %d", keys.touches, touches)
	}
	service.mutex.Lock()
	expected := crypt.BuildSecurityKeyApprovalChallenge(service.state.AccountID, "device-1", "request-1", `allow "iTerm2" to push to github.com`)
	service.mutex.Unlock()
	if !bytes.Equal(keys.lastRequest.Challenge, expected) {
		t.Errorf("challenge = %x, want %x", keys.lastRequest.Challenge, expected)
	}
	// An approval needs only the signature: an unlocked Hisar asks for no PRF output.
	for _, credential := range keys.lastRequest.Credentials {
		if len(credential.PRFSalt) != 0 {
			t.Error("an approval of an unlocked Hisar asked for the PRF")
		}
	}
}

func TestSecurityKeyApprovalRefusesAnAnswerForAnotherRequest(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	replaying := &replayingSecurityKeys{fakeSecurityKeys: keys}
	SetSecurityKeyAuthenticator(service, replaying)
	unlocker := NewApprovalUnlocker(service, nil)
	if err := unlocker.ConfirmWithSecurityKey("request-1", "allow git to push", ""); err != nil {
		t.Fatal(err)
	}
	if err := unlocker.ConfirmWithSecurityKey("request-2", "allow git to push", ""); !errors.Is(err, errSecurityKeyAnswerMismatch) {
		t.Errorf("a replayed answer approved another request: %v", err)
	}
	// The same request with another description (a changed duration or login) is another approval too.
	replaying.recorded = nil
	if err := unlocker.ConfirmWithSecurityKey("request-3", "allow Claude Code to sign in for 1 hour", ""); err != nil {
		t.Fatal(err)
	}
	if err := unlocker.ConfirmWithSecurityKey("request-3", "allow Claude Code to sign in always", ""); !errors.Is(err, errSecurityKeyAnswerMismatch) {
		t.Errorf("an answer approved another choice: %v", err)
	}
}

func TestSecurityKeyApprovalRefusesForgedAnswers(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	challenge := []byte("0123456789abcdef0123456789abcdef")
	var assertion SecurityKeyAssertion
	var err error
	service.mutex.Lock()
	request := SecurityKeyAssertionRequest{RelyingPartyID: "hisar:unlock", Challenge: challenge}
	request.Credentials = append(request.Credentials, SecurityKeyCredentialInput{CredentialID: service.state.SecurityKeys[0].CredentialID})
	service.mutex.Unlock()
	if assertion, err = keys.GetAssertion(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	check := func(name string, answer SecurityKeyAssertion, expected error) {
		t.Helper()
		service.mutex.Lock()
		defer service.mutex.Unlock()
		if err := service.verifySecurityKeyApproval(challenge, answer); !errors.Is(err, expected) {
			t.Errorf("%s: %v, want %v", name, err, expected)
		}
	}
	check("the answer", assertion, nil)

	forged := assertion
	forged.Signature = bytes.Clone(assertion.Signature)
	forged.Signature[len(forged.Signature)-1] ^= 1
	check("a changed signature", forged, errSecurityKeyAnswerMismatch)

	forged = assertion
	forged.ClientDataJSON = BuildApprovalClientDataJSON([]byte("another challenge, 32 bytes long"), "hisar:unlock")
	check("other client data", forged, errSecurityKeyAnswerMismatch)

	forged = assertion
	forged.ClientDataJSON = bytes.Replace(assertion.ClientDataJSON, []byte("webauthn.get"), []byte("webauthn.create"), 1)
	check("a creation's client data", forged, errSecurityKeyAnswerMismatch)

	forged = assertion
	forged.CredentialID = []byte("a credential of no added key")
	check("an unknown credential", forged, errSecurityKeyApprovalRemoved)

	// A public key a writer of the state file put in does not open with K_user.
	service.mutex.Lock()
	saved := service.state.SecurityKeys[0].SealedCredentialPublicKey
	attacker, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	attackerPublicKey, _ := attacker.PublicKey.Bytes()
	binding := buildSecurityKeyBinding(service.state.AccountID, service.state.DeviceID, service.state.SecurityKeys[0].CredentialID)
	service.state.SecurityKeys[0].SealedCredentialPublicKey, err = crypt.SealSecurityKeyCredentialPublicKey(crypt.GenerateKey(), attackerPublicKey, binding)
	service.mutex.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	check("a substituted public key", assertion, errSecurityKeyCannotApprove)
	service.mutex.Lock()
	service.state.SecurityKeys[0].SealedCredentialPublicKey = saved
	service.mutex.Unlock()
}

func TestSecurityKeyApprovalFollowsThePINRule(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	key := addApprovingSecurityKey(t, service, keys, "123456")
	unlocker := NewApprovalUnlocker(service, nil)
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", ""); getSecurityKeyReason(err) != SecurityKeyReasonPIN {
		t.Fatalf("without the PIN: %v", err)
	}
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", "000000"); getSecurityKeyReason(err) != SecurityKeyReasonPIN {
		t.Fatalf("a wrong PIN: %v", err)
	}
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", "123456"); err != nil {
		t.Fatal(err)
	}
	// The key was added with its PIN, so an answer without user verification approves nothing.
	key.pin = ""
	if err := unlocker.ConfirmWithSecurityKey("request-2", "approve", ""); err == nil || !bytes.Contains([]byte(err.Error()), []byte("PIN")) {
		t.Errorf("an answer without the PIN approved: %v", err)
	}
}

func TestSecurityKeyApprovalWithoutAKeyConnectedOrAdded(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	unlocker := NewApprovalUnlocker(service, nil)
	if unlocker.IsSecurityKeyApprovalReady() {
		t.Error("ready to approve without a key")
	}
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", ""); !errors.Is(err, errSecurityKeyApprovalNotReady) {
		t.Errorf("without a key: %v", err)
	}
	addApprovingSecurityKey(t, service, keys, "")
	keys.connect(nil)
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", ""); getSecurityKeyReason(err) != SecurityKeyReasonMissing {
		t.Errorf("without a key connected: %v", err)
	}
	keys.connect(newFakeSecurityKey(""))
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", ""); getSecurityKeyReason(err) != SecurityKeyReasonMissing {
		t.Errorf("with another key connected: %v", err)
	}
}

func TestRemovedSecurityKeyApprovesNothing(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	preference := NewApprovalPreference(service)
	if err := preference.SetApprovalMethod(ApprovalMethodSecurityKey); err != nil {
		t.Fatal(err)
	}
	// An answer that arrives after the key was removed is refused.
	service.mutex.Lock()
	credentialID, id := service.state.SecurityKeys[0].CredentialID, service.state.SecurityKeys[0].ID
	service.mutex.Unlock()
	challenge := []byte("0123456789abcdef0123456789abcdef")
	assertion, err := keys.GetAssertion(context.Background(), SecurityKeyAssertionRequest{
		RelyingPartyID: "hisar:unlock", Challenge: challenge, Credentials: []SecurityKeyCredentialInput{{CredentialID: credentialID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RemoveSecurityKey(id); err != nil {
		t.Fatal(err)
	}
	service.mutex.Lock()
	err = service.verifySecurityKeyApproval(challenge, assertion)
	service.mutex.Unlock()
	if !errors.Is(err, errSecurityKeyApprovalRemoved) {
		t.Errorf("a removed key's answer: %v", err)
	}
	if err := NewApprovalUnlocker(service, nil).ConfirmWithSecurityKey("request-1", "approve", ""); !errors.Is(err, errSecurityKeyApprovalNotReady) {
		t.Errorf("after removing the key: %v", err)
	}
	// Without a key that approves, approvals go back to the default method.
	if method := preference.GetApprovalMethod(); method != ApprovalMethodDefault {
		t.Errorf("method = %q", method)
	}
	service.mutex.Lock()
	stored := service.state.ApprovalMethod
	service.mutex.Unlock()
	if stored != ApprovalMethodDefault {
		t.Errorf("stored method = %q", stored)
	}
}

func TestSecurityKeyAddedBeforeApprovalsOnlyUnlocks(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	service.mutex.Lock()
	service.state.SecurityKeys[0].SealedCredentialPublicKey = nil
	service.mutex.Unlock()
	listed, err := service.ListSecurityKeys()
	if err != nil || len(listed) != 1 || listed[0].CanApprove {
		t.Fatalf("listed: %+v %v", listed, err)
	}
	preference := NewApprovalPreference(service)
	if preference.IsSecurityKeyApprovalAvailable() {
		t.Error("a key without a public key is offered for approvals")
	}
	if err := preference.SetApprovalMethod(ApprovalMethodEither); !errors.Is(err, errSecurityKeyApprovalNotReady) {
		t.Errorf("set the method without an approving key: %v", err)
	}
	if err := NewApprovalUnlocker(service, nil).ConfirmWithSecurityKey("request-1", "approve", ""); !errors.Is(err, errSecurityKeyApprovalNotReady) {
		t.Errorf("approved with a key that has no public key: %v", err)
	}
	service.Lock()
	if _, err := service.UnlockWithSecurityKey(""); err != nil {
		t.Errorf("the key no longer unlocks: %v", err)
	}
}

func TestSecurityKeyApprovalUnlocksWithTheSameTouch(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	service.Lock()
	unlocks := 0
	unlocker := NewApprovalUnlocker(service, func() { unlocks++ })
	if !unlocker.IsSecurityKeyApprovalReady() {
		t.Fatal("not ready to unlock and approve")
	}
	touches := keys.touches
	if err := unlocker.ConfirmWithSecurityKey("request-1", "approve", ""); err != nil {
		t.Fatal(err)
	}
	if service.GetStatus().State != StateUnlocked || unlocks != 1 || keys.touches != touches+1 {
		t.Fatalf("state %s, %d unlocks, %d touches", service.GetStatus().State, unlocks, keys.touches-touches)
	}
	if keys.lastRequest.Challenge == nil || len(keys.lastRequest.Credentials[0].PRFSalt) == 0 {
		t.Error("the unlock did not carry both the PRF input and the challenge")
	}
}

func TestApprovalMethodChoices(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	preference := NewApprovalPreference(service)
	if err := preference.SetApprovalMethod(ApprovalMethodSecurityKey); !errors.Is(err, errSecurityKeyApprovalNotReady) {
		t.Errorf("without a key: %v", err)
	}
	addApprovingSecurityKey(t, service, keys, "")
	for _, method := range []string{ApprovalMethodSecurityKey, ApprovalMethodEither, ApprovalMethodDefault} {
		if err := preference.SetApprovalMethod(method); err != nil {
			t.Fatal(err)
		}
		if got := NewApprovalUnlocker(service, nil).GetApprovalMethod(); got != method {
			t.Errorf("method = %q, want %q", got, method)
		}
	}
	if err := preference.SetApprovalMethod("click"); !errors.Is(err, errApprovalMethodUnknown) {
		t.Errorf("an unknown method: %v", err)
	}
}

func TestPhoneApprovalWithSecurityKey(t *testing.T) {
	fixture, keys := createSecurityKeyTestService(t)
	service := fixture.service
	addApprovingSecurityKey(t, service, keys, "")
	if err := ConfirmPhoneApprovalWithSecurityKey(service, "phone-request"); err != nil {
		t.Fatal(err)
	}
	service.mutex.Lock()
	expected := crypt.BuildSecurityKeyApprovalChallenge(service.state.AccountID, "device-1", "phone-request", "approve this request from your Mac")
	service.mutex.Unlock()
	if !bytes.Equal(keys.lastRequest.Challenge, expected) {
		t.Error("the phone's check does not sign its request")
	}
	service.Lock()
	if err := ConfirmPhoneApprovalWithSecurityKey(service, "phone-request"); !errors.Is(err, ErrLocked) {
		t.Errorf("a locked phone approved: %v", err)
	}
}
