package hisarkit

import "github.com/tryhisar/hisar/core/app"

// PrepareHisarExportImport reads a Hisar export (.hisar, or plain .json) the file picker opened and returns
// app.ImportPreview as JSON for vaultID. An encrypted export comes back with isPassphraseRequired; OpenImportFile then
// opens it. MapImportGroup, StartImport and ContinueImport work as for Credential Exchange.
func (hisar *Hisar) PrepareHisarExportImport(vaultID, fileName string, content []byte) (string, error) {
	preview, err := app.PrepareHisarExportImport(hisar.service, vaultID, fileName, content)
	clear(content)
	return encodeJSON(preview, err)
}

// OpenImportFile opens the encrypted Hisar export PrepareHisarExportImport read with its export passphrase and returns
// app.ImportPreview as JSON; after a wrong passphrase the export still waits for the right one.
func (hisar *Hisar) OpenImportFile(passphrase string) (string, error) {
	return encodeJSON(hisar.service.OpenImportFile(passphrase))
}

// PrepareFileImport reads a file the file picker opened, a Hisar export or another password manager's export detected
// from fileName and content, and returns app.ImportPreview as JSON for vaultID. A password-protected file (an encrypted
// Hisar export, a KeePass database, a password-protected Bitwarden export) comes back with isPassphraseRequired, and a
// KeePass database with isKeyFileAccepted; SetImportKeyFile adds its key file and OpenImportFile opens it.
func (hisar *Hisar) PrepareFileImport(vaultID, fileName string, content []byte) (string, error) {
	preview, err := app.PrepareFileImport(hisar.service, vaultID, fileName, content)
	clear(content)
	return encodeJSON(preview, err)
}

// SetImportKeyFile gives the KeePass database PrepareFileImport read the key file the file picker opened, and returns
// app.ImportPreview as JSON naming it.
func (hisar *Hisar) SetImportKeyFile(fileName string, content []byte) (string, error) {
	preview, err := app.SetImportKeyFile(hisar.service, fileName, content)
	clear(content)
	return encodeJSON(preview, err)
}

// RemoveImportKeyFile forgets the key file SetImportKeyFile gave, and returns app.ImportPreview as JSON.
func (hisar *Hisar) RemoveImportKeyFile() (string, error) {
	return encodeJSON(hisar.service.RemoveImportKeyFile())
}
