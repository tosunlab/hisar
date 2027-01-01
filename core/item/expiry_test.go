package item

import (
	"testing"
	"time"
)

func TestGetExpiry(t *testing.T) {
	newCard := func(expiry string) *Item {
		card := &Item{Overview: Overview{Category: CategoryCreditCard}}
		WriteCard(card, Card{Number: "4111 1111 1111 1111", Expiry: expiry}, nil)
		return card
	}
	newCredential := func(expiry string) *Item {
		credential := &Item{Overview: Overview{Category: CategoryAPICredential}}
		WriteAPICredential(credential, APICredential{Secret: "s", Expiry: expiry}, nil)
		return credential
	}
	for _, test := range []struct {
		name      string
		item      *Item
		want      time.Time
		hasExpiry bool
	}{
		{"card MM/YY", newCard("02/28"), time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC), true},
		{"card December", newCard("2027-12"), time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC), true},
		{"card unreadable", newCard("13/27"), time.Time{}, false},
		{"card without expiry", newCard(""), time.Time{}, false},
		{"credential", newCredential("2027/1/15"), time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC), true},
		{"credential day first", newCredential("15/01/2027"), time.Time{}, false},
		{"login", &Item{}, time.Time{}, false},
	} {
		lastDay, hasExpiry := GetExpiry(test.item)
		if hasExpiry != test.hasExpiry || !lastDay.Equal(test.want) {
			t.Errorf("%s: GetExpiry = %v, %v; want %v, %v", test.name, lastDay, hasExpiry, test.want, test.hasExpiry)
		}
	}
}
