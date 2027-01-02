import Foundation

// SSH certificates (docs/docs/security/ssh-agent.md#ssh-certificates): an SSH key can be a certificate authority whose policy limits the short-lived user
// certificates it issues for other SSH keys. These are core/app's JSON types and the logic the screens share with the Mac
// (desktop/frontend/src/sshCertificates.ts): the extensions, validities in words, expiries and the policy checks of
// core/sshcert, so a mistake shows before the backend refuses it.

/// A certificate authority's policy; validities are in seconds, and nil extensions are the defaults.
struct SSHCertificatePolicy: Codable, Hashable {
    var defaultPrincipals: [String]
    var allowedPrincipals: [String]
    var defaultValiditySeconds: Int
    var maximumValiditySeconds: Int
    var extensions: [String]?
    var forceCommand: String
    var sourceAddresses: [String]

    init(defaultPrincipals: [String] = [], allowedPrincipals: [String] = [], defaultValiditySeconds: Int = 0, maximumValiditySeconds: Int = 0,
         extensions: [String]? = nil, forceCommand: String = "", sourceAddresses: [String] = []) {
        self.defaultPrincipals = defaultPrincipals
        self.allowedPrincipals = allowedPrincipals
        self.defaultValiditySeconds = defaultValiditySeconds
        self.maximumValiditySeconds = maximumValiditySeconds
        self.extensions = extensions
        self.forceCommand = forceCommand
        self.sourceAddresses = sourceAddresses
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        defaultPrincipals = try container.decodeIfPresent([String].self, forKey: .defaultPrincipals) ?? []
        allowedPrincipals = try container.decodeIfPresent([String].self, forKey: .allowedPrincipals) ?? []
        defaultValiditySeconds = try container.decodeIfPresent(Int.self, forKey: .defaultValiditySeconds) ?? 0
        maximumValiditySeconds = try container.decodeIfPresent(Int.self, forKey: .maximumValiditySeconds) ?? 0
        extensions = try container.decodeIfPresent([String].self, forKey: .extensions)
        forceCommand = try container.decodeIfPresent(String.self, forKey: .forceCommand) ?? ""
        sourceAddresses = try container.decodeIfPresent([String].self, forKey: .sourceAddresses) ?? []
    }

    /// The principals a certificate may name: the default ones, then the other allowed ones.
    var allAllowedPrincipal: [String] {
        var allPrincipal = defaultPrincipals
        for principal in allowedPrincipals where !allPrincipal.contains(principal) {
            allPrincipal.append(principal)
        }
        return allPrincipal
    }
}

/// What an SSH key that is a certificate authority shows: its policy, or policyError when the stored policy does not
/// read, and the lines servers and computers trust it with.
struct ItemSSHCertificateAuthority: Codable, Hashable {
    var policy: SSHCertificatePolicy
    var policyError: String
    var trustedUserCAKeysLine: String
    var knownHostsLine: String

    init(policy: SSHCertificatePolicy = SSHCertificatePolicy(), policyError: String = "", trustedUserCAKeysLine: String = "", knownHostsLine: String = "") {
        self.policy = policy
        self.policyError = policyError
        self.trustedUserCAKeysLine = trustedUserCAKeysLine
        self.knownHostsLine = knownHostsLine
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        policy = try container.decodeIfPresent(SSHCertificatePolicy.self, forKey: .policy) ?? SSHCertificatePolicy()
        policyError = try container.decodeIfPresent(String.self, forKey: .policyError) ?? ""
        trustedUserCAKeysLine = try container.decodeIfPresent(String.self, forKey: .trustedUserCAKeysLine) ?? ""
        knownHostsLine = try container.decodeIfPresent(String.self, forKey: .knownHostsLine) ?? ""
    }
}

/// A certificate as the apps show it: times are RFC 3339, the serial decimal. authorityTitle names the certificate
/// authority when this account can see it.
struct ItemSSHCertificate: Codable, Hashable, Identifiable {
    var text: String
    var type: String
    var keyID: String
    var serial: String
    var principals: [String]
    var validAfter: String
    var validBefore: String
    var extensions: [String]
    var forceCommand: String
    var sourceAddresses: [String]
    var keyFingerprint: String
    var authorityFingerprint: String
    var authorityTitle: String

    var id: String { serial + text.suffix(16) }

    enum CodingKeys: String, CodingKey {
        case text, type, serial, principals, validAfter, validBefore, extensions, forceCommand, sourceAddresses, keyFingerprint, authorityFingerprint, authorityTitle
        case keyID = "keyId"
    }

    init(text: String = "", type: String = "user", keyID: String = "", serial: String = "", principals: [String] = [], validAfter: String = "", validBefore: String = "",
         extensions: [String] = [], forceCommand: String = "", sourceAddresses: [String] = [], keyFingerprint: String = "", authorityFingerprint: String = "", authorityTitle: String = "") {
        self.text = text
        self.type = type
        self.keyID = keyID
        self.serial = serial
        self.principals = principals
        self.validAfter = validAfter
        self.validBefore = validBefore
        self.extensions = extensions
        self.forceCommand = forceCommand
        self.sourceAddresses = sourceAddresses
        self.keyFingerprint = keyFingerprint
        self.authorityFingerprint = authorityFingerprint
        self.authorityTitle = authorityTitle
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        text = try container.decodeIfPresent(String.self, forKey: .text) ?? ""
        type = try container.decodeIfPresent(String.self, forKey: .type) ?? ""
        keyID = try container.decodeIfPresent(String.self, forKey: .keyID) ?? ""
        serial = try container.decodeIfPresent(String.self, forKey: .serial) ?? ""
        principals = try container.decodeIfPresent([String].self, forKey: .principals) ?? []
        validAfter = try container.decodeIfPresent(String.self, forKey: .validAfter) ?? ""
        validBefore = try container.decodeIfPresent(String.self, forKey: .validBefore) ?? ""
        extensions = try container.decodeIfPresent([String].self, forKey: .extensions) ?? []
        forceCommand = try container.decodeIfPresent(String.self, forKey: .forceCommand) ?? ""
        sourceAddresses = try container.decodeIfPresent([String].self, forKey: .sourceAddresses) ?? []
        keyFingerprint = try container.decodeIfPresent(String.self, forKey: .keyFingerprint) ?? ""
        authorityFingerprint = try container.decodeIfPresent(String.self, forKey: .authorityFingerprint) ?? ""
        authorityTitle = try container.decodeIfPresent(String.self, forKey: .authorityTitle) ?? ""
    }

    var validBeforeDate: Date? { PhoneApproval.parseDate(validBefore) }

    /// Who signed it: the authority's title, or its fingerprint when this account cannot see it.
    var authorityName: String { authorityTitle.isEmpty ? authorityFingerprint : authorityTitle }

    /// The row's first line, as the Mac's: "as alper, deploy · by Prod CA".
    var summary: String { "as \(principals.joined(separator: ", ")) · by \(authorityName)" }

    /// The row's second line: "Expires in 7 hours (18:42) · Terminal, port forwarding".
    func describeDetail(now: Date = Date()) -> String {
        var allPart = [SSHCertificateLogic.formatExpiry(validBefore: validBeforeDate, now: now), SSHCertificateLogic.describeExtensions(extensions)]
        if !sourceAddresses.isEmpty { allPart.append("Only from \(sourceAddresses.joined(separator: ", "))") }
        if !forceCommand.isEmpty { allPart.append("Runs only \(forceCommand)") }
        return allPart.joined(separator: " · ")
    }
}

/// A certificate authority the user can see; canIssue says whether they may edit its vault, which issuing needs.
struct SSHCertificateAuthoritySummary: Codable, Hashable, Identifiable {
    var vaultID: String
    var vaultName: String
    var itemID: String
    var title: String
    var fingerprint: String
    var keyType: String
    var policy: SSHCertificatePolicy
    var policyError: String
    var canIssue: Bool
    var trustedUserCAKeysLine: String
    var knownHostsLine: String

    var id: String { "\(vaultID)/\(itemID)" }

    enum CodingKeys: String, CodingKey {
        case vaultName, title, fingerprint, keyType, policy, policyError, canIssue, trustedUserCAKeysLine, knownHostsLine
        case vaultID = "vaultId"
        case itemID = "itemId"
    }

    init(vaultID: String, vaultName: String = "", itemID: String, title: String, fingerprint: String = "", keyType: String = "ed25519", policy: SSHCertificatePolicy,
         policyError: String = "", canIssue: Bool = true, trustedUserCAKeysLine: String = "", knownHostsLine: String = "") {
        self.vaultID = vaultID
        self.vaultName = vaultName
        self.itemID = itemID
        self.title = title
        self.fingerprint = fingerprint
        self.keyType = keyType
        self.policy = policy
        self.policyError = policyError
        self.canIssue = canIssue
        self.trustedUserCAKeysLine = trustedUserCAKeysLine
        self.knownHostsLine = knownHostsLine
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        vaultID = try container.decode(String.self, forKey: .vaultID)
        vaultName = try container.decodeIfPresent(String.self, forKey: .vaultName) ?? ""
        itemID = try container.decode(String.self, forKey: .itemID)
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        fingerprint = try container.decodeIfPresent(String.self, forKey: .fingerprint) ?? ""
        keyType = try container.decodeIfPresent(String.self, forKey: .keyType) ?? ""
        policy = try container.decodeIfPresent(SSHCertificatePolicy.self, forKey: .policy) ?? SSHCertificatePolicy()
        policyError = try container.decodeIfPresent(String.self, forKey: .policyError) ?? ""
        canIssue = try container.decodeIfPresent(Bool.self, forKey: .canIssue) ?? false
        trustedUserCAKeysLine = try container.decodeIfPresent(String.self, forKey: .trustedUserCAKeysLine) ?? ""
        knownHostsLine = try container.decodeIfPresent(String.self, forKey: .knownHostsLine) ?? ""
    }
}

/// A request for a user certificate for the key item with the authority item. Empty principals are the policy's
/// defaults, 0 seconds its default validity, nil extensions its extensions (an empty list grants none).
struct SSHCertificateIssue: Codable, Hashable {
    var authorityVaultID: String
    var authorityItemID: String
    var keyVaultID: String
    var keyItemID: String
    var principals: [String]
    var validitySeconds: Int
    var extensions: [String]?
    var forceCommand: String
    var sourceAddresses: [String]

    enum CodingKeys: String, CodingKey {
        case principals, validitySeconds, extensions, forceCommand, sourceAddresses
        case authorityVaultID = "authorityVaultId"
        case authorityItemID = "authorityItemId"
        case keyVaultID = "keyVaultId"
        case keyItemID = "keyItemId"
    }
}

/// A new certificate and the key it was issued for; isSaved is false when the key's vault is one the user may not edit,
/// so only this answer holds the certificate.
struct IssuedSSHCertificate: Codable, Hashable {
    var certificate: ItemSSHCertificate
    var isSaved: Bool
    var key: ItemDetail
}

enum SSHCertificateLogic {
    struct Extension: Hashable, Identifiable {
        var id: String
        var label: String
    }

    /// OpenSSH's user certificate extensions in the order the apps show them, as core/sshcert lists them.
    static let allExtension = [
        Extension(id: "permit-pty", label: "Terminal"),
        Extension(id: "permit-port-forwarding", label: "Port forwarding"),
        Extension(id: "permit-agent-forwarding", label: "Agent forwarding"),
        Extension(id: "permit-X11-forwarding", label: "X11 forwarding"),
        Extension(id: "permit-user-rc", label: "~/.ssh/rc"),
    ]

    /// What a new authority grants: no agent or X11 forwarding, which hand the server a way back to the computer.
    static let defaultExtensionIDs = ["permit-pty", "permit-port-forwarding", "permit-user-rc"]

    /// The validities the editors offer, in seconds.
    static let allValidityChoice = [15 * 60, 3600, 4 * 3600, 8 * 3600, 12 * 3600, 24 * 3600, 7 * 86400, 31 * 86400]
    static let defaultValiditySeconds = 8 * 3600
    static let defaultMaximumValiditySeconds = 24 * 3600
    static let minimumValiditySeconds = 60
    static let maximumUserValiditySeconds = 31 * 86400
    static let maximumPrincipalCount = 32
    static let maximumPrincipalLength = 256
    static let maximumCommandLength = 1024
    static let maximumAddressCount = 32

    /// The warning the issue sheet shows, the Mac's.
    static let issueWarning = "Servers that trust the certificate authority let this key in as the principals you choose, until the certificate expires. It can't be taken back sooner."
    static let authorityExplanation = "Servers that trust this key let in the SSH keys it certifies."
    static let hostCertificateNote = "Host certificates are issued on a computer, with hisar ssh host-cert issue."

    private static func countUnit(_ count: Int, _ unit: String) -> String {
        "\(count) \(unit)\(count == 1 ? "" : "s")"
    }

    /// A validity in words, as core/sshcert's FormatValidity: "8 hours", "30 minutes", "7 days", "1 hour 30 minutes".
    static func formatValidity(seconds: Int) -> String {
        let minutes = Int((Double(seconds) / 60).rounded())
        if minutes >= 1440 && minutes % 1440 == 0 { return countUnit(minutes / 1440, "day") }
        if minutes < 60 { return countUnit(minutes, "minute") }
        let hours = minutes / 60
        let rest = minutes % 60
        return rest == 0 ? countUnit(hours, "hour") : "\(countUnit(hours, "hour")) \(countUnit(rest, "minute"))"
    }

    /// What a certificate allows: "Terminal, port forwarding, ~/.ssh/rc", or "No terminal or forwarding".
    static func describeExtensions(_ extensionIDs: [String]?) -> String {
        let allLabel = allExtension.filter { (extensionIDs ?? []).contains($0.id) }.map(\.label)
        if allLabel.isEmpty { return "No terminal or forwarding" }
        return allLabel.enumerated().map { index, label in
            index == 0 || label.hasPrefix("~") ? label : label.lowercased()
        }.joined(separator: ", ")
    }

    /// When a certificate expires, relative to now: "Expires in 7 hours (18:42)".
    static func formatExpiry(validBefore: Date?, now: Date = Date(), timeZone: TimeZone = .current) -> String {
        guard let validBefore else { return "" }
        let remainingSeconds = max(0, Int(validBefore.timeIntervalSince(now).rounded()))
        var style = Date.FormatStyle(date: remainingSeconds < 86400 ? .omitted : .abbreviated, time: .shortened)
        style.timeZone = timeZone
        let time = validBefore.formatted(style)
        if remainingSeconds < 60 { return "Expires now (\(time))" }
        let approximate: Int
        if remainingSeconds < 3600 {
            approximate = Int((Double(remainingSeconds) / 60).rounded()) * 60
        } else if remainingSeconds < 86400 {
            approximate = Int((Double(remainingSeconds) / 3600).rounded()) * 3600
        } else {
            approximate = Int((Double(remainingSeconds) / 86400).rounded()) * 86400
        }
        return "Expires in \(formatValidity(seconds: approximate)) (\(time))"
    }

    /// A comma- or space-separated list a person typed, without blanks or repeats.
    static func splitList(_ text: String) -> [String] {
        var allValue: [String] = []
        for value in text.split(whereSeparator: { $0 == "," || $0.isWhitespace }).map(String.init) where !allValue.contains(value) {
            allValue.append(value)
        }
        return allValue
    }

    /// The policy's rows on the authority's page, the Mac's: each with whether its value is code.
    static func describePolicy(_ policy: SSHCertificatePolicy) -> [(name: String, value: String, isMonospaced: Bool)] {
        let allRow: [(name: String, value: String, isMonospaced: Bool)] = [
            ("Principals", policy.defaultPrincipals.isEmpty ? "Chosen per certificate" : policy.defaultPrincipals.joined(separator: ", "), !policy.defaultPrincipals.isEmpty),
            ("Also allowed", policy.allowedPrincipals.joined(separator: ", "), true),
            ("Valid for", "\(formatValidity(seconds: policy.defaultValiditySeconds)), at most \(formatValidity(seconds: policy.maximumValiditySeconds))", false),
            ("Allows", describeExtensions(policy.extensions), false),
            ("Only from", policy.sourceAddresses.joined(separator: ", "), true),
            ("Only this command", policy.forceCommand, true),
        ]
        return allRow.filter { !$0.value.isEmpty }
    }

    /// The known_hosts line for the hosts a pattern names, such as *.example.com; an empty pattern is every host (*). A
    /// pattern with spaces is not one known_hosts reads, so it gives nil.
    static func buildKnownHostsLine(_ knownHostsLine: String, hostPattern: String) -> String? {
        let pattern = hostPattern.trimmingCharacters(in: .whitespaces)
        if pattern.contains(where: { $0.isWhitespace || $0.isNewline }) { return nil }
        var allPart = knownHostsLine.split(separator: " ", maxSplits: 2, omittingEmptySubsequences: false).map(String.init)
        guard allPart.count == 3, allPart[0] == "@cert-authority" else { return knownHostsLine }
        allPart[1] = pattern.isEmpty ? "*" : pattern
        return allPart.joined(separator: " ")
    }

    /// Checks principals as core/sshcert does: no control characters (splitList already took out spaces and commas),
    /// at most 256 bytes each and 32 in all.
    static func checkPrincipals(_ allPrincipal: [String]) -> String? {
        for principal in allPrincipal {
            if principal.utf8.count > maximumPrincipalLength || principal.unicodeScalars.contains(where: { CharacterSet.controlCharacters.contains($0) }) {
                return "“\(principal)” is not a principal: use a user or host name without spaces or commas."
            }
        }
        if allPrincipal.count > maximumPrincipalCount { return "Name at most \(maximumPrincipalCount) principals." }
        return nil
    }

    static func checkCommand(_ command: String) -> String? {
        let trimmed = command.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.utf8.count > maximumCommandLength || trimmed.unicodeScalars.contains(where: { CharacterSet.controlCharacters.contains($0) }) {
            return "The forced command must be one line of at most 1024 characters."
        }
        return nil
    }

    /// Checks source addresses as core/sshcert does: each an IP address or a CIDR range, at most 32.
    static func checkAddresses(_ allAddress: [String]) -> String? {
        for address in allAddress where !isAddressOrRange(address) {
            return "“\(address)” is not an IP address or a CIDR range such as 10.0.0.0/8."
        }
        if allAddress.count > maximumAddressCount { return "Name at most \(maximumAddressCount) source addresses." }
        return nil
    }

    /// Whether text is an IPv4 or IPv6 address, or one with a /prefix of its length, as Go's net.ParseIP and ParseCIDR read them.
    static func isAddressOrRange(_ text: String) -> Bool {
        let allPart = text.split(separator: "/", omittingEmptySubsequences: false).map(String.init)
        guard allPart.count <= 2, let bitCount = readAddressBitCount(allPart[0]) else { return false }
        guard allPart.count == 2 else { return true }
        guard !allPart[1].isEmpty, allPart[1].allSatisfy(\.isASCII), allPart[1].allSatisfy(\.isNumber), let prefix = Int(allPart[1]) else { return false }
        return prefix <= bitCount
    }

    private static func readAddressBitCount(_ text: String) -> Int? {
        var ipv4 = in_addr()
        if inet_pton(AF_INET, text, &ipv4) == 1 { return 32 }
        var ipv6 = in6_addr()
        if inet_pton(AF_INET6, text, &ipv6) == 1 { return 128 }
        return nil
    }
}

/// The policy editor's values, as the person types them, and the policy they make.
struct SSHCertificatePolicyDraft: Equatable {
    var defaultPrincipals = ""
    var allowedPrincipals = ""
    var defaultValiditySeconds = SSHCertificateLogic.defaultValiditySeconds
    var maximumValiditySeconds = SSHCertificateLogic.defaultMaximumValiditySeconds
    var extensionIDs = Set(SSHCertificateLogic.defaultExtensionIDs)
    var forceCommand = ""
    var sourceAddresses = ""

    init() {}

    /// Starts from an authority's policy, or a new authority's defaults when policy is nil.
    init(policy: SSHCertificatePolicy?) {
        guard let policy else { return }
        defaultPrincipals = policy.defaultPrincipals.joined(separator: ", ")
        allowedPrincipals = policy.allowedPrincipals.joined(separator: ", ")
        defaultValiditySeconds = policy.defaultValiditySeconds > 0 ? policy.defaultValiditySeconds : SSHCertificateLogic.defaultValiditySeconds
        maximumValiditySeconds = policy.maximumValiditySeconds > 0 ? policy.maximumValiditySeconds : SSHCertificateLogic.defaultMaximumValiditySeconds
        extensionIDs = Set(policy.extensions ?? SSHCertificateLogic.defaultExtensionIDs)
        forceCommand = policy.forceCommand
        sourceAddresses = policy.sourceAddresses.joined(separator: ", ")
    }

    /// The longest validities to choose from, with the stored one, which a policy set on the command line may have.
    var allMaximumChoice: [Int] {
        Array(Set(SSHCertificateLogic.allValidityChoice + [maximumValiditySeconds])).sorted()
    }

    /// The default validities to choose from: none longer than the longest.
    var allDefaultChoice: [Int] {
        Array(Set(SSHCertificateLogic.allValidityChoice + [defaultValiditySeconds])).filter { $0 <= maximumValiditySeconds }.sorted()
    }

    var hasPrincipal: Bool {
        !SSHCertificateLogic.splitList(defaultPrincipals).isEmpty || !SSHCertificateLogic.splitList(allowedPrincipals).isEmpty
    }

    /// What is wrong with the draft, in the sentence core/sshcert would give, or nil.
    var validationMessage: String? {
        if !hasPrincipal { return "Name at least one principal (a user name on the servers)." }
        if let message = SSHCertificateLogic.checkPrincipals(SSHCertificateLogic.splitList(defaultPrincipals)) { return message }
        if let message = SSHCertificateLogic.checkPrincipals(SSHCertificateLogic.splitList(allowedPrincipals)) { return message }
        if maximumValiditySeconds < SSHCertificateLogic.minimumValiditySeconds || maximumValiditySeconds > SSHCertificateLogic.maximumUserValiditySeconds {
            return "The longest validity must be between 1 minute and \(SSHCertificateLogic.formatValidity(seconds: SSHCertificateLogic.maximumUserValiditySeconds))."
        }
        if let message = SSHCertificateLogic.checkCommand(forceCommand) { return message }
        return SSHCertificateLogic.checkAddresses(SSHCertificateLogic.splitList(sourceAddresses))
    }

    /// The policy to save: a default validity longer than the longest becomes the longest, as on the Mac, and the
    /// extensions keep their order.
    func buildPolicy() -> SSHCertificatePolicy {
        SSHCertificatePolicy(
            defaultPrincipals: SSHCertificateLogic.splitList(defaultPrincipals),
            allowedPrincipals: SSHCertificateLogic.splitList(allowedPrincipals),
            defaultValiditySeconds: min(defaultValiditySeconds, maximumValiditySeconds),
            maximumValiditySeconds: maximumValiditySeconds,
            extensions: SSHCertificateLogic.allExtension.map(\.id).filter(extensionIDs.contains),
            forceCommand: forceCommand.trimmingCharacters(in: .whitespacesAndNewlines),
            sourceAddresses: SSHCertificateLogic.splitList(sourceAddresses)
        )
    }
}

/// The issue sheet's choices for one authority, starting from its policy.
struct SSHCertificateIssueDraft: Equatable {
    var authority: SSHCertificateAuthoritySummary
    var principals: [String]
    var validitySeconds: Int
    var extensionIDs: Set<String>
    var forceCommand: String
    var sourceAddresses: String

    /// Starts from the policy: its default principals (else the first allowed one), validity and extensions.
    init(authority: SSHCertificateAuthoritySummary) {
        self.authority = authority
        let policy = authority.policy
        principals = policy.defaultPrincipals.isEmpty ? Array(policy.allowedPrincipals.prefix(1)) : policy.defaultPrincipals
        validitySeconds = policy.defaultValiditySeconds
        extensionIDs = Set(policy.extensions ?? [])
        forceCommand = policy.forceCommand
        sourceAddresses = policy.sourceAddresses.joined(separator: ", ")
    }

    var policy: SSHCertificatePolicy { authority.policy }
    var allAllowedPrincipal: [String] { policy.allAllowedPrincipal }

    /// The validities to choose from: the choices, the policy's default and its longest, none longer.
    var allValidity: [Int] {
        let maximum = policy.maximumValiditySeconds
        return Array(Set(SSHCertificateLogic.allValidityChoice + [policy.defaultValiditySeconds, maximum])).filter { $0 > 0 && $0 <= maximum }.sorted()
    }

    /// The extensions the policy grants, which a certificate may leave out.
    var allPolicyExtension: [SSHCertificateLogic.Extension] {
        SSHCertificateLogic.allExtension.filter { (policy.extensions ?? []).contains($0.id) }
    }

    /// The policy's command and addresses bind every certificate, so they can't be changed.
    var isCommandFixed: Bool { !policy.forceCommand.isEmpty }
    var areAddressesFixed: Bool { !policy.sourceAddresses.isEmpty }

    mutating func togglePrincipal(_ principal: String) {
        if let index = principals.firstIndex(of: principal) {
            principals.remove(at: index)
        } else {
            principals = allAllowedPrincipal.filter { principals.contains($0) || $0 == principal }
        }
    }

    /// The sentence the certificate will be issued as, the Mac's and the command-line approval's.
    func describe(keyTitle: String) -> String {
        guard !principals.isEmpty else { return "" }
        return "A certificate for “\(keyTitle)” as \(principals.joined(separator: ", ")), valid for \(SSHCertificateLogic.formatValidity(seconds: validitySeconds)), signed by “\(authority.title)”."
    }

    var validationMessage: String? {
        if !authority.canIssue { return "Only members who may edit “\(authority.vaultName)” can issue certificates with “\(authority.title)”." }
        if !authority.policyError.isEmpty { return authority.policyError }
        if principals.isEmpty { return "Choose at least one principal to sign in as." }
        if let message = SSHCertificateLogic.checkCommand(forceCommand) { return message }
        return SSHCertificateLogic.checkAddresses(SSHCertificateLogic.splitList(sourceAddresses))
    }

    func buildIssue(keyVaultID: String, keyItemID: String) -> SSHCertificateIssue {
        SSHCertificateIssue(
            authorityVaultID: authority.vaultID, authorityItemID: authority.itemID, keyVaultID: keyVaultID, keyItemID: keyItemID,
            principals: principals, validitySeconds: validitySeconds,
            extensions: SSHCertificateLogic.allExtension.map(\.id).filter(extensionIDs.contains),
            forceCommand: forceCommand.trimmingCharacters(in: .whitespacesAndNewlines),
            sourceAddresses: SSHCertificateLogic.splitList(sourceAddresses)
        )
    }
}
