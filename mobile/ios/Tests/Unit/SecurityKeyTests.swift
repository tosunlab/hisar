import AuthenticationServices
import XCTest
@testable import Hisar

@MainActor
final class SecurityKeyTests: XCTestCase {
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

    func testSecurityKeyAddNeedsTheMasterPasswordThenUnlocks() async {
        let model = await createUnlockedModel()
        XCTAssertTrue(model.status.securityKeyAvailable)
        let isAddedWithWrongPassword = await model.addSecurityKey(password: "wrong", name: "YubiKey")
        XCTAssertFalse(isAddedWithWrongPassword)
        XCTAssertEqual(model.errorMessage, "The master password is incorrect.")
        XCTAssertTrue(model.allSecurityKey.isEmpty)

        let isAdded = await model.addSecurityKey(password: FakeBackend.password, name: "YubiKey 5C NFC")
        XCTAssertTrue(isAdded)
        XCTAssertEqual(model.allSecurityKey.map(\.name), ["YubiKey 5C NFC"])
        XCTAssertEqual(model.noticeMessage, "YubiKey 5C NFC can now unlock Hisar on this iPhone")

        model.lock()
        XCTAssertTrue(model.status.securityKeyReady)
        let isUnlocked = await model.unlockWithSecurityKey()
        XCTAssertTrue(isUnlocked)
        XCTAssertEqual(model.screen, .unlocked)
        XCTAssertFalse(model.status.securityKeyReady)
    }

    func testSecurityKeyUnlockNeedsAnAddedKey() async {
        let model = await createUnlockedModel()
        model.lock()
        XCTAssertFalse(model.status.securityKeyReady)
        let isUnlocked = await model.unlockWithSecurityKey()
        XCTAssertFalse(isUnlocked)
        XCTAssertFalse(backend.allCallName.contains("unlockWithSecurityKey"))
    }

    func testCancelledSecurityKeyStaysLockedWithoutAnError() async {
        let model = await createUnlockedModel()
        _ = await model.addSecurityKey(password: FakeBackend.password, name: "YubiKey")
        model.lock()
        let bridged = HisarKitBackend.convertError(BackendError(message: "security-key-cancelled: the security key check was cancelled"), biometryName: "Face ID")
        XCTAssertEqual(bridged.code, BackendError.securityKeyCancelled)
        backend.securityKeyError = bridged
        let isCancelled = await model.unlockWithSecurityKey()
        XCTAssertFalse(isCancelled)
        XCTAssertEqual(model.screen, .locked)
        XCTAssertNil(model.errorMessage)

        backend.securityKeyError = BackendError(message: "This security key is not set up to unlock Hisar on this device.")
        let isWrongKey = await model.unlockWithSecurityKey()
        XCTAssertFalse(isWrongKey)
        XCTAssertEqual(model.screen, .locked)
        XCTAssertEqual(model.errorMessage, "This security key is not set up to unlock Hisar on this device.")
        backend.securityKeyError = nil
        let isUnlockedWithPassword = await model.unlock(password: FakeBackend.password)
        XCTAssertTrue(isUnlockedWithPassword)
    }

    func testSecurityKeysCanBeRenamedAndRemoved() async {
        let model = await createUnlockedModel()
        _ = await model.addSecurityKey(password: FakeBackend.password, name: "Primary")
        _ = await model.addSecurityKey(password: FakeBackend.password, name: "Backup")
        let isRenamed = await model.renameSecurityKey(id: model.allSecurityKey[1].id, name: "Drawer")
        XCTAssertTrue(isRenamed)
        XCTAssertEqual(model.allSecurityKey.map(\.name), ["Primary", "Drawer"])
        let isRemoved = await model.removeSecurityKey(model.allSecurityKey[0])
        XCTAssertTrue(isRemoved)
        XCTAssertEqual(model.allSecurityKey.map(\.name), ["Drawer"])
        XCTAssertEqual(model.status.securityKeyCount, 1)
        XCTAssertEqual(model.noticeMessage, "Primary no longer unlocks Hisar on this iPhone")
    }

    func testSignOutForgetsSecurityKeys() async {
        let model = await createUnlockedModel()
        _ = await model.addSecurityKey(password: FakeBackend.password, name: "YubiKey")
        _ = await model.signOut()
        XCTAssertEqual(model.status.securityKeyCount, 0)
        XCTAssertTrue(backend.allSecurityKey.isEmpty)
    }

    func testSecurityKeyStatusDecodesWithoutTheNewFields() throws {
        let older = try JSONDecoder().decode(VaultStatus.self, from: Data(#"{"state":"locked","biometricReady":true}"#.utf8))
        XCTAssertFalse(older.securityKeyAvailable)
        XCTAssertFalse(older.securityKeyReady)
        let current = try JSONDecoder().decode(VaultStatus.self, from: Data(#"{"state":"locked","securityKeyAvailable":true,"securityKeyCount":2,"securityKeyReady":true}"#.utf8))
        XCTAssertTrue(current.securityKeyReady)
        XCTAssertEqual(current.securityKeyCount, 2)
    }

    func testSecurityKeySummaryDescribesItsPINAndDates() throws {
        let key = try JSONDecoder().decode(SecurityKeySummary.self, from: Data(#"{"id":"k1","name":"YubiKey","isUserVerified":true,"addedAt":"2026-11-02T09:30:00Z","lastUsedAt":"2027-01-01T18:12:00.5Z"}"#.utf8))
        XCTAssertTrue(key.details.hasPrefix("Asks for its PIN · Added "))
        XCTAssertTrue(key.details.contains("Last used "))
        let touchOnly = SecurityKeySummary(id: "k2", name: "Backup", isUserVerified: false, addedAt: "2026-11-02T09:30:00Z")
        XCTAssertTrue(touchOnly.details.hasPrefix("Touch only · Added "))
    }

    func testSecurityKeyAsksForThePINOnlyWhereItWasAddedWithIt() {
        XCTAssertEqual(SecurityKeyAuthenticator.chooseUserVerification([true, true]), .required)
        XCTAssertEqual(SecurityKeyAuthenticator.chooseUserVerification([false]), .discouraged)
        XCTAssertEqual(SecurityKeyAuthenticator.chooseUserVerification([true, false]), .preferred)
    }

    func testSecurityKeyErrorsCarryHisarKitCodes() {
        XCTAssertTrue(SecurityKeyAuthenticator.convert(ASAuthorizationError(.canceled)).localizedDescription.hasPrefix("cancelled: "))
        XCTAssertTrue(SecurityKeyAuthenticator.convert(ASAuthorizationError(.matchedExcludedCredential)).localizedDescription.hasPrefix("already-added: "))
        XCTAssertTrue(SecurityKeyAuthenticator.convert(SecurityKeyError.unsupported).localizedDescription.hasPrefix("unsupported: "))
    }
}
