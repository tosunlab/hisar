package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/tryhisar/hisar/core/importer"
)

// maxKeyFileSize bounds a KeePass key file; real ones are a few hundred bytes, but any file can serve as one.
const maxKeyFileSize = 10 << 20

// stageProtectedImport keeps a password-protected file of another password manager until OpenImportFile gets its
// password. Such a file is never offered for deletion: a KeePass database is the user's own, and an encrypted export
// may be their backup. The caller keeps and clears content.
func (s *Service) stageProtectedImport(source pendingImport, format string, content []byte) (ImportPreview, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ImportPreview{}, err
	}
	s.dropPendingImport()
	s.pendingImport = &pendingImport{filePath: source.filePath, sourceName: source.sourceName, format: format, content: bytes.Clone(content), isSourceKept: true}
	return s.buildPasswordPreview(), nil
}

// buildPasswordPreview is the preview of a file still waiting for its password. It needs the mutex.
func (s *Service) buildPasswordPreview() ImportPreview {
	pending := s.pendingImport
	return ImportPreview{
		FileName: pending.getName(), FilePath: pending.filePath, Format: pending.format, FormatName: getImportFormatName(pending.format),
		IsPassphraseRequired: true, IsKeyFileAccepted: importer.AcceptsKeyFile(pending.format), KeyFileName: pending.keyFileName,
		IsSourceKept: true,
	}
}

// resolveProtectedFormat names the format of a file Parse found protected by a password, when the user let Hisar
// detect it or chose plain Bitwarden JSON for a password-protected export.
func resolveProtectedFormat(fileName string, content []byte, format string) string {
	if importer.IsPasswordProtected(format) {
		return format
	}
	if detected, err := importer.DetectFormat(fileName, content); err == nil && importer.IsPasswordProtected(detected) {
		return detected
	}
	return format
}

// ChooseImportKeyFile asks for the key file of the KeePass database waiting for its password and returns the preview
// that names it; OpenImportFile then opens the database with the password, the key file or both. Cancelling the
// dialog keeps the key file chosen before.
func (s *Service) ChooseImportKeyFile() (ImportPreview, error) {
	s.mutex.Lock()
	pending := s.pendingImport
	if err := s.requireUnlocked(); err != nil {
		s.mutex.Unlock()
		return ImportPreview{}, err
	}
	if pending == nil || pending.content == nil || !importer.AcceptsKeyFile(pending.format) {
		s.mutex.Unlock()
		return ImportPreview{}, ErrNoPendingImport
	}
	s.mutex.Unlock()
	if s.config.FileOpener == nil {
		return ImportPreview{}, errors.New("opening files is not available")
	}
	path, err := s.config.FileOpener.ChooseOpenPath()
	if err != nil {
		return ImportPreview{}, err
	}
	var keyFile []byte
	if path != "" {
		if keyFile, err = readKeyFile(path); err != nil {
			return ImportPreview{}, err
		}
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		clear(keyFile)
		return ImportPreview{}, err
	}
	if s.pendingImport != pending || pending.content == nil {
		clear(keyFile)
		return ImportPreview{}, ErrNoPendingImport
	}
	if path != "" {
		clear(pending.keyFile)
		pending.keyFile, pending.keyFileName = keyFile, filepath.Base(path)
	}
	return s.buildPasswordPreview(), nil
}

// SetImportKeyFile gives the KeePass database waiting for its password the key file the phone's file picker read, named
// fileName; OpenImportFile then opens the database with the password, the key file or both. Not a method, so the
// desktop UI, which reads key files through ChooseImportKeyFile's dialog, cannot call it. The caller keeps and clears
// content.
func SetImportKeyFile(s *Service, fileName string, content []byte) (ImportPreview, error) {
	if len(content) > maxKeyFileSize {
		return ImportPreview{}, fmt.Errorf("could not read %s as a key file; a key file is at most 10 MB", filepath.Base(fileName))
	}
	if len(content) == 0 {
		return ImportPreview{}, fmt.Errorf("could not read %s as a key file; the file is empty", filepath.Base(fileName))
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ImportPreview{}, err
	}
	pending := s.pendingImport
	if pending == nil || pending.content == nil || !importer.AcceptsKeyFile(pending.format) {
		return ImportPreview{}, ErrNoPendingImport
	}
	clear(pending.keyFile)
	pending.keyFile, pending.keyFileName = bytes.Clone(content), filepath.Base(fileName)
	return s.buildPasswordPreview(), nil
}

// RemoveImportKeyFile forgets the key file ChooseImportKeyFile read, for a database opened with its password alone.
func (s *Service) RemoveImportKeyFile() (ImportPreview, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ImportPreview{}, err
	}
	pending := s.pendingImport
	if pending == nil || pending.content == nil || !importer.AcceptsKeyFile(pending.format) {
		return ImportPreview{}, ErrNoPendingImport
	}
	clear(pending.keyFile)
	pending.keyFile, pending.keyFileName = nil, ""
	return s.buildPasswordPreview(), nil
}

func readKeyFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("could not open %s", filepath.Base(path))
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxKeyFileSize+1))
	if err != nil || len(content) > maxKeyFileSize {
		clear(content)
		return nil, fmt.Errorf("could not read %s as a key file; a key file is at most 10 MB", filepath.Base(path))
	}
	return content, nil
}

// openProtectedImportFile opens the waiting file with password and the chosen key file. The key derivation can take
// seconds, so it runs without holding the service; a wrong password keeps the file waiting.
func (s *Service) openProtectedImportFile(password string) (ImportPreview, error) {
	s.mutex.Lock()
	pending := s.pendingImport
	if err := s.requireUnlocked(); err != nil {
		s.mutex.Unlock()
		return ImportPreview{}, err
	}
	if pending == nil || pending.content == nil {
		s.mutex.Unlock()
		return ImportPreview{}, ErrNoPendingImport
	}
	content, keyFile, fileName, format := bytes.Clone(pending.content), bytes.Clone(pending.keyFile), pending.getName(), pending.format
	s.mutex.Unlock()
	defer clear(content)
	defer clear(keyFile)

	passwordBytes := []byte(password)
	defer clear(passwordBytes)
	result, err := importer.ParseWithSecrets(fileName, content, format, importer.Secrets{Password: passwordBytes, KeyFile: keyFile})

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ImportPreview{}, err
	}
	if s.pendingImport != pending {
		return ImportPreview{}, ErrNoPendingImport
	}
	if err != nil {
		return ImportPreview{}, err
	}
	clear(pending.content)
	clear(pending.keyFile)
	pending.content, pending.keyFile = nil, nil
	pending.format, pending.items, pending.skipped = result.Format, result.Items, result.Skipped
	return s.prepareImportGroups(result.SourceGroups(), nil)
}
