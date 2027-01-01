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

// The phone's file picker hands over the bytes: PrepareFileImport detects the format, a KeePass database waits for its
// password and the key file SetImportKeyFile gives it, and a CSV previews at once under its picked name.
func TestPrepareFileImportDetectsFormatsAndTakesAKeyFile(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	database := []byte(readImporterFixture(t, "keepass-keyfile.kdbx"))
	keyFile := []byte(readImporterFixture(t, "keepass-keyfile.keyx"))

	if _, err := SetImportKeyFile(service, "Passwords.keyx", keyFile); !errors.Is(err, ErrNoPendingImport) {
		t.Errorf("a key file without a database: %v", err)
	}
	waiting, err := PrepareFileImport(service, test.personalID, "Passwords.kdbx", database)
	if err != nil {
		t.Fatal(err)
	}
	if !waiting.IsPassphraseRequired || !waiting.IsKeyFileAccepted || waiting.Format != importer.FormatKeePass || waiting.FileName != "Passwords.kdbx" || waiting.FilePath != "" {
		t.Fatalf("waiting = %+v", waiting)
	}
	if _, err := SetImportKeyFile(service, "empty.keyx", nil); err == nil {
		t.Error("an empty key file was taken")
	}
	withKeyFile, err := SetImportKeyFile(service, "Passwords.keyx", keyFile)
	if err != nil || withKeyFile.KeyFileName != "Passwords.keyx" || !withKeyFile.IsPassphraseRequired {
		t.Fatalf("key file = %+v %v", withKeyFile, err)
	}
	if removed, err := service.RemoveImportKeyFile(); err != nil || removed.KeyFileName != "" {
		t.Fatalf("removed = %+v %v", removed, err)
	}
	if _, err := service.OpenImportFile("correct horse battery staple"); !errors.Is(err, importer.ErrWrongPassword) {
		t.Fatalf("without the key file: %v", err)
	}
	if _, err := SetImportKeyFile(service, "Passwords.keyx", keyFile); err != nil {
		t.Fatal(err)
	}
	preview, err := service.OpenImportFile("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if preview.IsPassphraseRequired || preview.ItemCount != 4 || preview.FileName != "Passwords.kdbx" {
		t.Errorf("preview = %+v", preview)
	}

	csv, err := PrepareFileImport(service, test.personalID, "passwords.csv", []byte("name,url,username,password\nExample,https://example.com,alice,hunter22\n"))
	if err != nil {
		t.Fatal(err)
	}
	if csv.IsPassphraseRequired || csv.ItemCount != 1 || csv.FileName != "passwords.csv" {
		t.Errorf("csv = %+v", csv)
	}
	if _, err := SetImportKeyFile(service, "Passwords.keyx", keyFile); !errors.Is(err, ErrNoPendingImport) {
		t.Errorf("a key file for a CSV: %v", err)
	}
	if _, err := PrepareFileImport(service, test.personalID, "notes.txt", []byte("hello")); err == nil {
		t.Error("an unknown file was read")
	}
}
