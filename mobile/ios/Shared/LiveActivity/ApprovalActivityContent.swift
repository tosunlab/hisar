import Foundation

// ApprovalActivityContent writes a Live Activity's content from a request this phone opened, or from an approval push
// preview the account signed. The activity shows the approval card's sentences only when isDetailShown: iOS shows
// notification previews on the Lock Screen ("Show Previews: Always"). Otherwise it keeps the generic sentence and the
// countdown, which is all a push-to-start from the server carries.
enum ApprovalActivityContent {
    static func makeState(approval: PhoneApproval, isDetailShown: Bool) -> ApprovalActivityAttributes.ContentState {
        let expiresAt = approval.expiryDate?.timeIntervalSince1970 ?? 0
        guard isDetailShown else {
            return ApprovalActivityAttributes.ContentState(expiresAt: expiresAt)
        }
        return ApprovalActivityAttributes.ContentState(
            expiresAt: expiresAt, kind: approval.kind, title: approval.bannerTitle, summary: approval.summary
        )
    }

    // makeState(preview:) is the same from a verified push preview, which has no expiry string of its own in PhoneApproval.
    static func makeState(preview: ApprovalPushPreview, isDetailShown: Bool) -> ApprovalActivityAttributes.ContentState? {
        guard let expiryDate = preview.expiresAt else { return nil }
        let approval = preview.phoneApproval
        guard isDetailShown, !approval.kind.isEmpty else {
            return ApprovalActivityAttributes.ContentState(expiresAt: expiryDate.timeIntervalSince1970)
        }
        return ApprovalActivityAttributes.ContentState(
            expiresAt: expiryDate.timeIntervalSince1970, kind: approval.kind, title: approval.bannerTitle, summary: approval.summary
        )
    }
}
