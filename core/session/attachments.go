package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/item"
)

var (
	// ErrAttachmentTooLarge is a file larger than apitypes.MaxAttachmentSize.
	ErrAttachmentTooLarge = errors.New("a file can be at most 100 MB")
	// ErrTooManyAttachments is an item that already has apitypes.MaxAttachmentsPerItem files.
	ErrTooManyAttachments = fmt.Errorf("an item can have at most %d attachments; remove one first", apitypes.MaxAttachmentsPerItem)
	// ErrAttachmentChanged is a file whose size changed while it was read.
	ErrAttachmentChanged = errors.New("the file changed while it was read; try again")
	// ErrAttachmentUnavailable is an attachment the server does not have complete, or has for another item.
	ErrAttachmentUnavailable = errors.New("this attachment is no longer on the server")
	// ErrAttachmentCorrupt is a download that did not verify.
	ErrAttachmentCorrupt = errors.New("the attachment did not verify; it was not saved")
)

// UploadAttachment seals size bytes read from content in chunks under a new K_file and uploads them for the item, which
// must be live on the server (docs/docs/security/items.md#attachments). It returns the attachment for the item's details; until the item is saved with it,
// nobody can read it. On failure it deletes what it uploaded.
func (s *Session) UploadAttachment(ctx context.Context, vault *Vault, itemID, name string, size int64, content io.Reader) (item.Attachment, error) {
	name, err := item.NormalizeAttachmentName(name)
	if err != nil {
		return item.Attachment{}, err
	}
	if size < 0 {
		return item.Attachment{}, ErrAttachmentChanged
	}
	if size > apitypes.MaxAttachmentSize {
		return item.Attachment{}, ErrAttachmentTooLarge
	}
	if !apitypes.CanWriteItems(vault.Role) {
		return item.Attachment{}, ErrTargetNotWritable
	}
	attachmentID, err := uuid.NewV7()
	if err != nil {
		return item.Attachment{}, err
	}
	attachment := item.Attachment{
		ID: attachmentID.String(), Name: name, Size: size, Key: crypt.GenerateAttachmentKey(), CreatedAt: time.Now().UTC().Truncate(time.Second),
	}
	if _, err := s.Client.CreateAttachment(ctx, vault.ID, attachment.ID, &apitypes.CreateAttachmentRequest{ItemID: itemID, Size: size}); err != nil {
		return item.Attachment{}, err
	}
	if err := s.uploadChunks(ctx, vault, itemID, attachment, content); err != nil {
		_ = s.Client.DeleteAttachment(context.WithoutCancel(ctx), vault.ID, attachment.ID)
		return item.Attachment{}, err
	}
	return attachment, nil
}

func (s *Session) uploadChunks(ctx context.Context, vault *Vault, itemID string, attachment item.Attachment, content io.Reader) error {
	count := crypt.CountAttachmentChunks(attachment.Size)
	plaintext := make([]byte, crypt.AttachmentChunkSize)
	defer clear(plaintext)
	for index := range count {
		chunk := plaintext[:crypt.AttachmentChunkPlaintextSize(attachment.Size, index)]
		if _, err := io.ReadFull(content, chunk); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return ErrAttachmentChanged
			}
			return err
		}
		isLast := index == count-1
		if isLast {
			if extra, err := content.Read(make([]byte, 1)); extra > 0 || (err != nil && !errors.Is(err, io.EOF)) {
				return ErrAttachmentChanged
			}
		}
		sealed, err := crypt.SealAttachmentChunk(attachment.Key, itemID, attachment.ID, uint32(index), isLast, chunk)
		if err != nil {
			return err
		}
		if err := s.Client.PutAttachmentChunk(ctx, vault.ID, attachment.ID, index, sealed); err != nil {
			return err
		}
	}
	return nil
}

// checkAttachment asks the server for the attachment and refuses one it does not have complete for this item and size.
func (s *Session) checkAttachment(ctx context.Context, vault *Vault, itemID string, attachment item.Attachment) error {
	record, err := s.Client.GetAttachment(ctx, vault.ID, attachment.ID)
	if apiclient.IsStatus(err, http.StatusNotFound) {
		return ErrAttachmentUnavailable
	}
	if err != nil {
		return err
	}
	if !record.IsComplete || record.ItemID != itemID || record.Size != attachment.Size || record.ChunkCount != crypt.CountAttachmentChunks(attachment.Size) {
		return ErrAttachmentUnavailable
	}
	return nil
}

// openChunk downloads and opens chunk index of the attachment.
func (s *Session) openChunk(ctx context.Context, vault *Vault, itemID string, attachment item.Attachment, index int64) ([]byte, error) {
	sealed, err := s.Client.GetAttachmentChunk(ctx, vault.ID, attachment.ID, index)
	if apiclient.IsStatus(err, http.StatusNotFound) {
		return nil, ErrAttachmentUnavailable
	}
	if err != nil {
		return nil, err
	}
	isLast := index == crypt.CountAttachmentChunks(attachment.Size)-1
	plaintext, err := crypt.OpenAttachmentChunk(attachment.Key, itemID, attachment.ID, uint32(index), isLast, sealed)
	if err != nil || int64(len(plaintext)) != crypt.AttachmentChunkPlaintextSize(attachment.Size, index) {
		return nil, ErrAttachmentCorrupt
	}
	return plaintext, nil
}

// DownloadAttachment writes the attachment's plaintext to destination, chunk by chunk. Every chunk is opened with its
// index and last flag, so a server cannot reorder, swap or drop chunks; on ErrAttachmentCorrupt or any other error,
// destination holds a partial file the caller must discard.
func (s *Session) DownloadAttachment(ctx context.Context, vault *Vault, itemID string, attachment item.Attachment, destination io.Writer) error {
	if err := s.checkAttachment(ctx, vault, itemID, attachment); err != nil {
		return err
	}
	for index := range crypt.CountAttachmentChunks(attachment.Size) {
		plaintext, err := s.openChunk(ctx, vault, itemID, attachment, index)
		if err != nil {
			return err
		}
		_, err = destination.Write(plaintext)
		clear(plaintext)
		if err != nil {
			return err
		}
	}
	return nil
}

// ReadAttachmentRange returns at most maxBytes of the attachment's plaintext from offset, a multiple of
// crypt.AttachmentChunkSize; an empty result at the end of the file.
func (s *Session) ReadAttachmentRange(ctx context.Context, vault *Vault, itemID string, attachment item.Attachment, offset, maxBytes int64) ([]byte, error) {
	if offset < 0 || offset%crypt.AttachmentChunkSize != 0 || offset > attachment.Size || maxBytes < crypt.AttachmentChunkSize {
		return nil, errors.New("read an attachment from the start of a chunk")
	}
	if offset == 0 {
		if err := s.checkAttachment(ctx, vault, itemID, attachment); err != nil {
			return nil, err
		}
	}
	data := []byte{}
	count := crypt.CountAttachmentChunks(attachment.Size)
	for index := offset / crypt.AttachmentChunkSize; index < count && int64(len(data))+crypt.AttachmentChunkSize <= maxBytes; index++ {
		plaintext, err := s.openChunk(ctx, vault, itemID, attachment, index)
		if err != nil {
			clear(data)
			return nil, err
		}
		data = append(data, plaintext...)
		clear(plaintext)
	}
	return data, nil
}

// AddAttachment uploads a file and saves the item with it, as SaveItem does with base. When the save fails, the item is
// left as it was and the upload is deleted.
func (s *Session) AddAttachment(ctx context.Context, vault *Vault, vaultItem, base *item.Item, name string, size int64, content io.Reader) (*item.Attachment, error) {
	if len(vaultItem.Details.Attachments) >= apitypes.MaxAttachmentsPerItem {
		return nil, ErrTooManyAttachments
	}
	attachment, err := s.UploadAttachment(ctx, vault, vaultItem.ID, name, size, content)
	if err != nil {
		return nil, err
	}
	previous := vaultItem.Details.Attachments
	vaultItem.Details.Attachments = append(slices.Clone(previous), attachment)
	if _, err := s.SaveItem(ctx, vault, vaultItem, base); err != nil {
		vaultItem.Details.Attachments = previous
		_ = s.Client.DeleteAttachment(context.WithoutCancel(ctx), vault.ID, attachment.ID)
		return nil, err
	}
	return &attachment, nil
}

// RemoveAttachment saves the item without the attachment, then deletes the file from the server. A failed deletion
// leaves the file on the server, unreachable, until the item is deleted.
func (s *Session) RemoveAttachment(ctx context.Context, vault *Vault, vaultItem, base *item.Item, attachmentID string) error {
	index := slices.IndexFunc(vaultItem.Details.Attachments, func(attachment item.Attachment) bool { return attachment.ID == attachmentID })
	if index < 0 {
		return ErrAttachmentUnavailable
	}
	previous := vaultItem.Details.Attachments
	vaultItem.Details.Attachments = slices.Delete(slices.Clone(previous), index, index+1)
	if _, err := s.SaveItem(ctx, vault, vaultItem, base); err != nil {
		vaultItem.Details.Attachments = previous
		return err
	}
	_ = s.Client.DeleteAttachment(ctx, vault.ID, attachmentID)
	return nil
}
