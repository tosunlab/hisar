package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/server/internal/ratelimit"
	"github.com/tryhisar/hisar/server/internal/service"
)

// answerServiceAccountRequest opens a service-account request on signedIn's device and signs its decision, returning
// the sealed answer and the clear copy the server checks.
func answerServiceAccountRequest(t *testing.T, signedIn *session.Session, deviceID, requestID, decision string) ([]byte, *apitypes.ApprovalAnswer) {
	t.Helper()
	stored := requireValue[*apitypes.Approval](t)(signedIn.Client.GetApproval(context.Background(), requestID))
	request := requireValue[approval.Request](t)(approval.OpenRequest(signedIn.Keyset, signedIn.AccountID, requestID, stored.SealedRequest, deviceID, time.Now()))
	sealedAnswer, answer, err := approval.CreateAnswerWithClearCopy(signedIn.Keyset, signedIn.AccountID, stored.SealedRequest, request, decision, false, deviceID, "Hisar on iPhone", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return sealedAnswer, &apitypes.ApprovalAnswer{
		RequestID: answer.RequestID, Decision: answer.Decision, AnsweringDeviceID: answer.AnsweringDeviceID,
		AnsweringDeviceName: answer.AnsweringDeviceName, AnsweredAt: answer.AnsweredAt, RequestHash: answer.RequestHash,
		Signature: answer.Signature,
	}
}

func TestServiceAccountApproval(t *testing.T) {
	server, accounts := setupApprovalAccounts(t)
	ctx := context.Background()
	owner, phone := accounts.mac, accounts.phone
	phoneDeviceID := findOwnDeviceID(t, phone)
	baseURL := owner.Client.BaseURL
	clock := &testClock{}
	server.service.Approvals.SetClock(clock.now)
	// This test is not about the per-IP limit, which its sign-ins and polls would reach.
	server.serviceAccountLimiter = ratelimit.New(rate.Every(time.Millisecond), 1000)

	deploy := requireValue[*session.Vault](t)(owner.CreateVault(ctx, "Deploy", apitypes.VaultShared))
	other := requireValue[*session.Vault](t)(owner.CreateVault(ctx, "Other", apitypes.VaultShared))
	requireValue[*item.Item](t)(owner.SaveItem(ctx, deploy, &item.Item{Overview: item.Overview{Title: "Stripe"}, Details: item.Details{Password: "sk_live"}}))
	requireValue[*item.Item](t)(owner.SaveItem(ctx, other, &item.Item{Overview: item.Overview{Title: "Hidden"}, Details: item.Details{Password: "nope"}}))
	created := requireValue[*session.CreatedServiceAccount](t)(owner.CreateServiceAccount(ctx, "Deploy bot", 30*24*time.Hour, true))
	if !created.ServiceAccount.RequireApproval {
		t.Fatal("created without approval")
	}
	if err := owner.GrantServiceAccount(ctx, &created.ServiceAccount, deploy); err != nil {
		t.Fatal(err)
	}
	token := requireValue[session.ServiceAccountToken](t)(session.ParseServiceAccountToken(created.Token))
	keys := requireValue[*crypt.ServiceAccountKeys](t)(token.DeriveKeys())
	signIn := func(requestID string) (*apitypes.ServiceAccountSignInResponse, error) {
		return apiclient.New(baseURL).SignInServiceAccount(ctx, &apitypes.ServiceAccountSignInRequest{
			ServiceAccountID: token.ServiceAccountID, AuthKey: keys.AuthKey, Context: "GitHub Actions · acme/api\x1b[31m", ApprovalRequestID: requestID,
		})
	}
	startSignIn := func(t *testing.T) string {
		t.Helper()
		waiting := requireValue[*apitypes.ServiceAccountSignInResponse](t)(signIn(""))
		if waiting.ApprovalRequestID == "" || waiting.ApprovalExpiresAt == nil {
			t.Fatalf("sign-in did not wait for approval: %+v", waiting)
		}
		return waiting.ApprovalRequestID
	}

	t.Run("a token without approval gets nothing", func(t *testing.T) {
		requestID := startSignIn(t)
		for range 2 {
			response := requireValue[*apitypes.ServiceAccountSignInResponse](t)(signIn(requestID))
			if response.Token != "" || len(response.ServiceAccount.EncKeyset) != 0 || len(response.ServiceAccount.KEM) != 0 || response.ApprovalRequestID != requestID {
				t.Fatalf("a waiting sign-in got %+v", response)
			}
		}
		if _, err := apiclient.New(baseURL).ListServiceAccountVaults(ctx); !apiclient.IsStatus(err, http.StatusUnauthorized) {
			t.Errorf("vaults without a session: %v", err)
		}
		// A wrong auth key neither starts nor claims a request.
		wrongKey := slices.Clone(keys.AuthKey)
		wrongKey[0] ^= 1
		_, err := apiclient.New(baseURL).SignInServiceAccount(ctx, &apitypes.ServiceAccountSignInRequest{ServiceAccountID: token.ServiceAccountID, AuthKey: wrongKey, ApprovalRequestID: requestID})
		expectStatus(t, "claim with a wrong key", err, http.StatusUnauthorized)
	})

	t.Run("approval releases exactly the granted vaults, once", func(t *testing.T) {
		requestID := startSignIn(t)
		pending := requireValue[[]apitypes.PendingApproval](t)(phone.Client.ListPendingApprovals(ctx))
		index := slices.IndexFunc(pending, func(request apitypes.PendingApproval) bool { return request.RequestID == requestID })
		if index < 0 || pending[index].ServiceAccountID != created.ServiceAccount.ID {
			t.Fatalf("the phone does not list the request: %+v", pending)
		}
		stored := requireValue[*apitypes.Approval](t)(phone.Client.GetApproval(ctx, requestID))
		request := requireValue[approval.Request](t)(approval.OpenRequest(phone.Keyset, phone.AccountID, requestID, stored.SealedRequest, phoneDeviceID, time.Now()))
		if request.Kind != approval.KindServiceAccount || request.ServiceAccountID != created.ServiceAccount.ID || !slices.Equal(request.VaultIDs, []string{deploy.ID}) ||
			request.Host == "" || request.Context != "GitHub Actions · acme/api [31m" {
			t.Fatalf("request: %+v", request)
		}

		sealedAnswer, answer := answerServiceAccountRequest(t, phone, phoneDeviceID, requestID, approval.DecisionApprove)
		expectStatus(t, "a sealed answer alone", phone.Client.AnswerApproval(ctx, requestID, sealedAnswer), http.StatusBadRequest)
		forgedSealed, forged := answerServiceAccountRequest(t, phone, phoneDeviceID, requestID, approval.DecisionApprove)
		forged.Signature[0] ^= 1
		expectStatus(t, "a forged signature", phone.Client.AnswerServiceAccountApproval(ctx, requestID, forgedSealed, forged), http.StatusBadRequest)
		flipped := *answer
		flipped.Decision = approval.DecisionDeny
		expectStatus(t, "a changed decision", phone.Client.AnswerServiceAccountApproval(ctx, requestID, sealedAnswer, &flipped), http.StatusBadRequest)
		if response := requireValue[*apitypes.ServiceAccountSignInResponse](t)(signIn(requestID)); response.Token != "" {
			t.Fatal("a refused answer released a session")
		}

		if err := phone.Client.AnswerServiceAccountApproval(ctx, requestID, sealedAnswer, answer); err != nil {
			t.Fatal(err)
		}
		response := requireValue[*apitypes.ServiceAccountSignInResponse](t)(signIn(requestID))
		if response.Token == "" || len(response.ServiceAccount.EncKeyset) == 0 || response.ApprovalRequestID != "" {
			t.Fatalf("approved sign-in: %+v", response)
		}
		_, err := signIn(requestID)
		expectStatus(t, "claiming an approval twice", err, http.StatusGone)

		client := apiclient.New(baseURL)
		client.Token = response.Token
		vaults := requireValue[[]apitypes.ServiceAccountVault](t)(client.ListServiceAccountVaults(ctx))
		if len(vaults) != 1 || vaults[0].ID != deploy.ID {
			t.Fatalf("approved session reads %+v", vaults)
		}
		if _, err := client.ListServiceAccountChanges(ctx, other.ID, 0, 0); !apiclient.IsStatus(err, http.StatusNotFound) {
			t.Errorf("read a vault it was not given: %v", err)
		}

		// The old answer does not approve a new request.
		nextID := startSignIn(t)
		expectStatus(t, "a replayed answer", phone.Client.AnswerServiceAccountApproval(ctx, nextID, sealedAnswer, answer), http.StatusBadRequest)
		if response := requireValue[*apitypes.ServiceAccountSignInResponse](t)(signIn(nextID)); response.Token != "" {
			t.Fatal("a replayed answer released a session")
		}
	})

	t.Run("denial fails cleanly", func(t *testing.T) {
		requestID := startSignIn(t)
		sealedAnswer, answer := answerServiceAccountRequest(t, phone, phoneDeviceID, requestID, approval.DecisionDeny)
		if err := phone.Client.AnswerServiceAccountApproval(ctx, requestID, sealedAnswer, answer); err != nil {
			t.Fatal(err)
		}
		_, err := signIn(requestID)
		expectStatus(t, "a denied sign-in", err, http.StatusForbidden)
		_, err = signIn(requestID)
		expectStatus(t, "a denied sign-in claimed again", err, http.StatusGone)
	})

	t.Run("a whole sign-in through the session waits for the phone", func(t *testing.T) {
		approved := make(chan error, 1)
		signedIn, err := session.SignInServiceAccountWithOptions(ctx, apiclient.New(baseURL), token, session.ServiceAccountSignInOptions{
			PollInterval: 20 * time.Millisecond,
			OnWaiting: func(time.Time) {
				go func() {
					pending := requireValue[[]apitypes.PendingApproval](t)(phone.Client.ListPendingApprovals(ctx))
					for _, request := range slices.Backward(pending) {
						if request.ServiceAccountID != "" {
							sealedAnswer, answer := answerServiceAccountRequest(t, phone, phoneDeviceID, request.RequestID, approval.DecisionApprove)
							approved <- phone.Client.AnswerServiceAccountApproval(ctx, request.RequestID, sealedAnswer, answer)
							return
						}
					}
					approved <- errors.New("no request to approve")
				}()
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := <-approved; err != nil {
			t.Fatal(err)
		}
		read := requireValue[session.VaultReadResult](t)(signedIn.ReadVaults(ctx))
		if len(read.Vaults) != 1 || read.Vaults[0].Name != "Deploy" {
			t.Fatalf("vaults: %+v", read)
		}
		items := requireValue[session.ItemReadResult](t)(signedIn.ReadItems(ctx, &read.Vaults[0]))
		if len(items.Items) != 1 || items.Items[0].Details.Password != "sk_live" {
			t.Fatalf("items: %+v", items)
		}
	})

	t.Run("timeout fails cleanly", func(t *testing.T) {
		requestID := startSignIn(t)
		clock.advance(approval.MaximumLifetime + time.Second)
		_, err := signIn(requestID)
		expectStatus(t, "an expired sign-in", err, http.StatusGone)
		sealedAnswer, answer := answerServiceAccountRequest(t, phone, phoneDeviceID, requestID, approval.DecisionApprove)
		expectStatus(t, "an answer after expiry", phone.Client.AnswerServiceAccountApproval(ctx, requestID, sealedAnswer, answer), http.StatusGone)
		_, err = session.SignInServiceAccountWithOptions(ctx, apiclient.New(baseURL), token, session.ServiceAccountSignInOptions{
			PollInterval: 10 * time.Millisecond,
			OnWaiting:    func(time.Time) { clock.advance(approval.MaximumLifetime + time.Second) },
		})
		if !errors.Is(err, session.ErrServiceAccountApprovalExpired) {
			t.Errorf("session sign-in after expiry: %v", err)
		}
	})

	t.Run("approval can be turned on, never off", func(t *testing.T) {
		plain := requireValue[*session.CreatedServiceAccount](t)(owner.CreateServiceAccount(ctx, "Nightly", 24*time.Hour, false))
		if signedIn := requireValue[*session.ServiceAccountSession](t)(signInTestServiceAccount(t, baseURL, plain.Token)); signedIn == nil {
			t.Fatal("no session")
		}
		if err := owner.RequireServiceAccountApproval(ctx, plain.ServiceAccount.ID); err != nil {
			t.Fatal(err)
		}
		plainToken := requireValue[session.ServiceAccountToken](t)(session.ParseServiceAccountToken(plain.Token))
		plainKeys := requireValue[*crypt.ServiceAccountKeys](t)(plainToken.DeriveKeys())
		response := requireValue[*apitypes.ServiceAccountSignInResponse](t)(apiclient.New(baseURL).SignInServiceAccount(ctx, &apitypes.ServiceAccountSignInRequest{ServiceAccountID: plainToken.ServiceAccountID, AuthKey: plainKeys.AuthKey}))
		if response.Token != "" || response.ApprovalRequestID == "" {
			t.Fatalf("after turning approval on: %+v", response)
		}
		err := owner.Client.RequireServiceAccountApproval(ctx, plain.ServiceAccount.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := server.service.RequireServiceAccountApproval(ctx, service.Actor{AccountID: owner.AccountID}, plain.ServiceAccount.ID, &apitypes.UpdateServiceAccountRequest{}); err == nil {
			t.Error("approval was turned off")
		}
		expectStatus(t, "another account turns it on", accounts.other.Client.RequireServiceAccountApproval(ctx, plain.ServiceAccount.ID), http.StatusNotFound)
		listed := requireValue[[]session.ServiceAccount](t)(owner.ListServiceAccounts(ctx))
		for _, account := range listed {
			if !account.RequireApproval {
				t.Errorf("%s does not require approval", account.Name)
			}
		}
	})

	t.Run("audit", func(t *testing.T) {
		connection := requireValue[*pgx.Conn](t)(pgx.Connect(ctx, os.Getenv("HISAR_TEST_DATABASE_URL")))
		defer connection.Close(ctx)
		rows := requireValue[pgx.Rows](t)(connection.Query(ctx, `SELECT DISTINCT type FROM audit_events WHERE type LIKE 'service_account_approval_%'`))
		types := requireValue[[]string](t)(pgx.CollectRows(rows, pgx.RowTo[string]))
		for _, want := range []string{"service_account_approval_requested", "service_account_approval_approved", "service_account_approval_denied", "service_account_approval_required"} {
			if !slices.Contains(types, want) {
				t.Errorf("no %s event; recorded %v", want, types)
			}
		}
	})
}
