package clisocket

import (
	"slices"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

type serviceAccountDescribingHandler struct{ *fakeHandler }

func (serviceAccountDescribingHandler) DescribeServiceAccountGrant(request *cliprotocol.Request) (string, string, bool) {
	if request.ServiceAccountID != "sa-1" {
		return "", "", false
	}
	return "GitHub deploy", "Staging", true
}

// Creating a service account or giving it a vault lets a token read vaults without the user (docs/docs/security/service-accounts.md): both ask even in an
// approved session, say what they do, and are refused without what they describe.
func TestServiceAccountRequestsAlwaysAskAndDescribeThemselves(t *testing.T) {
	fixture := createServerFixture(t)
	fixture.server.config.Handler = serviceAccountDescribingHandler{fixture.handler}
	client := fixture.connect(t)
	client.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeListVault})

	create := cliprotocol.Request{Type: cliprotocol.TypeCreateServiceAccount, Name: " GitHub deploy ", IsApprovalRequired: true}
	grant := cliprotocol.Request{Type: cliprotocol.TypeGrantServiceAccountVault, ServiceAccountID: "sa-1", VaultID: "vault-staging"}
	unknownGrant := cliprotocol.Request{Type: cliprotocol.TypeGrantServiceAccountVault, ServiceAccountID: "sa-9", VaultID: "vault-9"}
	for index, request := range []cliprotocol.Request{create, create, grant, unknownGrant} {
		if response := client.send(t, request); !response.OK {
			t.Fatalf("%s: %+v", request.Type, response.Error)
		}
		if count := fixture.approver.requestCount.Load(); count != int32(2+index) {
			t.Fatalf("request %d in an approved session: %d approvals", index, count)
		}
	}
	created := fixture.approver.requests[1].ServiceAccount
	if created == nil || !created.IsCreating || created.Name != "GitHub deploy" || created.LifetimeDays != 90 || !created.IsApprovalRequired {
		t.Errorf("create description %+v", created)
	}
	granted := fixture.approver.requests[3].ServiceAccount
	if granted == nil || granted.IsCreating || granted.Name != "GitHub deploy" || granted.VaultName != "Staging" || !granted.IsApprovalRequired {
		t.Errorf("grant description %+v", granted)
	}
	unknown := fixture.approver.requests[4].ServiceAccount
	if unknown == nil || unknown.Name != "sa-9" || unknown.VaultName != "vault-9" {
		t.Errorf("a grant the handler can't name is described by ID: %+v", unknown)
	}

	for _, request := range []cliprotocol.Request{
		{Type: cliprotocol.TypeCreateServiceAccount, Name: "  "},
		{Type: cliprotocol.TypeGrantServiceAccountVault, VaultID: "vault-staging"},
		{Type: cliprotocol.TypeGrantServiceAccountVault, ServiceAccountID: "sa-1"},
	} {
		before := fixture.approver.requestCount.Load()
		if response := client.send(t, request); getErrorCode(response) != cliprotocol.ErrorInvalidRequest {
			t.Errorf("%s without its payload: %+v", request.Type, response)
		}
		if fixture.approver.requestCount.Load() != before {
			t.Errorf("%s without its payload asked for approval", request.Type)
		}
	}

	fixture.approver.result = ErrDenied
	before := len(fixture.handler.types)
	if response := client.send(t, create); getErrorCode(response) != cliprotocol.ErrorDenied {
		t.Fatalf("denied create: %+v", response)
	}
	if slices.Contains(fixture.handler.types[before:], cliprotocol.TypeCreateServiceAccount) {
		t.Error("a denied service account creation reached the handler")
	}
}
