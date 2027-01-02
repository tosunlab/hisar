import AppIntents
import Foundation

// ApprovalActivityActions is how the Live Activity's Deny reaches the app's model. iOS runs a LiveActivityIntent in the
// app's process, so the widget extension compiles this file but never performs the intent; there the handler stays nil.
@MainActor
enum ApprovalActivityActions {
    enum DenyOutcome: Equatable {
        // denied: Hisar was unlocked, and it signed and sent the denial.
        case denied
        // needsApp: Hisar is locked, so nothing can sign the denial until the user unlocks it in the app.
        case needsApp
    }

    // denyHandler is the model's: it denies at once while Hisar is unlocked, and otherwise keeps the request to deny
    // after the next unlock.
    static var denyHandler: ((String) async -> DenyOutcome)?
    // A Deny that came before the model existed (iOS launched Hisar for it); the model takes it when it starts.
    static var pendingDenyRequestID: String?

    static func deny(requestID: String) async -> DenyOutcome {
        guard let denyHandler else {
            pendingDenyRequestID = requestID
            return .needsApp
        }
        return await denyHandler(requestID)
    }

    static func takePendingDenyRequestID() -> String? {
        defer { pendingDenyRequestID = nil }
        return pendingDenyRequestID
    }
}

// DenyApprovalIntent is the Live Activity's Deny. A denial needs no Face ID (docs/docs/security/phone-approvals.md), but it is signed with the
// account's key, which only an unlocked Hisar holds: while Hisar is still unlocked it denies right there, otherwise it
// opens Hisar, which denies the request once the user unlocks it.
struct DenyApprovalIntent: LiveActivityIntent {
    static let title: LocalizedStringResource = "Deny the request"
    static let isDiscoverable = false
    static let supportedModes: IntentModes = [.background, .foreground(.dynamic)]

    @Parameter(title: "Request")
    var requestID: String

    init() {}

    init(requestID: String) {
        self.requestID = requestID
    }

    @MainActor
    func perform() async throws -> some IntentResult {
        let outcome = await ApprovalActivityActions.deny(requestID: requestID)
        if outcome == .needsApp {
            try await continueInForeground(alwaysConfirm: false)
        }
        return .result()
    }
}
