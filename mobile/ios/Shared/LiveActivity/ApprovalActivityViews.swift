import AppIntents
import SwiftUI

// The Live Activity's views. The widget extension puts them on the Lock Screen and in the Dynamic Island; a debug-only
// preview in the app (ApprovalActivityPreviewView) shows the same views for screenshots.

// ApprovalCountdown counts down to the request's deadline, as the approval card's "Expires in" does.
struct ApprovalCountdown: View {
    var expiryDate: Date
    var isExpired: Bool

    var body: some View {
        if isExpired {
            Text("Expired")
        } else {
            Text(timerInterval: Date.now...max(Date.now, expiryDate), countsDown: true)
                .monospacedDigit()
        }
    }
}

// ApprovalActivityMark is Hisar's tower, in the Dynamic Island's compact and minimal presentations.
struct ApprovalActivityMark: View {
    var size: CGFloat = 18

    var body: some View {
        TowerShape()
            .fill(.primary)
            .frame(width: size, height: size)
            .accessibilityLabel("Hisar")
    }
}

struct ApprovalActivitySymbol: View {
    var text: ApprovalActivityText
    var size: CGFloat = 40

    var body: some View {
        Image(systemName: text.systemImage)
            .font(.system(size: size * 0.45, weight: .semibold))
            .foregroundStyle(.primary)
            .frame(width: size, height: size)
            .background(.fill.tertiary, in: Circle())
            .accessibilityHidden(true)
    }
}

// ApprovalActivityButtons are Deny, which the DenyApprovalIntent answers, and Approve, which opens Hisar to the request's
// sheet: approving always needs Face ID in the app.
struct ApprovalActivityButtons: View {
    var requestID: String

    var body: some View {
        HStack(spacing: 10) {
            Button(intent: DenyApprovalIntent(requestID: requestID)) {
                Text("Deny")
                    .font(.subheadline.weight(.semibold))
                    .frame(maxWidth: .infinity, minHeight: 36)
            }
            .buttonStyle(.plain)
            .background(.fill.secondary, in: Capsule())
            .accessibilityIdentifier("live-activity-deny")
            Link(destination: ApprovalActivityLink.makeURL(requestID: requestID)) {
                Text("Approve…")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.background)
                    .frame(maxWidth: .infinity, minHeight: 36)
                    .background(.primary, in: Capsule())
            }
            .accessibilityHint("Opens Hisar to approve with Face ID")
            .accessibilityIdentifier("live-activity-approve")
        }
    }
}

// ApprovalActivityLockScreenView is the banner on the Lock Screen and the one a phone without a Dynamic Island shows.
struct ApprovalActivityLockScreenView: View {
    var requestID: String
    var state: ApprovalActivityAttributes.ContentState
    var isStale: Bool

    private var isExpired: Bool { isStale || state.expiryDate <= .now }
    private var text: ApprovalActivityText { ApprovalActivityText(state: state, isExpired: isExpired) }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 12) {
                ApprovalActivitySymbol(text: text)
                VStack(alignment: .leading, spacing: 2) {
                    Text(text.title)
                        .font(.headline)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                    Text(text.summary)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                ApprovalCountdown(expiryDate: state.expiryDate, isExpired: isExpired)
                    .font(.headline)
                    .multilineTextAlignment(.trailing)
                    .frame(width: 56, alignment: .trailing)
            }
            if !isExpired {
                ApprovalActivityButtons(requestID: requestID)
            }
        }
        .padding(16)
    }
}

// The Dynamic Island's expanded presentation, in its regions.
struct ApprovalActivityExpandedLeading: View {
    var state: ApprovalActivityAttributes.ContentState

    var body: some View {
        ApprovalActivitySymbol(text: ApprovalActivityText(state: state, isExpired: false), size: 36)
            .padding(.leading, 4)
    }
}

struct ApprovalActivityExpandedTrailing: View {
    var state: ApprovalActivityAttributes.ContentState
    var isStale: Bool

    var body: some View {
        ApprovalCountdown(expiryDate: state.expiryDate, isExpired: isStale || state.expiryDate <= .now)
            .font(.headline)
            .multilineTextAlignment(.trailing)
            .frame(width: 56, alignment: .trailing)
            .padding(.trailing, 4)
    }
}

// The title and summary sit between the symbol and the countdown; the buttons below them. The expanded island is at
// most 160 points high, so the title keeps two lines and the summary one.
struct ApprovalActivityExpandedCenter: View {
    var state: ApprovalActivityAttributes.ContentState
    var isStale: Bool

    var body: some View {
        let text = ApprovalActivityText(state: state, isExpired: isStale || state.expiryDate <= .now)
        VStack(alignment: .leading, spacing: 2) {
            Text(text.title)
                .font(.subheadline.weight(.semibold))
                .lineLimit(2)
                .fixedSize(horizontal: false, vertical: true)
            Text(text.summary)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct ApprovalActivityExpandedBottom: View {
    var requestID: String
    var state: ApprovalActivityAttributes.ContentState
    var isStale: Bool

    var body: some View {
        if !isStale && state.expiryDate > .now {
            ApprovalActivityButtons(requestID: requestID)
                .padding(.horizontal, 4)
                .padding(.top, 4)
        }
    }
}

struct ApprovalActivityCompactTrailing: View {
    var state: ApprovalActivityAttributes.ContentState
    var isStale: Bool

    var body: some View {
        ApprovalCountdown(expiryDate: state.expiryDate, isExpired: isStale || state.expiryDate <= .now)
            .font(.caption.weight(.semibold))
            .multilineTextAlignment(.trailing)
            .frame(width: 40)
    }
}
