package store

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tryhisar/hisar/core/crypt"
)

// AttachmentByteCapacity is a vault's attachment budget (docs/docs/security/server.md#growth-budgets): the sealed size of its attachments plus
// attachmentRowCharge each.
const AttachmentByteCapacity int64 = 1 << 30

// attachmentRowCharge is the fixed charge of one attachment on top of its sealed chunks.
const attachmentRowCharge = 256

var (
	// ErrAttachmentBudget is a vault's attachments growing past AttachmentByteCapacity.
	ErrAttachmentBudget = errors.New("store: attachment growth budget exceeded")
	// ErrTooManyAttachments is an item that already has maxAttachments attachments.
	ErrTooManyAttachments = errors.New("store: the item has as many attachments as it can")
	// ErrItemGone is an attachment for an item the vault does not have live.
	ErrItemGone = errors.New("store: the item does not exist")
	// ErrAttachmentIncomplete is a read of an attachment whose chunks are not all uploaded.
	ErrAttachmentIncomplete = errors.New("store: the attachment is not complete")
	// ErrAttachmentChunk is a chunk outside the attachment or of the wrong sealed size.
	ErrAttachmentChunk = errors.New("store: invalid attachment chunk")
)

// Attachment is the server's record of an attachment: never its name or key.
type Attachment struct {
	ID         string
	VaultID    string
	ItemID     string
	Size       int64
	ChunkCount int64
	IsComplete bool
}

// attachmentCharge is what AttachmentUsage counts for an attachment of size plaintext bytes.
func attachmentCharge(size int64) int64 {
	return crypt.AttachmentCiphertextSize(size) + attachmentRowCharge
}

// AttachmentUsage is the vault's attachment usage, read under the vault's lock.
func AttachmentUsage(ctx context.Context, transaction pgx.Tx, vaultID string) (int64, error) {
	var used int64
	err := transaction.QueryRow(ctx, `SELECT coalesce(sum(size + chunk_count::bigint*$2 + $3), 0) FROM attachments WHERE vault_id = $1`,
		vaultID, crypt.AttachmentChunkOverhead, attachmentRowCharge).Scan(&used)
	return used, err
}

func checkAttachmentUsage(before, after int64) error {
	if after > AttachmentByteCapacity && after > before {
		return ErrAttachmentBudget
	}
	return nil
}

// CreateAttachment records an attachment of a live item, before its chunks are uploaded. It locks the vault, refuses with
// ErrNotFound unless accountID is a member, ErrReadOnly for a reader, ErrRotationPending while a removal's rotation is
// pending, ErrItemGone unless the item is live in the vault, ErrTooManyAttachments past maxAttachments on the item and
// ErrAttachmentBudget past the vault's budget. Creating the same attachment again is a no-op; another with its ID is
// ErrExists.
func (s *Store) CreateAttachment(ctx context.Context, accountID string, attachment *Attachment, maxAttachments int) error {
	return s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		vault, err := lockVaultRow(ctx, transaction, attachment.VaultID)
		if err != nil {
			return err
		}
		if err := requireVaultWriter(ctx, transaction, attachment.VaultID, accountID); err != nil {
			return err
		}
		if vault.needsRotation {
			return ErrRotationPending
		}
		attachment.ChunkCount = crypt.CountAttachmentChunks(attachment.Size)
		var existing Attachment
		err = transaction.QueryRow(ctx, `SELECT vault_id::text, item_id::text, size FROM attachments WHERE id = $1`, attachment.ID).
			Scan(&existing.VaultID, &existing.ItemID, &existing.Size)
		switch {
		case err == nil && existing.VaultID == attachment.VaultID && existing.ItemID == attachment.ItemID && existing.Size == attachment.Size:
			return nil
		case err == nil:
			return ErrExists
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		var isLive bool
		err = transaction.QueryRow(ctx, `SELECT NOT deleted FROM items WHERE vault_id = $1 AND id = $2`, attachment.VaultID, attachment.ItemID).Scan(&isLive)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !isLive) {
			return ErrItemGone
		}
		if err != nil {
			return err
		}
		var count int
		if err := transaction.QueryRow(ctx, `SELECT count(*) FROM attachments WHERE vault_id = $1 AND item_id = $2`,
			attachment.VaultID, attachment.ItemID).Scan(&count); err != nil {
			return err
		}
		if count >= maxAttachments {
			return ErrTooManyAttachments
		}
		before, err := AttachmentUsage(ctx, transaction, attachment.VaultID)
		if err != nil {
			return err
		}
		if err := checkAttachmentUsage(before, before+attachmentCharge(attachment.Size)); err != nil {
			return err
		}
		_, err = transaction.Exec(ctx, `INSERT INTO attachments (id, vault_id, item_id, size, chunk_count) VALUES ($1, $2, $3, $4, $5)`,
			attachment.ID, attachment.VaultID, attachment.ItemID, attachment.Size, attachment.ChunkCount)
		return err
	})
}

func scanAttachment(row pgx.Row) (Attachment, error) {
	var attachment Attachment
	err := row.Scan(&attachment.ID, &attachment.VaultID, &attachment.ItemID, &attachment.Size, &attachment.ChunkCount, &attachment.IsComplete)
	return attachment, convertNoRowsToNotFound(err)
}

const attachmentColumns = `id::text, vault_id::text, item_id::text, size, chunk_count, completed_at IS NOT NULL`

// GetAttachment returns an attachment of the vault to any member; ErrNotFound for anyone else or another vault's.
func (s *Store) GetAttachment(ctx context.Context, vaultID, accountID, attachmentID string) (Attachment, error) {
	role, err := queryVaultRole(ctx, s.pool, vaultID, accountID)
	if err != nil {
		return Attachment{}, err
	}
	if role == "" {
		return Attachment{}, ErrNotFound
	}
	return scanAttachment(s.pool.QueryRow(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE id = $1 AND vault_id = $2`, attachmentID, vaultID))
}

// PutAttachmentChunk stores chunk index of an attachment, from a writer of its vault. The chunk must have exactly the
// sealed size its position takes (ErrAttachmentChunk); a chunk once stored never changes: the same bytes again are a
// no-op, other bytes ErrConflict. The attachment is complete once every chunk is stored, and isComplete reports it.
func (s *Store) PutAttachmentChunk(ctx context.Context, vaultID, accountID, attachmentID string, index int64, ciphertext []byte) (isComplete bool, err error) {
	err = s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		if _, err := lockVaultRow(ctx, transaction, vaultID); err != nil {
			return err
		}
		if err := requireVaultWriter(ctx, transaction, vaultID, accountID); err != nil {
			return err
		}
		attachment, err := scanAttachment(transaction.QueryRow(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE id = $1 AND vault_id = $2 FOR UPDATE`,
			attachmentID, vaultID))
		if err != nil {
			return err
		}
		plaintextSize := crypt.AttachmentChunkPlaintextSize(attachment.Size, index)
		if plaintextSize < 0 || int64(len(ciphertext)) != plaintextSize+crypt.AttachmentChunkOverhead {
			return ErrAttachmentChunk
		}
		var stored []byte
		err = transaction.QueryRow(ctx, `SELECT ciphertext FROM attachment_chunks WHERE attachment_id = $1 AND n = $2`, attachmentID, index).Scan(&stored)
		switch {
		case err == nil && bytes.Equal(stored, ciphertext):
			isComplete = attachment.IsComplete
			return nil
		case err == nil:
			return ErrConflict
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if _, err := transaction.Exec(ctx, `INSERT INTO attachment_chunks (attachment_id, n, ciphertext) VALUES ($1, $2, $3)`, attachmentID, index, ciphertext); err != nil {
			return err
		}
		return transaction.QueryRow(ctx, `
			WITH completed AS (
				UPDATE attachments SET completed_at = now()
				WHERE id = $1 AND completed_at IS NULL AND (SELECT count(*) FROM attachment_chunks WHERE attachment_id = $1) = chunk_count
				RETURNING 1
			) SELECT EXISTS (SELECT 1 FROM completed)`, attachmentID).Scan(&isComplete)
	})
	return isComplete, err
}

// GetAttachmentChunk returns chunk index of a complete attachment to any member of its vault.
func (s *Store) GetAttachmentChunk(ctx context.Context, vaultID, accountID, attachmentID string, index int64) ([]byte, error) {
	attachment, err := s.GetAttachment(ctx, vaultID, accountID, attachmentID)
	if err != nil {
		return nil, err
	}
	if !attachment.IsComplete {
		return nil, ErrAttachmentIncomplete
	}
	if index < 0 || index >= attachment.ChunkCount {
		return nil, ErrNotFound
	}
	var ciphertext []byte
	err = s.pool.QueryRow(ctx, `SELECT ciphertext FROM attachment_chunks WHERE attachment_id = $1 AND n = $2`, attachmentID, index).Scan(&ciphertext)
	return ciphertext, convertNoRowsToNotFound(err)
}

// DeleteAttachment deletes an attachment and its chunks, for a writer of its vault, and returns what it deleted.
func (s *Store) DeleteAttachment(ctx context.Context, vaultID, accountID, attachmentID string) (Attachment, error) {
	var deleted Attachment
	err := s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		if _, err := lockVaultRow(ctx, transaction, vaultID); err != nil {
			return err
		}
		if err := requireVaultWriter(ctx, transaction, vaultID, accountID); err != nil {
			return err
		}
		var err error
		deleted, err = scanAttachment(transaction.QueryRow(ctx, `DELETE FROM attachments WHERE id = $1 AND vault_id = $2 RETURNING `+attachmentColumns,
			attachmentID, vaultID))
		return err
	})
	return deleted, err
}

// PruneIncompleteAttachments deletes attachments whose upload did not finish within maxAge.
func (s *Store) PruneIncompleteAttachments(ctx context.Context, maxAge time.Duration) (int64, error) {
	commandTag, err := s.pool.Exec(ctx, `DELETE FROM attachments WHERE completed_at IS NULL AND created_at < now() - $1::interval`, maxAge)
	return commandTag.RowsAffected(), err
}

// deleteItemAttachments deletes the attachments of an item a tombstone replaces; the caller holds the vault's lock.
func deleteItemAttachments(ctx context.Context, transaction pgx.Tx, vaultID, itemID string) error {
	_, err := transaction.Exec(ctx, `DELETE FROM attachments WHERE vault_id = $1 AND item_id = $2`, vaultID, itemID)
	return err
}

// moveItemAttachments takes the attachments of items moving from source to target along, refusing with
// ErrAttachmentBudget when they grow the target past its budget. The caller holds both vaults' locks.
func moveItemAttachments(ctx context.Context, transaction pgx.Tx, sourceVaultID, targetVaultID string, itemIDs []string) error {
	before, err := AttachmentUsage(ctx, transaction, targetVaultID)
	if err != nil {
		return err
	}
	commandTag, err := transaction.Exec(ctx, `UPDATE attachments SET vault_id = $2 WHERE vault_id = $1 AND item_id = ANY($3::uuid[])`,
		sourceVaultID, targetVaultID, itemIDs)
	if err != nil || commandTag.RowsAffected() == 0 {
		return err
	}
	after, err := AttachmentUsage(ctx, transaction, targetVaultID)
	if err != nil {
		return err
	}
	return checkAttachmentUsage(before, after)
}
