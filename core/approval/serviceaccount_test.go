package approval

import (
	"errors"
	"testing"
)

const testServiceAccountID = "0190a1b2-c3d4-4e5f-8a6b-7c8d9e0f1a2b"

func createServiceAccountRequest() Request {
	return NewRequest(testServiceAccountID, "service account", Description{
		Kind: KindServiceAccount, Purpose: "sign in to read secrets", Host: "203.0.113.7",
		ServiceAccountID: testServiceAccountID, VaultIDs: []string{"vault-1"}, Context: "GitHub Actions",
	}, testNow, MaximumLifetime)
}

func TestServiceAccountRequestMustNameItsServiceAccountAsRequester(t *testing.T) {
	keyset := createTestKeyset(t)
	request := createServiceAccountRequest()
	if _, err := SealRequestToKey(keyset.GetKEMPublicKey(), testAccountID, request); err != nil {
		t.Fatal(err)
	}
	request.RequesterDeviceID = macDeviceID
	if _, err := SealRequestToKey(keyset.GetKEMPublicKey(), testAccountID, request); !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("a service-account request from a device: %v", err)
	}
	request = createServiceAccountRequest()
	request.ServiceAccountID = ""
	if _, err := SealRequestToKey(keyset.GetKEMPublicKey(), testAccountID, request); !errors.Is(err, ErrInvalidRequest) {
		t.Errorf("a service-account request without its service account: %v", err)
	}
}

func TestServerVerifiesTheClearAnswerOfAServiceAccountRequest(t *testing.T) {
	keyset := createTestKeyset(t)
	request := createServiceAccountRequest()
	sealedRequest, err := SealRequestToKey(keyset.GetKEMPublicKey(), testAccountID, request)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := OpenRequest(keyset, testAccountID, request.RequestID, sealedRequest, phoneDeviceID, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if opened.ServiceAccountID != testServiceAccountID || len(opened.VaultIDs) != 1 || opened.Context != "GitHub Actions" {
		t.Fatalf("opened: %+v", opened)
	}
	_, answer, err := CreateAnswerWithClearCopy(keyset, testAccountID, sealedRequest, opened, DecisionApprove, false, phoneDeviceID, "iPhone", testNow)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := VerifyClearAnswer(keyset.GetSigningPublicKey(), testAccountID, request.RequestID, sealedRequest, answer)
	if err != nil || decision != DecisionApprove {
		t.Fatalf("a valid answer: %q %v", decision, err)
	}

	otherRequest := createServiceAccountRequest()
	otherSealed, err := SealRequestToKey(keyset.GetKEMPublicKey(), testAccountID, otherRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyClearAnswer(keyset.GetSigningPublicKey(), testAccountID, otherRequest.RequestID, otherSealed, answer); err == nil {
		t.Error("an answer approved another request")
	}
	flipped := answer
	flipped.Decision = DecisionDeny
	if _, err := VerifyClearAnswer(keyset.GetSigningPublicKey(), testAccountID, request.RequestID, sealedRequest, flipped); err == nil {
		t.Error("a changed decision verified")
	}
	if _, err := VerifyClearAnswer(createTestKeyset(t).GetSigningPublicKey(), testAccountID, request.RequestID, sealedRequest, answer); err == nil {
		t.Error("another account's key verified the answer")
	}
	if _, err := VerifyClearAnswer(keyset.GetSigningPublicKey(), "OTHER1", request.RequestID, sealedRequest, answer); err == nil {
		t.Error("the answer verified for another account")
	}
}

// A Mac's command-line request to create a service account or give it a vault carries what the token will read in its
// purpose and warning, which every phone shows (docs/docs/security/service-accounts.md); the phone opens them unchanged and never offers to remember it.
func TestServiceAccountChangeRequestReachesThePhoneDescribed(t *testing.T) {
	keyset := createTestKeyset(t)
	purpose := "create the service account “GitHub deploy” that expires in 90 days"
	warning := "Its token can read every vault you give it, without you, until it expires or is deleted. Its sign-ins don't wait for your approval."
	request := NewRequest(macDeviceID, "Alper's MacBook Pro", Description{Kind: KindCommandLine, AppName: "hisar in Terminal", Purpose: purpose, AppWarning: warning, TerminalName: "ttys003"}, testNow, MaximumLifetime)
	sealedRequest, err := SealRequest(keyset, testAccountID, request)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := OpenRequest(keyset, testAccountID, request.RequestID, sealedRequest, phoneDeviceID, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if opened.Purpose != purpose || opened.AppWarning != warning || opened.RememberLabel != "" || opened.CommandLine != "" {
		t.Errorf("opened %+v", opened.Description)
	}
}
