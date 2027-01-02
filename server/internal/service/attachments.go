package service

import (
	"context"
	"errors"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/server/internal/store"
)

var (
	errInvalidAttachment    = newError(KindInvalid, "invalid attachment")
	errAttachmentTooLarge   = newError(KindInvalid, "a file can be at most 100 MB")
	errTooManyAttachments   = newError(KindInvalid, "this item has as many attachments as it can have; remove one first")
	errAttachmentItemGone   = newError(KindNotFound, "the item was deleted")
	errAttachmentIncomplete = newError(KindNotFound, "the attachment's upload did not finish")
	errAttachmentExists     = newError(KindConflict, "another attachment has this ID")
	errAttachmentChunk      = newError(KindInvalid, "invalid attachment chunk")
	errAttachmentChunkTaken = newError(KindConflict, "this chunk of the attachment was already uploaded with other content")
)

func convertAttachmentError(err error) error {
	switch {
	case err == nil, store.IsResourceBudget(err):
		return err
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, store.ErrReadOnly):
		return errReadOnly
	case errors.Is(err, store.ErrRotationPending):
		return convertTransitionError(err)
	case errors.Is(err, store.ErrItemGone):
		return errAttachmentItemGone
	case errors.Is(err, store.ErrTooManyAttachments):
		return errTooManyAttachments
	case errors.Is(err, store.ErrAttachmentIncomplete):
		return errAttachmentIncomplete
	case errors.Is(err, store.ErrExists):
		return errAttachmentExists
	case errors.Is(err, store.ErrAttachmentChunk):
		return errAttachmentChunk
	case errors.Is(err, store.ErrConflict):
		return errAttachmentChunkTaken
	}
	return err
}

func convertToProtoAttachment(attachment store.Attachment) apitypes.Attachment {
	return apitypes.Attachment{
		ID: attachment.ID, ItemID: attachment.ItemID, Size: attachment.Size, ChunkCount: attachment.ChunkCount, IsComplete: attachment.IsComplete,
	}
}

// CreateAttachment records an attachment of a live item for its chunks to be uploaded to (docs/docs/security/items.md#attachments). Only an owner or editor
// may add one, never while a removal's key rotation is pending, at most apitypes.MaxAttachmentSize bytes and
// apitypes.MaxAttachmentsPerItem per item, and within the vault's attachment budget (docs/docs/security/server.md#growth-budgets).
func (s *Service) CreateAttachment(ctx context.Context, actor Actor, vaultID, attachmentID string, request *apitypes.CreateAttachmentRequest) (apitypes.Attachment, error) {
	if err := s.CheckItemWrite(ctx, actor, vaultID); err != nil {
		return apitypes.Attachment{}, err
	}
	if !IsValidUUID(attachmentID) || !IsValidUUID(request.ItemID) || request.Size < 0 {
		return apitypes.Attachment{}, errInvalidAttachment
	}
	if request.Size > apitypes.MaxAttachmentSize {
		return apitypes.Attachment{}, errAttachmentTooLarge
	}
	attachment := store.Attachment{ID: attachmentID, VaultID: vaultID, ItemID: request.ItemID, Size: request.Size}
	if err := s.store.CreateAttachment(ctx, actor.AccountID, &attachment, apitypes.MaxAttachmentsPerItem); err != nil {
		return apitypes.Attachment{}, convertAttachmentError(err)
	}
	s.recordAudit(ctx, actor, auditAttachmentAdded, map[string]any{"vault": vaultID, "item": request.ItemID, "attachment": attachmentID, "size": request.Size})
	return convertToProtoAttachment(attachment), nil
}

// GetAttachment tells any member of the vault an attachment's item, size and whether its upload finished.
func (s *Service) GetAttachment(ctx context.Context, actor Actor, vaultID, attachmentID string) (apitypes.Attachment, error) {
	if !IsValidUUID(attachmentID) {
		return apitypes.Attachment{}, ErrNotFound
	}
	attachment, err := s.store.GetAttachment(ctx, vaultID, actor.AccountID, attachmentID)
	if err != nil {
		return apitypes.Attachment{}, convertAttachmentError(err)
	}
	return convertToProtoAttachment(attachment), nil
}

// PutAttachmentChunk stores one sealed chunk of an attachment, from an owner or editor of the vault.
func (s *Service) PutAttachmentChunk(ctx context.Context, actor Actor, vaultID, attachmentID string, index int64, chunk *apitypes.AttachmentChunk) error {
	if !IsValidUUID(attachmentID) {
		return ErrNotFound
	}
	if index < 0 || len(chunk.Ciphertext) == 0 {
		return errAttachmentChunk
	}
	_, err := s.store.PutAttachmentChunk(ctx, vaultID, actor.AccountID, attachmentID, index, chunk.Ciphertext)
	return convertAttachmentError(err)
}

// GetAttachmentChunk returns one sealed chunk of a complete attachment to any member of the vault.
func (s *Service) GetAttachmentChunk(ctx context.Context, actor Actor, vaultID, attachmentID string, index int64) (apitypes.AttachmentChunk, error) {
	if !IsValidUUID(attachmentID) || index < 0 {
		return apitypes.AttachmentChunk{}, ErrNotFound
	}
	ciphertext, err := s.store.GetAttachmentChunk(ctx, vaultID, actor.AccountID, attachmentID, index)
	if err != nil {
		return apitypes.AttachmentChunk{}, convertAttachmentError(err)
	}
	return apitypes.AttachmentChunk{Ciphertext: ciphertext}, nil
}

// DeleteAttachment deletes an attachment and its chunks, for an owner or editor of the vault.
func (s *Service) DeleteAttachment(ctx context.Context, actor Actor, vaultID, attachmentID string) error {
	if err := s.CheckItemWrite(ctx, actor, vaultID); err != nil {
		return err
	}
	if !IsValidUUID(attachmentID) {
		return ErrNotFound
	}
	deleted, err := s.store.DeleteAttachment(ctx, vaultID, actor.AccountID, attachmentID)
	if err != nil {
		return convertAttachmentError(err)
	}
	s.recordAudit(ctx, actor, auditAttachmentDeleted, map[string]any{"vault": vaultID, "item": deleted.ItemID, "attachment": attachmentID})
	return nil
}
