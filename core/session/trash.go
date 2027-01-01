package session

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
)

var (
	// ErrTrashUnsupported is a server too old to keep deleted items for restoring.
	ErrTrashUnsupported = errors.New("update the Hisar server to restore deleted items")
	// ErrNotInTrash is an item that can no longer be restored: deleted too long ago, restored already, or its last
	// version gone with a key rotation.
	ErrNotInTrash = errors.New("this item is no longer in Recently deleted")
)

// TrashedItem is a recently deleted item. Item is the version the delete replaced, with its own revision; Revision is
// the tombstone's, the base a restore writes over.
type TrashedItem struct {
	Item      item.Item
	Revision  string
	DeletedAt time.Time
	DeletedBy string
}

// ExpiresAt is when the item can no longer be restored.
func (trashed *TrashedItem) ExpiresAt() time.Time {
	return trashed.DeletedAt.AddDate(0, 0, apitypes.TrashRetentionDays)
}

// ListTrash returns the vault's recently deleted items, the most recently deleted first. A version that does not open
// with the vault's key is left out: nothing could restore it.
func (s *Session) ListTrash(ctx context.Context, vault *Vault) ([]TrashedItem, error) {
	protoItems, err := s.Client.ListTrash(ctx, vault.ID)
	if err != nil {
		return nil, convertTrashError(err)
	}
	trashedItems := make([]TrashedItem, 0, len(protoItems))
	for index := range protoItems {
		protoItem := &protoItems[index]
		if protoItem.Item.ID != protoItem.ID || protoItem.Item.Deleted {
			continue
		}
		vaultItem, err := decryptItem(vault, &protoItem.Item)
		if err != nil {
			continue
		}
		trashedItems = append(trashedItems, TrashedItem{Item: *vaultItem, Revision: protoItem.Revision, DeletedAt: protoItem.DeletedAt, DeletedBy: protoItem.DeletedBy})
	}
	slices.SortStableFunc(trashedItems, func(first, second TrashedItem) int {
		return cmp.Or(second.DeletedAt.Compare(first.DeletedAt), cmp.Compare(first.Item.ID, second.Item.ID))
	})
	return trashedItems, nil
}

// RestoreItem brings trashed back into vault with its ID, sealed again as a new revision, and returns it. When the
// item changed since it was listed (restored or written on another device) it returns ErrConflict with the item as it
// now is, nil when that is a tombstone.
func (s *Session) RestoreItem(ctx context.Context, vault *Vault, trashed *TrashedItem) (restored *item.Item, current *item.Item, err error) {
	restoredItem := trashed.Item
	var request *apitypes.RestoreItemRequest
	var serverItem *apitypes.Item
	send := func() error {
		sealed, err := s.sealItem(vault, &restoredItem, false)
		if err != nil {
			return err
		}
		request = &apitypes.RestoreItemRequest{
			BaseRevision: trashed.Revision, Revision: sealed.Revision, Overview: sealed.Overview, Details: sealed.Details, KeyGeneration: sealed.KeyGeneration,
		}
		_, serverItem, err = s.Client.RestoreItem(ctx, vault.ID, restoredItem.ID, request)
		return err
	}
	err = s.sendSealed(ctx, send, vault)
	if apiclient.IsStatus(err, http.StatusConflict) && !apiclient.IsKeyChanged(err) {
		if serverItem == nil || serverItem.Deleted {
			return nil, nil, ErrConflict
		}
		current, decryptErr := decryptItem(vault, serverItem)
		if decryptErr != nil {
			return nil, nil, decryptErr
		}
		return nil, current, ErrConflict
	}
	if err != nil {
		return nil, nil, convertTrashError(err)
	}
	restoredItem.Revision = request.Revision
	return &restoredItem, nil, nil
}

// convertTrashError tells a server without the trash, which has no such route, from the API's own refusals.
func convertTrashError(err error) error {
	var apiError *apiclient.APIError
	switch {
	case !errors.As(err, &apiError) || apiError.Status != http.StatusNotFound:
		return err
	case apiError.Message == apitypes.NotInTrashMessage:
		return ErrNotInTrash
	case apiError.Message == "not found":
		return ErrNotFound
	default:
		return ErrTrashUnsupported
	}
}
