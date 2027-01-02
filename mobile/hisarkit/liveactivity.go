package hisarkit

import "github.com/tryhisar/hisar/core/app"

// SetLiveActivityStartToken takes the iPhone's ActivityKit push-to-start token, hex, with the APNs platform ("apns" or
// "apns-sandbox"), and registers its relay handle so the server can start an approval's Live Activity while Hisar is
// closed. Call it off the main thread: it reaches the server and the push relay.
func (hisar *Hisar) SetLiveActivityStartToken(platform, token string) error {
	return app.SetLiveActivityStartToken(hisar.service, platform, token)
}

// SetApprovalLiveActivityToken takes the push token of the Live Activity the iPhone shows for a request, hex, and gives
// its relay handle to the server, which ends the activity when the request closes. It fails with "the request is no
// longer waiting" when the request already closed, and the phone then ends the activity itself. It works while Hisar is
// locked; call it off the main thread.
func (hisar *Hisar) SetApprovalLiveActivityToken(requestID, platform, token string) error {
	return app.SetApprovalLiveActivityToken(hisar.service, requestID, platform, token)
}

// IsLiveActivityEnabled reports whether the iPhone shows waiting approvals on its Lock Screen; on by default.
func (hisar *Hisar) IsLiveActivityEnabled() bool {
	return app.IsLiveActivityEnabled(hisar.service)
}

// SetLiveActivityEnabled turns the Lock Screen's waiting approvals on or off, a device preference kept on sign-out.
// Call it off the main thread: it registers again with the server.
func (hisar *Hisar) SetLiveActivityEnabled(isEnabled bool) error {
	return app.SetLiveActivityEnabled(hisar.service, isEnabled)
}
