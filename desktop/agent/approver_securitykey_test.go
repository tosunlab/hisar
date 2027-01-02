package agent

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/clisocket"
	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/desktop/appinfo"
)

// securityKeyReasonError is a failed check with a reason, as app.SecurityKeyApprovalError carries one.
type securityKeyReasonError struct {
	reason  string
	message string
}

func (err securityKeyReasonError) Error() string                { return err.message }
func (err securityKeyReasonError) GetSecurityKeyReason() string { return err.reason }

type securityKeyCheck struct {
	requestID   string
	description string
	pin         string
}

// fakeSecurityKeyConfirmer stands for app.ApprovalUnlocker's security key side; core's tests check what the key signs.
type fakeSecurityKeyConfirmer struct {
	mutex      sync.Mutex
	method     string
	isReady    bool
	pin        string
	isMissing  bool
	isBlocking bool
	unlocker   *fakeUnlocker
	checks     []securityKeyCheck
	cancels    int
	cancel     chan struct{}
	started    chan struct{}
}

func newFakeSecurityKeyConfirmer(method string) *fakeSecurityKeyConfirmer {
	return &fakeSecurityKeyConfirmer{method: method, isReady: true, cancel: make(chan struct{}, 10), started: make(chan struct{}, 10)}
}

func (confirmer *fakeSecurityKeyConfirmer) GetApprovalMethod() string { return confirmer.method }

func (confirmer *fakeSecurityKeyConfirmer) IsSecurityKeyApprovalReady() bool {
	return confirmer.isReady
}

func (confirmer *fakeSecurityKeyConfirmer) ConfirmWithSecurityKey(requestID, description, pin string) error {
	confirmer.mutex.Lock()
	confirmer.checks = append(confirmer.checks, securityKeyCheck{requestID: requestID, description: description, pin: pin})
	isMissing, isBlocking, expectedPIN, unlocker := confirmer.isMissing, confirmer.isBlocking, confirmer.pin, confirmer.unlocker
	confirmer.mutex.Unlock()
	confirmer.started <- struct{}{}
	if isBlocking {
		<-confirmer.cancel
		return securityKeyReasonError{reason: SecurityKeyReasonCancelled, message: "the security key check was cancelled"}
	}
	if isMissing {
		return securityKeyReasonError{reason: SecurityKeyReasonMissing, message: "connect your security key and try again"}
	}
	if expectedPIN != "" && pin != expectedPIN {
		return securityKeyReasonError{reason: SecurityKeyReasonPIN, message: "enter your security key's PIN"}
	}
	if unlocker != nil {
		unlocker.mutex.Lock()
		unlocker.isLocked = false
		unlocker.mutex.Unlock()
	}
	return nil
}

func (confirmer *fakeSecurityKeyConfirmer) CancelSecurityKey() {
	confirmer.mutex.Lock()
	confirmer.cancels++
	confirmer.mutex.Unlock()
	confirmer.cancel <- struct{}{}
}

func (confirmer *fakeSecurityKeyConfirmer) listChecks() []securityKeyCheck {
	confirmer.mutex.Lock()
	defer confirmer.mutex.Unlock()
	return slices.Clone(confirmer.checks)
}

func (confirmer *fakeSecurityKeyConfirmer) waitForCheck(t *testing.T) {
	t.Helper()
	select {
	case <-confirmer.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the security key was not asked")
	}
}

func createSecurityKeyApprover(biometric Biometric, emitter *fakeEmitter, unlocker *fakeUnlocker, confirmer *fakeSecurityKeyConfirmer) *Approver {
	return NewApprover(ApproverConfig{
		Biometric: biometric, CancelBiometric: func() {}, Emit: emitter.emit, ShowApprovalWindow: emitter.showWindow, HideApprovalWindow: emitter.hideWindow,
		ResolveRequester: func(pid int) appinfo.Requester { return createTerminalRequester(nil) },
		Unlocker:         unlocker, SecurityKey: confirmer,
	})
}

func TestSecurityKeyApprovesSSHWhenChosen(t *testing.T) {
	biometric := &fakeBiometric{isAvailable: true}
	emitter := createFakeEmitter()
	confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
	approver := createSecurityKeyApprover(biometric, emitter, &fakeUnlocker{}, confirmer)
	resultChannel := make(chan sshagent.ApprovalResult, 1)
	go func() {
		result, _ := approver.Approve(context.Background(), createTestRequest())
		resultChannel <- result
	}()
	event := waitForApprovalEvent(t, emitter)
	if !event.IsSecurityKeyApproval || !event.IsSecurityKeyOffered || event.IsCompact {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", true)
	select {
	case result := <-resultChannel:
		if !result.IsAllowed {
			t.Fatal("not approved")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("approval did not finish")
	}
	checks := confirmer.listChecks()
	if len(checks) != 1 || checks[0].requestID != event.RequestID || checks[0].description == "" {
		t.Errorf("checks = %+v", checks)
	}
	if len(biometric.listReasons()) != 0 {
		t.Error("Touch ID was asked too")
	}
}

func TestSecurityKeyAsksForItsPIN(t *testing.T) {
	emitter := createFakeEmitter()
	confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
	confirmer.pin = "123456"
	approver := createSecurityKeyApprover(&fakeBiometric{}, emitter, &fakeUnlocker{}, confirmer)
	resultChannel := startCommandLineApproval(approver, context.Background())
	event := waitForApprovalEvent(t, emitter)
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	if failed := waitForFailedEvent(t, emitter); failed.SecurityKeyReason != SecurityKeyReasonPIN || failed.Message != "Enter your security key's PIN." {
		t.Fatalf("failure = %+v", failed)
	}
	approver.RespondWithSecurityKey(event.RequestID, "123456", false)
	if err := waitForCommandLineResult(t, resultChannel); err != nil {
		t.Fatal(err)
	}
}

// With the security key chosen and no key connected, the dialog falls back to Touch ID where it is, else to the master
// password: a click alone never approves.
func TestSecurityKeyFallsBackWithoutAKeyConnected(t *testing.T) {
	for _, isTouchID := range []bool{true, false} {
		biometric := &fakeBiometric{isAvailable: isTouchID}
		emitter := createFakeEmitter()
		confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
		confirmer.isMissing = true
		approver := createSecurityKeyApprover(biometric, emitter, &fakeUnlocker{correctPassword: "right"}, confirmer)
		resultChannel := startCommandLineApproval(approver, context.Background())
		event := waitForApprovalEvent(t, emitter)
		approver.RespondWithSecurityKey(event.RequestID, "", false)
		if failed := waitForFailedEvent(t, emitter); failed.SecurityKeyReason != SecurityKeyReasonMissing {
			t.Fatalf("failure = %+v", failed)
		}
		approver.Respond(event.RequestID, true, false)
		if isTouchID {
			if err := waitForCommandLineResult(t, resultChannel); err != nil || len(biometric.listReasons()) != 1 {
				t.Fatalf("Touch ID fallback: %v, %q", err, biometric.listReasons())
			}
			continue
		}
		if failed := waitForFailedEvent(t, emitter); failed.Message != errSecurityKeyRequired.Error() {
			t.Fatalf("a click approved: %+v", failed)
		}
		approver.RespondWithPassword(event.RequestID, "right", false)
		if err := waitForCommandLineResult(t, resultChannel); err != nil {
			t.Fatalf("password fallback: %v", err)
		}
	}
}

func TestSecurityKeyDefaultKeepsTodaysDialog(t *testing.T) {
	emitter := createFakeEmitter()
	confirmer := newFakeSecurityKeyConfirmer("")
	approver := createSecurityKeyApprover(&fakeBiometric{}, emitter, &fakeUnlocker{}, confirmer)
	resultChannel := startCommandLineApproval(approver, context.Background())
	event := waitForApprovalEvent(t, emitter)
	if event.IsSecurityKeyApproval || event.IsSecurityKeyOffered {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	if failed := waitForFailedEvent(t, emitter); failed.Message != errSecurityKeyNotOffered.Error() {
		t.Fatalf("a key answered a dialog that did not offer it: %+v", failed)
	}
	approver.Respond(event.RequestID, true, false)
	if err := waitForCommandLineResult(t, resultChannel); err != nil {
		t.Fatal(err)
	}
	// Without a key that can approve, the Settings choice does not apply.
	confirmer.method, confirmer.isReady = ApprovalMethodSecurityKey, false
	resultChannel = startCommandLineApproval(approver, context.Background())
	if event := waitForApprovalEvent(t, emitter); event.IsSecurityKeyOffered {
		t.Errorf("offered a key that cannot approve: %+v", event)
	} else {
		approver.Respond(event.RequestID, false, false)
	}
	waitForCommandLineResult(t, resultChannel)
}

func TestEitherStartsTouchIDAndOffersTheKey(t *testing.T) {
	biometric := &fakeBiometric{isAvailable: true}
	emitter := createFakeEmitter()
	approver := createSecurityKeyApprover(biometric, emitter, &fakeUnlocker{}, newFakeSecurityKeyConfirmer(ApprovalMethodEither))
	resultChannel := startCommandLineApproval(approver, context.Background())
	event := waitForApprovalEvent(t, emitter)
	if event.IsSecurityKeyApproval || !event.IsSecurityKeyOffered || !event.IsTouchIDApproval {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	if err := waitForCommandLineResult(t, resultChannel); err != nil {
		t.Fatal(err)
	}

	// Without Touch ID, Either asks the key first.
	emitter = createFakeEmitter()
	approver = createSecurityKeyApprover(&fakeBiometric{}, emitter, &fakeUnlocker{}, newFakeSecurityKeyConfirmer(ApprovalMethodEither))
	resultChannel = startCommandLineApproval(approver, context.Background())
	if event := waitForApprovalEvent(t, emitter); !event.IsSecurityKeyApproval {
		t.Errorf("event = %+v", event)
	} else {
		approver.Respond(event.RequestID, false, false)
	}
	waitForCommandLineResult(t, resultChannel)
}

func TestSecurityKeyUnlocksAndApprovesWithOneTouch(t *testing.T) {
	emitter := createFakeEmitter()
	unlocker := &fakeUnlocker{isLocked: true}
	confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
	confirmer.unlocker = unlocker
	approver := createSecurityKeyApprover(&fakeBiometric{isAvailable: true}, emitter, unlocker, confirmer)
	resultChannel := startCommandLineApproval(approver, context.Background())
	event := waitForApprovalEvent(t, emitter)
	if !event.IsUnlockRequired || event.IsPasswordUnlock || !event.IsSecurityKeyApproval {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	if err := waitForCommandLineResult(t, resultChannel); err != nil || unlocker.IsLocked() || len(confirmer.listChecks()) != 1 {
		t.Fatalf("approval %v, locked %v, checks %d", err, unlocker.IsLocked(), len(confirmer.listChecks()))
	}
}

func TestAgentSecurityKeyCheckSignsTheChosenDuration(t *testing.T) {
	emitter := createFakeEmitter()
	confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
	confirmer.isBlocking = true
	approver := createSecurityKeyApprover(&fakeBiometric{}, emitter, &fakeUnlocker{}, confirmer)
	request := createAgentRequest(clisocket.AgentRequestReveal)
	request.SecretNames, request.RevealedName = []string{"Work › Stripe › api key"}, "Stripe › api key"
	resultChannel := startAgentApproval(approver, request)
	event := waitForApprovalEvent(t, emitter)
	if !event.RequiresPresence || !event.IsSecurityKeyApproval {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	confirmer.waitForCheck(t)
	confirmer.mutex.Lock()
	confirmer.isBlocking = false
	confirmer.mutex.Unlock()
	// A changed duration cancels the check, and the key is asked again for the new choice.
	approver.SetAgentGrantDuration(event.RequestID, string(clisocket.AgentGrantHour))
	confirmer.waitForCheck(t)
	result := waitForAgentResult(t, resultChannel)
	if result.err != nil || result.result.Duration != clisocket.AgentGrantHour {
		t.Fatalf("approval = %+v", result)
	}
	checks := confirmer.listChecks()
	if len(checks) != 2 || checks[0].description == checks[1].description {
		t.Errorf("checks = %+v", checks)
	}
}

func TestDenyCancelsTheSecurityKeyCheck(t *testing.T) {
	emitter := createFakeEmitter()
	confirmer := newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey)
	confirmer.isBlocking = true
	approver := createSecurityKeyApprover(&fakeBiometric{}, emitter, &fakeUnlocker{}, confirmer)
	resultChannel := startCommandLineApproval(approver, context.Background())
	event := waitForApprovalEvent(t, emitter)
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	confirmer.waitForCheck(t)
	approver.Respond(event.RequestID, false, false)
	if err := waitForCommandLineResult(t, resultChannel); !errors.Is(err, clisocket.ErrDenied) {
		t.Fatalf("deny: %v", err)
	}
	confirmer.mutex.Lock()
	cancels := confirmer.cancels
	confirmer.mutex.Unlock()
	if cancels == 0 {
		t.Error("Deny did not cancel the security key check")
	}
}

func TestPasskeyVerificationNeverTakesASecurityKey(t *testing.T) {
	emitter := createFakeEmitter()
	approver := createSecurityKeyApprover(&fakeBiometric{isAvailable: true}, emitter, &fakeUnlocker{}, newFakeSecurityKeyConfirmer(ApprovalMethodSecurityKey))
	resultChannel := make(chan error, 1)
	go func() { resultChannel <- approver.VerifyPasskey(context.Background(), "sign in to example.com") }()
	event := waitForApprovalEvent(t, emitter)
	if event.IsSecurityKeyOffered || event.IsSecurityKeyApproval {
		t.Fatalf("event = %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "", false)
	if failed := waitForFailedEvent(t, emitter); failed.Message != errSecurityKeyNotOffered.Error() {
		t.Fatalf("failure = %+v", failed)
	}
	approver.Respond(event.RequestID, false, false)
	<-resultChannel
}
