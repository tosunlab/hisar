import XCTest
@testable import Hisar

@MainActor
final class SSHCertificateTests: XCTestCase {
    private var backend: FakeBackend!

    private static let policy = SSHCertificatePolicy(
        defaultPrincipals: ["alper"], allowedPrincipals: ["deploy", "root"], defaultValiditySeconds: 8 * 3600, maximumValiditySeconds: 24 * 3600,
        extensions: ["permit-pty", "permit-port-forwarding", "permit-user-rc"]
    )

    override func setUp() async throws {
        backend = FakeBackend()
    }

    private func createUnlockedModel() async -> AppModel {
        backend.seedSignedIn()
        backend.allItemByVaultID["family"]?.append(ItemDetail(id: "ca", revision: "r1", category: ItemDetail.categorySSHKey, title: "Prod CA", publicKey: "ssh-ed25519 AAAACA", fingerprint: "SHA256:ca", keyType: "ed25519"))
        backend.allItemByVaultID["personal"]?.append(ItemDetail(id: "laptop", revision: "r1", category: ItemDetail.categorySSHKey, title: "laptop", publicKey: "ssh-ed25519 AAAALAPTOP", fingerprint: "SHA256:laptop", keyType: "ed25519"))
        let model = AppModel(credentialIdentityStore: FakeCredentialIdentityStore())
        await model.start { self.backend }?.value
        return model
    }

    func testDecodesAnSSHKeysAuthorityAndCertificatesFromGo() throws {
        let json = #"""
        {"id":"ca","revision":"r2","category":"ssh-key","title":"Prod CA","fields":[{"name":"Rotation","value":"yearly","concealed":false}],
         "certificateAuthority":{"policy":{"defaultPrincipals":["alper"],"allowedPrincipals":[],"defaultValiditySeconds":28800,"maximumValiditySeconds":86400,"extensions":["permit-pty"],"forceCommand":"","sourceAddresses":[]},
           "trustedUserCAKeysLine":"ssh-ed25519 AAAA Prod CA","knownHostsLine":"@cert-authority * ssh-ed25519 AAAA Prod CA"},
         "sshCertificates":[{"text":"ssh-ed25519-cert-v01@openssh.com AAAA","type":"user","keyId":"alice@example.com (laptop)","serial":"18446744073709551615",
           "principals":["alper"],"validAfter":"2027-01-02T07:55:00Z","validBefore":"2027-01-02T16:00:00Z","extensions":["permit-pty"],
           "keyFingerprint":"SHA256:laptop","authorityFingerprint":"SHA256:ca","authorityTitle":"Prod CA"}]}
        """#
        let key = try JSONDecoder().decode(ItemDetail.self, from: Data(json.utf8))
        XCTAssertEqual(key.certificateAuthority?.policy.defaultValiditySeconds, 28800)
        XCTAssertEqual(key.certificateAuthority?.policy.extensions, ["permit-pty"])
        XCTAssertEqual(key.certificateAuthority?.policyError, "")
        XCTAssertEqual(key.allField.map(\.name), ["Rotation"])
        let certificate = try XCTUnwrap(key.allSSHCertificate.first)
        XCTAssertEqual(certificate.keyID, "alice@example.com (laptop)")
        XCTAssertEqual(certificate.serial, "18446744073709551615", "a serial above 2^53 stays exact as a decimal string")
        XCTAssertEqual(certificate.summary, "as alper · by Prod CA")
        XCTAssertEqual(certificate.validBeforeDate, ISO8601DateFormatter().date(from: "2027-01-02T16:00:00Z"))

        let plain = try JSONDecoder().decode(ItemDetail.self, from: Data(#"{"id":"k","category":"ssh-key","title":"k"}"#.utf8))
        XCTAssertNil(plain.certificateAuthority)
        XCTAssertEqual(plain.allSSHCertificate, [])

        let unseen = ItemSSHCertificate(principals: ["deploy", "root"], authorityFingerprint: "SHA256:other")
        XCTAssertEqual(unseen.summary, "as deploy, root · by SHA256:other", "an authority the account cannot see is named by its fingerprint")

        let summaries = try JSONDecoder().decode([SSHCertificateAuthoritySummary].self, from: Data(#"[{"vaultId":"family","vaultName":"Family","itemId":"ca","title":"Prod CA","policy":{"defaultPrincipals":null,"allowedPrincipals":["deploy"],"extensions":null},"canIssue":true}]"#.utf8))
        XCTAssertEqual(summaries.first?.id, "family/ca")
        XCTAssertEqual(summaries.first?.policy.defaultPrincipals, [])
        XCTAssertNil(summaries.first?.policy.extensions)
    }

    func testValiditiesExtensionsAndExpiriesReadAsOnTheMac() {
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 8 * 3600), "8 hours")
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 3600), "1 hour")
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 30 * 60), "30 minutes")
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 90 * 60), "1 hour 30 minutes")
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 7 * 86400), "7 days")
        XCTAssertEqual(SSHCertificateLogic.formatValidity(seconds: 36 * 3600), "36 hours")

        XCTAssertEqual(SSHCertificateLogic.describeExtensions(["permit-user-rc", "permit-pty", "permit-port-forwarding"]), "Terminal, port forwarding, ~/.ssh/rc")
        XCTAssertEqual(SSHCertificateLogic.describeExtensions([]), "No terminal or forwarding")
        XCTAssertEqual(SSHCertificateLogic.describeExtensions(nil), "No terminal or forwarding")

        let now = ISO8601DateFormatter().date(from: "2027-01-02T10:00:00Z")!
        let utc = TimeZone(identifier: "UTC")!
        let inSevenHours = now.addingTimeInterval(7 * 3600 + 10 * 60)
        XCTAssertTrue(SSHCertificateLogic.formatExpiry(validBefore: inSevenHours, now: now, timeZone: utc).hasPrefix("Expires in 7 hours ("))
        XCTAssertTrue(SSHCertificateLogic.formatExpiry(validBefore: now.addingTimeInterval(25 * 60), now: now, timeZone: utc).hasPrefix("Expires in 25 minutes ("))
        XCTAssertTrue(SSHCertificateLogic.formatExpiry(validBefore: now.addingTimeInterval(3 * 86400), now: now, timeZone: utc).hasPrefix("Expires in 3 days ("))
        XCTAssertTrue(SSHCertificateLogic.formatExpiry(validBefore: now.addingTimeInterval(-60), now: now, timeZone: utc).hasPrefix("Expires now ("))
        XCTAssertEqual(SSHCertificateLogic.formatExpiry(validBefore: nil, now: now), "")

        let certificate = ItemSSHCertificate(principals: ["alper"], validBefore: "2027-01-02T17:10:00Z", extensions: ["permit-pty"], forceCommand: "/usr/bin/backup", sourceAddresses: ["10.0.0.0/8"])
        let detail = certificate.describeDetail(now: now)
        XCTAssertTrue(detail.hasPrefix("Expires in 7 hours"))
        XCTAssertTrue(detail.hasSuffix(" · Terminal · Only from 10.0.0.0/8 · Runs only /usr/bin/backup"), detail)
    }

    func testPolicyRowsAndTrustLines() {
        var policy = Self.policy
        policy.forceCommand = "/usr/bin/backup"
        policy.sourceAddresses = ["10.0.0.0/8"]
        let allRow = SSHCertificateLogic.describePolicy(policy)
        XCTAssertEqual(allRow.map(\.name), ["Principals", "Also allowed", "Valid for", "Allows", "Only from", "Only this command"])
        XCTAssertEqual(allRow.map(\.value), ["alper", "deploy, root", "8 hours, at most 1 day", "Terminal, port forwarding, ~/.ssh/rc", "10.0.0.0/8", "/usr/bin/backup"])
        let chosen = SSHCertificateLogic.describePolicy(SSHCertificatePolicy(allowedPrincipals: ["deploy"], defaultValiditySeconds: 3600, maximumValiditySeconds: 3600, extensions: []))
        XCTAssertEqual(chosen.first?.value, "Chosen per certificate")
        XCTAssertEqual(chosen.first { $0.name == "Allows" }?.value, "No terminal or forwarding")

        let line = "@cert-authority * ssh-ed25519 AAAA Prod CA"
        XCTAssertEqual(SSHCertificateLogic.buildKnownHostsLine(line, hostPattern: ""), line)
        XCTAssertEqual(SSHCertificateLogic.buildKnownHostsLine(line, hostPattern: " *.example.com "), "@cert-authority *.example.com ssh-ed25519 AAAA Prod CA")
        XCTAssertEqual(SSHCertificateLogic.buildKnownHostsLine(line, hostPattern: "*.example.com,10.0.0.*"), "@cert-authority *.example.com,10.0.0.* ssh-ed25519 AAAA Prod CA")
        XCTAssertNil(SSHCertificateLogic.buildKnownHostsLine(line, hostPattern: "a.example.com b.example.com"))
    }

    func testPolicyDraftChecksAsCoreDoes() {
        var draft = SSHCertificatePolicyDraft(policy: nil)
        XCTAssertEqual(draft.defaultValiditySeconds, 8 * 3600)
        XCTAssertEqual(draft.maximumValiditySeconds, 24 * 3600)
        XCTAssertEqual(draft.extensionIDs, ["permit-pty", "permit-port-forwarding", "permit-user-rc"], "agent and X11 forwarding are off for a new authority")
        XCTAssertEqual(draft.validationMessage, "Name at least one principal (a user name on the servers).")
        draft.allowedPrincipals = "deploy"
        XCTAssertNil(draft.validationMessage, "an allowed principal alone is enough")
        draft.defaultPrincipals = "alper, alper deploy"
        XCTAssertEqual(draft.buildPolicy().defaultPrincipals, ["alper", "deploy"], "commas and spaces separate principals, and repeats go")
        draft.defaultPrincipals = "al\u{7}per"
        XCTAssertEqual(draft.validationMessage, "“al\u{7}per” is not a principal: use a user or host name without spaces or commas.")
        draft.defaultPrincipals = (1...33).map { "user\($0)" }.joined(separator: ",")
        XCTAssertEqual(draft.validationMessage, "Name at most 32 principals.")
        draft.defaultPrincipals = "alper"
        draft.sourceAddresses = "10.0.0.0/8, 192.168.1.7 2001:db8::/32"
        XCTAssertNil(draft.validationMessage)
        XCTAssertEqual(draft.buildPolicy().sourceAddresses, ["10.0.0.0/8", "192.168.1.7", "2001:db8::/32"])
        for address in ["10.0.0.0/33", "example.com", "10.0.0", "2001:db8::/129", "10.0.0.0/"] {
            draft.sourceAddresses = address
            XCTAssertEqual(draft.validationMessage, "“\(address)” is not an IP address or a CIDR range such as 10.0.0.0/8.", address)
        }
        draft.sourceAddresses = ""
        draft.forceCommand = "backup\nrm -rf /"
        XCTAssertEqual(draft.validationMessage, "The forced command must be one line of at most 1024 characters.")
        draft.forceCommand = "  /usr/bin/backup  "
        XCTAssertEqual(draft.buildPolicy().forceCommand, "/usr/bin/backup")

        draft.defaultValiditySeconds = 24 * 3600
        draft.maximumValiditySeconds = 4 * 3600
        XCTAssertEqual(draft.buildPolicy().defaultValiditySeconds, 4 * 3600, "a default longer than the longest becomes the longest, as on the Mac")
        XCTAssertFalse(draft.allDefaultChoice.contains(8 * 3600))
        draft.maximumValiditySeconds = 32 * 86400
        XCTAssertEqual(draft.validationMessage, "The longest validity must be between 1 minute and 31 days.")

        draft = SSHCertificatePolicyDraft(policy: SSHCertificatePolicy(defaultPrincipals: ["alper"], defaultValiditySeconds: 90 * 60, maximumValiditySeconds: 36 * 3600, extensions: ["permit-X11-forwarding", "permit-pty"]))
        XCTAssertTrue(draft.allDefaultChoice.contains(90 * 60), "a validity set on the command line stays a choice")
        XCTAssertTrue(draft.allMaximumChoice.contains(36 * 3600))
        XCTAssertEqual(draft.buildPolicy().extensions, ["permit-pty", "permit-X11-forwarding"], "extensions keep core/sshcert's order")
        draft.extensionIDs = []
        XCTAssertEqual(draft.buildPolicy().extensions, [], "no extensions is an empty list, not the defaults")
    }

    func testIssueDraftStartsFromThePolicyAndSaysWhatItIssues() {
        let authority = SSHCertificateAuthoritySummary(vaultID: "family", vaultName: "Family", itemID: "ca", title: "Prod CA", policy: Self.policy)
        var draft = SSHCertificateIssueDraft(authority: authority)
        XCTAssertEqual(draft.principals, ["alper"])
        XCTAssertEqual(draft.validitySeconds, 8 * 3600)
        XCTAssertEqual(draft.allAllowedPrincipal, ["alper", "deploy", "root"])
        XCTAssertEqual(draft.allValidity, [15 * 60, 3600, 4 * 3600, 8 * 3600, 12 * 3600, 24 * 3600], "no validity longer than the policy's longest")
        XCTAssertEqual(draft.allPolicyExtension.map(\.label), ["Terminal", "Port forwarding", "~/.ssh/rc"])
        draft.togglePrincipal("root")
        draft.togglePrincipal("deploy")
        XCTAssertEqual(draft.principals, ["alper", "deploy", "root"], "principals keep the policy's order")
        draft.togglePrincipal("alper")
        XCTAssertEqual(draft.describe(keyTitle: "laptop"), "A certificate for “laptop” as deploy, root, valid for 8 hours, signed by “Prod CA”.")
        XCTAssertEqual(SSHCertificateLogic.issueWarning, "Servers that trust the certificate authority let this key in as the principals you choose, until the certificate expires. It can't be taken back sooner.")
        draft.principals = []
        XCTAssertEqual(draft.describe(keyTitle: "laptop"), "")
        XCTAssertEqual(draft.validationMessage, "Choose at least one principal to sign in as.")

        let onlyAllowed = SSHCertificateIssueDraft(authority: SSHCertificateAuthoritySummary(vaultID: "v", itemID: "ca", title: "CA", policy: SSHCertificatePolicy(
            allowedPrincipals: ["deploy", "root"], defaultValiditySeconds: 3600, maximumValiditySeconds: 3600, extensions: [], forceCommand: "/usr/bin/backup", sourceAddresses: ["10.0.0.0/8"]
        )))
        XCTAssertEqual(onlyAllowed.principals, ["deploy"], "without default principals it starts from the first allowed one, as the Mac does")
        XCTAssertTrue(onlyAllowed.isCommandFixed)
        XCTAssertTrue(onlyAllowed.areAddressesFixed)
        XCTAssertEqual(onlyAllowed.sourceAddresses, "10.0.0.0/8")
        XCTAssertEqual(onlyAllowed.buildIssue(keyVaultID: "personal", keyItemID: "laptop").extensions, [], "an authority that grants nothing issues nothing")

        var reader = authority
        reader.canIssue = false
        XCTAssertEqual(SSHCertificateIssueDraft(authority: reader).validationMessage, "Only members who may edit “Family” can issue certificates with “Prod CA”.")
    }

    func testIssuingCallsTheBackendWithTheChosenCertificate() async throws {
        let model = await createUnlockedModel()
        let loadedKey = await model.loadItem(vaultID: "family", itemID: "ca")
        let key = try XCTUnwrap(loadedKey)
        let authorityKey = await model.setSSHCertificateAuthority(vaultID: "family", key: key, policy: Self.policy)
        XCTAssertEqual(backend.lastSSHCertificatePolicy, Self.policy)
        XCTAssertEqual(authorityKey?.certificateAuthority?.knownHostsLine, "@cert-authority * ssh-ed25519 AAAACA Prod CA")
        XCTAssertEqual(model.noticeMessage, "This key is now a certificate authority.")

        let loadedAuthorities = await model.loadAllSSHCertificateAuthority()
        let authorities = try XCTUnwrap(loadedAuthorities)
        XCTAssertEqual(authorities.map(\.id), ["family/ca"])
        var draft = SSHCertificateIssueDraft(authority: authorities[0])
        draft.togglePrincipal("deploy")
        draft.validitySeconds = 3600
        draft.extensionIDs.remove("permit-port-forwarding")
        draft.sourceAddresses = "10.0.0.0/8"
        let issued = await model.issueSSHCertificate(draft.buildIssue(keyVaultID: "personal", keyItemID: "laptop"))
        XCTAssertEqual(backend.lastSSHCertificateIssue, SSHCertificateIssue(
            authorityVaultID: "family", authorityItemID: "ca", keyVaultID: "personal", keyItemID: "laptop", principals: ["alper", "deploy"],
            validitySeconds: 3600, extensions: ["permit-pty", "permit-user-rc"], forceCommand: "", sourceAddresses: ["10.0.0.0/8"]
        ))
        XCTAssertEqual(issued?.isSaved, true)
        XCTAssertEqual(issued?.key.allSSHCertificate.first?.principals, ["alper", "deploy"])
        XCTAssertEqual(model.noticeMessage, "Certificate issued.")
        let reloaded = await model.loadItem(vaultID: "personal", itemID: "laptop")
        XCTAssertEqual(reloaded?.allSSHCertificate.count, 1)

        let authorityItem = try XCTUnwrap(authorityKey)
        let changed = await model.setSSHCertificateAuthority(vaultID: "family", key: authorityItem, policy: Self.policy)
        XCTAssertNotNil(changed)
        XCTAssertEqual(model.noticeMessage, "Policy saved.")
        let plain = await model.removeSSHCertificateAuthority(vaultID: "family", itemID: "ca")
        XCTAssertNil(plain?.certificateAuthority)
        XCTAssertEqual(model.noticeMessage, "This key is no longer a certificate authority.")
        XCTAssertEqual(backend.allCallName.filter { $0.contains("SSHCertificate") }, [
            "setSSHCertificateAuthority", "listAllSSHCertificateAuthority", "issueSSHCertificate", "setSSHCertificateAuthority", "removeSSHCertificateAuthority",
        ])
    }

    func testIssueRequestEncodesNullExtensionsAsThePolicys() throws {
        let issue = SSHCertificateIssue(authorityVaultID: "family", authorityItemID: "ca", keyVaultID: "personal", keyItemID: "laptop", principals: [], validitySeconds: 0, extensions: nil, forceCommand: "", sourceAddresses: [])
        let encoded = try XCTUnwrap(try JSONSerialization.jsonObject(with: JSONEncoder().encode(issue)) as? [String: Any])
        XCTAssertEqual(encoded["authorityVaultId"] as? String, "family")
        XCTAssertEqual(encoded["keyItemId"] as? String, "laptop")
        XCTAssertNil(encoded["extensions"], "nil extensions leave the policy's")
        var none = issue
        none.extensions = []
        let encodedNone = try XCTUnwrap(try JSONSerialization.jsonObject(with: JSONEncoder().encode(none)) as? [String: Any])
        XCTAssertEqual(encodedNone["extensions"] as? [String], [])
    }

    func testFailedIssueShowsTheBackendsSentenceAndKeepsTheKey() async throws {
        let model = await createUnlockedModel()
        backend.sshCertificateErrorMessage = "this authority does not issue certificates for \"root\"; it allows alper, deploy"
        let issue = SSHCertificateIssue(authorityVaultID: "family", authorityItemID: "ca", keyVaultID: "personal", keyItemID: "laptop", principals: ["root"], validitySeconds: 0, extensions: nil, forceCommand: "", sourceAddresses: [])
        let issued = await model.issueSSHCertificate(issue)
        XCTAssertNil(issued)
        XCTAssertNotNil(model.errorMessage)
        XCTAssertTrue(model.errorMessage?.contains("root") ?? false)
        backend.sshCertificateErrorMessage = nil
        let key = await model.loadItem(vaultID: "personal", itemID: "laptop")
        XCTAssertEqual(key?.allSSHCertificate, [])
    }

    func testAnUnsavedCertificateLeavesTheKeyAsItWas() async {
        let model = await createUnlockedModel()
        backend.allItemByVaultID["family"]?[1].certificateAuthority = ItemSSHCertificateAuthority(policy: Self.policy)
        backend.isSSHCertificateSaved = false
        let issue = SSHCertificateIssue(authorityVaultID: "family", authorityItemID: "ca", keyVaultID: "personal", keyItemID: "laptop", principals: ["alper"], validitySeconds: 0, extensions: nil, forceCommand: "", sourceAddresses: [])
        let issued = await model.issueSSHCertificate(issue)
        XCTAssertEqual(issued?.isSaved, false)
        XCTAssertFalse(issued?.certificate.text.isEmpty ?? true, "the answer holds the certificate to copy")
        let key = await model.loadItem(vaultID: "personal", itemID: "laptop")
        XCTAssertEqual(key?.allSSHCertificate, [])
    }
}
