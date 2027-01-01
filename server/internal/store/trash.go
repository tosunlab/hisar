package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/tryhisar/hisar/core/apitypes"
)

// ErrNotInTrash is a restore of an item that is not in its vault's trash: never deleted there, deleted more than
// TrashRetentionDays ago, deleted by a move, or its last version gone with a key rotation.
var ErrNotInTrash = errors.New("store: the item is not in the trash")

// isKeptForTrash is true for an item_history row h that a recently deleted item is restored from. $2 is
// apitypes.TrashRetentionDays.
const isKeptForTrash = `EXISTS(SELECT 1 FROM item_trash t WHERE t.vault_id=h.vault_id AND t.id=h.id AND t.restore_revision=h.revision
	AND t.deleted_at>now()-make_interval(days=>$2::int))`

// insertTrashEntry records that tombstone, just written, deleted the live revision restoreRevision, and reports whether
// it did. A revision with no history row (data older than the history table) leaves the item unrestorable, as before.
func insertTrashEntry(ctx context.Context, transaction pgx.Tx, vaultID string, tombstone *Item, restoreRevision string) (bool, error) {
	commandTag, err := transaction.Exec(ctx, `
		INSERT INTO item_trash (vault_id, id, revision, restore_revision, deleted_at, deleted_by)
		SELECT h.vault_id, h.id, $3, h.revision, $5, $6 FROM item_history h
		WHERE h.vault_id=$1 AND h.id=$2 AND h.revision=$4 AND NOT h.deleted`,
		vaultID, tombstone.ID, tombstone.Revision, restoreRevision, tombstone.UpdatedAt, tombstone.UpdatedBy)
	return commandTag.RowsAffected() == 1, err
}

// RestoreItem writes item, a new live revision sealed by the caller's app, over the tombstone baseRevision of an item
// in the vault's trash. Like PutItem it locks the vault, returns ErrNotFound unless item.UpdatedBy is a member,
// ErrReadOnly for a reader, and ErrStaleKeyGeneration or ErrKeyGenerationMissing unless the vault accepts
// keyGeneration. It returns ErrConflict with the current item when the item is no longer the tombstone baseRevision,
// and ErrNotInTrash when it is that tombstone but cannot be restored. Re-sending a stored revision is a no-op.
func (s *Store) RestoreItem(ctx context.Context, vaultID, baseRevision string, keyGeneration int64, item *Item) (*Item, error) {
	var current *Item
	err := s.runInTransaction(ctx, func(transaction pgx.Tx) error {
		vault, err := lockVaultRow(ctx, transaction, vaultID)
		if err != nil {
			return err
		}
		if err := requireVaultWriter(ctx, transaction, vaultID, item.UpdatedBy); err != nil {
			return err
		}
		if err := vault.checkItemKeyGeneration(keyGeneration); err != nil {
			return err
		}
		rows, err := transaction.Query(ctx, `
			SELECT id, revision, seq, deleted, overview, details, updated_at, updated_by
			FROM items WHERE vault_id = $1 AND id = $2`, vaultID, item.ID)
		if err != nil {
			return err
		}
		existingItems, err := pgx.CollectRows(rows, scanItem)
		if err != nil {
			return err
		}
		switch {
		case len(existingItems) == 0:
			return ErrNotInTrash
		case existingItems[0].Revision == item.Revision && !existingItems[0].Deleted:
			*item = existingItems[0]
			return nil
		case existingItems[0].Revision != baseRevision || !existingItems[0].Deleted:
			current = &existingItems[0]
			return ErrConflict
		}
		var isInTrash bool
		err = transaction.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM item_trash WHERE vault_id=$1 AND id=$2 AND revision=$3
			AND deleted_at>now()-make_interval(days=>$4::int))`, vaultID, item.ID, baseRevision, apitypes.TrashRetentionDays).Scan(&isInTrash)
		if err != nil {
			return err
		}
		if !isInTrash {
			return ErrNotInTrash
		}
		item.Deleted = false
		return writeItemRevision(ctx, transaction, vaultID, item, false)
	})
	return current, err
}

// PruneTrash forgets items deleted more than TrashRetentionDays ago and deletes their attachments. Their last versions
// are then ordinary history, which PruneHistory removes by the history retention. It also deletes the attachments of
// any other deleted item no longer in the trash, such as one whose trash row went with a key rotation.
func (s *Store) PruneTrash(ctx context.Context) (int64, error) {
	commandTag, err := s.pool.Exec(ctx, `DELETE FROM item_trash WHERE deleted_at<=now()-make_interval(days=>$1::int)`, apitypes.TrashRetentionDays)
	if err != nil {
		return 0, err
	}
	_, err = s.pool.Exec(ctx, `
		DELETE FROM attachments a USING items i WHERE i.vault_id=a.vault_id AND i.id=a.item_id AND i.deleted
		AND NOT EXISTS(SELECT 1 FROM item_trash t WHERE t.vault_id=i.vault_id AND t.id=i.id AND t.revision=i.revision
			AND t.deleted_at>now()-make_interval(days=>$1::int))`, apitypes.TrashRetentionDays)
	return commandTag.RowsAffected(), err
}

// trashRetentionDaysSQL is apitypes.TrashRetentionDays in the collection's static SQL.
const trashRetentionDaysSQL = "30"

// trashCollectionPageSQL lists a vault's recently deleted items, each with the version it is restored from, ordered by
// item ID. A trash row counts only while its tombstone is still the item's current revision. Sizing as for history.
const trashCollectionPageSQL = `
 WITH parameters AS(SELECT $1::text,$2::text,$4::text), candidates AS(
  SELECT t.id,t.revision AS tombstone,t.deleted_at,t.deleted_by,h.revision,h.overview,h.details,h.updated_at,h.updated_by,
   sum(2*(octet_length(h.overview)::bigint+octet_length(h.details))+1280) OVER(ORDER BY t.id) AS bytes,
   row_number() OVER(ORDER BY t.id) AS n
  FROM item_trash t
  JOIN items i ON i.vault_id=t.vault_id AND i.id=t.id AND i.revision=t.revision AND i.deleted
  JOIN item_history h ON h.vault_id=t.vault_id AND h.id=t.id AND h.revision=t.restore_revision
  WHERE t.vault_id=$3::uuid AND t.deleted_at>$7::timestamptz-make_interval(days=>` + trashRetentionDaysSQL + `)
   AND ($5='' OR t.id>NULLIF($5,'')::uuid)
  ORDER BY t.id LIMIT 101
 )
 SELECT id::text,CASE WHEN bytes<=$6 AND n<=100 THEN
  jsonb_build_object('key',id::text,'field','','parent','','value',
   jsonb_build_object('id',id,'revision',tombstone,'deletedAt',deleted_at,'deletedBy',deleted_by,'item',
    jsonb_build_object('id',id,'revision',revision,'seq',0,'deleted',false,'overview',encode(overview,'base64'),'details',encode(details,'base64'),'updatedAt',updated_at,'updatedBy',updated_by)))::text
 END FROM candidates ORDER BY id`
