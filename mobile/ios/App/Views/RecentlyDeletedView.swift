import SwiftUI

/// A vault's items deleted in the last 30 days, with how long each can still be restored. Owners and editors restore
/// them; readers see the list only.
struct RecentlyDeletedView: View {
    var vaultID: String

    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @State private var allTrashedItem: [TrashedItem]?
    @State private var loadFailure: String?
    @State private var refusal: Refusal?
    @State private var restoringItemID: String?

    private var vault: VaultSummary? { model.findVault(vaultID: vaultID) }
    private var canRestore: Bool { model.canRestoreItem(vaultID: vaultID) }

    var body: some View {
        NavigationStack {
            List {
                if let loadFailure {
                    Section {
                        ErrorBanner(message: loadFailure)
                        Button("Retry") { Task { await load() } }
                            .accessibilityIdentifier("recently-deleted-retry")
                    }
                }
                Section {
                    ForEach(allTrashedItem ?? []) { trashedItem in
                        row(trashedItem)
                    }
                } footer: {
                    Text(canRestore
                         ? "Items deleted in the last 30 days. Restore one to bring it back for everyone with access to the vault."
                         : "Items deleted in the last 30 days. Readers can't restore items. Ask an owner or editor of the vault.")
                }
            }
            .applyThemedListStyle()
            .overlay {
                if allTrashedItem == nil && loadFailure == nil {
                    ProgressView("Loading…")
                } else if allTrashedItem?.isEmpty == true {
                    ContentUnavailableView("No recently deleted items", systemImage: "trash", description: Text("Items deleted from \(vault?.name ?? "this vault") in the last 30 days appear here."))
                        .accessibilityIdentifier("recently-deleted-empty")
                }
            }
            .refreshable { await load() }
            .navigationTitle("Recently deleted")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                        .accessibilityIdentifier("recently-deleted-done")
                }
            }
            .refusalAlert($refusal)
            .task { await load() }
            .onChange(of: model.status.isUnlocked) { _, isUnlocked in
                if !isUnlocked { dismiss() }
            }
        }
    }

    private func row(_ trashedItem: TrashedItem) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                ItemRow(item: trashedItem.item, showsFavorite: false)
                Text(describeDeletion(trashedItem))
                    .font(.footnote)
                    .foregroundStyle(.themeSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
            if canRestore {
                Button("Restore") { Task { await restore(trashedItem) } }
                    .buttonStyle(.borderless)
                    .disabled(restoringItemID != nil)
                    .accessibilityLabel("Restore \(trashedItem.item.title)")
                    .accessibilityIdentifier("restore-item-\(trashedItem.id)")
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("recently-deleted-row-\(trashedItem.id)")
    }

    /// "Deleted 3 Dec 2026 at 09:00 · 27 days left to restore".
    private func describeDeletion(_ trashedItem: TrashedItem) -> String {
        let restorableFor = trashedItem.restorableFor()
        guard let deletedDate = trashedItem.deletedDate else { return restorableFor }
        return "Deleted \(deletedDate.formatted(date: .abbreviated, time: .shortened)) · \(restorableFor)"
    }

    private func load() async {
        loadFailure = nil
        let loaded = await model.listAllTrashedItem(vaultID: vaultID) { message in
            loadFailure = message
            model.clearError()
        }
        if let loaded { allTrashedItem = loaded }
    }

    private func restore(_ trashedItem: TrashedItem) async {
        restoringItemID = trashedItem.id
        defer { restoringItemID = nil }
        let restored = await model.restoreItem(vaultID: vaultID, itemID: trashedItem.id) { message in
            refusal = Refusal(title: "Restore “\(trashedItem.item.title)”", message: message)
            model.clearError()
        }
        if restored != nil {
            allTrashedItem?.removeAll { $0.id == trashedItem.id }
        }
    }
}
