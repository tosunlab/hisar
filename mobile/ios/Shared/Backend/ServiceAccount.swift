import Foundation

/// A service account the user created (docs/docs/security/service-accounts.md): a token that lets CI read the vaults the user gives it.
struct ServiceAccount: Codable, Identifiable, Hashable {
    struct Vault: Codable, Hashable, Identifiable {
        var vaultID: String
        var vaultName: String
        /// isOutdated: the vault was rotated after it was given, so the service account needs its new key.
        var isOutdated: Bool

        var id: String { vaultID }

        enum CodingKeys: String, CodingKey {
            case vaultID = "vaultId"
            case vaultName, isOutdated
        }

        init(vaultID: String, vaultName: String, isOutdated: Bool = false) {
            self.vaultID = vaultID
            self.vaultName = vaultName
            self.isOutdated = isOutdated
        }

        init(from decoder: Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            vaultID = try container.decode(String.self, forKey: .vaultID)
            vaultName = try container.decodeIfPresent(String.self, forKey: .vaultName) ?? ""
            isOutdated = try container.decodeIfPresent(Bool.self, forKey: .isOutdated) ?? false
        }
    }

    var id: String
    var name: String
    var createdAt: String
    var expiresAt: String
    var lastUsedAt: String
    var isExpired: Bool
    var requireApproval: Bool
    var vaults: [Vault]

    init(id: String, name: String, createdAt: String = "", expiresAt: String = "", lastUsedAt: String = "", isExpired: Bool = false, requireApproval: Bool = false, vaults: [Vault] = []) {
        self.id = id
        self.name = name
        self.createdAt = createdAt
        self.expiresAt = expiresAt
        self.lastUsedAt = lastUsedAt
        self.isExpired = isExpired
        self.requireApproval = requireApproval
        self.vaults = vaults
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        name = try container.decodeIfPresent(String.self, forKey: .name) ?? ""
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt) ?? ""
        expiresAt = try container.decodeIfPresent(String.self, forKey: .expiresAt) ?? ""
        lastUsedAt = try container.decodeIfPresent(String.self, forKey: .lastUsedAt) ?? ""
        isExpired = try container.decodeIfPresent(Bool.self, forKey: .isExpired) ?? false
        requireApproval = try container.decodeIfPresent(Bool.self, forKey: .requireApproval) ?? false
        vaults = try container.decodeIfPresent([Vault].self, forKey: .vaults) ?? []
    }

    var expiryDate: Date? { PhoneApproval.parseDate(expiresAt) }
    var lastUsedDate: Date? { PhoneApproval.parseDate(lastUsedAt) }

    /// The line under the name: when it expires and when it was last used.
    func describeStatus(at date: Date = Date()) -> String {
        let expiry: String
        if isExpired {
            expiry = "Expired"
        } else if let expiryDate {
            expiry = "Expires \(expiryDate.formatted(date: .abbreviated, time: .omitted))"
        } else {
            expiry = ""
        }
        let use = lastUsedDate.map { "Last used \($0.formatted(.relative(presentation: .named, unitsStyle: .wide)))" } ?? "Never used"
        return [expiry, use].filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// CreatedServiceAccount carries the token, which Hisar shows once and never stores.
struct CreatedServiceAccount: Codable, Hashable {
    var serviceAccount: ServiceAccount
    var token: String
    var grantErrors: [String]

    init(serviceAccount: ServiceAccount, token: String, grantErrors: [String] = []) {
        self.serviceAccount = serviceAccount
        self.token = token
        self.grantErrors = grantErrors
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        serviceAccount = try container.decode(ServiceAccount.self, forKey: .serviceAccount)
        token = try container.decode(String.self, forKey: .token)
        grantErrors = try container.decodeIfPresent([String].self, forKey: .grantErrors) ?? []
    }
}

/// ServiceAccountRevocation says how many vaults Hisar rotated because the service account held their key.
struct ServiceAccountRevocation: Codable, Hashable {
    var rotatedCount: Int
    var rotationError: String

    init(rotatedCount: Int = 0, rotationError: String = "") {
        self.rotatedCount = rotatedCount
        self.rotationError = rotationError
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        rotatedCount = try container.decodeIfPresent(Int.self, forKey: .rotatedCount) ?? 0
        rotationError = try container.decodeIfPresent(String.self, forKey: .rotationError) ?? ""
    }

    /// The sentence after a vault is taken back or a service account is deleted; empty when nothing was rotated.
    var sentence: String {
        if !rotationError.isEmpty {
            return "Hisar will rotate the keys it held on its next sync: \(rotationError)"
        }
        switch rotatedCount {
        case 0: return ""
        case 1: return "Rotated the key of 1 vault it could read."
        default: return "Rotated the keys of \(rotatedCount) vaults it could read."
        }
    }
}

/// ServiceAccountLogic holds the rules the screen shares with its tests.
enum ServiceAccountLogic {
    static let allLifetimeDays = [7, 30, 90, 180, 366]
    static let defaultLifetimeDays = 90
    static let tokenWarning = "Anyone with this token can read these vaults until it expires. Hisar shows it only now."

    /// Only shared and organization vaults the user owns can be given to a service account.
    static func listGrantableVaults(_ allVault: [VaultSummary], excluding serviceAccount: ServiceAccount? = nil) -> [VaultSummary] {
        allVault.filter { vault in
            vault.role == "owner" && vault.type != VaultSummary.typePersonal
                && !(serviceAccount?.vaults.contains { $0.vaultID == vault.id && !$0.isOutdated } ?? false)
        }
    }

    static func describeLifetime(days: Int) -> String {
        days == 366 ? "1 year" : "\(days) days"
    }
}
