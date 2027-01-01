package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/importer"
)

func copyImporterFixture(t *testing.T, name, fileName string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "..", "..", "core", "importer", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), fileName)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A KeePass database asks for its password, with --key-file for its key file, and is never offered for deletion.
func TestKeePassImportThroughApp(t *testing.T) {
	app := startVaultDataApp(t)
	setInteractiveTerminal(t, false)
	path := copyImporterFixture(t, "keepass-keyfile.kdbx", "Passwords.kdbx")
	keyFile := copyImporterFixture(t, "keepass-keyfile.keyx", "Passwords.keyx")

	if _, _, err := runCapturingOutput(t, false, "correct horse battery staple\n", "import", path, "-y"); !errors.Is(err, importer.ErrWrongPassword) {
		t.Errorf("without the key file: %v", err)
	}
	if _, _, err := runCapturingOutput(t, false, "", "import", path, "-y", "--key-file", keyFile); err == nil {
		t.Errorf("without the password: %v", err)
	}
	if len(app.findRequest(cliprotocol.TypeImportItem)) != 0 {
		t.Fatal("imported with a wrong password")
	}
	_, stderr, err := runCapturingOutput(t, false, "correct horse battery staple\n", "import", path, "-y", "--key-file", keyFile)
	if err != nil || !strings.Contains(stderr, "KeePass database password") {
		t.Fatalf("import: %v\n%s", err, stderr)
	}
	imports := app.findRequest(cliprotocol.TypeImportItem)
	count := 0
	for _, request := range imports {
		count += len(request.ImportedItems)
	}
	if count != 4 {
		t.Errorf("imported %d items: %+v", count, imports)
	}
	if _, err := os.Stat(path); err != nil {
		t.Error("the KeePass database was deleted")
	}
	csvPath := filepath.Join(t.TempDir(), "passwords.csv")
	os.WriteFile(csvPath, []byte("title,username,password\nA,b,c\n"), 0o600)
	if _, _, err := runCapturingOutput(t, false, "", "import", csvPath, "-y", "--key-file", keyFile); err == nil || !strings.Contains(err.Error(), "--key-file is for KeePass") {
		t.Errorf("a key file for a CSV file: %v", err)
	}
}
