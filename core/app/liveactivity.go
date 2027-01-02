package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/localstate"
)

// An iPhone shows each waiting approval as a Live Activity (docs/docs/security/phone-approvals.md). Its push-to-start token goes to the push
// relay for a handle, as its APNs token does, and the handle to the server with the rest of the push registration; each
// activity's own token goes the same way, for the request it shows, so the server can end it. Package functions, not
// methods: only the phones call them, and the desktop UI binds every method of Service.

// ErrLiveActivityRequestClosed means the request an activity shows is no longer open on the server: answered,
// withdrawn or expired. The phone then ends the activity itself.
var ErrLiveActivityRequestClosed = errors.New("the request is no longer waiting")

// SetLiveActivityStartToken takes the iPhone's ActivityKit push-to-start token, hex, and registers its relay handle
// with the server, so the server can start an approval's Live Activity while Hisar is closed. platform is the APNs
// token's ("apns" or "apns-sandbox"). Call it off the main thread.
func SetLiveActivityStartToken(s *Service, platform, token string) error {
	if platform != string(apitypes.PushPlatformAPNs) && platform != string(apitypes.PushPlatformAPNsSandbox) {
		return fmt.Errorf("unknown push platform %q", platform)
	}
	s.mutex.Lock()
	s.liveActivityToken = token
	if s.pushPlatform == "" {
		s.pushPlatform = apitypes.PushPlatform(platform)
	}
	s.mutex.Unlock()
	return s.registerPush()
}

// IsLiveActivityEnabled reports whether this iPhone shows waiting approvals on its Lock Screen; on by default.
func IsLiveActivityEnabled(s *Service) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return !s.state.IsLiveActivityDisabled
}

// SetLiveActivityEnabled turns the Lock Screen's approvals on or off for this iPhone, a device preference kept on sign
// out. Turned off, the phone registers no push-to-start handle, so the server starts no activity on it.
func SetLiveActivityEnabled(s *Service, isEnabled bool) error {
	s.mutex.Lock()
	s.state.IsLiveActivityDisabled = !isEnabled
	err := s.state.Save()
	s.mutex.Unlock()
	if err != nil {
		return err
	}
	return s.registerPush()
}

// SetApprovalLiveActivityToken takes the push token of the Live Activity this iPhone shows for a request, hex, and
// gives its relay handle to the server, which ends the activity when the request closes. It works while Hisar is
// locked: iOS wakes the app for the token of an activity a push started. ErrLiveActivityRequestClosed means the request
// already closed. Call it off the main thread.
func SetApprovalLiveActivityToken(s *Service, requestID, platform, token string) error {
	if !approval.IsValidRequestID(requestID) {
		return ErrLiveActivityRequestClosed
	}
	if platform != string(apitypes.PushPlatformAPNs) && platform != string(apitypes.PushPlatformAPNsSandbox) {
		return fmt.Errorf("unknown push platform %q", platform)
	}
	s.mutex.Lock()
	isLoggedIn, server, sessionToken := s.state.IsLoggedIn(), s.state.Server, s.state.Token
	s.mutex.Unlock()
	if !isLoggedIn {
		return ErrLiveActivityRequestClosed
	}
	ctx, cancel := context.WithTimeout(context.Background(), pushRequestTimeout)
	defer cancel()
	client := s.createClient(server)
	client.Token = sessionToken
	config, err := client.GetPushConfig(ctx)
	if err != nil {
		return fmt.Errorf("Hisar could not reach the server: %w", err)
	}
	if config.RelayURL == "" || !config.AcceptsLiveActivity {
		return nil
	}
	handle, err := s.registerWithRelay(ctx, config.RelayURL, apitypes.PushPlatform(platform), token)
	if err != nil {
		return fmt.Errorf("Hisar could not reach the notification service: %w", err)
	}
	err = client.SetApprovalLiveActivity(ctx, requestID, handle)
	if apiclient.IsStatus(err, http.StatusNotFound) || apiclient.IsStatus(err, http.StatusGone) {
		return ErrLiveActivityRequestClosed
	}
	return err
}

// findLiveActivityHandle returns the relay handle of the push-to-start token for the registration, asking the relay
// only when the token or the relay changed, and records it in registration; empty without a token or when the server
// does not take one.
func (s *Service) findLiveActivityHandle(ctx context.Context, config apitypes.PushConfig, registration *localstate.PushRegistration, platform apitypes.PushPlatform, token string) (string, error) {
	if token == "" || !config.AcceptsLiveActivity {
		return "", nil
	}
	tokenHash := hashPushToken(platform, token)
	if registration.RelayURL == config.RelayURL && registration.LiveActivityTokenHash == tokenHash && registration.LiveActivityHandle != "" {
		return registration.LiveActivityHandle, nil
	}
	handle, err := s.registerWithRelay(ctx, config.RelayURL, platform, token)
	if err != nil {
		return "", err
	}
	registration.LiveActivityTokenHash, registration.LiveActivityHandle = tokenHash, handle
	return handle, nil
}
