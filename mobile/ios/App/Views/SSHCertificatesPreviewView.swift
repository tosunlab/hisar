#if DEBUG
import SwiftUI

// -HisarSSHCertificatesPreview key|authority|authority-lines|policy|issue|issue-summary|issued shows the SSH certificate screens with made-up data, for
// screenshots. Debug builds only; the keys and certificates are obvious placeholders.
struct SSHCertificatesPreviewView: View {
    static let argument = "-HisarSSHCertificatesPreview"

    enum Mode: String {
        case key
        case authority
        case authorityLines = "authority-lines"
        case policy
        case issue
        case issueSummary = "issue-summary"
        case issued
    }

    static func readMode() -> Mode? {
        let allArgument = ProcessInfo.processInfo.arguments
        guard let index = allArgument.firstIndex(of: argument), index + 1 < allArgument.count else { return nil }
        return Mode(rawValue: allArgument[index + 1])
    }

    static let personalVault = VaultSummary(id: "personal", name: "Personal", type: VaultSummary.typePersonal, role: Member.vaultRoleOwner, itemCount: 24)
    static let teamVault = VaultSummary(id: "team", name: "Team", type: VaultSummary.typeShared, role: Member.vaultRoleEditor, itemCount: 7)

    static let policy = SSHCertificatePolicy(
        defaultPrincipals: ["alper", "deploy"], allowedPrincipals: ["root"], defaultValiditySeconds: 8 * 3600, maximumValiditySeconds: 24 * 3600,
        extensions: SSHCertificateLogic.defaultExtensionIDs, sourceAddresses: ["10.0.0.0/8"]
    )

    private static let authorityLine = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPreviewOnlyNotARealCertificateAuthorityKey0 Prod CA"

    static let authority = ItemDetail(
        id: "prod-ca", revision: "r1", category: ItemDetail.categorySSHKey, title: "Prod CA",
        publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPreviewOnlyNotARealCertificateAuthorityKey0",
        fingerprint: "SHA256:pR3vIeW0nLyN0tAr3aLCaF1ngErPr1nT00000000000", keyType: "ed25519"
    ).with(authority: ItemSSHCertificateAuthority(policy: policy, trustedUserCAKeysLine: authorityLine, knownHostsLine: "@cert-authority * \(authorityLine)"))

    static let certificate = ItemSSHCertificate(
        text: "ssh-ed25519-cert-v01@openssh.com AAAAIHNzaC1lZDI1NTE5LWNlcnQtdjAxQG9wZW5zc2guY29tAAAAIPreviewOnlyNotARealCertificate laptop",
        keyID: "alper@example.com (laptop)", serial: "8421337", principals: ["alper", "deploy"],
        validBefore: ISO8601DateFormatter().string(from: Date().addingTimeInterval(7 * 3600 + 20 * 60)),
        extensions: SSHCertificateLogic.defaultExtensionIDs, sourceAddresses: ["10.0.0.0/8"], authorityTitle: "Prod CA"
    )

    static let key = ItemDetail(
        id: "laptop", revision: "r1", category: ItemDetail.categorySSHKey, title: "laptop",
        publicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPreviewOnlyNotARealLaptopKey000000000000000",
        fingerprint: "SHA256:l4pT0pPr3vIeW0nLyN0tAr3aLK3y0000000000000000", keyType: "ed25519"
    ).with(certificates: [
        certificate,
        ItemSSHCertificate(
            text: "ssh-ed25519-cert-v01@openssh.com AAAAPreviewOnly laptop", keyID: "alper@example.com (laptop)", serial: "7310002", principals: ["root"],
            validBefore: ISO8601DateFormatter().string(from: Date().addingTimeInterval(40 * 60)), extensions: ["permit-pty"],
            forceCommand: "/usr/bin/backup", authorityTitle: "Staging CA"
        ),
    ])

    static let allAuthority = [
        SSHCertificateAuthoritySummary(vaultID: "team", vaultName: "Team", itemID: "prod-ca", title: "Prod CA", policy: policy),
        SSHCertificateAuthoritySummary(vaultID: "team", vaultName: "Team", itemID: "staging-ca", title: "Staging CA", policy: SSHCertificatePolicy(
            defaultPrincipals: ["deploy"], defaultValiditySeconds: 3600, maximumValiditySeconds: 4 * 3600, extensions: ["permit-pty"], forceCommand: "/usr/bin/backup"
        )),
    ]

    var mode: Mode

    var body: some View {
        NavigationStack {
            switch mode {
            case .key:
                ItemDetailView(vaultID: "personal", itemID: "laptop", previewItem: Self.key, previewVault: Self.personalVault)
            case .authority:
                ItemDetailView(vaultID: "team", itemID: "prod-ca", previewItem: Self.authority, previewVault: Self.teamVault)
            case .authorityLines:
                // The authority page below its policy: the trust lines and certificates.
                List {
                    SSHCertificateSections(item: Self.authority, vaultName: "Team", isWritable: true, openSheet: { _ in }, removeAuthority: {})
                }
                .applyThemedListStyle()
                .navigationTitle("Prod CA")
                .navigationBarTitleDisplayMode(.inline)
            case .policy:
                SSHCertificatePolicyEditorView(vaultID: "team", key: Self.authority, vaultName: "Team") { _ in }
            case .issue:
                SSHCertificateIssueView(vaultID: "personal", key: Self.key.with(certificates: []), previewAuthorities: Self.allAuthority) { _ in }
            case .issueSummary:
                SSHCertificateIssueView(vaultID: "personal", key: Self.key.with(certificates: []), previewAuthorities: Self.allAuthority, isPreviewScrolledToSummary: true) { _ in }
            case .issued:
                SSHCertificateIssueView(vaultID: "personal", key: Self.key, previewIssued: IssuedSSHCertificate(certificate: Self.certificate, isSaved: true, key: Self.key)) { _ in }
            }
        }
    }
}

private extension ItemDetail {
    func with(authority: ItemSSHCertificateAuthority) -> ItemDetail {
        var changed = self
        changed.certificateAuthority = authority
        return changed
    }

    func with(certificates: [ItemSSHCertificate]) -> ItemDetail {
        var changed = self
        changed.allSSHCertificate = certificates
        return changed
    }
}
#endif
