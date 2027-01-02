package agent

import (
	"context"
	"errors"
	"time"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// ApprovalKindSecurityKeySSH is the notice the approval window shows while a security key SSH key signs (docs/docs/security/ssh-agent.md#security-key-ssh-keys):
// after the approval, or when a remembered approval covered the request, the key waits for its PIN, a touch, or to be
// plugged in. Deny cancels it.
const ApprovalKindSecurityKeySSH = "security-key-ssh"

// The steps of ApprovalEvent.SecurityKeyStep.
const (
	SecurityKeyStepPIN     = "pin"
	SecurityKeyStepTouch   = "touch"
	SecurityKeyStepConnect = "connect"
)

const (
	// securityKeySSHLimit is how long the notice waits for the key to be plugged in, its PIN and the touch.
	securityKeySSHLimit = 90 * time.Second
	// securityKeyReconnectDelay is how often the notice looks again for the key that holds the SSH key.
	securityKeyReconnectDelay = time.Second
	// securityKeyFailureShown is how long a failed signature's notice stays up, so the person sees why ssh failed.
	securityKeyFailureShown = 3 * time.Second
)

// SSHSecurityKeys signs with a security key SSH key on a connected security key (securitykey.Keys).
type SSHSecurityKeys interface {
	SignSSH(ctx context.Context, key *sshkey.SecurityKey, data []byte, pin string, onTouchNeeded func()) (*ssh.Signature, error)
}

// NewSecurityKeySigner is the agent's sshagent.SecurityKeySigner: it signs with keys and shows the approval window's
// notice while the key needs a PIN, a touch or plugging in.
func (approver *Approver) NewSecurityKeySigner(keys SSHSecurityKeys) sshagent.SecurityKeySigner {
	return &securityKeySigner{approver: approver, keys: keys}
}

type securityKeySigner struct {
	approver *Approver
	keys     SSHSecurityKeys
}

func (signer *securityKeySigner) SignWithSecurityKey(ctx context.Context, request sshagent.SecurityKeySignRequest) (*ssh.Signature, error) {
	approver := signer.approver
	if approver.config.Emit == nil {
		return signer.keys.SignSSH(ctx, request.Key, request.Data, "", nil)
	}
	ctx, cancel := context.WithTimeout(ctx, securityKeySSHLimit)
	defer cancel()
	pending := approver.openSecurityKeyNotice(request)
	defer approver.finishApproval(pending)
	// Deny cancels the signature; a PIN the notice asked for arrives as a security key answer.
	pins := make(chan string, 1)
	go func() {
		for {
			select {
			case response := <-pending.responseChannel:
				if !response.isAuthorized {
					cancel()
					return
				}
				select {
				case pins <- response.pin:
				default:
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	pin := ""
	for {
		if request.Key.IsUserVerificationRequired() && pin == "" {
			approver.setSecurityKeyStep(pending, SecurityKeyStepPIN)
			select {
			case pin = <-pins:
			case <-ctx.Done():
				return nil, signer.describeEnd(ctx)
			}
			if pin == "" {
				continue
			}
		}
		approver.setSecurityKeyStep(pending, SecurityKeyStepTouch)
		signature, err := signer.keys.SignSSH(ctx, request.Key, request.Data, pin, nil)
		switch {
		case err == nil:
			return signature, nil
		case ctx.Err() != nil:
			return nil, signer.describeEnd(ctx)
		case errors.Is(err, app.ErrSecurityKeyNotConnected), errors.Is(err, app.ErrSecurityKeySSHKeyNotFound):
			approver.setSecurityKeyStep(pending, SecurityKeyStepConnect)
			select {
			case <-time.After(securityKeyReconnectDelay):
			case <-ctx.Done():
				return nil, signer.describeEnd(ctx)
			}
		case errors.Is(err, app.ErrSecurityKeyPINInvalid), errors.Is(err, app.ErrSecurityKeyPINRequired):
			pin = ""
			if errors.Is(err, app.ErrSecurityKeyPINInvalid) {
				approver.emit(ApprovalFailedEventName, ApprovalFailedEvent{RequestID: pending.event.RequestID, Message: describeAuthorizeError(err)})
			}
		default:
			approver.emit(ApprovalFailedEventName, ApprovalFailedEvent{RequestID: pending.event.RequestID, Message: describeAuthorizeError(err)})
			select {
			case <-time.After(securityKeyFailureShown):
			case <-ctx.Done():
			}
			return nil, err
		}
	}
}

// describeEnd is why the notice ended without a signature: Deny, or the time limit.
func (signer *securityKeySigner) describeEnd(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return app.ErrSecurityKeyTimedOut
	}
	return app.ErrSecurityKeyCancelled
}

// openSecurityKeyNotice shows the notice in the approval window, with the approved request's requester and purpose.
func (approver *Approver) openSecurityKeyNotice(request sshagent.SecurityKeySignRequest) *pendingApproval {
	event := approver.buildApprovalEvent(generateRequestID(), request.Approval)
	event.Kind = ApprovalKindSecurityKeySSH
	event.SecurityKeyStep = SecurityKeyStepTouch
	if request.Key.IsUserVerificationRequired() {
		event.SecurityKeyStep = SecurityKeyStepPIN
	}
	event.IsSecurityKeySSHKey, event.IsSecurityKeyPINRequired = true, request.Key.IsUserVerificationRequired()
	event.IsUnlockRequired, event.IsPasswordUnlock, event.IsCompact, event.IsRememberable = false, false, false, false
	event.IsSecurityKeyApproval, event.IsSecurityKeyOffered, event.IsPhoneApproval = false, false, false
	event.TimeoutAt, event.TimeoutMilliseconds = "", 0
	pending := &pendingApproval{receivedAt: approver.config.Now(), event: event, responseChannel: make(chan approvalResponse, 1), isMacOnly: true}
	approver.mutex.Lock()
	approver.pendingRequests = append(approver.pendingRequests, pending)
	approver.openNotices++
	approver.mutex.Unlock()
	approver.emit(ApprovalEventName, event)
	if approver.config.ShowApprovalWindow != nil {
		approver.presenter.present(func() { approver.config.ShowApprovalWindow(false) })
	}
	return pending
}

// setSecurityKeyStep updates the notice when the key needs something else.
func (approver *Approver) setSecurityKeyStep(pending *pendingApproval, step string) {
	approver.mutex.Lock()
	if pending.event.SecurityKeyStep == step {
		approver.mutex.Unlock()
		return
	}
	pending.event.SecurityKeyStep = step
	event := pending.event
	approver.mutex.Unlock()
	approver.emit(ApprovalEventName, event)
}
