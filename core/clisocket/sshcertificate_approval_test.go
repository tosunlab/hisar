package clisocket

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

// certificateDescribingHandler applies a made-up policy: 8 hours and the principal alper unless the request names
// others, and it refuses root.
type certificateDescribingHandler struct {
	*fakeHandler
	mutex  sync.Mutex
	issued []cliprotocol.SSHCertificateChange
}

func (handler *certificateDescribingHandler) DescribeSSHCertificate(request *cliprotocol.Request) (SSHCertificateDescription, *cliprotocol.SSHCertificateChange, error) {
	change := *request.SSHCertificate
	if slices.Contains(change.Principals, "root") {
		return SSHCertificateDescription{}, nil, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, `this authority does not issue certificates for "root"`)
	}
	if request.Type == cliprotocol.TypeIssueSSHHostCertificate {
		change.ValiditySeconds = int64(365 * 24 * time.Hour / time.Second)
		return SSHCertificateDescription{IsHost: true, AuthorityTitle: "Prod CA", HostFingerprint: "SHA256:host", Principals: change.HostNames, Validity: 365 * 24 * time.Hour}, &change, nil
	}
	if len(change.Principals) == 0 {
		change.Principals = []string{"alper"}
	}
	change.ValiditySeconds, change.Extensions = int64(8*time.Hour/time.Second), []string{"permit-pty"}
	return SSHCertificateDescription{AuthorityTitle: "Prod CA", KeyTitle: "laptop", Principals: change.Principals, Validity: 8 * time.Hour, Extensions: change.Extensions}, &change, nil
}

func (handler *certificateDescribingHandler) HandleRequest(ctx context.Context, request *cliprotocol.Request) (any, error) {
	if request.SSHCertificate != nil {
		handler.mutex.Lock()
		handler.issued = append(handler.issued, *request.SSHCertificate)
		handler.mutex.Unlock()
	}
	return handler.fakeHandler.HandleRequest(ctx, request)
}

// Issuing a certificate asks every time, even in an approved terminal, shows the certificate as the policy resolves it,
// and the handler signs exactly that; a request the policy refuses, or without its certificate, never opens a dialog.
func TestSSHCertificateIssueAlwaysAsksAndShowsTheResolvedCertificate(t *testing.T) {
	fixture := createServerFixture(t)
	handler := &certificateDescribingHandler{fakeHandler: fixture.handler}
	fixture.server.config.Handler = handler
	client := fixture.connect(t)
	client.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeListVault})

	issue := cliprotocol.Request{Type: cliprotocol.TypeIssueSSHCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{AuthorityVaultID: "v1", AuthorityItemID: "ca", KeyVaultID: "v1", KeyItemID: "key"}}
	host := cliprotocol.Request{Type: cliprotocol.TypeIssueSSHHostCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{AuthorityVaultID: "v1", AuthorityItemID: "ca", HostPublicKey: "ssh-ed25519 AAAA", HostNames: []string{"build.example.com"}}}
	for index, request := range []cliprotocol.Request{issue, issue, host} {
		if response := client.send(t, request); !response.OK {
			t.Fatalf("%s: %+v", request.Type, response.Error)
		}
		if count := fixture.approver.requestCount.Load(); count != int32(2+index) {
			t.Fatalf("request %d in an approved session: %d approvals", index, count)
		}
	}
	shown := fixture.approver.requests[1].SSHCertificate
	if shown == nil || shown.IsHost || shown.KeyTitle != "laptop" || shown.AuthorityTitle != "Prod CA" || !slices.Equal(shown.Principals, []string{"alper"}) || shown.Validity != 8*time.Hour {
		t.Errorf("user certificate approval %+v", shown)
	}
	if hostShown := fixture.approver.requests[3].SSHCertificate; hostShown == nil || !hostShown.IsHost || !slices.Equal(hostShown.Principals, []string{"build.example.com"}) {
		t.Errorf("host certificate approval %+v", hostShown)
	}
	handler.mutex.Lock()
	signed := handler.issued[0]
	handler.mutex.Unlock()
	if !slices.Equal(signed.Principals, []string{"alper"}) || signed.ValiditySeconds != 8*3600 || !slices.Equal(signed.Extensions, []string{"permit-pty"}) {
		t.Errorf("the handler signed %+v, not what was approved", signed)
	}

	for _, request := range []cliprotocol.Request{
		{Type: cliprotocol.TypeIssueSSHCertificate},
		{Type: cliprotocol.TypeIssueSSHCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{Principals: []string{"root"}}},
	} {
		before := fixture.approver.requestCount.Load()
		if response := client.send(t, request); getErrorCode(response) != cliprotocol.ErrorInvalidRequest {
			t.Errorf("refused request answered %+v", response)
		}
		if fixture.approver.requestCount.Load() != before {
			t.Error("a refused certificate request asked for approval")
		}
	}

	fixture.approver.result = ErrDenied
	before := len(handler.issued)
	if response := client.send(t, issue); getErrorCode(response) != cliprotocol.ErrorDenied {
		t.Fatalf("denied issue: %+v", response)
	}
	if len(handler.issued) != before {
		t.Error("a denied certificate reached the handler")
	}
}

// A handler that can't describe certificates refuses them instead of asking with the generic "use Hisar".
func TestSSHCertificateIssueNeedsADescriber(t *testing.T) {
	fixture := createServerFixture(t)
	client := fixture.connect(t)
	request := cliprotocol.Request{Type: cliprotocol.TypeIssueSSHCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{}}
	response := client.send(t, request)
	if getErrorCode(response) != cliprotocol.ErrorInvalidRequest || fixture.approver.requestCount.Load() != 0 {
		t.Errorf("response %+v after %d approvals", response, fixture.approver.requestCount.Load())
	}
}
