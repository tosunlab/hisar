import SwiftUI

/// Settings → Service accounts (docs/docs/security/service-accounts.md): tokens that let CI read the vaults the user gives them. Sign-ins of a service
/// account that requires approval come to Approvals, like the Mac's requests.
struct ServiceAccountsView: View {
    @EnvironmentObject private var model: AppModel
    /// previewServiceAccounts, set only by the debug screenshot preview, is shown instead of loading.
    var previewServiceAccounts: [ServiceAccount]? = nil
    @State private var allServiceAccount: [ServiceAccount]?
    @State private var didFail = false
    @State private var isCreating = false
    @State private var created: CreatedServiceAccount?

    var body: some View {
        List {
            if didFail {
                Section {
                    ErrorBanner(message: allServiceAccount == nil
                                ? "Couldn't load your service accounts."
                                : "Couldn't refresh your service accounts. Showing the last loaded list.")
                    Button("Retry") { Task { await load() } }
                        .accessibilityIdentifier("retry-service-accounts")
                }
            } else if let errorMessage = model.errorMessage {
                Section { ErrorBanner(message: errorMessage) }
            }
            if let allServiceAccount {
                Section {
                    ForEach(allServiceAccount) { serviceAccount in
                        NavigationLink {
                            ServiceAccountView(serviceAccountID: serviceAccount.id, allServiceAccount: $allServiceAccount) {
                                await load()
                            }
                        } label: {
                            ServiceAccountRow(serviceAccount: serviceAccount)
                        }
                        .accessibilityIdentifier("service-account-\(serviceAccount.name)")
                    }
                    Button {
                        isCreating = true
                    } label: {
                        Label("Create service account", systemImage: "plus")
                    }
                    .accessibilityIdentifier("create-service-account")
                } footer: {
                    Text("A service account lets CI run hisar run, hisar read and hisar get with a token, reading only the vaults you give it.")
                        .foregroundStyle(.themeSecondary)
                }
            } else if !didFail {
                Label {
                    Text("Loading service accounts…")
                } icon: {
                    ProgressView()
                }
                .foregroundStyle(.themeSecondary)
            }
        }
        .applyThemedListStyle()
        .refreshable { await load() }
        .navigationTitle("Service accounts")
        .task { await load() }
        .sheet(isPresented: $isCreating) {
            NavigationStack {
                CreateServiceAccountView { result in
                    isCreating = false
                    created = result
                    Task { await load() }
                }
            }
        }
        .sheet(item: Binding(get: { created.map(CreatedToken.init) }, set: { if $0 == nil { created = nil } })) { token in
            NavigationStack {
                ServiceAccountTokenView(created: token.created) { created = nil }
            }
            .interactiveDismissDisabled()
        }
    }

    private func load() async {
        if let previewServiceAccounts {
            allServiceAccount = previewServiceAccounts
            return
        }
        model.clearError()
        if let listed = await model.loadAllServiceAccount() {
            allServiceAccount = listed
            didFail = false
        } else {
            didFail = true
        }
    }
}

/// CreatedToken identifies the token sheet.
private struct CreatedToken: Identifiable {
    var created: CreatedServiceAccount
    var id: String { created.serviceAccount.id }
}

struct ServiceAccountRow: View {
    var serviceAccount: ServiceAccount

    var body: some View {
        Label {
            VStack(alignment: .leading, spacing: 2) {
                HStack {
                    Text(serviceAccount.name)
                    if serviceAccount.requireApproval {
                        Text("Requires approval")
                            .font(.caption)
                            .foregroundStyle(.themeSecondary)
                            .accessibilityIdentifier("service-account-requires-approval")
                    }
                }
                Text(serviceAccount.describeStatus())
                    .font(.footnote)
                    .foregroundStyle(.themeSecondary)
            }
        } icon: {
            Image(systemName: "server.rack")
        }
        .accessibilityElement(children: .combine)
    }
}

struct CreateServiceAccountView: View {
    var finish: (CreatedServiceAccount) -> Void
    /// previewVaults, set only by the debug screenshot preview, replaces the unlocked vaults.
    var previewVaults: [VaultSummary]? = nil

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var lifetimeDays = ServiceAccountLogic.defaultLifetimeDays
    @State private var isApprovalRequired = false
    @State private var chosenVaultIDs: Set<String> = []
    @State private var isCreating = false

    /// The initial values are for the debug screenshot preview; the app opens the form empty.
    init(previewVaults: [VaultSummary]? = nil, initialName: String = "", isInitiallyApprovalRequired: Bool = false, initialVaultIDs: Set<String> = [],
         finish: @escaping (CreatedServiceAccount) -> Void) {
        self.previewVaults = previewVaults
        self.finish = finish
        _name = State(initialValue: initialName)
        _isApprovalRequired = State(initialValue: isInitiallyApprovalRequired)
        _chosenVaultIDs = State(initialValue: initialVaultIDs)
    }

    var body: some View {
        let allGrantableVault = ServiceAccountLogic.listGrantableVaults(previewVaults ?? model.allVault)
        Form {
            if let errorMessage = model.errorMessage {
                Section { ErrorBanner(message: errorMessage) }
            }
            Section {
                TextField("Name", text: $name, prompt: Text("GitHub deploy"))
                    .textInputAutocapitalization(.never)
                    .accessibilityIdentifier("service-account-name")
                Picker("Expires after", selection: $lifetimeDays) {
                    ForEach(ServiceAccountLogic.allLifetimeDays, id: \.self) { days in
                        Text(ServiceAccountLogic.describeLifetime(days: days)).tag(days)
                    }
                }
            }
            Section {
                Toggle("Require approval", isOn: $isApprovalRequired)
                    .accessibilityIdentifier("service-account-require-approval")
            } footer: {
                Text("Each sign-in waits until you approve it here or on your Mac. A leaked token alone reads nothing. This can't be turned off later.")
                    .foregroundStyle(.themeSecondary)
            }
            Section {
                ForEach(allGrantableVault) { vault in
                    Toggle(vault.name, isOn: Binding(
                        get: { chosenVaultIDs.contains(vault.id) },
                        set: { isOn in
                            if isOn { chosenVaultIDs.insert(vault.id) } else { chosenVaultIDs.remove(vault.id) }
                        }
                    ))
                    .accessibilityIdentifier("service-account-vault-\(vault.name)")
                }
            } header: {
                Text("Vaults it can read")
            } footer: {
                Text(allGrantableVault.isEmpty
                     ? "Only shared vaults you own can be given to a service account. You can give vaults later."
                     : "Only shared vaults you own are listed.")
                    .foregroundStyle(.themeSecondary)
            }
        }
        .applyThemedListStyle()
        .navigationTitle("New service account")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear { model.clearError() }
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("Cancel") { dismiss() }
            }
            ToolbarItem(placement: .confirmationAction) {
                Button("Create") {
                    Task {
                        isCreating = true
                        let vaultIDs = allGrantableVault.map(\.id).filter(chosenVaultIDs.contains)
                        if let result = await model.createServiceAccount(name: name, lifetimeDays: lifetimeDays, isApprovalRequired: isApprovalRequired, vaultIDs: vaultIDs) {
                            finish(result)
                        }
                        isCreating = false
                    }
                }
                .disabled(isCreating || name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                .accessibilityIdentifier("submit-service-account")
            }
        }
    }
}

/// Shows a new service account's token once, with Copy and the warning; it is gone when the sheet closes.
struct ServiceAccountTokenView: View {
    var created: CreatedServiceAccount
    var finish: () -> Void

    @EnvironmentObject private var model: AppModel

    var body: some View {
        List {
            Section {
                Label(ServiceAccountLogic.tokenWarning, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(.themeWarning)
                    .accessibilityIdentifier("service-account-token-warning")
                Text(created.token)
                    .font(.system(.footnote, design: .monospaced))
                    .textSelection(.enabled)
                    .accessibilityIdentifier("service-account-token")
                Button {
                    model.copyText(created.token, label: "Token")
                } label: {
                    Label("Copy", systemImage: "doc.on.doc")
                }
                .accessibilityIdentifier("copy-service-account-token")
            } footer: {
                Text("Store it as the CI secret HISAR_SERVICE_ACCOUNT_TOKEN.")
                    .foregroundStyle(.themeSecondary)
            }
            if !created.grantErrors.isEmpty {
                Section("Vaults Hisar couldn't give it") {
                    ForEach(created.grantErrors, id: \.self) { grantError in
                        Text(grantError)
                    }
                }
            }
        }
        .applyThemedListStyle()
        .navigationTitle(created.serviceAccount.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Done", action: finish)
                    .accessibilityIdentifier("dismiss-service-account-token")
            }
        }
    }
}

struct ServiceAccountView: View {
    var serviceAccountID: String
    @Binding var allServiceAccount: [ServiceAccount]?
    var reload: () async -> Void

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var isDeleteConfirmationShown = false
    @State private var isApprovalConfirmationShown = false

    private var serviceAccount: ServiceAccount? {
        allServiceAccount?.first { $0.id == serviceAccountID }
    }

    var body: some View {
        if let serviceAccount {
            List {
                if let errorMessage = model.errorMessage {
                    Section { ErrorBanner(message: errorMessage) }
                }
                Section {
                    LabeledContent("Status", value: serviceAccount.describeStatus())
                    LabeledContent("Approval", value: serviceAccount.requireApproval ? "Required for each sign-in" : "Not required")
                        .accessibilityIdentifier("service-account-approval")
                }
                Section {
                    ForEach(serviceAccount.vaults) { vault in
                        VStack(alignment: .leading, spacing: 2) {
                            Text(vault.vaultName)
                            if vault.isOutdated {
                                Text("Needs the vault's new key")
                                    .font(.footnote)
                                    .foregroundStyle(.themeWarning)
                            }
                        }
                        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                            Button("Take back", role: .destructive) {
                                Task {
                                    if await model.revokeServiceAccountVault(serviceAccount, vault: vault) { await reload() }
                                }
                            }
                        }
                        .accessibilityIdentifier("service-account-vault-\(vault.vaultName)")
                    }
                    Menu {
                        ForEach(ServiceAccountLogic.listGrantableVaults(model.allVault, excluding: serviceAccount)) { vault in
                            Button(vault.name) {
                                Task {
                                    if await model.grantServiceAccountVault(serviceAccount, vault: vault) { await reload() }
                                }
                            }
                        }
                    } label: {
                        Label("Give vault", systemImage: "plus")
                    }
                    .disabled(serviceAccount.isExpired)
                    .accessibilityIdentifier("grant-service-account-vault")
                } header: {
                    Text("Vaults it can read")
                } footer: {
                    Text("Swipe a vault to take it back. Hisar then rotates its key, because the token holder may have kept it.")
                        .foregroundStyle(.themeSecondary)
                }
                if !serviceAccount.requireApproval {
                    Section {
                        Button("Require approval…") { isApprovalConfirmationShown = true }
                            .accessibilityIdentifier("require-service-account-approval")
                    } footer: {
                        Text("Each later sign-in waits until you approve it here or on your Mac.")
                            .foregroundStyle(.themeSecondary)
                    }
                }
                Section {
                    Button("Delete service account", role: .destructive) { isDeleteConfirmationShown = true }
                        .frame(maxWidth: .infinity)
                        .accessibilityIdentifier("delete-service-account")
                }
            }
            .applyThemedListStyle()
            .navigationTitle(serviceAccount.name)
            .navigationBarTitleDisplayMode(.inline)
            .onAppear { model.clearError() }
            .confirmationDialog("Require approval for \(serviceAccount.name)?", isPresented: $isApprovalConfirmationShown, titleVisibility: .visible) {
                Button("Require approval") {
                    Task {
                        if await model.requireServiceAccountApproval(serviceAccount) { await reload() }
                    }
                }
                .accessibilityIdentifier("confirm-require-service-account-approval")
            } message: {
                Text("Every sign-in will wait for your approval. This can't be turned off.")
            }
            .confirmationDialog("Delete \(serviceAccount.name)?", isPresented: $isDeleteConfirmationShown, titleVisibility: .visible) {
                Button("Delete service account", role: .destructive) {
                    Task {
                        if await model.deleteServiceAccount(serviceAccount) {
                            await reload()
                            dismiss()
                        }
                    }
                }
                .accessibilityIdentifier("confirm-delete-service-account")
            } message: {
                Text("Its token stops working at once, and Hisar rotates the keys of the vaults it could read.")
            }
        } else {
            ContentUnavailableView("Service account deleted", systemImage: "server.rack")
        }
    }
}
