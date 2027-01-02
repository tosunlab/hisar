package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/snapshot"
)

// serviceAccountTokenPrefix starts every service account token, so secret scanners can recognize one (docs/docs/security/service-accounts.md).
const serviceAccountTokenPrefix = "hisar_sa1."

var (
	ErrBadServiceAccountToken = errors.New("the service account token is not valid: copy the whole token that hisar service-account create printed")
	// ErrServiceAccountReadOnly refuses anything a service account would change.
	ErrServiceAccountReadOnly = errors.New("a service account only reads secrets; unset " + apitypes.ServiceAccountTokenEnvironment + " to change items as yourself")
	// ErrServiceAccountGrantOutdated: the vault was rotated after it was given to the service account.
	ErrServiceAccountGrantOutdated = errors.New("this vault's key changed after it was given to the service account; its creator must run hisar service-account grant again")
	ErrServiceAccountKeysChanged   = errors.New("the server returned service account keys this device did not create; Hisar did not give it the vault")
)

// ServiceAccountToken is what HISAR_SERVICE_ACCOUNT_TOKEN holds: the server, the service account ID and the secret.
type ServiceAccountToken struct {
	ServerURL        string
	ServiceAccountID string
	secret           []byte
}

// String encodes the token: hisar_sa1.<ID>.<secret>.<server>, the secret and the server in unpadded base64url.
func (token ServiceAccountToken) String() string {
	return serviceAccountTokenPrefix + token.ServiceAccountID + "." + base64.RawURLEncoding.EncodeToString(token.secret) + "." +
		base64.RawURLEncoding.EncodeToString([]byte(token.ServerURL))
}

func (token *ServiceAccountToken) Wipe() { clear(token.secret) }

// DeriveKeys derives the token's auth and unlock keys, for callers that speak to the sign-in route directly, such as
// tests that check what the server answers before an approval.
func (token ServiceAccountToken) DeriveKeys() (*crypt.ServiceAccountKeys, error) {
	return crypt.DeriveServiceAccountKeys(token.secret, token.ServiceAccountID)
}

// ParseServiceAccountToken reads a token, ignoring surrounding white space.
func ParseServiceAccountToken(text string) (ServiceAccountToken, error) {
	rest, isPrefixed := strings.CutPrefix(strings.TrimSpace(text), serviceAccountTokenPrefix)
	parts := strings.Split(rest, ".")
	if !isPrefixed || len(parts) != 3 {
		return ServiceAccountToken{}, ErrBadServiceAccountToken
	}
	serviceAccountID, err := uuid.Parse(parts[0])
	if err != nil || serviceAccountID.String() != parts[0] {
		return ServiceAccountToken{}, ErrBadServiceAccountToken
	}
	secret, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(secret) != crypt.ServiceAccountSecretSize {
		return ServiceAccountToken{}, ErrBadServiceAccountToken
	}
	server, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !utf8.Valid(server) {
		return ServiceAccountToken{}, ErrBadServiceAccountToken
	}
	parsed, err := url.Parse(string(server))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return ServiceAccountToken{}, ErrBadServiceAccountToken
	}
	return ServiceAccountToken{ServerURL: string(server), ServiceAccountID: parts[0], secret: secret}, nil
}

// ServiceAccountSession is a signed-in service account: it lists and reads the vaults it was given, and nothing else.
type ServiceAccountSession struct {
	Client           *apiclient.Client
	ServiceAccountID string
	ExpiresAt        time.Time
	keyset           *crypt.Keyset
}

var (
	// ErrServiceAccountApprovalDenied and ErrServiceAccountApprovalExpired end a sign-in that waited for approval.
	ErrServiceAccountApprovalDenied  = errors.New("the service account's creator denied this sign-in; nothing was read")
	ErrServiceAccountApprovalExpired = errors.New("nobody approved this sign-in in time; nothing was read. Start it again and approve it on one of the creator's devices")
)

// ServiceAccountSignInOptions are what a sign-in that waits for approval (docs/docs/security/service-accounts.md) tells the approver and its caller.
type ServiceAccountSignInOptions struct {
	// Context is what the runner says about itself, such as its CI provider, repository and run.
	Context string
	// OnWaiting is called once when the sign-in starts waiting for approval, with the request's expiry.
	OnWaiting func(expiresAt time.Time)
	// PollInterval is how often the sign-in asks whether it was approved; 3 seconds when zero.
	PollInterval time.Duration
}

// SignInServiceAccount signs in with a token on client, whose BaseURL should be the token's server. It opens the
// service account's keyset and checks it against the public keys the server lists.
func SignInServiceAccount(ctx context.Context, client *apiclient.Client, token ServiceAccountToken) (*ServiceAccountSession, error) {
	return SignInServiceAccountWithOptions(ctx, client, token, ServiceAccountSignInOptions{})
}

// SignInServiceAccountWithOptions is SignInServiceAccount that, for a service account that requires approval, waits
// until its creator approves, denies or lets the request expire.
func SignInServiceAccountWithOptions(ctx context.Context, client *apiclient.Client, token ServiceAccountToken, options ServiceAccountSignInOptions) (*ServiceAccountSession, error) {
	keys, err := crypt.DeriveServiceAccountKeys(token.secret, token.ServiceAccountID)
	if err != nil {
		return nil, ErrBadServiceAccountToken
	}
	defer keys.Wipe()
	request := &apitypes.ServiceAccountSignInRequest{ServiceAccountID: token.ServiceAccountID, AuthKey: keys.AuthKey, Context: options.Context}
	response, err := client.SignInServiceAccount(ctx, request)
	if err == nil && response.ApprovalRequestID != "" {
		response, err = waitForServiceAccountApproval(ctx, client, request, response, options)
	}
	if apiclient.IsStatus(err, 401) {
		return nil, errors.New("the service account token was refused: the service account was deleted or expired, or its creator's account is suspended")
	}
	if err != nil {
		return nil, err
	}
	client.Token = response.Token
	keyset, err := crypt.DecryptServiceAccountKeyset(keys.UnlockKey, token.ServiceAccountID, response.ServiceAccount.EncKeyset)
	if err != nil {
		return nil, fmt.Errorf("the service account's keys do not open with this token: %w", err)
	}
	publicKeys := keyset.GetPublicKeys(token.ServiceAccountID)
	if response.ServiceAccount.ID != token.ServiceAccountID || !bytes.Equal(publicKeys.KEM, response.ServiceAccount.KEM) || !bytes.Equal(publicKeys.Sign, response.ServiceAccount.Sign) {
		keyset.Wipe()
		return nil, ErrKeyMismatch
	}
	return &ServiceAccountSession{Client: client, ServiceAccountID: token.ServiceAccountID, ExpiresAt: response.ServiceAccount.ExpiresAt, keyset: keyset}, nil
}

// waitForServiceAccountApproval polls the sign-in with the request's ID until the server answers with a session, a
// denial (403) or an expiry (410).
func waitForServiceAccountApproval(ctx context.Context, client *apiclient.Client, request *apitypes.ServiceAccountSignInRequest, waiting *apitypes.ServiceAccountSignInResponse, options ServiceAccountSignInOptions) (*apitypes.ServiceAccountSignInResponse, error) {
	if options.OnWaiting != nil && waiting.ApprovalExpiresAt != nil {
		options.OnWaiting(*waiting.ApprovalExpiresAt)
	}
	interval := options.PollInterval
	if interval <= 0 {
		interval = 3 * time.Second
	}
	request.ApprovalRequestID = waiting.ApprovalRequestID
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		response, err := client.SignInServiceAccount(ctx, request)
		switch {
		case apiclient.IsStatus(err, 403):
			return nil, ErrServiceAccountApprovalDenied
		case apiclient.IsStatus(err, 410):
			return nil, ErrServiceAccountApprovalExpired
		case apiclient.IsStatus(err, 429):
			continue
		case err != nil:
			return nil, err
		case response.ApprovalRequestID == "":
			return response, nil
		}
	}
}

// Close signs the session out and wipes the keyset.
func (s *ServiceAccountSession) Close(ctx context.Context) error {
	if s.keyset != nil {
		s.keyset.Wipe()
		s.keyset = nil
	}
	return s.Client.SignOutServiceAccount(ctx)
}

// ReadVaults returns the vaults the service account opens, as readers. A vault rotated after its grant, or whose key or
// name does not open, is an issue instead.
func (s *ServiceAccountSession) ReadVaults(ctx context.Context) (VaultReadResult, error) {
	result := VaultReadResult{Vaults: []Vault{}, Issues: []ReadIssue{}, Source: "online"}
	records, err := s.Client.ListServiceAccountVaults(ctx)
	if err != nil {
		return result, err
	}
	for _, record := range records {
		if record.GrantKeyGeneration != record.KeyGeneration {
			result.Issues = append(result.Issues, ReadIssue{VaultID: record.ID, Kind: "service-account-grant-outdated"})
			continue
		}
		key, err := s.keyset.UnwrapVaultKey(record.ID, s.ServiceAccountID, record.WrappedKey)
		if err != nil {
			result.Issues = append(result.Issues, ReadIssue{VaultID: record.ID, Kind: "vault-key"})
			continue
		}
		vault := Vault{ID: record.ID, Type: record.Type, Role: apitypes.VaultReader, Key: key, OrganizationID: record.OrganizationID, KeyGeneration: record.KeyGeneration}
		name, err := crypt.OpenVaultName(key, record.ID, record.EncName)
		if err != nil {
			vault.NameUnreadable = true
			result.Issues = append(result.Issues, ReadIssue{VaultID: record.ID, Kind: "vault-name"})
		} else {
			vault.Name = string(name)
		}
		result.Vaults = append(result.Vaults, vault)
	}
	return result, nil
}

// ReadItems downloads and opens the vault's live items. ErrServiceAccountGrantOutdated reports a rotation since the grant.
func (s *ServiceAccountSession) ReadItems(ctx context.Context, vault *Vault) (ItemReadResult, error) {
	recordsByID := map[string]apitypes.Item{}
	since := int64(0)
	for {
		page, err := s.Client.ListServiceAccountChanges(ctx, vault.ID, since, 0)
		if err != nil {
			return ItemReadResult{}, err
		}
		if page.KeyGeneration != vault.KeyGeneration {
			return ItemReadResult{}, ErrServiceAccountGrantOutdated
		}
		switch {
		case page.NextSeq < since:
			return ItemReadResult{}, ErrRollback
		case page.More && (page.NextSeq == since || len(page.Items) == 0):
			return ItemReadResult{}, ErrChangesStalled
		}
		for _, record := range page.Items {
			recordsByID[record.ID] = record
		}
		since = page.NextSeq
		if !page.More {
			break
		}
	}
	records := make([]apitypes.Item, 0, len(recordsByID))
	for _, record := range recordsByID {
		if !record.Deleted {
			records = append(records, record)
		}
	}
	items, issues := readItems(vault, records)
	return ItemReadResult{Items: items, Issues: issues, Provenance: ReadProvenance{Source: "online", Checkpoint: snapshot.Checkpoint{
		HasCompletedSync: true, CompletedSequence: since, CompletedAt: time.Now().UTC().Format(time.RFC3339Nano), KeyGeneration: vault.KeyGeneration,
	}}}, nil
}

// ServiceAccount is a service account as its creator sees it, with its name opened.
type ServiceAccount struct {
	apitypes.ServiceAccount
	Name string
}

// CreatedServiceAccount is a new service account and its token, which is shown once and never stored.
type CreatedServiceAccount struct {
	ServiceAccount ServiceAccount
	Token          string
}

// CreateServiceAccount generates a service account's keyset and token on this device and registers it; the server
// receives only the verifier, the sealed keyset, the public keys and this account's signature over them.
func (s *Session) CreateServiceAccount(ctx context.Context, name string, lifetime time.Duration, isApprovalRequired bool) (*CreatedServiceAccount, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > apitypes.MaxOrganizationNameLength || strings.ContainsFunc(name, isControlRune) {
		return nil, fmt.Errorf("the name must be 1 to %d characters, without line breaks or other control characters", apitypes.MaxOrganizationNameLength)
	}
	if lifetime < apitypes.MinServiceAccountLifetime || lifetime > apitypes.MaxServiceAccountLifetime {
		return nil, errors.New("a service account expires between 1 and 366 days after it is created")
	}
	serviceAccountID := uuid.NewString()
	secret := crypt.GenerateServiceAccountSecret()
	token := ServiceAccountToken{ServerURL: s.Client.BaseURL, ServiceAccountID: serviceAccountID, secret: secret}
	defer token.Wipe()
	keys, err := crypt.DeriveServiceAccountKeys(secret, serviceAccountID)
	if err != nil {
		return nil, err
	}
	defer keys.Wipe()
	keyset, err := crypt.GenerateKeyset()
	if err != nil {
		return nil, err
	}
	defer keyset.Wipe()
	encKeyset, err := keyset.EncryptForServiceAccount(keys.UnlockKey, serviceAccountID)
	if err != nil {
		return nil, err
	}
	encName, err := crypt.SealServiceAccountName(s.Keyset.UserKey, s.AccountID, serviceAccountID, []byte(name))
	if err != nil {
		return nil, err
	}
	publicKeys := keyset.GetPublicKeys(serviceAccountID)
	created, err := s.Client.CreateServiceAccount(ctx, &apitypes.CreateServiceAccountRequest{
		ID: serviceAccountID, EncName: encName, ExpiresAt: time.Now().Add(lifetime).UTC().Truncate(time.Second),
		Verifier: crypt.ComputeServiceAccountVerifier(serviceAccountID, keys.AuthKey), EncKeyset: encKeyset,
		Keys: apitypes.ServiceAccountKeys{KEM: publicKeys.KEM, Sign: publicKeys.Sign, KEMSig: publicKeys.KEMSig,
			CreatorSignature: s.Keyset.SignServiceAccountKeys(serviceAccountID, s.AccountID, publicKeys)},
		RequireApproval: isApprovalRequired,
	})
	if err != nil {
		return nil, err
	}
	return &CreatedServiceAccount{ServiceAccount: ServiceAccount{ServiceAccount: *created, Name: name}, Token: token.String()}, nil
}

func isControlRune(character rune) bool {
	return character < 0x20 || character == 0x7f || (character >= 0x80 && character < 0xa0)
}

// ListServiceAccounts returns this account's service accounts with their names; a name that does not open is empty.
func (s *Session) ListServiceAccounts(ctx context.Context) ([]ServiceAccount, error) {
	records, err := s.Client.ListServiceAccounts(ctx)
	if err != nil {
		return nil, err
	}
	accounts := make([]ServiceAccount, 0, len(records))
	for _, record := range records {
		account := ServiceAccount{ServiceAccount: record}
		if name, err := crypt.OpenServiceAccountName(s.Keyset.UserKey, s.AccountID, record.ID, record.EncName); err == nil {
			account.Name = string(name)
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

// FindServiceAccount matches an ID, else a name ignoring case; a name two service accounts have is refused.
func (s *Session) FindServiceAccount(ctx context.Context, nameOrID string) (*ServiceAccount, error) {
	accounts, err := s.ListServiceAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return SelectServiceAccount(accounts, nameOrID)
}

func SelectServiceAccount(accounts []ServiceAccount, nameOrID string) (*ServiceAccount, error) {
	for index := range accounts {
		if accounts[index].ID == nameOrID {
			return &accounts[index], nil
		}
	}
	var matches []*ServiceAccount
	for index := range accounts {
		if strings.EqualFold(accounts[index].Name, nameOrID) {
			matches = append(matches, &accounts[index])
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("service account %q: %w", nameOrID, ErrNotFound)
	case 1:
		return matches[0], nil
	}
	return nil, fmt.Errorf("%d service accounts are named %q; use an ID instead", len(matches), nameOrID)
}

// GrantServiceAccount wraps the vault's current key to the service account, after checking that its keys are the ones
// this account signed. Granting again replaces the key, as after a rotation.
func (s *Session) GrantServiceAccount(ctx context.Context, serviceAccount *ServiceAccount, vault *Vault) error {
	if vault.Role != apitypes.VaultOwner {
		return errors.New("only an owner of the vault can give it to a service account")
	}
	if vault.Type == apitypes.VaultPersonal {
		return errors.New("a Personal vault can't be given to a service account; move the secrets it needs to a shared vault first")
	}
	publicKeys := crypt.PublicKeys{KEM: serviceAccount.Keys.KEM, Sign: serviceAccount.Keys.Sign, KEMSig: serviceAccount.Keys.KEMSig}
	if err := crypt.VerifyServiceAccountKeys(s.Keyset.GetSigningPublicKey(), serviceAccount.ID, s.AccountID, publicKeys, serviceAccount.Keys.CreatorSignature); err != nil {
		return ErrServiceAccountKeysChanged
	}
	wrappedKey, err := crypt.WrapVaultKey(publicKeys.KEM, vault.ID, serviceAccount.ID, vault.Key)
	if err != nil {
		return err
	}
	err = s.Client.GrantServiceAccountVault(ctx, serviceAccount.ID, vault.ID, &apitypes.GrantServiceAccountVaultRequest{WrappedKey: wrappedKey, KeyGeneration: max(vault.KeyGeneration, 1)})
	if apiclient.IsKeyChanged(err) {
		return ErrKeyChanged
	}
	return err
}

// RevokeServiceAccountVault takes the vault back; the server marks it for rotation when the service account held its
// current key, which RotatePendingVaults then performs.
func (s *Session) RevokeServiceAccountVault(ctx context.Context, serviceAccountID, vaultID string) error {
	return s.Client.RevokeServiceAccountVault(ctx, serviceAccountID, vaultID)
}

// RequireServiceAccountApproval turns approval on for every later sign-in; it cannot be turned off (docs/docs/security/service-accounts.md).
func (s *Session) RequireServiceAccountApproval(ctx context.Context, serviceAccountID string) error {
	return s.Client.RequireServiceAccountApproval(ctx, serviceAccountID)
}

func (s *Session) DeleteServiceAccount(ctx context.Context, serviceAccountID string) error {
	return s.Client.DeleteServiceAccount(ctx, serviceAccountID)
}
