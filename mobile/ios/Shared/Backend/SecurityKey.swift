import Foundation

/// SecurityKeySummary is a security key that unlocks this iPhone, as app.SecurityKeySummary.
struct SecurityKeySummary: Codable, Equatable, Identifiable {
    var id: String
    var name: String
    /// isUserVerified: the key asks for its PIN at every unlock; otherwise a touch alone unlocks.
    var isUserVerified: Bool
    var addedAt: String
    var lastUsedAt: String?
    /// canApprove: the key can also approve a Mac's requests; a key added before approvals only unlocks (absent: older Go).
    var canApprove: Bool?

    var verificationDescription: String { isUserVerified ? "Asks for its PIN" : "Touch only" }

    /// details is the row's second line: "Asks for its PIN · Added 2 Nov 2026 · Last used 1 Jan 2027".
    var details: String {
        var parts = [verificationDescription]
        if let added = Self.formatDate(addedAt) { parts.append("Added \(added)") }
        if let lastUsedAt, let used = Self.formatDate(lastUsedAt) { parts.append("Last used \(used)") }
        if canApprove == false { parts.append("Unlocks only") }
        return parts.joined(separator: " · ")
    }

    static func formatDate(_ text: String) -> String? {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date = formatter.date(from: text) ?? ISO8601DateFormatter().date(from: text)
        return date?.formatted(date: .abbreviated, time: .omitted)
    }
}
