import ActivityKit
import SwiftUI
import WidgetKit

// The widget extension holds only the approval Live Activity; it reads nothing of the vaults and imports no HisarKit.
@main
struct HisarWidgetsBundle: WidgetBundle {
    var body: some Widget {
        ApprovalLiveActivity()
    }
}

struct ApprovalLiveActivity: Widget {
    var body: some WidgetConfiguration {
        ActivityConfiguration(for: ApprovalActivityAttributes.self) { context in
            ApprovalActivityLockScreenView(requestID: context.attributes.requestID, state: context.state, isStale: context.isStale)
                .widgetURL(ApprovalActivityLink.makeURL(requestID: context.attributes.requestID))
        } dynamicIsland: { context in
            DynamicIsland {
                DynamicIslandExpandedRegion(.leading) {
                    ApprovalActivityExpandedLeading(state: context.state)
                }
                DynamicIslandExpandedRegion(.trailing) {
                    ApprovalActivityExpandedTrailing(state: context.state, isStale: context.isStale)
                }
                DynamicIslandExpandedRegion(.center) {
                    ApprovalActivityExpandedCenter(state: context.state, isStale: context.isStale)
                }
                DynamicIslandExpandedRegion(.bottom) {
                    ApprovalActivityExpandedBottom(requestID: context.attributes.requestID, state: context.state, isStale: context.isStale)
                }
            } compactLeading: {
                ApprovalActivityMark(size: 18)
            } compactTrailing: {
                ApprovalActivityCompactTrailing(state: context.state, isStale: context.isStale)
            } minimal: {
                ApprovalActivityMark(size: 16)
            }
            .widgetURL(ApprovalActivityLink.makeURL(requestID: context.attributes.requestID))
        }
    }
}
