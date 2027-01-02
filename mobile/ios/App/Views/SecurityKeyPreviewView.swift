#if DEBUG
import SwiftUI

// -HisarSecurityKeyPreview settings|add|lock|sshkey shows the security key screens with made-up keys, for screenshots.
struct SecurityKeyPreviewView: View {
    static let argument = "-HisarSecurityKeyPreview"

    enum Mode: String {
        case settings
        case add
        case lock
        // A security key SSH key's page (docs/docs/security/ssh-agent.md#security-key-ssh-keys).
        case sshkey
    }

    private static let sshKeyItem = ItemDetail(
        id: "yubikey-ssh", category: ItemDetail.categorySSHKey, title: "YubiKey 5C",
        publicKey: "sk-ssh-ed25519@openssh.com AAAAGnNrLXNzaC1lZDI1NTE5QG9wZW5zc2guY29tAAAAICFo/k5LU8863u66YC9eUO2170QduohPURkQnbLa/dczAAAABHNzaDo= YubiKey 5C",
        fingerprint: "SHA256:6WZVJ44bqhAWLVP4Ns0TDkoSQSsZo/h2K+mEvOaNFbw", keyType: "sk-ssh-ed25519@openssh.com"
    )

    private static var sshKeyPreviewItem: ItemDetail {
        var item = sshKeyItem
        item.sshSecurityKey = ItemSSHSecurityKey(application: "ssh:", isTouchRequired: true, isPINRequired: true, isResident: false)
        return item
    }

    static func readMode() -> Mode? {
        let allArgument = ProcessInfo.processInfo.arguments
        guard let index = allArgument.firstIndex(of: argument), index + 1 < allArgument.count else { return nil }
        return Mode(rawValue: allArgument[index + 1])
    }

    var mode: Mode

    @State private var name = "YubiKey 5C NFC"
    @State private var password = "correct horse battery"

    private static let allKey = [
        SecurityKeySummary(id: "k1", name: "YubiKey 5C NFC", isUserVerified: true, addedAt: "2026-11-02T09:30:00Z", lastUsedAt: "2027-01-01T18:12:00Z"),
        SecurityKeySummary(id: "k2", name: "Backup key (drawer)", isUserVerified: false, addedAt: "2026-11-02T09:34:00Z"),
    ]

    var body: some View {
        switch mode {
        case .settings:
            NavigationStack {
                List {
                    Section {
                        Toggle(isOn: .constant(true)) { Label("Unlock with Face ID", systemImage: "faceid") }
                    }
                    SecurityKeysList(allKey: Self.allKey, isBusy: false, add: {}, rename: { _ in }, remove: { _ in })
                }
                .applyThemedListStyle()
                .navigationTitle("Security")
            }
        case .add:
            AddSecurityKeyForm(name: $name, password: $password, isAdding: true, errorMessage: nil, cancel: {}, add: {})
        case .sshkey:
            NavigationStack {
                List {
                    SSHKeySection(item: Self.sshKeyPreviewItem, copy: { _, _ in }, copyReference: { _ in })
                }
                .applyThemedListStyle()
                .navigationTitle("YubiKey 5C")
            }
        case .lock:
            UnlockPanel(
                email: "alper@tryhisar.com", isBiometricReady: false, isBiometricEnabled: false, isBiometricAvailable: true, lockCount: 0,
                biometryName: "Face ID", isBusy: false, errorMessage: nil,
                submitPassword: { _ in false }, submitBiometric: {},
                isSecurityKeyReady: true, submitSecurityKey: {},
                signOut: {}, showLostKeyHelp: {}
            )
        }
    }
}
#endif
