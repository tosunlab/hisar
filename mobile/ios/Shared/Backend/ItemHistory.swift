import Foundation

/// One version of an item in its history (core/app ItemVersion), without its values; the backend gives them for one
/// version at a time. `updatedBy` is "You", another member's name or email, or empty.
struct ItemVersion: Codable, Hashable, Identifiable {
    var revision: String
    var updatedAt: String
    var updatedBy: String
    var title: String
    var isCurrent: Bool
    var isDeleted: Bool
    /// Sealed with a vault key this account doesn't have, so it has no values to show.
    var isUnavailable: Bool
    /// The fields that differ from the next older version this account can open; empty for the oldest one.
    var allChangedField: [String]

    var id: String { revision }

    enum CodingKeys: String, CodingKey {
        case revision, updatedAt, updatedBy, title, isCurrent, isDeleted, isUnavailable
        case allChangedField = "changedFields"
    }

    init(revision: String, updatedAt: String, updatedBy: String = "", title: String = "", isCurrent: Bool = false, isDeleted: Bool = false, isUnavailable: Bool = false, allChangedField: [String] = []) {
        self.revision = revision
        self.updatedAt = updatedAt
        self.updatedBy = updatedBy
        self.title = title
        self.isCurrent = isCurrent
        self.isDeleted = isDeleted
        self.isUnavailable = isUnavailable
        self.allChangedField = allChangedField
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        revision = try container.decode(String.self, forKey: .revision)
        updatedAt = try container.decodeIfPresent(String.self, forKey: .updatedAt) ?? ""
        updatedBy = try container.decodeIfPresent(String.self, forKey: .updatedBy) ?? ""
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        isCurrent = try container.decodeIfPresent(Bool.self, forKey: .isCurrent) ?? false
        isDeleted = try container.decodeIfPresent(Bool.self, forKey: .isDeleted) ?? false
        isUnavailable = try container.decodeIfPresent(Bool.self, forKey: .isUnavailable) ?? false
        allChangedField = try container.decodeIfPresent([String].self, forKey: .allChangedField) ?? []
    }

    /// A deletion and a version sealed with a key this account doesn't have have no values to show.
    var canOpen: Bool { !isDeleted && !isUnavailable }

    var updatedDate: Date? { ISO8601DateFormatter().date(from: updatedAt) }

    /// When the version was saved and by whom, such as "Dec 29, 2026 at 10:04 AM by You".
    func describeSaved(timeZone: TimeZone = .current) -> String {
        var style = Date.FormatStyle(date: .abbreviated, time: .shortened)
        style.timeZone = timeZone
        let time = updatedDate.map { $0.formatted(style) } ?? updatedAt
        return updatedBy.isEmpty ? time : "\(time) by \(updatedBy)"
    }

    /// What the version changed from the one before it, as its line in the history.
    func describeChanges(isOldest: Bool) -> String {
        if isDeleted { return "Deleted" }
        if isUnavailable { return "Saved with a vault key you don't have" }
        if !allChangedField.isEmpty { return "Changed \(allChangedField.joined(separator: ", "))" }
        return isOldest ? "Oldest version kept" : "No changes to fields"
    }
}

/// An item's history, newest first (core/app ItemVersionList). Readers of the vault view versions but can't restore them.
struct ItemVersionList: Codable, Hashable {
    var allVersion: [ItemVersion]
    var canRestore: Bool

    enum CodingKeys: String, CodingKey {
        case allVersion = "versions"
        case canRestore
    }

    init(allVersion: [ItemVersion] = [], canRestore: Bool = false) {
        self.allVersion = allVersion
        self.canRestore = canRestore
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        allVersion = try container.decodeIfPresent([ItemVersion].self, forKey: .allVersion) ?? []
        canRestore = try container.decodeIfPresent(Bool.self, forKey: .canRestore) ?? false
    }

    static let readerRestoreMessage = "Only owners and editors of this vault can restore a version."

    static func restoreConfirmationMessage(title: String) -> String {
        "It becomes the current version of “\(title)” on all devices with access. The current version stays in the history."
    }
}

/// One value a version of an item holds; concealed values are secrets, hidden until revealed.
struct ItemVersionRow: Hashable {
    var name: String
    var value: String
    var isConcealed: Bool

    /// What a version holds, in the order the item view shows it, leaving out empty values; the Mac's History lists the
    /// same rows.
    static func build(item: ItemDetail) -> [ItemVersionRow] {
        var allRow: [ItemVersionRow] = []
        func add(_ name: String, _ value: String?, isConcealed: Bool = false) {
            if let value, !value.isEmpty { allRow.append(ItemVersionRow(name: name, value: value, isConcealed: isConcealed)) }
        }
        func addAddress(_ address: ItemAddress) {
            for namedValue in address.allNamedValue { add(namedValue.name, namedValue.value) }
        }
        add("Title", item.title)
        if let card = item.card {
            add(CardFieldName.cardholder, card.cardholder)
            add(CardFieldName.type, card.type)
            add(CardFieldName.number, card.number, isConcealed: true)
            add(CardFieldName.expiry, card.expiry)
            add(CardFieldName.securityCode, card.securityCode, isConcealed: true)
            add(CardFieldName.pin, card.pin, isConcealed: true)
            addAddress(card.postalAddress)
            add(CardFieldName.billingAddress, card.billingAddress)
        }
        if let identity = item.identity {
            add(IdentityFieldName.firstName, identity.firstName)
            add(IdentityFieldName.middleName, identity.middleName)
            add(IdentityFieldName.lastName, identity.lastName)
            add(IdentityFieldName.birthDate, identity.birthDate)
            add(IdentityFieldName.email, identity.email)
            add(IdentityFieldName.phone, identity.phone)
            addAddress(identity.postalAddress)
            add(IdentityFieldName.address, identity.address)
            add(IdentityFieldName.passportNumber, identity.passportNumber, isConcealed: true)
            add(IdentityFieldName.driversLicenseNumber, identity.driversLicenseNumber, isConcealed: true)
            add(IdentityFieldName.nationalIDNumber, identity.nationalIDNumber, isConcealed: true)
        }
        if let credential = item.apiCredential {
            add(APICredentialFieldName.service, credential.service)
            add(APICredentialFieldName.keyID, credential.keyID)
            add(APICredentialFieldName.secret, credential.secret, isConcealed: true)
            add(APICredentialFieldName.host, credential.host)
            add(APICredentialFieldName.expiry, credential.expiry)
        }
        if let address = item.address {
            addAddress(address)
        }
        if let license = item.softwareLicense {
            add(SoftwareLicenseFieldName.product, license.product)
            add(SoftwareLicenseFieldName.version, license.version)
            add(SoftwareLicenseFieldName.licenseKey, license.licenseKey, isConcealed: true)
            add(SoftwareLicenseFieldName.licensedTo, license.licensedTo)
            add(SoftwareLicenseFieldName.email, license.email)
            add(SoftwareLicenseFieldName.purchaseDate, license.purchaseDate)
            add(SoftwareLicenseFieldName.downloadURL, license.downloadURL)
        }
        if let server = item.server {
            add(ServerFieldName.host, server.host)
            add(ServerFieldName.port, server.port)
        }
        if let database = item.database {
            add(DatabaseFieldName.engine, database.engineName)
            add(DatabaseFieldName.host, database.host)
            add(DatabaseFieldName.port, database.port)
            add(DatabaseFieldName.name, database.name)
            add(DatabaseFieldName.options, database.options)
        }
        add("Username", item.username)
        add("Password", item.password, isConcealed: true)
        for url in item.allURL { add("Website", url) }
        add("One-time code setup key", item.oneTimePassword, isConcealed: true)
        for field in item.allField { add(field.name, field.value, isConcealed: field.concealed) }
        add("Notes", item.notes)
        return allRow
    }
}
