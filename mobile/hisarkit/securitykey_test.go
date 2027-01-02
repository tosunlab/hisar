package hisarkit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/app"
)

// fakeSecurityKeyAuthenticator is the Swift side as hisarkit sees it: JSON in, JSON or a coded error out.
type fakeSecurityKeyAuthenticator struct {
	lastRequest string
	answerError error
	cancels     int
}

func (authenticator *fakeSecurityKeyAuthenticator) IsAvailable() bool         { return true }
func (authenticator *fakeSecurityKeyAuthenticator) GetRelyingPartyID() string { return "tryhisar.com" }
func (authenticator *fakeSecurityKeyAuthenticator) Cancel()                   { authenticator.cancels++ }

func (authenticator *fakeSecurityKeyAuthenticator) CreateCredential(requestJSON string) (string, error) {
	authenticator.lastRequest = requestJSON
	return "", authenticator.answerError
}

func (authenticator *fakeSecurityKeyAuthenticator) GetAssertion(requestJSON string) (string, error) {
	authenticator.lastRequest = requestJSON
	return "", authenticator.answerError
}

func TestSecurityKeyUnlockAsksTheiPhoneWithTheAddedCredential(t *testing.T) {
	stateDirectory := t.TempDir()
	state, _ := json.Marshal(map[string]any{
		"server": "https://hisar.example", "email": "a@example.com", "accountId": "ABC123", "token": "token", "deviceId": "phone-1",
		"lastPasswordUnlockAt": time.Now().UTC(),
		"securityKeys": []map[string]any{{
			"id": "k1", "name": "YubiKey 5C NFC", "rpId": "tryhisar.com", "credentialId": []byte("credential"), "prfSalt": bytes.Repeat([]byte{7}, 32),
			"userVerified": true, "sealedSeed": []byte("s"), "sealedPublicKey": []byte("p"), "sealedUnlockKey": []byte("u"), "addedAt": time.Now().UTC(),
		}},
	})
	os.WriteFile(filepath.Join(stateDirectory, "hisar.json"), state, 0o600)
	hisar, err := New(stateDirectory, "Test phone", createMemorySecretKeyStore(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if current := decodeJSON[app.Status](t)(hisar.Status(), nil); current.SecurityKeyAvailable || current.SecurityKeyCount != 1 {
		t.Fatalf("before the authenticator: %+v", current)
	}
	authenticator := &fakeSecurityKeyAuthenticator{answerError: errors.New("cancelled: The security key check was cancelled.")}
	hisar.SetSecurityKeyAuthenticator(authenticator)
	if current := decodeJSON[app.Status](t)(hisar.Status(), nil); !current.SecurityKeyAvailable || !current.SecurityKeyReady {
		t.Fatalf("with the authenticator: %+v", current)
	}

	if _, err := hisar.UnlockWithSecurityKey(); err == nil || err.Error() != "security-key-cancelled: the security key check was cancelled" {
		t.Fatalf("cancelled unlock: %v", err)
	}
	var request app.SecurityKeyAssertionRequest
	if err := json.Unmarshal([]byte(authenticator.lastRequest), &request); err != nil {
		t.Fatal(err)
	}
	if request.RelyingPartyID != "tryhisar.com" || len(request.Credentials) != 1 || string(request.Credentials[0].CredentialID) != "credential" ||
		!bytes.Equal(request.Credentials[0].PRFSalt, bytes.Repeat([]byte{7}, 32)) || !request.Credentials[0].IsUserVerificationRequired {
		t.Fatalf("request: %s", authenticator.lastRequest)
	}

	for message, expected := range map[string]error{
		"not-enrolled: This security key isn't added.": app.ErrSecurityKeyNotEnrolled,
		"unsupported: This key has no PRF.":            app.ErrSecurityKeyUnsupported,
		"already-added: This security key is added.":   app.ErrSecurityKeyAlreadyAdded,
	} {
		if err := convertSecurityKeyError(errors.New(message)); !errors.Is(err, expected) {
			t.Errorf("%q: %v", message, err)
		}
	}
	if err := convertSecurityKeyError(errors.New("The operation couldn't be completed.")); err.Error() != "The operation couldn't be completed." {
		t.Errorf("another error was changed: %v", err)
	}
}

// The iPhone's approval check passes the challenge and no PRF input to Swift; an answer without a signature is refused.
func TestSecurityKeyApprovalOnTheiPhoneSendsTheChallenge(t *testing.T) {
	fake := &fakeSecurityKeyAuthenticator{}
	adapter := securityKeyAdapter{authenticator: fake}
	_, err := adapter.GetAssertion(t.Context(), app.SecurityKeyAssertionRequest{
		RelyingPartyID: "tryhisar.com", Challenge: []byte("challenge"),
		Credentials: []app.SecurityKeyCredentialInput{{CredentialID: []byte("credential")}},
	})
	if err == nil {
		t.Error("an empty answer was accepted")
	}
	var request struct {
		Challenge   []byte           `json:"challenge"`
		Credentials []map[string]any `json:"credentials"`
	}
	if err := json.Unmarshal([]byte(fake.lastRequest), &request); err != nil || string(request.Challenge) != "challenge" {
		t.Fatalf("request = %s, %v", fake.lastRequest, err)
	}
	if _, hasSalt := request.Credentials[0]["prfSalt"]; hasSalt {
		t.Errorf("an approval asked for the PRF: %s", fake.lastRequest)
	}
}
