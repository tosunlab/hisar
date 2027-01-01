import SwiftUI

/// The versions of an item the server keeps, newest first: when each was saved, by whom and what changed. A version
/// opens to its values; owners and editors restore one from there.
struct ItemHistoryView: View {
    var vaultID: String
    var itemID: String
    var title: String
    /// The item as the restore left it, for the item view.
    var onRestore: (ItemDetail) -> Void

    @EnvironmentObject private var model: AppModel
    @State private var history: ItemVersionList?
    @State private var loadErrorMessage: String?

    var body: some View {
        Group {
            if let history {
                buildList(history: history)
            } else if let loadErrorMessage {
                ContentUnavailableView {
                    Label("Could not load the history", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(loadErrorMessage)
                        .accessibilityIdentifier("item-history-error")
                }
            } else {
                ProgressView()
            }
        }
        .navigationTitle("History")
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadHistory() }
    }

    private func loadHistory() async {
        if let loaded = await model.loadItemVersions(vaultID: vaultID, itemID: itemID, onFailure: { loadErrorMessage = $0 }) {
            history = loaded
            loadErrorMessage = nil
        }
    }

    private func buildList(history: ItemVersionList) -> some View {
        List {
            Section {
                ForEach(Array(history.allVersion.enumerated()), id: \.element.id) { index, version in
                    let isOldest = index == history.allVersion.count - 1
                    if version.canOpen {
                        NavigationLink {
                            ItemVersionView(
                                vaultID: vaultID, itemID: itemID, title: title, version: version, number: index + 1,
                                canRestore: history.canRestore,
                                onRestore: { restored in
                                    onRestore(restored)
                                    Task { await loadHistory() }
                                }
                            )
                            .environmentObject(model)
                        } label: {
                            buildRow(version: version, isOldest: isOldest)
                        }
                        .accessibilityIdentifier("item-version-\(index + 1)")
                    } else {
                        buildRow(version: version, isOldest: isOldest)
                            .accessibilityIdentifier("item-version-\(index + 1)")
                    }
                }
            } header: {
                Text("History of “\(title)”")
                    .foregroundStyle(.themeSecondary)
            } footer: {
                Text(history.allVersion.isEmpty
                     ? "The server keeps no versions of this item."
                     : "Earlier versions of this item, newest first, for as long as the Hisar server keeps item history.")
                    .foregroundStyle(.themeSecondary)
            }
        }
        .applyThemedListStyle()
        .refreshable { await loadHistory() }
        .accessibilityIdentifier("item-history-list")
    }

    private func buildRow(version: ItemVersion, isOldest: Bool) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 8) {
                Text(version.describeSaved())
                if version.isCurrent {
                    Text("Current")
                        .font(.caption.weight(.medium))
                        .padding(.horizontal, 8)
                        .padding(.vertical, 2)
                        .background(.fill.tertiary, in: Capsule())
                        .accessibilityIdentifier("item-version-current")
                }
            }
            Text(version.describeChanges(isOldest: isOldest))
                .font(.footnote)
                .foregroundStyle(.themeSecondary)
        }
        .foregroundStyle(version.canOpen ? .primary : .secondary)
        .accessibilityElement(children: .combine)
    }
}

/// One version's values, hidden and copied as the item view hides and copies them, and Restore this version… for owners
/// and editors of the vault.
struct ItemVersionView: View {
    var vaultID: String
    var itemID: String
    var title: String
    var version: ItemVersion
    var number: Int
    var canRestore: Bool
    var onRestore: (ItemDetail) -> Void

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var item: ItemDetail?
    @State private var loadErrorMessage: String?
    @State private var allRevealedIndex = Set<Int>()
    @State private var isRestoreConfirmationShown = false
    @State private var actionErrorMessage: String?

    var body: some View {
        Group {
            if let item {
                buildContent(item: item)
            } else if let loadErrorMessage {
                ContentUnavailableView {
                    Label("Could not open the version", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(loadErrorMessage)
                        .accessibilityIdentifier("item-version-error")
                }
            } else {
                ProgressView()
            }
        }
        .navigationTitle("Version \(number)")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog("Restore this version?", isPresented: $isRestoreConfirmationShown, titleVisibility: .visible) {
            Button("Restore") {
                Task { await restore() }
            }
            .accessibilityIdentifier("confirm-restore-version")
        } message: {
            Text(ItemVersionList.restoreConfirmationMessage(title: title))
        }
        .alert("Could not complete the action", isPresented: Binding(
            get: { actionErrorMessage != nil },
            set: { if !$0 { actionErrorMessage = nil } }
        )) {
            Button("OK") { actionErrorMessage = nil }
        } message: {
            Text(actionErrorMessage ?? "")
        }
        .task {
            item = await model.loadItemVersion(vaultID: vaultID, itemID: itemID, revision: version.revision, onFailure: { loadErrorMessage = $0 })
        }
        .onDisappear {
            item = nil
            allRevealedIndex = []
        }
    }

    private func buildContent(item: ItemDetail) -> some View {
        List {
            Section {
                ForEach(Array(ItemVersionRow.build(item: item).enumerated()), id: \.offset) { index, row in
                    SecretFieldRow(
                        label: row.name, isCustomField: true, value: row.value, isConcealed: row.isConcealed,
                        isRevealed: allRevealedIndex.contains(index),
                        toggleReveal: row.isConcealed ? {
                            if !allRevealedIndex.insert(index).inserted { allRevealedIndex.remove(index) }
                        } : nil,
                        copy: { model.copyText(row.value, label: row.name) }
                    )
                }
            } header: {
                Text("Saved \(version.describeSaved())")
                    .foregroundStyle(.themeSecondary)
                    .accessibilityIdentifier("item-version-heading")
            } footer: {
                if !item.allPasskey.isEmpty || !item.allAttachment.isEmpty {
                    Text("Restoring a version keeps the item's current passkeys and attachments.")
                        .foregroundStyle(.themeSecondary)
                }
            }
            if !version.isCurrent {
                Section {
                    Button {
                        isRestoreConfirmationShown = true
                    } label: {
                        Label("Restore this version…", systemImage: "clock.arrow.circlepath")
                    }
                    .disabled(!canRestore || model.isBusy)
                    .accessibilityIdentifier("restore-version")
                } footer: {
                    if !canRestore {
                        Text(ItemVersionList.readerRestoreMessage)
                            .foregroundStyle(.themeSecondary)
                            .accessibilityIdentifier("restore-version-reader")
                    }
                }
            }
        }
        .applyThemedListStyle()
        .accessibilityIdentifier("item-version")
    }

    private func restore() async {
        guard let restored = await model.restoreItemVersion(vaultID: vaultID, itemID: itemID, revision: version.revision, onFailure: { actionErrorMessage = $0 }) else { return }
        onRestore(restored)
        dismiss()
    }
}
