package app

import (
	"errors"
	"strings"
	"testing"
)

const liveActivityTestRequestID = "0123456789abcdef0123456789abcdef"

func (server *fakeAPIServer) setAcceptsLiveActivity(isAccepted bool) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.acceptsLiveActivity = isAccepted
}

// The push-to-start token reaches the server only as a relay handle, only for a server that takes it, and only while
// approval pushes and the Lock Screen setting are on.
func TestLiveActivityStartTokenRegistersItsRelayHandleWithTheServer(t *testing.T) {
	fixture := createUnlockedTestService(t)
	relay := startFakeRelayForApp(t)
	fixture.apiServer.pushRelayURL = relay.server.URL
	if err := fixture.service.SetPushToken("apns", "device-token"); err != nil {
		t.Fatal(err)
	}

	if err := SetLiveActivityStartToken(fixture.service, "apns", "start-token"); err != nil {
		t.Fatal(err)
	}
	if registration := fixture.apiServer.getPushRegistration(); registration.LiveActivityHandle != "" || relay.registeredCount() != 1 {
		t.Fatalf("a server older than Live Activities got %+v, relay asked %d times", registration, relay.registeredCount())
	}

	fixture.apiServer.setAcceptsLiveActivity(true)
	if err := SetLiveActivityStartToken(fixture.service, "apns", "start-token"); err != nil {
		t.Fatal(err)
	}
	if registration := fixture.apiServer.getPushRegistration(); registration.Handle != "handle-1" || registration.LiveActivityHandle != "handle-2" {
		t.Fatalf("registration = %+v", registration)
	}
	if strings.Contains(string(mustReadFile(t, fixture.service.config.StatePath)), "start-token") {
		t.Fatal("state.json holds the push-to-start token itself")
	}
	if err := fixture.service.SetPushKindEnabled("sharing", false); err != nil {
		t.Fatal(err)
	}
	if relay.registeredCount() != 2 {
		t.Fatalf("the relay was asked %d times for two tokens", relay.registeredCount())
	}

	if !IsLiveActivityEnabled(fixture.service) {
		t.Fatal("the Lock Screen setting starts off")
	}
	if err := SetLiveActivityEnabled(fixture.service, false); err != nil {
		t.Fatal(err)
	}
	if registration := fixture.apiServer.getPushRegistration(); registration.Handle != "handle-1" || registration.LiveActivityHandle != "" {
		t.Fatalf("with the setting off = %+v", registration)
	}
	if IsLiveActivityEnabled(fixture.service) {
		t.Fatal("the setting did not stay off")
	}
	if err := SetLiveActivityEnabled(fixture.service, true); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.SetPushKindEnabled("approval", false); err != nil {
		t.Fatal(err)
	}
	if registration := fixture.apiServer.getPushRegistration(); registration.LiveActivityHandle != "" {
		t.Fatalf("with approval pushes off = %+v", registration)
	}
	if err := fixture.service.SetPushKindEnabled("approval", true); err != nil {
		t.Fatal(err)
	}
	if registration := fixture.apiServer.getPushRegistration(); registration.LiveActivityHandle != "handle-2" || relay.registeredCount() != 2 {
		t.Fatalf("turned on again = %+v, relay asked %d times", registration, relay.registeredCount())
	}
}

func TestApprovalLiveActivityTokenGivesTheServerItsHandle(t *testing.T) {
	fixture := createUnlockedTestService(t)
	relay := startFakeRelayForApp(t)
	fixture.apiServer.pushRelayURL = relay.server.URL
	fixture.apiServer.setAcceptsLiveActivity(true)

	if err := SetApprovalLiveActivityToken(fixture.service, liveActivityTestRequestID, "apns", "activity-token"); err != nil {
		t.Fatal(err)
	}
	fixture.apiServer.mutex.Lock()
	handle := fixture.apiServer.liveActivityHandles[liveActivityTestRequestID]
	fixture.apiServer.closedLiveActivityRequestIDs = map[string]bool{liveActivityTestRequestID: true}
	fixture.apiServer.mutex.Unlock()
	if handle != "handle-1" {
		t.Fatalf("the server got handle %q", handle)
	}

	if err := SetApprovalLiveActivityToken(fixture.service, liveActivityTestRequestID, "apns", "activity-token"); !errors.Is(err, ErrLiveActivityRequestClosed) {
		t.Fatalf("a closed request answered %v", err)
	}
	if err := SetApprovalLiveActivityToken(fixture.service, "preview-ssh", "apns", "activity-token"); !errors.Is(err, ErrLiveActivityRequestClosed) {
		t.Fatalf("a made-up request ID answered %v", err)
	}
}
