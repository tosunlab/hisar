import PhotosUI
import QuickLook
import SwiftUI
import UniformTypeIdentifiers

/// The item's files: each opens in Quick Look, whose share button saves or sends it; writers attach files from Files or
/// Photos and remove them. Files are downloaded into a temporary file of the app's own, deleted once Quick Look closes.
struct AttachmentSection: View {
    var vaultID: String
    var item: ItemDetail
    var isWritable: Bool
    var onChange: (ItemDetail) -> Void
    var onFailure: (String) -> Void

    @EnvironmentObject private var model: AppModel
    @State private var isFileImporterShown = false
    @State private var photo: PhotosPickerItem?
    @State private var attachmentToRemove: ItemAttachment?
    @State private var previewURL: URL?
    @State private var isTransferring = false

    private var vault: VaultSummary? { model.findVault(vaultID: vaultID) }

    private var progress: AttachmentProgress? {
        guard let progress = model.attachmentProgress, progress.itemID == item.id else { return nil }
        return progress
    }

    private var isFull: Bool { item.allAttachment.count >= ItemAttachment.maximumCount }

    var body: some View {
        if isWritable || !item.allAttachment.isEmpty {
            Section {
                ForEach(item.allAttachment) { attachment in
                    buildRow(attachment)
                }
                if let progress {
                    ProgressView(value: progress.fraction) {
                        Text(progress.isUpload ? "Encrypting and uploading \(progress.name)…" : "Downloading \(progress.name)…")
                            .font(.footnote)
                    }
                    .accessibilityIdentifier("attachment-progress")
                } else if isTransferring {
                    ProgressView()
                        .frame(maxWidth: .infinity)
                        .accessibilityIdentifier("attachment-progress")
                }
                if isWritable {
                    Menu {
                        Button {
                            isFileImporterShown = true
                        } label: {
                            Label("Choose file…", systemImage: "folder")
                        }
                        .accessibilityIdentifier("choose-attachment-file")
                        PhotosPicker(selection: $photo, matching: .any(of: [.images, .videos])) {
                            Label("Choose photo…", systemImage: "photo")
                        }
                        .accessibilityIdentifier("choose-attachment-photo")
                    } label: {
                        Label("Attach a file…", systemImage: "paperclip")
                    }
                    .disabled(isTransferring || isFull)
                    .accessibilityIdentifier("add-attachment")
                }
            } header: {
                Text("Attachments")
                    .foregroundStyle(.themeSecondary)
            } footer: {
                if isWritable {
                    Text(isFull ? "This item has as many attachments as it can have. Remove one to attach another." : "Files of up to 100 MB, encrypted like the rest of the item.")
                        .foregroundStyle(.themeSecondary)
                }
            }
            .accessibilityIdentifier("attachment-section")
            .fileImporter(isPresented: $isFileImporterShown, allowedContentTypes: [.item]) { result in
                guard case .success(let pickedURL) = result else { return }
                Task { await attach { await model.addAttachment(vaultID: vaultID, itemID: item.id, pickedURL: pickedURL, onFailure: onFailure) } }
            }
            .onChange(of: photo) { _, newPhoto in
                guard let newPhoto else { return }
                photo = nil
                Task { await attachPhoto(newPhoto) }
            }
            .confirmationDialog(
                "Remove \(attachmentToRemove?.name ?? "this attachment")?",
                isPresented: Binding(get: { attachmentToRemove != nil }, set: { if !$0 { attachmentToRemove = nil } }),
                titleVisibility: .visible,
                presenting: attachmentToRemove
            ) { attachment in
                Button("Remove attachment", role: .destructive) {
                    Task { await remove(attachment) }
                }
                .accessibilityIdentifier("confirm-remove-attachment")
            } message: { attachment in
                Text(attachment.removalMessage(vault: vault))
            }
            .quickLookPreview($previewURL)
            .onChange(of: previewURL) { oldURL, newURL in
                if let oldURL, newURL == nil {
                    model.discardAttachmentFile(oldURL)
                }
            }
        }
    }

    private func buildRow(_ attachment: ItemAttachment) -> some View {
        HStack(spacing: 12) {
            Button {
                Task { await open(attachment) }
            } label: {
                Label {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(attachment.name)
                            .lineLimit(2)
                        Text(describe(attachment))
                            .font(.footnote)
                            .foregroundStyle(.themeSecondary)
                    }
                } icon: {
                    Image(systemName: "doc")
                }
            }
            .foregroundStyle(.primary)
            .disabled(isTransferring)
            .accessibilityHint("Opens the file, to view or share it")
            .accessibilityIdentifier("attachment-\(attachment.name)")
            Spacer(minLength: 0)
            if isWritable {
                Button {
                    attachmentToRemove = attachment
                } label: {
                    Image(systemName: "trash")
                        .iconButtonHitArea()
                }
                .buttonStyle(.borderless)
                .foregroundStyle(.red)
                .disabled(isTransferring)
                .accessibilityLabel("Remove \(attachment.name)")
                .accessibilityIdentifier("remove-attachment-\(attachment.name)")
            }
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
            if isWritable {
                Button("Remove", role: .destructive) { attachmentToRemove = attachment }
            }
        }
    }

    private func describe(_ attachment: ItemAttachment) -> String {
        guard let createdDate = attachment.createdDate else { return attachment.formattedSize }
        return "\(attachment.formattedSize) · Added \(createdDate.formatted(date: .abbreviated, time: .omitted))"
    }

    private func attach(_ operation: () async -> ItemDetail?) async {
        isTransferring = true
        defer { isTransferring = false }
        if let updatedItem = await operation() {
            onChange(updatedItem)
        }
    }

    private func attachPhoto(_ selection: PhotosPickerItem) async {
        isTransferring = true
        defer { isTransferring = false }
        guard let data = try? await selection.loadTransferable(type: Data.self) else {
            onFailure("Hisar could not read the photo.")
            return
        }
        let fileExtension = selection.supportedContentTypes.first?.preferredFilenameExtension ?? "jpg"
        let name = "\(Self.photoName(date: Date())).\(fileExtension)"
        if let updatedItem = await model.addAttachment(vaultID: vaultID, itemID: item.id, data: data, name: name, onFailure: onFailure) {
            onChange(updatedItem)
        }
    }

    /// A photo's name, such as "Photo 2026-12-01 09.41.05": Photos gives the picker none.
    static func photoName(date: Date) -> String {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd HH.mm.ss"
        return "Photo \(formatter.string(from: date))"
    }

    private func open(_ attachment: ItemAttachment) async {
        isTransferring = true
        defer { isTransferring = false }
        previewURL = await model.prepareAttachmentFile(vaultID: vaultID, itemID: item.id, attachmentID: attachment.id, onFailure: onFailure)
    }

    private func remove(_ attachment: ItemAttachment) async {
        attachmentToRemove = nil
        if let updatedItem = await model.removeAttachment(vaultID: vaultID, itemID: item.id, attachmentID: attachment.id, onFailure: onFailure) {
            onChange(updatedItem)
        }
    }
}
