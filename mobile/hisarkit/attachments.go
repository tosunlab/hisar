package hisarkit

import (
	"encoding/json"

	"github.com/tryhisar/hisar/core/app"
)

// AttachmentProgressListener hears how an attachment upload or download goes: progressJSON is app.AttachmentProgress
// ({"vaultID", "itemID", "attachmentID", "name", "direction", "done", "total"}), at most about every 1 MiB and once at
// its end. It is called on the transfer's goroutine.
type AttachmentProgressListener interface {
	OnAttachmentProgress(progressJSON string)
}

// SetAttachmentProgressListener reports attachment transfers to listener; nil stops reporting.
func (hisar *Hisar) SetAttachmentProgressListener(listener AttachmentProgressListener) {
	if listener == nil {
		app.SetAttachmentProgress(hisar.service, nil)
		return
	}
	app.SetAttachmentProgress(hisar.service, func(progress app.AttachmentProgress) {
		encoded, err := json.Marshal(progress)
		if err == nil {
			listener.OnAttachmentProgress(string(encoded))
		}
	})
}

// AddAttachmentFromFile attaches the file at path to the item, named name ("" names it by the path's file name), and
// returns the item as app.ItemDetail JSON. The phone copies a file the user picked into a temporary file of its own,
// passes its original name, and deletes the copy afterwards.
func (hisar *Hisar) AddAttachmentFromFile(vaultID, itemID, path, name string) (string, error) {
	return encodeJSON(app.AddAttachmentFile(hisar.service, vaultID, itemID, path, name))
}

// SaveAttachmentToDirectory downloads and verifies the attachment into directory, a temporary directory of the phone's
// own, under its name, and returns the file's path for Quick Look or the share sheet; the phone deletes it afterwards.
func (hisar *Hisar) SaveAttachmentToDirectory(vaultID, itemID, attachmentID, directory string) (string, error) {
	return app.SaveAttachmentToDirectory(hisar.service, vaultID, itemID, attachmentID, directory)
}

// RemoveAttachment removes the attachment from the item and the server, and returns the item as app.ItemDetail JSON.
func (hisar *Hisar) RemoveAttachment(vaultID, itemID, attachmentID string) (string, error) {
	return encodeJSON(hisar.service.RemoveAttachment(vaultID, itemID, attachmentID))
}
