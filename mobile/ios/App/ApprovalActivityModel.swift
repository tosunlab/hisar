import ActivityKit
import Foundation
import UserNotifications

/// ApprovalActivityCenter is the part of ActivityKit Hisar uses for approval Live Activities, so tests can stand in
/// for it. Activities are found by their request ID.
@MainActor
protocol ApprovalActivityCenter: AnyObject {
    /// allState is each running activity's content, by request ID.
    var allState: [String: ApprovalActivityAttributes.ContentState] { get }
    func start(requestID: String, state: ApprovalActivityAttributes.ContentState) throws
    func update(requestID: String, state: ApprovalActivityAttributes.ContentState)
    func end(requestID: String)
    /// observeTokens calls startToken with each push-to-start token and activityToken with each activity's own token,
    /// both hex, for as long as the app runs.
    func observeTokens(startToken: @escaping @MainActor (String) -> Void, activityToken: @escaping @MainActor (String, String) -> Void)
}

/// ApprovalActivityModel keeps the Lock Screen's Live Activities in step with the requests waiting for the user's
/// approval (docs/docs/security/phone-approvals.md). The server starts an activity by push when a request arrives, with only its countdown;
/// this model starts one itself when the app sees a request without one, writes the request's sentences into it when
/// iOS shows notification previews on the Lock Screen, ends it when the request closes, and hands iOS's tokens to the
/// backend so the server can start and end activities while Hisar is closed.
@MainActor
final class ApprovalActivityModel: ObservableObject {
    @Published private(set) var isEnabled = true
    @Published private(set) var errorMessage: String?

    private let center: ApprovalActivityCenter
    private let getBackend: @MainActor () -> VaultBackend?
    private let pushPlatform: String
    /// isPreviewShown reports whether iOS shows Hisar's notification previews on the Lock Screen (Show Previews: Always).
    private let isPreviewShown: @Sendable () async -> Bool
    private var isObserving = false

    init(
        center: ApprovalActivityCenter, getBackend: @escaping @MainActor () -> VaultBackend?,
        pushPlatform: String = PushNotificationsModel.currentPushPlatform,
        isPreviewShown: @escaping @Sendable () async -> Bool = ApprovalActivityModel.isSystemPreviewShown
    ) {
        self.center = center
        self.getBackend = getBackend
        self.pushPlatform = pushPlatform
        self.isPreviewShown = isPreviewShown
    }

    nonisolated static func isSystemPreviewShown() async -> Bool {
        await UNUserNotificationCenter.current().notificationSettings().showPreviewsSetting == .always
    }

    /// start reads the setting and begins passing iOS's tokens to the backend, once the backend exists.
    func start() {
        guard let backend = getBackend() else { return }
        isEnabled = backend.isLiveActivityEnabled()
        guard !isObserving else { return }
        isObserving = true
        center.observeTokens(
            startToken: { [weak self] token in self?.registerStartToken(token) },
            activityToken: { [weak self] requestID, token in self?.registerActivityToken(requestID: requestID, token: token) }
        )
    }

    /// setEnabled turns "Show waiting approvals on the Lock Screen" on or off; off ends every activity now, and the
    /// server stops starting them.
    func setEnabled(_ isEnabled: Bool) async {
        guard let backend = getBackend() else { return }
        do {
            try await runInBackground { try backend.setLiveActivityEnabled(isEnabled) }
            errorMessage = nil
        } catch {
            errorMessage = (error as? BackendError)?.message ?? error.localizedDescription
        }
        self.isEnabled = backend.isLiveActivityEnabled()
        if !self.isEnabled { endAll() }
    }

    /// sync makes the activities match a complete listing of the open requests: each request has one, with its sentences
    /// only while previews are shown, and an activity whose request is not listed any more ends.
    func sync(allPending: [PhoneApproval]) async {
        guard isEnabled else { return endAll() }
        let isDetailShown = await isPreviewShown()
        let allRunning = center.allState
        for approval in allPending {
            let state = ApprovalActivityContent.makeState(approval: approval, isDetailShown: isDetailShown)
            if let running = allRunning[approval.requestID] {
                if running != state { center.update(requestID: approval.requestID, state: state) }
            } else {
                do {
                    try center.start(requestID: approval.requestID, state: state)
                } catch {
                    // iOS refuses while Live Activities are off for Hisar in Settings; the approval card still shows.
                }
            }
        }
        let allPendingID = Set(allPending.map(\.requestID))
        for requestID in allRunning.keys where !allPendingID.contains(requestID) {
            center.end(requestID: requestID)
        }
    }

    /// end ends the request's activity: it was answered, withdrawn or expired.
    func end(requestID: String) {
        guard center.allState[requestID] != nil else { return }
        center.end(requestID: requestID)
    }

    func endAll() {
        for requestID in center.allState.keys {
            center.end(requestID: requestID)
        }
    }

    private func registerStartToken(_ token: String) {
        guard let backend = getBackend() else { return }
        let platform = pushPlatform
        Task { try? await runInBackground { try backend.setLiveActivityStartToken(platform: platform, token: token) } }
    }

    private func registerActivityToken(requestID: String, token: String) {
        guard let backend = getBackend() else { return }
        let platform = pushPlatform
        Task {
            do {
                try await runInBackground { try backend.setApprovalLiveActivityToken(requestID: requestID, platform: platform, token: token) }
            } catch {
                // A request that closed before its activity's token came ends here; any other failure leaves the
                // activity to its stale date.
                if AppModel.classifyApprovalError((error as? BackendError)?.message ?? "") == .gone {
                    end(requestID: requestID)
                }
            }
        }
    }
}

/// NoApprovalActivityCenter shows no activities: a model made without ActivityKit, as in tests of other features.
@MainActor
final class NoApprovalActivityCenter: ApprovalActivityCenter {
    nonisolated init() {}
    var allState: [String: ApprovalActivityAttributes.ContentState] { [:] }
    func start(requestID: String, state: ApprovalActivityAttributes.ContentState) throws {}
    func update(requestID: String, state: ApprovalActivityAttributes.ContentState) {}
    func end(requestID: String) {}
    func observeTokens(startToken: @escaping @MainActor (String) -> Void, activityToken: @escaping @MainActor (String, String) -> Void) {}
}

/// SystemApprovalActivityCenter is ActivityKit.
@MainActor
final class SystemApprovalActivityCenter: ApprovalActivityCenter {
    private var allObservedActivityID: Set<String> = []

    private func findActivity(requestID: String) -> Activity<ApprovalActivityAttributes>? {
        Activity<ApprovalActivityAttributes>.activities.first { $0.attributes.requestID == requestID && $0.activityState == .active }
    }

    var allState: [String: ApprovalActivityAttributes.ContentState] {
        var allState: [String: ApprovalActivityAttributes.ContentState] = [:]
        for activity in Activity<ApprovalActivityAttributes>.activities where activity.activityState == .active || activity.activityState == .stale {
            allState[activity.attributes.requestID] = activity.content.state
        }
        return allState
    }

    func start(requestID: String, state: ApprovalActivityAttributes.ContentState) throws {
        let content = ActivityContent(state: state, staleDate: state.expiryDate)
        let attributes = ApprovalActivityAttributes(requestID: requestID)
        do {
            _ = try Activity.request(attributes: attributes, content: content, pushType: .token)
        } catch {
            // Without a push token (a build without push) the activity still shows; the app ends it itself.
            _ = try Activity.request(attributes: attributes, content: content, pushType: nil)
        }
    }

    func update(requestID: String, state: ApprovalActivityAttributes.ContentState) {
        guard let activity = findActivity(requestID: requestID) else { return }
        Task { await activity.update(ActivityContent(state: state, staleDate: state.expiryDate)) }
    }

    func end(requestID: String) {
        for activity in Activity<ApprovalActivityAttributes>.activities where activity.attributes.requestID == requestID {
            Task { await activity.end(nil, dismissalPolicy: .immediate) }
        }
    }

    func observeTokens(startToken: @escaping @MainActor (String) -> Void, activityToken: @escaping @MainActor (String, String) -> Void) {
        Task {
            for await token in Activity<ApprovalActivityAttributes>.pushToStartTokenUpdates {
                startToken(Self.encodeHex(token))
            }
        }
        for activity in Activity<ApprovalActivityAttributes>.activities {
            observe(activity, activityToken: activityToken)
        }
        Task {
            for await activity in Activity<ApprovalActivityAttributes>.activityUpdates {
                observe(activity, activityToken: activityToken)
            }
        }
    }

    private func observe(_ activity: Activity<ApprovalActivityAttributes>, activityToken: @escaping @MainActor (String, String) -> Void) {
        guard allObservedActivityID.insert(activity.id).inserted else { return }
        let requestID = activity.attributes.requestID
        // The app and a push-to-start can both start a request's activity; the one seen first stays.
        let isDuplicate = Activity<ApprovalActivityAttributes>.activities.contains {
            $0.attributes.requestID == requestID && $0.id != activity.id && allObservedActivityID.contains($0.id) && $0.activityState == .active
        }
        if isDuplicate {
            Task { await activity.end(nil, dismissalPolicy: .immediate) }
            return
        }
        Task {
            for await token in activity.pushTokenUpdates {
                activityToken(requestID, Self.encodeHex(token))
            }
        }
    }

    nonisolated static func encodeHex(_ data: Data) -> String {
        data.map { String(format: "%02x", $0) }.joined()
    }
}
