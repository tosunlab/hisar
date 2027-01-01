package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tryhisar/hisar/core/importer"
)

func readImporterFixture(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "importer", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// A KeePass database waits for its password and key file; a wrong pair keeps it waiting, and the database is never
// offered for deletion.
func TestImportOpensAKeePassDatabaseWithItsPasswordAndKeyFile(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	databasePath := writeImportFile(t, "Passwords.kdbx", readImporterFixture(t, "keepass-keyfile.kdbx"))
	keyFilePath := writeImportFile(t, "Passwords.keyx", readImporterFixture(t, "keepass-keyfile.keyx"))
	setImportPath(service, databasePath)

	waiting, err := service.ChooseImportFile(test.personalID, "")
	if err != nil {
		t.Fatal(err)
	}
	if !waiting.IsPassphraseRequired || !waiting.IsKeyFileAccepted || waiting.Format != importer.FormatKeePass || waiting.ItemCount != 0 || waiting.KeyFileName != "" {
		t.Fatalf("waiting = %+v", waiting)
	}
	if _, err := service.StartImport(test.personalID, true); !errors.Is(err, importer.ErrPasswordRequired) {
		t.Errorf("start before the password: %v", err)
	}
	if _, err := service.OpenImportFile("correct horse battery staple"); !errors.Is(err, importer.ErrWrongPassword) {
		t.Fatalf("without the key file: %v", err)
	}
	setImportPath(service, "")
	if cancelled, err := service.ChooseImportKeyFile(); err != nil || cancelled.KeyFileName != "" || !cancelled.IsPassphraseRequired {
		t.Fatalf("cancelled key file = %+v %v", cancelled, err)
	}
	setImportPath(service, keyFilePath)
	withKeyFile, err := service.ChooseImportKeyFile()
	if err != nil || withKeyFile.KeyFileName != "Passwords.keyx" {
		t.Fatalf("key file = %+v %v", withKeyFile, err)
	}
	preview, err := service.OpenImportFile("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if preview.IsPassphraseRequired || preview.ItemCount != 4 || preview.SecureNoteCount != 1 || !preview.IsSourceKept || preview.FormatName != "KeePass or KeePassXC database (.kdbx)" || len(preview.Skipped) != 3 {
		t.Errorf("preview = %+v", preview)
	}
	if _, err := service.ChooseImportKeyFile(); !errors.Is(err, ErrNoPendingImport) {
		t.Errorf("key file after opening: %v", err)
	}
	if _, err := service.StartImport(preview.VaultID, true); err != nil {
		t.Fatal(err)
	}
	finished, _ := runImportToEnd(t, service)
	if finished.SavedCount != 4 || !finished.IsSourceKept {
		t.Errorf("finished = %+v", finished)
	}
	if err := service.DeleteImportFile(); err == nil {
		t.Error("the KeePass database was offered for deletion")
	}
	if _, err := os.Stat(databasePath); err != nil {
		t.Errorf("the database is gone: %v", err)
	}
}

// Bitwarden's password-protected export is detected, waits for its password and is then previewed like a plain one,
// even when the user chose plain Bitwarden JSON.
func TestImportOpensAPasswordProtectedBitwardenExport(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	setImportPath(service, writeImportFile(t, "bitwarden_encrypted_export.json", readImporterFixture(t, "bitwarden-encrypted.json")))
	for _, format := range []string{"", importer.FormatBitwardenJSON} {
		waiting, err := service.ChooseImportFile(test.personalID, format)
		if err != nil {
			t.Fatal(err)
		}
		if !waiting.IsPassphraseRequired || waiting.IsKeyFileAccepted || waiting.Format != importer.FormatBitwardenEncryptedJSON {
			t.Fatalf("%q: waiting = %+v", format, waiting)
		}
		if _, err := service.ChooseImportKeyFile(); !errors.Is(err, ErrNoPendingImport) {
			t.Errorf("%q: a key file for Bitwarden: %v", format, err)
		}
	}
	if _, err := service.OpenImportFile("wrong"); !errors.Is(err, importer.ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	preview, err := service.OpenImportFile("export file password")
	if err != nil {
		t.Fatal(err)
	}
	if preview.ItemCount != 2 || preview.LoginCount != 1 || preview.SecureNoteCount != 1 || preview.FormatName != "Bitwarden JSON (password protected)" {
		t.Errorf("preview = %+v", preview)
	}
	service.CancelImport()
	if _, err := service.OpenImportFile("export file password"); !errors.Is(err, ErrNoPendingImport) {
		t.Errorf("after cancelling: %v", err)
	}
}
