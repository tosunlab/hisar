package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/approval"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/server/internal/service"
)

func (relay *fakePushRelay) recordLiveActivity(writer http.ResponseWriter, request *http.Request) {
	var push apitypes.RelayLiveActivityRequest
	if json.NewDecoder(request.Body).Decode(&push) != nil {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}
	relay.mutex.Lock()
	relay.allLiveActivity = append(relay.allLiveActivity, push)
	isGone := relay.gone[push.Handle]
	relay.mutex.Unlock()
	if isGone {
		writer.WriteHeader(http.StatusGone)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (relay *fakePushRelay) takeAllLiveActivity(server *Server) []apitypes.RelayLiveActivityRequest {
	server.WaitForBackgroundWork()
	relay.mutex.Lock()
	defer relay.mutex.Unlock()
	allPush := relay.allLiveActivity
	relay.allLiveActivity = nil
	return allPush
}

// A Mac's approval request starts its Live Activity on the account's iPhone through the push-to-start handle, and the
// request's end (withdrawn, answered or expired) ends it at the activity's own handle. The server sends the request ID
// and expiry alone.
func TestApprovalLiveActivityStartsAndEndsWithTheRequest(t *testing.T) {
	relay := startFakePushRelay(t)
	environment := map[string]string{"HISAR_PUSH_RELAY_URL": relay.server.URL}
	baseURL, server, _ := setupServerWithConfig(t, Config{Config: service.Config{PublicURL: "https://hisar.test"}, Environment: func(name string) string { return environment[name] }})
	ctx := context.Background()
	invite := requireValue[*apitypes.InviteResponse](t)(server.CreateInvite(ctx, "dev@example.com", apitypes.RoleAdmin, nil))
	password := []byte("dev password")
	mac, secretKey, err := session.SignUp(ctx, apiclient.New(baseURL), invite.Token, "dev@example.com", "Dev", password, apitypes.DeviceInfo{Name: "MacBook Pro", Platform: "darwin/desktop"})
	if err != nil {
		t.Fatal(err)
	}
	phone, err := session.LogIn(ctx, apiclient.New(baseURL), "dev@example.com", password, secretKey, apitypes.DeviceInfo{Name: "Hisar on iPhone", Platform: "ios/mobile"})
	if err != nil {
		t.Fatal(err)
	}
	android, err := session.LogIn(ctx, apiclient.New(baseURL), "dev@example.com", password, secretKey, apitypes.DeviceInfo{Name: "Pixel", Platform: "android/mobile"})
	if err != nil {
		t.Fatal(err)
	}
	relay.takeAll(server)

	if config := requireValue[apitypes.PushConfig](t)(phone.Client.GetPushConfig(ctx)); !config.AcceptsLiveActivity {
		t.Fatalf("push config = %+v", config)
	}
	webPush := &apitypes.WebPushSubscription{Endpoint: "https://push.example/abc", P256DH: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", Auth: "BTBZMqHH6r4Tts7J_aSIgg"}
	expectStatus(t, "an Android phone's push-to-start handle", android.Client.SetDevicePush(ctx, apitypes.PushRegistration{WebPush: webPush, AllKind: []apitypes.PushKind{apitypes.PushKindApproval}, LiveActivityHandle: "start-handle"}), http.StatusBadRequest)
	if err := phone.Client.SetDevicePush(ctx, apitypes.PushRegistration{Handle: "phone-handle", LiveActivityHandle: "start-handle", AllKind: []apitypes.PushKind{apitypes.PushKindApproval}}); err != nil {
		t.Fatal(err)
	}

	macDeviceID := findOwnDeviceID(t, mac)
	postRequest := func() approval.Request {
		t.Helper()
		request := approval.NewRequest(macDeviceID, "MacBook Pro", approval.Description{Kind: approval.KindSSH, AppName: "Terminal", Purpose: "push to git.tryhisar.com"}, time.Now(), approval.MaximumLifetime)
		sealedRequest := requireValue[[]byte](t)(approval.SealRequest(mac.Keyset, mac.AccountID, request))
		if err := mac.Client.CreateApproval(ctx, &apitypes.CreateApprovalRequest{RequestID: request.RequestID, SealedRequest: sealedRequest, ExpiresAt: request.ExpiresAt}); err != nil {
			t.Fatal(err)
		}
		return request
	}
	expectEnd := func(what, requestID string) {
		t.Helper()
		allPush := relay.takeAllLiveActivity(server)
		if len(allPush) != 1 || allPush[0].Handle != "activity-handle" || allPush[0].Event != apitypes.LiveActivityEnd || allPush[0].RequestID != requestID {
			t.Fatalf("live activity pushes after %s = %+v", what, allPush)
		}
	}

	// Withdrawn by the Mac.
	request := postRequest()
	allStart := relay.takeAllLiveActivity(server)
	if len(allStart) != 1 || allStart[0].Handle != "start-handle" || allStart[0].Event != apitypes.LiveActivityStart ||
		allStart[0].RequestID != request.RequestID || allStart[0].ExpiresAt.Sub(request.ExpiresAt).Abs() > time.Millisecond {
		t.Fatalf("live activity pushes after a request = %+v", allStart)
	}
	expectStatus(t, "the Mac naming an activity for its own request", mac.Client.SetApprovalLiveActivity(ctx, request.RequestID, "mac-handle"), http.StatusForbidden)
	expectStatus(t, "an unknown request", phone.Client.SetApprovalLiveActivity(ctx, "00000000000000000000000000000000", "activity-handle"), http.StatusNotFound)
	expectStatus(t, "an empty handle", phone.Client.SetApprovalLiveActivity(ctx, request.RequestID, ""), http.StatusBadRequest)
	if err := phone.Client.SetApprovalLiveActivity(ctx, request.RequestID, "activity-handle"); err != nil {
		t.Fatal(err)
	}
	if err := mac.Client.ResolveApproval(ctx, request.RequestID); err != nil {
		t.Fatal(err)
	}
	expectEnd("the Mac withdrew it", request.RequestID)
	expectStatus(t, "a closed request", phone.Client.SetApprovalLiveActivity(ctx, request.RequestID, "activity-handle"), http.StatusGone)

	// Answered on a phone.
	request = postRequest()
	relay.takeAllLiveActivity(server)
	if err := phone.Client.SetApprovalLiveActivity(ctx, request.RequestID, "activity-handle"); err != nil {
		t.Fatal(err)
	}
	if err := phone.Client.AnswerApproval(ctx, request.RequestID, []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	expectEnd("the phone answered it", request.RequestID)

	// Expired.
	request = postRequest()
	relay.takeAllLiveActivity(server)
	if err := phone.Client.SetApprovalLiveActivity(ctx, request.RequestID, "activity-handle"); err != nil {
		t.Fatal(err)
	}
	server.service.EndExpiredLiveActivities()
	if allPush := relay.takeAllLiveActivity(server); len(allPush) != 0 {
		t.Fatalf("an open request's activity ended: %+v", allPush)
	}
	server.service.Approvals.SetClock(func() time.Time { return request.ExpiresAt.Add(time.Second) })
	server.service.EndExpiredLiveActivities()
	expectEnd("it expired", request.RequestID)
	server.service.EndExpiredLiveActivities()
	if allPush := relay.takeAllLiveActivity(server); len(allPush) != 0 {
		t.Fatalf("an activity ended twice: %+v", allPush)
	}
	server.service.Approvals.SetClock(time.Now)

	// A push-to-start token APNs no longer knows is forgotten, and the approval alert still goes out.
	relay.mutex.Lock()
	relay.gone["start-handle"] = true
	relay.mutex.Unlock()
	postRequest()
	if allPush := relay.takeAllLiveActivity(server); len(allPush) != 1 {
		t.Fatalf("live activity pushes to a handle the relay forgot = %+v", allPush)
	}
	postRequest()
	if allPush := relay.takeAllLiveActivity(server); len(allPush) != 0 {
		t.Fatalf("the server kept starting activities at a handle the relay answered 410 for: %+v", allPush)
	}
	if allPush := relay.takeAll(server); len(allPush) == 0 || allPush[len(allPush)-1].Handle != "phone-handle" {
		t.Fatalf("approval alerts after the push-to-start handle went = %+v", allPush)
	}
}
