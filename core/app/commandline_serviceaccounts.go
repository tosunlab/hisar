package app

import (
	"context"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/session"
)

// answerServiceAccountRequest answers the requests of FeatureServiceAccounts (docs/docs/security/service-accounts.md); isHandled is false for every other
// type. These are methods of the bridge, not of Service, so the UI has no binding that hands out a token.
func (bridge *CommandLineBridge) answerServiceAccountRequest(request *cliprotocol.Request) (result any, isHandled bool, err error) {
	s := bridge.service
	switch request.Type {
	case cliprotocol.TypeListServiceAccount:
		result, err := s.listCommandLineServiceAccounts()
		return result, true, err
	case cliprotocol.TypeCreateServiceAccount:
		result, err := s.createCommandLineServiceAccount(request.Name, request.LifetimeDays, request.IsApprovalRequired)
		return result, true, err
	case cliprotocol.TypeRequireServiceAccountApproval:
		return nil, true, s.RequireServiceAccountApproval(request.ServiceAccountID)
	case cliprotocol.TypeGrantServiceAccountVault:
		return nil, true, s.GrantServiceAccountVault(request.ServiceAccountID, request.VaultID)
	case cliprotocol.TypeRevokeServiceAccountVault, cliprotocol.TypeDeleteServiceAccount:
		revocation, err := s.revokeServiceAccount(request.ServiceAccountID, request.VaultID, request.Type == cliprotocol.TypeDeleteServiceAccount)
		return cliprotocol.ServiceAccountRevokedResult{RotatedCount: revocation.RotatedCount, RotationError: revocation.RotationError}, true, err
	}
	return nil, false, nil
}

// DescribeServiceAccountGrant names the service account and vault of a service-accounts.grant request for the approval
// window (clisocket.ServiceAccountDescriber); it returns an empty name when Hisar is locked or can't find them.
func (bridge *CommandLineBridge) DescribeServiceAccountGrant(request *cliprotocol.Request) (string, string, bool) {
	s := bridge.service
	if s.GetStatus().State != StateUnlocked {
		return "", "", false
	}
	accounts, err := s.ListServiceAccounts()
	if err != nil {
		return "", "", false
	}
	for _, account := range accounts {
		if account.ID != request.ServiceAccountID {
			continue
		}
		s.mutex.Lock()
		vaultName := ""
		if vault := s.vaultsByID[request.VaultID]; vault != nil {
			vaultName = vault.Name
		}
		s.mutex.Unlock()
		return account.Name, vaultName, account.RequireApproval
	}
	return "", "", false
}

// ConvertToCommandLineServiceAccount is shared with hisar's standalone backend.
func ConvertToCommandLineServiceAccount(account session.ServiceAccount) cliprotocol.ServiceAccount {
	result := cliprotocol.ServiceAccount{ID: account.ID, Name: account.Name, CreatedAt: account.CreatedAt, ExpiresAt: account.ExpiresAt,
		LastUsedAt: account.LastUsedAt, RequireApproval: account.RequireApproval, Vaults: []cliprotocol.ServiceAccountVault{}}
	for _, grant := range account.Vaults {
		result.Vaults = append(result.Vaults, cliprotocol.ServiceAccountVault{VaultID: grant.VaultID, KeyGeneration: grant.KeyGeneration})
	}
	return result
}

func (s *Service) listCommandLineServiceAccounts() (cliprotocol.ServiceAccountListResult, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	result := cliprotocol.ServiceAccountListResult{ServiceAccounts: []cliprotocol.ServiceAccount{}}
	if err := s.requireUnlocked(); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	accounts, err := s.unlockedSession.ListServiceAccounts(ctx)
	if err != nil {
		return result, convertError(err)
	}
	for _, account := range accounts {
		result.ServiceAccounts = append(result.ServiceAccounts, ConvertToCommandLineServiceAccount(account))
	}
	return result, nil
}

func (s *Service) createCommandLineServiceAccount(name string, lifetimeDays int, isApprovalRequired bool) (cliprotocol.ServiceAccountCreatedResult, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return cliprotocol.ServiceAccountCreatedResult{}, err
	}
	lifetime := apitypes.DefaultServiceAccountLifetime
	if lifetimeDays != 0 {
		lifetime = time.Duration(lifetimeDays) * 24 * time.Hour
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	created, err := s.unlockedSession.CreateServiceAccount(ctx, name, lifetime, isApprovalRequired)
	if err != nil {
		return cliprotocol.ServiceAccountCreatedResult{}, convertError(err)
	}
	return cliprotocol.ServiceAccountCreatedResult{ServiceAccount: ConvertToCommandLineServiceAccount(created.ServiceAccount), Token: created.Token}, nil
}
