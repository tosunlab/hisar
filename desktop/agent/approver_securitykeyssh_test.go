package agent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/core/sshkey"
	"github.com/tryhisar/hisar/core/sshkey/sshkeytest"
	"golang.org/x/crypto/ssh"
)

// fakeSSHSecurityKeys is the security key client: a software key that can be unplugged, with a PIN, and that can wait
// for a touch until the signature is cancelled.
type fakeSSHSecurityKeys struct {
	mutex       sync.Mutex
	device      *sshkeytest.SecurityKey
	pin         string
	isConnected bool
	isWaiting   bool
	pins        []string
	signings    chan struct{}
}

func (keys *fakeSSHSecurityKeys) SignSSH(ctx context.Context, key *sshkey.SecurityKey, data []byte, pin string, _ func()) (*ssh.Signature, error) {
	keys.mutex.Lock()
	keys.pins = append(keys.pins, pin)
	isConnected, isWaiting, expectedPIN := keys.isConnected, keys.isWaiting, keys.pin
	keys.mutex.Unlock()
	keys.signings <- struct{}{}
	switch {
	case !isConnected:
		return nil, app.ErrSecurityKeyNotConnected
	case key.IsUserVerificationRequired() && pin != expectedPIN:
		return nil, app.ErrSecurityKeyPINInvalid
	case isWaiting:
		<-ctx.Done()
		return nil, app.ErrSecurityKeyCancelled
	}
	return keys.device.Sign(key, data, pin != "")
}

func (keys *fakeSSHSecurityKeys) connect() {
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.isConnected = true
}

func newSecurityKeySSHFixture(t *testing.T, flags byte) (*Approver, *fakeEmitter, *fakeSSHSecurityKeys, sshagent.SecurityKeySignRequest) {
	t.Helper()
	device := sshkeytest.New()
	securityKey, err := device.Create(ssh.KeyAlgoSKED25519, sshkey.DefaultSecurityKeyApplication, flags)
	if err != nil {
		t.Fatal(err)
	}
	emitter := createFakeEmitter()
	emitter.approvalEventChannel = make(chan ApprovalEvent, 100)
	approver := createTestApprover(&fakeBiometric{isAvailable: true}, emitter)
	keys := &fakeSSHSecurityKeys{device: device, pin: "4321", isConnected: true, signings: make(chan struct{}, 100)}
	approval := createTestRequest()
	approval.IsSecurityKey = true
	approval.IsSecurityKeyPINRequired = securityKey.IsUserVerificationRequired()
	return approver, emitter, keys, sshagent.SecurityKeySignRequest{Key: securityKey, Data: []byte("data"), Approval: approval}
}

type signResult struct {
	signature *ssh.Signature
	err       error
}

func startSecurityKeySigning(approver *Approver, keys *fakeSSHSecurityKeys, request sshagent.SecurityKeySignRequest) chan signResult {
	results := make(chan signResult, 1)
	go func() {
		signature, err := approver.NewSecurityKeySigner(keys).SignWithSecurityKey(context.Background(), request)
		results <- signResult{signature, err}
	}()
	return results
}

func waitForSecurityKeyStep(t *testing.T, emitter *fakeEmitter, step string) ApprovalEvent {
	t.Helper()
	for {
		event := waitForApprovalEvent(t, emitter)
		if event.Kind != ApprovalKindSecurityKeySSH {
			t.Fatalf("event of kind %s", event.Kind)
		}
		if event.SecurityKeyStep == step {
			return event
		}
	}
}

func waitForSignResult(t *testing.T, results chan signResult) signResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("the signature did not finish")
		return signResult{}
	}
}

// TestSecurityKeySSHNoticeAsksForTheTouch: the notice names the key and requester, asks for the touch, and closes
// when the key signed.
func TestSecurityKeySSHNoticeAsksForTheTouch(t *testing.T) {
	approver, emitter, keys, request := newSecurityKeySSHFixture(t, sshkey.SecurityKeyFlagUserPresenceRequired)
	results := startSecurityKeySigning(approver, keys, request)
	event := waitForSecurityKeyStep(t, emitter, SecurityKeyStepTouch)
	if event.KeyTitle != "Laptop" || event.AppName == "" || !event.IsSecurityKeySSHKey || event.IsRememberable || event.TimeoutAt != "" {
		t.Fatalf("notice %+v", event)
	}
	result := waitForSignResult(t, results)
	publicKey, _ := request.Key.PublicKey()
	if result.err != nil || publicKey.Verify(request.Data, result.signature) != nil {
		t.Fatalf("signature: %v", result.err)
	}
	approver.presenter.waitUntilIdle()
	if len(approver.ListPendingApprovals()) != 0 || emitter.hideCount == 0 {
		t.Fatal("the notice stayed open")
	}
}

// TestSecurityKeySSHNoticeAsksForThePIN: a verify-required key's notice asks for the PIN first, says when it was wrong
// and asks again.
func TestSecurityKeySSHNoticeAsksForThePIN(t *testing.T) {
	approver, emitter, keys, request := newSecurityKeySSHFixture(t, sshkey.SecurityKeyFlagUserPresenceRequired|sshkey.SecurityKeyFlagUserVerificationRequired)
	results := startSecurityKeySigning(approver, keys, request)
	event := waitForSecurityKeyStep(t, emitter, SecurityKeyStepPIN)
	if !event.IsSecurityKeyPINRequired {
		t.Fatalf("notice %+v", event)
	}
	approver.RespondWithSecurityKey(event.RequestID, "0000", false)
	if failed := waitForFailedEvent(t, emitter); failed.RequestID != event.RequestID || failed.Message != "The security key's PIN is incorrect." {
		t.Fatalf("failure %+v", failed)
	}
	waitForSecurityKeyStep(t, emitter, SecurityKeyStepPIN)
	approver.RespondWithSecurityKey(event.RequestID, "4321", false)
	if result := waitForSignResult(t, results); result.err != nil || result.signature.Rest[0]&0x04 == 0 {
		t.Fatalf("signature: %v", result.err)
	}
}

// TestSecurityKeySSHNoticeWaitsForTheKey: with the key unplugged the notice asks to connect it and signs once it is.
func TestSecurityKeySSHNoticeWaitsForTheKey(t *testing.T) {
	approver, emitter, keys, request := newSecurityKeySSHFixture(t, sshkey.SecurityKeyFlagUserPresenceRequired)
	keys.isConnected = false
	results := startSecurityKeySigning(approver, keys, request)
	waitForSecurityKeyStep(t, emitter, SecurityKeyStepConnect)
	keys.connect()
	if result := waitForSignResult(t, results); result.err != nil {
		t.Fatal(result.err)
	}
}

// TestSecurityKeySSHNoticeDenyCancels: Deny on the notice cancels the key's wait for a touch.
func TestSecurityKeySSHNoticeDenyCancels(t *testing.T) {
	approver, emitter, keys, request := newSecurityKeySSHFixture(t, sshkey.SecurityKeyFlagUserPresenceRequired)
	keys.isWaiting = true
	results := startSecurityKeySigning(approver, keys, request)
	event := waitForSecurityKeyStep(t, emitter, SecurityKeyStepTouch)
	<-keys.signings
	approver.Respond(event.RequestID, false, false)
	if result := waitForSignResult(t, results); !errors.Is(result.err, app.ErrSecurityKeyCancelled) {
		t.Fatalf("after Deny: %v", result.err)
	}
}

// TestSecurityKeySSHApprovalSaysTheKeySigns: the approval of a security key SSH key says so, for the dialog's note.
func TestSecurityKeySSHApprovalSaysTheKeySigns(t *testing.T) {
	emitter := createFakeEmitter()
	approver := createTestApprover(&fakeBiometric{isAvailable: true}, emitter)
	request := createTestRequest()
	request.IsSecurityKey, request.IsSecurityKeyPINRequired = true, true
	event := approver.buildApprovalEvent("request", request)
	if event.Kind != ApprovalKindSSHKey || !event.IsSecurityKeySSHKey || !event.IsSecurityKeyPINRequired {
		t.Fatalf("event %+v", event)
	}
}
