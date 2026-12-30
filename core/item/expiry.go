package item

import (
	"strconv"
	"strings"
	"time"
)

// GetExpiry returns the last day an item is valid through, as midnight UTC of that day: a credit card's is the last
// day of its expiry month, an API credential's is its expiry date. hasExpiry is false for other items, and for an
// expiry that is empty or not a date Hisar can read, such as a card's 13/27 or a credential's 04/12/2027.
func GetExpiry(vaultItem *Item) (lastDay time.Time, hasExpiry bool) {
	switch {
	case vaultItem.IsCategory(CategoryCreditCard):
		card, _ := ReadCard(vaultItem)
		normalized, isValid := NormalizeExpiry(card.Expiry)
		if !isValid {
			return time.Time{}, false
		}
		month, _ := strconv.Atoi(normalized[:2])
		year, _ := strconv.Atoi(normalized[3:])
		// Day 0 of the next month is the last day of this one.
		return time.Date(2000+year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC), true
	case vaultItem.IsCategory(CategoryAPICredential):
		credential, _ := ReadAPICredential(vaultItem)
		return parseYearFirstDate(strings.TrimSpace(credential.Expiry))
	}
	return time.Time{}, false
}
