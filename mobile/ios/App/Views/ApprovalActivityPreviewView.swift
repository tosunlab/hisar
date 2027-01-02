#if DEBUG
import ActivityKit
import SwiftUI

// A Live Activity with a made-up request, for screenshots and manual checks: the simulator cannot run the Mac side.
// `-HisarLiveActivityPreview ssh|service-account|generic` starts a real activity (the app is in front, so iOS allows it)
// and shows its views in the app as well.
struct ApprovalActivityPreviewView: View {
    static let argument = "-HisarLiveActivityPreview"

    static func readKind() -> String? {
        let allArgument = ProcessInfo.processInfo.arguments
        guard let index = allArgument.firstIndex(of: argument), index + 1 < allArgument.count else { return nil }
        return allArgument[index + 1]
    }

    static func createContent(kind: String, secondsLeft: TimeInterval) -> (requestID: String, state: ApprovalActivityAttributes.ContentState) {
        let expiresAt = Date().addingTimeInterval(secondsLeft).timeIntervalSince1970
        if kind == "generic" {
            return ("preview-generic", ApprovalActivityAttributes.ContentState(expiresAt: expiresAt))
        }
        let approval = PhoneApprovalPreviewView.createApproval(kind: kind, secondsLeft: secondsLeft)
        return (approval.requestID, ApprovalActivityContent.makeState(approval: approval, isDetailShown: true))
    }

    var kind: String
    @State private var requestID = ""
    @State private var state = ApprovalActivityAttributes.ContentState(expiresAt: 0)
    @State private var errorMessage: String?

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                Text("Lock Screen").font(.caption).foregroundStyle(.secondary)
                ApprovalActivityLockScreenView(requestID: requestID, state: state, isStale: false)
                    .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 24, style: .continuous))
                Text("Dynamic Island, expanded").font(.caption).foregroundStyle(.secondary)
                VStack(spacing: 8) {
                    HStack(alignment: .top) {
                        ApprovalActivityExpandedLeading(state: state)
                        ApprovalActivityExpandedCenter(state: state, isStale: false)
                        ApprovalActivityExpandedTrailing(state: state, isStale: false)
                    }
                    ApprovalActivityExpandedBottom(requestID: requestID, state: state, isStale: false)
                }
                .padding(18)
                .background(.black, in: RoundedRectangle(cornerRadius: 40, style: .continuous))
                .environment(\.colorScheme, .dark)
                Text("Dynamic Island, compact and minimal").font(.caption).foregroundStyle(.secondary)
                HStack(spacing: 24) {
                    HStack {
                        ApprovalActivityMark()
                        Spacer(minLength: 100)
                        ApprovalActivityCompactTrailing(state: state, isStale: false)
                    }
                    .padding(.horizontal, 14)
                    .frame(height: 36)
                    .background(.black, in: Capsule())
                    ApprovalActivityMark(size: 16)
                        .frame(width: 36, height: 36)
                        .background(.black, in: Circle())
                }
                .environment(\.colorScheme, .dark)
                if let errorMessage {
                    Text(errorMessage).font(.footnote).foregroundStyle(.red)
                }
            }
            .padding()
        }
        .accessibilityIdentifier("live-activity-preview")
        .task { await start() }
    }

    private func start() async {
        let content = Self.createContent(kind: kind, secondsLeft: 118)
        requestID = content.requestID
        state = content.state
        for activity in Activity<ApprovalActivityAttributes>.activities {
            await activity.end(nil, dismissalPolicy: .immediate)
        }
        do {
            _ = try Activity.request(
                attributes: ApprovalActivityAttributes(requestID: content.requestID),
                content: ActivityContent(state: content.state, staleDate: content.state.expiryDate),
                pushType: nil
            )
        } catch {
            errorMessage = "Could not start the Live Activity: \(error.localizedDescription)"
        }
    }
}
#endif
