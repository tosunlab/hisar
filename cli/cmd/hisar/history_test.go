package main

import (
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

func startHistoryApp(t *testing.T, canRestore bool) *fakeApp {
	t.Helper()
	app := startFakeApp(t)
	app.mutex.Lock()
	app.answer = func(request cliprotocol.Request) (any, *cliprotocol.ResponseError) {
		switch request.Type {
		case cliprotocol.TypeListItemVersion:
			return cliprotocol.ItemVersionListResult{CanRestore: canRestore, Versions: []cliprotocol.ItemVersion{
				{Revision: "rev-3", UpdatedAt: "2026-12-03T10:00:00Z", UpdatedBy: "You", Title: "GitHub", IsCurrent: true, ChangedFields: []string{"Password", "Recovery code"}},
				{Revision: "rev-2", UpdatedAt: "2026-12-02T10:00:00Z", UpdatedBy: "Ada", IsUnavailable: true, ChangedFields: []string{}},
				{Revision: "rev-1", UpdatedAt: "2026-12-01T10:00:00Z", UpdatedBy: "You", Title: "GitHub", ChangedFields: []string{}},
			}}, nil
		case cliprotocol.TypeGetItemVersion:
			return cliprotocol.ItemResult{Item: cliprotocol.Item{
				ID: request.ItemID, Revision: request.Revision, Title: "GitHub", Username: "alice", Password: "old-password",
				Fields: []cliprotocol.Field{{Name: "Recovery code", Value: "old-code", Concealed: true}, {Name: "PIN hint", Value: "birthday"}},
			}}, nil
		case cliprotocol.TypeRestoreItemVersion:
			return struct{}{}, nil
		}
		return answerFakeVaultRequest(request)
	}
	app.mutex.Unlock()
	return app
}

func TestHistoryListsVersionsThroughApp(t *testing.T) {
	app := startHistoryApp(t, true)
	stdout, _, err := runCapturingOutput(t, false, "", "history", "github")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"VERSION", "Password, Recovery code (current)", "Saved with a vault key you don't have", "Oldest version kept", "rev-1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the list lacks %q:\n%s", want, stdout)
		}
	}
	if requests := app.findRequest(cliprotocol.TypeListItemVersion); len(requests) != 1 || requests[0].VaultID != "personal-id" || requests[0].ItemID != "github-id" {
		t.Errorf("history requests: %+v", requests)
	}
}

func TestHistoryShowHidesSecretsUnlessRevealed(t *testing.T) {
	app := startHistoryApp(t, true)
	stdout, stderr, err := runCapturingOutput(t, false, "", "history", "github", "--show", "3")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout, "old-password") || strings.Contains(stdout, "old-code") || !strings.Contains(stdout, maskedSecret) || !strings.Contains(stdout, "birthday") {
		t.Errorf("a version without --reveal:\n%s", stdout)
	}
	if !strings.Contains(stdout, `Version 3 of "GitHub"`) || !strings.Contains(stderr, "Add --reveal") {
		t.Errorf("stdout %q stderr %q", stdout, stderr)
	}
	if requests := app.findRequest(cliprotocol.TypeGetItemVersion); len(requests) != 1 || requests[0].Revision != "rev-1" {
		t.Errorf("version requests: %+v", requests)
	}

	stdout, _, err = runCapturingOutput(t, false, "", "history", "github", "--show", "rev-1", "--reveal")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout, "old-password") || !strings.Contains(stdout, "old-code") {
		t.Errorf("a version with --reveal:\n%s", stdout)
	}
	if _, _, err := runCapturingOutput(t, false, "", "history", "github", "--show", "9"); err == nil || !strings.Contains(err.Error(), "from 1 to 3") {
		t.Errorf("an unknown version number: %v", err)
	}
	if _, _, err := runCapturingOutput(t, false, "", "history", "github", "--reveal"); err != errUsage {
		t.Errorf("--reveal without --show: %v", err)
	}
}

func TestHistoryRestoresAVersion(t *testing.T) {
	app := startHistoryApp(t, true)
	_, stderr, err := runCapturingOutput(t, false, "", "history", "github", "--restore", "3", "-y")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr, `Restored version 3 of "GitHub".`) {
		t.Errorf("stderr %q", stderr)
	}
	if requests := app.findRequest(cliprotocol.TypeRestoreItemVersion); len(requests) != 1 || requests[0].Revision != "rev-1" || requests[0].ItemID != "github-id" {
		t.Errorf("restore requests: %+v", requests)
	}
	for _, refused := range []string{"1", "2"} {
		if _, _, err := runCapturingOutput(t, false, "", "history", "github", "--restore", refused, "-y"); err == nil {
			t.Errorf("version %s was restored", refused)
		}
	}
	if requests := app.findRequest(cliprotocol.TypeRestoreItemVersion); len(requests) != 1 {
		t.Errorf("a refused version was sent: %+v", requests)
	}
}

func TestHistoryRefusesRestoreForAReader(t *testing.T) {
	app := startHistoryApp(t, false)
	if _, _, err := runCapturingOutput(t, false, "", "history", "github", "--restore", "3", "-y"); err == nil || !strings.Contains(err.Error(), "owners and editors") {
		t.Errorf("a reader restored: %v", err)
	}
	if requests := app.findRequest(cliprotocol.TypeRestoreItemVersion); len(requests) != 0 {
		t.Errorf("restore requests: %+v", requests)
	}
}

func TestHistoryNeedsAnAppWithItemHistory(t *testing.T) {
	app := startHistoryApp(t, true)
	app.mutex.Lock()
	app.hello.Features = []string{cliprotocol.FeatureTags}
	app.mutex.Unlock()
	if _, _, err := runCapturingOutput(t, false, "", "history", "github"); err != errNeedsHistoryUpdate {
		t.Errorf("an older app: %v", err)
	}
	if requests := app.findRequest(cliprotocol.TypeListItemVersion); len(requests) != 0 {
		t.Errorf("history was asked of an older app: %+v", requests)
	}
}
