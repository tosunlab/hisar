package pushrelay

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
)

func sendLiveActivity(t *testing.T, relay *Relay, push apitypes.RelayLiveActivityRequest) int {
	t.Helper()
	body, _ := json.Marshal(push)
	recorder := httptest.NewRecorder()
	relay.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/live-activity", bytes.NewReader(body)))
	return recorder.Code
}

const testRequestID = "0123456789abcdef0123456789abcdef"

// A Live Activity push goes to the app's liveactivity topic with the liveactivity push type, and its payload is the
// relay's own: the request ID, the expiry and the app's localized sentences, nothing a server wrote.
func TestLiveActivityPushStartsAndEndsTheApprovalsActivity(t *testing.T) {
	fake := newFakeAPNs(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	sender := NewAPNsSender(APNsConfig{Topic: "com.tryhisar.hisar", Key: key, BaseURL: fake.server.URL, SandboxBaseURL: fake.server.URL + "/sandbox", Now: func() time.Time { return now }})
	relay := NewRelay(newTestSealer(t), map[apitypes.PushPlatform]Sender{apitypes.PushPlatformAPNs: sender, apitypes.PushPlatformAPNsSandbox: sender})
	relay.now = func() time.Time { return now }
	expiresAt := now.Add(2 * time.Minute).Add(500 * time.Millisecond)

	startHandle := register(t, relay, apitypes.PushPlatformAPNs, "push-to-start-token")
	if code := sendLiveActivity(t, relay, apitypes.RelayLiveActivityRequest{Handle: startHandle, Event: apitypes.LiveActivityStart, RequestID: testRequestID, ExpiresAt: expiresAt}); code != http.StatusNoContent {
		t.Fatalf("start answered %d", code)
	}
	request := fake.allRequest[0]
	if request.URL.Path != "/3/device/push-to-start-token" || request.Header.Get("apns-topic") != "com.tryhisar.hisar.push-type.liveactivity" ||
		request.Header.Get("apns-push-type") != "liveactivity" || request.Header.Get("apns-priority") != "10" ||
		request.Header.Get("apns-expiration") != "1798891320" {
		t.Fatalf("start request = %s %v", request.URL.Path, request.Header)
	}
	want := `{"aps":{"alert":{"body":{"loc-key":"liveactivity.approval.body"},"title":{"loc-key":"liveactivity.approval.title"}},` +
		`"attributes":{"requestId":"0123456789abcdef0123456789abcdef"},"attributes-type":"ApprovalActivityAttributes",` +
		`"content-state":{"expiresAt":1798891320.5},"event":"start","input-push-token":1,"stale-date":1798891320,"timestamp":1798891200}}`
	if got := string(fake.allBody[0]); got != want {
		t.Fatalf("start payload = %s", got)
	}

	activityHandle := register(t, relay, apitypes.PushPlatformAPNsSandbox, "activity-token")
	if code := sendLiveActivity(t, relay, apitypes.RelayLiveActivityRequest{Handle: activityHandle, Event: apitypes.LiveActivityEnd, RequestID: testRequestID, ExpiresAt: expiresAt}); code != http.StatusNoContent {
		t.Fatalf("end answered %d", code)
	}
	request = fake.allRequest[1]
	if request.URL.Path != "/sandbox/3/device/activity-token" || request.Header.Get("apns-push-type") != "liveactivity" || request.Header.Get("apns-expiration") != "1798894800" {
		t.Fatalf("end request = %s %v", request.URL.Path, request.Header)
	}
	want = `{"aps":{"content-state":{"expiresAt":1798891320.5},"dismissal-date":1798891205,"event":"end","timestamp":1798891200}}`
	if got := string(fake.allBody[1]); got != want {
		t.Fatalf("end payload = %s", got)
	}
}

func TestLiveActivityPushRefusesWhatIsNotAnApprovalsActivity(t *testing.T) {
	fake := newFakeAPNs(t)
	fake.unknownPath = "/3/device/removed"
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	relay := NewRelay(newTestSealer(t), map[apitypes.PushPlatform]Sender{apitypes.PushPlatformAPNs: NewAPNsSender(APNsConfig{Key: key, BaseURL: fake.server.URL})})
	handle := register(t, relay, apitypes.PushPlatformAPNs, "token")
	expiresAt := time.Now().Add(2 * time.Minute)

	for name, push := range map[string]apitypes.RelayLiveActivityRequest{
		"an unknown event":             {Handle: handle, Event: "update", RequestID: testRequestID, ExpiresAt: expiresAt},
		"a request ID that is not one": {Handle: handle, Event: apitypes.LiveActivityStart, RequestID: "MacBook Pro", ExpiresAt: expiresAt},
		"an expired start":             {Handle: handle, Event: apitypes.LiveActivityStart, RequestID: testRequestID, ExpiresAt: time.Now().Add(-time.Second)},
		"a start lasting an hour":      {Handle: handle, Event: apitypes.LiveActivityStart, RequestID: testRequestID, ExpiresAt: time.Now().Add(time.Hour)},
		"a made-up handle":             {Handle: "not-a-handle", Event: apitypes.LiveActivityEnd, RequestID: testRequestID, ExpiresAt: expiresAt},
	} {
		if code := sendLiveActivity(t, relay, push); code != http.StatusBadRequest {
			t.Errorf("%s answered %d", name, code)
		}
	}
	body := `{"handle":"` + handle + `","event":"start","requestId":"` + testRequestID + `","expiresAt":"` + expiresAt.Format(time.RFC3339) + `","contentState":{"title":"Pay now"}}`
	recorder := httptest.NewRecorder()
	relay.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/live-activity", strings.NewReader(body)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("a push with words of its own answered %d", recorder.Code)
	}
	if code := sendLiveActivity(t, relay, apitypes.RelayLiveActivityRequest{Handle: register(t, relay, apitypes.PushPlatformAPNs, "removed"), Event: apitypes.LiveActivityEnd, RequestID: testRequestID, ExpiresAt: expiresAt}); code != http.StatusGone {
		t.Fatalf("an unregistered token answered %d", code)
	}
	if len(fake.allRequest) != 1 {
		t.Fatalf("APNs got %d requests", len(fake.allRequest))
	}
}

// Every request an account can have open starts its activity, and each ends, however fast they come; the approval
// alert's own limit does not apply to them.
func TestLiveActivityPushesAreNotDroppedForABurstOfRequests(t *testing.T) {
	fake := newFakeAPNs(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	relay := NewRelay(newTestSealer(t), map[apitypes.PushPlatform]Sender{apitypes.PushPlatformAPNs: NewAPNsSender(APNsConfig{Key: key, BaseURL: fake.server.URL})})
	startHandle := register(t, relay, apitypes.PushPlatformAPNs, "push-to-start")
	expiresAt := time.Now().Add(2 * time.Minute)
	const openRequestCount = 20
	for index := range openRequestCount {
		pushThrough(t, relay, startHandle, apitypes.PushKindApproval)
		if code := sendLiveActivity(t, relay, apitypes.RelayLiveActivityRequest{Handle: startHandle, Event: apitypes.LiveActivityStart, RequestID: testRequestID, ExpiresAt: expiresAt}); code != http.StatusNoContent {
			t.Fatalf("start %d answered %d", index+1, code)
		}
		activityHandle := register(t, relay, apitypes.PushPlatformAPNs, "activity-"+strings.Repeat("a", index+1))
		if code := sendLiveActivity(t, relay, apitypes.RelayLiveActivityRequest{Handle: activityHandle, Event: apitypes.LiveActivityEnd, RequestID: testRequestID, ExpiresAt: expiresAt}); code != http.StatusNoContent {
			t.Fatalf("end %d answered %d", index+1, code)
		}
	}
}
