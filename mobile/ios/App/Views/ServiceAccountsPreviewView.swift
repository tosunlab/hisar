#if DEBUG
import SwiftUI

// -HisarServiceAccountsPreview list|create|token|detail|detail-plain shows the service account screens with made-up data, for
// screenshots. Debug builds only; the token is an obvious placeholder.
struct ServiceAccountsPreviewView: View {
    static let argument = "-HisarServiceAccountsPreview"

    enum Mode: String {
        case list
        case create
        case token
        case detail
        case detailPlain = "detail-plain"
    }

    static func readMode() -> Mode? {
        let allArgument = ProcessInfo.processInfo.arguments
        guard let index = allArgument.firstIndex(of: argument), index + 1 < allArgument.count else { return nil }
        return Mode(rawValue: allArgument[index + 1])
    }

    static let allVault = [
        VaultSummary(id: "personal", name: "Personal", type: VaultSummary.typePersonal, role: Member.vaultRoleOwner, itemCount: 24),
        VaultSummary(id: "deploy", name: "Deploy keys", type: VaultSummary.typeOrganization, role: Member.vaultRoleOwner, itemCount: 6, organizationID: "acme"),
        VaultSummary(id: "staging", name: "Staging", type: VaultSummary.typeShared, role: Member.vaultRoleOwner, itemCount: 9),
        VaultSummary(id: "team", name: "Team", type: VaultSummary.typeShared, role: "editor", itemCount: 7),
    ]

    static let allServiceAccount = [
        ServiceAccount(
            id: "sa-deploy", name: "GitHub deploy", createdAt: "2026-11-02T09:00:00Z", expiresAt: "2027-01-31T09:00:00Z",
            lastUsedAt: ISO8601DateFormatter().string(from: Date().addingTimeInterval(-3 * 3600)), requireApproval: true,
            vaults: [
                ServiceAccount.Vault(vaultID: "deploy", vaultName: "Deploy keys"),
                ServiceAccount.Vault(vaultID: "staging", vaultName: "Staging", isOutdated: true),
            ]
        ),
        ServiceAccount(
            id: "sa-nightly", name: "Nightly backup", createdAt: "2026-12-10T09:00:00Z", expiresAt: "2027-12-10T09:00:00Z",
            vaults: [ServiceAccount.Vault(vaultID: "staging", vaultName: "Staging")]
        ),
    ]

    var mode: Mode

    @State private var allServiceAccount: [ServiceAccount]? = ServiceAccountsPreviewView.allServiceAccount

    var body: some View {
        NavigationStack {
            switch mode {
            case .list:
                ServiceAccountsView(previewServiceAccounts: Self.allServiceAccount)
            case .create:
                CreateServiceAccountView(previewVaults: Self.allVault, initialName: "Staging deploy", isInitiallyApprovalRequired: true, initialVaultIDs: ["deploy"]) { _ in }
            case .token:
                ServiceAccountTokenView(created: CreatedServiceAccount(
                    serviceAccount: Self.allServiceAccount[0],
                    token: "hisar_sa1.0000-preview-only-not-a-real-token.EXAMPLE-EXAMPLE-EXAMPLE.aHR0cHM6Ly9ldS50cnloaXNhci5jb20"
                )) {}
            case .detail:
                ServiceAccountView(serviceAccountID: "sa-deploy", allServiceAccount: $allServiceAccount) {}
            case .detailPlain:
                ServiceAccountView(serviceAccountID: "sa-nightly", allServiceAccount: $allServiceAccount) {}
            }
        }
    }
}
#endif
