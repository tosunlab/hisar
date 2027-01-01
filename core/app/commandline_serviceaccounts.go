package app

import (
	"context"
	"errors"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/session"
)

// answerServiceAccountRequest answers the requests of FeatureServiceAccounts (§5.12); isHandled is false for every other
// type. These are methods of the bridge, not of Service, so the UI has no binding that hands out a token.
func (bridge *CommandLineBridge) answerServiceAccountRequest(request *cliprotocol.Request) (result any, isHandled bool, err error) {
	s := bridge.service
	switch request.Type {
	case cliprotocol.TypeListServiceAccount:
		result, err := s.listCommandLineServiceAccounts()
		return result, true, err
	case cliprotocol.TypeCreateServiceAccount:
		result, err := s.createCommandLineServiceAccount(request.Name, request.LifetimeDays)
		return result, true, err
	case cliprotocol.TypeGrantServiceAccountVault:
		return nil, true, s.grantCommandLineServiceAccount(request.ServiceAccountID, request.VaultID)
	case cliprotocol.TypeRevokeServiceAccountVault, cliprotocol.TypeDeleteServiceAccount:
		result, err := s.revokeCommandLineServiceAccount(request.ServiceAccountID, request.VaultID, request.Type == cliprotocol.TypeDeleteServiceAccount)
		return result, true, err
	}
	return nil, false, nil
}

// ConvertToCommandLineServiceAccount is shared with hisar's standalone backend.
func ConvertToCommandLineServiceAccount(account session.ServiceAccount) cliprotocol.ServiceAccount {
	result := cliprotocol.ServiceAccount{ID: account.ID, Name: account.Name, CreatedAt: account.CreatedAt, ExpiresAt: account.ExpiresAt,
		LastUsedAt: account.LastUsedAt, Vaults: []cliprotocol.ServiceAccountVault{}}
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

func (s *Service) createCommandLineServiceAccount(name string, lifetimeDays int) (cliprotocol.ServiceAccountCreatedResult, error) {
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
	created, err := s.unlockedSession.CreateServiceAccount(ctx, name, lifetime)
	if err != nil {
		return cliprotocol.ServiceAccountCreatedResult{}, convertError(err)
	}
	return cliprotocol.ServiceAccountCreatedResult{ServiceAccount: ConvertToCommandLineServiceAccount(created.ServiceAccount), Token: created.Token}, nil
}

func (s *Service) grantCommandLineServiceAccount(serviceAccountID, vaultID string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	account, err := s.unlockedSession.FindServiceAccount(ctx, serviceAccountID)
	if err != nil {
		return convertError(err)
	}
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	err = s.unlockedSession.GrantServiceAccount(ctx, account, vault)
	if errors.Is(err, session.ErrKeyChanged) || apiclient.IsKeyChanged(err) {
		// Another device rotated the vault: reload its key and wrap that one.
		if err := s.loadVaults(ctx); err != nil {
			return err
		}
		if vault, err = s.findVault(ctx, vaultID); err != nil {
			return err
		}
		err = s.unlockedSession.GrantServiceAccount(ctx, account, vault)
	}
	return convertError(err)
}

// revokeCommandLineServiceAccount takes one vault back, or deletes the service account, then rotates the vaults whose
// current key it held.
func (s *Service) revokeCommandLineServiceAccount(serviceAccountID, vaultID string, isDeleting bool) (cliprotocol.ServiceAccountRevokedResult, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return cliprotocol.ServiceAccountRevokedResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var err error
	if isDeleting {
		err = s.unlockedSession.DeleteServiceAccount(ctx, serviceAccountID)
	} else {
		err = s.unlockedSession.RevokeServiceAccountVault(ctx, serviceAccountID, vaultID)
	}
	if err != nil {
		return cliprotocol.ServiceAccountRevokedResult{}, convertError(err)
	}
	result := cliprotocol.ServiceAccountRevokedResult{}
	rotated, err := s.unlockedSession.RotatePendingVaults(ctx)
	result.RotatedCount = len(rotated)
	if err != nil {
		result.RotationError = convertError(err).Error()
	}
	if err := s.loadVaults(ctx); err != nil && result.RotationError == "" {
		result.RotationError = err.Error()
	}
	return result, nil
}
