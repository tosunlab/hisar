package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
)

func downloadTestAttachment(t *testing.T, signedIn *session.Session, vault *session.Vault, itemID string, attachment item.Attachment) ([]byte, error) {
	t.Helper()
	var downloaded bytes.Buffer
	err := signedIn.DownloadAttachment(context.Background(), vault, itemID, attachment, &downloaded)
	return downloaded.Bytes(), err
}

func TestAttachmentsRoundTripAndPermissions(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	attachMailRecorder(server)
	ctx := context.Background()
	alice := signUpTestAccount(t, ctx, server, baseURL, "alice@example.com", apitypes.RoleMember)
	bob := signUpTestAccount(t, ctx, server, baseURL, "bob@example.com", apitypes.RoleMember)
	mallory := signUpTestAccount(t, ctx, server, baseURL, "mallory@example.com", apitypes.RoleMember)
	work := requireValue[*session.Vault](t)(alice.CreateVault(ctx, "Work", apitypes.VaultShared))
	shareThroughInvitation(t, alice, bob, work, apitypes.VaultReader)

	server1 := &item.Item{Overview: item.Overview{Title: "Server"}, Details: item.Details{Password: "pw"}}
	if _, err := alice.SaveItem(ctx, work, server1); err != nil {
		t.Fatal(err)
	}
	content := bytes.Repeat([]byte("0123456789abcdef"), crypt.AttachmentChunkSize/16*2+100)
	base := *server1
	attachment, err := alice.AddAttachment(ctx, work, server1, &base, "id_ed25519.pub", int64(len(content)), bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}

	// A reader sees the attachment in the item, and downloads and verifies it.
	bobWork, _ := findTestVault(t, bob, work.ID)
	bobItem, isFound := findTestItem(t, bob, bobWork, server1.ID)
	if !isFound || len(bobItem.Details.Attachments) != 1 || bobItem.Details.Attachments[0].Name != "id_ed25519.pub" {
		t.Fatalf("bob sees %+v", bobItem)
	}
	if downloaded, err := downloadTestAttachment(t, bob, bobWork, server1.ID, bobItem.Details.Attachments[0]); err != nil || !bytes.Equal(downloaded, content) {
		t.Fatalf("download: %d bytes, %v", len(downloaded), err)
	}
	if data, err := bob.ReadAttachmentRange(ctx, bobWork, server1.ID, *attachment, crypt.AttachmentChunkSize, 1<<20); err != nil || !bytes.Equal(data, content[crypt.AttachmentChunkSize:]) {
		t.Errorf("range: %d bytes, %v", len(data), err)
	}

	// A reader can't add or delete one, and someone outside the vault sees nothing.
	expectStatus(t, "reader adds", ignoreValue(bob.UploadAttachment(ctx, &session.Vault{ID: work.ID, Role: apitypes.VaultEditor}, server1.ID, "x", 1, bytes.NewReader([]byte("x")))), http.StatusForbidden)
	expectStatus(t, "reader deletes", bob.Client.DeleteAttachment(ctx, work.ID, attachment.ID), http.StatusForbidden)
	expectStatus(t, "outsider reads", ignoreValue(mallory.Client.GetAttachmentChunk(ctx, work.ID, attachment.ID, 0)), http.StatusNotFound)
	expectStatus(t, "outsider reads metadata", ignoreValue(mallory.Client.GetAttachment(ctx, work.ID, attachment.ID)), http.StatusNotFound)

	// Chunks have the exact sealed size of their position, and never change once stored.
	sealed := requireValue[[]byte](t)(alice.Client.GetAttachmentChunk(ctx, work.ID, attachment.ID, 0))
	if err := alice.Client.PutAttachmentChunk(ctx, work.ID, attachment.ID, 0, sealed); err != nil {
		t.Errorf("same chunk again: %v", err)
	}
	changed := bytes.Clone(sealed)
	changed[30] ^= 1
	expectStatus(t, "changed chunk", alice.Client.PutAttachmentChunk(ctx, work.ID, attachment.ID, 0, changed), http.StatusConflict)
	expectStatus(t, "short chunk", alice.Client.PutAttachmentChunk(ctx, work.ID, attachment.ID, 1, sealed[:100]), http.StatusBadRequest)
	expectStatus(t, "chunk past the end", alice.Client.PutAttachmentChunk(ctx, work.ID, attachment.ID, 9, sealed), http.StatusBadRequest)

	// An incomplete upload can't be read, and an attachment is only for a live item of the vault.
	incompleteID := uuid.NewString()
	requireValue[*apitypes.Attachment](t)(alice.Client.CreateAttachment(ctx, work.ID, incompleteID, &apitypes.CreateAttachmentRequest{ItemID: server1.ID, Size: 10}))
	expectStatus(t, "incomplete read", ignoreValue(alice.Client.GetAttachmentChunk(ctx, work.ID, incompleteID, 0)), http.StatusNotFound)
	expectStatus(t, "unknown item", ignoreValue(alice.Client.CreateAttachment(ctx, work.ID, uuid.NewString(), &apitypes.CreateAttachmentRequest{ItemID: uuid.NewString(), Size: 1})), http.StatusNotFound)
	expectStatus(t, "too large", ignoreValue(alice.Client.CreateAttachment(ctx, work.ID, uuid.NewString(), &apitypes.CreateAttachmentRequest{ItemID: server1.ID, Size: apitypes.MaxAttachmentSize + 1})), http.StatusBadRequest)

	// The server cannot swap one attachment's chunk into another position.
	swapped := *attachment
	if _, err := downloadTestAttachment(t, alice, work, uuid.NewString(), swapped); !errors.Is(err, session.ErrAttachmentUnavailable) {
		t.Errorf("download for another item: %v", err)
	}

	// Moving the item takes the attachment along; deleting it keeps the attachment in Recently deleted, and a restore
	// brings it back.
	personal := findPersonalVault(t, alice)
	if _, err := alice.MoveItem(ctx, work, personal, server1); err != nil {
		t.Fatal(err)
	}
	if downloaded, err := downloadTestAttachment(t, alice, personal, server1.ID, *attachment); err != nil || !bytes.Equal(downloaded, content) {
		t.Fatalf("download after move: %v", err)
	}
	expectStatus(t, "old vault after move", ignoreValue(alice.Client.GetAttachment(ctx, work.ID, attachment.ID)), http.StatusNotFound)
	if _, err := alice.DeleteItem(ctx, personal, server1); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.Client.GetAttachment(ctx, personal.ID, attachment.ID); err != nil {
		t.Fatalf("attachment of a recently deleted item: %v", err)
	}
	expectStatus(t, "upload to a deleted item", ignoreValue(alice.Client.CreateAttachment(ctx, personal.ID, uuid.NewString(), &apitypes.CreateAttachmentRequest{ItemID: server1.ID, Size: 1})), http.StatusNotFound)
	trash := requireValue[[]session.TrashedItem](t)(alice.ListTrash(ctx, personal))
	if len(trash) != 1 || len(trash[0].Item.Details.Attachments) != 1 {
		t.Fatalf("trash: %+v", trash)
	}
	if _, _, err := alice.RestoreItem(ctx, personal, &trash[0]); err != nil {
		t.Fatal(err)
	}
	if downloaded, err := downloadTestAttachment(t, alice, personal, server1.ID, *attachment); err != nil || !bytes.Equal(downloaded, content) {
		t.Fatalf("download after restore: %v", err)
	}
}

func TestRemoveAttachment(t *testing.T) {
	baseURL, server, _ := setupServer(t)
	ctx := context.Background()
	alice := signUpTestAccount(t, ctx, server, baseURL, "alice@example.com", apitypes.RoleMember)
	personal := findPersonalVault(t, alice)
	note := &item.Item{Overview: item.Overview{Title: "Note", Category: item.CategorySecureNote}, Details: item.Details{Notes: "n"}}
	if _, err := alice.SaveItem(ctx, personal, note); err != nil {
		t.Fatal(err)
	}
	base := *note
	attachment, err := alice.AddAttachment(ctx, personal, note, &base, "empty.txt", 0, bytes.NewReader(nil))
	if err != nil {
		t.Fatal(err)
	}
	if downloaded, err := downloadTestAttachment(t, alice, personal, note.ID, *attachment); err != nil || len(downloaded) != 0 {
		t.Fatalf("empty file: %q, %v", downloaded, err)
	}
	base = *note
	if err := alice.RemoveAttachment(ctx, personal, note, &base, attachment.ID); err != nil {
		t.Fatal(err)
	}
	if len(note.Details.Attachments) != 0 {
		t.Error("the item kept the attachment")
	}
	expectStatus(t, "after remove", ignoreValue(alice.Client.GetAttachment(ctx, personal.ID, attachment.ID)), http.StatusNotFound)
}

func ignoreValue[T any](_ T, err error) error { return err }
