package watchtower

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/breach"
	"github.com/tryhisar/hisar/core/item"
)

const strongPassword = "v8#Lq2!zR7@pW4$kN9^tB3&x"

type fakeBreaches struct {
	counts map[string]int
	err    error
	hashes []string
}

func (fake *fakeBreaches) CountAll(_ context.Context, hashes []string) (map[string]int, error) {
	fake.hashes = append(fake.hashes, hashes...)
	return fake.counts, fake.err
}

func newLogin(id, title, password string) Entry {
	return Entry{VaultID: "personal", VaultName: "Personal", Item: &item.Item{ID: id, Overview: item.Overview{Title: title}, Details: item.Details{Password: password}}}
}

func newCard(id, expiry string) Entry {
	card := &item.Item{ID: id, Overview: item.Overview{Title: "Card " + id, Category: item.CategoryCreditCard}}
	item.WriteCard(card, item.Card{Number: "4111 1111 1111 1111", Expiry: expiry}, nil)
	return Entry{VaultID: "personal", VaultName: "Personal", Item: card}
}

func findItem(report Report, itemID string) *ItemReport {
	for index := range report.Items {
		if report.Items[index].ItemID == itemID {
			return &report.Items[index]
		}
	}
	return nil
}

func listKinds(itemReport *ItemReport) []string {
	if itemReport == nil {
		return nil
	}
	kinds := []string{}
	for _, finding := range itemReport.Findings {
		kinds = append(kinds, finding.Kind)
	}
	return kinds
}

func TestAnalyzeFindsReusedAndWeakPasswords(t *testing.T) {
	entries := []Entry{
		newLogin("a", "Alpha", strongPassword),
		newLogin("b", "Beta", strongPassword),
		newLogin("c", "Gamma", "summer2024"),
		newLogin("d", "Delta", "different-"+strongPassword),
		newLogin("e", "Note", ""),
	}
	entries[1].VaultID, entries[1].VaultName = "shared", "Shared"
	report := Analyze(context.Background(), entries, Options{Now: time.Now()})
	if report.ItemCount != 5 || report.PasswordCount != 4 || report.BreachCheck != BreachCheckOff {
		t.Fatalf("report counts: %+v", report)
	}
	alpha := findItem(report, "a")
	if kinds := listKinds(alpha); len(kinds) != 1 || kinds[0] != KindReused {
		t.Fatalf("Alpha findings = %v", kinds)
	}
	if shared := alpha.Findings[0].SharedWith; len(shared) != 1 || shared[0].ItemID != "b" || shared[0].VaultName != "Shared" {
		t.Fatalf("Alpha shares its password with %+v", shared)
	}
	if kinds := listKinds(findItem(report, "c")); len(kinds) != 1 || kinds[0] != KindWeak {
		t.Fatalf("Gamma findings = %v", kinds)
	}
	if findItem(report, "d") != nil || findItem(report, "e") != nil {
		t.Fatal("an item without a problem is reported")
	}
	if report.Summary != (Summary{Reused: 2, Weak: 1}) {
		t.Fatalf("summary = %+v", report.Summary)
	}
}

func TestAnalyzeNeverPutsPasswordsInTheReport(t *testing.T) {
	entries := []Entry{newLogin("a", "Alpha", "hunter2"), newLogin("b", "Beta", "hunter2")}
	breaches := &fakeBreaches{counts: map[string]int{breach.Hash("hunter2"): 17043}}
	report := Analyze(context.Background(), entries, Options{Now: time.Now(), Breaches: breaches})
	for _, itemReport := range report.Items {
		for _, finding := range itemReport.Findings {
			if strings.Contains(finding.Message, "hunter2") {
				t.Fatalf("a finding names the password: %q", finding.Message)
			}
		}
	}
	if len(breaches.hashes) != 1 || breaches.hashes[0] != breach.Hash("hunter2") {
		t.Fatalf("the breach check got %v, want one hash per distinct password", breaches.hashes)
	}
}

func TestAnalyzeReportsBreaches(t *testing.T) {
	entries := []Entry{newLogin("a", "Alpha", strongPassword), newLogin("b", "Beta", "different-"+strongPassword)}
	breaches := &fakeBreaches{counts: map[string]int{breach.Hash(strongPassword): 1234567}}
	report := Analyze(context.Background(), entries, Options{Now: time.Now(), Breaches: breaches})
	if report.BreachCheck != BreachCheckDone {
		t.Fatalf("breach check = %s", report.BreachCheck)
	}
	alpha := findItem(report, "a")
	if kinds := listKinds(alpha); len(kinds) != 1 || kinds[0] != KindBreached {
		t.Fatalf("Alpha findings = %v", kinds)
	}
	if finding := alpha.Findings[0]; finding.BreachCount != 1234567 || !strings.Contains(finding.Message, "1,234,567 times") {
		t.Fatalf("breach finding = %+v", finding)
	}
	if findItem(report, "b") != nil || report.Summary.Breached != 1 {
		t.Fatalf("report = %+v", report)
	}
}

func TestAnalyzeKeepsOtherFindingsWhenTheBreachCheckFails(t *testing.T) {
	entries := []Entry{newLogin("a", "Alpha", "password")}
	report := Analyze(context.Background(), entries, Options{Now: time.Now(), Breaches: &fakeBreaches{err: errors.New("offline")}})
	if report.BreachCheck != BreachCheckFailed || report.BreachCheckError == "" {
		t.Fatalf("breach check = %s, %q", report.BreachCheck, report.BreachCheckError)
	}
	if kinds := listKinds(findItem(report, "a")); len(kinds) != 1 || kinds[0] != KindWeak {
		t.Fatalf("findings = %v", kinds)
	}
}

func TestAnalyzeFindsExpiredAndExpiringItems(t *testing.T) {
	now := time.Date(2027, 3, 15, 12, 0, 0, 0, time.UTC)
	credential := &item.Item{ID: "key", Overview: item.Overview{Title: "Deploy key", Category: item.CategoryAPICredential}}
	item.WriteAPICredential(credential, item.APICredential{Secret: "s", Expiry: "2027-04-01"}, nil)
	entries := []Entry{
		newCard("expired", "02/27"),
		newCard("expiring", "04/27"),
		newCard("current", "12/27"),
		newCard("this-month", "03/27"),
		{VaultID: "personal", VaultName: "Personal", Item: credential},
	}
	report := Analyze(context.Background(), entries, Options{Now: now})
	for itemID, want := range map[string]string{"expired": KindExpired, "expiring": KindExpiring, "this-month": KindExpiring, "key": KindExpiring} {
		if kinds := listKinds(findItem(report, itemID)); len(kinds) != 1 || kinds[0] != want {
			t.Errorf("%s findings = %v, want %s", itemID, kinds, want)
		}
	}
	if findItem(report, "current") != nil {
		t.Error("a card valid for months is reported")
	}
	if finding := findItem(report, "expired").Findings[0]; finding.ExpiresOn != "2027-02-28" || finding.Message != "This card expired (February 2027)." {
		t.Errorf("expired finding = %+v", finding)
	}
	if report.Items[0].ItemID != "expired" {
		t.Errorf("the most urgent item is not first: %s", report.Items[0].ItemID)
	}
}
