import XCTest
@testable import Hisar

@MainActor
final class ServiceAccountTests: XCTestCase {
    private var backend: FakeBackend!

    override func setUp() async throws {
        backend = FakeBackend()
    }

    private func createUnlockedModel() async -> AppModel {
        backend.seedSignedIn()
        backend.allVault.append(VaultSummary(id: "deploy", name: "Deploy", type: VaultSummary.typeShared, role: Member.vaultRoleOwner, itemCount: 1))
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore())
        await model.start { self.backend }?.value
        return model
    }

    func testDecodesServiceAccountsFromGo() throws {
        let json = #"[{"id":"sa1","name":"GitHub deploy","createdAt":"2026-12-01T00:00:00Z","expiresAt":"2027-03-01T00:00:00Z","lastUsedAt":"","isExpired":false,"requireApproval":true,"vaults":[{"vaultId":"deploy","vaultName":"Deploy","isOutdated":true}]}]"#
        let allServiceAccount = try JSONDecoder().decode([ServiceAccount].self, from: Data(json.utf8))
        XCTAssertEqual(allServiceAccount.first?.name, "GitHub deploy")
        XCTAssertEqual(allServiceAccount.first?.requireApproval, true)
        XCTAssertEqual(allServiceAccount.first?.vaults, [ServiceAccount.Vault(vaultID: "deploy", vaultName: "Deploy", isOutdated: true)])
        XCTAssertNil(allServiceAccount.first?.lastUsedDate)
        XCTAssertTrue(allServiceAccount.first?.describeStatus().hasSuffix("Never used") ?? false)
        let created = try JSONDecoder().decode(CreatedServiceAccount.self, from: Data(#"{"serviceAccount":{"id":"sa1","name":"CI"},"token":"hisar_sa1.x","grantErrors":null}"#.utf8))
        XCTAssertEqual(created.token, "hisar_sa1.x")
        XCTAssertEqual(created.grantErrors, [])
    }

    func testOnlySharedVaultsTheUserOwnsCanBeGiven() {
        let allVault = [
            VaultSummary(id: "personal", name: "Personal", type: VaultSummary.typePersonal, role: Member.vaultRoleOwner, itemCount: 1),
            VaultSummary(id: "family", name: "Family", type: VaultSummary.typeShared, role: "editor", itemCount: 1),
            VaultSummary(id: "deploy", name: "Deploy", type: VaultSummary.typeShared, role: Member.vaultRoleOwner, itemCount: 1),
            VaultSummary(id: "acme", name: "Acme", type: VaultSummary.typeOrganization, role: Member.vaultRoleOwner, itemCount: 1),
        ]
        XCTAssertEqual(ServiceAccountLogic.listGrantableVaults(allVault).map(\.id), ["deploy", "acme"])
        let reading = ServiceAccount(id: "sa1", name: "CI", vaults: [ServiceAccount.Vault(vaultID: "deploy", vaultName: "Deploy")])
        XCTAssertEqual(ServiceAccountLogic.listGrantableVaults(allVault, excluding: reading).map(\.id), ["acme"])
        let outdated = ServiceAccount(id: "sa1", name: "CI", vaults: [ServiceAccount.Vault(vaultID: "deploy", vaultName: "Deploy", isOutdated: true)])
        XCTAssertEqual(ServiceAccountLogic.listGrantableVaults(allVault, excluding: outdated).map(\.id), ["deploy", "acme"], "a rotated vault can be given again")
    }

    func testCreatingAServiceAccountReturnsItsTokenOnce() async {
        let model = await createUnlockedModel()
        let created = await model.createServiceAccount(name: "  GitHub deploy ", lifetimeDays: 30, isApprovalRequired: true, vaultIDs: ["deploy"])
        XCTAssertEqual(created?.token, "hisar_sa1.service-account-1.secret.server")
        XCTAssertEqual(created?.serviceAccount.requireApproval, true)
        XCTAssertEqual(backend.lastCreatedServiceAccountRequest?.name, "GitHub deploy")
        XCTAssertEqual(backend.lastCreatedServiceAccountRequest?.lifetimeDays, 30)
        XCTAssertEqual(backend.lastCreatedServiceAccountRequest?.vaultIDs, ["deploy"])
        let listed = await model.loadAllServiceAccount()
        XCTAssertEqual(listed?.map(\.name), ["GitHub deploy"])
        XCTAssertEqual(ServiceAccountLogic.tokenWarning, "Anyone with this token can read these vaults until it expires. Hisar shows it only now.")
    }

    func testFailedCreationShowsTheServersSentence() async {
        let model = await createUnlockedModel()
        backend.serviceAccountErrorMessage = "You have created as many service accounts as one account can."
        let created = await model.createServiceAccount(name: "CI", lifetimeDays: 90, isApprovalRequired: false, vaultIDs: [])
        XCTAssertNil(created)
        XCTAssertEqual(model.errorMessage, "You have created as many service accounts as one account can.")
    }

    func testGrantRevokeRequireApprovalAndDelete() async {
        let model = await createUnlockedModel()
        let created = await model.createServiceAccount(name: "CI", lifetimeDays: 90, isApprovalRequired: false, vaultIDs: [])
        guard let serviceAccount = created?.serviceAccount, let deploy = model.allVault.first(where: { $0.id == "deploy" }) else {
            return XCTFail("no service account")
        }

        let isGranted = await model.grantServiceAccountVault(serviceAccount, vault: deploy)
        XCTAssertTrue(isGranted)
        XCTAssertEqual(model.noticeMessage, "CI can now read Deploy.")
        XCTAssertEqual(backend.allServiceAccount.first?.vaults.map(\.vaultID), ["deploy"])

        let isRevoked = await model.revokeServiceAccountVault(serviceAccount, vault: ServiceAccount.Vault(vaultID: "deploy", vaultName: "Deploy"))
        XCTAssertTrue(isRevoked)
        XCTAssertEqual(model.noticeMessage, "CI can no longer read Deploy. Rotated the key of 1 vault it could read.")

        let isRequired = await model.requireServiceAccountApproval(serviceAccount)
        XCTAssertTrue(isRequired)
        XCTAssertEqual(backend.allServiceAccount.first?.requireApproval, true)

        let isDeleted = await model.deleteServiceAccount(serviceAccount)
        XCTAssertTrue(isDeleted)
        XCTAssertEqual(model.noticeMessage, "Deleted CI. Its token no longer works.")
        XCTAssertEqual(backend.allServiceAccount, [])
    }

    func testServiceAccountSignInRequestDescribesItsVaultsAndRunner() throws {
        let json = #"{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"GitHub deploy","expiresAt":"2027-01-01T00:03:00Z","kind":"service-account","purpose":"sign in to read secrets","host":"203.0.113.7","context":"GitHub Actions · acme/api","serviceAccountName":"GitHub deploy","vaultNames":["Deploy","Staging"]}"#
        let approval = try JSONDecoder().decode(PhoneApproval.self, from: Data(json.utf8))
        XCTAssertTrue(approval.isServiceAccount)
        XCTAssertEqual(approval.summary, "GitHub deploy wants to sign in and read secrets")
        XCTAssertEqual(approval.bannerTitle, "Service account “GitHub deploy” is asking to sign in")
        XCTAssertEqual(approval.detailLine, "Deploy, Staging")
        XCTAssertEqual(approval.approvalNote, "Approving lets this one sign-in read these vaults for up to 1 hour. Deny it if you did not start it.")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["Vaults", "IP address", "Reported by the runner", "Lasts"])
        XCTAssertEqual(approval.allDetailRow.first?.value, "Deploy\nStaging")
        XCTAssertFalse(approval.isRememberable)
    }
}
