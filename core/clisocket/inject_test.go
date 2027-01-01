package clisocket

import (
	"slices"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

// TestSecretsWithoutACommandAskOnceAsARead is the request hisar inject sends: every reference of a template in one
// secrets.resolve without a command line. The approval lists them all and names no command, so it reads as a reveal.
func TestSecretsWithoutACommandAskOnceAsARead(t *testing.T) {
	fixture := createServerFixture(t)
	references := []string{"hisar://Personal/Example/password", "hisar://Work/AWS%20prod/secret%20key"}
	if response := fixture.connect(t).send(t, cliprotocol.Request{Type: cliprotocol.TypeResolveSecret, References: references}); !response.OK {
		t.Fatalf("secrets.resolve: %+v", response.Error)
	}
	if count := fixture.approver.requestCount.Load(); count != 1 {
		t.Fatalf("approval asked %d times", count)
	}
	request := fixture.approver.requests[0]
	if !request.IsSecretRequest || !slices.Equal(request.SecretNames, []string{"Personal › Example › password", "Work › AWS prod › secret key"}) || len(request.CommandLine) != 0 {
		t.Errorf("approval request: %+v", request)
	}
}

// TestAgentSessionRevealsOneReferenceAtATime: inside a harness, secrets.resolve without a command line is a reveal, so
// hisar read and hisar inject get one reference per request; a template with more is refused before any approval.
func TestAgentSessionRevealsOneReferenceAtATime(t *testing.T) {
	fixture := createAgentFixture(t)
	fixture.agentHandler.resultBy[cliprotocol.TypeResolveSecret] = cliprotocol.ResolveSecretResult{Values: []string{"value"}}
	harness, _ := startHarness(t)
	client := fixture.connectInside(t, harness, false)
	response := client.send(t, cliprotocol.Request{Type: cliprotocol.TypeResolveSecret, References: []string{stripeReference, githubReference}})
	if getErrorCode(response) != cliprotocol.ErrorInvalidRequest || fixture.agentApprover.getRequestCount() != 0 {
		t.Errorf("two references: %+v, %d approvals", response.Error, fixture.agentApprover.getRequestCount())
	}
	client.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeResolveSecret, References: []string{stripeReference}})
	if reveal := fixture.agentApprover.getLastRequest(); reveal.Kind != AgentRequestReveal || !slices.Equal(reveal.SecretNames, []string{"Work › Stripe › api key"}) {
		t.Errorf("one reference asked %+v", reveal)
	}
}
