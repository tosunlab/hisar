import XCTest
@testable import Hisar

/// FakeApprovalActivityCenter stands in for ActivityKit: it keeps the running activities and hands out the token
/// observers, so a test can play iOS giving tokens.
@MainActor
final class FakeApprovalActivityCenter: ApprovalActivityCenter {
    var allState: [String: ApprovalActivityAttributes.ContentState] = [:]
    var allStartedRequestID: [String] = []
    var allEndedRequestID: [String] = []
    var isRefused = false
    var startToken: (@MainActor (String) -> Void)?
    var activityToken: (@MainActor (String, String) -> Void)?

    func start(requestID: String, state: ApprovalActivityAttributes.ContentState) throws {
        if isRefused { throw NSError(domain: "ActivityKit", code: 1) }
        allStartedRequestID.append(requestID)
        allState[requestID] = state
    }

    func update(requestID: String, state: ApprovalActivityAttributes.ContentState) {
        allState[requestID] = state
    }

    func end(requestID: String) {
        allEndedRequestID.append(requestID)
        allState.removeValue(forKey: requestID)
    }

    func observeTokens(startToken: @escaping @MainActor (String) -> Void, activityToken: @escaping @MainActor (String, String) -> Void) {
        self.startToken = startToken
        self.activityToken = activityToken
    }
}

@MainActor
final class ApprovalActivityTests: XCTestCase {
    private var backend: FakeBackend!
    private var center: FakeApprovalActivityCenter!
    private var isPreviewShown = true
    private let currentDate = Date(timeIntervalSince1970: 1_800_000_000)
    private let requestID = "0123456789abcdef0123456789abcdef"

    override func setUp() async throws {
        backend = FakeBackend()
        center = FakeApprovalActivityCenter()
        isPreviewShown = true
    }

    private func createApproval(requestID: String? = nil, kind: String = PhoneApproval.kindSSH) -> PhoneApproval {
        PhoneApproval(
            requestID: requestID ?? self.requestID, requesterDeviceName: "Alper's MacBook Pro",
            expiresAt: ISO8601DateFormatter().string(from: currentDate.addingTimeInterval(90)), kind: kind, appName: "Terminal",
            purpose: "push to git.tryhisar.com", host: "git.tryhisar.com:22", keyName: "hisar gitlab"
        )
    }

    private func createModel(isUnlocked: Bool = true, allApproval: [PhoneApproval] = []) async -> AppModel {
        backend.seedSignedIn(state: isUnlocked ? VaultStatus.stateUnlocked : VaultStatus.stateLocked)
        backend.allPendingApproval = allApproval
        let model = AppModel(
            credentialIdentityStore: FakeCredentialIdentityStore(), getCurrentDate: { [unowned self] in currentDate },
            approvalActivityCenter: center, isLiveActivityPreviewShown: { [unowned self] in await MainActor.run { self.isPreviewShown } }
        )
        await model.start { self.backend }?.value
        return model
    }

    // MARK: Content

    func testContentCarriesTheCardsSentencesOnlyWhilePreviewsShow() {
        let approval = createApproval()
        let shown = ApprovalActivityContent.makeState(approval: approval, isDetailShown: true)
        XCTAssertEqual(shown.expiresAt, currentDate.addingTimeInterval(90).timeIntervalSince1970)
        XCTAssertEqual(shown.kind, PhoneApproval.kindSSH)
        XCTAssertEqual(shown.title, "Alper's MacBook Pro is asking to use “hisar gitlab”")
        XCTAssertEqual(shown.summary, "Terminal wants to push to git.tryhisar.com")
        XCTAssertEqual(ApprovalActivityText(state: shown, isExpired: false), ApprovalActivityText.make(title: shown.title, summary: shown.summary, systemImage: "key.horizontal"))

        let hidden = ApprovalActivityContent.makeState(approval: approval, isDetailShown: false)
        XCTAssertEqual(hidden, ApprovalActivityAttributes.ContentState(expiresAt: shown.expiresAt))
        let text = ApprovalActivityText(state: hidden, isExpired: false)
        XCTAssertEqual(text.title, "Approval requested")
        XCTAssertEqual(text.summary, "Open Hisar to see what is asking.")
        XCTAssertEqual(text.systemImage, "checkmark.shield")
        XCTAssertEqual(ApprovalActivityText(state: shown, isExpired: true).summary, "This request expired.")
    }

    func testServiceAccountContentNamesTheServiceAccount() {
        var approval = createApproval(kind: PhoneApproval.kindServiceAccount)
        approval.requesterDeviceName = "GitHub deploy"
        let state = ApprovalActivityContent.makeState(approval: approval, isDetailShown: true)
        XCTAssertEqual(state.title, "Service account “GitHub deploy” is asking to sign in")
        XCTAssertEqual(state.summary, "GitHub deploy wants to sign in and read secrets")
        XCTAssertEqual(ApprovalActivityText(state: state, isExpired: false).systemImage, "server.rack")
    }

    // The relay's push-to-start carries only the expiry and the request ID (server/internal/pushrelay/apns.go).
    func testDecodesWhatAPushToStartCarries() throws {
        let state = try JSONDecoder().decode(ApprovalActivityAttributes.ContentState.self, from: Data(#"{"expiresAt":1798891320.5}"#.utf8))
        XCTAssertEqual(state, ApprovalActivityAttributes.ContentState(expiresAt: 1_798_891_320.5))
        XCTAssertEqual(state.expiryDate, Date(timeIntervalSince1970: 1_798_891_320.5))
        XCTAssertFalse(state.isDetailShown)
        let attributes = try JSONDecoder().decode(ApprovalActivityAttributes.self, from: Data(#"{"requestId":"0123456789abcdef0123456789abcdef"}"#.utf8))
        XCTAssertEqual(attributes.requestID, requestID)
        let encoded = try JSONEncoder().encode(ApprovalActivityAttributes.ContentState(expiresAt: 1, kind: "ssh", title: "T", summary: "S"))
        let decoded = try JSONDecoder().decode(ApprovalActivityAttributes.ContentState.self, from: encoded)
        XCTAssertEqual(decoded, ApprovalActivityAttributes.ContentState(expiresAt: 1, kind: "ssh", title: "T", summary: "S"))
    }

    func testApproveLinkNamesOnlyTheRequest() throws {
        let url = ApprovalActivityLink.makeURL(requestID: requestID)
        XCTAssertEqual(url.absoluteString, "hisar://approval/0123456789abcdef0123456789abcdef")
        XCTAssertEqual(ApprovalActivityLink.parseRequestID(url), requestID)
        XCTAssertNil(ApprovalActivityLink.parseRequestID(try XCTUnwrap(URL(string: "hisar://invite/abc"))))
        XCTAssertNil(ApprovalActivityLink.parseRequestID(try XCTUnwrap(URL(string: "https://approval/0123"))))
        XCTAssertNil(ApprovalActivityLink.parseRequestID(try XCTUnwrap(URL(string: "hisar://approval/"))))
        XCTAssertNil(ApprovalActivityLink.parseRequestID(try XCTUnwrap(URL(string: "hisar://approval/..%2Fsettings"))))
    }

    // MARK: Keeping activities in step

    func testListingStartsUpdatesAndEndsActivities() async {
        let first = createApproval()
        let second = createApproval(requestID: "fedcba9876543210fedcba9876543210")
        let model = await createModel(allApproval: [first, second])
        await model.refreshPendingApproval()
        XCTAssertEqual(Set(center.allStartedRequestID), [first.requestID, second.requestID])
        XCTAssertEqual(center.allState[first.requestID]?.title, first.bannerTitle)

        isPreviewShown = false
        await model.refreshPendingApproval()
        XCTAssertEqual(center.allState[first.requestID], ApprovalActivityContent.makeState(approval: first, isDetailShown: false))
        XCTAssertEqual(center.allStartedRequestID.count, 2, "a listing started an activity twice")

        backend.allPendingApproval = [first]
        await model.refreshPendingApproval()
        XCTAssertEqual(center.allEndedRequestID, [second.requestID])

        model.handleApprovalEvent(name: PhoneApproval.eventResolved, requestID: first.requestID)
        XCTAssertEqual(center.allEndedRequestID, [second.requestID, first.requestID])
        XCTAssertTrue(center.allState.isEmpty)
    }

    // Locking clears the in-app list, but the request still waits on the Mac, so its Lock Screen activity stays.
    func testLockingKeepsTheActivityAndSigningOutEndsIt() async {
        let model = await createModel(allApproval: [createApproval()])
        await model.refreshPendingApproval()
        model.lock()
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        XCTAssertEqual(Array(center.allState.keys), [requestID])
        await model.signOut()
        XCTAssertTrue(center.allState.isEmpty)
    }

    func testTheSettingTurnsActivitiesOffAndOn() async {
        let model = await createModel(allApproval: [createApproval()])
        await model.refreshPendingApproval()
        XCTAssertTrue(model.liveActivities.isEnabled)

        await model.liveActivities.setEnabled(false)
        XCTAssertFalse(backend.isLiveActivityEnabledValue)
        XCTAssertFalse(model.liveActivities.isEnabled)
        XCTAssertTrue(center.allState.isEmpty)
        await model.refreshPendingApproval()
        XCTAssertEqual(center.allStartedRequestID, [requestID], "an activity started with the setting off")

        await model.liveActivities.setEnabled(true)
        await model.refreshPendingApproval()
        XCTAssertEqual(center.allStartedRequestID, [requestID, requestID])
    }

    func testTheSettingIsReadAtLaunch() async {
        backend.isLiveActivityEnabledValue = false
        let model = await createModel(allApproval: [createApproval()])
        await model.refreshPendingApproval()
        XCTAssertFalse(model.liveActivities.isEnabled)
        XCTAssertTrue(center.allStartedRequestID.isEmpty)
    }

    func testTokensFromIOSReachTheBackend() async {
        let model = await createModel()
        center.startToken?("a1b2")
        center.activityToken?(requestID, "c3d4")
        backend.closedLiveActivityRequestIDs = ["fedcba9876543210fedcba9876543210"]
        center.allState["fedcba9876543210fedcba9876543210"] = ApprovalActivityAttributes.ContentState(expiresAt: 1)
        center.activityToken?("fedcba9876543210fedcba9876543210", "e5f6")
        for _ in 0..<50 where center.allEndedRequestID.isEmpty || backend.allLiveActivityStartToken.isEmpty {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTAssertEqual(backend.allLiveActivityStartToken, ["apns-sandbox:a1b2"])
        XCTAssertEqual(backend.allApprovalLiveActivityToken, ["\(requestID):c3d4"])
        XCTAssertEqual(center.allEndedRequestID, ["fedcba9876543210fedcba9876543210"], "an activity of a closed request stayed")
        withExtendedLifetime(model) {}
    }

    // MARK: Approve and Deny

    func testApproveLinkOpensThatRequestsSheet() async {
        let other = createApproval(requestID: "fedcba9876543210fedcba9876543210")
        let model = await createModel(allApproval: [other, createApproval()])
        await model.refreshPendingApproval()
        model.openApprovalLink(requestID: requestID)
        await model.refreshPendingApproval()
        // openApprovalLink starts a listing of its own. When that one lists first but is still waiting for the Live
        // Activities to sync, the listing above ends as the older one without opening anything, and the sheet opens a
        // moment later when the other finishes.
        for _ in 0..<50 where model.presentedApproval == nil {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTAssertEqual(model.presentedApproval?.requestID, requestID)
        XCTAssertEqual(model.selectedTab, .approvals)
        XCTAssertFalse(backend.allCallName.contains("approveApproval"), "the link approved without Face ID")
    }

    func testApproveLinkWhileLockedOpensTheSheetAfterUnlocking() async {
        let model = await createModel(isUnlocked: false, allApproval: [createApproval()])
        model.openApprovalLink(requestID: requestID)
        XCTAssertNil(model.presentedApproval)
        let isUnlocked = await model.unlock(password: FakeBackend.password)
        XCTAssertTrue(isUnlocked)
        await model.refreshPendingApproval()
        XCTAssertEqual(model.presentedApproval?.requestID, requestID)
        XCTAssertEqual(model.selectedTab, .approvals)
    }

    func testApproveLinkForAClosedRequestSaysSo() async {
        let model = await createModel(allApproval: [])
        center.allState[requestID] = ApprovalActivityAttributes.ContentState(expiresAt: 1)
        model.openApprovalLink(requestID: requestID)
        await model.refreshPendingApproval()
        XCTAssertNil(model.presentedApproval)
        XCTAssertEqual(model.noticeMessage, "The request is no longer waiting")
        XCTAssertTrue(center.allState.isEmpty)
    }

    func testDenyFromTheActivityDeniesAtOnceWhileUnlocked() async {
        let model = await createModel(allApproval: [createApproval()])
        await model.refreshPendingApproval()
        let outcome = await model.denyFromLiveActivity(requestID: requestID)
        XCTAssertEqual(outcome, .denied)
        XCTAssertTrue(backend.allCallName.contains("denyApproval"))
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        XCTAssertTrue(center.allState.isEmpty)
    }

    func testDenyFromTheActivityWhileLockedDeniesAfterUnlocking() async {
        let model = await createModel(isUnlocked: false, allApproval: [createApproval()])
        let outcome = await model.denyFromLiveActivity(requestID: requestID)
        XCTAssertEqual(outcome, .needsApp)
        XCTAssertFalse(backend.allCallName.contains("denyApproval"))
        let isUnlocked = await model.unlock(password: FakeBackend.password)
        XCTAssertTrue(isUnlocked)
        await model.refreshPendingApproval()
        XCTAssertTrue(backend.allCallName.contains("denyApproval"))
        XCTAssertFalse(backend.allCallName.contains("approveApproval"))
        XCTAssertNil(model.pendingLiveActivityAction)
    }
}

private extension ApprovalActivityText {
    static func make(title: String, summary: String, systemImage: String) -> ApprovalActivityText {
        var text = ApprovalActivityText(state: ApprovalActivityAttributes.ContentState(expiresAt: 0), isExpired: false)
        text.title = title
        text.summary = summary
        text.systemImage = systemImage
        return text
    }
}
