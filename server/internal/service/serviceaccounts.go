package service

import (
	"context"
	"crypto/ed25519"
	"crypto/subtle"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tryhisar/hisar/core/apitypes"
	approvalrequest "github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/server/internal/store"
)

// serviceAccountSessionLifetime is how long one sign-in of a service account lasts; it never slides (docs/docs/security/service-accounts.md).
const serviceAccountSessionLifetime = time.Hour

var (
	errServiceAccountSignIn   = newError(KindUnauthorized, "invalid or expired service account token")
	errInvalidServiceAccount  = newError(KindInvalid, "invalid service account")
	errServiceAccountExpired  = newError(KindConflict, "This service account expired. Create a new one.")
	errServiceAccountPersonal = newError(KindInvalid, "A Personal vault can't be given to a service account. Move the secrets it needs to a shared vault first.")
)

// ServiceAccountSession is a signed-in service account and the person who created it.
type ServiceAccountSession struct {
	ServiceAccountID string
	CreatedBy        string
	TokenHash        []byte
}

func (s *Service) CreateServiceAccount(ctx context.Context, actor Actor, request *apitypes.CreateServiceAccountRequest) (apitypes.ServiceAccount, error) {
	now := time.Now()
	lifetime := request.ExpiresAt.Sub(now)
	if !IsValidUUID(request.ID) || len(request.EncName) == 0 || len(request.EncName) > maxEncName ||
		len(request.Verifier) != 32 || len(request.EncKeyset) == 0 || len(request.EncKeyset) > 1024 ||
		len(request.Keys.KEM) == 0 || len(request.Keys.KEM) > 4096 || len(request.Keys.Sign) != ed25519.PublicKeySize ||
		len(request.Keys.KEMSig) != ed25519.SignatureSize || len(request.Keys.CreatorSignature) != ed25519.SignatureSize ||
		lifetime < apitypes.MinServiceAccountLifetime-time.Hour || lifetime > apitypes.MaxServiceAccountLifetime+time.Hour {
		return apitypes.ServiceAccount{}, errInvalidServiceAccount
	}
	publicKeys := crypt.PublicKeys{KEM: request.Keys.KEM, Sign: request.Keys.Sign, KEMSig: request.Keys.KEMSig}
	creator, err := s.store.GetAccountByID(ctx, actor.AccountID)
	if err != nil {
		return apitypes.ServiceAccount{}, err
	}
	// The server checks what it can, so a buggy client cannot store keys its own devices would later refuse to wrap to.
	if crypt.VerifyServiceAccountKeys(creator.SignPub, request.ID, actor.AccountID, publicKeys, request.Keys.CreatorSignature) != nil {
		return apitypes.ServiceAccount{}, errInvalidServiceAccount
	}
	account := &store.ServiceAccount{
		ID: request.ID, CreatedBy: actor.AccountID, EncName: request.EncName, Verifier: request.Verifier, EncKeyset: request.EncKeyset,
		KEMPub: request.Keys.KEM, SignPub: request.Keys.Sign, KEMSig: request.Keys.KEMSig, CreatorSig: request.Keys.CreatorSignature,
		ExpiresAt: request.ExpiresAt.UTC(), RequireApproval: request.RequireApproval,
	}
	switch err := s.store.CreateServiceAccount(ctx, account); {
	case errors.Is(err, store.ErrExists):
		return apitypes.ServiceAccount{}, newError(KindConflict, "a service account with this ID exists")
	case err != nil:
		return apitypes.ServiceAccount{}, err
	}
	s.recordAudit(ctx, actor, auditServiceAccountCreated, map[string]any{"serviceAccount": request.ID, "expiresAt": account.ExpiresAt.Format(time.RFC3339), "requireApproval": request.RequireApproval})
	account.CreatedAt = now
	return convertToProtoServiceAccount(account), nil
}

func convertToProtoServiceAccount(account *store.ServiceAccount) apitypes.ServiceAccount {
	result := apitypes.ServiceAccount{
		ID: account.ID, EncName: account.EncName, CreatedAt: account.CreatedAt, ExpiresAt: account.ExpiresAt, LastUsedAt: account.LastUsedAt,
		Keys:   apitypes.ServiceAccountKeys{KEM: account.KEMPub, Sign: account.SignPub, KEMSig: account.KEMSig, CreatorSignature: account.CreatorSig},
		Vaults: []apitypes.ServiceAccountGrant{}, RequireApproval: account.RequireApproval,
	}
	for _, grant := range account.Grants {
		result.Vaults = append(result.Vaults, apitypes.ServiceAccountGrant{VaultID: grant.VaultID, KeyGeneration: grant.KeyGeneration, GrantedAt: grant.GrantedAt})
	}
	return result
}

func (s *Service) ListServiceAccounts(ctx context.Context, actor Actor) ([]apitypes.ServiceAccount, error) {
	accounts, err := s.store.ListServiceAccounts(ctx, actor.AccountID)
	if err != nil {
		return nil, err
	}
	result := make([]apitypes.ServiceAccount, 0, len(accounts))
	for index := range accounts {
		result = append(result, convertToProtoServiceAccount(&accounts[index]))
	}
	return result, nil
}

func (s *Service) GrantServiceAccountVault(ctx context.Context, actor Actor, serviceAccountID, vaultID string, request *apitypes.GrantServiceAccountVaultRequest) error {
	if !IsValidUUID(serviceAccountID) || !IsValidUUID(vaultID) {
		return ErrNotFound
	}
	if len(request.WrappedKey) == 0 || len(request.WrappedKey) > maxWrappedKey || request.KeyGeneration < 1 {
		return newError(KindInvalid, "invalid wrapped key")
	}
	err := s.store.GrantServiceAccountVault(ctx, actor.AccountID, serviceAccountID, vaultID, request.WrappedKey, request.KeyGeneration)
	switch {
	case errors.Is(err, store.ErrServiceAccountExpired):
		return errServiceAccountExpired
	case errors.Is(err, store.ErrServiceAccountPersonal):
		return errServiceAccountPersonal
	case errors.Is(err, store.ErrRotationPending):
		return convertTransitionError(err)
	case errors.Is(err, store.ErrStaleKeyGeneration):
		return ErrKeyChanged
	case errors.Is(err, store.ErrNotOwner):
		return ErrOwnerOnly
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case err != nil:
		return err
	}
	s.recordAudit(ctx, actor, auditServiceAccountVaultGranted, map[string]any{"serviceAccount": serviceAccountID, "vault": vaultID, "keyGeneration": request.KeyGeneration})
	return nil
}

// RevokeServiceAccountVault and DeleteServiceAccount mark the vaults whose current key the service account held for
// rotation, and tell their members, whose owners' apps then rotate them.
func (s *Service) RevokeServiceAccountVault(ctx context.Context, actor Actor, serviceAccountID, vaultID string) error {
	if !IsValidUUID(serviceAccountID) || !IsValidUUID(vaultID) {
		return ErrNotFound
	}
	rotatedVaultIDs, err := s.store.RevokeServiceAccountVault(ctx, actor.AccountID, serviceAccountID, vaultID)
	if err := convertServiceAccountRemovalError(err); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, auditServiceAccountVaultRevoked, map[string]any{"serviceAccount": serviceAccountID, "vault": vaultID, "rotationPending": len(rotatedVaultIDs) != 0})
	s.publishRotationPending(ctx, rotatedVaultIDs)
	return nil
}

func (s *Service) DeleteServiceAccount(ctx context.Context, actor Actor, serviceAccountID string) error {
	if !IsValidUUID(serviceAccountID) {
		return ErrNotFound
	}
	rotatedVaultIDs, err := s.store.DeleteServiceAccount(ctx, actor.AccountID, serviceAccountID)
	if err := convertServiceAccountRemovalError(err); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, auditServiceAccountRevoked, map[string]any{"serviceAccount": serviceAccountID, "rotatedVaults": rotatedVaultIDs})
	s.publishRotationPending(ctx, rotatedVaultIDs)
	return nil
}

func convertServiceAccountRemovalError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, store.ErrConflict):
		return newError(KindConflict, "the service account's vaults changed meanwhile; try again")
	}
	return err
}

func (s *Service) publishRotationPending(ctx context.Context, vaultIDs []string) {
	for _, vaultID := range vaultIDs {
		s.publishVaultsChangedToMembers(ctx, vaultID)
	}
}

// SignInServiceAccount checks a token's auth key against the stored verifier in constant time and starts a session.
// Every refusal is the same 401, so the answer says nothing about which part was wrong.
func (s *Service) SignInServiceAccount(ctx context.Context, actor Actor, request *apitypes.ServiceAccountSignInRequest) (apitypes.ServiceAccountSignInResponse, error) {
	if !IsValidUUID(request.ServiceAccountID) || len(request.AuthKey) != crypt.KeySize {
		return apitypes.ServiceAccountSignInResponse{}, errServiceAccountSignIn
	}
	account, err := s.store.GetServiceAccountForSignIn(ctx, request.ServiceAccountID)
	if errors.Is(err, store.ErrNotFound) {
		return apitypes.ServiceAccountSignInResponse{}, errServiceAccountSignIn
	}
	if err != nil {
		return apitypes.ServiceAccountSignInResponse{}, err
	}
	presented := crypt.ComputeServiceAccountVerifier(request.ServiceAccountID, request.AuthKey)
	if subtle.ConstantTimeCompare(presented, account.Verifier) != 1 {
		return apitypes.ServiceAccountSignInResponse{}, errServiceAccountSignIn
	}
	if account.RequireApproval {
		if request.ApprovalRequestID == "" {
			return s.requestServiceAccountApproval(ctx, actor, account, request.Context)
		}
		waiting, err := s.claimServiceAccountApproval(account, request.ApprovalRequestID)
		if err != nil {
			return apitypes.ServiceAccountSignInResponse{}, err
		}
		if waiting != nil {
			return *waiting, nil
		}
	}
	token := generateToken()
	expiresAt := time.Now().Add(serviceAccountSessionLifetime)
	if account.ExpiresAt.Before(expiresAt) {
		expiresAt = account.ExpiresAt
	}
	switch err := s.store.CreateServiceAccountSession(ctx, account.ID, hashToken(token), expiresAt); {
	case errors.Is(err, store.ErrNotFound):
		return apitypes.ServiceAccountSignInResponse{}, errServiceAccountSignIn
	case err != nil:
		return apitypes.ServiceAccountSignInResponse{}, err
	}
	s.recordAudit(ctx, Actor{AccountID: account.CreatedBy, IP: actor.IP}, auditServiceAccountUsed, map[string]string{"serviceAccount": account.ID})
	return apitypes.ServiceAccountSignInResponse{Token: token, ExpiresAt: expiresAt, ServiceAccount: apitypes.ServiceAccountCredentials{
		ID: account.ID, EncKeyset: account.EncKeyset, ExpiresAt: account.ExpiresAt, KEM: account.KEMPub, Sign: account.SignPub,
	}}, nil
}

const (
	// maxOpenServiceAccountApprovals bounds the sign-ins of one service account waiting at once, and
	// maxOpenServiceAccountApprovalsPerAccount those of all of one person's service accounts, so a leaked token cannot
	// flood its creator's devices.
	maxOpenServiceAccountApprovals           = 4
	maxOpenServiceAccountApprovalsPerAccount = 8
	serviceAccountApprovalPurpose            = "sign in to read secrets"
)

var (
	errServiceAccountApprovalDenied  = newError(KindForbidden, "The sign-in was denied.")
	errServiceAccountApprovalExpired = newError(KindGone, "Nobody approved the sign-in in time.")
	errServiceAccountApprovalBusy    = newError(KindTooManyRequests, "Sign-ins of this service account are already waiting for approval; try again when they are answered or expired.")
)

// cleanServiceAccountContext keeps what a runner says about itself to one bounded line without control characters.
func cleanServiceAccountContext(text string) string {
	text = strings.Map(func(character rune) rune {
		if unicode.IsControl(character) || character == utf8.RuneError {
			return ' '
		}
		return character
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > apitypes.MaxServiceAccountContextLength {
		text = string([]rune(text)[:apitypes.MaxServiceAccountContextLength-1]) + "…"
	}
	return text
}

// requestServiceAccountApproval writes and seals an approval request of kind service-account to the creator, puts it
// in the relay and answers 202 with its ID: nothing that opens a vault (docs/docs/security/service-accounts.md).
func (s *Service) requestServiceAccountApproval(ctx context.Context, actor Actor, account *store.ServiceAccount, runnerContext string) (apitypes.ServiceAccountSignInResponse, error) {
	creator, err := s.store.GetAccountByID(ctx, account.CreatedBy)
	if err != nil {
		return apitypes.ServiceAccountSignInResponse{}, err
	}
	vaults, err := s.store.ListServiceAccountVaults(ctx, account.ID)
	if err != nil {
		return apitypes.ServiceAccountSignInResponse{}, err
	}
	vaultIDs := make([]string, 0, len(vaults))
	for _, vault := range vaults {
		vaultIDs = append(vaultIDs, vault.ID)
	}
	relay := s.Approvals
	relay.mutex.Lock()
	now := relay.now()
	request := approvalrequest.NewRequest(account.ID, "service account", approvalrequest.Description{
		Kind: approvalrequest.KindServiceAccount, Purpose: serviceAccountApprovalPurpose, Host: actor.IP,
		ServiceAccountID: account.ID, VaultIDs: vaultIDs, Context: cleanServiceAccountContext(runnerContext),
	}, now, ApprovalMaximumLifetime)
	relay.mutex.Unlock()
	sealedRequest, err := approvalrequest.SealRequestToKey(creator.KEMPub, creator.ID, request)
	if err != nil {
		return apitypes.ServiceAccountSignInResponse{}, err
	}
	relay.mutex.Lock()
	relay.removeExpired(now)
	approvals := relay.approvalsByAccount[creator.ID]
	if approvals == nil {
		approvals = map[string]*storedApproval{}
		relay.approvalsByAccount[creator.ID] = approvals
	}
	openCount, openForServiceAccount := 0, 0
	for _, stored := range approvals {
		if stored.serviceAccountID != "" && stored.isOpen(now) {
			openCount++
			if stored.serviceAccountID == account.ID {
				openForServiceAccount++
			}
		}
	}
	if openForServiceAccount >= maxOpenServiceAccountApprovals || openCount >= maxOpenServiceAccountApprovalsPerAccount {
		relay.mutex.Unlock()
		return apitypes.ServiceAccountSignInResponse{}, errServiceAccountApprovalBusy
	}
	approvals[request.RequestID] = &storedApproval{
		requestID:        request.RequestID,
		accountID:        creator.ID,
		sealedRequest:    sealedRequest,
		createdAt:        now,
		expiresAt:        request.ExpiresAt,
		serviceAccountID: account.ID,
	}
	relay.mutex.Unlock()
	s.recordAudit(ctx, Actor{AccountID: creator.ID, IP: actor.IP}, auditServiceAccountApprovalRequested, map[string]string{"serviceAccount": account.ID, "request": request.RequestID})
	s.publishApprovalEvent(creator.ID, apitypes.EventApprovalRequested, request.RequestID)
	s.notifyPhones(creator.ID, apitypes.PushMessage{Kind: apitypes.PushKindApproval}, "", nil)
	s.startApprovalLiveActivities(creator.ID, "", request.RequestID, request.ExpiresAt)
	expiresAt := request.ExpiresAt
	return apitypes.ServiceAccountSignInResponse{ApprovalRequestID: request.RequestID, ApprovalExpiresAt: &expiresAt}, nil
}

// claimServiceAccountApproval returns the 202 answer while the request waits, nil once it was approved (spending it),
// and a refusal when it was denied, expired, already claimed or is not this service account's.
func (s *Service) claimServiceAccountApproval(account *store.ServiceAccount, requestID string) (*apitypes.ServiceAccountSignInResponse, error) {
	if !isValidApprovalRequestID(requestID) {
		return nil, errServiceAccountApprovalExpired
	}
	relay := s.Approvals
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	now := relay.now()
	stored := relay.find(account.CreatedBy, requestID, now)
	switch {
	case stored == nil || stored.serviceAccountID != account.ID || stored.isClaimed:
		return nil, errServiceAccountApprovalExpired
	case stored.decision == approvalrequest.DecisionDeny:
		stored.isClaimed = true
		return nil, errServiceAccountApprovalDenied
	case stored.decision == approvalrequest.DecisionApprove:
		stored.isClaimed = true
		return nil, nil
	case !now.Before(stored.expiresAt):
		return nil, errServiceAccountApprovalExpired
	}
	expiresAt := stored.expiresAt
	return &apitypes.ServiceAccountSignInResponse{ApprovalRequestID: stored.requestID, ApprovalExpiresAt: &expiresAt}, nil
}

// RequireServiceAccountApproval turns approval on; turning it off is refused (docs/docs/security/service-accounts.md).
func (s *Service) RequireServiceAccountApproval(ctx context.Context, actor Actor, serviceAccountID string, request *apitypes.UpdateServiceAccountRequest) error {
	if !IsValidUUID(serviceAccountID) {
		return ErrNotFound
	}
	if !request.RequireApproval {
		return newError(KindInvalid, "Approval can't be turned off. Create a new service account without it instead.")
	}
	wasChanged, err := s.store.RequireServiceAccountApproval(ctx, actor.AccountID, serviceAccountID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if wasChanged {
		s.recordAudit(ctx, actor, auditServiceAccountApprovalRequired, map[string]string{"serviceAccount": serviceAccountID})
	}
	return nil
}

// AuthenticateServiceAccount returns the live service-account session of a bearer token, or store.ErrNotFound.
func (s *Service) AuthenticateServiceAccount(ctx context.Context, token string) (*ServiceAccountSession, error) {
	tokenHash := hashToken(token)
	serviceAccountID, createdBy, err := s.store.GetServiceAccountSession(ctx, tokenHash)
	if err != nil {
		return nil, err
	}
	return &ServiceAccountSession{ServiceAccountID: serviceAccountID, CreatedBy: createdBy, TokenHash: tokenHash}, nil
}

func (s *Service) SignOutServiceAccount(ctx context.Context, session *ServiceAccountSession) error {
	return s.store.DeleteServiceAccountSession(ctx, session.TokenHash)
}

func (s *Service) ListServiceAccountVaults(ctx context.Context, session *ServiceAccountSession) ([]apitypes.ServiceAccountVault, error) {
	vaults, err := s.store.ListServiceAccountVaults(ctx, session.ServiceAccountID)
	if err != nil {
		return nil, err
	}
	result := make([]apitypes.ServiceAccountVault, 0, len(vaults))
	for _, vault := range vaults {
		result = append(result, apitypes.ServiceAccountVault{
			ID: vault.ID, Type: vault.Type, OrganizationID: vault.OrganizationID, EncName: vault.EncName, Seq: vault.Seq,
			KeyGeneration: vault.KeyGeneration, WrappedKey: vault.WrappedKey, GrantKeyGeneration: vault.GrantKeyGeneration,
		})
	}
	return result, nil
}

// ListServiceAccountChanges pages a vault's changes as ListChanges does, for a vault the service account reads.
func (s *Service) ListServiceAccountChanges(ctx context.Context, session *ServiceAccountSession, vaultID string, since int64, limit int) (apitypes.ChangesResponse, error) {
	if !IsValidUUID(vaultID) {
		return apitypes.ChangesResponse{}, ErrNotFound
	}
	if since < 0 {
		return apitypes.ChangesResponse{}, newError(KindInvalid, "invalid since")
	}
	if limit < 1 || limit > MaxChangeLimit {
		return apitypes.ChangesResponse{}, newError(KindInvalid, "invalid limit")
	}
	items, vaultSeq, generation, isMore, err := s.store.ListServiceAccountChanges(ctx, session.ServiceAccountID, vaultID, since, limit, maxChangeBytes)
	if errors.Is(err, store.ErrNotFound) {
		return apitypes.ChangesResponse{}, ErrNotFound
	}
	if err != nil {
		return apitypes.ChangesResponse{}, err
	}
	response := apitypes.ChangesResponse{Items: make([]apitypes.Item, 0, len(items)), NextSeq: vaultSeq, KeyGeneration: generation}
	for index := range items {
		response.Items = append(response.Items, convertToProtoItem(&items[index]))
	}
	if isMore {
		response.More = true
		response.NextSeq = items[len(items)-1].Seq
	} else if len(items) > 0 {
		response.NextSeq = max(vaultSeq, items[len(items)-1].Seq)
	}
	return response, nil
}
