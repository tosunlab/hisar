package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/core/watchtower"
)

// backend is the account a command works on: through the Hisar app (appBackend) or signed in on its own
// (standaloneBackend). Each command is written once against it.
type backend interface {
	account(ctx context.Context) (cliprotocol.AccountResult, error)
	listVaults(ctx context.Context) ([]cliprotocol.Vault, error)
	createVault(ctx context.Context, name string) (cliprotocol.Vault, error)
	listItems(ctx context.Context, vaultID string) ([]item.Item, error)
	readVaults(ctx context.Context) (cliprotocol.VaultListResult, error)
	readItems(ctx context.Context, vaultID string) (session.ItemReadResult, error)
	// listsItemSummaries reports whether listItems omits content needed for import duplicate comparisons.
	listsItemSummaries() bool
	getItem(ctx context.Context, vaultID, itemID string) (*item.Item, error)
	// saveItem creates an item without an ID, or updates its title, username, websites, password, notes and fields.
	saveItem(ctx context.Context, vaultID string, vaultItem *item.Item, importScope ...string) error
	// savePromptedItem saves what add and edit ask for: title, username, websites, password and notes; fields stay.
	savePromptedItem(ctx context.Context, vaultID string, vaultItem *item.Item) error
	// checkNewItemCategory refuses a category the backend would not save as asked; add calls it before prompting.
	checkNewItemCategory(category string) error
	// checkTags refuses when the backend lists items without their tags, so ls --tag would quietly match nothing.
	checkTags() error
	deleteItem(ctx context.Context, vaultID, itemID string) error
	// listTrash returns the vault's recently deleted items, the most recently deleted first.
	listTrash(ctx context.Context, vaultID string) ([]cliprotocol.TrashedItem, error)
	restoreItem(ctx context.Context, vaultID, itemID string) error
	// addAttachment uploads size bytes of content as a file of the item, named name, and saves the item with it.
	addAttachment(ctx context.Context, vaultID, itemID, name string, size int64, content io.Reader) error
	// readAttachment writes the attachment's verified plaintext to destination.
	readAttachment(ctx context.Context, vaultID, itemID string, attachment item.Attachment, destination io.Writer) error
	removeAttachment(ctx context.Context, vaultID, itemID, attachmentID string) error
	// getOneTimeCode returns errNoOneTimeCode for an item without a one-time password.
	getOneTimeCode(ctx context.Context, vaultID, itemID string) (string, error)
	// listItemVersions lists the versions of an item the server keeps, newest first, without their values.
	listItemVersions(ctx context.Context, vaultID, itemID string) (cliprotocol.ItemVersionListResult, error)
	// getItemVersion returns one version of an item with its values.
	getItemVersion(ctx context.Context, vaultID, itemID, revision string) (*item.Item, error)
	// restoreItemVersion saves a version's values as the item's current version.
	restoreItemVersion(ctx context.Context, vaultID, itemID, revision string) error
	importItems(ctx context.Context, vaultID string, items []item.Item, scope ...string) (int, error)
	// listFavorites returns the user's starred items in the vaults they can open.
	listFavorites(ctx context.Context) ([]cliprotocol.Favorite, error)
	setItemFavorite(ctx context.Context, vaultID, itemID string, isFavorite bool) error
	getVaultActions(ctx context.Context, vaultID string) (cliprotocol.VaultActionsResult, error)
	renameVault(ctx context.Context, vaultID, name string) error
	deleteVault(ctx context.Context, vaultID string, deletion cliprotocol.VaultDeletion) (int, error)
	leaveVault(ctx context.Context, vaultID string) error
	writeExport(ctx context.Context, change cliprotocol.ExportChange) (cliprotocol.ExportResult, error)
	listPeople(ctx context.Context) ([]cliprotocol.Person, error)
	// shareVault invites email to the vault and returns how the share is finished.
	shareVault(ctx context.Context, vaultID, email, role string) (completion string, err error)
	// unshareVault removes a member, found by email or account ID, rotates the vault key and returns their email.
	unshareVault(ctx context.Context, vaultID, emailOrAccountID string) (string, error)
	invite(ctx context.Context, email string) error
	listInvitations(ctx context.Context) (cliprotocol.InvitationListResult, error)
	// answerInvitation accepts, declines or cancels a share invitation.
	answerInvitation(ctx context.Context, action, invitationID string) error
	confirmInvitation(ctx context.Context, invitationID, reviewToken string) error
	listShareLinks(ctx context.Context) ([]cliprotocol.ShareLink, error)
	listDevices(ctx context.Context) ([]cliprotocol.Device, error)
	revokeDevice(ctx context.Context, deviceID string) error
	listOrganizations(ctx context.Context) (cliprotocol.OrganizationListResult, error)
	getOrganization(ctx context.Context, organizationID string) (cliprotocol.Organization, error)
	createOrganization(ctx context.Context, name string) (cliprotocol.OrganizationSummary, error)
	createTeam(ctx context.Context, organizationID, name string) (cliprotocol.Team, error)
	createOrganizationVault(ctx context.Context, organizationID, teamID, name string) (cliprotocol.Vault, error)
	// changeOrganization sends one of the organization, team and team-vault requests that return nothing, described
	// as the cliprotocol request the app answers.
	changeOrganization(ctx context.Context, change cliprotocol.Request) error
	// completeOrganizationKeys delivers the vault keys team members wait for and rotates the vaults someone lost, then
	// lists the organization vaults this user waits for.
	completeOrganizationKeys(ctx context.Context) (cliprotocol.OrganizationKeysResult, error)
	// The service account calls (docs/docs/security/service-accounts.md): grant wraps the vault's key to the service account; revoke takes one vault back,
	// or deletes the service account when vaultID is "", and rotates the vaults whose current key it held.
	listServiceAccounts(ctx context.Context) ([]cliprotocol.ServiceAccount, error)
	createServiceAccount(ctx context.Context, name string, lifetimeDays int, isApprovalRequired bool) (cliprotocol.ServiceAccountCreatedResult, error)
	// requireServiceAccountApproval makes every later sign-in wait for this account's approval; it cannot be undone.
	requireServiceAccountApproval(ctx context.Context, serviceAccountID string) error
	grantServiceAccount(ctx context.Context, serviceAccountID, vaultID string) error
	revokeServiceAccount(ctx context.Context, serviceAccountID, vaultID string) (cliprotocol.ServiceAccountRevokedResult, error)
	// The SSH certificate authority calls (docs/docs/security/ssh-agent.md#ssh-certificates). saveSSHAuthority creates an authority (requestType
	// cliprotocol.TypeCreateSSHAuthority: a new key named name in vaultID) or sets the policy of the key itemID; the app
	// asks before every issueSSHCertificate, a user certificate or with isHost a host certificate.
	listSSHAuthorities(ctx context.Context) ([]cliprotocol.SSHAuthority, error)
	saveSSHAuthority(ctx context.Context, requestType, vaultID, itemID, name string, change cliprotocol.SSHAuthorityChange) (cliprotocol.SSHAuthority, error)
	removeSSHAuthority(ctx context.Context, vaultID, itemID string) error
	issueSSHCertificate(ctx context.Context, isHost bool, change cliprotocol.SSHCertificateChange) (cliprotocol.SSHCertificate, error)
	listSSHCertificates(ctx context.Context) ([]cliprotocol.SSHCertificate, error)
	// audit returns the password health of every vault; isBreachCheck asks for the breach check (standalone: this run's
	// opt-in; the app checks only when its own setting allows it).
	audit(ctx context.Context, isBreachCheck bool) (watchtower.Report, error)
	finish(err error) error
}

var errNoOneTimeCode = errors.New("the item has no one-time password")

// findVaultByNameOrID resolves an ID or an unambiguous case-insensitive name.
func findVaultByNameOrID(ctx context.Context, access backend, nameOrID string) (cliprotocol.Vault, error) {
	return findBackendVault(ctx, access, nameOrID)
}

// findBackendItem finds the item a query names in the vault, and returns it with its secrets.
func findBackendItem(ctx context.Context, access backend, vaultName, query string) (cliprotocol.Vault, *item.Item, error) {
	vault, err := findVaultByNameOrID(ctx, access, vaultName)
	if err != nil {
		return vault, nil, err
	}
	items, err := access.listItems(ctx, vault.ID)
	if err != nil {
		return vault, nil, err
	}
	summary, err := findItem(items, query)
	if err != nil {
		return vault, nil, fmt.Errorf("vault %q [%s], type %s, role %s: %w", vault.Name, vault.ID, vault.Type, vault.Role, err)
	}
	vaultItem, err := access.getItem(ctx, vault.ID, summary.ID)
	return vault, vaultItem, err
}

// findBackendVault matches the vault's ID, else its name ignoring case; a name more than one vault has is refused.
func findBackendVault(ctx context.Context, access backend, nameOrID string) (cliprotocol.Vault, error) {
	vaults, err := access.listVaults(ctx)
	if err != nil {
		return cliprotocol.Vault{}, err
	}
	return selectVault(vaults, nameOrID)
}

// selectVault picks the vault with this ID, else the one vault with this name ignoring case.
func selectVault(vaults []cliprotocol.Vault, nameOrID string) (cliprotocol.Vault, error) {
	for _, vault := range vaults {
		if vault.ID == nameOrID {
			return vault, nil
		}
	}
	matches := []cliprotocol.Vault{}
	for _, vault := range vaults {
		if strings.EqualFold(vault.Name, nameOrID) {
			matches = append(matches, vault)
		}
	}
	switch len(matches) {
	case 0:
		return cliprotocol.Vault{}, fmt.Errorf("vault %q: not found", nameOrID)
	case 1:
		return matches[0], nil
	}
	iDs := []string{}
	for _, vault := range matches {
		iDs = append(iDs, describeVault(vault))
	}
	return cliprotocol.Vault{}, fmt.Errorf("%d vaults are named %q; use an ID instead: %s", len(matches), nameOrID, strings.Join(iDs, ", "))
}

// refuseExistingOutput fails when the -o path is taken, so a command checks it before it changes anything it cannot undo.
func refuseExistingOutput(path string) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists; choose another file with -o", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// describeVault tells apart vaults that share a name.
func describeVault(vault cliprotocol.Vault) string {
	return fmt.Sprintf("%s (name %q, type %s, role %s, organization %q)", vault.ID, vault.Name, vault.Type, vault.Role, vault.OrganizationID)
}

// formatVaultChoice names a vault in a list to choose from, with what tells it apart from a vault of the same name.
func formatVaultChoice(vault cliprotocol.Vault) string {
	return fmt.Sprintf("%s [%s] (type %s, role %s)", vault.Name, vault.ID, vault.Type, vault.Role)
}

// writeNewFile never replaces an existing file and creates it readable only by the user.
func writeNewFile(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists; choose another file with -o", filepath.Base(path))
	}
	if err != nil {
		return fmt.Errorf("could not create %s: %w", path, err)
	}
	return finishNewFile(path, content, file)
}

type durableFileWriter interface {
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

func finishNewFile(path string, content []byte, file durableFileWriter) error {
	_, err := file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return fmt.Errorf("could not write %s: %w", path, err)
	}
	return nil
}
