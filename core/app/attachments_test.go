package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tryhisar/hisar/core/crypt"
)

// fakeAttachmentFiles answers the native dialogs of AttachmentFileChooser.
type fakeAttachmentFiles struct {
	addPath, savePath string
	isConfirmed       bool
	confirmedNames    []string
	revealedPaths     []string
}

func (files *fakeAttachmentFiles) ChooseAttachmentToAdd() (string, error) { return files.addPath, nil }

func (files *fakeAttachmentFiles) ChooseAttachmentSavePath(string) (string, error) {
	return files.savePath, nil
}

func (files *fakeAttachmentFiles) ConfirmDroppedFiles(_ string, fileNames []string) (bool, error) {
	files.confirmedNames = fileNames
	return files.isConfirmed, nil
}

func (files *fakeAttachmentFiles) RevealFile(path string) error {
	files.revealedPaths = append(files.revealedPaths, path)
	return nil
}

func writeTestFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAttachmentsAddSaveAndRemove(t *testing.T) {
	files := &fakeAttachmentFiles{}
	var progressMutex sync.Mutex
	var allProgress []AttachmentProgress
	test := createUnlockedTestService(t, func(config *Config) {
		config.AttachmentFiles = files
		config.OnAttachmentProgress = func(progress AttachmentProgress) {
			progressMutex.Lock()
			allProgress = append(allProgress, progress)
			progressMutex.Unlock()
		}
	})
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "Server", Password: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("hisar"), 3*crypt.AttachmentChunkSize/5*2)
	files.addPath = writeTestFile(t, "deploy key.pem", content)
	detail, err := service.AddAttachment(test.personalID, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Attachments) != 1 || detail.Attachments[0].Name != "deploy key.pem" || detail.Attachments[0].Size != int64(len(content)) {
		t.Fatalf("attachments = %+v", detail.Attachments)
	}
	attachmentID := detail.Attachments[0].ID
	progressMutex.Lock()
	last := allProgress[len(allProgress)-1]
	progressMutex.Unlock()
	if last.Direction != "upload" || last.Done != last.Total || last.Total != int64(len(content)) || last.ItemID != saved.ID {
		t.Errorf("last upload progress = %+v", last)
	}

	// Editing the item keeps its attachments; a copy gets none.
	detail.Notes = "rotated"
	if edited, err := service.SaveItem(test.personalID, detail); err != nil || len(edited.Attachments) != 1 {
		t.Fatalf("edit: %+v, %v", edited.Attachments, err)
	}
	if copied, err := service.DuplicateItem(test.personalID, saved.ID); err != nil || len(copied.Attachments) != 0 {
		t.Errorf("copy: %+v, %v", copied.Attachments, err)
	}

	// Saving writes the verified file, and only a saved file can be revealed.
	files.savePath = filepath.Join(t.TempDir(), "saved.pem")
	path, err := service.SaveAttachment(test.personalID, saved.ID, attachmentID)
	if err != nil || path != files.savePath {
		t.Fatalf("save: %q, %v", path, err)
	}
	if written, err := os.ReadFile(path); err != nil || !bytes.Equal(written, content) {
		t.Fatalf("saved file: %d bytes, %v", len(written), err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("saved file mode = %v", info.Mode().Perm())
	}
	if err := service.RevealSavedAttachment(path); err != nil || len(files.revealedPaths) != 1 {
		t.Errorf("reveal: %v", err)
	}
	if err := service.RevealSavedAttachment("/etc"); err == nil {
		t.Error("revealed a path it did not save")
	}

	// The phones save into a directory of their own, under the attachment's name.
	directory := t.TempDir()
	phonePath, err := SaveAttachmentToDirectory(service, test.personalID, saved.ID, attachmentID, directory)
	if err != nil || phonePath != filepath.Join(directory, "deploy key.pem") {
		t.Fatalf("save to directory: %q, %v", phonePath, err)
	}
	if _, err := SaveAttachmentToDirectory(service, test.personalID, saved.ID, attachmentID, directory); err == nil {
		t.Error("saved over an existing file")
	}

	removed, err := service.RemoveAttachment(test.personalID, saved.ID, attachmentID)
	if err != nil || len(removed.Attachments) != 0 {
		t.Fatalf("remove: %+v, %v", removed.Attachments, err)
	}
	test.apiServer.mutex.Lock()
	remaining := len(test.apiServer.attachmentsByID)
	test.apiServer.mutex.Unlock()
	if remaining != 0 {
		t.Errorf("the server still has %d attachments", remaining)
	}
}

func TestAttachDroppedFilesAsksFirst(t *testing.T) {
	files := &fakeAttachmentFiles{}
	test := createUnlockedTestService(t, func(config *Config) { config.AttachmentFiles = files })
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "Passport"})
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{writeTestFile(t, "front.jpg", []byte("front")), writeTestFile(t, "back.jpg", []byte("back"))}

	declined, err := AttachDroppedFiles(service, test.personalID, saved.ID, paths)
	if err != nil || len(declined.Attachments) != 0 {
		t.Fatalf("declined: %+v, %v", declined.Attachments, err)
	}
	if len(files.confirmedNames) != 2 || files.confirmedNames[0] != "front.jpg" {
		t.Errorf("asked about %v", files.confirmedNames)
	}
	files.isConfirmed = true
	attached, err := AttachDroppedFiles(service, test.personalID, saved.ID, paths)
	if err != nil || len(attached.Attachments) != 2 {
		t.Fatalf("attached: %+v, %v", attached.Attachments, err)
	}
}

func TestAddAttachmentRefusesFoldersAndLargeFiles(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "Note"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddAttachmentFile(service, test.personalID, saved.ID, t.TempDir(), ""); !errors.Is(err, errNotAFile) {
		t.Errorf("folder: %v", err)
	}
	if _, err := service.addAttachment(test.personalID, saved.ID, "big.bin", 100<<20+1, bytes.NewReader(nil)); err == nil {
		t.Error("attached a file larger than 100 MiB")
	}
	if _, err := service.AddAttachment(test.personalID, saved.ID); !errors.Is(err, errAttachmentFilesUnavailable) {
		t.Errorf("no dialogs: %v", err)
	}
}
