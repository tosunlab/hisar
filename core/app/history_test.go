package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/session"
)

func TestCommandLineItemHistoryThroughTheApp(t *testing.T) {
	test := createCommandLineTest(t)
	service := test.testService.service
	vaultID := test.testService.personalID
	saved, err := service.SaveItem(vaultID, ItemDetail{Title: "GitHub", Password: "first-password"})
	if err != nil {
		t.Fatal(err)
	}
	firstRevision := saved.Revision
	saved.Password = "second-password"
	if _, err := service.SaveItem(vaultID, saved); err != nil {
		t.Fatal(err)
	}

	var hello cliprotocol.HelloResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeHello}, &hello)
	if !hello.HasFeature(cliprotocol.FeatureItemHistory) {
		t.Fatalf("hello does not announce item history: %v", hello.Features)
	}
	var list cliprotocol.ItemVersionListResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeListItemVersion, VaultID: vaultID, ItemID: saved.ID}, &list)
	if !list.CanRestore || len(list.Versions) != 2 || !list.Versions[0].IsCurrent || list.Versions[1].Revision != firstRevision {
		t.Fatalf("history = %+v", list)
	}
	var version cliprotocol.ItemResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeGetItemVersion, VaultID: vaultID, ItemID: saved.ID, Revision: firstRevision}, &version)
	if version.Item.Password != "first-password" {
		t.Errorf("version = %+v", version.Item)
	}
	if failure := test.send(t, cliprotocol.Request{Type: cliprotocol.TypeRestoreItemVersion, VaultID: vaultID, ItemID: saved.ID}, nil); !strings.HasPrefix(failure, cliprotocol.ErrorInvalidRequest) {
		t.Errorf("a restore without a version: %q", failure)
	}
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeRestoreItemVersion, VaultID: vaultID, ItemID: saved.ID, Revision: firstRevision}, nil)
	if current, err := service.GetItem(vaultID, saved.ID); err != nil || current.Password != "first-password" {
		t.Errorf("current = %+v, %v", current, err)
	}
}

func TestListItemVersionsNamesWhatChanged(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.familyID, ItemDetail{Title: "GitHub", Username: "ada", Password: "first-password", URLs: []string{"https://github.com"}})
	if err != nil {
		t.Fatal(err)
	}
	saved.Password = "second-password"
	saved.Fields = []ItemField{{Name: "Recovery code", Value: "abcd", Concealed: true}}
	edited, err := service.SaveItem(test.familyID, saved)
	if err != nil {
		t.Fatal(err)
	}

	list, err := service.ListItemVersions(test.familyID, edited.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !list.CanRestore || len(list.Versions) != 2 {
		t.Fatalf("history = %+v", list)
	}
	newest, oldest := list.Versions[0], list.Versions[1]
	if newest.Revision != edited.Revision || !newest.IsCurrent || newest.UpdatedBy != "You" || newest.Title != "GitHub" || newest.UpdatedAt == "" {
		t.Errorf("newest version = %+v", newest)
	}
	if !reflect.DeepEqual(newest.ChangedFields, []string{"Password", "Recovery code"}) {
		t.Errorf("changed fields = %v", newest.ChangedFields)
	}
	if oldest.Revision != saved.Revision || oldest.IsCurrent || len(oldest.ChangedFields) != 0 {
		t.Errorf("oldest version = %+v", oldest)
	}

	version, err := service.GetItemVersion(test.familyID, edited.ID, oldest.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if version.Password != "first-password" || version.Username != "ada" || len(version.Fields) != 0 || version.Revision != oldest.Revision {
		t.Errorf("version = %+v", version)
	}
	if _, err := service.GetItemVersion(test.familyID, edited.ID, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing version: %v", err)
	}
}

func TestRestoreItemVersionSavesItAsTheCurrentVersion(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.familyID, ItemDetail{Title: "GitHub", Password: "first-password", Notes: "first notes"})
	if err != nil {
		t.Fatal(err)
	}
	firstRevision := saved.Revision
	saved.Password, saved.Notes = "second-password", ""
	edited, err := service.SaveItem(test.familyID, saved)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RestoreItemVersion(test.familyID, edited.ID, edited.Revision); err == nil {
		t.Error("the current version was restored")
	}

	restored, err := service.RestoreItemVersion(test.familyID, edited.ID, firstRevision)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Password != "first-password" || restored.Notes != "first notes" || restored.Revision == edited.Revision || restored.Revision == firstRevision {
		t.Errorf("restored = %+v", restored)
	}
	current, err := service.GetItem(test.familyID, edited.ID)
	if err != nil || current.Password != "first-password" || current.Revision != restored.Revision {
		t.Errorf("current = %+v, %v", current, err)
	}
	test.apiServer.mutex.Lock()
	stored := test.apiServer.itemsByVaultID[test.familyID][edited.ID]
	test.apiServer.mutex.Unlock()
	if stored.Revision != restored.Revision {
		t.Errorf("the server has revision %s, not the restored one", stored.Revision)
	}

	list, err := service.ListItemVersions(test.familyID, edited.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Versions) != 3 || list.Versions[0].Revision != restored.Revision || !list.Versions[0].IsCurrent || list.Versions[1].Revision != edited.Revision {
		t.Fatalf("history after the restore = %+v", list.Versions)
	}
	if !reflect.DeepEqual(list.Versions[0].ChangedFields, []string{"Password", "Notes"}) {
		t.Errorf("the restore changed %v", list.Versions[0].ChangedFields)
	}
}

func TestReaderViewsButCannotRestoreItemVersions(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	saved, err := service.SaveItem(test.familyID, ItemDetail{Title: "GitHub", Password: "first-password"})
	if err != nil {
		t.Fatal(err)
	}
	firstRevision := saved.Revision
	saved.Password = "second-password"
	if _, err := service.SaveItem(test.familyID, saved); err != nil {
		t.Fatal(err)
	}
	service.vaultsByID[test.familyID].Role = apitypes.VaultReader

	list, err := service.ListItemVersions(test.familyID, saved.ID)
	if err != nil || list.CanRestore || len(list.Versions) != 2 {
		t.Fatalf("a reader's history = %+v, %v", list, err)
	}
	if version, err := service.GetItemVersion(test.familyID, saved.ID, firstRevision); err != nil || version.Password != "first-password" {
		t.Errorf("a reader's version = %+v, %v", version, err)
	}
	if _, err := service.RestoreItemVersion(test.familyID, saved.ID, firstRevision); !errors.Is(err, session.ErrRestoreNotAllowed) {
		t.Errorf("a reader restored a version: %v", err)
	}
}

func TestRestoreItemVersionKeepsTheCurrentAttachments(t *testing.T) {
	files := &fakeAttachmentFiles{}
	test := createUnlockedTestService(t, func(config *Config) { config.AttachmentFiles = files })
	service := test.service
	saved, err := service.SaveItem(test.personalID, ItemDetail{Title: "Server", Password: "first-password"})
	if err != nil {
		t.Fatal(err)
	}
	firstRevision := saved.Revision
	files.addPath = writeTestFile(t, "deploy key.pem", []byte("key"))
	attached, err := service.AddAttachment(test.personalID, saved.ID)
	if err != nil {
		t.Fatal(err)
	}

	restored, err := service.RestoreItemVersion(test.personalID, saved.ID, firstRevision)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Password != "first-password" || len(restored.Attachments) != 1 || restored.Attachments[0].ID != attached.Attachments[0].ID {
		t.Errorf("restored = %+v", restored)
	}
}
