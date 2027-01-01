import XCTest
@testable import Hisar

@MainActor
final class ItemHistoryTests: XCTestCase {
    private var backend: FakeBackend!

    override func setUp() async throws {
        backend = FakeBackend()
    }

    private func createUnlockedModel() async -> AppModel {
        backend.seedSignedIn()
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore())
        await model.start { self.backend }?.value
        return model
    }

    /// GitHub as the fake seeds it, and an older version with another password and notes.
    private func seedGitHubHistory() throws -> (older: ItemDetail, current: ItemDetail) {
        let current = try backend.getItem(vaultID: "personal", itemID: "github")
        var older = current
        older.revision = "r0"
        older.password = "old-github-password"
        older.notes = ""
        older.allPasskey = []
        backend.allItemHistoryByItemID["github"] = [
            FakeItemVersion(unavailableRevision: "r-1"),
            FakeItemVersion(item: older, updatedAt: "2026-11-20T09:00:00Z", updatedBy: "Bob"),
            FakeItemVersion(item: current),
        ]
        return (older, current)
    }

    func testDecodesItemVersionListFromGo() throws {
        let json = #"{"versions":[{"revision":"r2","updatedAt":"2026-12-29T10:04:00Z","updatedBy":"You","title":"GitHub","isCurrent":true,"isDeleted":false,"isUnavailable":false,"changedFields":["Password","Notes"]},{"revision":"r1","updatedAt":"2026-12-01T09:00:00Z","updatedBy":"","title":"","isCurrent":false,"isDeleted":false,"isUnavailable":true,"changedFields":[]}],"canRestore":true}"#
        let list = try JSONDecoder().decode(ItemVersionList.self, from: Data(json.utf8))
        XCTAssertTrue(list.canRestore)
        XCTAssertEqual(list.allVersion.map(\.revision), ["r2", "r1"])
        XCTAssertEqual(list.allVersion.first?.allChangedField, ["Password", "Notes"])
        XCTAssertTrue(list.allVersion[0].canOpen)
        XCTAssertFalse(list.allVersion[1].canOpen)
        XCTAssertNotNil(list.allVersion[0].updatedDate)
        let empty = try JSONDecoder().decode(ItemVersionList.self, from: Data(#"{"versions":null}"#.utf8))
        XCTAssertEqual(empty, ItemVersionList())
    }

    func testVersionDescribesWhatChangedAndWho() {
        let changed = ItemVersion(revision: "r2", updatedAt: "2026-12-29T10:04:00Z", updatedBy: "Bob", allChangedField: ["Password", "Notes"])
        XCTAssertEqual(changed.describeChanges(isOldest: false), "Changed Password, Notes")
        XCTAssertEqual(ItemVersion(revision: "r1", updatedAt: "").describeChanges(isOldest: true), "Oldest version kept")
        XCTAssertEqual(ItemVersion(revision: "r1", updatedAt: "").describeChanges(isOldest: false), "No changes to fields")
        XCTAssertEqual(ItemVersion(revision: "r1", updatedAt: "", isUnavailable: true).describeChanges(isOldest: false), "Saved with a vault key you don't have")
        XCTAssertEqual(ItemVersion(revision: "r1", updatedAt: "", isDeleted: true).describeChanges(isOldest: false), "Deleted")
        let saved = changed.describeSaved(timeZone: TimeZone(identifier: "UTC")!)
        XCTAssertTrue(saved.hasSuffix(" by Bob"), saved)
        XCTAssertTrue(saved.contains("2026"), saved)
        XCTAssertFalse(ItemVersion(revision: "r1", updatedAt: "2026-12-29T10:04:00Z").describeSaved().contains(" by "))
    }

    func testVersionRowsFollowTheItemAndConcealSecrets() {
        var card = ItemCard()
        card.cardholder = "Alice"
        card.number = "4111111111111111"
        let item = ItemDetail(
            title: "Visa", username: "alice", allURL: ["https://bank.example.com"], password: "secret", notes: "note",
            allField: [ItemField(name: "PIN", value: "1234", concealed: true), ItemField(name: "Branch", value: "Main", concealed: false)],
            card: card
        )
        let allRow = ItemVersionRow.build(item: item)
        XCTAssertEqual(allRow.map(\.name), ["Title", "Cardholder", "Card number", "Username", "Password", "Website", "PIN", "Branch", "Notes"])
        XCTAssertEqual(allRow.filter(\.isConcealed).map(\.name), ["Card number", "Password", "PIN"])
    }

    func testListingVersionsOfAnItem() async throws {
        let model = await createUnlockedModel()
        _ = try seedGitHubHistory()
        let list = await model.loadItemVersions(vaultID: "personal", itemID: "github")
        XCTAssertEqual(list?.canRestore, true)
        XCTAssertEqual(list?.allVersion.map(\.revision), ["r1", "r0", "r-1"])
        XCTAssertEqual(list?.allVersion.first?.isCurrent, true)
        XCTAssertEqual(list?.allVersion.first?.allChangedField, ["Password", "Notes"])
        XCTAssertEqual(list?.allVersion.last?.isUnavailable, true)
        let older = await model.loadItemVersion(vaultID: "personal", itemID: "github", revision: "r0")
        XCTAssertEqual(older?.password, "old-github-password")
    }

    func testListingVersionsShowsTheFailure() async {
        let model = await createUnlockedModel()
        backend.listItemVersionErrorMessage = "cannot reach the Hisar server"
        var failure: String?
        let list = await model.loadItemVersions(vaultID: "personal", itemID: "github", onFailure: { failure = $0 })
        XCTAssertNil(list)
        XCTAssertNotNil(failure)
    }

    func testRestoringAVersionMakesItTheCurrentOne() async throws {
        let model = await createUnlockedModel()
        let (older, current) = try seedGitHubHistory()
        let restored = await model.restoreItemVersion(vaultID: "personal", itemID: "github", revision: older.revision)
        XCTAssertEqual(restored?.password, "old-github-password")
        XCTAssertNotEqual(restored?.revision, current.revision)
        XCTAssertEqual(restored?.allPasskey, current.allPasskey, "the item keeps its current passkeys")
        XCTAssertEqual(model.noticeMessage, "Version restored.")
        let summary = model.listAllItemReference(vaultID: "personal").first { $0.item.id == "github" }?.item
        XCTAssertEqual(summary?.revision, restored?.revision)
        XCTAssertEqual(summary?.password, "", "the vault's list keeps no secrets")
        XCTAssertEqual(try backend.getItem(vaultID: "personal", itemID: "github").password, "old-github-password")
        let list = await model.loadItemVersions(vaultID: "personal", itemID: "github")
        XCTAssertEqual(list?.allVersion.count, 4, "the replaced version stays in the history")
        XCTAssertEqual(list?.allVersion.first?.isCurrent, true)
    }

    func testReaderViewsButCannotRestoreAVersion() async throws {
        backend.seedSignedIn()
        backend.allVault = backend.allVault.map { vault in
            var vault = vault
            if vault.id == "family" { vault.role = Member.vaultRoleReader }
            return vault
        }
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore())
        await model.start { self.backend }?.value
        let current = try backend.getItem(vaultID: "family", itemID: "netflix")
        var older = current
        older.revision = "r0"
        older.password = "old-netflix-password"
        backend.allItemHistoryByItemID["netflix"] = [FakeItemVersion(item: older), FakeItemVersion(item: current)]

        let list = await model.loadItemVersions(vaultID: "family", itemID: "netflix")
        XCTAssertEqual(list?.canRestore, false)
        let version = await model.loadItemVersion(vaultID: "family", itemID: "netflix", revision: "r0")
        XCTAssertEqual(version?.password, "old-netflix-password")
        var failure: String?
        let restored = await model.restoreItemVersion(vaultID: "family", itemID: "netflix", revision: "r0", onFailure: { failure = $0 })
        XCTAssertNil(restored)
        XCTAssertNotNil(failure)
        XCTAssertEqual(try backend.getItem(vaultID: "family", itemID: "netflix").password, "netflix-password")
        XCTAssertEqual(ItemVersionList.readerRestoreMessage, "Only owners and editors of this vault can restore a version.")
    }
}
