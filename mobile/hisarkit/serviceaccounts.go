package hisarkit

import (
	"encoding/json"
	"errors"
	"slices"

	"github.com/tryhisar/hisar/core/app"
)

// Service accounts (docs/docs/security/service-accounts.md): tokens that let CI read the vaults the user gives them. Their sign-ins that wait for
// approval come through ListAllPendingApproval and are answered with ApproveApproval and DenyApproval.

// ListAllServiceAccount returns the user's service accounts as []app.ServiceAccount JSON ({"id", "name", "createdAt",
// "expiresAt", "lastUsedAt" ("" when never), "isExpired", "requireApproval", "vaults": [{"vaultId", "vaultName",
// "isOutdated"}]}), oldest first.
func (hisar *Hisar) ListAllServiceAccount() (string, error) {
	return encodeJSON(hisar.service.ListServiceAccounts())
}

// CreateServiceAccount creates a service account that expires in lifetimeDays (90 when 0), gives it the vaults in
// vaultIDsJSON (a JSON array of IDs), and returns app.CreatedServiceAccount JSON ({"serviceAccount", "token",
// "grantErrors"}). The token is shown once and never stored.
func (hisar *Hisar) CreateServiceAccount(name string, lifetimeDays int, isApprovalRequired bool, vaultIDsJSON string) (string, error) {
	vaultIDs := []string{}
	if vaultIDsJSON != "" {
		if err := json.Unmarshal([]byte(vaultIDsJSON), &vaultIDs); err != nil {
			return "", errors.New("hisarkit: the vault IDs are not a JSON array")
		}
	}
	return encodeJSON(hisar.service.CreateServiceAccount(name, lifetimeDays, isApprovalRequired, vaultIDs))
}

// GrantServiceAccountVault gives the service account read access to a shared vault the user owns, or the vault's new
// key after a rotation.
func (hisar *Hisar) GrantServiceAccountVault(serviceAccountID, vaultID string) error {
	return hisar.service.GrantServiceAccountVault(serviceAccountID, vaultID)
}

// RevokeServiceAccountVault takes one vault back and returns app.ServiceAccountRevocation JSON ({"rotatedCount",
// "rotationError"}).
func (hisar *Hisar) RevokeServiceAccountVault(serviceAccountID, vaultID string) (string, error) {
	return encodeJSON(hisar.service.RevokeServiceAccountVault(serviceAccountID, vaultID))
}

// DeleteServiceAccount deletes the service account, whose token stops working at once, and returns
// app.ServiceAccountRevocation JSON.
func (hisar *Hisar) DeleteServiceAccount(serviceAccountID string) (string, error) {
	return encodeJSON(hisar.service.DeleteServiceAccount(serviceAccountID))
}

// RequireServiceAccountApproval makes every later sign-in of the service account wait for the user's approval; it
// cannot be turned off.
func (hisar *Hisar) RequireServiceAccountApproval(serviceAccountID string) error {
	return hisar.service.RequireServiceAccountApproval(serviceAccountID)
}

// isServiceAccountApproval reports whether a waiting request is a service account's sign-in, which the phone answers
// even when it does not answer the Mac's requests: no Mac is asking.
func (hisar *Hisar) isServiceAccountApproval(requestID string) bool {
	if !isServiceAccountApprovalListed {
		return false
	}
	requests, err := hisar.service.ListServiceAccountApprovals()
	return err == nil && slices.ContainsFunc(requests, func(request app.PhoneApprovalRequest) bool { return request.RequestID == requestID })
}
