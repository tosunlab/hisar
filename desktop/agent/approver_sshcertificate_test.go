package agent

import (
	"context"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/clisocket"
	"github.com/tryhisar/hisar/core/sshcert"
)

// Issuing a certificate says which key, as whom, for how long and by which authority, with its restrictions and the
// warning that it can't be taken back, on the Mac, in Touch ID's reason and on the phone, whose purpose, command line and
// warning older phones show too; it is never remembered.
func TestSSHCertificateApprovalSaysWhatTheCertificateAllows(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		description     clisocket.SSHCertificateDescription
		wantAction      string
		wantCommandLine string
		wantWarning     string
	}{
		{
			"user certificate",
			clisocket.SSHCertificateDescription{
				AuthorityTitle: "Prod CA", KeyTitle: "laptop", Principals: []string{"alper", "deploy"}, Validity: 8 * time.Hour,
				Extensions: sshcert.ListDefaultExtensions(),
			},
			"issue a certificate for “laptop” as alper and deploy, valid for 8 hours, signed by “Prod CA”",
			"Allows terminal, port forwarding, ~/.ssh/rc",
			"This key can then sign in as alper and deploy on every server that trusts “Prod CA”, until the certificate expires; it can't be taken back sooner.",
		},
		{
			"restricted user certificate",
			clisocket.SSHCertificateDescription{
				AuthorityTitle: "Backups CA", KeyTitle: "backup robot", Principals: []string{"a", "b", "c", "d", "e", "f"}, Validity: 30 * time.Minute,
				Extensions: []string{}, SourceAddresses: []string{"10.0.0.0/8"}, ForceCommand: "/usr/bin/backup --now",
			},
			"issue a certificate for “backup robot” as a, b, c, d and 2 more, valid for 30 minutes, signed by “Backups CA”",
			"No terminal or forwarding · Only from 10.0.0.0/8 · Runs only /usr/bin/backup --now",
			"This key can then sign in as a, b, c, d and 2 more on every server that trusts “Backups CA”, until the certificate expires; it can't be taken back sooner.",
		},
		{
			"host certificate",
			clisocket.SSHCertificateDescription{IsHost: true, AuthorityTitle: "Prod CA", HostFingerprint: "SHA256:abc", Principals: []string{"build.example.com"}, Validity: 365 * 24 * time.Hour},
			"issue a host certificate for build.example.com, valid for 365 days, signed by “Prod CA”",
			"Host key SHA256:abc",
			"Computers that trust “Prod CA” will accept this host key as build.example.com until the certificate expires.",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			biometric := &fakeBiometric{isAvailable: true}
			emitter := createFakeEmitter()
			approver := createCommandLineApprover(biometric, emitter, &fakeUnlocker{}, 0)
			request := createCommandLineRequest()
			description := testCase.description
			request.SSHCertificate = &description
			resultChannel := make(chan error, 1)
			go func() { resultChannel <- approver.ApproveCommandLine(context.Background(), request) }()
			event := waitForApprovalEvent(t, emitter)
			if event.Action != testCase.wantAction || event.CommandLine != testCase.wantCommandLine || event.Warning != testCase.wantWarning || event.IsRememberable {
				t.Errorf("event action %q\ncommand line %q\nwarning %q", event.Action, event.CommandLine, event.Warning)
			}
			phone := approver.buildCommandLinePhoneDescription(event)
			if phone.Kind != approval.KindCommandLine || phone.Purpose != testCase.wantAction || phone.CommandLine != testCase.wantCommandLine ||
				phone.AppWarning != testCase.wantWarning || phone.RememberLabel != "" {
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
