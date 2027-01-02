package agent

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/sshagent"
)

type fakeApprovalPreference struct {
	isCompact              bool
	isPhoneApprovalOff     bool
	signingRememberSeconds int
	sshRememberSeconds     int
	saveError              error

	approvalMethod                 string
	isSecurityKeyApprovalAvailable bool
}

func (preference *fakeApprovalPreference) IsCompactSSHApproval() bool { return preference.isCompact }

func (preference *fakeApprovalPreference) SetCompactSSHApproval(isCompact bool) error {
	if preference.saveError != nil {
		return preference.saveError
	}
	preference.isCompact = isCompact
	return nil
}

func (preference *fakeApprovalPreference) IsPhoneApproval() bool {
	return !preference.isPhoneApprovalOff
}

func (preference *fakeApprovalPreference) SetPhoneApproval(isEnabled bool) error {
	if preference.saveError != nil {
		return preference.saveError
	}
	preference.isPhoneApprovalOff = !isEnabled
	return nil
}

func (preference *fakeApprovalPreference) GetSigningRememberSeconds() int {
	return preference.signingRememberSeconds
}

func (preference *fakeApprovalPreference) SetSigningRememberSeconds(seconds int) error {
	if preference.saveError != nil {
		return preference.saveError
	}
	preference.signingRememberSeconds = seconds
	return nil
}

func (preference *fakeApprovalPreference) GetSSHRememberSeconds() int {
	if preference.sshRememberSeconds == 0 {
		return 3600
	}
	return preference.sshRememberSeconds
}

func (preference *fakeApprovalPreference) SetSSHRememberSeconds(seconds int) error {
	if preference.saveError != nil {
		return preference.saveError
	}
	preference.sshRememberSeconds = seconds
	return nil
}

func (preference *fakeApprovalPreference) GetApprovalMethod() string {
	return preference.approvalMethod
}

func (preference *fakeApprovalPreference) SetApprovalMethod(method string) error {
	if preference.saveError != nil {
		return preference.saveError
	}
	preference.approvalMethod = method
	return nil
}

func (preference *fakeApprovalPreference) IsSecurityKeyApprovalAvailable() bool {
	return preference.isSecurityKeyApprovalAvailable
}

func TestSetApprovalMethodReportsIt(t *testing.T) {
	preference := &fakeApprovalPreference{isSecurityKeyApprovalAvailable: true}
	service := NewService(Config{HomeDirectory: t.TempDir(), ApprovalPreference: preference})
	status, err := service.SetApprovalMethod(ApprovalMethodEither)
	if err != nil || status.ApprovalMethod != ApprovalMethodEither || !status.IsSecurityKeyApprovalAvailable {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

func TestGetSSHRememberDuration(t *testing.T) {
	if duration := GetSSHRememberDuration(3600); duration != time.Hour {
		t.Errorf("3600 = %v", duration)
	}
	if duration := GetSSHRememberDuration(0); duration != sshagent.DefaultApprovalLifetime {
		t.Errorf("unset = %v", duration)
	}
	if duration := GetSSHRememberDuration(-1); duration != 0 {
		t.Errorf("until lock = %v", duration)
	}
}

func TestServiceSSHRememberSetsTheAgentLifetime(t *testing.T) {
	preference := &fakeApprovalPreference{sshRememberSeconds: -1}
	server := sshagent.NewServer(nil, nil, nil)
	service := NewService(Config{HomeDirectory: t.TempDir(), ApprovalPreference: preference, Server: server})
	if status := service.GetStatus(); status.SSHRememberSeconds != -1 {
		t.Errorf("status = %+v", status)
	}
	if lifetime := server.GetApprovalLifetime(); lifetime != 0 {
		t.Errorf("the stored setting was not applied at start: %v", lifetime)
	}
	if status, err := service.SetSSHRemember(3600); err != nil || status.SSHRememberSeconds != 3600 {
		t.Errorf("set: %+v %v", status, err)
	}
	if lifetime := server.GetApprovalLifetime(); lifetime != time.Hour {
		t.Errorf("lifetime = %v", lifetime)
	}
	preference.saveError = errors.New("disk full")
	if status, err := service.SetSSHRemember(-1); err == nil || status.SSHRememberSeconds != 3600 {
		t.Errorf("failed save: %+v %v", status, err)
	}
	withoutPreference := NewService(Config{HomeDirectory: t.TempDir(), Server: server})
	if _, err := withoutPreference.SetSSHRemember(-1); err == nil {
		t.Error("the setting changed without a preference store")
	}
}

func TestServiceSigningRememberClearsRememberedSigning(t *testing.T) {
	preference := &fakeApprovalPreference{}
	test := createSigningTest(t, 600, nil)
	service := NewService(Config{HomeDirectory: t.TempDir(), ApprovalPreference: preference, Approver: test.approver})
	if service.GetStatus().SigningRememberSeconds != 0 {
		t.Error("commit signing is remembered by default")
	}
	test.approveInDialog(t, createSigningRequest(), true)
	if status, err := service.SetSigningRemember(3600); err != nil || status.SigningRememberSeconds != 3600 {
		t.Errorf("set: %+v %v", status, err)
	}
	if test.isSignedWithoutAsking(t, createSigningRequest()) {
		t.Error("a signature remembered before the setting changed is still used")
	}
}

func TestServicePhoneApprovalSwitch(t *testing.T) {
	preference := &fakeApprovalPreference{}
	service := NewService(Config{HomeDirectory: t.TempDir(), ApprovalPreference: preference})
	if !service.GetStatus().IsPhoneApproval {
		t.Error("phone approvals are off by default")
	}
	if status, err := service.SetPhoneApproval(false); err != nil || status.IsPhoneApproval {
		t.Errorf("turn off: %+v %v", status, err)
	}
	preference.saveError = errors.New("disk full")
	if status, err := service.SetPhoneApproval(true); err == nil || status.IsPhoneApproval {
		t.Errorf("failed save: %+v %v", status, err)
	}
	withoutPreference := NewService(Config{HomeDirectory: t.TempDir()})
	if status, err := withoutPreference.SetPhoneApproval(true); err == nil || status.IsPhoneApproval {
		t.Errorf("the switch changed without a preference store: %+v", status)
	}
}

func TestServiceCompactApprovalSwitchAndWindowFit(t *testing.T) {
	preference := &fakeApprovalPreference{}
	fitting := []string{}
	service := NewService(Config{HomeDirectory: t.TempDir(), ApprovalPreference: preference, FitApprovalWindow: func(isCompact bool, height int) {
		fitting = append(fitting, fmt.Sprint(isCompact, height))
	}})
	if service.GetStatus().IsCompactApproval {
		t.Error("compact approvals on by default")
	}
	if status, err := service.SetCompactSSHApproval(true); err != nil || !status.IsCompactApproval {
		t.Errorf("turn on: %+v %v", status, err)
	}
	preference.saveError = errors.New("disk full")
	if status, err := service.SetCompactSSHApproval(false); err == nil || !status.IsCompactApproval {
		t.Errorf("failed save: %+v %v", status, err)
	}
	service.FitSSHApprovalWindow(true, 112)
	service.FitSSHApprovalWindow(false, 0)
	service.FitSSHApprovalWindow(false, 404)
	if strings.Join(fitting, ",") != "true 112,false 404" {
		t.Errorf("fits = %v", fitting)
	}
	withoutPreference := NewService(Config{HomeDirectory: t.TempDir()})
	if _, err := withoutPreference.SetCompactSSHApproval(true); err == nil {
		t.Error("the switch changed without a preference store")
	}
	withoutPreference.FitSSHApprovalWindow(true, 100)
}
