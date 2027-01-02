package store

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// Service accounts (docs/docs/security/service-accounts.md) belong to their creator, who alone manages them. Changes lock the organizations of the vaults
// they touch in ID order, then the vaults in ID order, then the service account's row, as every access change does (docs/docs/security/organizations.md).
const (
	MaxServiceAccountsPerCreator = 64
	MaxServiceAccountGrants      = 256
)

var (
	ErrServiceAccountBudget      = errors.New("store: too many service accounts")
	ErrServiceAccountGrantBudget = errors.New("store: too many vaults for one service account")
	ErrServiceAccountExpired     = errors.New("store: the service account expired")
	ErrServiceAccountPersonal    = errors.New("store: a Personal vault cannot be given to a service account")
)

type ServiceAccount struct {
	ID              string
	CreatedBy       string
	EncName         []byte
	Verifier        []byte
	EncKeyset       []byte
	KEMPub          []byte
	SignPub         []byte
	KEMSig          []byte
	CreatorSig      []byte
	CreatedAt       time.Time
	ExpiresAt       time.Time
	LastUsedAt      *time.Time
	Grants          []ServiceAccountGrant
	RequireApproval bool
}

type ServiceAccountGrant struct {
	VaultID       string
	WrappedKey    []byte
	KeyGeneration int64
	GrantedAt     time.Time
}

// ServiceAccountVault is a vault a service account reads through a live grant.
type ServiceAccountVault struct {
	ID                 string
	Type               string
	OrganizationID     string
	EncName            []byte
	Seq                int64
	KeyGeneration      int64
	WrappedKey         []byte
	GrantKeyGeneration int64
}

// CreateServiceAccount stores a new service account; the creator's row is share-locked and counted under an advisory
// lock, so concurrent creations cannot pass the budget together.
func (s *Store) CreateServiceAccount(ctx context.Context, account *ServiceAccount) error {
	return s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		var accountID string
		if err := transaction.QueryRow(ctx, `SELECT id FROM accounts WHERE id = $1 FOR SHARE`, account.CreatedBy).Scan(&accountID); err != nil {
			return convertNoRowsToNotFound(err)
		}
		if _, err := transaction.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('service-accounts:' || $1))`, account.CreatedBy); err != nil {
			return err
		}
		var count int
		if err := transaction.QueryRow(ctx, `SELECT count(*) FROM service_accounts WHERE created_by = $1`, account.CreatedBy).Scan(&count); err != nil {
			return err
		}
		if count >= MaxServiceAccountsPerCreator {
			return ErrServiceAccountBudget
		}
		_, err := transaction.Exec(ctx, `
			INSERT INTO service_accounts (id, created_by, enc_name, verifier, enc_keyset, kem_pub, sign_pub, kem_sig, creator_sig, expires_at, require_approval)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			account.ID, account.CreatedBy, account.EncName, account.Verifier, account.EncKeyset, account.KEMPub, account.SignPub,
			account.KEMSig, account.CreatorSig, account.ExpiresAt, account.RequireApproval)
		if isUniqueViolation(err) {
			return ErrExists
		}
		return err
	})
}

// ListServiceAccounts returns the creator's service accounts with their grants, oldest first.
func (s *Store) ListServiceAccounts(ctx context.Context, createdBy string) ([]ServiceAccount, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, created_by, enc_name, verifier, enc_keyset, kem_pub, sign_pub, kem_sig, creator_sig, created_at, expires_at, last_used_at, require_approval
		FROM service_accounts WHERE created_by = $1 ORDER BY created_at, id`, createdBy)
	if err != nil {
		return nil, err
	}
	accounts, err := pgx.CollectRows(rows, scanServiceAccount)
	if err != nil || len(accounts) == 0 {
		return accounts, err
	}
	indexByID := map[string]int{}
	for index := range accounts {
		indexByID[accounts[index].ID] = index
		accounts[index].Grants = []ServiceAccountGrant{}
	}
	grantRows, err := s.pool.Query(ctx, `
		SELECT g.service_account_id::text, g.vault_id::text, g.wrapped_key, g.key_generation, g.granted_at
		FROM service_account_vaults g JOIN service_accounts a ON a.id = g.service_account_id
		WHERE a.created_by = $1 ORDER BY g.granted_at, g.vault_id`, createdBy)
	if err != nil {
		return nil, err
	}
	var serviceAccountID string
	var grant ServiceAccountGrant
	_, err = pgx.ForEachRow(grantRows, []any{&serviceAccountID, &grant.VaultID, &grant.WrappedKey, &grant.KeyGeneration, &grant.GrantedAt}, func() error {
		if index, isFound := indexByID[serviceAccountID]; isFound {
			accounts[index].Grants = append(accounts[index].Grants, grant)
		}
		return nil
	})
	return accounts, err
}

func scanServiceAccount(row pgx.CollectableRow) (ServiceAccount, error) {
	var account ServiceAccount
	err := row.Scan(&account.ID, &account.CreatedBy, &account.EncName, &account.Verifier, &account.EncKeyset, &account.KEMPub,
		&account.SignPub, &account.KEMSig, &account.CreatorSig, &account.CreatedAt, &account.ExpiresAt, &account.LastUsedAt, &account.RequireApproval)
	return account, err
}

// GetServiceAccountForSignIn returns a service account that may sign in: not expired, and whose creator is not
// suspended. Anything else is ErrNotFound.
func (s *Store) GetServiceAccountForSignIn(ctx context.Context, serviceAccountID string) (*ServiceAccount, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT sa.id::text, sa.created_by, sa.enc_name, sa.verifier, sa.enc_keyset, sa.kem_pub, sa.sign_pub, sa.kem_sig, sa.creator_sig,
			sa.created_at, sa.expires_at, sa.last_used_at, sa.require_approval
		FROM service_accounts sa JOIN accounts a ON a.id = sa.created_by
		WHERE sa.id = $1 AND sa.expires_at > now() AND a.suspended_at IS NULL`, serviceAccountID)
	if err != nil {
		return nil, err
	}
	account, err := pgx.CollectExactlyOneRow(rows, scanServiceAccount)
	if err != nil {
		return nil, convertNoRowsToNotFound(err)
	}
	return &account, nil
}

// RequireServiceAccountApproval turns approval on for the creator's service account; it is never turned off (docs/docs/security/service-accounts.md).
// It reports whether it was off before.
func (s *Store) RequireServiceAccountApproval(ctx context.Context, createdBy, serviceAccountID string) (wasChanged bool, err error) {
	err = s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		var wasRequired bool
		if err := transaction.QueryRow(ctx, `SELECT require_approval FROM service_accounts WHERE id = $1 AND created_by = $2 FOR UPDATE`,
			serviceAccountID, createdBy).Scan(&wasRequired); err != nil {
			return convertNoRowsToNotFound(err)
		}
		if wasRequired {
			return nil
		}
		wasChanged = true
		_, err := transaction.Exec(ctx, `UPDATE service_accounts SET require_approval = true WHERE id = $1`, serviceAccountID)
		return err
	})
	return wasChanged, err
}

// CreateServiceAccountSession stores a session for a service account that may still sign in, records its use and drops
// its expired sessions.
func (s *Store) CreateServiceAccountSession(ctx context.Context, serviceAccountID string, tokenHash []byte, expiresAt time.Time) error {
	return s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		commandTag, err := transaction.Exec(ctx, `
			UPDATE service_accounts sa SET last_used_at = now() FROM accounts a
			WHERE sa.id = $1 AND a.id = sa.created_by AND sa.expires_at > now() AND a.suspended_at IS NULL`, serviceAccountID)
		if err != nil {
			return err
		}
		if commandTag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if _, err := transaction.Exec(ctx, `DELETE FROM service_account_sessions WHERE service_account_id = $1 AND expires_at <= now()`, serviceAccountID); err != nil {
			return err
		}
		_, err = transaction.Exec(ctx, `INSERT INTO service_account_sessions (token_hash, service_account_id, expires_at) VALUES ($1, $2, $3)`,
			tokenHash, serviceAccountID, expiresAt)
		return err
	})
}

// GetServiceAccountSession returns the service account and creator of a live session: not expired, the service account
// not expired, its creator not suspended.
func (s *Store) GetServiceAccountSession(ctx context.Context, tokenHash []byte) (serviceAccountID, createdBy string, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT sa.id::text, sa.created_by FROM service_account_sessions ss
		JOIN service_accounts sa ON sa.id = ss.service_account_id JOIN accounts a ON a.id = sa.created_by
		WHERE ss.token_hash = $1 AND ss.expires_at > now() AND sa.expires_at > now() AND a.suspended_at IS NULL`, tokenHash).Scan(&serviceAccountID, &createdBy)
	return serviceAccountID, createdBy, convertNoRowsToNotFound(err)
}

func (s *Store) DeleteServiceAccountSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM service_account_sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// liveGrantCondition holds while the grant's creator is still an owner of the vault (docs/docs/security/service-accounts.md).
const liveGrantCondition = `EXISTS (SELECT 1 FROM vault_access va JOIN service_accounts sa ON sa.id = g.service_account_id
	WHERE va.vault_id = g.vault_id AND va.account_id = sa.created_by AND va.role = 'owner')`

// ListServiceAccountVaults returns the vaults a service account reads through live grants.
func (s *Store) ListServiceAccountVaults(ctx context.Context, serviceAccountID string) ([]ServiceAccountVault, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT v.id::text, v.type, coalesce(v.organization_id::text, ''), v.enc_name, v.seq, v.key_generation, g.wrapped_key, g.key_generation
		FROM service_account_vaults g JOIN vaults v ON v.id = g.vault_id
		WHERE g.service_account_id = $1 AND `+liveGrantCondition+` ORDER BY v.created_at, v.id`, serviceAccountID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ServiceAccountVault, error) {
		var vault ServiceAccountVault
		err := row.Scan(&vault.ID, &vault.Type, &vault.OrganizationID, &vault.EncName, &vault.Seq, &vault.KeyGeneration, &vault.WrappedKey, &vault.GrantKeyGeneration)
		return vault, err
	})
}

// ListServiceAccountChanges reads a page of a vault's changes for a service account with a live grant, in one snapshot.
func (s *Store) ListServiceAccountChanges(ctx context.Context, serviceAccountID, vaultID string, since int64, limit int, maxBytes int64) (items []Item, sequence, generation int64, more bool, err error) {
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(transaction pgx.Tx) error {
		if err := transaction.QueryRow(ctx, `
			SELECT v.key_generation FROM vaults v JOIN service_account_vaults g ON g.vault_id = v.id
			WHERE v.id = $1 AND g.service_account_id = $2 AND `+liveGrantCondition, vaultID, serviceAccountID).Scan(&generation); err != nil {
			return convertNoRowsToNotFound(err)
		}
		var readErr error
		items, sequence, more, readErr = listChanges(ctx, transaction, vaultID, since, limit, maxBytes)
		return readErr
	})
	return
}

// lockServiceAccount locks the creator's service account; another account's is ErrNotFound.
func lockServiceAccount(ctx context.Context, transaction pgx.Tx, serviceAccountID, createdBy string) (expiresAt time.Time, err error) {
	err = transaction.QueryRow(ctx, `SELECT expires_at FROM service_accounts WHERE id = $1 AND created_by = $2 FOR UPDATE`,
		serviceAccountID, createdBy).Scan(&expiresAt)
	return expiresAt, convertNoRowsToNotFound(err)
}

// GrantServiceAccountVault stores the vault key wrapped to the service account. The creator must own the vault, which
// must be shared or an organization's, at keyGeneration with no rotation pending. Granting again replaces the key.
func (s *Store) GrantServiceAccountVault(ctx context.Context, createdBy, serviceAccountID, vaultID string, wrappedKey []byte, keyGeneration int64) error {
	return s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		vault, err := lockVault(ctx, transaction, vaultID)
		if err != nil {
			return err
		}
		expiresAt, err := lockServiceAccount(ctx, transaction, serviceAccountID, createdBy)
		if err != nil {
			return err
		}
		if !expiresAt.After(time.Now()) {
			return ErrServiceAccountExpired
		}
		if err := requireVaultOwner(ctx, transaction, vaultID, createdBy); err != nil {
			return err
		}
		if vault.vaultType == "personal" {
			return ErrServiceAccountPersonal
		}
		if keyGeneration != vault.keyGeneration {
			return ErrStaleKeyGeneration
		}
		if vault.needsRotation {
			return ErrRotationPending
		}
		var grantCount int
		if err := transaction.QueryRow(ctx, `SELECT count(*) FROM service_account_vaults WHERE service_account_id = $1 AND vault_id <> $2`,
			serviceAccountID, vaultID).Scan(&grantCount); err != nil {
			return err
		}
		if grantCount >= MaxServiceAccountGrants {
			return ErrServiceAccountGrantBudget
		}
		_, err = transaction.Exec(ctx, `
			INSERT INTO service_account_vaults (service_account_id, vault_id, wrapped_key, key_generation) VALUES ($1, $2, $3, $4)
			ON CONFLICT (service_account_id, vault_id) DO UPDATE SET wrapped_key = $3, key_generation = $4, granted_at = now()`,
			serviceAccountID, vaultID, wrappedKey, keyGeneration)
		return err
	})
}

// RevokeServiceAccountVault deletes one grant; DeleteServiceAccount deletes the service account with its grants and
// sessions. Both return the vaults whose current key the service account held, which they mark needs_rotation.
func (s *Store) RevokeServiceAccountVault(ctx context.Context, createdBy, serviceAccountID, vaultID string) ([]string, error) {
	return s.removeServiceAccountGrants(ctx, createdBy, serviceAccountID, vaultID)
}

func (s *Store) DeleteServiceAccount(ctx context.Context, createdBy, serviceAccountID string) ([]string, error) {
	return s.removeServiceAccountGrants(ctx, createdBy, serviceAccountID, "")
}

// removeServiceAccountGrants removes the grant of vaultID, or the whole service account when vaultID is "".
// A grant committed between reading the grants and locking the service account restarts the transaction, up to three
// times, so every vault whose key is withdrawn was locked before it is marked.
func (s *Store) removeServiceAccountGrants(ctx context.Context, createdBy, serviceAccountID, vaultID string) (rotatedVaultIDs []string, err error) {
	for range 3 {
		rotatedVaultIDs, err = s.removeServiceAccountGrantsOnce(ctx, createdBy, serviceAccountID, vaultID)
		if !errors.Is(err, errServiceAccountGrantsChanged) {
			return rotatedVaultIDs, err
		}
	}
	return nil, ErrConflict
}

var errServiceAccountGrantsChanged = errors.New("store: the service account's grants changed")

func (s *Store) removeServiceAccountGrantsOnce(ctx context.Context, createdBy, serviceAccountID, vaultID string) (rotatedVaultIDs []string, err error) {
	err = s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		rotatedVaultIDs = nil
		rows, err := transaction.Query(ctx, `
			SELECT g.vault_id::text, coalesce(v.organization_id::text, '') FROM service_account_vaults g
			JOIN service_accounts sa ON sa.id = g.service_account_id JOIN vaults v ON v.id = g.vault_id
			WHERE g.service_account_id = $1 AND sa.created_by = $2 AND ($3 = '' OR g.vault_id::text = $3)`, serviceAccountID, createdBy, vaultID)
		if err != nil {
			return err
		}
		var vaultIDs, organizationIDs []string
		var grantVaultID, organizationID string
		if _, err := pgx.ForEachRow(rows, []any{&grantVaultID, &organizationID}, func() error {
			vaultIDs = append(vaultIDs, grantVaultID)
			if organizationID != "" {
				organizationIDs = append(organizationIDs, organizationID)
			}
			return nil
		}); err != nil {
			return err
		}
		sort.Strings(organizationIDs)
		var previous string
		for _, organizationID := range organizationIDs {
			if organizationID == previous {
				continue
			}
			previous = organizationID
			if err := lockOrganization(ctx, transaction, organizationID); err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
		}
		vaultsByID, err := lockVaults(ctx, transaction, vaultIDs)
		if err != nil {
			return err
		}
		if _, err := lockServiceAccount(ctx, transaction, serviceAccountID, createdBy); err != nil {
			return err
		}
		deleted, err := transaction.Query(ctx, `
			DELETE FROM service_account_vaults WHERE service_account_id = $1 AND ($2 = '' OR vault_id::text = $2)
			RETURNING vault_id::text, key_generation`, serviceAccountID, vaultID)
		if err != nil {
			return err
		}
		var deletedVaultID string
		var keyGeneration int64
		deletedCount := 0
		isChanged := false
		if _, err := pgx.ForEachRow(deleted, []any{&deletedVaultID, &keyGeneration}, func() error {
			deletedCount++
			vault, isLocked := vaultsByID[deletedVaultID]
			if !isLocked {
				isChanged = true
			} else if vault.keyGeneration == keyGeneration {
				rotatedVaultIDs = append(rotatedVaultIDs, deletedVaultID)
			}
			return nil
		}); err != nil {
			return err
		}
		if isChanged {
			return errServiceAccountGrantsChanged
		}
		if vaultID != "" && deletedCount == 0 {
			return ErrNotFound
		}
		if len(rotatedVaultIDs) != 0 {
			if _, err := transaction.Exec(ctx, `UPDATE vaults SET needs_rotation = true WHERE id = ANY($1::uuid[])`, rotatedVaultIDs); err != nil {
				return err
			}
		}
		if vaultID == "" {
			_, err = transaction.Exec(ctx, `DELETE FROM service_accounts WHERE id = $1`, serviceAccountID)
		}
		return err
	})
	return rotatedVaultIDs, err
}
