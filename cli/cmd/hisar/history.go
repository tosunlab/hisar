package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

// maskedSecret stands for a secret hisar history --show prints without --reveal.
const maskedSecret = "********"

var errNeedsHistoryUpdate = errors.New("this version of the Hisar app does not show item history; update the Hisar app, or run hisar with --standalone")

// runHistory lists an item's versions, shows one with --show (secrets masked unless --reveal), or restores one with
// --restore. A version is its number in the list, 1 the newest, or its revision ID.
func runHistory(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	shownVersion := flags.String("show", "", "show this version's fields: its number in the list, or its revision ID")
	restoredVersion := flags.String("restore", "", "save this version as the item's current version")
	isRevealed := flags.Bool("reveal", false, "with --show, print the secrets instead of hiding them")
	isYes := flags.Bool("y", false, "restore without asking")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 || *shownVersion != "" && *restoredVersion != "" || *isRevealed && *shownVersion == "" {
		return errUsage
	}
	vault, vaultItem, err := findBackendItem(ctx, access, *vaultName, positionals[0])
	if err != nil {
		return err
	}
	list, err := access.listItemVersions(ctx, vault.ID, vaultItem.ID)
	if err != nil {
		return err
	}
	switch {
	case *shownVersion != "":
		number, version, err := selectItemVersion(list.Versions, *shownVersion)
		if err != nil {
			return err
		}
		versionItem, err := access.getItemVersion(ctx, vault.ID, vaultItem.ID, version.Revision)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "Version %d of %q, saved %s%s.\n", number, vaultItem.Overview.Title, formatVersionTime(version.UpdatedAt), describeVersionAuthor(version))
		if !*isRevealed {
			maskItemSecrets(versionItem)
		}
		if err := writeItem(os.Stdout, versionItem); err != nil {
			return err
		}
		if !*isRevealed && hasItemSecrets(versionItem) {
			fmt.Fprintln(standardError(), "Secrets are hidden. Add --reveal to show them.")
		}
		return nil
	case *restoredVersion != "":
		return restoreItemVersion(ctx, access, vault, vaultItem, list, *restoredVersion, *isYes)
	}
	return writeItemVersions(os.Stdout, list.Versions)
}

func restoreItemVersion(ctx context.Context, access backend, vault cliprotocol.Vault, vaultItem *item.Item, list cliprotocol.ItemVersionListResult, selector string, isYes bool) error {
	if !list.CanRestore {
		return session.ErrRestoreNotAllowed
	}
	number, version, err := selectItemVersion(list.Versions, selector)
	if err != nil {
		return err
	}
	switch {
	case version.IsCurrent:
		return session.ErrItemVersionCurrent
	case version.IsDeleted:
		return session.ErrItemVersionDeleted
	case version.IsUnavailable:
		return session.ErrItemVersionUnavailable
	}
	question := fmt.Sprintf("Restore version %d of %q, saved %s? It becomes the current version, and the current one stays in the history.",
		number, vaultItem.Overview.Title, formatVersionTime(version.UpdatedAt))
	isConfirmed, err := confirmChange(isYes, question)
	if err != nil || !isConfirmed {
		return err
	}
	if err := access.restoreItemVersion(ctx, vault.ID, vaultItem.ID, version.Revision); err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Restored version %d of %q.\n", number, vaultItem.Overview.Title)
	return nil
}

// selectItemVersion finds a version by its number in the list, 1 the newest, or by its revision ID.
func selectItemVersion(versions []cliprotocol.ItemVersion, selector string) (int, cliprotocol.ItemVersion, error) {
	if number, err := strconv.Atoi(selector); err == nil {
		if number < 1 || number > len(versions) {
			return 0, cliprotocol.ItemVersion{}, fmt.Errorf("choose a version from 1 to %d", len(versions))
		}
		return number, versions[number-1], nil
	}
	for index, version := range versions {
		if version.Revision == selector {
			return index + 1, version, nil
		}
	}
	return 0, cliprotocol.ItemVersion{}, fmt.Errorf("version %q: not found; list the versions with hisar history <item>", selector)
}

// writeItemVersions lists the versions, newest first, with what each changed from the one before it.
func writeItemVersions(output io.Writer, versions []cliprotocol.ItemVersion) error {
	writer := newTableWriter(output)
	fmt.Fprintln(writer, "VERSION\tSAVED\tBY\tCHANGES\tREVISION")
	for index, version := range versions {
		fmt.Fprintf(writer, "%d\t%s\t%s\t%s\t%s\n", index+1, formatVersionTime(version.UpdatedAt), version.UpdatedBy, describeVersionChanges(version, index == len(versions)-1), version.Revision)
	}
	return writer.Flush()
}

func describeVersionChanges(version cliprotocol.ItemVersion, isOldest bool) string {
	var description string
	switch {
	case version.IsDeleted:
		description = "Deleted"
	case version.IsUnavailable:
		description = "Saved with a vault key you don't have"
	case len(version.ChangedFields) > 0:
		description = strings.Join(version.ChangedFields, ", ")
	case isOldest:
		description = "Oldest version kept"
	default:
		description = "No changes to fields"
	}
	if version.IsCurrent {
		description += " (current)"
	}
	return description
}

func describeVersionAuthor(version cliprotocol.ItemVersion) string {
	if version.UpdatedBy == "" {
		return ""
	}
	return " by " + version.UpdatedBy
}

func formatVersionTime(updatedAt string) string {
	if parsed, err := time.Parse(time.RFC3339, updatedAt); err == nil {
		return parsed.Local().Format("2006-01-02 15:04")
	}
	return updatedAt
}

// maskItemSecrets hides what hisar get keeps for -f: the password and secret fields, a card's number among them.
func maskItemSecrets(vaultItem *item.Item) {
	if vaultItem.Details.Password != "" {
		vaultItem.Details.Password = maskedSecret
	}
	for index := range vaultItem.Details.Fields {
		if field := &vaultItem.Details.Fields[index]; field.Concealed && field.Value != "" {
			field.Value = maskedSecret
		}
	}
}

func hasItemSecrets(vaultItem *item.Item) bool {
	for _, field := range vaultItem.Details.Fields {
		if field.Concealed && field.Value != "" {
			return true
		}
	}
	return vaultItem.Details.Password != ""
}

func (access appBackend) listItemVersions(ctx context.Context, vaultID, itemID string) (cliprotocol.ItemVersionListResult, error) {
	if !access.client.hello.HasFeature(cliprotocol.FeatureItemHistory) {
		return cliprotocol.ItemVersionListResult{}, errNeedsHistoryUpdate
	}
	var result cliprotocol.ItemVersionListResult
	err := access.client.call(ctx, cliprotocol.Request{Type: cliprotocol.TypeListItemVersion, VaultID: vaultID, ItemID: itemID}, &result)
	return result, err
}

func (access appBackend) getItemVersion(ctx context.Context, vaultID, itemID, revision string) (*item.Item, error) {
	if !access.client.hello.HasFeature(cliprotocol.FeatureItemHistory) {
		return nil, errNeedsHistoryUpdate
	}
	var itemResult cliprotocol.ItemResult
	request := cliprotocol.Request{Type: cliprotocol.TypeGetItemVersion, VaultID: vaultID, ItemID: itemID, Revision: revision}
	if err := access.client.call(ctx, request, &itemResult); err != nil {
		return nil, err
	}
	vaultItem := convertFromAppItem(itemResult.Item)
	return &vaultItem, nil
}

func (access appBackend) restoreItemVersion(ctx context.Context, vaultID, itemID, revision string) error {
	if !access.client.hello.HasFeature(cliprotocol.FeatureItemHistory) {
		return errNeedsHistoryUpdate
	}
	request := cliprotocol.Request{Type: cliprotocol.TypeRestoreItemVersion, VaultID: vaultID, ItemID: itemID, Revision: revision}
	return access.client.call(ctx, request, nil)
}

func (access *standaloneBackend) listItemVersions(ctx context.Context, vaultID, itemID string) (cliprotocol.ItemVersionListResult, error) {
	current, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return cliprotocol.ItemVersionListResult{}, err
	}
	vault, versions, err := access.fetchItemHistory(ctx, vaultID, itemID)
	if err != nil {
		return cliprotocol.ItemVersionListResult{}, err
	}
	defer session.ClearItemVersions(versions)
	authors := access.unlockedSession.NameVersionAuthors(ctx, versions)
	result := cliprotocol.ItemVersionListResult{Versions: make([]cliprotocol.ItemVersion, 0, len(versions)), CanRestore: apitypes.CanWriteItems(vault.Role)}
	for _, version := range versions {
		summary := cliprotocol.ItemVersion{
			Revision: version.Revision, UpdatedAt: version.UpdatedAt.UTC().Format(time.RFC3339), UpdatedBy: authors[version.UpdatedBy],
			IsCurrent: version.Revision == current.Revision, IsDeleted: version.IsDeleted, IsUnavailable: version.IsUnavailable, ChangedFields: version.ChangedFields,
		}
		if version.Item != nil {
			summary.Title = version.Item.Overview.Title
		}
		result.Versions = append(result.Versions, summary)
	}
	return result, nil
}

func (access *standaloneBackend) getItemVersion(ctx context.Context, vaultID, itemID, revision string) (*item.Item, error) {
	_, versions, err := access.fetchItemHistory(ctx, vaultID, itemID)
	if err != nil {
		return nil, err
	}
	version, err := session.FindItemVersion(versions, revision)
	if err != nil {
		return nil, err
	}
	return version.Item, nil
}

func (access *standaloneBackend) restoreItemVersion(ctx context.Context, vaultID, itemID, revision string) error {
	current, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return err
	}
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	delete(access.itemsByVaultID, vaultID)
	_, err = access.unlockedSession.RestoreItemVersion(ctx, vault, current, revision)
	return err
}

func (access *standaloneBackend) fetchItemHistory(ctx context.Context, vaultID, itemID string) (*session.Vault, []session.ItemVersion, error) {
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return nil, nil, err
	}
	versions, err := access.unlockedSession.GetItemHistory(ctx, vault, itemID)
	return vault, versions, err
}
