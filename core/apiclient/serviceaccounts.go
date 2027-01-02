package apiclient

import (
	"context"
	"net/url"
	"strconv"

	"github.com/tryhisar/hisar/core/apitypes"
)

func serviceAccountPath(serviceAccountID string) string {
	return "/api/v1/service-accounts/" + url.PathEscape(serviceAccountID)
}

func (c *Client) CreateServiceAccount(ctx context.Context, request *apitypes.CreateServiceAccountRequest) (*apitypes.ServiceAccount, error) {
	var response apitypes.ServiceAccount
	return &response, c.sendRequest(ctx, "POST", "/api/v1/service-accounts", nil, request, &response, nil)
}

func (c *Client) ListServiceAccounts(ctx context.Context) ([]apitypes.ServiceAccount, error) {
	var response []apitypes.ServiceAccount
	return response, c.sendRequest(ctx, "GET", "/api/v1/service-accounts", nil, nil, &response, nil)
}

func (c *Client) DeleteServiceAccount(ctx context.Context, serviceAccountID string) error {
	return c.sendRequest(ctx, "DELETE", serviceAccountPath(serviceAccountID), nil, nil, nil, nil)
}

// RequireServiceAccountApproval turns approval on for every later sign-in of the service account (docs/docs/security/service-accounts.md).
func (c *Client) RequireServiceAccountApproval(ctx context.Context, serviceAccountID string) error {
	return c.sendRequest(ctx, "PATCH", serviceAccountPath(serviceAccountID), nil, &apitypes.UpdateServiceAccountRequest{RequireApproval: true}, nil, nil)
}

func (c *Client) GrantServiceAccountVault(ctx context.Context, serviceAccountID, vaultID string, request *apitypes.GrantServiceAccountVaultRequest) error {
	return c.sendRequest(ctx, "PUT", serviceAccountPath(serviceAccountID)+"/vaults/"+url.PathEscape(vaultID), nil, request, nil, nil)
}

func (c *Client) RevokeServiceAccountVault(ctx context.Context, serviceAccountID, vaultID string) error {
	return c.sendRequest(ctx, "DELETE", serviceAccountPath(serviceAccountID)+"/vaults/"+url.PathEscape(vaultID), nil, nil, nil, nil)
}

// SignInServiceAccount needs no session; the caller sets Token to the answer's token for the service account routes.
func (c *Client) SignInServiceAccount(ctx context.Context, request *apitypes.ServiceAccountSignInRequest) (*apitypes.ServiceAccountSignInResponse, error) {
	var response apitypes.ServiceAccountSignInResponse
	return &response, c.sendRequest(ctx, "POST", "/api/v1/service-account/sign-in", nil, request, &response, nil)
}

func (c *Client) SignOutServiceAccount(ctx context.Context) error {
	return c.sendRequest(ctx, "POST", "/api/v1/service-account/sign-out", nil, nil, nil, nil)
}

func (c *Client) ListServiceAccountVaults(ctx context.Context) ([]apitypes.ServiceAccountVault, error) {
	var response []apitypes.ServiceAccountVault
	return response, c.sendRequest(ctx, "GET", "/api/v1/service-account/vaults", nil, nil, &response, nil)
}

func (c *Client) ListServiceAccountChanges(ctx context.Context, vaultID string, since int64, limit int) (*apitypes.ChangesResponse, error) {
	var response apitypes.ChangesResponse
	query := url.Values{"since": {strconv.FormatInt(since, 10)}}
	if limit > 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	return &response, c.sendRequest(ctx, "GET", "/api/v1/service-account/vaults/"+url.PathEscape(vaultID)+"/changes?"+query.Encode(), nil, nil, &response, nil)
}
