package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/breach"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/localstate"
	"github.com/tryhisar/hisar/core/watchtower"
)

type fakeBreachChecker struct {
	counts    map[string]int
	callCount int
}

func (checker *fakeBreachChecker) CountAll(_ context.Context, hashes []string) (map[string]int, error) {
	checker.callCount++
	return checker.counts, nil
}

func TestGetPasswordHealthReportsEveryVault(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	checker := &fakeBreachChecker{counts: map[string]int{breach.Hash("summer2024"): 42}}
	service.config.BreachChecker = checker
	for _, saved := range []struct {
		vaultID string
		detail  ItemDetail
	}{
		{test.personalID, ItemDetail{Title: "Mail", Password: "summer2024"}},
		{test.familyID, ItemDetail{Title: "Router", Password: "summer2024"}},
		{test.personalID, ItemDetail{Title: "Bank", Password: "v8#Lq2!zR7@pW4$kN9^tB3&x"}},
	} {
		if _, err := service.SaveItem(saved.vaultID, saved.detail); err != nil {
			t.Fatal(err)
		}
	}

	report, err := service.GetPasswordHealth()
	if err != nil {
		t.Fatal(err)
	}
	if checker.callCount != 0 || report.BreachCheck != watchtower.BreachCheckOff {
		t.Fatal("the breach check ran while its setting is off")
	}
	if report.ItemCount != 3 || report.Summary != (watchtower.Summary{Reused: 2, Weak: 2}) {
		t.Fatalf("report = %+v", report)
	}

	if err := service.SetBreachCheckEnabled(true); err != nil {
		t.Fatal(err)
	}
	if !service.IsBreachCheckEnabled() || !ReadSettings(service).IsBreachCheckEnabled {
		t.Fatal("the setting was not saved")
	}
	saved, err := localstate.Load(service.config.StatePath)
	if err != nil || !saved.IsBreachCheckEnabled {
		t.Fatalf("the setting is not in the state file: %v", err)
	}
	report, err = service.GetPasswordHealth()
	if err != nil {
		t.Fatal(err)
	}
	if checker.callCount != 1 || report.BreachCheck != watchtower.BreachCheckDone || report.Summary.Breached != 2 {
		t.Fatalf("report = %+v", report)
	}
	for _, itemReport := range report.Items {
		if itemReport.Title == "Mail" && itemReport.VaultID != test.personalID {
			t.Errorf("Mail is reported in vault %s", itemReport.VaultID)
		}
	}
}

func TestGetPasswordHealthNeedsAnUnlockedSession(t *testing.T) {
	test := createUnlockedTestService(t)
	test.service.Lock()
	if _, err := test.service.GetPasswordHealth(); !errors.Is(err, ErrLocked) {
		t.Fatalf("GetPasswordHealth while locked: %v", err)
	}
}

func TestCommandLineAuditNeverSendsPasswords(t *testing.T) {
	test := createCommandLineTest(t)
	service := test.testService.service
	for _, title := range []string{"Mail", "Router"} {
		if _, err := service.SaveItem(test.testService.personalID, ItemDetail{Title: title, Password: "Winter-password-1990"}); err != nil {
			t.Fatal(err)
		}
	}
	var hello cliprotocol.HelloResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeHello}, &hello)
	if !hello.HasFeature(cliprotocol.FeatureAudit) {
		t.Fatalf("hello does not announce audit: %v", hello.Features)
	}

	test.connection.SetDeadline(time.Now().Add(10 * time.Second))
	cliprotocol.WriteJSON(test.connection, cliprotocol.Request{ID: "raw", Type: cliprotocol.TypeAudit})
	message, err := cliprotocol.ReadMessage(test.connection)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(message), "Winter-password-1990") {
		t.Fatalf("items.audit sent a password: %s", message)
	}
	var response cliprotocol.Response
	if err := json.Unmarshal(message, &response); err != nil || response.Error != nil {
		t.Fatalf("items.audit: %v, %+v", err, response.Error)
	}
	var result cliprotocol.AuditResult
	if err := json.Unmarshal(response.Result, &result); err != nil {
		t.Fatal(err)
	}
	if result.Report.Summary.Reused != 2 || len(result.Report.Items) != 2 {
		t.Fatalf("report = %+v", result.Report)
	}
}
