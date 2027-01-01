package hisarkit

// ListAllTrashedItem returns the vault's recently deleted items as []app.TrashedItem JSON ({"item", "deletedAt",
// "expiresAt"}: the item as it was before the delete, without secrets, and RFC 3339 times), the most recently deleted
// first. Every member sees them; only a member who can add items to the vault restores them.
func (hisar *Hisar) ListAllTrashedItem(vaultID string) (string, error) {
	return encodeJSON(hisar.service.ListTrash(vaultID))
}

// RestoreItem brings a recently deleted item back into its vault with its ID and returns it as app.ItemDetail JSON.
func (hisar *Hisar) RestoreItem(vaultID, itemID string) (string, error) {
	return encodeJSON(hisar.service.RestoreItem(vaultID, itemID))
}
