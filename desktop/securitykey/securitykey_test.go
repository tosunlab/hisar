package securitykey

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/passkey"
)

func transformSalt(salt []byte) []byte { return passkey.TransformPRFSalt(salt) }

func newTestKeys(devices ...*softwareKey) (*Keys, *atomic.Int32) {
	touches := &atomic.Int32{}
	keys := &Keys{
		openDevices: func() ([]device, error) {
			opened := []device{}
			for _, device := range devices {
				opened = append(opened, device)
			}
			return opened, nil
		},
		onTouchNeeded: func() { touches.Add(1) },
	}
	return keys, touches
}

func addTestCredential(t *testing.T, keys *Keys, pin string) (app.SecurityKeyCredential, []byte) {
	t.Helper()
	salt := randomBytes(32)
	credential, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{
		RelyingPartyID: RelyingPartyID, UserID: randomBytes(16), UserName: "a@example.com", PRFSalt: salt, PIN: pin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return credential, salt
}

func TestCredentialWithHMACSecretOnAKeyWithoutAPIN(t *testing.T) {
	for _, protocol := range []int{1, 2} {
		key := newSoftwareKey("", protocol)
		keys, _ := newTestKeys(key)
		credential, salt := addTestCredential(t, keys, "")
		if credential.AuthenticatorData[32]&0x04 != 0 {
			t.Error("a key without a PIN verified the user")
		}
		assertion, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{
			RelyingPartyID: RelyingPartyID,
			Credentials:    []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}},
		})
		if err != nil {
			t.Fatalf("protocol %d: %v", protocol, err)
		}
		if !bytes.Equal(assertion.CredentialID, credential.CredentialID) || !bytes.Equal(assertion.PRFOutput, key.expectedPRF(credential.CredentialID, salt, false)) {
			t.Fatalf("protocol %d: the PRF output is not the WebAuthn PRF of the salt", protocol)
		}
		again, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{
			RelyingPartyID: RelyingPartyID,
			Credentials:    []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}},
		})
		if err != nil || !bytes.Equal(again.PRFOutput, assertion.PRFOutput) {
			t.Fatalf("protocol %d: a second assertion gave another output: %v", protocol, err)
		}
	}
}

func TestKeyWithAPINNeedsItForEveryCeremony(t *testing.T) {
	for _, protocol := range []int{1, 2} {
		key := newSoftwareKey("4321", protocol)
		keys, _ := newTestKeys(key)
		if _, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{RelyingPartyID: RelyingPartyID, UserID: randomBytes(16)}); !errors.Is(err, app.ErrSecurityKeyPINRequired) {
			t.Fatalf("protocol %d without the PIN: %v", protocol, err)
		}
		if _, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{RelyingPartyID: RelyingPartyID, UserID: randomBytes(16), PIN: "0000"}); !errors.Is(err, app.ErrSecurityKeyPINInvalid) || !strings.Contains(err.Error(), "7 tries left") {
			t.Fatalf("protocol %d with a wrong PIN: %v", protocol, err)
		}
		credential, salt := addTestCredential(t, keys, "4321")
		if credential.AuthenticatorData[32]&0x04 == 0 {
			t.Fatal("the PIN did not verify the user")
		}
		input := app.SecurityKeyCredentialInput{CredentialID: credential.CredentialID, PRFSalt: salt, IsUserVerificationRequired: true}
		if _, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{input}}); !errors.Is(err, app.ErrSecurityKeyPINRequired) {
			t.Fatalf("assertion without the PIN: %v", err)
		}
		assertion, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{input}, PIN: "4321"})
		if err != nil {
			t.Fatal(err)
		}
		if assertion.AuthenticatorData[32]&0x04 == 0 || !bytes.Equal(assertion.PRFOutput, key.expectedPRF(credential.CredentialID, salt, true)) {
			t.Fatal("the assertion did not use the PIN's PRF secret")
		}
	}
}

func TestTheConnectedKeyWithTheCredentialAnswers(t *testing.T) {
	first, second := newSoftwareKey(""), newSoftwareKey("")
	secondKeys, _ := newTestKeys(second)
	credential, salt := addTestCredential(t, secondKeys, "")
	keys, _ := newTestKeys(first, second)
	other := randomBytes(48)
	assertion, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{
		RelyingPartyID: RelyingPartyID,
		Credentials: []app.SecurityKeyCredentialInput{
			{CredentialID: other, PRFSalt: randomBytes(32)},
			{CredentialID: credential.CredentialID, PRFSalt: salt},
		},
	})
	if err != nil || !bytes.Equal(assertion.CredentialID, credential.CredentialID) {
		t.Fatalf("assertion: %v", err)
	}
	if _, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{RelyingPartyID: RelyingPartyID, UserID: randomBytes(16)}); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("adding with two keys connected: %v", err)
	}

	lone, _ := newTestKeys(first)
	if _, err := lone.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}}}); !errors.Is(err, app.ErrSecurityKeyNotEnrolled) {
		t.Fatalf("a key without the credential: %v", err)
	}
	none, _ := newTestKeys()
	if _, err := none.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID}); !errors.Is(err, app.ErrSecurityKeyNotConnected) {
		t.Fatalf("no key: %v", err)
	}
	// Another relying party's credential is not this one.
	if _, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: "ssh:", Credentials: []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}}}); !errors.Is(err, app.ErrSecurityKeyNotEnrolled) {
		t.Fatalf("another relying party: %v", err)
	}
}

func TestExcludedCredentialIsAlreadyAdded(t *testing.T) {
	key := newSoftwareKey("")
	keys, _ := newTestKeys(key)
	credential, _ := addTestCredential(t, keys, "")
	_, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{RelyingPartyID: RelyingPartyID, UserID: randomBytes(16), ExcludeCredentialIDs: [][]byte{credential.CredentialID}})
	if !errors.Is(err, app.ErrSecurityKeyAlreadyAdded) {
		t.Fatalf("the same key again: %v", err)
	}
}

func TestKeyWithoutHMACSecretIsRefused(t *testing.T) {
	key := newSoftwareKey("")
	key.noHMACSecret = true
	keys, _ := newTestKeys(key)
	if _, err := keys.CreateCredential(context.Background(), app.SecurityKeyCreationRequest{RelyingPartyID: RelyingPartyID, UserID: randomBytes(16)}); !errors.Is(err, app.ErrSecurityKeyUnsupported) {
		t.Fatalf("a key without hmac-secret: %v", err)
	}
}

func TestWaitingForATouchCanBeCancelled(t *testing.T) {
	key := newSoftwareKey("")
	keys, touches := newTestKeys(key)
	credential, salt := addTestCredential(t, keys, "")
	key.mutex.Lock()
	key.isTouchHeld = true
	key.mutex.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := keys.GetAssertion(ctx, app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}}})
		result <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for touches.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if touches.Load() != 1 {
		t.Fatal("the key's wait for a touch was not reported")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, app.ErrSecurityKeyCancelled) && !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled assertion did not end")
	}
}

func TestTouchAfterKeepalivesAnswers(t *testing.T) {
	key := newSoftwareKey("")
	keys, touches := newTestKeys(key)
	credential, salt := addTestCredential(t, keys, "")
	key.mutex.Lock()
	key.isTouchHeld = true
	key.mutex.Unlock()
	go func() {
		for touches.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(20 * time.Millisecond)
		key.touch()
	}()
	assertion, err := keys.GetAssertion(context.Background(), app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{{CredentialID: credential.CredentialID, PRFSalt: salt}}})
	if err != nil || len(assertion.PRFOutput) != 32 {
		t.Fatalf("after the touch: %v", err)
	}
}

func TestFIDODescriptorIsRecognized(t *testing.T) {
	fido := []byte{0x06, 0xd0, 0xf1, 0x09, 0x01, 0xa1, 0x01}
	keyboard := []byte{0x05, 0x01, 0x09, 0x06, 0xa1, 0x01}
	if !isFIDODescriptor(fido) || isFIDODescriptor(keyboard) || isFIDODescriptor([]byte{0x06, 0xd0}) || isFIDODescriptor(nil) {
		t.Error("misread a report descriptor")
	}
}

func TestLongMessagesSpanContinuationReports(t *testing.T) {
	key := newSoftwareKey("")
	channel, err := openChannel(key)
	if err != nil {
		t.Fatal(err)
	}
	payload := randomBytes(300)
	if err := channel.send(commandPing, payload); err != nil {
		t.Fatal(err)
	}
	key.mutex.Lock()
	received := key.incoming
	key.mutex.Unlock()
	if !bytes.Equal(received, payload) {
		t.Fatal("the key did not receive the whole message")
	}
}

// An approval's assertion signs client data around its challenge, without hmac-secret, and the signature verifies with
// the public key of the creation's attested credential data, with and without the PIN.
func TestApprovalAssertionSignsTheChallenge(t *testing.T) {
	for _, pin := range []string{"", "4321"} {
		key := newSoftwareKey(pin)
		keys, _ := newTestKeys(key)
		credential, _ := addTestCredential(t, keys, pin)
		challenge := randomBytes(32)
		input := app.SecurityKeyCredentialInput{CredentialID: credential.CredentialID, IsUserVerificationRequired: pin != ""}
		request := app.SecurityKeyAssertionRequest{RelyingPartyID: RelyingPartyID, Credentials: []app.SecurityKeyCredentialInput{input}, Challenge: challenge}
		if pin != "" {
			if _, err := keys.GetAssertion(context.Background(), request); !errors.Is(err, app.ErrSecurityKeyPINRequired) {
				t.Fatalf("an approval without the PIN: %v", err)
			}
			request.PIN = pin
		}
		assertion, err := keys.GetAssertion(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		if len(assertion.PRFOutput) != 0 || assertion.AuthenticatorData[32]&authenticatorFlagExtensionData != 0 {
			t.Error("an approval evaluated hmac-secret")
		}
		if (assertion.AuthenticatorData[32]&0x04 != 0) != (pin != "") {
			t.Errorf("user verification flag with PIN %q: %x", pin, assertion.AuthenticatorData[32])
		}
		if !bytes.Contains(assertion.ClientDataJSON, []byte("\"type\":\"webauthn.get\"")) {
			t.Errorf("client data: %s", assertion.ClientDataJSON)
		}
		clientDataHash := sha256.Sum256(assertion.ClientDataJSON)
		if err := crypt.VerifySecurityKeySignature(key.publicKey(credential.CredentialID), assertion.AuthenticatorData, clientDataHash[:], assertion.Signature); err != nil {
			t.Errorf("the signature does not verify: %v", err)
		}
		other := sha256.Sum256(app.BuildApprovalClientDataJSON(randomBytes(32), RelyingPartyID))
		if err := crypt.VerifySecurityKeySignature(key.publicKey(credential.CredentialID), assertion.AuthenticatorData, other[:], assertion.Signature); err == nil {
			t.Error("the signature verifies for another challenge")
		}
	}
}
