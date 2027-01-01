package agent

import (
	"context"
	"testing"

	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/clisocket"
)

// A service account creation or grant says what its token will read without the user, on the Mac and on the phone,
// whose purpose sentence and warning older phones show too, and is never remembered.
func TestServiceAccountApprovalSaysWhatTheTokenReads(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		description clisocket.ServiceAccountDescription
		wantAction  string
		wantWarning string
	}{
		{
			"create",
			clisocket.ServiceAccountDescription{IsCreating: true, Name: "GitHub deploy", LifetimeDays: 90},
			"create the service account “GitHub deploy” that expires in 90 days",
			"Its token can read every vault you give it, without you, until it expires or is deleted. Its sign-ins don't wait for your approval.",
		},
		{
			"create requiring approval",
			clisocket.ServiceAccountDescription{IsCreating: true, Name: "GitHub deploy", LifetimeDays: 1, IsApprovalRequired: true},
			"create the service account “GitHub deploy” that expires in 1 day",
			"Its token can read every vault you give it, without you, until it expires or is deleted. Each of its sign-ins waits for your approval.",
		},
		{
			"grant",
			clisocket.ServiceAccountDescription{Name: "GitHub deploy", VaultName: "Staging"},
			"give the service account “GitHub deploy” the vault “Staging”",
			"Its token can then read Staging without you until it expires or is deleted. Its sign-ins don't wait for your approval.",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			biometric := &fakeBiometric{isAvailable: true}
			emitter := createFakeEmitter()
			approver := createCommandLineApprover(biometric, emitter, &fakeUnlocker{}, 0)
			request := createCommandLineRequest()
			description := testCase.description
			request.ServiceAccount = &description
			resultChannel := make(chan error, 1)
			go func() { resultChannel <- approver.ApproveCommandLine(context.Background(), request) }()
			event := waitForApprovalEvent(t, emitter)
			if event.Action != testCase.wantAction || event.Warning != testCase.wantWarning || event.CommandLine != "" || event.IsRememberable {
				t.Errorf("event = %+v", event)
			}
			phone := approver.buildCommandLinePhoneDescription(event)
			if phone.Kind != approval.KindCommandLine || phone.Purpose != testCase.wantAction || phone.AppWarning != testCase.wantWarning ||
				phone.RememberLabel != "" || phone.CommandLine != "" || len(phone.Secrets) != 0 {
				t.Errorf("phone description = %+v", phone)
			}
			approver.Respond(event.RequestID, true, false)
			if err := waitForCommandLineResult(t, resultChannel); err != nil {
				t.Fatal(err)
			}
			if reasons := biometric.listReasons(); len(reasons) != 1 || reasons[0] != `allow "hisar" in Terminal to `+testCase.wantAction {
				t.Errorf("Touch ID reasons = %q", reasons)
			}
		})
	}
}
