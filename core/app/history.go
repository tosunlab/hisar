package app

import (
	"context"
	"errors"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/session"
)

// ListItemVersions lists the versions of an item the server keeps, newest first, without their values: when each was
// saved, by whom, and which fields changed from the version before it. Every member of the vault can list them;
// CanRestore says whether this one may restore a version.
func (s *Service) ListItemVersions(vaultID, itemID string) (ItemVersionList, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ItemVersionList{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, versions, err := s.fetchItemHistory(ctx, vaultID, itemID)
	if err != nil {
		return ItemVersionList{}, err
	}
	defer session.ClearItemVersions(versions)
	currentRevision := ""
	if cached, err := s.findItem(vaultID, itemID); err == nil {
		currentRevision = cached.Revision
	}
	authors := s.unlockedSession.NameVersionAuthors(ctx, versions)
	list := ItemVersionList{Versions: make([]ItemVersion, 0, len(versions)), CanRestore: apitypes.CanWriteItems(vault.Role)}
	for _, version := range versions {
		summary := ItemVersion{
			Revision: version.Revision, UpdatedAt: version.UpdatedAt.UTC().Format(time.RFC3339), UpdatedBy: authors[version.UpdatedBy],
			IsCurrent: version.Revision == currentRevision, IsDeleted: version.IsDeleted, IsUnavailable: version.IsUnavailable, ChangedFields: version.ChangedFields,
		}
		if version.Item != nil {
			summary.Title = version.Item.Overview.Title
		}
		list.Versions = append(list.Versions, summary)
	}
	return list, nil
}

// GetItemVersion returns one version of an item with its values, as GetItem returns the current one.
func (s *Service) GetItemVersion(vaultID, itemID, revision string) (ItemDetail, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ItemDetail{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, versions, err := s.fetchItemHistory(ctx, vaultID, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	defer session.ClearItemVersions(versions)
	version, err := session.FindItemVersion(versions, revision)
	if err != nil {
		return ItemDetail{}, convertHistoryError(err)
	}
	detail := convertToItemDetail(version.Item, s.config.Now())
	detail.IsFavorite = s.favorites.IsFavorite(itemID)
	return detail, nil
}

// RestoreItemVersion saves a version's values as the item's new current version (session.RestoreItemVersion): an
// ordinary edit, so it syncs and the version it replaces stays in the history. Readers of the vault can't.
func (s *Service) RestoreItemVersion(vaultID, itemID, revision string) (ItemDetail, error) {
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
	if _, isLoaded := s.itemsByVaultID[vaultID]; !isLoaded {
		if _, err := s.readVaultItems(ctx, vault); err != nil {
			return ItemDetail{}, err
		}
	}
	current, err := s.findItem(vaultID, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	restored, err := s.unlockedSession.RestoreItemVersion(ctx, vault, current, revision)
	if err != nil {
		return ItemDetail{}, convertHistoryError(err)
	}
	s.replaceCachedItem(vaultID, *restored)
	return s.describeItem(restored), nil
}

// fetchItemHistory finds the vault and fetches the item's versions. It needs s.mutex.
func (s *Service) fetchItemHistory(ctx context.Context, vaultID, itemID string) (*session.Vault, []session.ItemVersion, error) {
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return nil, nil, err
	}
	versions, err := s.unlockedSession.GetItemHistory(ctx, vault, itemID)
	if err != nil {
		return nil, nil, convertHistoryError(err)
	}
	return vault, versions, nil
}

// convertHistoryError keeps the history's own sentences and reports a missing item or version as ErrNotFound too.
func convertHistoryError(err error) error {
	if errors.Is(err, session.ErrNotFound) {
		return historyNotFoundError{err: err}
	}
	return convertError(err)
}

// historyNotFoundError is session's sentence for a missing item or version that also is ErrNotFound.
type historyNotFoundError struct{ err error }

func (notFound historyNotFoundError) Error() string { return notFound.err.Error() }

func (notFound historyNotFoundError) Is(target error) bool { return target == ErrNotFound }

func (notFound historyNotFoundError) Unwrap() error { return notFound.err }
