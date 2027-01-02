package item

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxAttachmentNameLength is the longest file name an attachment keeps, in bytes.
const MaxAttachmentNameLength = 255

// Attachment is a file kept with an item (docs/docs/security/items.md#attachments). Its content is on the server, in chunks sealed with Key (K_file); the
// item's sealed details hold Key, so whoever can read the item can read the file, and nobody else.
type Attachment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Key       []byte    `json:"key"`
	CreatedAt time.Time `json:"createdAt"`
}

// ErrAttachmentName is a file name an attachment cannot have.
var ErrAttachmentName = errors.New("enter a file name of at most 255 bytes, without control characters")

// NormalizeAttachmentName keeps the last element of a path, trimmed, so a name never names a directory; it refuses an
// empty name, a name of only dots, and one with control characters or longer than MaxAttachmentNameLength.
func NormalizeAttachmentName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if index := strings.LastIndexAny(name, `/\`); index >= 0 {
		name = strings.TrimSpace(name[index+1:])
	}
	if name == "" || strings.Trim(name, ".") == "" || len(name) > MaxAttachmentNameLength || !utf8.ValidString(name) ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrAttachmentName
	}
	return name, nil
}

// FindAttachment returns the item's attachment with this ID, else the one with this name ignoring case; nil when there
// is none, or when more than one has the name.
func (vaultItem *Item) FindAttachment(idOrName string) *Attachment {
	for index := range vaultItem.Details.Attachments {
		if vaultItem.Details.Attachments[index].ID == idOrName {
			return &vaultItem.Details.Attachments[index]
		}
	}
	var found *Attachment
	for index := range vaultItem.Details.Attachments {
		if strings.EqualFold(vaultItem.Details.Attachments[index].Name, idOrName) {
			if found != nil {
				return nil
			}
			found = &vaultItem.Details.Attachments[index]
		}
	}
	return found
}
