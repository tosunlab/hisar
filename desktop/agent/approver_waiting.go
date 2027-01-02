package agent

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/clisocket"
)

// authorize unlocks a locked Hisar (Touch ID or the master password), or confirms with Touch ID or the master password.
func (approver *Approver) authorize(pending *pendingApproval, response approvalResponse) error {
	unlocker := approver.config.Unlocker
	isLocked := approver.isLocked()
	if pending.event.Kind == ApprovalKindPasskey && isLocked {
		return errPasskeyCeremonyEnded
	}
	if response.password != "" {
		choice := approver.getChoice(pending)
		err := errPasswordCheck
		switch {
		case isLocked:
			err = unlocker.UnlockWithPassword(response.password)
		case unlocker != nil:
			err = unlocker.VerifyPassword(response.password)
		}
		if err == nil {
			approver.approveChoice(pending, choice)
		}
		return err
	}
	if response.isSecurityKey {
		return approver.authorizeWithSecurityKey(pending, response.pin)
	}
	if !approver.IsTouchIDApproval() {
		if isLocked || pending.event.Kind == ApprovalKindPasskey {
			return errPasswordRequired
		}
		// With the security key chosen in Settings, a click never approves: no key connected leaves the master password.
		if pending.event.IsSecurityKeyApproval {
			return errSecurityKeyRequired
		}
		if pending.event.RequiresPresence {
			return errPresenceRequired
		}
		return nil
	}
	for {
		isLocked = approver.isLocked()
		if pending.event.Kind == ApprovalKindPasskey && isLocked {
			return errPasskeyCeremonyEnded
		}
		if isLocked && !unlocker.IsTouchIDUnlockReady() {
			return errPasswordRequired
		}
		choice := approver.getChoice(pending)
		authenticate := func() error {
			if approver.authenticateChoice(pending, choice, isLocked) {
				return nil
			}
			return errTouchIDFailed
		}
		var err error
		switch {
		case isLocked:
			err = unlocker.UnlockWithTouchID(func(string) error { return authenticate() })
		case unlocker != nil:
			err = unlocker.ConfirmWithTouchID(authenticate)
		default:
			err = authenticate()
		}
		approver.mutex.Lock()
		isChanged, isFinished := pending.choice != choice, pending.isFinished
		approver.mutex.Unlock()
		if !isChanged || isFinished {
			return err
		}
		// A changed choice must restart key preparation too: macOS consumes it on the first native check.
	}
}

// authorizeWithSecurityKey asks a security key to sign the approval (and unlock a locked Hisar with the same touch).
// The key signs the reason the choice describes, so a changed duration or login cancels the check and asks again.
func (approver *Approver) authorizeWithSecurityKey(pending *pendingApproval, pin string) error {
	confirmer := approver.config.SecurityKey
	if confirmer == nil || !pending.event.IsSecurityKeyOffered || pending.event.Kind == ApprovalKindPasskey {
		return errSecurityKeyNotOffered
	}
	for {
		choice := approver.getChoice(pending)
		approveReason := pending.approveReason
		if pending.describeChoice != nil {
			approveReason, _ = pending.describeChoice(choice)
		}
		approver.securityKeyMutex.Lock()
		approver.mutex.Lock()
		if pending.isFinished {
			approver.mutex.Unlock()
			approver.securityKeyMutex.Unlock()
			return errSecurityKeyCheckEnded
		}
		pending.isSecurityKeyWaiting, pending.isSecurityKeyCancelled = true, false
		approver.mutex.Unlock()
		err := confirmer.ConfirmWithSecurityKey(pending.event.RequestID, approveReason, pin)
		approver.mutex.Lock()
		pending.isSecurityKeyWaiting = false
		isChanged, isFinished := pending.choice != choice, pending.isFinished
		if err == nil && !isChanged && !isFinished {
			pending.approvedChoice = choice
		}
		approver.mutex.Unlock()
		approver.securityKeyMutex.Unlock()
		if isFinished {
			if err == nil {
				err = errSecurityKeyCheckEnded
			}
			return err
		}
		if !isChanged {
			return err
		}
	}
}

// markSecurityKeyCancelled reports whether the request's security key check still needs cancelling; the caller holds
// approver.mutex.
func (approver *Approver) markSecurityKeyCancelled(pending *pendingApproval) bool {
	if !pending.isSecurityKeyWaiting || pending.isSecurityKeyCancelled || approver.config.SecurityKey == nil {
		return false
	}
	pending.isSecurityKeyCancelled = true
	return true
}

func (approver *Approver) cancelSecurityKey() {
	approver.config.SecurityKey.CancelSecurityKey()
}

func (approver *Approver) getChoice(pending *pendingApproval) agentChoice {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	return pending.choice
}

func (approver *Approver) approveChoice(pending *pendingApproval, choice agentChoice) {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	pending.approvedChoice = choice
}

func (approver *Approver) authenticateChoice(pending *pendingApproval, choice agentChoice, isUnlock bool) bool {
	approveReason, unlockReason := pending.approveReason, pending.unlockReason
	if pending.describeChoice != nil {
		approveReason, unlockReason = pending.describeChoice(choice)
	}
	reason := approveReason
	if isUnlock {
		reason = unlockReason
	}
	isAuthenticated := approver.authenticatePending(pending, reason)
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	if !isAuthenticated || pending.choice != choice || pending.isFinished {
		return false
	}
	pending.approvedChoice = choice
	return true
}

// waitForApproval shows the request until authorize succeeds, Deny, the phone, the deadline or ctx ends it; a failed authorize keeps it open.
// The deadline starts when the request arrives and holds while Touch ID waits or the window cannot be shown.
func (approver *Approver) waitForApproval(ctx context.Context, pending *pendingApproval) bool {
	phoneApprover := approver.config.PhoneApprover
	pending.phoneChannel = make(chan approval.AcceptedAnswer, 1)
	timeout := approver.config.Timeout
	var phonePostedChannel chan bool
	if phoneApprover != nil && pending.event.Kind != ApprovalKindPasskey && !pending.event.IsUnlockRequired && !pending.isMacOnly && phoneApprover.IsPhoneApprovalAvailable() {
		phonePostedChannel = make(chan bool, 1)
		phoneTimeout := max(timeout, approver.config.PhoneApprovalTimeout)
		finishPhoneApproval, err := phoneApprover.StartPhoneApproval(pending.phoneRequest, pending.receivedAt.Add(phoneTimeout), func(isSent bool) { phonePostedChannel <- isSent }, func(answer approval.AcceptedAnswer) { approver.respondFromPhone(pending, answer) })
		switch {
		case err == nil:
			defer finishPhoneApproval()
			pending.event.IsPhoneApproval, timeout = true, phoneTimeout
			pending.event.PhoneApprovalState = "pending"
		case errors.Is(err, approval.ErrSealedTooLarge):
			pending.event.IsTooLongForPhone = true
		default:
			pending.event.PhoneApprovalState = "failed"
			log.Printf("phone approval: %v", err)
		}
	}
	timeoutAt := pending.receivedAt.Add(timeout)
	pending.event.TimeoutAt = timeoutAt.UTC().Format("2006-01-02T15:04:05.000Z07:00")
	pending.event.TimeoutMilliseconds = timeout.Milliseconds()
	timer := time.NewTimer(max(timeoutAt.Sub(approver.config.Now()), 0))
	defer timer.Stop()
	approver.mutex.Lock()
	approver.pendingRequests = append(approver.pendingRequests, pending)
	approver.openNotices++
	isFirstCompact := approver.pendingRequests[0].event.IsCompact
	approver.mutex.Unlock()
	defer approver.finishApproval(pending)

	approver.emit(ApprovalEventName, pending.event)
	if approver.config.ShowApprovalWindow != nil {
		approver.presenter.present(func() { approver.config.ShowApprovalWindow(isFirstCompact) })
	}
	authorizeResultChannel := make(chan error, 1)
	isAuthorizing := false
	for {
		responseChannel := pending.responseChannel
		if isAuthorizing {
			responseChannel = nil
		}
		select {
		case isSent := <-phonePostedChannel:
			approver.mutex.Lock()
			pending.event.PhoneApprovalState = "failed"
			if isSent {
				pending.event.PhoneApprovalState = "sent"
			}
			event := pending.event
			approver.mutex.Unlock()
			approver.emit(ApprovalEventName, event)
		case phoneAnswer := <-pending.phoneChannel:
			return approver.acceptPhoneAnswer(pending, phoneAnswer)
		case response := <-responseChannel:
			if !response.isAuthorized {
				return false
			}
			isAuthorizing = true
			approver.authorizing.Add(1)
			go func() {
				defer approver.authorizing.Done()
				authorizeResultChannel <- approver.authorize(pending, response)
			}()
		case authorizeError := <-authorizeResultChannel:
			isAuthorizing = false
			if authorizeError == nil {
				return !approver.isPendingDenied(pending)
			}
			if errors.Is(authorizeError, errPasskeyCeremonyEnded) {
				return false
			}
			// The phone's answer cancels a Touch ID check in progress, so it arrives as a failed check.
			select {
			case phoneAnswer := <-pending.phoneChannel:
				return approver.acceptPhoneAnswer(pending, phoneAnswer)
			default:
			}
			select {
			case deniedResponse := <-pending.responseChannel:
				if !deniedResponse.isAuthorized {
					return false
				}
				pending.responseChannel <- deniedResponse
			default:
			}
			approver.emit(ApprovalFailedEventName, ApprovalFailedEvent{
				RequestID: pending.event.RequestID, Message: describeAuthorizeError(authorizeError), SecurityKeyReason: getSecurityKeyReason(authorizeError),
			})
		case <-timer.C:
			pending.timedOutAfter = timeout
			return false
		case <-ctx.Done():
			return false
		}
	}
}

// waitForSocketApproval answers a request of the CLI socket: nil when approved, a clisocket.TimeoutError when nobody
// answered before the deadline, clisocket.ErrDenied otherwise.
func (approver *Approver) waitForSocketApproval(ctx context.Context, pending *pendingApproval) error {
	if approver.waitForApproval(ctx, pending) {
		return nil
	}
	if pending.timedOutAfter > 0 {
		return clisocket.TimeoutError{Timeout: pending.timedOutAfter}
	}
	return clisocket.ErrDenied
}

func describeAuthorizeError(err error) string {
	message := err.Error()
	if message == "" {
		return errTouchIDFailed.Error()
	}
	// Core's security key errors are clauses ("connect your security key and try again"); the dialog shows sentences.
	if getSecurityKeyReason(err) != "" || strings.HasPrefix(message, "the security key") || strings.HasPrefix(message, "this security key") {
		message = strings.ToUpper(message[:1]) + message[1:]
		if !strings.HasSuffix(message, ".") {
			message += "."
		}
	}
	return message
}

// authenticatePending shows one Touch ID prompt at a time and marks the request so Deny can cancel it.
func (approver *Approver) authenticatePending(pending *pendingApproval, reason string) bool {
	approver.biometricMutex.Lock()
	defer approver.biometricMutex.Unlock()
	approver.mutex.Lock()
	if pending.isFinished {
		approver.mutex.Unlock()
		return false
	}
	pending.isAuthenticating = true
	pending.isTouchIDCancelled = false
	approver.mutex.Unlock()
	defer func() {
		approver.mutex.Lock()
		pending.isAuthenticating = false
		approver.mutex.Unlock()
	}()
	return approver.config.Biometric.Authenticate(reason) == nil
}

func (approver *Approver) isPendingRemembered(pending *pendingApproval) bool {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	return pending.isRemembered
}

func (approver *Approver) isPendingDenied(pending *pendingApproval) bool {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	return pending.isDenied
}

// SetRemembered follows the "Don't ask again" checkbox while Touch ID waits; the value at the time of approval counts.
func (approver *Approver) SetRemembered(requestID string, isRemembered bool) {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	if pending := approver.findPending(requestID); pending != nil {
		pending.isRemembered = isRemembered
	}
}

// SetAgentGrantDuration follows an agent dialog's duration menu (a clisocket.AgentGrantDuration the dialog offers).
func (approver *Approver) SetAgentGrantDuration(requestID, duration string) {
	approver.changeChoice(requestID, func(pending *pendingApproval) {
		if slices.Contains(pending.event.GrantDurations, duration) {
			pending.choice.duration = clisocket.AgentGrantDuration(duration)
			pending.event.GrantDuration = duration
		}
	})
}

// SetSignInLogin follows a sign-in dialog's choice among its logins.
func (approver *Approver) SetSignInLogin(requestID string, loginIndex int) {
	approver.changeChoice(requestID, func(pending *pendingApproval) {
		if loginIndex >= 0 && loginIndex < len(pending.event.Logins) {
			pending.choice.loginIndex = loginIndex
			pending.event.LoginIndex = loginIndex
		}
	})
}

func (approver *Approver) changeChoice(requestID string, change func(pending *pendingApproval)) {
	approver.mutex.Lock()
	pending := approver.findPending(requestID)
	if pending == nil {
		approver.mutex.Unlock()
		return
	}
	previous := pending.choice
	change(pending)
	isRestarting := pending.choice != previous && pending.isAuthenticating && approver.config.CancelBiometric != nil
	isRestartingSecurityKey := pending.choice != previous && approver.markSecurityKeyCancelled(pending)
	approver.mutex.Unlock()
	if isRestarting {
		approver.config.CancelBiometric()
	}
	if isRestartingSecurityKey {
		approver.cancelSecurityKey()
	}
}

func (approver *Approver) findPending(requestID string) *pendingApproval {
	for _, pending := range approver.pendingRequests {
		if pending.event.RequestID == requestID {
			return pending
		}
	}
	return nil
}

func (approver *Approver) finishApproval(pending *pendingApproval) {
	approver.mutex.Lock()
	approver.pendingRequests = slices.DeleteFunc(approver.pendingRequests, func(candidate *pendingApproval) bool { return candidate == pending })
	pending.isFinished = true
	isTouchIDWaiting := pending.isAuthenticating && approver.config.CancelBiometric != nil
	isCancellingFirst := approver.markTouchIDCancelled(pending)
	isCancellingSecurityKey := approver.markSecurityKeyCancelled(pending)
	approver.mutex.Unlock()
	if isTouchIDWaiting {
		go approver.cancelTouchIDUntilEnded(pending, isCancellingFirst)
	}
	if isCancellingSecurityKey {
		approver.cancelSecurityKey()
	}
	closeNotice := func() {
		approver.presenter.present(func() {
			approver.mutex.Lock()
			approver.openNotices--
			isLastNotice := approver.openNotices == 0
			approver.mutex.Unlock()
			approver.config.Emit(ApprovalClosedEventName, pending.event.RequestID)
			if isLastNotice && approver.config.HideApprovalWindow != nil {
				approver.config.HideApprovalWindow()
			}
		})
	}
	if pending.timedOutAfter > 0 {
		// The request is already denied; only its notice stays visible.
		time.AfterFunc(3*time.Second, closeNotice)
	} else {
		closeNotice()
	}
}

// markTouchIDCancelled reports whether the request's Touch ID check still needs cancelling; the caller holds approver.mutex.
func (approver *Approver) markTouchIDCancelled(pending *pendingApproval) bool {
	if !pending.isAuthenticating || pending.isTouchIDCancelled || approver.config.CancelBiometric == nil {
		return false
	}
	pending.isTouchIDCancelled = true
	return true
}

// cancelTouchIDUntilEnded repeats the cancel, because one sent just before macOS starts the check is lost.
func (approver *Approver) cancelTouchIDUntilEnded(pending *pendingApproval, isCancellingFirst bool) {
	for attempt := range touchIDCancelAttemptCount {
		if attempt > 0 || isCancellingFirst {
			approver.config.CancelBiometric()
		}
		time.Sleep(touchIDCancelInterval)
		approver.mutex.Lock()
		isAuthenticating := pending.isAuthenticating
		approver.mutex.Unlock()
		if !isAuthenticating {
			return
		}
	}
}
