package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
)

// runTrash lists a vault's recently deleted items, which hisar restore brings back.
func runTrash(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 0 {
		return errUsage
	}
	vault, err := findVaultByNameOrID(ctx, access, *vaultName)
	if err != nil {
		return err
	}
	trashedItems, err := access.listTrash(ctx, vault.ID)
	if err != nil {
		return err
	}
	if len(trashedItems) == 0 {
		fmt.Fprintf(standardError(), "No recently deleted items in %s.\n", vault.Name)
		return nil
	}
	writer := newTableWriter(os.Stdout)
	fmt.Fprintln(writer, "TITLE\tUSERNAME\tTYPE\tDELETED\tRESTORABLE UNTIL\tID")
	for _, trashedItem := range trashedItems {
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n", trashedItem.Item.Title, trashedItem.Item.Username, trashedItem.Item.Category,
			formatTrashDate(trashedItem.DeletedAt), formatTrashDate(trashedItem.ExpiresAt), trashedItem.Item.ID)
	}
	return writer.Flush()
}

// runRestore brings a recently deleted item back into its vault, found by ID or title among the vault's trash.
func runRestore(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return errUsage
	}
	vault, err := findVaultByNameOrID(ctx, access, *vaultName)
	if err != nil {
		return err
	}
	trashedItems, err := access.listTrash(ctx, vault.ID)
	if err != nil {
		return err
	}
	restorable, err := findItem(convertTrashedItems(trashedItems), positionals[0])
	if err != nil {
		return fmt.Errorf("recently deleted items of %s: %w", vault.Name, err)
	}
	if err := access.restoreItem(ctx, vault.ID, restorable.ID); err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Restored %q to %s.\n", restorable.Overview.Title, vault.Name)
	return nil
}

// convertTrashedItems gives findItem the IDs and titles of recently deleted items.
func convertTrashedItems(trashedItems []cliprotocol.TrashedItem) []item.Item {
	items := make([]item.Item, 0, len(trashedItems))
	for _, trashedItem := range trashedItems {
		items = append(items, item.Item{ID: trashedItem.Item.ID, Overview: item.Overview{Title: trashedItem.Item.Title}})
	}
	return items
}

// formatTrashDate shows an RFC 3339 time as a local date and time, or as it came when it is not one.
func formatTrashDate(value string) string {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.Local().Format("2006-01-02 15:04")
}
