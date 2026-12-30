package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
)

const attachmentUsage = "get <item> <file> [-o path] [-v vault] | rm <item> <file> [-v vault]"

var errUpdateAppForAttachments = errors.New("update the Hisar app to use attachments, or run hisar --standalone")

// runAttach attaches a file to an item.
func runAttach(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	name := flags.String("name", "", "the name the attachment gets (default: the file's name)")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 2 {
		return errUsage
	}
	vault, vaultItem, err := findBackendItem(ctx, access, *vaultName, positionals[0])
	if err != nil {
		return err
	}
	file, err := os.Open(positionals[1])
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("attach a file, not a folder or a device")
	}
	if info.Size() > apitypes.MaxAttachmentSize {
		return errors.New("a file can be at most 100 MiB")
	}
	attachmentName := *name
	if attachmentName == "" {
		attachmentName = filepath.Base(positionals[1])
	}
	if attachmentName, err = item.NormalizeAttachmentName(attachmentName); err != nil {
		return err
	}
	if err := access.addAttachment(ctx, vault.ID, vaultItem.ID, attachmentName, info.Size(), file); err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Attached %q to %q.\n", attachmentName, vaultItem.Overview.Title)
	return nil
}

// runListAttachments lists an item's attachments.
func runListAttachments(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return errUsage
	}
	_, vaultItem, err := findBackendItem(ctx, access, *vaultName, positionals[0])
	if err != nil {
		return err
	}
	if len(vaultItem.Details.Attachments) == 0 {
		fmt.Fprintf(standardError(), "%q has no attachments.\n", vaultItem.Overview.Title)
		return nil
	}
	writer := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tSIZE\tADDED\tID")
	for _, attachment := range vaultItem.Details.Attachments {
		added := ""
		if !attachment.CreatedAt.IsZero() {
			added = attachment.CreatedAt.Local().Format("2006-01-02")
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", attachment.Name, formatByteSize(attachment.Size), added, attachment.ID)
	}
	return writer.Flush()
}

func formatByteSize(size int64) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(size)/(1<<10))
	}
	return fmt.Sprintf("%d B", size)
}

// runAttachment saves or removes one attachment of an item.
func runAttachment(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	var outputPath string
	flags.StringVar(&outputPath, "o", "", "save to this file, which must not exist (default: the attachment's name in this directory; - for standard output)")
	flags.StringVar(&outputPath, "out", "", "the same as -o")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 3 || (positionals[0] != "get" && positionals[0] != "rm") {
		return errUsage
	}
	vault, vaultItem, err := findBackendItem(ctx, access, *vaultName, positionals[1])
	if err != nil {
		return err
	}
	attachment := vaultItem.FindAttachment(positionals[2])
	if attachment == nil {
		return fmt.Errorf("%q has no attachment %q, or more than one with that name; use its ID from hisar attachments", vaultItem.Overview.Title, positionals[2])
	}
	if positionals[0] == "rm" {
		isConfirmed, err := confirm(fmt.Sprintf("Remove %q from %q?", attachment.Name, vaultItem.Overview.Title))
		if err != nil || !isConfirmed {
			return err
		}
		if err := access.removeAttachment(ctx, vault.ID, vaultItem.ID, attachment.ID); err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "Removed %q.\n", attachment.Name)
		return nil
	}
	if outputPath == "-" {
		return access.readAttachment(ctx, vault.ID, vaultItem.ID, *attachment, os.Stdout)
	}
	if outputPath == "" {
		// The name comes from the item, which any editor of the vault writes: it never names another directory.
		name, err := item.NormalizeAttachmentName(attachment.Name)
		if err != nil {
			return errors.New("the attachment's name can't be a file name here; choose one with -o")
		}
		outputPath = name
	}
	if err := writeNewAttachmentFile(outputPath, func(file io.Writer) error {
		return access.readAttachment(ctx, vault.ID, vaultItem.ID, *attachment, file)
	}); err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Saved %q to %s.\n", attachment.Name, outputPath)
	return nil
}

// writeNewAttachmentFile creates path, readable by the user only, and never over an existing file; a failed write
// removes it, so path never holds a partial or unverified file.
func writeNewAttachmentFile(path string, write func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists; choose another file with -o", path)
	}
	if err != nil {
		return err
	}
	if err := write(file); err != nil {
		file.Close()
		os.Remove(path)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}

func (access *standaloneBackend) addAttachment(ctx context.Context, vaultID, itemID, name string, size int64, content io.Reader) error {
	vaultItem, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return err
	}
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	edited, base := *vaultItem, *vaultItem
	delete(access.itemsByVaultID, vaultID)
	_, err = access.unlockedSession.AddAttachment(ctx, vault, &edited, &base, name, size, content)
	return err
}

func (access *standaloneBackend) readAttachment(ctx context.Context, vaultID, itemID string, attachment item.Attachment, destination io.Writer) error {
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	return access.unlockedSession.DownloadAttachment(ctx, vault, itemID, attachment, destination)
}

func (access *standaloneBackend) removeAttachment(ctx context.Context, vaultID, itemID, attachmentID string) error {
	vaultItem, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return err
	}
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return err
	}
	edited, base := *vaultItem, *vaultItem
	delete(access.itemsByVaultID, vaultID)
	return access.unlockedSession.RemoveAttachment(ctx, vault, &edited, &base, attachmentID)
}

func (access appBackend) checkAttachments() error {
	if !access.client.hello.HasFeature(cliprotocol.FeatureAttachments) {
		return errUpdateAppForAttachments
	}
	return nil
}

// addAttachment sends the file to the app, which encrypts and uploads it; at most cliprotocol.MaxAttachmentAddSize.
func (access appBackend) addAttachment(ctx context.Context, vaultID, itemID, name string, size int64, content io.Reader) error {
	if err := access.checkAttachments(); err != nil {
		return err
	}
	if size > cliprotocol.MaxAttachmentAddSize {
		return fmt.Errorf("through the Hisar app, hisar attaches files of at most %d MiB; attach larger files in the app, or run hisar --standalone", cliprotocol.MaxAttachmentAddSize>>20)
	}
	data := make([]byte, size)
	defer clear(data)
	if _, err := io.ReadFull(content, data); err != nil {
		return errors.New("the file changed while it was read; try again")
	}
	return access.client.call(ctx, cliprotocol.Request{
		Type: cliprotocol.TypeAddAttachment, VaultID: vaultID, ItemID: itemID, Name: name, Data: data,
	}, nil)
}

// readAttachment reads the file from the app a range at a time; the app verifies every chunk.
func (access appBackend) readAttachment(ctx context.Context, vaultID, itemID string, attachment item.Attachment, destination io.Writer) error {
	if err := access.checkAttachments(); err != nil {
		return err
	}
	var offset int64
	for {
		var result cliprotocol.AttachmentDataResult
		err := access.client.call(ctx, cliprotocol.Request{
			Type: cliprotocol.TypeReadAttachment, VaultID: vaultID, ItemID: itemID, AttachmentID: attachment.ID, Offset: offset,
		}, &result)
		if err != nil {
			return err
		}
		if result.Size != attachment.Size || offset+int64(len(result.Data)) > result.Size {
			return errors.New("the attachment changed while it was read; try again")
		}
		if _, err := destination.Write(result.Data); err != nil {
			clear(result.Data)
			return err
		}
		clear(result.Data)
		offset += int64(len(result.Data))
		if offset == result.Size {
			return nil
		}
		if len(result.Data) == 0 {
			return errors.New("the attachment ended early; try again")
		}
	}
}

func (access appBackend) removeAttachment(ctx context.Context, vaultID, itemID, attachmentID string) error {
	if err := access.checkAttachments(); err != nil {
		return err
	}
	return access.client.call(ctx, cliprotocol.Request{
		Type: cliprotocol.TypeRemoveAttachment, VaultID: vaultID, ItemID: itemID, AttachmentID: attachmentID,
	}, nil)
}
