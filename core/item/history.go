package item

import (
	"bytes"
	"reflect"
	"slices"
)

// ListChangedFields names what changed from older to newer, as the apps label it: Type, Title, Username, Password,
// Website, Android app, One-time code, Notes, Tags, Icon, Public key, Private key, Passkeys, Attachments, and each custom field
// (which holds a card's, identity's and the other types' named values) by its name. Nothing changed is an empty list.
func ListChangedFields(older, newer *Item) []string {
	changed := []string{}
	add := func(name string, isChanged bool) {
		if isChanged && !slices.Contains(changed, name) {
			changed = append(changed, name)
		}
	}
	add("Type", older.Category() != newer.Category())
	add("Title", older.Overview.Title != newer.Overview.Title)
	add("Username", older.Overview.Username != newer.Overview.Username)
	add("Password", older.Details.Password != newer.Details.Password)
	add("Website", !slices.Equal(older.Websites(), newer.Websites()))
	add("Android app", !slices.Equal(older.AndroidApps(), newer.AndroidApps()))
	add("One-time code", older.Details.OneTimePassword != newer.Details.OneTimePassword)
	for _, name := range listFieldNames(older, newer) {
		add(name, !slices.Equal(listFieldValues(older, name), listFieldValues(newer, name)))
	}
	add("Notes", older.Details.Notes != newer.Details.Notes)
	add("Tags", !slices.Equal(older.Overview.Tags, newer.Overview.Tags))
	add("Icon", !reflect.DeepEqual(older.Overview.Icon, newer.Overview.Icon))
	add("Public key", older.Overview.PublicKey != newer.Overview.PublicKey)
	add("Private key", older.Details.PrivateKey != newer.Details.PrivateKey)
	add("Passkeys", !slices.EqualFunc(older.Details.Passkeys, newer.Details.Passkeys, func(first, second Passkey) bool {
		return bytes.Equal(first.CredentialID, second.CredentialID) && first.RelyingPartyID == second.RelyingPartyID && first.UserName == second.UserName
	}))
	add("Attachments", !slices.EqualFunc(older.Details.Attachments, newer.Details.Attachments, func(first, second Attachment) bool {
		return first.ID == second.ID && first.Name == second.Name
	}))
	return changed
}

// listFieldNames lists the custom field names of both items, newer's order first.
func listFieldNames(older, newer *Item) []string {
	var names []string
	for _, vaultItem := range []*Item{newer, older} {
		for _, field := range vaultItem.Details.Fields {
			if !slices.Contains(names, field.Name) {
				names = append(names, field.Name)
			}
		}
	}
	return names
}

// listFieldValues lists the values, and whether each is a secret, of the item's fields named name.
func listFieldValues(vaultItem *Item, name string) []Field {
	var fields []Field
	for _, field := range vaultItem.Details.Fields {
		if field.Name == name {
			fields = append(fields, field)
		}
	}
	return fields
}
