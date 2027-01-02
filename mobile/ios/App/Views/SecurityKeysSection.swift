import SwiftUI

/// SecurityKeysSection is Settings, Security, Security keys: the FIDO2 keys that unlock this iPhone instead of the master
/// password (docs/docs/security/accounts.md#security-keys). Shown only where iOS supports them (Status.securityKeyAvailable, iOS 26.4 and later).
struct SecurityKeysSection: View {
    @EnvironmentObject private var model: AppModel
    @State private var isAddSheetShown = false
    @State private var renamingKey: SecurityKeySummary?
    @State private var removingKey: SecurityKeySummary?

    var body: some View {
        SecurityKeysList(
            allKey: model.allSecurityKey,
            isBusy: model.isBusy,
            add: { isAddSheetShown = true },
            rename: { renamingKey = $0 },
            remove: { removingKey = $0 }
        )
        .task { await model.refreshSecurityKeys() }
        .sheet(isPresented: $isAddSheetShown) {
            AddSecurityKeySheet(suggestedName: model.allSecurityKey.isEmpty ? "Security key" : "Backup security key")
        }
        .sheet(item: $renamingKey) { key in
            RenameSecurityKeySheet(key: key)
        }
        .alert("Remove \(removingKey?.name ?? "security key")?", isPresented: Binding(get: { removingKey != nil }, set: { if !$0 { removingKey = nil } })) {
            Button("Cancel", role: .cancel) { removingKey = nil }
            Button("Remove", role: .destructive) {
                guard let key = removingKey else { return }
                removingKey = nil
                Task { await model.removeSecurityKey(key) }
            }
        } message: {
            Text("This key will no longer unlock Hisar on this iPhone. Your master password still does.")
        }
    }
}

/// SecurityKeysList is the section's rows, apart from the model so the debug preview can show them.
struct SecurityKeysList: View {
    static let explanation = "Hold a FIDO2 security key, such as a YubiKey, near the top of this iPhone or plug it in to unlock Hisar instead of typing your master password. A key with a PIN asks for it every time. Your master password still unlocks Hisar and is still needed at least every 14 days. A security key does not replace your Secret Key or Emergency Kit."

    var allKey: [SecurityKeySummary]
    var isBusy: Bool
    var add: () -> Void
    var rename: (SecurityKeySummary) -> Void
    var remove: (SecurityKeySummary) -> Void

    var body: some View {
        Section {
            ForEach(allKey) { key in
                VStack(alignment: .leading, spacing: 2) {
                    Label(key.name, systemImage: "key.horizontal")
                    Text(key.details)
                        .font(.footnote)
                        .foregroundStyle(.themeSecondary)
                }
                .accessibilityElement(children: .combine)
                .accessibilityIdentifier("security-key-row")
                .swipeActions {
                    Button("Remove", role: .destructive) { remove(key) }
                    Button("Rename") { rename(key) }
                }
                .contextMenu {
                    Button("Rename", systemImage: "pencil") { rename(key) }
                    Button("Remove", systemImage: "trash", role: .destructive) { remove(key) }
                }
            }
            Button(action: add) {
                Label("Add a security key", systemImage: "plus")
            }
            .disabled(isBusy || allKey.count >= 10)
            .accessibilityIdentifier("add-security-key")
        } header: {
            Text("Security keys")
                .foregroundStyle(.themeSecondary)
        } footer: {
            Text(Self.explanation)
                .foregroundStyle(.themeSecondary)
        }
    }
}

struct AddSecurityKeySheet: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    var suggestedName: String
    @State private var name = ""
    @State private var password = ""
    @State private var isAdding = false

    var body: some View {
        AddSecurityKeyForm(
            name: $name,
            password: $password,
            isAdding: isAdding,
            errorMessage: model.errorMessage,
            cancel: {
                if isAdding { model.cancelSecurityKey() }
                dismiss()
            },
            add: add
        )
        .onAppear {
            model.clearError()
            if name.isEmpty { name = suggestedName }
        }
    }

    private func add() {
        let enteredPassword = password
        isAdding = true
        Task {
            let isAdded = await model.addSecurityKey(password: enteredPassword, name: name)
            isAdding = false
            if isAdded {
                password = ""
                dismiss()
            }
        }
    }
}

/// AddSecurityKeyForm asks for the key's name and the master password; iOS then shows its own security key sheet.
struct AddSecurityKeyForm: View {
    @Binding var name: String
    @Binding var password: String
    var isAdding: Bool
    var errorMessage: String?
    var cancel: () -> Void
    var add: () -> Void

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Name", text: $name)
                        .textInputAutocapitalization(.words)
                        .accessibilityIdentifier("security-key-name")
                } header: {
                    Text("Name")
                        .foregroundStyle(.themeSecondary)
                }
                Section {
                    CredentialField("Master password", text: $password)
                        .textContentType(.password)
                        .accessibilityIdentifier("security-key-password")
                        .concealWhen(isAdding)
                } footer: {
                    Text("After you continue, hold your security key near the top of the iPhone or plug it in, and touch it when asked. If it has a PIN, iOS asks for it.")
                        .foregroundStyle(.themeSecondary)
                }
                if isAdding {
                    Section {
                        HStack(spacing: 10) {
                            ProgressView()
                            Text("Waiting for your security key…")
                        }
                        .accessibilityIdentifier("security-key-waiting")
                    }
                }
                if let errorMessage {
                    Section {
                        ErrorBanner(message: errorMessage)
                    }
                }
            }
            .navigationTitle("Add a security key")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", role: .cancel, action: cancel)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Continue", action: add)
                        .disabled(isAdding || password.isEmpty || name.trimmingCharacters(in: .whitespaces).isEmpty)
                        .accessibilityIdentifier("security-key-continue")
                }
            }
        }
        .interactiveDismissDisabled(isAdding)
    }
}

struct RenameSecurityKeySheet: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    var key: SecurityKeySummary
    @State private var name = ""

    var body: some View {
        NavigationStack {
            Form {
                TextField("Name", text: $name)
                    .accessibilityIdentifier("security-key-new-name")
            }
            .navigationTitle("Rename security key")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel", role: .cancel) { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Save") {
                        Task {
                            if await model.renameSecurityKey(id: key.id, name: name) { dismiss() }
                        }
                    }
                    .disabled(name.trimmingCharacters(in: .whitespaces).isEmpty)
                }
            }
        }
        .onAppear { name = key.name }
        .presentationDetents([.medium])
    }
}
