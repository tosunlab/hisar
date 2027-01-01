package app

import (
	"context"
	"errors"
	"time"

	"github.com/tryhisar/hisar/core/session"
)

// TrashedItem is a recently deleted item as Recently deleted lists it: the item as it was before the delete, without
// secrets, when it was deleted and when it can no longer be restored.
type TrashedItem struct {
	Item      ItemDetail `json:"item"`
	DeletedAt string     `json:"deletedAt"`
	ExpiresAt string     `json:"expiresAt"`
}

// ListTrash returns the vault's recently deleted items, the most recently deleted first. Every member sees them; only a
// member who can add items to the vault restores them.
func (s *Service) ListTrash(vaultID string) ([]TrashedItem, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	trashedItems, err := s.unlockedSession.ListTrash(ctx, vault)
	if err != nil {
		return nil, convertTrashError(err)
	}
	s.loadFavoritesOnce(ctx)
	listed := make([]TrashedItem, 0, len(trashedItems))
	for index := range trashedItems {
		trashedItem := &trashedItems[index]
		listed = append(listed, TrashedItem{
			Item:      s.summarizeItem(&trashedItem.Item),
			DeletedAt: trashedItem.DeletedAt.UTC().Format(time.RFC3339),
			ExpiresAt: trashedItem.ExpiresAt().UTC().Format(time.RFC3339),
		})
	}
	return listed, nil
}

// RestoreItem brings a recently deleted item back into its vault with its ID, so favorites and references by ID find
// it again, and returns it.
func (s *Service) RestoreItem(vaultID, itemID string) (ItemDetail, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ItemDetail{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return ItemDetail{}, err
	}
	trashedItems, err := s.unlockedSession.ListTrash(ctx, vault)
	if err != nil {
		return ItemDetail{}, convertTrashError(err)
	}
	for index := range trashedItems {
		if trashedItems[index].Item.ID != itemID {
			continue
		}
		restored, _, err := s.unlockedSession.RestoreItem(ctx, vault, &trashedItems[index])
		if err != nil {
			return ItemDetail{}, convertTrashError(err)
		}
		s.replaceCachedItem(vaultID, *restored)
		s.loadFavoritesOnce(ctx)
		return s.describeItem(restored), nil
	}
	return ItemDetail{}, convertTrashError(session.ErrNotInTrash)
}

func convertTrashError(err error) error {
	switch {
	case errors.Is(err, session.ErrNotInTrash):
		return session.ErrNotInTrash
	case errors.Is(err, session.ErrConflict):
		return errors.New("this item was restored or changed on another device; reload the vault")
	}
	return convertError(err)
}
