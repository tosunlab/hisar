package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
)

var (
	// ErrRestoreNotAllowed: a reader of the vault can view an item's history but not restore a version.
	ErrRestoreNotAllowed = errors.New("only owners and editors of this vault can restore a version")
	// ErrItemVersionUnavailable: the version is sealed with a vault key this member does not hold.
	ErrItemVersionUnavailable = errors.New("this version was saved with a vault key you don't have, so Hisar can't open it")
	ErrItemVersionDeleted     = errors.New("this version is the item's deletion and has nothing to show or restore")
	ErrItemVersionCurrent     = errors.New("this version is already the current one")
)

// FindItemVersion returns the version with revision when it has values to show: ErrNotFound when the server no
// longer keeps it, ErrItemVersionDeleted or ErrItemVersionUnavailable when it has none.
func FindItemVersion(versions []ItemVersion, revision string) (*ItemVersion, error) {
	index := slices.IndexFunc(versions, func(version ItemVersion) bool { return version.Revision == revision })
	switch {
	case index < 0:
		return nil, fmt.Errorf("version %w; the server may no longer keep it", ErrNotFound)
	case versions[index].IsDeleted:
		return nil, ErrItemVersionDeleted
	case versions[index].IsUnavailable || versions[index].Item == nil:
		return nil, ErrItemVersionUnavailable
	}
	return &versions[index], nil
}

// RestoreItemVersion saves the values of current's version revision as its new current version: an ordinary edit
// based on current, which syncs and joins the history like any other, so the version it replaces stays in the
// history. The item keeps current's passkeys and attachments: a site knows only the passkeys registered with it, so
// restoring older ones could take one away, and a removed attachment's file is no longer on the server. A reader of the vault gets ErrRestoreNotAllowed; ErrConflict means someone changed the item
// since current was read.
func (s *Session) RestoreItemVersion(ctx context.Context, vault *Vault, current *item.Item, revision string) (*item.Item, error) {
	if !apitypes.CanWriteItems(vault.Role) {
		return nil, ErrRestoreNotAllowed
	}
	if current.Revision == revision {
		return nil, ErrItemVersionCurrent
	}
	versions, err := s.GetItemHistory(ctx, vault, current.ID)
	if err != nil {
		return nil, err
	}
	defer ClearItemVersions(versions)
	version, err := FindItemVersion(versions, revision)
	if err != nil {
		return nil, err
	}
	restored := &item.Item{ID: current.ID, Revision: current.Revision, Overview: version.Item.Overview, Details: version.Item.Details}
	restored.Overview.URLs = slices.Clone(version.Item.Overview.URLs)
	restored.Overview.Tags = slices.Clone(version.Item.Overview.Tags)
	restored.Details.Fields = slices.Clone(version.Item.Details.Fields)
	restored.Details.Passkeys = slices.Clone(current.Details.Passkeys)
	restored.Details.Attachments = slices.Clone(current.Details.Attachments)
	item.UpdatePasskeyOverview(restored)
	if _, err := s.SaveItem(ctx, vault, restored, current); err != nil {
		return nil, err
	}
	return restored, nil
}

// NameVersionAuthors names the account behind each version by account ID: "You", or another member's name, else their
// email. A member this account no longer shares a vault with is left out, and so is everyone when the members can't be
// listed: the history stays readable without its authors.
func (s *Session) NameVersionAuthors(ctx context.Context, versions []ItemVersion) map[string]string {
	authors := map[string]string{s.AccountID: "You"}
	if !slices.ContainsFunc(versions, func(version ItemVersion) bool { return authors[version.UpdatedBy] == "" }) {
		return authors
	}
	members, err := s.Client.ListMembers(ctx)
	if err != nil {
		return authors
	}
	for _, member := range members {
		if _, isNamed := authors[member.AccountID]; !isNamed {
			authors[member.AccountID] = cmp.Or(member.Name, member.Email)
		}
	}
	return authors
}

// ClearItemVersions drops the secrets that opened versions hold.
func ClearItemVersions(versions []ItemVersion) {
	for index := range versions {
		if vaultItem := versions[index].Item; vaultItem != nil {
			vaultItem.Details = item.Details{}
		}
	}
}

// ItemVersion is one revision of an item the server keeps in its history, for as long as the server keeps item history.
// Item is nil for a deletion and for a version this device cannot open.
type ItemVersion struct {
	Revision  string
	UpdatedAt time.Time
	// UpdatedBy is the account ID of the member who wrote the version.
	UpdatedBy string
	IsDeleted bool
	// IsUnavailable: the version is sealed with a vault key this member does not hold, such as one from before a key
	// rotation this member was added after, or it did not open.
	IsUnavailable bool
	Item          *item.Item
	// ChangedFields names the fields that differ from the next older version that opened (item.ListChangedFields);
	// empty for the oldest one, a deletion and an unavailable version.
	ChangedFields []string
}

// GetItemHistory fetches and opens the versions of an item the server keeps, newest first. The server seals each
// version with the vault key that was current when it was written, and a rotation replaces the vault's history with
// one version per item under the new key, so every version opens with the current key. When one does not, another
// device may have rotated the key since vault was listed: vault is reloaded and the history fetched once more. A
// version that still does not open is reported as unavailable, never as an error, so the others stay readable.
// Opened versions hold secrets; the caller clears them when done.
func (s *Session) GetItemHistory(ctx context.Context, vault *Vault, itemID string) ([]ItemVersion, error) {
	versions, isComplete, err := s.openItemHistory(ctx, vault, itemID)
	if err != nil || isComplete {
		return versions, err
	}
	if err := s.reloadVaults(ctx, vault); err != nil {
		return versions, nil
	}
	versions, _, err = s.openItemHistory(ctx, vault, itemID)
	return versions, err
}

// openItemHistory reports whether every version opened.
func (s *Session) openItemHistory(ctx context.Context, vault *Vault, itemID string) ([]ItemVersion, bool, error) {
	protoItems, err := s.Client.GetItemHistory(ctx, vault.ID, itemID)
	if apiclient.IsStatus(err, http.StatusNotFound) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	versions := make([]ItemVersion, 0, len(protoItems))
	isComplete := true
	for index := range protoItems {
		protoItem := &protoItems[index]
		if protoItem.ID != itemID {
			continue
		}
		version := ItemVersion{Revision: protoItem.Revision, UpdatedAt: protoItem.UpdatedAt, UpdatedBy: protoItem.UpdatedBy, IsDeleted: protoItem.Deleted}
		if !protoItem.Deleted {
			if version.Item, err = decryptItem(vault, protoItem); err != nil {
				version.Item, version.IsUnavailable, isComplete = nil, true, false
			}
		}
		versions = append(versions, version)
	}
	sortItemVersions(versions)
	for index := range versions {
		versions[index].ChangedFields = []string{}
		if versions[index].Item == nil {
			continue
		}
		for _, older := range versions[index+1:] {
			if older.Item != nil {
				versions[index].ChangedFields = item.ListChangedFields(older.Item, versions[index].Item)
				break
			}
		}
	}
	return versions, isComplete, nil
}

// sortItemVersions puts the newest first. Revisions are UUIDv7, so they break a tie in time in the order they were made.
func sortItemVersions(versions []ItemVersion) {
	slices.SortStableFunc(versions, func(first, second ItemVersion) int {
		if compared := second.UpdatedAt.Compare(first.UpdatedAt); compared != 0 {
			return compared
		}
		return strings.Compare(second.Revision, first.Revision)
	})
}
