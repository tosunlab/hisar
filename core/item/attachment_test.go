package item

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeAttachmentName(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{"  id_ed25519.pub ", "id_ed25519.pub"},
		{"../../.ssh/authorized_keys", "authorized_keys"},
		{`C:\Users\me\passport.pdf`, "passport.pdf"},
		{"résumé.pdf", "résumé.pdf"},
	} {
		if got, err := NormalizeAttachmentName(test.name); err != nil || got != test.want {
			t.Errorf("NormalizeAttachmentName(%q) = %q, %v", test.name, got, err)
		}
	}
	for _, name := range []string{"", "  ", "..", "dir/", "a\x00b", "line\nbreak", strings.Repeat("a", MaxAttachmentNameLength+1), "\xff"} {
		if _, err := NormalizeAttachmentName(name); !errors.Is(err, ErrAttachmentName) {
			t.Errorf("NormalizeAttachmentName(%q) accepted", name)
		}
	}
}

func TestFindAttachment(t *testing.T) {
	vaultItem := &Item{Details: Details{Attachments: []Attachment{{ID: "a", Name: "Key.pem"}, {ID: "b", Name: "dup"}, {ID: "c", Name: "DUP"}}}}
	if found := vaultItem.FindAttachment("key.pem"); found == nil || found.ID != "a" {
		t.Errorf("by name: %+v", found)
	}
	if found := vaultItem.FindAttachment("c"); found == nil || found.ID != "c" {
		t.Errorf("by ID: %+v", found)
	}
	if found := vaultItem.FindAttachment("dup"); found != nil {
		t.Errorf("ambiguous name found %+v", found)
	}
}
