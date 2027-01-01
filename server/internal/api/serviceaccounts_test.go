package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

func signInTestServiceAccount(t *testing.T, baseURL, tokenText string) (*session.ServiceAccountSession, error) {
	t.Helper()
	token, err := session.ParseServiceAccountToken(tokenText)
	if err != nil {
		t.Fatal(err)
	}
	if token.ServerURL != baseURL {
		t.Fatalf("token server %q, want %q", token.ServerURL, baseURL)
	}
	return session.SignInServiceAccount(context.Background(), apiclient.New(token.ServerURL), token)
}

func TestServiceAccountReadsOnlyTheVaultsItWasGiven(t *testing.T) {
	baseURL, server, databaseURL := setupServer(t)
	ctx := context.Background()
	aliceInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "alice@example.com", apitypes.RoleMember, nil))
	alice, _, err := session.SignUp(ctx, apiclient.New(baseURL), aliceInvite.Token, "alice@example.com", "Alice", []byte("alice password"), testDevice)
	if err != nil {
		t.Fatal(err)
	}
	bobInvite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "bob@example.com", apitypes.RoleMember, nil))
	bob, _, err := session.SignUp(ctx, apiclient.New(baseURL), bobInvite.Token, "bob@example.com", "Bob", []byte("bob password"), testDevice)
	if err != nil {
		t.Fatal(err)
	}

	deploy := requireValue[*session.Vault](t)(alice.CreateVault(ctx, "Deploy", apitypes.VaultShared))
	other := requireValue[*session.Vault](t)(alice.CreateVault(ctx, "Other", apitypes.VaultShared))
	requireValue[*item.Item](t)(alice.SaveItem(ctx, deploy, &item.Item{Overview: item.Overview{Title: "Stripe"}, Details: item.Details{Password: "sk_live"}}))
	requireValue[*item.Item](t)(alice.SaveItem(ctx, other, &item.Item{Overview: item.Overview{Title: "Hidden"}, Details: item.Details{Password: "nope"}}))
	personal := requireValue[*session.Vault](t)(alice.FindVault(ctx, "Personal"))

	if _, err := alice.CreateServiceAccount(ctx, "CI", time.Hour, false); err == nil {
		t.Error("a lifetime below a day was accepted")
	}
	created := requireValue[*session.CreatedServiceAccount](t)(alice.CreateServiceAccount(ctx, "GitHub deploy", 30*24*time.Hour, false))
	serviceAccount := &created.ServiceAccount

	if err := alice.GrantServiceAccount(ctx, serviceAccount, personal); err == nil {
		t.Error("a Personal vault was given")
	}
	// The server refuses it too, even from a client that skips the check.
	personal.Type = apitypes.VaultShared
	if err := alice.GrantServiceAccount(ctx, serviceAccount, personal); !apiclient.IsStatus(err, http.StatusBadRequest) {
		t.Errorf("server-side Personal refusal: %v", err)
	}
	if err := alice.GrantServiceAccount(ctx, serviceAccount, deploy); err != nil {
		t.Fatal(err)
	}

	// Bob cannot see, grant to or delete Alice's service account.
	if accounts := requireValue[[]session.ServiceAccount](t)(bob.ListServiceAccounts(ctx)); len(accounts) != 0 {
		t.Errorf("bob lists %+v", accounts)
	}
	if err := bob.Client.DeleteServiceAccount(ctx, serviceAccount.ID); !apiclient.IsStatus(err, http.StatusNotFound) {
		t.Errorf("bob deleted it: %v", err)
	}

	listed := requireValue[[]session.ServiceAccount](t)(alice.ListServiceAccounts(ctx))
	if len(listed) != 1 || listed[0].Name != "GitHub deploy" || len(listed[0].Vaults) != 1 || listed[0].Vaults[0].VaultID != deploy.ID {
		t.Fatalf("listed: %+v", listed)
	}

	machine, err := signInTestServiceAccount(t, baseURL, created.Token)
	if err != nil {
		t.Fatal(err)
	}
	read := requireValue[session.VaultReadResult](t)(machine.ReadVaults(ctx))
	if len(read.Vaults) != 1 || read.Vaults[0].Name != "Deploy" || read.Vaults[0].Role != apitypes.VaultReader || len(read.Issues) != 0 {
		t.Fatalf("service account vaults: %+v", read)
	}
	items := requireValue[session.ItemReadResult](t)(machine.ReadItems(ctx, &read.Vaults[0]))
	if len(items.Items) != 1 || items.Items[0].Details.Password != "sk_live" {
		t.Fatalf("service account items: %+v", items)
	}
	if _, err := machine.Client.ListServiceAccountChanges(ctx, other.ID, 0, 0); !apiclient.IsStatus(err, http.StatusNotFound) {
		t.Errorf("read a vault it was not given: %v", err)
	}

	// Its session token opens none of the people's routes, so it cannot write, share or deliver keys.
	if _, err := machine.Client.ListVaults(ctx); !apiclient.IsStatus(err, http.StatusUnauthorized) {
		t.Errorf("person route with a service account session: %v", err)
	}
	if _, _, err := machine.Client.PutItem(ctx, deploy.ID, "0190a1b2-c3d4-4e5f-8a6b-7c8d9e0f1a2b", "", &apitypes.PutItemRequest{}); !apiclient.IsStatus(err, http.StatusUnauthorized) {
		t.Errorf("item write with a service account session: %v", err)
	}
	// And a person's session opens none of the service account's routes.
	if _, err := alice.Client.ListServiceAccountVaults(ctx); !apiclient.IsStatus(err, http.StatusUnauthorized) {
		t.Errorf("service account route with a person's session: %v", err)
	}

	t.Run("wrong token", func(t *testing.T) {
		token := requireValue[session.ServiceAccountToken](t)(session.ParseServiceAccountToken(created.Token))
		forged := requireValue[*session.CreatedServiceAccount](t)(bob.CreateServiceAccount(ctx, "forged", 24*time.Hour, false))
		forgedToken := requireValue[session.ServiceAccountToken](t)(session.ParseServiceAccountToken(forged.Token))
		forgedToken.ServiceAccountID = token.ServiceAccountID
		if _, err := session.SignInServiceAccount(ctx, apiclient.New(baseURL), forgedToken); err == nil {
			t.Error("signed in with another token's secret")
		}
	})

	// A rotation leaves the grant outdated until the creator grants again.
	if err := alice.RevokeServiceAccountVault(ctx, serviceAccount.ID, deploy.ID); err != nil {
		t.Fatal(err)
	}
	vaults := requireValue[[]session.Vault](t)(alice.ListVaults(ctx))
	for _, vault := range vaults {
		if vault.ID == deploy.ID && !vault.NeedsRotation {
			t.Fatal("revoking the current key did not mark the vault for rotation")
		}
	}
	if read := requireValue[session.VaultReadResult](t)(machine.ReadVaults(ctx)); len(read.Vaults) != 0 {
		t.Fatalf("revoked vault still listed: %+v", read)
	}
	if _, err := alice.RotatePendingVaults(ctx); err != nil {
		t.Fatal(err)
	}
	rotated := requireValue[*session.Vault](t)(alice.FindVault(ctx, deploy.ID))
	if rotated.KeyGeneration != 2 || rotated.NeedsRotation {
		t.Fatalf("after rotation: %+v", rotated)
	}
	if err := alice.GrantServiceAccount(ctx, serviceAccount, deploy); !errors.Is(err, session.ErrKeyChanged) {
		t.Errorf("grant with the old key: %v", err)
	}
	if err := alice.GrantServiceAccount(ctx, serviceAccount, rotated); err != nil {
		t.Fatal(err)
	}
	read = requireValue[session.VaultReadResult](t)(machine.ReadVaults(ctx))
	if len(read.Vaults) != 1 || read.Vaults[0].KeyGeneration != 2 {
		t.Fatalf("after grant again: %+v", read)
	}
	if items := requireValue[session.ItemReadResult](t)(machine.ReadItems(ctx, &read.Vaults[0])); len(items.Items) != 1 {
		t.Fatalf("items after grant again: %+v", items)
	}

	// Expiry ends sign-ins and sessions.
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(ctx)
	if _, err := connection.Exec(ctx, `UPDATE service_accounts SET expires_at = now() - interval '1 second' WHERE id = $1`, serviceAccount.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := machine.ReadVaults(ctx); !apiclient.IsStatus(err, http.StatusUnauthorized) {
		t.Errorf("session of an expired service account: %v", err)
	}
	if _, err := signInTestServiceAccount(t, baseURL, created.Token); err == nil {
		t.Error("an expired service account signed in")
	}
	if _, err := connection.Exec(ctx, `UPDATE service_accounts SET expires_at = now() + interval '1 day' WHERE id = $1`, serviceAccount.ID); err != nil {
		t.Fatal(err)
	}

	// Deleting it ends its sessions at once and marks the vault it held for rotation.
	machine = requireValue[*session.ServiceAccountSession](t)(signInTestServiceAccount(t, baseURL, created.Token))
	if err := alice.DeleteServiceAccount(ctx, serviceAccount.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := machine.ReadVaults(ctx); !apiclient.IsStatus(err, http.StatusUnauthorized) {
		t.Errorf("session after deletion: %v", err)
	}
	if _, err := signInTestServiceAccount(t, baseURL, created.Token); err == nil {
		t.Error("a deleted service account signed in")
	}
	if vault := requireValue[*session.Vault](t)(alice.FindVault(ctx, deploy.ID)); !vault.NeedsRotation {
		t.Error("deleting the service account did not mark its vault for rotation")
	}
	var auditCount int
	if err := connection.QueryRow(ctx, `SELECT count(DISTINCT type) FROM audit_events WHERE type LIKE 'service_account_%'`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 5 {
		t.Errorf("%d service account audit types recorded", auditCount)
	}
}

func TestServiceAccountTokenParsing(t *testing.T) {
	for _, text := range []string{
		"", "hisar_sa1.", "hisar_sa1.not-a-uuid.AAAA.aHR0cHM6Ly9oaXNhci50ZXN0",
		"hisar_sa1.0190a1b2-c3d4-4e5f-8a6b-7c8d9e0f1a2b.AAAA.aHR0cHM6Ly9oaXNhci50ZXN0",
	} {
		if _, err := session.ParseServiceAccountToken(text); !errors.Is(err, session.ErrBadServiceAccountToken) {
			t.Errorf("%q: %v", text, err)
		}
	}
}
