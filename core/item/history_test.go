package item

import (
	"slices"
	"testing"
)

func TestListChangedFields(t *testing.T) {
	older := &Item{
		Overview: Overview{Title: "GitHub", Username: "ada", URLs: []string{"https://github.com"}, Tags: []string{"work"}},
		Details:  Details{Password: "one", Notes: "note", Fields: []Field{{Name: "Recovery code", Value: "a", Concealed: true}, {Name: "PIN", Value: "1"}}},
	}
	unchanged := *older
	if changed := ListChangedFields(older, &unchanged); changed == nil || len(changed) != 0 {
		t.Fatalf("an unchanged item lists %v", changed)
	}
	newer := &Item{
		Overview: Overview{Title: "GitHub", Username: "ada", URLs: []string{"https://github.com", "https://gist.github.com"}, Tags: []string{"work"}},
		Details:  Details{Password: "two", Notes: "note", Fields: []Field{{Name: "Recovery code", Value: "b", Concealed: true}, {Name: "Email", Value: "ada@example.com"}}},
	}
	want := []string{"Password", "Website", "Recovery code", "Email", "PIN"}
	if changed := ListChangedFields(older, newer); !slices.Equal(changed, want) {
		t.Fatalf("changed %v, want %v", changed, want)
	}
	note := &Item{Overview: Overview{Title: "GitHub", Category: CategorySecureNote}}
	if changed := ListChangedFields(&Item{Overview: Overview{Title: "GitHub"}}, note); !slices.Equal(changed, []string{"Type"}) {
		t.Fatalf("a new category lists %v", changed)
	}
	attached := &Item{Overview: Overview{Title: "GitHub"}, Details: Details{Attachments: []Attachment{{ID: "1", Name: "key.pem"}}}}
	if changed := ListChangedFields(&Item{Overview: Overview{Title: "GitHub"}}, attached); !slices.Equal(changed, []string{"Attachments"}) {
		t.Fatalf("a new attachment lists %v", changed)
	}
}
