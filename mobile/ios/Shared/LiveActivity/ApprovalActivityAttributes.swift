import ActivityKit
import Foundation

// ApprovalActivityAttributes is the Live Activity of one request waiting for the user's approval, on the Lock Screen and
// in the Dynamic Island. The app and the widget extension share it, and the push relay names it in a push-to-start
// ("attributes-type"), so its name and JSON keys must not change.
//
// A push-to-start from the server carries only what the server and Apple may see: the request ID and its expiry. The
// title and summary are written by this phone, from the request it opened or the approval push it verified, and only
// when iOS shows notification previews on the Lock Screen (docs/docs/security/phone-approvals.md).
struct ApprovalActivityAttributes: ActivityAttributes {
    struct ContentState: Codable, Hashable {
        // expiresAt is the request's deadline in seconds since 1970: a plain number, because ActivityKit decodes a
        // push's content-state with a default JSONDecoder, whose dates count from 2001.
        var expiresAt: Double
        // kind is the request's kind (PhoneApproval.kindSSH and so on); empty while the details are hidden.
        var kind: String
        // title and summary are the approval card's two sentences; empty while the details are hidden.
        var title: String
        var summary: String

        init(expiresAt: Double, kind: String = "", title: String = "", summary: String = "") {
            self.expiresAt = expiresAt
            self.kind = kind
            self.title = title
            self.summary = summary
        }

        // A push-to-start's content-state has only expiresAt, so the rest are optional when decoding.
        init(from decoder: Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            expiresAt = try container.decode(Double.self, forKey: .expiresAt)
            kind = try container.decodeIfPresent(String.self, forKey: .kind) ?? ""
            title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
            summary = try container.decodeIfPresent(String.self, forKey: .summary) ?? ""
        }

        var expiryDate: Date { Date(timeIntervalSince1970: expiresAt) }

        var isDetailShown: Bool { !title.isEmpty }
    }

    // requestID is the approval request's ID: 32 lower-case hex digits, which names nothing.
    var requestID: String

    enum CodingKeys: String, CodingKey {
        case requestID = "requestId"
    }
}

// ApprovalActivityText is what the Live Activity says, from its content alone, so the widget and the tests agree.
struct ApprovalActivityText: Equatable {
    static let genericTitle = "Approval requested"
    static let genericSummary = "Open Hisar to see what is asking."
    static let expiredSummary = "This request expired."

    var title: String
    var summary: String
    var systemImage: String

    init(state: ApprovalActivityAttributes.ContentState, isExpired: Bool) {
        title = state.isDetailShown ? state.title : Self.genericTitle
        summary = isExpired ? Self.expiredSummary : (state.summary.isEmpty ? Self.genericSummary : state.summary)
        systemImage = Self.findSystemImage(kind: state.kind)
    }

    // The same symbols as PhoneApproval.systemImage; a hidden request shows the shield.
    static func findSystemImage(kind: String) -> String {
        switch kind {
        case "service-account": "server.rack"
        case "cli": "apple.terminal"
        case "launcher": "magnifyingglass"
        case "ssh": "key.horizontal"
        default: "checkmark.shield"
        }
    }
}

// ApprovalActivityLink is the link a Live Activity's Approve opens: hisar://approval/<request ID>. Hisar shows that
// request's sheet once it is unlocked, where Face ID approves it as always.
enum ApprovalActivityLink {
    static let host = "approval"

    static func makeURL(requestID: String) -> URL {
        var components = URLComponents()
        components.scheme = "hisar"
        components.host = host
        components.path = "/" + requestID
        return components.url!
    }

    // parseRequestID returns the request a link names, or nil for any other link. A request ID is 32 lower-case hex
    // digits; previews use short made-up IDs, so only the characters are checked.
    static func parseRequestID(_ url: URL) -> String? {
        guard url.scheme == "hisar", url.host == host else { return nil }
        let requestID = String(url.path.dropFirst())
        let allowed = Set("0123456789abcdefghijklmnopqrstuvwxyz-")
        guard !requestID.isEmpty, requestID.count <= 64, requestID.allSatisfy({ allowed.contains($0) }) else { return nil }
        return requestID
    }
}
