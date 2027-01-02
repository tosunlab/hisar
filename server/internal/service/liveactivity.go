package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/server/internal/store"
)

// An iPhone shows a waiting approval as a Live Activity on its Lock Screen and in its Dynamic Island (docs/docs/security/phone-approvals.md).
// The server starts one through the relay for each request, at the push-to-start handle the phone registered, and ends
// it when the request is answered, withdrawn or expires, at the activity's own handle, which the phone sends once iOS
// started the activity. The relay writes the ActivityKit payload itself, from the request ID and expiry alone: neither
// the server nor Apple can read the request, and a server cannot make a phone show words of its own.

// maximumLiveActivitiesPerApproval bounds the activity handles one request keeps: one per phone of the account.
const maximumLiveActivitiesPerApproval = 16

// startApprovalLiveActivities starts the request's Live Activity on the account's iPhones that want approval pushes and
// registered a push-to-start handle, except the device that asked, after the response.
func (s *Service) startApprovalLiveActivities(accountID, exceptDeviceID, requestID string, expiresAt time.Time) {
	relayURL := s.currentSettings().Push.GetRelayURL()
	if relayURL == "" {
		return
	}
	s.runInBackground(func(ctx context.Context) {
		allTarget, err := s.store.ListPushTargets(ctx, accountID, string(apitypes.PushKindApproval), exceptDeviceID)
		if err != nil {
			return
		}
		for _, target := range allTarget {
			if target.WebPush != nil || target.LiveActivityHandle == "" {
				continue
			}
			push := apitypes.RelayLiveActivityRequest{Handle: target.LiveActivityHandle, Event: apitypes.LiveActivityStart, RequestID: requestID, ExpiresAt: expiresAt}
			if s.postLiveActivity(ctx, relayURL, push) == http.StatusGone {
				if err := s.store.ClearLiveActivityHandle(ctx, target.DeviceID, target.LiveActivityHandle); err != nil {
					log.Printf("push: forgetting a push-to-start handle that no longer delivers: %v", err)
				}
			}
		}
	})
}

// endApprovalLiveActivities ends the request's activities at each handle the phones sent, after the response.
func (s *Service) endApprovalLiveActivities(allHandle []string, requestID string, expiresAt time.Time) {
	relayURL := s.currentSettings().Push.GetRelayURL()
	if relayURL == "" || len(allHandle) == 0 {
		return
	}
	s.runInBackground(func(ctx context.Context) {
		for _, handle := range allHandle {
			s.postLiveActivity(ctx, relayURL, apitypes.RelayLiveActivityRequest{Handle: handle, Event: apitypes.LiveActivityEnd, RequestID: requestID, ExpiresAt: expiresAt})
		}
	})
}

// postLiveActivity sends one Live Activity push through the relay and returns its status, 0 when nothing answered.
// An older relay answers 404 or 405, and the phone then shows no activity.
func (s *Service) postLiveActivity(ctx context.Context, relayURL string, push apitypes.RelayLiveActivityRequest) int {
	body, err := json.Marshal(push)
	if err != nil {
		return 0
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, relayURL+"/v1/live-activity", bytes.NewReader(body))
	if err != nil {
		return 0
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.PushClient.Do(request)
	if err != nil {
		// The log names the event only, never the account, the request or the handle.
		log.Printf("push: live activity %s not sent: %v", push.Event, errors.Unwrap(err))
		return 0
	}
	response.Body.Close()
	return response.StatusCode
}

// SetApprovalLiveActivity keeps the relay handle of the activity a phone of the account shows for an open request, so
// the server can end it. A request that already closed answers 410, and the phone ends its activity itself.
func (s *Service) SetApprovalLiveActivity(actor Actor, requestID, handle string) error {
	if handle == "" || len(handle) > maximumPushHandleLength {
		return newError(KindInvalid, "invalid push handle")
	}
	relay := s.Approvals
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	now := relay.now()
	approval := relay.find(actor.AccountID, requestID, now)
	switch {
	case approval == nil:
		return ErrNotFound
	case approval.requesterDeviceID == actor.DeviceID:
		return newError(KindForbidden, "a device cannot show its own approval")
	case !approval.isOpen(now):
		return newError(KindGone, "the approval is no longer open")
	}
	if approval.liveActivityHandles == nil {
		approval.liveActivityHandles = map[string]string{}
	}
	if _, isKnown := approval.liveActivityHandles[actor.DeviceID]; !isKnown && len(approval.liveActivityHandles) >= maximumLiveActivitiesPerApproval {
		return newError(KindTooManyRequests, "too many live activities for this approval")
	}
	approval.liveActivityHandles[actor.DeviceID] = handle
	return nil
}

// takeLiveActivityHandles returns the handles of a request that closed and forgets them, so each activity is ended
// once; the caller holds the relay's mutex.
func (approval *storedApproval) takeLiveActivityHandles() []string {
	allHandle := make([]string, 0, len(approval.liveActivityHandles))
	for _, handle := range approval.liveActivityHandles {
		allHandle = append(allHandle, handle)
	}
	approval.liveActivityHandles = nil
	return allHandle
}

// EndExpiredLiveActivities ends the activities of requests that expired without an answer; the API server calls it
// every second, so an activity ends with its countdown.
func (s *Service) EndExpiredLiveActivities() {
	type closedApproval struct {
		requestID string
		expiresAt time.Time
		allHandle []string
	}
	relay := s.Approvals
	relay.mutex.Lock()
	now := relay.now()
	var allClosed []closedApproval
	for _, approvals := range relay.approvalsByAccount {
		for _, approval := range approvals {
			if len(approval.liveActivityHandles) > 0 && !approval.isOpen(now) {
				allClosed = append(allClosed, closedApproval{approval.requestID, approval.expiresAt, approval.takeLiveActivityHandles()})
			}
		}
	}
	relay.mutex.Unlock()
	for _, closed := range allClosed {
		s.endApprovalLiveActivities(closed.allHandle, closed.requestID, closed.expiresAt)
	}
}

// parseLiveActivityHandle checks the push-to-start handle of a registration: only an iPhone's, with its push handle.
func parseLiveActivityHandle(registration *apitypes.PushRegistration, target *store.PushTarget) error {
	if registration.LiveActivityHandle == "" {
		return nil
	}
	if target.WebPush != nil || len(registration.LiveActivityHandle) > maximumPushHandleLength {
		return newError(KindInvalid, "invalid live activity handle")
	}
	target.LiveActivityHandle = registration.LiveActivityHandle
	return nil
}
