import XCTest
@testable import Hisar

@MainActor
final class AttachmentTests: XCTestCase {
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

    private func writePickedFile(name: String, content: Data) throws -> URL {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        addTeardownBlock { try? FileManager.default.removeItem(at: directory) }
        let fileURL = directory.appendingPathComponent(name)
        try content.write(to: fileURL)
        return fileURL
    }

    private func listAttachmentFile() -> [String] {
        (try? FileManager.default.subpathsOfDirectory(atPath: AppModel.attachmentDirectory.path)) ?? []
    }

    func testDecodesItemAttachmentsFromGo() throws {
        let json = #"{"id":"i1","title":"Passport","attachments":[{"id":"a1","name":"scan.pdf","size":2048,"createdAt":"2026-12-01T09:00:00Z"}]}"#
        let item = try JSONDecoder().decode(ItemDetail.self, from: Data(json.utf8))
        XCTAssertEqual(item.allAttachment, [ItemAttachment(id: "a1", name: "scan.pdf", size: 2048, createdAt: "2026-12-01T09:00:00Z")])
        XCTAssertEqual(item.allAttachment.first?.formattedSize, ByteCountFormatter.string(fromByteCount: 2048, countStyle: .file))
        XCTAssertNotNil(item.allAttachment.first?.createdDate)
        let withoutAttachments = try JSONDecoder().decode(ItemDetail.self, from: Data(#"{"id":"i1"}"#.utf8))
        XCTAssertEqual(withoutAttachments.allAttachment, [])
    }

    func testAttachmentRemovalDescribesVaultWideConsequences() {
        let attachment = ItemAttachment(id: "a1", name: "scan.pdf", size: 1, createdAt: "")
        XCTAssertEqual(attachment.removalMessage(vault: VaultSummary(id: "p", name: "Personal", type: "personal", role: "owner", itemCount: 0)),
                       "It is removed from all your devices. It can't be undone.")
        XCTAssertEqual(attachment.removalMessage(vault: VaultSummary(id: "w", name: "Work", type: "shared", role: "editor", itemCount: 0)),
                       "It is removed from Work for everyone with access to the vault. It can't be undone.")
    }

    func testAttachingAPickedFileCopiesItAndDeletesTheCopy() async throws {
        let model = await createUnlockedModel()
        let picked = try writePickedFile(name: "deploy key.pem", content: Data("key".utf8))
        let updated = await model.addAttachment(vaultID: "personal", itemID: "github", pickedURL: picked)
        XCTAssertEqual(updated?.allAttachment.map(\.name), ["deploy key.pem"])
        XCTAssertEqual(model.noticeMessage, "File attached.")
        XCTAssertTrue(FileManager.default.fileExists(atPath: picked.path), "the picked file stays where it was")
        XCTAssertEqual(listAttachmentFile(), [], "the temporary copy is deleted")
        XCTAssertNil(model.attachmentProgress)
        XCTAssertEqual(model.listAllItemReference(vaultID: "personal").first { $0.item.id == "github" }?.item.allAttachment.count, 1)
    }

    func testAttachingRefusesAFileLargerThan100MB() async throws {
        let model = await createUnlockedModel()
        var failure: String?
        let updated = await model.addAttachment(vaultID: "personal", itemID: "github", data: Data(count: Int(ItemAttachment.maximumSize) + 1), name: "big.bin", onFailure: { failure = $0 })
        XCTAssertNil(updated)
        XCTAssertEqual(failure, AppModel.attachmentTooLargeMessage)
        XCTAssertFalse(backend.allCallName.contains("addAttachment"))
    }

    func testAttachingShowsTheServersRefusal() async throws {
        backend.addAttachmentErrorMessage = "This vault's attachments are full. Remove attachments you no longer need, then try again."
        let model = await createUnlockedModel()
        var failure: String?
        let updated = await model.addAttachment(vaultID: "personal", itemID: "github", data: Data("x".utf8), name: "x.txt", onFailure: { failure = $0 })
        XCTAssertNil(updated)
        XCTAssertEqual(failure, backend.addAttachmentErrorMessage)
        XCTAssertEqual(listAttachmentFile(), [])
    }

    func testOpeningAnAttachmentPreparesAFileAndDiscardsIt() async throws {
        let model = await createUnlockedModel()
        let added = await model.addAttachment(vaultID: "personal", itemID: "github", data: Data("scan".utf8), name: "scan.pdf")
        let attachment = try XCTUnwrap(added?.allAttachment.first)
        let prepared = await model.prepareAttachmentFile(vaultID: "personal", itemID: "github", attachmentID: attachment.id)
        let fileURL = try XCTUnwrap(prepared)
        XCTAssertEqual(fileURL.lastPathComponent, "scan.pdf")
        XCTAssertEqual(try Data(contentsOf: fileURL), Data("scan".utf8))
        model.discardAttachmentFile(fileURL)
        XCTAssertEqual(listAttachmentFile(), [])
    }

    func testRemovingAnAttachment() async throws {
        let model = await createUnlockedModel()
        let added = await model.addAttachment(vaultID: "personal", itemID: "github", data: Data("scan".utf8), name: "scan.pdf")
        let attachment = try XCTUnwrap(added?.allAttachment.first)
        let removed = await model.removeAttachment(vaultID: "personal", itemID: "github", attachmentID: attachment.id)
        XCTAssertEqual(removed?.allAttachment, [])
        XCTAssertEqual(model.noticeMessage, "Attachment removed.")
    }

    func testLockingDeletesAttachmentFiles() async throws {
        let model = await createUnlockedModel()
        let added = await model.addAttachment(vaultID: "personal", itemID: "github", data: Data("scan".utf8), name: "scan.pdf")
        let attachment = try XCTUnwrap(added?.allAttachment.first)
        _ = await model.prepareAttachmentFile(vaultID: "personal", itemID: "github", attachmentID: attachment.id)
        XCTAssertFalse(listAttachmentFile().isEmpty)
        model.lock()
        XCTAssertEqual(listAttachmentFile(), [])
    }

    func testPhotoNamesSortByTime() throws {
        var components = DateComponents(calendar: Calendar.current, year: 2026, month: 12, day: 1, hour: 9, minute: 41, second: 5)
        components.timeZone = TimeZone.current
        let date = try XCTUnwrap(components.date)
        XCTAssertEqual(AttachmentSection.photoName(date: date), "Photo 2026-12-01 09.41.05")
    }
}
