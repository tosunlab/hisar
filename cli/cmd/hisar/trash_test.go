package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

func answerTrashRequest(request cliprotocol.Request) (any, *cliprotocol.ResponseError) {
	switch request.Type {
	case cliprotocol.TypeListTrash:
		return cliprotocol.TrashListResult{Items: []cliprotocol.TrashedItem{
			{Item: cliprotocol.Item{ID: "github-id", Category: "login", Title: "GitHub", Username: "alice"}, DeletedAt: "2026-01-02T03:04:05Z", ExpiresAt: "2026-02-01T03:04:05Z"},
		}}, nil
	case cliprotocol.TypeRestoreItem:
		return struct{}{}, nil
	}
	return answerAccountRequest(request)
}

func TestTrashCommandsThroughApp(t *testing.T) {
	app := startFakeApp(t)
	app.mutex.Lock()
	app.answer = answerTrashRequest
	app.mutex.Unlock()
	stdout, _, err := runCapturingOutput(t, false, "", "trash")
	if err != nil || !strings.HasPrefix(stdout, "TITLE") || !strings.Contains(stdout, "GitHub") || !strings.Contains(stdout, "github-id") {
		t.Errorf("trash: %v\n%s", err, stdout)
	}
	if lists := app.findRequest(cliprotocol.TypeListTrash); len(lists) != 1 || lists[0].VaultID != "personal-id" {
		t.Errorf("trash requests: %+v", lists)
	}
	if _, stderr, err := runCapturingOutput(t, false, "", "restore", "git"); err != nil || !strings.Contains(stderr, `Restored "GitHub" to Personal.`) {
		t.Errorf("restore: %v %s", err, stderr)
	}
	if restores := app.findRequest(cliprotocol.TypeRestoreItem); len(restores) != 1 || restores[0].VaultID != "personal-id" || restores[0].ItemID != "github-id" {
		t.Errorf("restore requests: %+v", restores)
	}
	if _, _, err := runCapturingOutput(t, false, "", "restore", "shop"); err == nil || !strings.Contains(err.Error(), `no item matches "shop"`) {
		t.Errorf("restoring an item that is not in the trash: %v", err)
	}
}

func TestTrashCommandsNeedANewerApp(t *testing.T) {
	app := startFakeApp(t)
	app.mutex.Lock()
	app.answer = answerTrashRequest
	app.hello.Features = slices.DeleteFunc(app.hello.Features, func(feature string) bool { return feature == cliprotocol.FeatureTrash })
	app.mutex.Unlock()
	if _, _, err := runCapturingOutput(t, false, "", "trash"); err != errTrashNeedsNewerApp {
		t.Errorf("trash with an older app: %v", err)
	}
	if len(app.findRequest(cliprotocol.TypeListTrash)) != 0 {
		t.Error("hisar sent items.trash to an app that does not announce it")
	}
}
