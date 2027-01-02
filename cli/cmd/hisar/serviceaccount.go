package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/secretreference"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/core/totp"
	"github.com/tryhisar/hisar/core/watchtower"
)

const serviceAccountUsage = "create <name> [--expires-in days] [--require-approval] [-v vault]... | list | grant <account> <vault> | revoke <account> <vault> | require-approval <account> | delete <account> [-y]"

// serviceAccountCommandNames are the commands that work with HISAR_SERVICE_ACCOUNT_TOKEN set: the ones that only read.
var serviceAccountCommandNames = []string{"whoami", "vaults", "ls", "get", "read", "run", "generate"}

// getServiceAccountToken returns the token in HISAR_SERVICE_ACCOUNT_TOKEN, or "" when hisar runs as a person.
func getServiceAccountToken() string {
	return strings.TrimSpace(os.Getenv(apitypes.ServiceAccountTokenEnvironment))
}

// refuseAsServiceAccount refuses every command a service account cannot run, before it asks or changes anything.
func refuseAsServiceAccount(commandName string) error {
	if slices.Contains(serviceAccountCommandNames, commandName) {
		return nil
	}
	return fmt.Errorf("`hisar %s` is not available to a service account, which only reads secrets (hisar %s); unset %s to use your own account",
		commandName, strings.Join(serviceAccountCommandNames[:6], ", "), apitypes.ServiceAccountTokenEnvironment)
}

// describeRunner says where hisar runs, for the person who approves a service account's sign-in: the CI provider,
// repository, workflow and run, from the variables CI providers set. The runner says it; nothing proves it.
func describeRunner() string {
	parts := []string{}
	add := func(label, value string) {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, label+value)
		}
	}
	switch {
	case os.Getenv("GITHUB_ACTIONS") == "true":
		add("", "GitHub Actions")
		add("", os.Getenv("GITHUB_REPOSITORY"))
		add("workflow ", os.Getenv("GITHUB_WORKFLOW"))
		add("run ", os.Getenv("GITHUB_RUN_ID"))
		add("by ", os.Getenv("GITHUB_ACTOR"))
	case os.Getenv("GITLAB_CI") == "true":
		add("", "GitLab CI")
		add("", os.Getenv("CI_PROJECT_PATH"))
		add("job ", os.Getenv("CI_JOB_NAME"))
		add("pipeline ", os.Getenv("CI_PIPELINE_ID"))
	case os.Getenv("BUILDKITE") == "true":
		add("", "Buildkite")
		add("", os.Getenv("BUILDKITE_PIPELINE_SLUG"))
		add("build ", os.Getenv("BUILDKITE_BUILD_NUMBER"))
	case os.Getenv("CIRCLECI") == "true":
		add("", "CircleCI")
		add("", os.Getenv("CIRCLE_PROJECT_REPONAME"))
		add("build ", os.Getenv("CIRCLE_BUILD_NUM"))
	case os.Getenv("CI") != "":
		add("", "CI")
	}
	if host, err := os.Hostname(); err == nil {
		add("host ", host)
	}
	text := strings.Join(parts, " · ")
	if len(text) > apitypes.MaxServiceAccountContextLength {
		text = text[:apitypes.MaxServiceAccountContextLength]
	}
	return text
}

// serviceAccountBackend is hisar signed in with a service account token (docs/docs/security/service-accounts.md): it never uses the app or the state
// file, opens only the vaults the service account was given, and refuses every change.
type serviceAccountBackend struct {
	token          string
	signedIn       *session.ServiceAccountSession
	vaultsByID     map[string]*session.Vault
	issues         []session.ReadIssue
	itemsByVaultID map[string][]item.Item
}

func (access *serviceAccountBackend) requireSession(ctx context.Context) error {
	if access.signedIn != nil {
		return nil
	}
	token, err := session.ParseServiceAccountToken(access.token)
	if err != nil {
		return err
	}
	defer token.Wipe()
	signedIn, err := session.SignInServiceAccountWithOptions(ctx, createClient(token.ServerURL), token, session.ServiceAccountSignInOptions{
		Context: describeRunner(),
		OnWaiting: func(expiresAt time.Time) {
			fmt.Fprintf(standardError(), "This service account requires approval. Waiting until %s for its creator to approve this sign-in on their iPhone or Mac...\n", expiresAt.Local().Format("15:04:05"))
		},
	})
	if err != nil {
		return err
	}
	access.signedIn = signedIn
	return nil
}

func (access *serviceAccountBackend) loadVaults(ctx context.Context) error {
	if access.vaultsByID != nil {
		return nil
	}
	if err := access.requireSession(ctx); err != nil {
		return err
	}
	read, err := access.signedIn.ReadVaults(ctx)
	if err != nil {
		return err
	}
	access.vaultsByID, access.issues = map[string]*session.Vault{}, read.Issues
	for index := range read.Vaults {
		access.vaultsByID[read.Vaults[index].ID] = &read.Vaults[index]
	}
	return nil
}

func (access *serviceAccountBackend) findVault(ctx context.Context, vaultID string) (*session.Vault, error) {
	if err := access.loadVaults(ctx); err != nil {
		return nil, err
	}
	if vault, isFound := access.vaultsByID[vaultID]; isFound {
		return vault, nil
	}
	for _, issue := range access.issues {
		if issue.VaultID == vaultID && issue.Kind == "service-account-grant-outdated" {
			return nil, session.ErrServiceAccountGrantOutdated
		}
	}
	return nil, fmt.Errorf("vault %s: not found", vaultID)
}

func (access *serviceAccountBackend) account(ctx context.Context) (cliprotocol.AccountResult, error) {
	if err := access.requireSession(ctx); err != nil {
		return cliprotocol.AccountResult{}, err
	}
	return cliprotocol.AccountResult{AccountID: access.signedIn.ServiceAccountID, Name: "Service account", Role: "service-account", Server: access.signedIn.Client.BaseURL}, nil
}

func (access *serviceAccountBackend) listVaults(ctx context.Context) ([]cliprotocol.Vault, error) {
	if err := access.loadVaults(ctx); err != nil {
		return nil, err
	}
	vaults := []cliprotocol.Vault{}
	for _, vault := range access.vaultsByID {
		vaults = append(vaults, cliprotocol.Vault{ID: vault.ID, Name: vault.Name, Type: vault.Type, Role: vault.Role, OrganizationID: vault.OrganizationID})
	}
	slices.SortFunc(vaults, func(first, second cliprotocol.Vault) int {
		return strings.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name))
	})
	return vaults, nil
}

func (access *serviceAccountBackend) readVaults(ctx context.Context) (cliprotocol.VaultListResult, error) {
	vaults, err := access.listVaults(ctx)
	if err != nil {
		return cliprotocol.VaultListResult{}, err
	}
	return cliprotocol.VaultListResult{Vaults: vaults, Issues: access.issues}, nil
}

func (access *serviceAccountBackend) listItems(ctx context.Context, vaultID string) ([]item.Item, error) {
	if items, isFound := access.itemsByVaultID[vaultID]; isFound {
		return items, nil
	}
	read, err := access.readItems(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	if len(read.Issues) != 0 {
		return nil, session.ErrIncompleteRead
	}
	if access.itemsByVaultID == nil {
		access.itemsByVaultID = map[string][]item.Item{}
	}
	access.itemsByVaultID[vaultID] = read.Items
	return read.Items, nil
}

func (access *serviceAccountBackend) readItems(ctx context.Context, vaultID string) (session.ItemReadResult, error) {
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return session.ItemReadResult{}, err
	}
	return access.signedIn.ReadItems(ctx, vault)
}

func (*serviceAccountBackend) listsItemSummaries() bool { return false }

func (access *serviceAccountBackend) getItem(ctx context.Context, vaultID, itemID string) (*item.Item, error) {
	items, err := access.listItems(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	for index := range items {
		if items[index].ID == itemID {
			return &items[index], nil
		}
	}
	return nil, fmt.Errorf("item %s: not found", itemID)
}

func (access *serviceAccountBackend) getOneTimeCode(ctx context.Context, vaultID, itemID string) (string, error) {
	vaultItem, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return "", err
	}
	config, err := totp.Parse(vaultItem.Details.OneTimePassword)
	if err != nil {
		return "", errNoOneTimeCode
	}
	code, _ := config.GenerateCode(time.Now())
	return code, nil
}

func (*serviceAccountBackend) checkTags() error { return nil }

// finish signs the service account out and wipes its keys; a failed sign-out only leaves a session that expires.
func (access *serviceAccountBackend) finish(err error) error {
	for _, vault := range access.vaultsByID {
		clear(vault.Key)
	}
	if access.signedIn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		access.signedIn.Close(ctx)
	}
	return err
}

// The rest changes something, which a service account never does.

var errReadOnly = session.ErrServiceAccountReadOnly

func (*serviceAccountBackend) createVault(context.Context, string) (cliprotocol.Vault, error) {
	return cliprotocol.Vault{}, errReadOnly
}
func (*serviceAccountBackend) saveItem(context.Context, string, *item.Item, ...string) error {
	return errReadOnly
}
func (*serviceAccountBackend) savePromptedItem(context.Context, string, *item.Item) error {
	return errReadOnly
}
func (*serviceAccountBackend) checkNewItemCategory(string) error                { return errReadOnly }
func (*serviceAccountBackend) deleteItem(context.Context, string, string) error { return errReadOnly }
func (*serviceAccountBackend) importItems(context.Context, string, []item.Item, ...string) (int, error) {
	return 0, errReadOnly
}
func (*serviceAccountBackend) listFavorites(context.Context) ([]cliprotocol.Favorite, error) {
	return nil, errors.New("a service account has no favorites")
}
func (*serviceAccountBackend) setItemFavorite(context.Context, string, string, bool) error {
	return errReadOnly
}
func (*serviceAccountBackend) getVaultActions(context.Context, string) (cliprotocol.VaultActionsResult, error) {
	return cliprotocol.VaultActionsResult{}, errReadOnly
}
func (*serviceAccountBackend) renameVault(context.Context, string, string) error { return errReadOnly }
func (*serviceAccountBackend) deleteVault(context.Context, string, cliprotocol.VaultDeletion) (int, error) {
	return 0, errReadOnly
}
func (*serviceAccountBackend) leaveVault(context.Context, string) error { return errReadOnly }
func (*serviceAccountBackend) writeExport(context.Context, cliprotocol.ExportChange) (cliprotocol.ExportResult, error) {
	return cliprotocol.ExportResult{}, errReadOnly
}
func (*serviceAccountBackend) listPeople(context.Context) ([]cliprotocol.Person, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) shareVault(context.Context, string, string, string) (string, error) {
	return "", errReadOnly
}
func (*serviceAccountBackend) unshareVault(context.Context, string, string) (string, error) {
	return "", errReadOnly
}
func (*serviceAccountBackend) invite(context.Context, string) error { return errReadOnly }
func (*serviceAccountBackend) listInvitations(context.Context) (cliprotocol.InvitationListResult, error) {
	return cliprotocol.InvitationListResult{}, errReadOnly
}
func (*serviceAccountBackend) answerInvitation(context.Context, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) confirmInvitation(context.Context, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) listShareLinks(context.Context) ([]cliprotocol.ShareLink, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) listDevices(context.Context) ([]cliprotocol.Device, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) revokeDevice(context.Context, string) error { return errReadOnly }
func (*serviceAccountBackend) listOrganizations(context.Context) (cliprotocol.OrganizationListResult, error) {
	return cliprotocol.OrganizationListResult{}, errReadOnly
}
func (*serviceAccountBackend) getOrganization(context.Context, string) (cliprotocol.Organization, error) {
	return cliprotocol.Organization{}, errReadOnly
}
func (*serviceAccountBackend) createOrganization(context.Context, string) (cliprotocol.OrganizationSummary, error) {
	return cliprotocol.OrganizationSummary{}, errReadOnly
}
func (*serviceAccountBackend) createTeam(context.Context, string, string) (cliprotocol.Team, error) {
	return cliprotocol.Team{}, errReadOnly
}
func (*serviceAccountBackend) createOrganizationVault(context.Context, string, string, string) (cliprotocol.Vault, error) {
	return cliprotocol.Vault{}, errReadOnly
}
func (*serviceAccountBackend) changeOrganization(context.Context, cliprotocol.Request) error {
	return errReadOnly
}
func (*serviceAccountBackend) completeOrganizationKeys(context.Context) (cliprotocol.OrganizationKeysResult, error) {
	return cliprotocol.OrganizationKeysResult{}, errReadOnly
}
func (*serviceAccountBackend) listServiceAccounts(context.Context) ([]cliprotocol.ServiceAccount, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) requireServiceAccountApproval(context.Context, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) createServiceAccount(context.Context, string, int, bool) (cliprotocol.ServiceAccountCreatedResult, error) {
	return cliprotocol.ServiceAccountCreatedResult{}, errReadOnly
}
func (*serviceAccountBackend) grantServiceAccount(context.Context, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) revokeServiceAccount(context.Context, string, string) (cliprotocol.ServiceAccountRevokedResult, error) {
	return cliprotocol.ServiceAccountRevokedResult{}, errReadOnly
}

func (*serviceAccountBackend) listTrash(context.Context, string) ([]cliprotocol.TrashedItem, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) restoreItem(context.Context, string, string) error { return errReadOnly }
func (*serviceAccountBackend) addAttachment(context.Context, string, string, string, int64, io.Reader) error {
	return errReadOnly
}

// readAttachment is refused: a service account reads only items, not their files (a follow-up).
func (*serviceAccountBackend) readAttachment(context.Context, string, string, item.Attachment, io.Writer) error {
	return errors.New("a service account cannot read attachments yet")
}
func (*serviceAccountBackend) removeAttachment(context.Context, string, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) listItemVersions(context.Context, string, string) (cliprotocol.ItemVersionListResult, error) {
	return cliprotocol.ItemVersionListResult{}, errReadOnly
}
func (*serviceAccountBackend) getItemVersion(context.Context, string, string, string) (*item.Item, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) restoreItemVersion(context.Context, string, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) audit(context.Context, bool) (watchtower.Report, error) {
	return watchtower.Report{}, errReadOnly
}

// serviceAccountSecretSource resolves references for hisar read and run as the service account.
type serviceAccountSecretSource struct {
	ctx    context.Context
	access *serviceAccountBackend
}

func (source *serviceAccountSecretSource) ListVaults() (secretreference.Inventory, error) {
	if err := source.access.loadVaults(source.ctx); err != nil {
		return secretreference.Inventory{}, err
	}
	inventory := secretreference.Inventory{Vaults: []secretreference.Vault{}, IsComplete: len(source.access.issues) == 0}
	for _, vault := range source.access.vaultsByID {
		inventory.Vaults = append(inventory.Vaults, secretreference.Vault{ID: vault.ID, Name: vault.Name})
	}
	return inventory, nil
}

func (source *serviceAccountSecretSource) ListItems(vaultID string) (secretreference.ItemList, error) {
	read, err := source.access.readItems(source.ctx, vaultID)
	if err != nil {
		return secretreference.ItemList{}, err
	}
	return secretreference.ItemList{Items: read.Items, IsComplete: len(read.Issues) == 0 && read.Provenance.HasCompletedSync}, nil
}

// resolveServiceAccountReferences resolves references with the service account token, never the app or a sign-in.
func resolveServiceAccountReferences(ctx context.Context, token string, references []string) ([]string, error) {
	access := &serviceAccountBackend{token: token}
	var values []string
	err := func() error {
		resolved, err := secretreference.ResolveAll(&serviceAccountSecretSource{ctx: ctx, access: access}, references, time.Now())
		if err != nil {
			return err
		}
		for _, reference := range resolved {
			values = append(values, reference.Value)
		}
		return nil
	}()
	return values, access.finish(err)
}

// runServiceAccount is hisar service-account: people create, list, grant, revoke and delete their service accounts.
func runServiceAccount(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	action, args := args[0], args[1:]
	switch action {
	case "create":
		return runCreateServiceAccount(ctx, access, flags, args)
	case "list", "ls":
		if _, err := parse(flags, args); err != nil {
			return err
		}
		return listServiceAccounts(ctx, access)
	case "grant", "revoke":
		positionals, err := parse(flags, args)
		if err != nil {
			return err
		}
		if len(positionals) != 2 {
			return errUsage
		}
		serviceAccount, err := findServiceAccount(ctx, access, positionals[0])
		if err != nil {
			return err
		}
		vault, err := findVaultByNameOrID(ctx, access, positionals[1])
		if err != nil {
			return err
		}
		if action == "grant" {
			if err := access.grantServiceAccount(ctx, serviceAccount.ID, vault.ID); err != nil {
				return err
			}
			fmt.Fprintf(standardError(), "%s can now read %s.\n", serviceAccount.Name, vault.Name)
			return nil
		}
		result, err := access.revokeServiceAccount(ctx, serviceAccount.ID, vault.ID)
		if err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "%s can no longer read %s.\n", serviceAccount.Name, vault.Name)
		return reportServiceAccountRotation(result)
	case "require-approval":
		positionals, err := parse(flags, args)
		if err != nil {
			return err
		}
		if len(positionals) != 1 {
			return errUsage
		}
		serviceAccount, err := findServiceAccount(ctx, access, positionals[0])
		if err != nil {
			return err
		}
		if err := access.requireServiceAccountApproval(ctx, serviceAccount.ID); err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "Every sign-in of %s now waits for your approval on your iPhone or Mac. This can't be turned off.\n", serviceAccount.Name)
		return nil
	case "delete", "rm":
		isConfirmed := flags.Bool("y", false, "delete without asking")
		positionals, err := parse(flags, args)
		if err != nil {
			return err
		}
		if len(positionals) != 1 {
			return errUsage
		}
		serviceAccount, err := findServiceAccount(ctx, access, positionals[0])
		if err != nil {
			return err
		}
		if !*isConfirmed {
			isYes, err := confirm(fmt.Sprintf("Delete the service account %s? Its token stops working at once", serviceAccount.Name))
			if err != nil {
				return err
			}
			if !isYes {
				return errors.New("nothing was deleted")
			}
		}
		result, err := access.revokeServiceAccount(ctx, serviceAccount.ID, "")
		if err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "Deleted the service account %s.\n", serviceAccount.Name)
		return reportServiceAccountRotation(result)
	}
	return errUsage
}

func runCreateServiceAccount(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	lifetimeDays := flags.Int("expires-in", int(apitypes.DefaultServiceAccountLifetime/(24*time.Hour)), "days until the service account expires (1 to 366)")
	isApprovalRequired := flags.Bool("require-approval", false, "make every sign-in wait for your approval on your iPhone or Mac")
	vaultNames := repeatedFlag{}
	flags.Var(&vaultNames, "v", "a vault to give it (repeatable)")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return errUsage
	}
	if *lifetimeDays < 1 || *lifetimeDays > 366 {
		return errors.New("--expires-in must be between 1 and 366 days")
	}
	var vaults []cliprotocol.Vault
	for _, name := range vaultNames {
		vault, err := findVaultByNameOrID(ctx, access, name)
		if err != nil {
			return err
		}
		vaults = append(vaults, vault)
	}
	created, err := access.createServiceAccount(ctx, positionals[0], *lifetimeDays, *isApprovalRequired)
	if err != nil {
		return err
	}
	for _, vault := range vaults {
		if err := access.grantServiceAccount(ctx, created.ServiceAccount.ID, vault.ID); err != nil {
			fmt.Fprintf(standardError(), "Couldn't give it %s: %v\n", vault.Name, err)
			continue
		}
		fmt.Fprintf(standardError(), "It can read %s.\n", vault.Name)
	}
	fmt.Fprintf(standardError(), "Created the service account %s (%s), expiring %s. Its token is below; it is shown only now.\n"+
		"Store it as the CI secret %s. Anyone with it can read the vaults you give this service account.\n",
		created.ServiceAccount.Name, created.ServiceAccount.ID, created.ServiceAccount.ExpiresAt.Local().Format("2006-01-02"), apitypes.ServiceAccountTokenEnvironment)
	_, err = fmt.Fprintln(os.Stdout, created.Token)
	return err
}

func listServiceAccounts(ctx context.Context, access backend) error {
	accounts, err := access.listServiceAccounts(ctx)
	if err != nil {
		return err
	}
	vaultNames := map[string]string{}
	if len(accounts) != 0 {
		if vaults, err := access.listVaults(ctx); err == nil {
			for _, vault := range vaults {
				vaultNames[vault.ID] = vault.Name
			}
		}
	}
	writer := newTableWriter(os.Stdout)
	fmt.Fprintln(writer, "NAME\tEXPIRES\tLAST USED\tAPPROVAL\tVAULTS\tID")
	for _, account := range accounts {
		expires := account.ExpiresAt.Local().Format("2006-01-02")
		if !account.ExpiresAt.After(time.Now()) {
			expires += " (expired)"
		}
		lastUsed := "never"
		if account.LastUsedAt != nil {
			lastUsed = account.LastUsedAt.Local().Format("2006-01-02 15:04")
		}
		names := []string{}
		for _, grant := range account.Vaults {
			names = append(names, cmp.Or(vaultNames[grant.VaultID], grant.VaultID))
		}
		approvalText := "not required"
		if account.RequireApproval {
			approvalText = "required"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n", account.Name, expires, lastUsed, approvalText, strings.Join(names, ", "), account.ID)
	}
	return writer.Flush()
}

// findServiceAccount matches an ID, else a name ignoring case; a name two service accounts have is refused.
func findServiceAccount(ctx context.Context, access backend, nameOrID string) (cliprotocol.ServiceAccount, error) {
	accounts, err := access.listServiceAccounts(ctx)
	if err != nil {
		return cliprotocol.ServiceAccount{}, err
	}
	for _, account := range accounts {
		if account.ID == nameOrID {
			return account, nil
		}
	}
	var matches []cliprotocol.ServiceAccount
	for _, account := range accounts {
		if strings.EqualFold(account.Name, nameOrID) {
			matches = append(matches, account)
		}
	}
	switch len(matches) {
	case 0:
		return cliprotocol.ServiceAccount{}, fmt.Errorf("service account %q: not found", nameOrID)
	case 1:
		return matches[0], nil
	}
	return cliprotocol.ServiceAccount{}, fmt.Errorf("%d service accounts are named %q; use an ID instead", len(matches), nameOrID)
}

func reportServiceAccountRotation(result cliprotocol.ServiceAccountRevokedResult) error {
	if result.RotatedCount != 0 {
		fmt.Fprintf(standardError(), "Rotated the key of %d vault(s) it could read.\n", result.RotatedCount)
	}
	if result.RotationError != "" {
		return fmt.Errorf("the vault keys it held still need rotating: %s; an owner's Hisar rotates them on its next sync", result.RotationError)
	}
	return nil
}
