package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/session"
)

// Service accounts (docs/docs/security/service-accounts.md) for the Mac's Settings and the iPhone: the people side. The token is returned once, by
// CreateServiceAccount, and never stored.

const serviceAccountRequestTimeout = 30 * time.Second

// ServiceAccountVault is a vault a service account reads. IsOutdated means the vault was rotated after the grant, so
// the service account cannot open it until it is given again.
type ServiceAccountVault struct {
	VaultID    string `json:"vaultId"`
	VaultName  string `json:"vaultName"`
	IsOutdated bool   `json:"isOutdated"`
}

// ServiceAccount is one of this account's service accounts; times are RFC 3339, LastUsedAt is "" when never used.
type ServiceAccount struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	CreatedAt       string                `json:"createdAt"`
	ExpiresAt       string                `json:"expiresAt"`
	LastUsedAt      string                `json:"lastUsedAt"`
	IsExpired       bool                  `json:"isExpired"`
	RequireApproval bool                  `json:"requireApproval"`
	Vaults          []ServiceAccountVault `json:"vaults"`
}

// CreatedServiceAccount carries the token, shown once. GrantErrors are the vaults that could not be given, as sentences.
type CreatedServiceAccount struct {
	ServiceAccount ServiceAccount `json:"serviceAccount"`
	Token          string         `json:"token"`
	GrantErrors    []string       `json:"grantErrors"`
}

// ServiceAccountRevocation says how many vaults were rotated because the service account held their key, and why the
// rest still wait for an owner's next sync.
type ServiceAccountRevocation struct {
	RotatedCount  int    `json:"rotatedCount"`
	RotationError string `json:"rotationError"`
}

// convertToServiceAccount names the vaults from this device's vaults; the caller holds the mutex.
func (s *Service) convertToServiceAccount(account session.ServiceAccount) ServiceAccount {
	result := ServiceAccount{
		ID: account.ID, Name: account.Name, CreatedAt: account.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: account.ExpiresAt.UTC().Format(time.RFC3339), IsExpired: !account.ExpiresAt.After(s.config.Now()),
		RequireApproval: account.RequireApproval, Vaults: []ServiceAccountVault{},
	}
	if result.Name == "" {
		result.Name = "Unnamed service account"
	}
	if account.LastUsedAt != nil {
		result.LastUsedAt = account.LastUsedAt.UTC().Format(time.RFC3339)
	}
	for _, grant := range account.Vaults {
		vault := ServiceAccountVault{VaultID: grant.VaultID, VaultName: "A vault you can't open here"}
		if known := s.vaultsByID[grant.VaultID]; known != nil {
			vault.VaultName = known.Name
			vault.IsOutdated = grant.KeyGeneration < max(known.KeyGeneration, 1)
		}
		result.Vaults = append(result.Vaults, vault)
	}
	slices.SortFunc(result.Vaults, func(first, second ServiceAccountVault) int {
		return strings.Compare(strings.ToLower(first.VaultName), strings.ToLower(second.VaultName))
	})
	return result
}

// ListServiceAccounts lists this account's service accounts, oldest first.
func (s *Service) ListServiceAccounts() ([]ServiceAccount, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), serviceAccountRequestTimeout)
	defer cancel()
	accounts, err := s.unlockedSession.ListServiceAccounts(ctx)
	if err != nil {
		return nil, convertError(err)
	}
	result := make([]ServiceAccount, 0, len(accounts))
	for _, account := range accounts {
		result = append(result, s.convertToServiceAccount(account))
	}
	return result, nil
}

// CreateServiceAccount creates a service account that expires in lifetimeDays (90 when 0), gives it the vaults, and
// returns its token, once. A vault it could not give is a sentence in GrantErrors; the service account still exists.
func (s *Service) CreateServiceAccount(name string, lifetimeDays int, isApprovalRequired bool, vaultIDs []string) (CreatedServiceAccount, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return CreatedServiceAccount{}, err
	}
	s.noteActivity()
	lifetime := apitypes.DefaultServiceAccountLifetime
	if lifetimeDays != 0 {
		lifetime = time.Duration(lifetimeDays) * 24 * time.Hour
	}
	ctx, cancel := context.WithTimeout(context.Background(), serviceAccountRequestTimeout)
	defer cancel()
	created, err := s.unlockedSession.CreateServiceAccount(ctx, name, lifetime, isApprovalRequired)
	if err != nil {
		return CreatedServiceAccount{}, convertError(err)
	}
	result := CreatedServiceAccount{Token: created.Token, GrantErrors: []string{}}
	for _, vaultID := range vaultIDs {
		if err := s.grantServiceAccountLocked(ctx, &created.ServiceAccount, vaultID); err != nil {
			vaultName := vaultID
			if vault := s.vaultsByID[vaultID]; vault != nil {
				vaultName = vault.Name
			}
			result.GrantErrors = append(result.GrantErrors, fmt.Sprintf("%s: %v", vaultName, err))
			continue
		}
		created.ServiceAccount.Vaults = append(created.ServiceAccount.Vaults, apitypes.ServiceAccountGrant{VaultID: vaultID, KeyGeneration: max(s.vaultsByID[vaultID].KeyGeneration, 1)})
	}
	result.ServiceAccount = s.convertToServiceAccount(created.ServiceAccount)
	return result, nil
}

// grantServiceAccountLocked wraps the vault's current key to the service account, reloading the vaults once when
// another device rotated it meanwhile; the caller holds the mutex.
func (s *Service) grantServiceAccountLocked(ctx context.Context, account *session.ServiceAccount, vaultID string) error {
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	err = s.unlockedSession.GrantServiceAccount(ctx, account, vault)
	if errors.Is(err, session.ErrKeyChanged) || apiclient.IsKeyChanged(err) {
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

// GrantServiceAccountVault gives the service account read access to a shared or organization vault this account owns,
// or gives it the vault's new key after a rotation.
func (s *Service) GrantServiceAccountVault(serviceAccountID, vaultID string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	s.noteActivity()
	ctx, cancel := context.WithTimeout(context.Background(), serviceAccountRequestTimeout)
	defer cancel()
	account, err := s.unlockedSession.FindServiceAccount(ctx, serviceAccountID)
	if err != nil {
		return convertError(err)
	}
	return s.grantServiceAccountLocked(ctx, account, vaultID)
}

// RevokeServiceAccountVault takes one vault back and rotates it when the service account held its current key.
func (s *Service) RevokeServiceAccountVault(serviceAccountID, vaultID string) (ServiceAccountRevocation, error) {
	return s.revokeServiceAccount(serviceAccountID, vaultID, false)
}

// DeleteServiceAccount deletes the service account, which ends its sessions at once, and rotates the vaults whose
// current key it held.
func (s *Service) DeleteServiceAccount(serviceAccountID string) (ServiceAccountRevocation, error) {
	return s.revokeServiceAccount(serviceAccountID, "", true)
}

func (s *Service) revokeServiceAccount(serviceAccountID, vaultID string, isDeleting bool) (ServiceAccountRevocation, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ServiceAccountRevocation{}, err
	}
	s.noteActivity()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var err error
	if isDeleting {
		err = s.unlockedSession.DeleteServiceAccount(ctx, serviceAccountID)
	} else {
		err = s.unlockedSession.RevokeServiceAccountVault(ctx, serviceAccountID, vaultID)
	}
	if err != nil {
		return ServiceAccountRevocation{}, convertError(err)
	}
	result := ServiceAccountRevocation{}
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

// RequireServiceAccountApproval makes every later sign-in of the service account wait for this account's approval. It
// cannot be turned off (docs/docs/security/service-accounts.md).
func (s *Service) RequireServiceAccountApproval(serviceAccountID string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	s.noteActivity()
	ctx, cancel := context.WithTimeout(context.Background(), serviceAccountRequestTimeout)
	defer cancel()
	return convertError(s.unlockedSession.RequireServiceAccountApproval(ctx, serviceAccountID))
}

// ListServiceAccountApprovals lists the sign-ins of this account's service accounts that wait for its approval.
func (s *Service) ListServiceAccountApprovals() ([]PhoneApprovalRequest, error) {
	requests, err := ListPendingPhoneApprovals(s)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(requests, func(request PhoneApprovalRequest) bool { return request.Kind != approval.KindServiceAccount }), nil
}

var errServiceAccountApprovalNeedsPassword = errors.New("Enter your master password to approve this sign-in.")

// AnswerServiceAccountApproval approves or denies a service account's sign-in from the Mac. Only service-account
// requests: every other request is answered on the phone, never by the Mac that asked. Approving asks for Touch ID,
// or checks password when it is not empty or Touch ID is unavailable; denying asks for neither.
func (s *Service) AnswerServiceAccountApproval(requestID string, isApproved bool, password string) error {
	if isApproved {
		if err := s.authenticateServiceAccountApproval(password); err != nil {
			return err
		}
	}
	requests, err := s.ListServiceAccountApprovals()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(requests, func(request PhoneApprovalRequest) bool { return request.RequestID == requestID }) {
		return errPhoneApprovalGone
	}
	return AnswerPhoneApproval(s, requestID, isApproved, false)
}

func (s *Service) authenticateServiceAccountApproval(password string) error {
	s.mutex.Lock()
	err := s.requireUnlocked()
	s.mutex.Unlock()
	if err != nil {
		return err
	}
	switch {
	case password != "":
		_, _, err := s.loadVerifiedSecretKey(password)
		return err
	case s.isTouchIDAvailable():
		s.biometricMutex.Lock()
		defer s.biometricMutex.Unlock()
		return s.config.Biometric.Authenticate("approve a service account's sign-in")
	}
	return errServiceAccountApprovalNeedsPassword
}
