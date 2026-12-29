package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/watchtower"
)

func TestWriteAuditReportNamesItemsWithoutPasswords(t *testing.T) {
	entries := []watchtower.Entry{
		{VaultID: "v1", VaultName: "Personal", Item: &item.Item{ID: "a", Overview: item.Overview{Title: "Mail"}, Details: item.Details{Password: "summer2024"}}},
		{VaultID: "v2", VaultName: "Family", Item: &item.Item{ID: "b", Overview: item.Overview{Title: "Router"}, Details: item.Details{Password: "summer2024"}}},
	}
	report := watchtower.Analyze(context.Background(), entries, watchtower.Options{Now: time.Now()})
	var output bytes.Buffer
	if err := writeAuditReport(&output, report); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if strings.Contains(text, "summer2024") {
		t.Fatalf("the report printed a password:\n%s", text)
	}
	for _, want := range []string{"Mail", "also used by Router (Family)", "weak", "0 breached, 2 reused, 2 weak", "Breached passwords were not checked."} {
		if !strings.Contains(text, want) {
			t.Errorf("the report lacks %q:\n%s", want, text)
		}
	}
}

func TestWriteAuditReportWithoutFindings(t *testing.T) {
	var output bytes.Buffer
	if err := writeAuditReport(&output, watchtower.Report{ItemCount: 1, BreachCheck: watchtower.BreachCheckDone}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(output.String(), "No problems found in 1 item.") || strings.Contains(output.String(), "not checked") {
		t.Fatalf("output:\n%s", output.String())
	}
}
