import SwiftUI

/// The sheets an SSH key's page opens for its certificates (docs/docs/security/ssh-agent.md#ssh-certificates).
enum SSHCertificateSheet: String, Identifiable {
    case policy
    case issue

    var id: String { rawValue }
}

/// An SSH key's certificate sections, as the Mac's certificate panel: the certificate authority it is (its policy, the
/// lines servers and computers trust it with, Edit policy and Stop being a certificate authority), or Use as certificate
/// authority; then its current certificates and Issue certificate. Host certificates are the command line's only.
struct SSHCertificateSections: View {
    var item: ItemDetail
    var vaultName: String
    /// isWritable: the user may edit the key's vault, which changing its authority needs.
    var isWritable: Bool
    var openSheet: (SSHCertificateSheet) -> Void
    var removeAuthority: () -> Void

    @EnvironmentObject private var model: AppModel
    @State private var hostPattern = ""

    var body: some View {
        if let authority = item.certificateAuthority {
            buildAuthoritySection(authority)
            buildTrustSection(authority)
        } else if isWritable && !item.isSecurityKeySSHKey {
            // A security key SSH key cannot be an authority: Hisar signs certificates with the authority's private key itself.
            Section {
                Button {
                    openSheet(.policy)
                } label: {
                    Label("Use as certificate authority", systemImage: "checkmark.shield")
                }
                .accessibilityIdentifier("ssh-use-as-authority")
            } header: {
                Text("Certificate authority")
                    .foregroundStyle(.themeSecondary)
            } footer: {
                Text("Sign short-lived certificates with this key, so servers trust one key instead of everyone's.")
                    .foregroundStyle(.themeSecondary)
            }
        }
        buildCertificatesSection()
    }

    private func buildAuthoritySection(_ authority: ItemSSHCertificateAuthority) -> some View {
        Section {
            if !authority.policyError.isEmpty {
                ErrorBanner(message: authority.policyError)
            }
            ForEach(SSHCertificateLogic.describePolicy(authority.policy), id: \.name) { row in
                LabeledContent {
                    Text(row.value)
                        .font(row.isMonospaced ? .body.monospaced() : .body)
                        .multilineTextAlignment(.trailing)
                } label: {
                    Text(row.name)
                }
                .accessibilityIdentifier("ssh-authority-\(row.name.lowercased())")
            }
            if isWritable {
                Button {
                    openSheet(.policy)
                } label: {
                    Label("Edit policy", systemImage: "pencil")
                }
                .accessibilityIdentifier("ssh-edit-policy")
                Button(role: .destructive) {
                    removeAuthority()
                } label: {
                    Label("Stop being a certificate authority", systemImage: "xmark.shield")
                }
                .accessibilityIdentifier("ssh-remove-authority")
            }
        } header: {
            Label("Certificate authority", systemImage: "checkmark.shield")
                .foregroundStyle(.themeSecondary)
        } footer: {
            Text("\(SSHCertificateLogic.authorityExplanation) Everyone who may edit “\(vaultName)” can issue certificates with it.")
                .foregroundStyle(.themeSecondary)
        }
    }

    @ViewBuilder
    private func buildTrustSection(_ authority: ItemSSHCertificateAuthority) -> some View {
        Section {
            TrustLineRow(label: "On servers, in the file TrustedUserCAKeys names", line: authority.trustedUserCAKeysLine, identifier: "ssh-trusted-user-ca-line") {
                model.copyText(authority.trustedUserCAKeysLine, label: "TrustedUserCAKeys line")
            }
        } header: {
            Text("Trust it on servers")
                .foregroundStyle(.themeSecondary)
        }
        let knownHostsLine = SSHCertificateLogic.buildKnownHostsLine(authority.knownHostsLine, hostPattern: hostPattern)
        Section {
            TextField("Hosts", text: $hostPattern, prompt: Text("* or *.example.com"))
                .font(.body.monospaced())
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .accessibilityIdentifier("ssh-known-hosts-pattern")
            if let knownHostsLine {
                TrustLineRow(label: "On computers, in ~/.ssh/known_hosts, to trust host certificates", line: knownHostsLine, identifier: "ssh-known-hosts-line") {
                    model.copyText(knownHostsLine, label: "known_hosts line")
                }
            } else {
                Text("Give host patterns without spaces, such as *.example.com.")
                    .foregroundStyle(.themeWarning)
            }
        } header: {
            Text("Trust host certificates")
                .foregroundStyle(.themeSecondary)
        } footer: {
            Text(SSHCertificateLogic.hostCertificateNote)
                .foregroundStyle(.themeSecondary)
        }
    }

    private func buildCertificatesSection() -> some View {
        Section {
            ForEach(item.allSSHCertificate) { certificate in
                SSHCertificateRow(certificate: certificate) {
                    model.copyText(certificate.text, label: "Certificate")
                }
            }
            Button {
                openSheet(.issue)
            } label: {
                Label("Issue certificate", systemImage: "plus")
            }
            .accessibilityIdentifier("ssh-issue-certificate")
        } header: {
            Text("Certificates")
                .foregroundStyle(.themeSecondary)
        } footer: {
            if item.allSSHCertificate.isEmpty {
                Text("A certificate lets this key sign in to servers that trust a certificate authority, until it expires.")
                    .foregroundStyle(.themeSecondary)
            }
        }
    }
}

/// A line to paste into a server's or computer's configuration, with Copy.
private struct TrustLineRow: View {
    var label: String
    var line: String
    var identifier: String
    var copy: () -> Void

    var body: some View {
        HStack(spacing: 0) {
            CopyFieldButton(label: label, value: line, identifier: identifier, copy: copy) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(label)
                        .font(.footnote)
                        .foregroundStyle(.themeSecondary)
                    Text(line)
                        .font(.footnote.monospaced())
                        .lineLimit(4)
                }
            }
            CopyIconButton(copy: copy)
        }
        .fixedSize(horizontal: false, vertical: true)
        .listRowInsets(EdgeInsets())
        .contextMenu {
            Button(action: copy) {
                Label("Copy", systemImage: "doc.on.doc")
            }
            ShareLink(item: line)
        }
    }
}

/// One current certificate: its principals and authority, expiry and what it allows, and its key ID.
struct SSHCertificateRow: View {
    var certificate: ItemSSHCertificate
    var copy: () -> Void

    var body: some View {
        HStack(spacing: 0) {
            CopyFieldButton(label: "certificate", value: certificate.summary, identifier: "ssh-certificate-\(certificate.serial)", copy: copy) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(certificate.summary)
                    Text(certificate.describeDetail())
                        .font(.footnote)
                        .foregroundStyle(.themeSecondary)
                    if !certificate.keyID.isEmpty {
                        Text(certificate.keyID)
                            .font(.caption.monospaced())
                            .foregroundStyle(.themeSecondary)
                            .lineLimit(1)
                    }
                }
            }
            CopyIconButton(copy: copy)
        }
        .fixedSize(horizontal: false, vertical: true)
        .listRowInsets(EdgeInsets())
        .contextMenu {
            Button(action: copy) {
                Label("Copy", systemImage: "doc.on.doc")
            }
            ShareLink(item: certificate.text)
        }
    }
}

/// The certificate authority's policy: what the certificates it issues may say. It opens with a new authority's
/// defaults (8 hours, at most 24, terminal, port forwarding and ~/.ssh/rc).
struct SSHCertificatePolicyEditorView: View {
    var vaultID: String
    var key: ItemDetail
    var vaultName: String
    var finish: (ItemDetail) -> Void

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var draft: SSHCertificatePolicyDraft
    @State private var isSaving = false

    init(vaultID: String, key: ItemDetail, vaultName: String, finish: @escaping (ItemDetail) -> Void) {
        self.vaultID = vaultID
        self.key = key
        self.vaultName = vaultName
        self.finish = finish
        _draft = State(initialValue: SSHCertificatePolicyDraft(policy: key.certificateAuthority?.policy))
    }

    private var isNew: Bool { key.certificateAuthority == nil }

    var body: some View {
        Form {
            if let errorMessage = model.errorMessage {
                Section { ErrorBanner(message: errorMessage) }
            }
            Section {
                Text("\(SSHCertificateLogic.authorityExplanation) Everyone who may edit “\(vaultName)” can issue certificates with it, and anyone who can read the vault could.")
                    .font(.subheadline)
                    .foregroundStyle(.themeSecondary)
            }
            Section {
                TextField("Principals", text: $draft.defaultPrincipals, prompt: Text("alper, deploy"))
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .accessibilityIdentifier("ssh-authority-principals")
            } header: {
                Text("Principals")
            } footer: {
                Text("User names on your servers that certificates name unless the request picks others.")
                    .foregroundStyle(.themeSecondary)
            }
            Section {
                TextField("Also allowed", text: $draft.allowedPrincipals, prompt: Text("root"))
                    .font(.body.monospaced())
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .accessibilityIdentifier("ssh-authority-allowed")
            } header: {
                Text("Also allowed")
            } footer: {
                Text("Principals a certificate may ask for besides those.")
                    .foregroundStyle(.themeSecondary)
            }
            Section {
                Picker("Valid for", selection: $draft.defaultValiditySeconds) {
                    ForEach(draft.allDefaultChoice, id: \.self) { seconds in
                        Text(SSHCertificateLogic.formatValidity(seconds: seconds)).tag(seconds)
                    }
                }
                .accessibilityIdentifier("ssh-authority-validity")
                Picker("At most", selection: $draft.maximumValiditySeconds) {
                    ForEach(draft.allMaximumChoice, id: \.self) { seconds in
                        Text(SSHCertificateLogic.formatValidity(seconds: seconds)).tag(seconds)
                    }
                }
                .accessibilityIdentifier("ssh-authority-maximum")
            }
            Section("Certificates allow") {
                ForEach(SSHCertificateLogic.allExtension) { sshExtension in
                    Toggle(sshExtension.label, isOn: Binding(
                        get: { draft.extensionIDs.contains(sshExtension.id) },
                        set: { isOn in
                            if isOn { draft.extensionIDs.insert(sshExtension.id) } else { draft.extensionIDs.remove(sshExtension.id) }
                        }
                    ))
                    .accessibilityIdentifier("ssh-authority-extension-\(sshExtension.id)")
                }
            }
            Section {
                LabeledContent("Only this command") {
                    TextField("Only this command", text: $draft.forceCommand, prompt: Text("Any command"))
                        .font(.body.monospaced())
                        .multilineTextAlignment(.trailing)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("ssh-authority-force-command")
                }
                LabeledContent("Only from") {
                    TextField("Only from", text: $draft.sourceAddresses, prompt: Text("Any address, or 10.0.0.0/8"))
                        .multilineTextAlignment(.trailing)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.numbersAndPunctuation)
                        .accessibilityIdentifier("ssh-authority-source-addresses")
                }
            } footer: {
                if let message = draft.validationMessage, draft.hasPrincipal {
                    Text(message)
                        .foregroundStyle(.themeWarning)
                        .accessibilityIdentifier("ssh-authority-validation")
                }
            }
        }
        .applyThemedListStyle()
        .navigationTitle(isNew ? "Use as certificate authority" : "Certificate policy")
        .navigationBarTitleDisplayMode(.inline)
        .onAppear { model.clearError() }
        .onChange(of: draft.maximumValiditySeconds) { _, maximum in
            if draft.defaultValiditySeconds > maximum { draft.defaultValiditySeconds = maximum }
        }
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("Cancel") { dismiss() }
                    .disabled(isSaving)
            }
            ToolbarItem(placement: .confirmationAction) {
                Button(isNew ? "Use" : "Save") {
                    Task {
                        isSaving = true
                        if let saved = await model.setSSHCertificateAuthority(vaultID: vaultID, key: key, policy: draft.buildPolicy()) {
                            finish(saved)
                        }
                        isSaving = false
                    }
                }
                .disabled(isSaving || draft.validationMessage != nil)
                .accessibilityIdentifier("ssh-authority-save")
            }
        }
        .interactiveDismissDisabled(isSaving)
    }
}

/// Issues a user certificate for an SSH key with a certificate authority the user may issue with, then shows it with Copy
/// and Share. Like editing an item, issuing is the user's own action in the unlocked app and asks nothing more (docs/docs/security/ssh-agent.md#ssh-certificates).
struct SSHCertificateIssueView: View {
    var vaultID: String
    var key: ItemDetail
    var finish: (ItemDetail?) -> Void
    /// previewAuthorities and previewIssued, set only by the debug screenshot preview, replace loading and issuing.
    var previewAuthorities: [SSHCertificateAuthoritySummary]? = nil
    /// isPreviewScrolledToSummary, set only by the debug screenshot preview, opens the form at its summary.
    var isPreviewScrolledToSummary = false

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var allAuthority: [SSHCertificateAuthoritySummary]?
    @State private var draft: SSHCertificateIssueDraft?
    @State private var issued: IssuedSSHCertificate?
    @State private var isIssuing = false

    init(vaultID: String, key: ItemDetail, previewAuthorities: [SSHCertificateAuthoritySummary]? = nil, previewIssued: IssuedSSHCertificate? = nil,
         isPreviewScrolledToSummary: Bool = false, finish: @escaping (ItemDetail?) -> Void) {
        self.vaultID = vaultID
        self.key = key
        self.previewAuthorities = previewAuthorities
        self.isPreviewScrolledToSummary = isPreviewScrolledToSummary
        self.finish = finish
        _issued = State(initialValue: previewIssued)
    }

    private var allIssuingAuthority: [SSHCertificateAuthoritySummary] { (allAuthority ?? []).filter(\.canIssue) }

    var body: some View {
        Group {
            if let issued {
                IssuedSSHCertificateView(issued: issued) {
                    finish(issued.isSaved ? issued.key : nil)
                }
            } else {
                buildForm()
            }
        }
        .task { await load() }
        .interactiveDismissDisabled(isIssuing)
    }

    private func buildForm() -> some View {
        ScrollViewReader { proxy in
            buildFormContent()
                .onChange(of: draft?.authority.id) { _, _ in
                    guard isPreviewScrolledToSummary else { return }
                    Task { @MainActor in proxy.scrollTo("ssh-issue-summary", anchor: .bottom) }
                }
        }
    }

    private func buildFormContent() -> some View {
        Form {
            if let errorMessage = model.errorMessage {
                Section { ErrorBanner(message: errorMessage) }
            }
            if allAuthority == nil {
                Label {
                    Text("Looking for certificate authorities…")
                } icon: {
                    ProgressView()
                }
                .foregroundStyle(.themeSecondary)
            } else if allIssuingAuthority.isEmpty {
                Section {
                    Text(allAuthority?.isEmpty == false
                         ? "Only members who may edit a certificate authority's vault can issue certificates with it."
                         : "No certificate authority yet. Open the SSH key servers should trust and choose Use as certificate authority.")
                        .foregroundStyle(.themeSecondary)
                        .accessibilityIdentifier("ssh-no-authority")
                }
            } else {
                Section {
                    Picker("Certificate authority", selection: Binding(
                        get: { draft?.authority.id ?? "" },
                        set: { chosenID in
                            if let chosen = allIssuingAuthority.first(where: { $0.id == chosenID }) { draft = SSHCertificateIssueDraft(authority: chosen) }
                        }
                    )) {
                        ForEach(allIssuingAuthority) { authority in
                            Text("\(authority.title) · \(authority.vaultName)").tag(authority.id)
                        }
                    }
                    .accessibilityIdentifier("ssh-issue-authority")
                } footer: {
                    Text(SSHCertificateLogic.issueWarning)
                        .foregroundStyle(.themeSecondary)
                }
                if let draft {
                    buildChoices(draft)
                }
            }
        }
        .applyThemedListStyle()
        .navigationTitle("Issue certificate")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) {
                Button("Cancel") { dismiss() }
                    .disabled(isIssuing)
            }
        }
    }

    @ViewBuilder
    private func buildChoices(_ shown: SSHCertificateIssueDraft) -> some View {
        Section("Sign in as") {
            ForEach(shown.allAllowedPrincipal, id: \.self) { principal in
                Toggle(isOn: Binding(
                    get: { draft?.principals.contains(principal) ?? false },
                    set: { _ in draft?.togglePrincipal(principal) }
                )) {
                    Text(principal)
                        .font(.body.monospaced())
                }
                .accessibilityIdentifier("ssh-issue-principal-\(principal)")
            }
        }
        Section {
            Picker("Valid for", selection: Binding(get: { draft?.validitySeconds ?? 0 }, set: { draft?.validitySeconds = $0 })) {
                ForEach(shown.allValidity, id: \.self) { seconds in
                    Text(SSHCertificateLogic.formatValidity(seconds: seconds)).tag(seconds)
                }
            }
            .accessibilityIdentifier("ssh-issue-validity")
        }
        if !shown.allPolicyExtension.isEmpty {
            Section("Allow") {
                ForEach(shown.allPolicyExtension) { sshExtension in
                    Toggle(sshExtension.label, isOn: Binding(
                        get: { draft?.extensionIDs.contains(sshExtension.id) ?? false },
                        set: { isOn in
                            if isOn { draft?.extensionIDs.insert(sshExtension.id) } else { draft?.extensionIDs.remove(sshExtension.id) }
                        }
                    ))
                    .accessibilityIdentifier("ssh-issue-extension-\(sshExtension.id)")
                }
            }
        }
        Section {
            LabeledContent("Only this command") {
                TextField("Only this command", text: Binding(get: { draft?.forceCommand ?? "" }, set: { draft?.forceCommand = $0 }), prompt: Text("Any command"))
                    .font(.body.monospaced())
                    .multilineTextAlignment(.trailing)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .disabled(shown.isCommandFixed)
                    .accessibilityIdentifier("ssh-issue-force-command")
            }
            LabeledContent("Only from") {
                TextField("Only from", text: Binding(get: { draft?.sourceAddresses ?? "" }, set: { draft?.sourceAddresses = $0 }), prompt: Text("Any address, or 10.0.0.0/8"))
                    .multilineTextAlignment(.trailing)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.numbersAndPunctuation)
                    .disabled(shown.areAddressesFixed)
                    .accessibilityIdentifier("ssh-issue-source-addresses")
            }
        } footer: {
            if shown.isCommandFixed || shown.areAddressesFixed {
                Text("The certificate authority's policy sets these for every certificate.")
                    .foregroundStyle(.themeSecondary)
            }
        }
        Section {
            let summary = shown.describe(keyTitle: key.title)
            if !summary.isEmpty {
                Text(summary)
                    .accessibilityIdentifier("ssh-issue-summary")
            }
            if let message = shown.validationMessage {
                Text(message)
                    .foregroundStyle(.themeWarning)
                    .accessibilityIdentifier("ssh-issue-validation")
            }
            Button {
                Task { await issue(shown) }
            } label: {
                Text("Issue certificate")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .disabled(isIssuing || shown.validationMessage != nil)
            .listRowBackground(Color.clear)
            .listRowInsets(EdgeInsets())
            .accessibilityIdentifier("ssh-issue-confirm")
        }
        .id("ssh-issue-summary")
    }

    private func load() async {
        guard allAuthority == nil, issued == nil else { return }
        model.clearError()
        var loaded = previewAuthorities ?? []
        if previewAuthorities == nil {
            loaded = await model.loadAllSSHCertificateAuthority() ?? []
        }
        allAuthority = loaded
        if draft == nil, let first = loaded.first(where: \.canIssue) {
            draft = SSHCertificateIssueDraft(authority: first)
        }
    }

    private func issue(_ shown: SSHCertificateIssueDraft) async {
        isIssuing = true
        defer { isIssuing = false }
        if let result = await model.issueSSHCertificate(shown.buildIssue(keyVaultID: vaultID, keyItemID: key.id)) {
            issued = result
        }
    }
}

/// A certificate just issued: what it says, whether Hisar saved it on the key, and its text with Copy and Share.
struct IssuedSSHCertificateView: View {
    var issued: IssuedSSHCertificate
    var finish: () -> Void

    @EnvironmentObject private var model: AppModel

    var body: some View {
        List {
            Section {
                Text("\(SSHCertificateLogic.formatExpiry(validBefore: issued.certificate.validBeforeDate)) · as \(issued.certificate.principals.joined(separator: ", ")) · \(SSHCertificateLogic.describeExtensions(issued.certificate.extensions))")
                    .accessibilityIdentifier("ssh-issued-summary")
                Text(issued.isSaved
                     ? "Hisar saved it on this key: Hisar's SSH agent on your computers now offers it with the key, and ssh uses it on its own."
                     : "It is not saved, since you may not edit this key's vault. Copy it beside the public key.")
                    .font(.footnote)
                    .foregroundStyle(.themeSecondary)
            }
            Section("Certificate") {
                Text(issued.certificate.text)
                    .font(.footnote.monospaced())
                    .textSelection(.enabled)
                    .lineLimit(8)
                    .accessibilityIdentifier("ssh-issued-certificate")
                Button {
                    model.copyText(issued.certificate.text, label: "Certificate")
                } label: {
                    Label("Copy certificate", systemImage: "doc.on.doc")
                }
                .accessibilityIdentifier("ssh-copy-issued")
                ShareLink(item: issued.certificate.text) {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
                .accessibilityIdentifier("ssh-share-issued")
            }
        }
        .applyThemedListStyle()
        .navigationTitle("Certificate issued")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button("Done", action: finish)
                    .accessibilityIdentifier("ssh-issue-done")
            }
        }
    }
}
