// Package watchtower is the password health report every app shows: reused, weak and breached passwords, and expired
// or soon-expiring cards and API credentials. It runs on the device over items already decrypted there; passwords are
// compared in memory and never leave it, except a 5-character hash prefix for the opt-in breach check (core/breach).
// The JSON tags of Report are the wire format of cliprotocol's items.audit and of hisar audit --json: keep them.
package watchtower

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/breach"
	"github.com/tryhisar/hisar/core/item"
)

// Kinds of finding, also the JSON values the apps and hisar audit --json show.
const (
	KindBreached = "breached"
	KindReused   = "reused"
	KindWeak     = "weak"
	KindExpired  = "expired"
	KindExpiring = "expiring"
)

// The states of the breach check.
const (
	// BreachCheckOff: the device setting is off, so nothing was sent.
	BreachCheckOff = "off"
	// BreachCheckDone: every password with a hash prefix was checked.
	BreachCheckDone = "checked"
	// BreachCheckFailed: the check could not finish (offline, a timeout); no password is reported as breached.
	BreachCheckFailed = "failed"
)

// ExpiringWithin is how close an expiry counts as soon.
const ExpiringWithin = 60 * 24 * time.Hour

// Entry is an item and the vault it is in.
type Entry struct {
	VaultID   string
	VaultName string
	Item      *item.Item
}

// BreachChecker counts the breaches of SHA-1 hashes (breach.Hash); *breach.Client is one.
type BreachChecker interface {
	CountAll(ctx context.Context, hashes []string) (map[string]int, error)
}

// Options are what a report depends on besides the items.
type Options struct {
	Now time.Time
	// Breaches checks passwords against known breaches; nil leaves the check off.
	Breaches BreachChecker
}

// ItemReference names another item, such as one sharing a reused password.
type ItemReference struct {
	VaultID   string `json:"vaultId"`
	VaultName string `json:"vaultName"`
	ItemID    string `json:"itemId"`
	Title     string `json:"title"`
}

// Finding is one problem with an item. Message is a sentence for the user; nothing in a finding is a secret.
type Finding struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	// BreachCount is how often a breached password was seen in breaches.
	BreachCount int `json:"breachCount,omitempty"`
	// ExpiresOn is the last valid day (YYYY-MM-DD) of an expired or expiring item.
	ExpiresOn string `json:"expiresOn,omitempty"`
	// SharedWith lists the other items with a reused password.
	SharedWith []ItemReference `json:"sharedWith,omitempty"`
}

// ItemReport is an item with at least one finding.
type ItemReport struct {
	ItemReference
	Category string    `json:"category"`
	Findings []Finding `json:"findings"`
}

// Summary counts the items with each kind of finding.
type Summary struct {
	Breached int `json:"breached"`
	Reused   int `json:"reused"`
	Weak     int `json:"weak"`
	Expired  int `json:"expired"`
	Expiring int `json:"expiring"`
}

// Report is the password health of the items the user can see.
type Report struct {
	Items   []ItemReport `json:"items"`
	Summary Summary      `json:"summary"`
	// ItemCount is how many items were checked; PasswordCount how many of them have a password.
	ItemCount     int `json:"itemCount"`
	PasswordCount int `json:"passwordCount"`
	// BreachCheck is BreachCheckOff, BreachCheckDone or BreachCheckFailed; BreachCheckError says why it failed.
	BreachCheck      string `json:"breachCheck"`
	BreachCheckError string `json:"breachCheckError,omitempty"`
	// UnreadableItemCount counts items the app could not open, which the report could not check.
	UnreadableItemCount int `json:"unreadableItemCount"`
}

// Analyze checks every entry's password and expiry. The breach check, when on, sends only hash prefixes.
func Analyze(ctx context.Context, entries []Entry, options Options) Report {
	report := Report{Items: []ItemReport{}, ItemCount: len(entries), BreachCheck: BreachCheckOff}
	findingsByIndex := make([][]Finding, len(entries))
	indexesByPassword := map[string][]int{}
	for index, entry := range entries {
		if password := entry.Item.Details.Password; password != "" {
			indexesByPassword[password] = append(indexesByPassword[password], index)
		}
	}
	for _, indexes := range indexesByPassword {
		report.PasswordCount += len(indexes)
	}

	if options.Breaches != nil && len(indexesByPassword) > 0 {
		hashesByPassword := make(map[string]string, len(indexesByPassword))
		hashes := make([]string, 0, len(indexesByPassword))
		for password := range indexesByPassword {
			hash := breach.Hash(password)
			hashesByPassword[password] = hash
			hashes = append(hashes, hash)
		}
		counts, err := options.Breaches.CountAll(ctx, hashes)
		if err != nil {
			report.BreachCheck, report.BreachCheckError = BreachCheckFailed, describeBreachError(ctx, err)
		} else {
			report.BreachCheck = BreachCheckDone
			for password, indexes := range indexesByPassword {
				count := counts[hashesByPassword[password]]
				if count == 0 {
					continue
				}
				for _, index := range indexes {
					findingsByIndex[index] = append(findingsByIndex[index], Finding{
						Kind: KindBreached, BreachCount: count,
						Message: fmt.Sprintf("This password appears in known data breaches (seen %s %s). Change it.", formatCount(count), plural(count, "time", "times")),
					})
				}
			}
		}
	} else if options.Breaches != nil {
		report.BreachCheck = BreachCheckDone
	}

	for _, indexes := range indexesByPassword {
		if len(indexes) < 2 {
			continue
		}
		for _, index := range indexes {
			others := []ItemReference{}
			for _, other := range indexes {
				if other != index {
					others = append(others, reference(entries[other]))
				}
			}
			sortReferences(others)
			findingsByIndex[index] = append(findingsByIndex[index], Finding{
				Kind: KindReused, SharedWith: others,
				Message: fmt.Sprintf("This password is also used by %d other %s.", len(others), plural(len(others), "item", "items")),
			})
		}
	}

	today := time.Date(options.Now.Year(), options.Now.Month(), options.Now.Day(), 0, 0, 0, 0, time.UTC)
	for index, entry := range entries {
		if password := entry.Item.Details.Password; password != "" && item.RatePassword(password).Level == "weak" {
			findingsByIndex[index] = append(findingsByIndex[index], Finding{Kind: KindWeak, Message: "This password is easy to guess."})
		}
		if finding, hasFinding := checkExpiry(entry.Item, today); hasFinding {
			findingsByIndex[index] = append(findingsByIndex[index], finding)
		}
	}

	for index, findings := range findingsByIndex {
		if len(findings) == 0 {
			continue
		}
		slices.SortStableFunc(findings, func(first, second Finding) int { return cmp.Compare(rankKind(first.Kind), rankKind(second.Kind)) })
		report.Items = append(report.Items, ItemReport{ItemReference: reference(entries[index]), Category: entries[index].Item.Category(), Findings: findings})
		for _, finding := range findings {
			switch finding.Kind {
			case KindBreached:
				report.Summary.Breached++
			case KindReused:
				report.Summary.Reused++
			case KindWeak:
				report.Summary.Weak++
			case KindExpired:
				report.Summary.Expired++
			case KindExpiring:
				report.Summary.Expiring++
			}
		}
	}
	slices.SortFunc(report.Items, func(first, second ItemReport) int {
		return cmp.Or(
			cmp.Compare(rankKind(first.Findings[0].Kind), rankKind(second.Findings[0].Kind)),
			compareReferences(first.ItemReference, second.ItemReference),
		)
	})
	return report
}

// checkExpiry reports a card or API credential that expired, or expires within ExpiringWithin of today.
func checkExpiry(vaultItem *item.Item, today time.Time) (Finding, bool) {
	lastDay, hasExpiry := item.GetExpiry(vaultItem)
	if !hasExpiry {
		return Finding{}, false
	}
	noun := "credential"
	date := lastDay.Format("January 2, 2006")
	if vaultItem.IsCategory(item.CategoryCreditCard) {
		noun, date = "card", lastDay.Format("January 2006")
	}
	expiresOn := lastDay.Format(time.DateOnly)
	switch {
	case lastDay.Before(today):
		return Finding{Kind: KindExpired, ExpiresOn: expiresOn, Message: fmt.Sprintf("This %s expired (%s).", noun, date)}, true
	case lastDay.Sub(today) < ExpiringWithin:
		return Finding{Kind: KindExpiring, ExpiresOn: expiresOn, Message: fmt.Sprintf("This %s expires soon (%s).", noun, date)}, true
	}
	return Finding{}, false
}

func describeBreachError(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return "The breach check was stopped."
	}
	return "Hisar couldn't reach haveibeenpwned.com, so passwords weren't checked against known breaches. Check your internet connection and try again."
}

func reference(entry Entry) ItemReference {
	return ItemReference{VaultID: entry.VaultID, VaultName: entry.VaultName, ItemID: entry.Item.ID, Title: entry.Item.Overview.Title}
}

func sortReferences(references []ItemReference) {
	slices.SortFunc(references, compareReferences)
}

func compareReferences(first, second ItemReference) int {
	return cmp.Or(
		strings.Compare(strings.ToLower(first.Title), strings.ToLower(second.Title)),
		strings.Compare(strings.ToLower(first.VaultName), strings.ToLower(second.VaultName)),
		strings.Compare(first.VaultID, second.VaultID),
		strings.Compare(first.ItemID, second.ItemID),
	)
}

// rankKind orders findings from the most urgent.
func rankKind(kind string) int {
	return slices.Index([]string{KindBreached, KindExpired, KindReused, KindWeak, KindExpiring}, kind)
}

func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

// formatCount groups thousands with commas.
func formatCount(count int) string {
	text := fmt.Sprint(count)
	for index := len(text) - 3; index > 0; index -= 3 {
		text = text[:index] + "," + text[index:]
	}
	return text
}
