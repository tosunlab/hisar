import Combine
import UIKit
import XCTest
@testable import Hisar

@MainActor
final class PhoneApprovalTests: XCTestCase {
    private var backend: FakeBackend!
    private var currentDate = Date(timeIntervalSince1970: 1_800_000_000)

    override func setUp() async throws {
        backend = FakeBackend()
    }

    private func createApproval(requestID: String = "0123456789abcdef0123456789abcdef", secondsLeft: TimeInterval = 45, kind: String = PhoneApproval.kindSSH, isForwarded: Bool = false) -> PhoneApproval {
        PhoneApproval(
            requestID: requestID, requesterDeviceName: "Alper's MacBook Pro", expiresAt: ISO8601DateFormatter().string(from: currentDate.addingTimeInterval(secondsLeft)),
            kind: kind, appName: "Terminal", purpose: "push to git.tryhisar.com", host: "git.tryhisar.com:22", commandLine: "git push origin main",
            repositoryPath: "~/src/core", keyName: "hisar gitlab", isForwarded: isForwarded, forwardedFromHost: isForwarded ? "build.example.com" : ""
        )
    }

    // createUnlockedModel is a launch with the app in the foreground: unlocking lists the open requests at once.
    private func createUnlockedModel(allApproval: [PhoneApproval]) async -> AppModel {
        backend.seedSignedIn()
        backend.allPendingApproval = allApproval
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore(), getCurrentDate: { [unowned self] in currentDate })
        await model.start { self.backend }?.value
        await model.refreshPendingApproval()
        return model
    }

    private func createReviewingModel(allApproval: [PhoneApproval]) async -> AppModel {
        let model = await createUnlockedModel(allApproval: allApproval)
        if let first = model.allPendingApproval.first {
            model.reviewApproval(first)
        }
        return model
    }

    func testFailedApprovalListingKeepsKnownRequests() async {
        backend.seedSignedIn()
        backend.listAllPendingApprovalErrorMessage = "Offline"
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore(), getCurrentDate: { [unowned self] in currentDate })
        await model.start { self.backend }?.value
        await model.refreshPendingApproval()
        XCTAssertEqual(model.approvalListState, .failed)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        backend.listAllPendingApprovalErrorMessage = nil
        backend.allPendingApproval = [createApproval()]
        await model.refreshPendingApproval()
        XCTAssertEqual(model.approvalListState, .loaded)
        let known = model.allPendingApproval
        backend.listAllPendingApprovalErrorMessage = "Offline"
        await model.refreshPendingApproval()
        XCTAssertEqual(model.approvalListState, .failed)
        XCTAssertEqual(model.allPendingApproval, known)
        backend.listAllPendingApprovalErrorMessage = nil
        backend.allPendingApproval = []
        await model.refreshPendingApproval()
        XCTAssertEqual(model.approvalListState, .loaded)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
    }

    func testDecodesTheBackendsRequest() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","createdAt":"2027-01-15T08:00:00.123Z","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"hisar in Terminal","purpose":"use Hisar","host":"","commandLine":"/Applications/Hisar.app/Contents/Helpers/hisar","repositoryPath":"",
          "keyName":"","isForwarded":false,"forwardedFromHost":"","terminalName":"ttys003"}]
        """
        let allApproval = try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8))
        XCTAssertEqual(allApproval.count, 1)
        let approval = allApproval[0]
        XCTAssertEqual(approval.summary, "hisar in Terminal wants to use Hisar")
        XCTAssertEqual(approval.bannerTitle, "MacBook Pro is asking to use Hisar from the command line")
        XCTAssertEqual(approval.systemImage, "apple.terminal")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Program", "Terminal"])
        XCTAssertEqual(approval.allDetailRow.last?.value, "/dev/ttys003")
        XCTAssertNotNil(approval.expiryDate)
        XCTAssertFalse(approval.isExpired(at: PhoneApproval.parseDate("2027-01-15T08:00:59Z")!))
        XCTAssertTrue(approval.isExpired(at: PhoneApproval.parseDate("2027-01-15T08:01:01Z")!))
    }

    func testDescribesARunRequestWithItsSecrets() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"hisar in Terminal","purpose":"run a command with 5 secrets","commandLine":"npm test","terminalName":"ttys003",
          "secrets":["Personal › GitHub › password","Work › AWS › access key","and 3 more"]}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.summary, "hisar in Terminal wants to run a command with 5 secrets")
        XCTAssertEqual(approval.bannerTitle, "MacBook Pro is asking to use Hisar from the command line")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Command", "Secrets", "Terminal"])
        XCTAssertEqual(approval.allDetailRow[2].value, "Personal › GitHub › password\nWork › AWS › access key\nand 3 more")
    }

    func testServiceAccountChangeFromTheMacSaysWhatItsTokenReads() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"hisar in Terminal","purpose":"give the service account “GitHub deploy” the vault “Staging”","terminalName":"ttys003",
          "appWarning":"Its token can then read Staging without you until it expires or is deleted. Each of its sign-ins waits for your approval."}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.summary, "hisar in Terminal wants to give the service account “GitHub deploy” the vault “Staging”")
        XCTAssertEqual(approval.appWarning, "Its token can then read Staging without you until it expires or is deleted. Each of its sign-ins waits for your approval.")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Terminal"])
        XCTAssertFalse(approval.isRememberable)
    }

    func testCommandLineRequestSaysHowLongItsApprovalLasts() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"hisar in Terminal","purpose":"use Hisar","commandLine":"/Applications/Hisar.app/Contents/Helpers/hisar","terminalName":"ttys003",
          "lifetime":"until 10 minutes after this terminal’s last command, or until Hisar locks"}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Program", "Terminal", "Lasts"])
        XCTAssertEqual(approval.lifetime, "Until 10 minutes after this terminal’s last command, or until Hisar locks")
        XCTAssertEqual(approval.detailLine, approval.lifetime, "the card says how long approving lasts")
        XCTAssertEqual(approval.approvalNote, "Approving also lets hisar in Terminal use Hisar without asking until then. It does not unlock Hisar on your Mac.")

        var fromAnOlderMac = approval
        fromAnOlderMac.commandLineLifetime = ""
        XCTAssertEqual(fromAnOlderMac.allDetailRow.map(\.label), ["App", "Program", "Terminal"])
        XCTAssertEqual(fromAnOlderMac.approvalNote, "Approving lets this one request continue; it does not unlock Hisar on your Mac.")
    }

    func testCodingAgentRequestShowsItsProject() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"omp in Tern (via hisar)","purpose":"use 1 secret","commandLine":"npm run db:migrate","repositoryPath":"~/src/acme-web/packages/db",
          "projectPath":"~/src/acme-web","secrets":["Agents › Stripe › secret key"]}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Project", "Command", "Repository", "Secrets"])
        XCTAssertEqual(approval.allDetailRow[1], PhoneApproval.DetailRow(label: "Project", value: "~/src/acme-web", isMonospaced: true))
        XCTAssertEqual(createApproval().projectPath, "", "a request from an older Mac has no project")
    }

    func testCodingAgentRequestOmitsTheRepositoryThatIsItsProject() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"cli","appName":"omp in Tern (via hisar)","purpose":"use 1 secret","commandLine":"npm run db:migrate","repositoryPath":"~/src/acme-web/",
          "projectPath":"~/src/acme-web","secrets":["Agents › Stripe › secret key"]}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Project", "Command", "Secrets"])
        XCTAssertEqual(approval.allDetailRow[1].value, "~/src/acme-web")
    }

    func testLauncherRequestNamesTheAppAndHowLongItLasts() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","createdAt":"2027-01-15T08:00:00.123Z","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"launcher","appName":"Raycast","purpose":"search Hisar and copy or paste passwords and one-time codes","host":"","commandLine":"",
          "repositoryPath":"","keyName":"","isForwarded":false,"forwardedFromHost":"","terminalName":"",
          "appIcon":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.summary, "Raycast wants to search Hisar and copy or paste passwords and one-time codes")
        XCTAssertEqual(approval.bannerTitle, "MacBook Pro is asking to let Raycast use Hisar")
        XCTAssertEqual(approval.systemImage, "magnifyingglass")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Lasts"])
        XCTAssertEqual(approval.allDetailRow.map(\.value), ["Raycast", "Until Hisar locks on MacBook Pro"])
        XCTAssertEqual(approval.detailLine, "Until Hisar locks on MacBook Pro", "the card says how long approving lasts, as there is no command")
        XCTAssertFalse(approval.isRememberable)
    }

    func testLauncherShareLinkRequestIsApprovedOnce() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","createdAt":"2027-01-15T08:00:00.123Z","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"launcher","appName":"Raycast","purpose":"create a share link for “GitHub”","host":"","commandLine":"Expires in 7 days · 1 view",
          "repositoryPath":"","keyName":"","isForwarded":false,"forwardedFromHost":"","terminalName":"","secrets":["username","password"],
          "appIcon":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
          "appWarning":"Anyone with the link can read these until it expires or its views run out."}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.summary, "Raycast wants to create a share link for “GitHub”")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Secrets", "Link"], "a share link lasts for this one request")
        XCTAssertEqual(approval.allDetailRow.map(\.value), ["Raycast", "username\npassword", "Expires in 7 days · 1 view"])
        XCTAssertEqual(approval.appWarning, "Anyone with the link can read these until it expires or its views run out.")
        XCTAssertEqual(approval.approvalNote, "Approving lets this one request continue; it does not unlock Hisar on your Mac.")
        XCTAssertEqual(approval.detailLine, "username, password", "the card names what the link shares")
        XCTAssertFalse(approval.isRememberable)
    }

    func testDecodesTheAppIconAndSignatureWarning() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"ssh","appName":"iTerm2","purpose":"sign a commit","commandLine":"“Fix the login redirect”",
          "appIcon":"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==",
          "appWarning":"iTerm2 is not signed, so macOS cannot confirm who made it."}]
        """
        let approval = try XCTUnwrap(try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8)).first)
        XCTAssertEqual(approval.summary, "iTerm2 wants to sign a commit")
        XCTAssertNotNil(approval.appIcon.flatMap(UIImage.init(data:)))
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Command"])
        XCTAssertEqual(approval.appWarning, "iTerm2 is not signed, so macOS cannot confirm who made it.")
        XCTAssertNil(createApproval().appIcon)
    }

    func testDescribesRequestsForTheBanner() {
        let approval = createApproval(secondsLeft: 115, isForwarded: true)
        XCTAssertEqual(approval.summary, "build.example.com wants to push to git.tryhisar.com")
        XCTAssertEqual(approval.bannerTitle, "Alper's MacBook Pro is asking to use “hisar gitlab”")
        XCTAssertEqual(approval.formatTimeLeft(at: currentDate), "Expires in 1:55")
        XCTAssertEqual(approval.formatTimeLeft(at: currentDate.addingTimeInterval(114)), "Expires in 1 second")
        XCTAssertEqual(approval.formatTimeLeft(at: currentDate.addingTimeInterval(80)), "Expires in 35 seconds")
        XCTAssertEqual(approval.allDetailRow.map(\.label), ["App", "Command", "Repository", "Server", "Key", "Forwarded from"])
        XCTAssertEqual(createApproval().allDetailRow.map(\.label), ["App", "Command", "Repository", "Server", "Key"])
    }

    func testUnlockListsWaitingRequestsWithoutOpeningTheSheet() async {
        let model = await createUnlockedModel(allApproval: [createApproval(requestID: "expired", secondsLeft: -1), createApproval(requestID: "first"), createApproval(requestID: "second")])
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"])
        XCTAssertNil(model.presentedApproval)
        model.reviewApproval(model.allPendingApproval[1])
        XCTAssertEqual(model.presentedApproval?.requestID, "second")
        model.closeApprovalSheet()
        XCTAssertNil(model.presentedApproval)
        XCTAssertEqual(model.allPendingApproval.count, 2, "closing the sheet keeps the request in the list")
    }

    func testARequestArrivingInTheForegroundOpensTheSheet() async {
        let model = await createUnlockedModel(allApproval: [createApproval(requestID: "listed-at-unlock")])
        backend.allPendingApproval.append(createApproval(requestID: "new"))
        await model.refreshPendingApproval(announcedRequestID: "new")
        XCTAssertEqual(model.presentedApproval?.requestID, "new")
        XCTAssertEqual(model.allPendingApproval.count, 2)
    }

    func testCommandLineAllowanceIsOptionalAndNotInferredForAgents() throws {
        let json = """
        [{"requestId":"cli","kind":"cli","allowance":"Read secrets and one-time codes\\nAdd, change and delete items"},
         {"requestId":"agent","kind":"cli","appName":"omp"}]
        """
        let approvals = try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8))
        XCTAssertEqual(approvals[0].allDetailRow.first { $0.label == "Allows" }?.value, "Read secrets and one-time codes\nAdd, change and delete items")
        XCTAssertFalse(approvals[1].allDetailRow.contains { $0.label == "Allows" })
    }

    private func createRememberingApproval(requestID: String = "0123456789abcdef0123456789abcdef", isRememberedByDefault: Bool = true) -> PhoneApproval {
        var approval = createApproval(requestID: requestID)
        approval.rememberLabel = "Approve SSH requests from Terminal with this key for up to 1 hour. Any host. Ends when Hisar locks."
        approval.isRememberedByDefault = isRememberedByDefault
        return approval
    }

    func testDecodesTheRememberSwitch() throws {
        let json = """
        [{"requestId":"0123456789abcdef0123456789abcdef","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"ssh","appName":"iTerm2","purpose":"sign a commit","repositoryPath":"~/src/core",
          "rememberLabel":"Also allows iTerm2 to sign commits in ~/src/core for 10 minutes"},
         {"requestId":"fedcba9876543210fedcba9876543210","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"ssh","appName":"Terminal","purpose":"push to git.tryhisar.com","rememberLabel":"Approve SSH requests from Terminal with this key for up to 1 hour. Any host. Ends when Hisar locks.","isRememberedByDefault":true},
         {"requestId":"00112233445566778899aabbccddeeff","requesterDeviceName":"MacBook Pro","expiresAt":"2027-01-15T08:01:00.123Z",
          "kind":"ssh","appName":"Terminal","purpose":"push to git.tryhisar.com"}]
        """
        let allApproval = try JSONDecoder().decode([PhoneApproval].self, from: Data(json.utf8))
        XCTAssertEqual(allApproval.map(\.isRememberable), [true, true, false])
        XCTAssertEqual(allApproval[0].rememberLabel, "Also allows iTerm2 to sign commits in ~/src/core for 10 minutes")
        XCTAssertFalse(allApproval[0].resolveRememberChoice(nil), "commit signing starts off")
        XCTAssertTrue(allApproval[0].resolveRememberChoice(true))
        XCTAssertTrue(allApproval[1].resolveRememberChoice(nil), "the switch starts as the Mac's checkbox does")
        XCTAssertFalse(allApproval[1].resolveRememberChoice(false))
        XCTAssertFalse(allApproval[2].resolveRememberChoice(true), "a request without the switch is never remembered")
    }

    func testCardApprovesWithTheRequestsDefault() async {
        let model = await createUnlockedModel(allApproval: [
            createRememberingApproval(requestID: "ssh"),
            createRememberingApproval(requestID: "signing", isRememberedByDefault: false),
            createApproval(requestID: "once"),
        ])
        await model.approve(model.allPendingApproval[0])
        await model.approve(model.allPendingApproval[0])
        await model.approve(model.allPendingApproval[0])
        XCTAssertEqual(backend.allApprovalAnswer, ["approve remembered ssh", "approve signing", "approve once"])
    }

    func testSheetSwitchIsSentWithTheApproval() async {
        let model = await createReviewingModel(allApproval: [createRememberingApproval(requestID: "remembered"), createRememberingApproval(requestID: "once")])
        await model.approvePendingApproval(isRemembered: true)
        model.reviewApproval(model.allPendingApproval[0])
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve remembered remembered", "approve once"])
    }

    func testSheetSwitchIsSentWithThePasswordApproval() async {
        backend.isBiometricAvailable = false
        let model = await createReviewingModel(allApproval: [createRememberingApproval()])
        XCTAssertTrue(model.isApprovalPasswordRequired, "the password form opens without a failed biometric attempt")
        await model.approvePendingApproval(password: FakeBackend.password, isRemembered: true)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve remembered 0123456789abcdef0123456789abcdef"])
    }

    func testCardRememberChoiceSurvivesPasswordFallback() async {
        let approval = createRememberingApproval(requestID: "once")
        let model = await createUnlockedModel(allApproval: [approval])
        model.setRememberChoice(false, for: approval)
        backend.isBiometricAvailable = false
        await model.approve(approval)
        XCTAssertTrue(model.isApprovalPasswordRequired)
        XCTAssertFalse(model.rememberChoice(for: approval))
        await model.approvePendingApproval(password: "wrong")
        XCTAssertFalse(model.rememberChoice(for: approval))
        await model.approvePendingApproval(password: FakeBackend.password)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve once"])
        XCTAssertTrue(model.approvalRememberChoices.isEmpty)
    }

    func testCardWithoutBiometricsOpensPasswordDirectly() async {
        backend.isBiometricAvailable = false
        let approval = createRememberingApproval(requestID: "once")
        let model = await createUnlockedModel(allApproval: [approval])
        model.setRememberChoice(false, for: approval)
        await model.approve(approval)
        XCTAssertEqual(model.presentedApproval?.requestID, approval.requestID)
        XCTAssertTrue(model.isApprovalPasswordRequired)
        XCTAssertFalse(backend.allCallName.contains("approveApproval"))
        await model.approvePendingApproval(password: FakeBackend.password)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve once"])
    }

    func testOldRequestsApproveOnce() async {
        let model = await createUnlockedModel(allApproval: [createApproval(requestID: "old")])
        model.reviewApproval(model.allPendingApproval[0])
        await model.approvePendingApproval(isRemembered: true)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve old"], "a request without the switch is never remembered")
    }

    func testApproveWithFaceID() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve 0123456789abcdef0123456789abcdef"])
        XCTAssertNil(model.presentedApproval)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        XCTAssertEqual(model.noticeMessage, "Approved on your Mac")
        XCTAssertNil(model.approvalErrorMessage)
    }

    func testDenyNeedsNoFaceID() async {
        backend.isBiometricSucceeding = false
        let model = await createReviewingModel(allApproval: [createApproval()])
        await model.denyPendingApproval()
        XCTAssertEqual(backend.allApprovalAnswer, ["deny 0123456789abcdef0123456789abcdef"])
        XCTAssertNil(model.presentedApproval)
        XCTAssertEqual(model.noticeMessage, "Denied on your Mac")
    }

    func testCancelledFaceIDKeepsTheRequest() async {
        backend.isBiometricSucceeding = false
        let model = await createReviewingModel(allApproval: [createApproval()])
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertEqual(backend.allApprovalAnswer, [])
        XCTAssertNotNil(model.presentedApproval)
        XCTAssertNil(model.approvalErrorMessage)
        XCTAssertFalse(model.isApprovalPasswordRequired)
    }

    func testFallsBackToTheMasterPassword() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        backend.isBiometricAvailable = false
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertTrue(model.isApprovalPasswordRequired)
        XCTAssertNil(model.approvalErrorMessage)
        await model.approvePendingApproval(password: "wrong", isRemembered: false)
        XCTAssertEqual(model.approvalErrorMessage, "Incorrect master password.")
        XCTAssertNotNil(model.presentedApproval)
        await model.approvePendingApproval(password: FakeBackend.password, isRemembered: false)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve 0123456789abcdef0123456789abcdef"])
        XCTAssertNil(model.presentedApproval)
        XCTAssertFalse(model.isApprovalPasswordRequired)
    }

    func testRequestThatIsGoneCloses() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        backend.allPendingApproval = []
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertNil(model.presentedApproval)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        XCTAssertEqual(model.noticeMessage, "The request is no longer waiting")
    }

    func testAnsweredWithdrawnAndExpiredRequestsLeaveTheList() async {
        let model = await createReviewingModel(allApproval: [createApproval(requestID: "first"), createApproval(requestID: "second", secondsLeft: 90), createApproval(requestID: "third", secondsLeft: 20)])
        XCTAssertEqual(model.presentedApproval?.requestID, "first")
        model.handleApprovalEvent(name: PhoneApproval.eventResolved, requestID: "first")
        XCTAssertNil(model.presentedApproval, "the Mac withdrew the request under review")
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["second", "third"])
        model.handleApprovalEvent(name: PhoneApproval.eventAnswered, requestID: "second")
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["third"])
        currentDate = currentDate.addingTimeInterval(21)
        model.removeAllExpiredApproval()
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        await model.refreshPendingApproval()
        XCTAssertTrue(model.allPendingApproval.isEmpty, "finished requests are not shown again")
        XCTAssertNil(model.noticeMessage, "background expiry and remote resolution are not reviewed expiry")
    }

    func testReviewedApprovalExpiryAnnouncesAndClearsPassword() async {
        backend.isBiometricAvailable = false
        let model = await createReviewingModel(allApproval: [createApproval()])
        await model.approvePendingApproval(isRemembered: false)
        XCTAssertTrue(model.isApprovalPasswordRequired)
        currentDate = currentDate.addingTimeInterval(45)
        model.removeAllExpiredApproval()
        XCTAssertNil(model.presentedApproval)
        XCTAssertFalse(model.isApprovalPasswordRequired)
        XCTAssertEqual(model.noticeMessage, "This request expired. Start it again on your Mac if you still need it.")
        model.showNotice("A later notice")
        await model.refreshPendingApproval()
        XCTAssertEqual(model.noticeMessage, "A later notice", "refresh must not announce the same expiry again")
    }

    func testRefreshAnnouncesReviewedApprovalExpiryBeforeTheTimer() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        currentDate = currentDate.addingTimeInterval(45)
        backend.allPendingApproval = []
        await model.refreshPendingApproval()
        XCTAssertNil(model.presentedApproval)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        XCTAssertEqual(model.noticeMessage, "This request expired. Start it again on your Mac if you still need it.")
        model.showNotice("A later notice")
        model.removeAllExpiredApproval()
        XCTAssertEqual(model.noticeMessage, "A later notice", "the timer must not announce the same expiry again")
    }

    func testEarlyRemoteRemovalIsNotAnnouncedAsExpiry() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        backend.allPendingApproval = []
        await model.refreshPendingApproval()
        XCTAssertNil(model.presentedApproval)
        currentDate = currentDate.addingTimeInterval(45)
        model.removeAllExpiredApproval()
        XCTAssertNil(model.noticeMessage)
    }

    func testReturningToTheForegroundReconnectsAndLists() async {
        let model = await createUnlockedModel(allApproval: [])
        model.handleDidEnterBackground()
        backend.allPendingApproval = [createApproval(requestID: "posted-while-away")]
        await model.refreshPendingApproval()
        XCTAssertTrue(model.allPendingApproval.isEmpty, "nothing is listed in the background")
        model.handleApprovalEvent(name: PhoneApproval.eventRequested, requestID: "posted-while-away")
        model.handleWillEnterForeground()
        XCTAssertTrue(backend.allCallName.contains("reconnectEvents"))
        let deadline = Date().addingTimeInterval(5)
        while model.allPendingApproval.isEmpty && Date() < deadline {
            try? await Task.sleep(nanoseconds: 20_000_000)
        }
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["posted-while-away"])
        XCTAssertNil(model.presentedApproval, "a request found on returning is listed, not pushed into a sheet")
    }

    func testPollingUnchangedRequestsRedrawsNothing() async {
        let model = await createUnlockedModel(allApproval: [createApproval(requestID: "first")])
        var changeCount = 0
        let subscription = model.objectWillChange.sink { changeCount += 1 }
        await model.refreshPendingApproval()
        await model.refreshPendingApproval()
        XCTAssertEqual(changeCount, 0, "a poll that finds the same requests redraws the app")
        backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90))
        await model.refreshPendingApproval()
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"])
        XCTAssertGreaterThan(changeCount, 0, "a new request is not shown")
        subscription.cancel()
    }

    // Unlocking starts the poll loop, whose first poll lists the requests; the next one comes 15 seconds later, after the
    // test. Waiting for that first poll instead of listing again leaves no listing running when a test holds one.
    private func createModelListedByItsFirstPoll(allApproval: [PhoneApproval]) async -> AppModel {
        backend.seedSignedIn()
        backend.allPendingApproval = allApproval
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore(), getCurrentDate: { [unowned self] in currentDate })
        await model.start { self.backend }?.value
        let deadline = Date().addingTimeInterval(10)
        while model.allPendingApproval != allApproval && Date() < deadline {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTAssertEqual(model.allPendingApproval, allApproval, "the first poll did not list the requests")
        return model
    }

    // Starts a listing that has read the open requests and waits for the returned closure before it returns them, as a slow
    // listing on a phone.
    private func startHeldListing(_ listing: @escaping @MainActor () async -> Void) async -> (task: Task<Void, Never>, finish: () -> Void) {
        let isListing = DispatchSemaphore(value: 0)
        let mayFinish = DispatchSemaphore(value: 0)
        backend.onListAllPendingApproval = {
            isListing.signal()
            mayFinish.wait()
        }
        let task = Task { await listing() }
        while isListing.wait(timeout: .now()) == .timedOut {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
        backend.onListAllPendingApproval = nil
        return (task, { mayFinish.signal() })
    }

    func testALateOlderListingKeepsANewerRequest() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        let (olderPoll, finishOlderPoll) = await startHeldListing { await model.refreshPendingApproval() }
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        await model.refreshPendingApproval(announcedRequestID: "second")
        XCTAssertEqual(model.presentedApproval?.requestID, "second")
        finishOlderPoll()
        await olderPoll.value
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"], "a poll that started earlier took the new request off the list")
        XCTAssertEqual(model.presentedApproval?.requestID, "second", "a poll that started earlier closed the new request's sheet")
    }

    func testAPollThatOvertakesARequestsListingOpensItsSheet() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        let (requestListing, finishRequestListing) = await startHeldListing { await model.refreshPendingApproval(announcedRequestID: "second") }
        await model.refreshPendingApproval()
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"])
        finishRequestListing()
        await requestListing.value
        XCTAssertEqual(model.presentedApproval?.requestID, "second", "a poll that overtook the new request's listing kept its sheet from opening")
    }

    func testTwoRequestsListedTogetherOpenTheFirstSheet() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        backend.withApprovalLock {
            backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90))
            backend.allPendingApproval.append(createApproval(requestID: "third", secondsLeft: 90))
        }
        let (secondListing, finishSecondListing) = await startHeldListing { await model.refreshPendingApproval(announcedRequestID: "second") }
        let (thirdListing, finishThirdListing) = await startHeldListing { await model.refreshPendingApproval(announcedRequestID: "third") }
        finishSecondListing()
        await secondListing.value
        finishThirdListing()
        await thirdListing.value
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second", "third"])
        XCTAssertEqual(model.presentedApproval?.requestID, "second", "two requests listed by both their listings opened no sheet")
    }

    func testClosingASheetKeepsEarlierRequestsFromOpeningOne() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        model.reviewApproval(model.allPendingApproval[0])
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        let (requestListing, finishRequestListing) = await startHeldListing { await model.refreshPendingApproval(announcedRequestID: "second") }
        model.closeApprovalSheet()
        await model.refreshPendingApproval()
        finishRequestListing()
        await requestListing.value
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"])
        XCTAssertNil(model.presentedApproval, "a request announced before the user closed a sheet opened one")
    }

    func testARequestAnnouncedAfterClosingASheetOpensIt() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        model.reviewApproval(model.allPendingApproval[0])
        model.closeApprovalSheet()
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        await model.refreshPendingApproval(announcedRequestID: "second")
        XCTAssertEqual(model.presentedApproval?.requestID, "second")
    }

    func testClosingASheetRightAfterARequestArrivesKeepsItClosed() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        model.reviewApproval(model.allPendingApproval[0])
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        // The event's listing runs in a task that starts after the user has closed the sheet.
        model.handleApprovalEvent(name: PhoneApproval.eventRequested, requestID: "second")
        model.closeApprovalSheet()
        let deadline = Date().addingTimeInterval(10)
        while model.allPendingApproval.count < 2 && Date() < deadline {
            try? await Task.sleep(nanoseconds: 10_000_000)
        }
        XCTAssertEqual(model.allPendingApproval.map(\.requestID), ["first", "second"])
        XCTAssertNil(model.presentedApproval, "a request that arrived before the user closed a sheet opened one")
    }

    func testTurningMacApprovalsOffDuringAListingKeepsTheListEmpty() async {
        let model = await createModelListedByItsFirstPoll(allApproval: [createApproval(requestID: "first")])
        backend.withApprovalLock { backend.allPendingApproval.append(createApproval(requestID: "second", secondsLeft: 90)) }
        let (poll, finishPoll) = await startHeldListing { await model.refreshPendingApproval() }
        await model.setMacApprovalAllowed(false)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        finishPoll()
        await poll.value
        XCTAssertTrue(model.allPendingApproval.isEmpty, "a listing that started before approvals were turned off listed a request")
    }

    func testNothingWhileLocked() async {
        let model = await createReviewingModel(allApproval: [createApproval()])
        XCTAssertNotNil(model.presentedApproval)
        model.lock()
        XCTAssertNil(model.presentedApproval)
        XCTAssertTrue(model.allPendingApproval.isEmpty)
        await model.refreshPendingApproval()
        XCTAssertTrue(model.allPendingApproval.isEmpty)
    }

    func testClassifiesApprovalErrors() {
        XCTAssertEqual(AppModel.classifyApprovalError("This request is no longer waiting for an answer"), .gone)
        XCTAssertEqual(AppModel.classifyApprovalError("Face ID was cancelled."), .cancelled)
        XCTAssertEqual(AppModel.classifyApprovalError("Enter your master password."), .needsPassword)
        XCTAssertEqual(AppModel.classifyApprovalError("Face ID is locked. Unlock with your master password."), .needsPassword)
        XCTAssertEqual(AppModel.classifyApprovalError("Incorrect master password."), .other)
        XCTAssertEqual(AppModel.classifyApprovalError("Cannot reach the Hisar server"), .other)
    }

    func testSheetApprovesWithASecurityKeyInsteadOfFaceID() async {
        backend.allSecurityKey = [SecurityKeySummary(id: "k1", name: "YubiKey", isUserVerified: true, addedAt: "2026-11-02T09:30:00Z", canApprove: true)]
        let model = await createReviewingModel(allApproval: [createRememberingApproval()])
        XCTAssertTrue(model.status.securityKeyApprovalReady)
        await model.approvePendingApprovalWithSecurityKey(isRemembered: true)
        XCTAssertEqual(backend.allApprovalAnswer, ["approve remembered 0123456789abcdef0123456789abcdef"])
        XCTAssertFalse(backend.allCallName.contains("approveApproval"), "Face ID was not asked")
    }

    func testCancelledSecurityKeyKeepsTheRequestWithoutAnError() async {
        backend.allSecurityKey = [SecurityKeySummary(id: "k1", name: "YubiKey", isUserVerified: false, addedAt: "2026-11-02T09:30:00Z", canApprove: true)]
        backend.isSecurityKeyApprovalSucceeding = false
        let model = await createReviewingModel(allApproval: [createApproval()])
        await model.approvePendingApprovalWithSecurityKey()
        XCTAssertTrue(backend.allApprovalAnswer.isEmpty)
        XCTAssertEqual(model.presentedApproval?.requestID, "0123456789abcdef0123456789abcdef")
        XCTAssertNil(model.approvalErrorMessage)
    }

    func testSecurityKeyAddedBeforeApprovalsDoesNotApprove() async {
        backend.allSecurityKey = [SecurityKeySummary(id: "k1", name: "Old key", isUserVerified: false, addedAt: "2026-11-02T09:30:00Z", canApprove: false)]
        let model = await createReviewingModel(allApproval: [createApproval()])
        XCTAssertFalse(model.status.securityKeyApprovalReady)
        await model.approvePendingApprovalWithSecurityKey()
        XCTAssertFalse(backend.allCallName.contains("approveApprovalWithSecurityKey"))
        XCTAssertTrue(backend.allApprovalAnswer.isEmpty)
    }
}
