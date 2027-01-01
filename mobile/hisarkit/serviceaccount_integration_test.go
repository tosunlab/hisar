package hisarkit

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/session"
)

// TestIntegrationServiceAccountApproval creates a service account that requires approval on the iPhone, gives it a vault,
// and signs in with its token as CI would: the phone lists the sign-in with the service account's name and vault, a
// denial fails the sign-in with nothing read, and an approval lets it read exactly that vault.
func TestIntegrationServiceAccountApproval(t *testing.T) {
	inviteLink := os.Getenv("HISAR_TEST_SERVICE_ACCOUNT_INVITE_LINK")
	if inviteLink == "" {
		t.Skip("HISAR_TEST_SERVICE_ACCOUNT_INVITE_LINK not set")
	}
	if _, err := url.Parse(inviteLink); err != nil {
		t.Fatal(err)
	}
	phone, err := New(t.TempDir(), "Test iPhone", createMemorySecretKeyStore(), &fakeBiometric{keysByAccountID: map[string][]byte{}}, &fakeClipboard{}, &approvalEventRecorder{events: make(chan [2]string, 64)})
	if err != nil {
		t.Fatal(err)
	}
	signUp := decodeJSON[struct {
		Status status `json:"status"`
	}](t)(phone.SignUp(inviteLink, "service-account@example.com", "Service Account", "service account master password"))
	if signUp.Status.State != "unlocked" {
		t.Fatalf("sign up: %+v", signUp)
	}
	deploy, err := phone.service.CreateVault("Deploy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := phone.service.SaveItem(deploy.ID, app.ItemDetail{Category: "login", Title: "Stripe", Password: "sk_live_approved"}); err != nil {
		t.Fatal(err)
	}
	vaultIDs, _ := json.Marshal([]string{deploy.ID})
	created := decodeJSON[app.CreatedServiceAccount](t)(phone.CreateServiceAccount("GitHub deploy", 7, true, string(vaultIDs)))
	if !created.ServiceAccount.RequireApproval || len(created.ServiceAccount.Vaults) != 1 || len(created.GrantErrors) != 0 {
		t.Fatalf("created: %+v", created)
	}
	listed := decodeJSON[[]app.ServiceAccount](t)(phone.ListAllServiceAccount())
	if len(listed) != 1 || listed[0].Name != "GitHub deploy" || listed[0].Vaults[0].VaultName != "Deploy" {
		t.Fatalf("listed: %+v", listed)
	}
	token, err := session.ParseServiceAccountToken(created.Token)
	if err != nil {
		t.Fatal(err)
	}

	// signInAndAnswer signs in as CI while the phone answers the request it lists.
	signInAndAnswer := func(isApproved bool) (*session.ServiceAccountSession, error) {
		t.Helper()
		answered := make(chan error, 1)
		signedIn, err := session.SignInServiceAccountWithOptions(context.Background(), apiclient.New(token.ServerURL), token, session.ServiceAccountSignInOptions{
			Context:      "GitHub Actions · acme/api",
			PollInterval: 100 * time.Millisecond,
			OnWaiting: func(time.Time) {
				go func() {
					var requests []app.PhoneApprovalRequest
					text, err := phone.ListAllPendingApproval()
					if err == nil {
						err = json.Unmarshal([]byte(text), &requests)
					}
					if err != nil || len(requests) != 1 || requests[0].ServiceAccountName != "GitHub deploy" || len(requests[0].VaultNames) != 1 ||
						requests[0].VaultNames[0] != "Deploy" || requests[0].Context != "GitHub Actions · acme/api" || requests[0].Host == "" {
						answered <- errors.New("the phone did not list the sign-in as expected: " + text)
						return
					}
					if isApproved {
						answered <- phone.ApproveApproval(requests[0].RequestID, false)
					} else {
						answered <- phone.DenyApproval(requests[0].RequestID)
					}
				}()
			},
		})
		if answerErr := <-answered; answerErr != nil {
			t.Fatal(answerErr)
		}
		return signedIn, err
	}

	if _, err := signInAndAnswer(false); !errors.Is(err, session.ErrServiceAccountApprovalDenied) {
		t.Fatalf("a denied sign-in: %v", err)
	}
	signedIn, err := signInAndAnswer(true)
	if err != nil {
		t.Fatal(err)
	}
	defer signedIn.Close(context.Background())
	read, err := signedIn.ReadVaults(context.Background())
	if err != nil || len(read.Vaults) != 1 || read.Vaults[0].Name != "Deploy" {
		t.Fatalf("vaults: %+v %v", read, err)
	}
	items, err := signedIn.ReadItems(context.Background(), &read.Vaults[0])
	if err != nil || len(items.Items) != 1 || items.Items[0].Details.Password != "sk_live_approved" {
		t.Fatalf("items: %+v %v", items, err)
	}
}
