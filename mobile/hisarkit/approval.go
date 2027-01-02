package hisarkit

import (
	"slices"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/approval"
)

// ListAllPendingApproval returns the requests other devices of the account are waiting on ([]app.PhoneApprovalRequest) as JSON.
func (hisar *Hisar) ListAllPendingApproval() (string, error) {
	if !hisar.IsMacApprovalAllowed() {
		if !isServiceAccountApprovalListed {
			return "[]", nil
		}
		// Service accounts' sign-ins still come through: no Mac is asking (docs/docs/security/service-accounts.md). When they can't be listed (locked,
		// signed out, offline), the list stays empty as it always was with approving turned off.
		requests, err := hisar.service.ListServiceAccountApprovals()
		if err != nil {
			return "[]", nil
		}
		return encodeJSON(requests, nil)
	}
	requests, err := app.ListPendingPhoneApprovals(hisar.service)
	if err != nil {
		return "", err
	}
	if !isServiceAccountApprovalListed {
		requests = slices.DeleteFunc(requests, func(request app.PhoneApprovalRequest) bool { return request.Kind == approval.KindServiceAccount })
	}
	return encodeJSON(requests, nil)
}

// ApproveApproval asks for biometrics, then signs and sends the approval with the sheet's remember switch.
func (hisar *Hisar) ApproveApproval(requestID string, isRemembered bool) error {
	isServiceAccount := hisar.isServiceAccountApproval(requestID)
	if !hisar.IsMacApprovalAllowed() && !isServiceAccount {
		return errMacApprovalDisabled
	}
	if hisar.biometric == nil || !hisar.biometric.IsAvailable() {
		return errBiometricUnavailable
	}
	reason := "approve this request from your Mac"
	if isServiceAccount {
		reason = "approve this service account's sign-in"
	}
	if err := app.NewApprovalUnlocker(hisar.service, nil).ConfirmWithTouchID(func() error {
		return hisar.biometric.Authenticate(reason)
	}); err != nil {
		return err
	}
	return app.AnswerPhoneApproval(hisar.service, requestID, true, isRemembered)
}

// ApproveApprovalWithPassword checks the master password instead of biometrics, then signs and sends the approval.
func (hisar *Hisar) ApproveApprovalWithPassword(requestID, password string, isRemembered bool) error {
	defer releaseMemory()
	if !hisar.IsMacApprovalAllowed() && !hisar.isServiceAccountApproval(requestID) {
		return errMacApprovalDisabled
	}
	if err := app.NewApprovalUnlocker(hisar.service, nil).VerifyPassword(password); err != nil {
		return err
	}
	return app.AnswerPhoneApproval(hisar.service, requestID, true, isRemembered)
}

// ApproveApprovalWithSecurityKey asks an added security key instead of Face ID, then signs and sends the approval. The
// key signs a challenge that names this request and core verifies it with the key's public key (docs/docs/security/accounts.md#approving-with-a-security-key); the
// phone's own account keys still sign the answer. A cancelled check fails with the security-key-cancelled code.
func (hisar *Hisar) ApproveApprovalWithSecurityKey(requestID string, isRemembered bool) error {
	if !hisar.IsMacApprovalAllowed() && !hisar.isServiceAccountApproval(requestID) {
		return errMacApprovalDisabled
	}
	if _, err := markSecurityKeyCancel(struct{}{}, app.ConfirmPhoneApprovalWithSecurityKey(hisar.service, requestID)); err != nil {
		return err
	}
	return app.AnswerPhoneApproval(hisar.service, requestID, true, isRemembered)
}

// DenyApproval needs no biometrics: denying never lets anything happen.
func (hisar *Hisar) DenyApproval(requestID string) error {
	return app.AnswerPhoneApproval(hisar.service, requestID, false, false)
}

// ReconnectEvents opens a new event stream at once; the app calls it on returning to the foreground, because a stream
// from before the phone suspended the app can be dead without either side knowing.
func (hisar *Hisar) ReconnectEvents() {
	app.ReconnectEventStream(hisar.service)
}
