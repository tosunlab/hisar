import XCTest
@testable import Hisar

@MainActor
final class TrashTests: XCTestCase {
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

    func testDecodesTrashedItemsFromGo() throws {
        let json = #"[{"item":{"id":"i1","title":"GitHub","category":"login"},"deletedAt":"2026-12-01T09:00:00Z","expiresAt":"2026-12-31T09:00:00Z"}]"#
        let allTrashedItem = try JSONDecoder().decode([TrashedItem].self, from: Data(json.utf8))
        XCTAssertEqual(allTrashedItem.map(\.id), ["i1"])
        XCTAssertEqual(allTrashedItem.first?.item.title, "GitHub")
        XCTAssertNotNil(allTrashedItem.first?.deletedDate)
        XCTAssertEqual(allTrashedItem.first?.expiryDate, ISO8601DateFormatter().date(from: "2026-12-31T09:00:00Z"))
    }

    func testRestorableForCountsTheDaysLeft() {
        let expiry = ISO8601DateFormatter().date(from: "2026-12-31T09:00:00Z")!
        let trashedItem = TrashedItem(item: ItemDetail(id: "i1", title: "GitHub"), deletedAt: "2026-12-01T09:00:00Z", expiresAt: "2026-12-31T09:00:00Z")
        XCTAssertEqual(trashedItem.restorableFor(now: expiry.addingTimeInterval(-30 * 86_400)), "30 days left to restore")
        XCTAssertEqual(trashedItem.restorableFor(now: expiry.addingTimeInterval(-86_400 - 60)), "2 days left to restore")
        XCTAssertEqual(trashedItem.restorableFor(now: expiry.addingTimeInterval(-60)), "1 day left to restore")
        XCTAssertEqual(trashedItem.restorableFor(now: expiry), "Can no longer be restored")
        let unreadable = TrashedItem(item: ItemDetail(id: "i1", title: "GitHub"), deletedAt: "", expiresAt: "")
        XCTAssertEqual(unreadable.restorableFor(), "")
    }

    func testDeletedItemIsListedInRecentlyDeletedWithoutSecrets() async {
        let model = await createUnlockedModel()
        let isDeleted = await model.deleteItem(vaultID: "personal", itemID: "github")
        XCTAssertTrue(isDeleted)
        let allTrashedItem = await model.listAllTrashedItem(vaultID: "personal")
        XCTAssertEqual(allTrashedItem?.map(\.item.title), ["GitHub"])
        XCTAssertEqual(allTrashedItem?.first?.item.password, "")
        XCTAssertEqual(allTrashedItem?.first?.restorableFor(), "30 days left to restore")
        let allFamilyTrashedItem = await model.listAllTrashedItem(vaultID: "family")
        XCTAssertEqual(allFamilyTrashedItem, [])
    }

    func testRestoringAnItemPutsItBackInItsVault() async {
        let model = await createUnlockedModel()
        let isDeleted = await model.deleteItem(vaultID: "personal", itemID: "github")
        XCTAssertTrue(isDeleted)
        XCTAssertFalse(model.listAllItemReference(vaultID: "personal").contains { $0.item.id == "github" })

        let restored = await model.restoreItem(vaultID: "personal", itemID: "github")
        XCTAssertEqual(restored?.id, "github")
        XCTAssertEqual(model.noticeMessage, "Restored GitHub.")
        XCTAssertTrue(model.listAllItemReference(vaultID: "personal").contains { $0.item.id == "github" }, "the item keeps its ID")
        let allTrashedItem = await model.listAllTrashedItem(vaultID: "personal")
        XCTAssertEqual(allTrashedItem, [])
    }

    func testReadersSeeRecentlyDeletedButCannotRestore() async {
        let model = await createUnlockedModel()
        XCTAssertTrue(model.canRestoreItem(vaultID: "personal"))
        XCTAssertTrue(model.canRestoreItem(vaultID: "family"))
        let reader = VaultSummary(id: "docs", name: "Docs", type: "shared", role: Member.vaultRoleReader, itemCount: 0)
        backend.allVault.append(reader)
        backend.allTrashedItemByVaultID["docs"] = [TrashedItem(item: ItemDetail(id: "runbook", title: "Runbook"), deletedAt: "2026-12-01T09:00:00Z", expiresAt: "2026-12-31T09:00:00Z")]
        await model.refreshAll()
        XCTAssertFalse(model.canRestoreItem(vaultID: "docs"))
        let allTrashedItem = await model.listAllTrashedItem(vaultID: "docs")
        XCTAssertEqual(allTrashedItem?.map(\.id), ["runbook"])

        var failure: String?
        let restored = await model.restoreItem(vaultID: "docs", itemID: "runbook") { failure = $0 }
        XCTAssertNil(restored)
        XCTAssertEqual(failure, "Only owners and editors can change items in this vault.")
    }

    func testRecentlyDeletedShowsWhyItCouldNotLoad() async {
        let model = await createUnlockedModel()
        backend.listTrashErrorMessage = "update the Hisar server to restore deleted items"
        var failure: String?
        let allTrashedItem = await model.listAllTrashedItem(vaultID: "personal") { failure = $0 }
        XCTAssertNil(allTrashedItem)
        XCTAssertEqual(failure, "update the Hisar server to restore deleted items")
    }
}
