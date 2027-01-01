package hisarkit

import (
	"encoding/json"
	"testing"
)

type itemVersionList struct {
	Versions []struct {
		Revision      string   `json:"revision"`
		UpdatedBy     string   `json:"updatedBy"`
		IsCurrent     bool     `json:"isCurrent"`
		ChangedFields []string `json:"changedFields"`
	} `json:"versions"`
	CanRestore bool `json:"canRestore"`
}

// checkItemHistoryFlow changes the item's password, lists its versions, opens the older one and restores it, as the
// iPhone's History screen does, so the item ends with the password it had.
func checkItemHistoryFlow(t *testing.T, hisar *Hisar, personalID, itemID string) {
	t.Helper()
	current := decodeJSON[map[string]any](t)(hisar.GetItem(personalID, itemID))
	originalPassword, originalRevision := current["password"], current["revision"]
	current["password"] = "changed-mobile-secret"
	edited, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hisar.SaveItem(personalID, string(edited)); err != nil {
		t.Fatal(err)
	}

	history := decodeJSON[itemVersionList](t)(hisar.ListAllItemVersion(personalID, itemID))
	if !history.CanRestore || len(history.Versions) < 2 || !history.Versions[0].IsCurrent || history.Versions[0].UpdatedBy != "You" ||
		len(history.Versions[0].ChangedFields) != 1 || history.Versions[0].ChangedFields[0] != "Password" {
		t.Fatalf("history = %+v", history)
	}
	version := decodeJSON[map[string]any](t)(hisar.GetItemVersion(personalID, itemID, originalRevision.(string)))
	if version["password"] != originalPassword {
		t.Errorf("the older version's password = %v", version["password"])
	}
	restored := decodeJSON[map[string]any](t)(hisar.RestoreItemVersion(personalID, itemID, originalRevision.(string)))
	if restored["password"] != originalPassword || restored["revision"] == originalRevision {
		t.Errorf("restored = %v", restored)
	}
	if _, err := hisar.GetItemVersion(personalID, itemID, "no-such-revision"); err == nil {
		t.Error("opened a version the server does not keep")
	}
}
