import AuthenticationServices
import Foundation
import SwiftUI
import UIKit

struct ItemEditorAccount: Equatable {
    let server: String
    let email: String

    init(_ status: VaultStatus) {
        server = status.server
        email = status.email
    }
}

struct ItemEditorSession {
    var account: ItemEditorAccount
    var sourceVaultID: String
    var originalItem: ItemDetail?
    var item: ItemDetail
    var allURLText: [String]
    var chosenVaultID: String
    var newTagText = ""
    var loadedItem: ItemDetail
    var isOldAddressShown = false
    var numberBrand = ""
}

@MainActor
final class AppModel: ObservableObject {
    enum Screen: Equatable {
        case starting
        case failed(String)
        case signedOut
        case locked
        case unlocked
        case updateRequired(UpdateRequirement)
    }

    enum Tab: Hashable {
        case vaults
        case approvals
        case settings
        case search
    }

    @Published private(set) var screen: Screen = .starting
    @Published private(set) var status: VaultStatus = .signedOut
    @Published private(set) var isBusy = false
    @Published private(set) var isRefreshing = false
    @Published var errorMessage: String?
    private(set) var lastErrorCode: String?
    @Published var noticeMessage: String?
    /// The attachment upload or download in progress, for the item view's progress bar.
    @Published private(set) var attachmentProgress: AttachmentProgress?
    @Published private(set) var allVault: [VaultSummary] = []
    @Published private(set) var allItemByVaultID: [String: [ItemDetail]] = [:]
    enum OnboardingStep: Equatable { case kit, biometric }
    @Published private(set) var onboardingStep: OnboardingStep?
    @Published private(set) var interruptedKitOperationID: String?
    @Published var pendingSignInLink: SignInLink?
    @Published var pendingInviteLink: InviteLink?
    @Published var inviteLinkMessage: String?
    @Published private(set) var isCheckingMinimumVersion = false
    @Published private(set) var lockCount = 0
    @Published private(set) var allPendingApproval: [PhoneApproval] = []
    enum ApprovalListState { case unchecked, loading, loaded, failed }
    @Published private(set) var approvalListState = ApprovalListState.unchecked
    @Published private(set) var presentedApproval: PhoneApproval?
    @Published private(set) var isAnsweringApproval = false
    @Published private(set) var isApprovalPasswordRequired = false
    @Published private(set) var approvalRememberChoices: [String: Bool] = [:]
    @Published var approvalErrorMessage: String?
    @Published var deviceOperationErrorMessage: String?
    @Published var macApprovalErrorMessage: String?
    @Published var selectedTab: Tab = .vaults
    /// requestedSettingsDestination is a Settings screen something outside the tab asks it to show, Devices for a tapped
    /// security alert; the Settings tab shows it and clears it.
    @Published var requestedSettingsDestination: SettingsDestination?
    /// settingsAfterUnlock is the Settings screen an invitation link opened while Hisar was locked; the next unlock
    /// shows it, and a sign-out drops it.
    private var settingsAfterUnlock: SettingsDestination?
    /// lastApprovalPushVerifier is what the shared keychain last got, so a status change writes only a new one.
    private var lastApprovalPushVerifier: ApprovalPushVerifier?
    @Published private(set) var copyCount = 0
    @Published private(set) var isMacApprovalAllowed = true
    @Published private(set) var isExactHostMatch = false
    @Published private(set) var isWebsiteIconsEnabled = true
    @Published private(set) var isAutoFillEnabled = false
    /// Website icons by domain for this unlock; nil while one loads or when the website has none.
    @Published private(set) var websiteIconByDomain: [String: Data] = [:]
    /// The domains asked during this unlock, finished or not, so a website without an icon is asked once.
    private var websiteIconTaskByDomain: [String: Task<Void, Never>] = [:]
    @Published private(set) var theme = VaultTheme.standard
    @Published private(set) var allReceivedInvitation: [ReceivedShareInvitation] = []
    @Published private(set) var allWaitingInvitation: [WaitingShareInvitation] = []
    @Published private(set) var allReviewInvitation: [SentShareInvitation] = []
    @Published private(set) var allShareAwaitingUnlock: [ShareAwaitingUnlock] = []
    /// allSecurityKey lists the security keys that unlock this iPhone, for Settings, Security.
    @Published private(set) var allSecurityKey: [SecurityKeySummary] = []
    @Published private(set) var remoteChangeCount = 0
    @Published private(set) var allRemovedVaultNotice: [RemovedVaultNotice] = []
    @Published private(set) var allOrganization: [OrganizationSummary] = []
    @Published private(set) var allOrganizationInvitation: [OrganizationInvitation] = []
    @Published private(set) var waitingVaultKeys = WaitingVaultKeys()
    /// A Credential Exchange import another app started (Settings → Export on the other app, Hisar chosen); the token
    /// waits here until the vaults are unlocked.
    @Published private(set) var pendingCredentialImportToken: UUID?
    @Published private(set) var isCredentialImportShown = false
    @Published private(set) var isReceivingCredentialImport = false
    @Published private(set) var credentialImportPreview: ImportPreview?
    @Published private(set) var credentialImportProgress: ImportProgress?
    @Published private(set) var isImportingCredentials = false
    @Published var credentialImportMessage: String?
    /// isFileImport is true while the open import sheet is a file the user picked (a Hisar export or another password
    /// manager's export), not another app's Credential Exchange data; it chooses the sheet's wording.
    @Published private(set) var isFileImport = false
    private var startedRefreshCount: UInt64 = 0
    private var shownRefresh: UInt64 = 0
    #if DEBUG
    private var hasFailedManualRefreshForUITest = false
    #endif
    private var startedApprovalListCount: UInt64 = 0
    private var shownApprovalList: UInt64 = 0
    @Published private(set) var allPendingRecovery: [PendingRecovery] = []
    @Published var isPendingRecoveryShown = false
    @Published private(set) var selectedPendingRecoveryID: String?
    @Published private(set) var pendingRecoveryExport: PendingRecoveryExport?
    private var lifecycleEpoch: UInt64 = 0
    private var pendingDeliveryGeneration: UInt64 = 0
    @Published private(set) var retainedEditor: ItemEditorSession?
    @Published var isRestoredEditorShown = false
    @Published private(set) var editorRecoveryMessage: String?
    private var editorNeedsRestoration = false

    func retainEditor(_ draft: ItemEditorSession) {
        guard status.isSignedIn, draft.account == ItemEditorAccount(status),
              status.isUnlocked || retainedEditor != nil else { return }
        retainedEditor = draft
    }

    func discardEditor() {
        retainedEditor = nil
        editorNeedsRestoration = false
        isRestoredEditorShown = false
        editorRecoveryMessage = nil
    }

    private func restoreEditorAfterUnlock() {
        guard editorNeedsRestoration, let draft = retainedEditor else { return }
        editorNeedsRestoration = false
        let source = allVault.first { $0.id == draft.sourceVaultID }
        let destination = allVault.first { $0.id == draft.chosenVaultID }
        let current = allItemByVaultID[draft.sourceVaultID]?.first { $0.id == draft.originalItem?.id }
        if !(source.map(Self.isWritableVault) ?? false) || !(destination.map(Self.isWritableVault) ?? false)
            || (draft.originalItem != nil && (current?.revision != draft.originalItem?.revision || current?.readIssue != nil)) {
            editorRecoveryMessage = "The original item or your access changed. Your unsaved changes are still here."
        } else {
            isRestoredEditorShown = true
        }
    }

    func recoverEditorCopy() {
        guard var draft = retainedEditor, let vault = Self.chooseCredentialImportVault(allVault.filter(Self.isWritableVault)) else { return }
        draft.sourceVaultID = vault.id
        draft.chosenVaultID = vault.id
        draft.originalItem = nil
        draft.item.id = ""
        draft.item.revision = ""
        draft.item.allPasskey = []
        retainedEditor = draft
        editorRecoveryMessage = nil
        isRestoredEditorShown = true
    }

    var receivedInvitationCount: Int { allReceivedInvitation.count }
    var peopleInvitationCount: Int { receivedInvitationCount + allReviewInvitation.count }
    var organizationInvitationCount: Int { allOrganizationInvitation.count }

    var autoLockInterval: TimeInterval { TimeInterval(status.autoLockSeconds) }

    private var backend: VaultBackend?
    private var allPasskey: [StoredPasskey] = []
    private let credentialIdentityStore: CredentialIdentityUpdating
    private let getCurrentDate: () -> Date
    private let checkAutoFillEnabled: @MainActor () async -> Bool
    private let receiveExportedCredentials: @MainActor (UUID) async throws -> Data
    private var enteredBackgroundAt: Date?
    private var noticeTask: Task<Void, Never>?
    private var allFinishedApprovalID: Set<String> = []
    /// A request the Mac announced while Hisar was in front, waiting for a listing that shows it to open its sheet.
    /// listedAfter is the last listing started before the announcement: a later listing without the request means it is gone.
    private struct AnnouncedApproval {
        var requestID: String
        var listedAfter: UInt64
    }
    private var allAnnouncedApproval: [AnnouncedApproval] = []
    private var isInForeground = true
    private var approvalExpiryTask: Task<Void, Never>?
    private var approvalPollTask: Task<Void, Never>?
    private var isRefreshRequestedAgain = false
    static let approvalPollInterval: TimeInterval = 15

    /// notifications holds Settings → Notifications and what a tapped notification opens.
    private(set) lazy var notifications = PushNotificationsModel(
        center: notificationCenter, registerForRemoteNotifications: registerForRemoteNotifications, getBackend: { [weak self] in self?.backend }
    )
    private let notificationCenter: NotificationScheduling
    private let registerForRemoteNotifications: @MainActor () -> Void
    /// liveActivities holds the Lock Screen's waiting approvals (Live Activities) and their setting.
    private(set) lazy var liveActivities = ApprovalActivityModel(
        center: approvalActivityCenter, getBackend: { [weak self] in self?.backend }, isPreviewShown: isLiveActivityPreviewShown
    )
    private let approvalActivityCenter: ApprovalActivityCenter
    private let isLiveActivityPreviewShown: @Sendable () async -> Bool
    /// pendingLiveActivityAction is what a Live Activity asked for while Hisar was locked: the request's sheet (Approve)
    /// or its denial (Deny), done once the next listing after unlocking shows the request.
    private(set) var pendingLiveActivityAction: LiveActivityAction?

    struct LiveActivityAction: Equatable {
        enum Kind: Equatable {
            case review
            case deny
        }

        var requestID: String
        var kind: Kind
    }

    init(
        credentialIdentityStore: CredentialIdentityUpdating, getCurrentDate: @escaping () -> Date = Date.init,
        receiveExportedCredentials: @escaping @MainActor (UUID) async throws -> Data = { try await AppModel.importExportedCredentials(token: $0) },
        notificationCenter: NotificationScheduling = SystemNotificationCenter(),
        registerForRemoteNotifications: @escaping @MainActor () -> Void = { UIApplication.shared.registerForRemoteNotifications() },
        checkAutoFillEnabled: @escaping @MainActor () async -> Bool = { await AutoFillSettings.checkIsEnabled() },
        approvalActivityCenter: ApprovalActivityCenter = NoApprovalActivityCenter(),
        isLiveActivityPreviewShown: @escaping @Sendable () async -> Bool = ApprovalActivityModel.isSystemPreviewShown
    ) {
        self.approvalActivityCenter = approvalActivityCenter
        self.isLiveActivityPreviewShown = isLiveActivityPreviewShown
        self.credentialIdentityStore = credentialIdentityStore
        self.getCurrentDate = getCurrentDate
        self.receiveExportedCredentials = receiveExportedCredentials
        self.notificationCenter = notificationCenter
        self.registerForRemoteNotifications = registerForRemoteNotifications
        self.checkAutoFillEnabled = checkAutoFillEnabled
    }

    func beginStartupRetry() -> Bool {
        guard case .failed = screen, backend == nil else { return false }
        screen = .starting
        return true
    }

    /// Returns the work start() begins, the first refresh and the version check, or nil when the backend failed. The app
    /// lets it run; a test awaits it, so its own changes come after the first lists.
    @discardableResult
    func start(createBackend: () throws -> VaultBackend) -> Task<Void, Never>? {
        guard backend == nil else { return nil }
        do {
            let backend = try createBackend()
            self.backend = backend
            backend.setAttachmentProgressHandler { [weak self] progress in
                Task { @MainActor in self?.attachmentProgress = progress }
            }
            Self.removeAllAttachmentFile()
            isMacApprovalAllowed = backend.isMacApprovalAllowed()
            isExactHostMatch = backend.isExactHostMatch()
            isWebsiteIconsEnabled = backend.isWebsiteIconsEnabled()
            theme = backend.getTheme()
            liveActivities.start()
            applyStatus(backend.getStatus())
            clearIdentitiesWhenSignedOut()
            let firstRefresh = status.isUnlocked ? Task { await refreshAll() } : nil
            let versionCheck = Task { await checkMinimumVersion() }
            let pendingRecovery = Task { await refreshPendingRecovery() }
            let notificationStart = Task { await notifications.startAtLaunch() }
            return Task {
                await firstRefresh?.value
                await versionCheck.value
                await pendingRecovery.value
                await notificationStart.value
            }
        } catch {
            screen = .failed(describeError(error))
            return nil
        }
    }

    // Offline the backend keeps what it knew, so a failed check never blocks the app.
    func checkMinimumVersion() async {
        guard let backend else { return }
        let epoch = lifecycleEpoch
        isCheckingMinimumVersion = true
        defer { isCheckingMinimumVersion = false }
        guard let newStatus = try? await runInBackground({ backend.checkMinimumVersion() }), epoch == lifecycleEpoch else { return }
        applyStatus(newStatus)
        if newStatus.isUnlocked && newStatus.updateRequired == nil && isInForeground {
            startApprovalPolling()
        }
    }

    func handleUpdateRequired() {
        refreshStatus()
    }

    func openInviteLink(_ link: InviteLink) {
        if !status.isSignedIn {
            pendingInviteLink = link
            return
        }
        guard let invitation = link.invitation else {
            inviteLinkMessage = "You're signed in as \(status.email). Sign out to create an account with this invite."
            return
        }
        // Both servers went through resolveServer, so they compare as written, the host's case aside.
        if link.email != status.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            || link.server.lowercased() != status.server.lowercased() {
            let serverLabel = link.server.hasPrefix("https://") ? String(link.server.dropFirst("https://".count)) : link.server
            inviteLinkMessage = "This invitation is for \(link.email) on \(serverLabel). You're signed in as \(status.email)."
            return
        }
        let destination: SettingsDestination = invitation == InviteLink.invitationOrganization ? .organizations : .people
        if status.isUnlocked {
            selectedTab = .settings
            requestedSettingsDestination = destination
            return
        }
        settingsAfterUnlock = destination
        inviteLinkMessage = "Unlock Hisar to see the invitation."
    }

    private func applyStatus(_ newStatus: VaultStatus) {
        let wasUnlocked = status.isUnlocked
        let wasSignedIn = status.isSignedIn
        if !newStatus.isSignedIn || status.email != newStatus.email || status.server != newStatus.server {
            interruptedKitOperationID = nil
            onboardingStep = nil
            discardEditor()
        }
        if status.state != newStatus.state || status.email != newStatus.email || status.server != newStatus.server {
            lifecycleEpoch += 1
            clearPendingRecoveryExport()
        }
        if wasUnlocked && newStatus.state == VaultStatus.stateLocked && onboardingStep == .kit {
            interruptedKitOperationID = status.emergencyKit?.operationId
        }
        status = newStatus
        if wasSignedIn && !newStatus.isSignedIn {
            settingsAfterUnlock = nil
            pendingLiveActivityAction = nil
            liveActivities.endAll()
            Task { await credentialIdentityStore.removeAllIdentity() }
        }
        switch newStatus.state {
        case VaultStatus.stateUnlocked: screen = .unlocked
        case VaultStatus.stateLocked: screen = .locked
        default: screen = .signedOut
        }
        if let requirement = newStatus.updateRequired {
            screen = .updateRequired(requirement)
            clearAllApproval()
        }
        if wasUnlocked && !newStatus.isUnlocked {
            Self.removeAllAttachmentFile()
            attachmentProgress = nil
            editorNeedsRestoration = retainedEditor != nil
            isRestoredEditorShown = false
            editorRecoveryMessage = nil
            allVault = []
            allItemByVaultID = [:]
            allPasskey = []
            lockCount += 1
            allReceivedInvitation = []
            allWaitingInvitation = []
            allReviewInvitation = []
            allRemovedVaultNotice = []
            allOrganization = []
            allOrganizationInvitation = []
            waitingVaultKeys = WaitingVaultKeys()
            onboardingStep = nil
            selectedTab = .vaults
            clearAllApproval()
            forgetWebsiteIcons()
            // Locking drops the prepared import in the backend too.
            clearCredentialImport()
        }
        if newStatus.state != VaultStatus.stateLocked {
            allShareAwaitingUnlock = []
        }
        if !wasUnlocked && newStatus.isUnlocked, let interruptedKitOperationID {
            if newStatus.emergencyKit?.operationId == interruptedKitOperationID { onboardingStep = .kit }
            self.interruptedKitOperationID = nil
        }
        if !wasUnlocked && newStatus.isUnlocked, let destination = settingsAfterUnlock {
            settingsAfterUnlock = nil
            selectedTab = .settings
            requestedSettingsDestination = destination
        }
        if !wasUnlocked && newStatus.isUnlocked && isInForeground && newStatus.updateRequired == nil {
            startApprovalPolling()
        }
        handlePendingCredentialImport()
        syncApprovalPushVerifier()
    }

    // syncApprovalPushVerifier mirrors the account's approval push verifier into the shared keychain, where the
    // notification service extension reads it to check a locked phone's approval previews. It writes when the
    // verifier changed (the signing key outlasts a lock) and clears it on sign-out, off the main thread.
    private func syncApprovalPushVerifier() {
        guard let backend else { return }
        Task {
            guard let verifier = try? await runInBackground({ try backend.getApprovalPushVerifier() }),
                  verifier != lastApprovalPushVerifier else { return }
            lastApprovalPushVerifier = verifier
            let accessGroup = HisarConfiguration.current.keychainAccessGroup
            try? await runInBackground { try ApprovalPushVerifierStore(accessGroup: accessGroup).write(verifier) }
        }
    }

    private func applyShareInvitations(_ shareInvitations: ShareInvitations) {
        guard status.isUnlocked else { return }
        allReceivedInvitation = shareInvitations.allReceived
        allWaitingInvitation = shareInvitations.allWaiting
        allReviewInvitation = shareInvitations.allRequiringReview
    }

    private func applyOrganizations(_ organizations: Organizations) {
        allOrganization = organizations.allOrganization
        allOrganizationInvitation = organizations.allInvitation
    }

    // The lock screen's banner: shares people accepted that only this unlocked app can finish. Failures stay silent.
    func refreshShareAwaitingUnlock() async {
        guard let backend, screen == .locked else { return }
        guard let allAwaiting = try? await runInBackground({ try backend.listAllShareAwaitingUnlock() }) else { return }
        if screen == .locked {
            allShareAwaitingUnlock = allAwaiting
        }
    }

    private func perform<Value>(isBusyShown: Bool = true, ignoredErrorCodes: Set<String> = [], onFailure: ((String) -> Void)? = nil, _ operation: @escaping (VaultBackend) throws -> Value) async -> Value? {
        guard let backend else { return nil }
        lastErrorCode = nil
        if isBusyShown { isBusy = true }
        defer { if isBusyShown { isBusy = false } }
        do {
            let value = try await runInBackground { try operation(backend) }
            errorMessage = nil
            return value
        } catch {
            lastErrorCode = (error as? BackendError)?.code
            if let code = (error as? BackendError)?.code, ignoredErrorCodes.contains(code) {
                errorMessage = nil
            } else {
                let message = describeError(error)
                errorMessage = message
                onFailure?(message)
            }
            return nil
        }
    }

    func clearError() {
        errorMessage = nil
    }

    func showNotice(_ message: String) {
        noticeMessage = message
        AccessibilityNotification.Announcement(message).post()
        noticeTask?.cancel()
        noticeTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_500_000_000)
            guard !Task.isCancelled else { return }
            self?.noticeMessage = nil
        }
    }

    @discardableResult
    func signIn(server: String, email: String, secretKey: String, password: String) async -> Bool {
        let secretKey = VaultLogic.formatSecretKey(secretKey)
        let server = server.trimmingCharacters(in: .whitespacesAndNewlines)
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let newStatus = await perform({ try $0.signIn(server: server, email: email, secretKey: secretKey, password: password) }) else { return false }
        applyStatus(newStatus)
        await refreshAll()
        return true
    }

    @discardableResult
    func signUp(inviteLink: String, email: String, name: String, password: String) async -> Bool {
        let inviteLink = inviteLink.trimmingCharacters(in: .whitespacesAndNewlines)
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let result = await perform({ try $0.signUp(inviteLink: inviteLink, email: email, name: name, password: password) }) else { return false }
        return await finishSignUp(result)
    }

    /// signUpWithoutInvite creates an account on a server whose admin opened registration; the server refuses with its
    /// own sentence when sign-ups are closed.
    @discardableResult
    func signUpWithoutInvite(server: String, email: String, name: String, password: String) async -> Bool {
        let server = server.trimmingCharacters(in: .whitespacesAndNewlines)
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let result = await perform({ try $0.signUpWithoutInvite(server: server, email: email, name: name, password: password) }) else { return false }
        return await finishSignUp(result)
    }

    private func finishSignUp(_ result: SignUpResult) async -> Bool {
        if !result.pendingOperationId.isEmpty && result.status.emergencyKit == nil {
            refreshStatus()
            // The backend's first sync can report its change before this status arrives, when it is ignored.
            if status.isUnlocked { await refreshAll() }
            await refreshPendingRecovery()
            openPendingRecovery(operationID: result.pendingOperationId)
            errorMessage = result.problems.isEmpty ? nil : result.problems.joined(separator: "\n")
            return true
        }
        applyStatus(result.status)
        onboardingStep = .kit
        await refreshAll()
        await refreshPendingRecovery(isPresenting: false)
        return true
    }

    func revealNewAccountSecretKey() async -> String? {
        let epoch = lifecycleEpoch
        let revealed = await perform(isBusyShown: false) { try $0.revealNewAccountSecretKey() }
        guard let revealed, epoch == lifecycleEpoch else { return nil }
        return revealed.secretKey
    }

    func exportNewAccountEmergencyKit() async -> EmergencyKitExport? {
        let epoch = lifecycleEpoch
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("EmergencyKit-\(UUID().uuidString)", isDirectory: true)
        let result = await perform(isBusyShown: false) { try $0.exportNewAccountEmergencyKit(directory: directory) }
        guard let result, epoch == lifecycleEpoch else {
            try? FileManager.default.removeItem(at: directory)
            return nil
        }
        return result
    }

    func openEmergencyKit() {
        guard status.isUnlocked, status.emergencyKit != nil else { return }
        clearError()
        onboardingStep = .kit
    }

    func closeEmergencyKit() {
        onboardingStep = nil
        interruptedKitOperationID = nil
    }

    @discardableResult
    func authorizeEmergencyKit(password: String? = nil) async -> Bool {
        let epoch = lifecycleEpoch
        guard status.isUnlocked, status.emergencyKit != nil else { return false }
        let authorized = await perform {
            if let password { try $0.authorizeNewAccountEmergencyKit(password: password) }
            else { try $0.authorizeNewAccountEmergencyKitWithBiometric() }
        }
        guard authorized != nil, epoch == lifecycleEpoch else { return false }
        refreshStatus()
        return status.emergencyKit?.isAuthorized == true
    }

    var emergencyKitDeliveryEpoch: UInt64 { lifecycleEpoch }

    @discardableResult
    func recordEmergencyKitDelivery(exportID: String, method: String?, epoch: UInt64) async -> Bool {
        guard let method, epoch == lifecycleEpoch, status.isUnlocked,
              onboardingStep == .kit, status.emergencyKit?.isAuthorized == true else { return false }
        guard await perform({ try $0.recordNewAccountEmergencyKitDelivery(exportID: exportID, method: method) }) != nil,
              epoch == lifecycleEpoch else { return false }
        refreshStatus()
        return true
    }

    @discardableResult
    func finishNewSecretKey() async -> Bool {
        let epoch = lifecycleEpoch
        guard status.emergencyKit?.isAuthorized == true,
              await perform({ try $0.acknowledgeNewAccountRecovery() }) != nil,
              epoch == lifecycleEpoch else { return false }
        refreshStatus()
        await refreshPendingRecovery(isPresenting: false)
        finishKitStep()
        return true
    }

    func postponeNewSecretKey() async {
        let epoch = lifecycleEpoch
        guard await perform({ try $0.postponeNewAccountEmergencyKit() }) != nil,
              epoch == lifecycleEpoch else { return }
        refreshStatus()
        finishKitStep()
    }

    private func finishKitStep() {
        guard status.isUnlocked else { return }
        if status.biometricOfferAvailable { onboardingStep = .biometric }
        else { dismissNewSecretKey() }
    }

    func dismissNewSecretKey() {
        onboardingStep = nil
        interruptedKitOperationID = nil
        guard let backend else { return }
        Task { try? await runInBackground { backend.forgetNewAccountSecretKey() } }
    }

    func hideEmergencyKitReminder() {
        guard let backend else { return }
        backend.hideEmergencyKitReminder()
        refreshStatus()
    }

    func getSignUpPolicy(server: String) async throws -> SignUpPolicy {
        guard let backend else { throw BackendError(message: "Hisar is still starting.") }
        do { return try await runInBackground { try backend.getSignUpPolicy(server: server) } }
        catch {
            refreshStatus()
            throw error
        }
    }

    @discardableResult
    func turnOnBiometricUnlockFromOffer() async -> Bool {
        let epoch = lifecycleEpoch
        guard let newStatus = await perform({ try $0.enableNewAccountBiometricUnlock() }),
              epoch == lifecycleEpoch else { return false }
        applyStatus(newStatus)
        dismissNewSecretKey()
        showNotice("\(BiometricKeychain(accessGroup: nil).getBiometryName()) unlock is on")
        return true
    }

    @discardableResult
    func unlock(password: String) async -> Bool {
        clearError()
        guard let newStatus = await perform({ try $0.unlock(password: password) }) else { return false }
        applyStatus(newStatus)
        await refreshAll()
        await refreshPendingRecovery(isPresenting: false)
        return true
    }

    @discardableResult
    func unlockWithBiometric() async -> Bool {
        guard status.biometricReady, let newStatus = await perform(ignoredErrorCodes: [BackendError.biometricCancelled, BackendError.biometricNeedsPassword], { try $0.unlockWithBiometric() }) else {
            refreshStatus()
            return false
        }
        applyStatus(newStatus)
        await refreshAll()
        await refreshPendingRecovery(isPresenting: false)
        return true
    }

    /// unlockWithSecurityKey asks iOS for a security key, whose sheet asks for its touch and PIN. A cancel shows no error.
    @discardableResult
    func unlockWithSecurityKey() async -> Bool {
        guard status.securityKeyReady, let newStatus = await perform(ignoredErrorCodes: [BackendError.securityKeyCancelled], { try $0.unlockWithSecurityKey() }) else {
            refreshStatus()
            return false
        }
        applyStatus(newStatus)
        guard newStatus.isUnlocked else { return false }
        await refreshAll()
        await refreshPendingRecovery(isPresenting: false)
        return true
    }

    func refreshSecurityKeys() async {
        guard status.isUnlocked, status.securityKeyAvailable else {
            allSecurityKey = []
            return
        }
        if let listed = await perform(isBusyShown: false, { try $0.listAllSecurityKey() }) {
            allSecurityKey = listed
        }
    }

    /// addSecurityKey takes the master password and the key's name; iOS then asks for the key, its touch and its PIN.
    @discardableResult
    func addSecurityKey(password: String, name: String) async -> Bool {
        guard let added = await perform(ignoredErrorCodes: [BackendError.securityKeyCancelled], { try $0.addSecurityKey(password: password, name: name) }) else { return false }
        refreshStatus()
        await refreshSecurityKeys()
        showNotice("\(added.name) can now unlock Hisar on this iPhone")
        return true
    }

    @discardableResult
    func renameSecurityKey(id: String, name: String) async -> Bool {
        guard await perform({ try $0.renameSecurityKey(id: id, name: name) }) != nil else { return false }
        await refreshSecurityKeys()
        return true
    }

    @discardableResult
    func removeSecurityKey(_ key: SecurityKeySummary) async -> Bool {
        guard let newStatus = await perform({ try $0.removeSecurityKey(id: key.id) }) else { return false }
        applyStatus(newStatus)
        await refreshSecurityKeys()
        showNotice("\(key.name) no longer unlocks Hisar on this iPhone")
        return true
    }

    func cancelSecurityKey() {
        guard let backend else { return }
        Task { _ = try? await runInBackground { backend.cancelSecurityKey() } }
    }

    func lock() {
        guard let backend else { return }
        applyStatus(backend.lock())
    }

    func handleLockedEvent() {
        refreshStatus()
    }

    func refreshStatus() {
        guard let backend else { return }
        applyStatus(backend.getStatus())
    }

    @discardableResult
    func signOut() async -> Bool {
        // Signing out always finishes on this phone; an error says what it could not confirm, so the status still changes.
        guard let newStatus = await perform({ try $0.signOut() }) else {
            refreshStatus()
            return false
        }
        applyStatus(newStatus)
        await credentialIdentityStore.removeAllIdentity()
        return true
    }

    @discardableResult
    func setBiometricUnlock(isEnabled: Bool, password: String) async -> Bool {
        let newStatus: VaultStatus?
        if isEnabled {
            newStatus = await perform { try $0.enableBiometricUnlock(password: password) }
        } else {
            newStatus = await perform { try $0.disableBiometricUnlock() }
        }
        guard let newStatus else { return false }
        applyStatus(newStatus)
        return true
    }

    func reportActivity() {
        guard let backend, status.isUnlocked else { return }
        Task { _ = try? await runInBackground { backend.reportActivity() } }
    }

    func handleDidEnterBackground() {
        enteredBackgroundAt = getCurrentDate()
        isInForeground = false
        stopApprovalPolling()
        let isApprovalWaiting = !allPendingApproval.isEmpty
        Task { await notifications.remindOfWaitingApproval(isWaiting: isApprovalWaiting) }
    }

    /// showNotification opens what a tapped notification is about, once Hisar is unlocked: the Approvals tab for an
    /// approval, Settings → Devices for a security alert, where a device that just signed in shows, and Settings for a
    /// sharing invitation.
    func showNotification(_ kind: PushKind) {
        guard status.isUnlocked else { return }
        notifications.openedKind = nil
        selectedTab = kind == .approval ? .approvals : .settings
        if kind == .approval { Task { await refreshPendingApproval() } }
        if kind == .security { requestedSettingsDestination = .devices }
    }

    func refreshExternalSetupStatus() async {
        let enabled = await checkAutoFillEnabled()
        let becameEnabled = !isAutoFillEnabled && enabled
        isAutoFillEnabled = enabled
        await notifications.refresh()
        if becameEnabled && status.isUnlocked { await refreshAll() }
    }

    func handleWillEnterForeground() {
        Task { await notifications.clearApprovalReminder() }
        Task { await checkMinimumVersion() }
        isInForeground = true
        defer {
            enteredBackgroundAt = nil
            clearIdentitiesWhenSignedOut()
            if status.isUnlocked, status.updateRequired == nil, let backend {
                backend.reconnectEvents()
                startApprovalPolling()
                handleRemoteChange()
            }
        }
        guard let enteredBackgroundAt else {
            refreshStatus()
            return
        }
        if status.isUnlocked && getCurrentDate().timeIntervalSince(enteredBackgroundAt) >= autoLockInterval {
            lock()
        } else {
            refreshStatus()
        }
    }

    // A remote change that comes while a refresh lists may be missing from its lists, so that refresh lists again, whoever
    // started it: the first refresh, an unlock or a pull to refresh as much as a remote change.
    func refreshAll(onFailure: ((String) -> Void)? = nil) async {
        repeat {
            isRefreshRequestedAgain = false
            await refreshAllOnce(onFailure: onFailure)
        } while isRefreshRequestedAgain && status.isUnlocked
    }

    // Listing the share invitations also completes the shares people accepted, and listing the waiting vault keys gives
    // team members the keys of the organization vaults this user owns, as the Mac's sync does. Both run before the vaults
    // are listed, so a vault rotated meanwhile is listed with its new key.
    private func refreshAllOnce(onFailure: ((String) -> Void)? = nil) async {
        guard status.isUnlocked else { return }
        startedRefreshCount += 1
        let refresh = startedRefreshCount
        isRefreshing = true
        defer { isRefreshing = false }
        guard let result = await perform(isBusyShown: false, onFailure: onFailure, { backend -> RefreshResult in
            let shareInvitations = try? backend.listAllShareInvitation()
            let waitingVaultKeys = try? backend.listAllWaitingVaultKey()
            let organizations = try? backend.listAllOrganization()
            let allVault = try backend.listAllVault()
            let allRemovedVault = (try? backend.listAllRemovedVault()) ?? []
            // Reads the favorites again, so the lists below mark them even when the event stream missed a change.
            _ = try? backend.listAllFavoriteItem()
            var allItemByVaultID: [String: [ItemDetail]] = [:]
            for vault in allVault {
                allItemByVaultID[vault.id] = try backend.listAllItem(vaultID: vault.id)
            }
            return RefreshResult(
                allVault: allVault, allItemByVaultID: allItemByVaultID, allPasskey: try? backend.listAllPasskey(),
                shareInvitations: shareInvitations, allRemovedVault: allRemovedVault, organizations: organizations, waitingVaultKeys: waitingVaultKeys
            )
        }) else {
            refreshStatus()
            return
        }
        // Locked or signed out while listing: locking and signing out cleared the items, so the listing must not bring
        // them back, nor put a signed-out account's logins back into AutoFill. A lock keeps what AutoFill already has.
        refreshStatus()
        guard status.isUnlocked else { return }
        // Refreshes can finish out of order: one that started earlier than the lists shown lists older data.
        if refresh > shownRefresh {
            shownRefresh = refresh
            allVault = result.allVault.sorted { Self.sortVault($0, $1) }
            allItemByVaultID = result.allItemByVaultID
            restoreEditorAfterUnlock()
            if let passkeys = result.allPasskey { allPasskey = passkeys }
            if let shareInvitations = result.shareInvitations {
                applyShareInvitations(shareInvitations)
            }
            // Offline both fail; the last organizations keep naming the vault groups.
            if let organizations = result.organizations {
                applyOrganizations(organizations)
            }
            if let waitingVaultKeys = result.waitingVaultKeys {
                self.waitingVaultKeys = waitingVaultKeys
            }
        }
        // Removed vaults are listed only once, so even an older refresh keeps them.
        addAllRemovedVaultNotice(result.allRemovedVault)
        if result.allPasskey != nil { await publishAllCredentialIdentity() }
    }

    private struct RefreshResult {
        var allVault: [VaultSummary]
        var allItemByVaultID: [String: [ItemDetail]]
        var allPasskey: [StoredPasskey]?
        var shareInvitations: ShareInvitations?
        var allRemovedVault: [RemovedVaultNotice]
        var organizations: Organizations?
        var waitingVaultKeys: WaitingVaultKeys?
    }

    func handleRemoteChange() {
        guard status.isUnlocked else { return }
        remoteChangeCount += 1
        guard !isRefreshing else {
            isRefreshRequestedAgain = true
            return
        }
        Task { await refreshAll() }
    }

    private func publishAllCredentialIdentity() async {
        guard allVault.allSatisfy({ $0.readIssues.isEmpty }),
              allItemByVaultID.values.allSatisfy({ $0.allSatisfy { $0.readIssue == nil } }) else { return }
        await credentialIdentityStore.replaceAllIdentity(VaultLogic.buildAllCredentialIdentity(listAllItemReference(), allPasskey: allPasskey))
    }

    // A sign-out in the AutoFill extension, or a removal the system refused, leaves identities a signed-out app must not offer.
    private func clearIdentitiesWhenSignedOut() {
        guard !status.isSignedIn else { return }
        Task { await credentialIdentityStore.removeAllIdentity() }
    }

    private static func sortVault(_ first: VaultSummary, _ second: VaultSummary) -> Bool {
        let isFirstPersonal = first.type == "personal"
        let isSecondPersonal = second.type == "personal"
        if isFirstPersonal != isSecondPersonal { return isFirstPersonal }
        return first.name.localizedCaseInsensitiveCompare(second.name) == .orderedAscending
    }

    /// Lists one vault again. Its summary takes the healthy count and the records that did not open from this listing,
    /// so a record that stopped opening is disclosed even though the item list hides it.
    func refreshVault(vaultID: String, onFailure: ((String) -> Void)? = nil) async {
        #if DEBUG
        let arguments = ProcessInfo.processInfo.arguments
        let shouldFailForUITest = onFailure != nil && !hasFailedManualRefreshForUITest
            && arguments.contains("-HisarUITest") && arguments.contains("-HisarBrowseFailure-refresh")
        if shouldFailForUITest { hasFailedManualRefreshForUITest = true }
        #endif
        guard let allItem = await perform(isBusyShown: false, onFailure: onFailure, { backend in
            #if DEBUG
            if shouldFailForUITest { throw BackendError(message: "This action couldn't reach the Hisar server. Try again.") }
            #endif
            return try backend.listAllItem(vaultID: vaultID)
        }) else {
            refreshStatus()
            return
        }
        refreshStatus()
        guard status.isUnlocked else { return }
        allItemByVaultID[vaultID] = allItem
        if let index = allVault.firstIndex(where: { $0.id == vaultID }) {
            allVault[index].itemCount = allItem.filter { $0.readIssue == nil }.count
            allVault[index].readIssues = allVault[index].readIssues.filter { $0.itemId == nil } + allItem.compactMap(\.readIssue)
        }
    }

    func findVault(vaultID: String) -> VaultSummary? {
        allVault.first { $0.id == vaultID }
    }

    var readIssueSummary: ReadIssueSummary {
        ReadIssueSummary(issues: allVault.flatMap(\.readIssues))
    }

    func listAllItemReference(vaultID: String? = nil) -> [VaultItemReference] {
        let allSelectedVault = allVault.filter { vaultID == nil || $0.id == vaultID }
        let allReference = allSelectedVault.flatMap { vault in
            (allItemByVaultID[vault.id] ?? []).filter { $0.readIssue == nil }.map { VaultItemReference(vaultID: vault.id, vaultName: vault.name, item: $0) }
        }
        return VaultLogic.sortAllItem(allReference)
    }

    /// The starred items of every vault, sorted by title; favorites of deleted items are already gone from the lists.
    func listAllFavoriteReference() -> [VaultItemReference] {
        listAllItemReference().filter { $0.item.isFavorite }
    }

    @discardableResult
    func setItemFavorite(vaultID: String, itemID: String, isFavorite: Bool, onFailure: ((String) -> Void)? = nil) async -> Bool {
        guard await perform(isBusyShown: false, onFailure: onFailure, { try $0.setItemFavorite(vaultID: vaultID, itemID: itemID, isFavorite: isFavorite) }) != nil else { return false }
        if let index = allItemByVaultID[vaultID]?.firstIndex(where: { $0.id == itemID }) {
            allItemByVaultID[vaultID]?[index].isFavorite = isFavorite
        }
        showNotice(isFavorite ? "Added to Favorites." : "Removed from Favorites.")
        return true
    }

    func countItem(vaultID: String) -> Int {
        allItemByVaultID[vaultID]?.filter { $0.readIssue == nil }.count ?? findVault(vaultID: vaultID)?.itemCount ?? 0
    }

    func loadItem(vaultID: String, itemID: String) async -> ItemDetail? {
        await perform(isBusyShown: false) { try $0.getItem(vaultID: vaultID, itemID: itemID) }
    }

    func createVault(name: String) async -> VaultSummary? {
        guard let vault = await perform({ try $0.createVault(name: name) }) else { return nil }
        addVault(vault)
        return vault
    }

    /// Deletes the unreadable record the user reviewed, named by its revision; a changed record is refused.
    @discardableResult
    func deleteUnreadableRecord(_ issue: ReadIssue) async -> Bool {
        let deleted: Void? = await perform { backend in
            if let itemID = issue.itemId {
                try backend.deleteUnreadableItem(vaultID: issue.vaultId, itemID: itemID, revision: issue.revision ?? "")
            } else {
                try backend.deleteUnreadableVault(vaultID: issue.vaultId, revision: issue.revision ?? "")
            }
        }
        guard deleted != nil else { return false }
        await refreshAll()
        return true
    }

    /// Names a vault whose name did not open, only while its record is still the one the user reviewed.
    func repairVaultName(_ issue: ReadIssue, name: String) async {
        let repaired = await perform { try $0.repairVaultName(vaultID: issue.vaultId, revision: issue.revision ?? "", name: name) }
        if repaired != nil { await refreshAll() }
    }

    private func addVault(_ vault: VaultSummary) {
        allVault.removeAll { $0.id == vault.id }
        allVault.append(vault)
        allVault.sort { Self.sortVault($0, $1) }
        allItemByVaultID[vault.id] = []
    }

    func loadAllPerson() async -> [Member]? {
        await perform(isBusyShown: false) { try $0.listAllPerson() }
    }

    struct PeopleSnapshot {
        var allPerson: [Member]
        var invitations: ShareInvitations
    }

    func loadPeople(previous: PeopleSnapshot?) async -> PeopleSnapshot? {
        let actionError = errorMessage
        let loaded = await perform(isBusyShown: false) { backend in
            PeopleSnapshot(allPerson: try backend.listAllPerson(), invitations: try backend.listAllShareInvitation())
        }
        if let loaded { applyShareInvitations(loaded.invitations) }
        if let actionError { errorMessage = actionError }
        return loaded ?? previous
    }

    @discardableResult
    func invitePerson(email: String) async -> Bool {
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        return await perform({ try $0.invitePerson(email: email) }) != nil
    }

    func loadShareInvitations() async -> ShareInvitations? {
        guard let shareInvitations = await perform(isBusyShown: false, { try $0.listAllShareInvitation() }) else { return nil }
        applyShareInvitations(shareInvitations)
        return shareInvitations
    }

    @discardableResult
    func acceptShareInvitation(invitationID: String) async -> Bool {
        guard await perform({ try $0.acceptShareInvitation(invitationID: invitationID) }) != nil else { return false }
        allReceivedInvitation.removeAll { $0.id == invitationID }
        await refreshReceivedInvitationCount()
        return true
    }

    @discardableResult
    func declineShareInvitation(invitationID: String) async -> Bool {
        guard await perform({ try $0.declineShareInvitation(invitationID: invitationID) }) != nil else { return false }
        allReceivedInvitation.removeAll { $0.id == invitationID }
        return true
    }

    func loadVaultSharing(vaultID: String) async -> VaultSharing? {
        await perform(isBusyShown: false) { try $0.getVaultSharing(vaultID: vaultID) }
    }

    @discardableResult
    func cancelShareInvitation(invitationID: String) async -> Bool {
        guard await perform({ try $0.cancelShareInvitation(invitationID: invitationID) }) != nil else { return false }
        allReviewInvitation.removeAll { $0.id == invitationID }
        _ = await loadShareInvitations()
        return true
    }

    @discardableResult
    func confirmShareRecipient(_ invitation: SentShareInvitation) async -> Bool {
        guard await perform({ try $0.confirmShareRecipient(invitationID: invitation.id, reviewToken: invitation.reviewToken ?? "") }) != nil else { return false }
        allReviewInvitation.removeAll { $0.id == invitation.id }
        _ = await loadShareInvitations()
        return true
    }

    func loadAllVaultMember(vaultID: String) async -> [Member]? {
        await perform(isBusyShown: false) { try $0.listAllVaultMember(vaultID: vaultID) }
    }

    @discardableResult
    func shareVault(vaultID: String, email: String, role: String) async -> Bool {
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        return await perform({ try $0.shareVault(vaultID: vaultID, email: email, role: role) }) != nil
    }

    @discardableResult
    func changeVaultMemberRole(vaultID: String, accountID: String, role: String) async -> Bool {
        await perform({ try $0.changeVaultMemberRole(vaultID: vaultID, accountID: accountID, role: role) }) != nil
    }

    // Removing a member re-encrypts the vault with a new key, so the items are loaded again afterwards.
    @discardableResult
    func removeVaultMember(vaultID: String, accountID: String) async -> Bool {
        guard await perform({ try $0.removeVaultMember(vaultID: vaultID, accountID: accountID) }) != nil else { return false }
        await refreshVault(vaultID: vaultID)
        return true
    }

    func loadVaultActions(vaultID: String) async -> VaultActions? {
        await perform(isBusyShown: false) { try $0.getVaultActions(vaultID: vaultID) }
    }

    @discardableResult
    func renameVault(vaultID: String, name: String, onFailure: ((String) -> Void)? = nil) async -> Bool {
        let oldName = findVault(vaultID: vaultID)?.name ?? ""
        guard let renamed = await perform(onFailure: onFailure, { try $0.renameVault(vaultID: vaultID, name: name) }) else { return false }
        if let index = allVault.firstIndex(where: { $0.id == vaultID }) {
            allVault[index].name = renamed.name
            allVault.sort { Self.sortVault($0, $1) }
        }
        showNotice("Renamed \(oldName) to \(renamed.name). Secret references that use \(oldName) need the new name.")
        return true
    }

    @discardableResult
    func deleteVault(vaultID: String, request: VaultDeletionRequest) async -> Bool {
        let vaultName = findVault(vaultID: vaultID)?.name ?? "the vault"
        guard let result = await perform({ try $0.deleteVault(vaultID: vaultID, request: request) }) else { return false }
        removeVaultLocally(vaultID: vaultID)
        await refreshAll()
        if result.movedCount > 0 {
            showNotice("Moved \(Self.describeItemCount(result.movedCount)) to \(result.targetVaultName) and deleted \(vaultName).")
        } else {
            showNotice("Deleted \(vaultName).")
        }
        return true
    }

    @discardableResult
    func leaveVault(vaultID: String) async -> Bool {
        let vaultName = findVault(vaultID: vaultID)?.name ?? "the vault"
        guard await perform({ try $0.leaveVault(vaultID: vaultID) }) != nil else { return false }
        removeVaultLocally(vaultID: vaultID)
        await refreshAll()
        showNotice("You left \(vaultName).")
        return true
    }

    private func removeVaultLocally(vaultID: String) {
        allVault.removeAll { $0.id == vaultID }
        allItemByVaultID[vaultID] = nil
        allPasskey.removeAll { $0.vaultID == vaultID }
    }

    private func addAllRemovedVaultNotice(_ allNotice: [RemovedVaultNotice]) {
        for notice in allNotice where !allRemovedVaultNotice.contains(where: { $0.id == notice.id }) {
            allRemovedVaultNotice.append(notice)
        }
    }

    func dismissRemovedVaultNotice(_ notice: RemovedVaultNotice) {
        allRemovedVaultNotice.removeAll { $0.id == notice.id }
    }

    static func describeItemCount(_ count: Int) -> String {
        count == 1 ? "1 item" : "\(count) items"
    }

    // Organizations (docs/docs/security/organizations.md). A change that fails leaves the server's sentence in errorMessage, which the screens show in an
    // alert; changes that move access reload the vaults through the event stream, like any other remote change.
    @discardableResult
    func loadOrganizations() async -> Organizations? {
        guard let organizations = await perform(isBusyShown: false, { try $0.listAllOrganization() }) else { return nil }
        applyOrganizations(organizations)
        return organizations
    }

    func loadOrganization(organizationID: String) async -> Organization? {
        await perform(isBusyShown: false) { try $0.getOrganization(organizationID: organizationID) }
    }

    /// The organization screen's load. Gone only when the organizations no longer list it; otherwise a failure, also of
    /// that list, leaves GetOrganization's sentence in errorMessage for the screen's alert.
    func loadOrganizationScreen(organizationID: String) async -> OrganizationLoad {
        if let organization = await loadOrganization(organizationID: organizationID) {
            return .loaded(organization)
        }
        let sentence = errorMessage
        if let organizations = await loadOrganizations(), !organizations.allOrganization.contains(where: { $0.id == organizationID }) {
            return .gone
        }
        errorMessage = sentence
        return .failed
    }

    func createOrganization(name: String) async -> OrganizationSummary? {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let organization = await perform({ try $0.createOrganization(name: name) }) else { return nil }
        allOrganization.removeAll { $0.id == organization.id }
        allOrganization.append(organization)
        allOrganization.sort { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        return organization
    }

    @discardableResult
    func renameOrganization(organizationID: String, name: String) async -> Bool {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard await perform({ try $0.renameOrganization(organizationID: organizationID, name: name) }) != nil else { return false }
        if let index = allOrganization.firstIndex(where: { $0.id == organizationID }) {
            allOrganization[index].name = name
        }
        return true
    }

    @discardableResult
    func deleteOrganization(organizationID: String) async -> Bool {
        guard await perform({ try $0.deleteOrganization(organizationID: organizationID) }) != nil else { return false }
        allOrganization.removeAll { $0.id == organizationID }
        return true
    }

    @discardableResult
    func inviteToOrganization(organizationID: String, email: String, role: String) async -> Bool {
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return await perform({ try $0.inviteToOrganization(organizationID: organizationID, email: email, role: role) }) != nil
    }

    @discardableResult
    func cancelOrganizationInvitation(organizationID: String, invitationID: String) async -> Bool {
        await perform({ try $0.cancelOrganizationInvitation(organizationID: organizationID, invitationID: invitationID) }) != nil
    }

    @discardableResult
    func acceptOrganizationInvitation(invitationID: String) async -> Bool {
        guard await perform({ try $0.acceptOrganizationInvitation(invitationID: invitationID) }) != nil else { return false }
        allOrganizationInvitation.removeAll { $0.id == invitationID }
        await loadOrganizations()
        return true
    }

    @discardableResult
    func declineOrganizationInvitation(invitationID: String) async -> Bool {
        guard await perform({ try $0.declineOrganizationInvitation(invitationID: invitationID) }) != nil else { return false }
        allOrganizationInvitation.removeAll { $0.id == invitationID }
        return true
    }

    @discardableResult
    func setOrganizationMemberRole(organizationID: String, accountID: String, role: String) async -> Bool {
        await perform({ try $0.setOrganizationMemberRole(organizationID: organizationID, accountID: accountID, role: role) }) != nil
    }

    @discardableResult
    func removeOrganizationMember(organizationID: String, accountID: String) async -> Bool {
        await perform({ try $0.removeOrganizationMember(organizationID: organizationID, accountID: accountID) }) != nil
    }

    // Leaving takes the organization's vaults from this user at once, so the vaults are listed again.
    @discardableResult
    func leaveOrganization(organizationID: String) async -> Bool {
        let organizationName = allOrganization.first { $0.id == organizationID }?.name ?? "the organization"
        guard await perform({ try $0.leaveOrganization(organizationID: organizationID) }) != nil else { return false }
        allOrganization.removeAll { $0.id == organizationID }
        await refreshAll()
        showNotice("You left \(organizationName).")
        return true
    }

    func createTeam(organizationID: String, name: String) async -> Team? {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return await perform { try $0.createTeam(organizationID: organizationID, name: name) }
    }

    @discardableResult
    func renameTeam(organizationID: String, teamID: String, name: String) async -> Bool {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return await perform({ try $0.renameTeam(organizationID: organizationID, teamID: teamID, name: name) }) != nil
    }

    @discardableResult
    func deleteTeam(organizationID: String, teamID: String) async -> Bool {
        await perform({ try $0.deleteTeam(organizationID: organizationID, teamID: teamID) }) != nil
    }

    @discardableResult
    func addTeamMember(organizationID: String, teamID: String, accountID: String) async -> Bool {
        await perform({ try $0.addTeamMember(organizationID: organizationID, teamID: teamID, accountID: accountID) }) != nil
    }

    @discardableResult
    func removeTeamMember(organizationID: String, teamID: String, accountID: String) async -> Bool {
        await perform({ try $0.removeTeamMember(organizationID: organizationID, teamID: teamID, accountID: accountID) }) != nil
    }

    @discardableResult
    func giveVaultToTeam(organizationID: String, teamID: String, vaultID: String, role: String) async -> Bool {
        await perform({ try $0.giveVaultToTeam(organizationID: organizationID, teamID: teamID, vaultID: vaultID, role: role) }) != nil
    }

    @discardableResult
    func takeVaultFromTeam(organizationID: String, teamID: String, vaultID: String) async -> Bool {
        await perform({ try $0.takeVaultFromTeam(organizationID: organizationID, teamID: teamID, vaultID: vaultID) }) != nil
    }

    func createOrganizationVault(organizationID: String, teamID: String, name: String) async -> VaultSummary? {
        guard let vault = await perform({ try $0.createOrganizationVault(organizationID: organizationID, teamID: teamID, name: name) }) else { return nil }
        addVault(vault)
        return vault
    }

    /// The new vault's Where choices: a shared vault and each team the user is in. Nil, with the sentence in errorMessage,
    /// when the teams could not be listed: a failed lookup never stands for having no teams.
    func loadVaultLocations() async -> [VaultLocation]? {
        await perform(isBusyShown: false) { backend -> [VaultLocation] in
            let allOrganization = try backend.listAllOrganization().allOrganization.map { try backend.getOrganization(organizationID: $0.id) }
            return OrganizationLogic.listAllVaultLocation(allOrganization)
        }
    }

    func loadExportOptions() async -> ExportOptions? {
        await perform(isBusyShown: false) { try $0.getExportOptions() }
    }

    // The export goes into a folder of its own in the temporary directory; removeExport deletes that folder.
    func exportAllData(format: ExportFormat, passphrase: String, password: String) async -> ExportResult? {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("Export-\(UUID().uuidString)", isDirectory: true)
        let result = await perform { try $0.exportAllData(format: format, passphrase: format == .encrypted ? passphrase : "", password: password, directory: directory) }
        if result == nil {
            try? FileManager.default.removeItem(at: directory)
        }
        return result
    }

    func removeExport(_ result: ExportResult) {
        try? FileManager.default.removeItem(at: URL(fileURLWithPath: result.path).deletingLastPathComponent())
    }

    // Credential Exchange (iOS 26): another password manager hands its logins and passkeys to Hisar. What it exported stays
    // in memory only: the backend keeps the parsed items until the import starts, and cancelImport drops them.
    static let signedOutCredentialImportMessage = "Sign in to Hisar, then export from the other app again."

    /// importExportedCredentials asks the system for what the other app exported, encoded as the Credential Exchange JSON
    /// the backend reads (dates as seconds since 1970).
    static func importExportedCredentials(token: UUID) async throws -> Data {
        let exported = try await ASCredentialImportManager().importCredentials(token: token)
        return try makeCredentialExchangeEncoder().encode(exported)
    }

    /// The encoder of that JSON. iOS 26 reads the exporter's seconds since 1970 as seconds since 2001, so a passkey made in
    /// 2023 arrives dated 2054. No export holds a date after now, so such a date is read back against 2001, which gives the
    /// exporter's number exactly, and a date the system read correctly keeps it.
    static func makeCredentialExchangeEncoder(now: Date = Date()) -> JSONEncoder {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .custom { date, encoder in
            var container = encoder.singleValueContainer()
            try container.encode(credentialExchangeSeconds(of: date, now: now))
        }
        return encoder
    }

    nonisolated static func credentialExchangeSeconds(of date: Date, now: Date) -> Double {
        date > now.addingTimeInterval(24 * 60 * 60) ? date.timeIntervalSinceReferenceDate : date.timeIntervalSince1970
    }

    func receiveCredentialExchange(token: UUID) {
        pendingCredentialImportToken = token
        handlePendingCredentialImport()
    }

    // A file the user picks in Settings → Account: a Hisar export (.hisar or plain .json), or another password manager's
    // export (1Password, Bitwarden, LastPass, KeePass, Proton Pass, Dashlane, a browser's CSV). The file picker hands
    // over a security-scoped URL; its bytes go to the backend, which detects the format and previews the file like a
    // chosen one.
    static let importFileSizeLimit = 100 * 1024 * 1024
    /// The largest KeePass key file Hisar reads; real ones are a few hundred bytes.
    static let importKeyFileSizeLimit = 10 * 1024 * 1024

    /// readPickedFile reads the file at url, a security-scoped URL from the file picker, refusing one over limit before
    /// it is read into memory; nil, with errorMessage set, when it can't.
    private func readPickedFile(at url: URL, limit: Int, tooLargeMessage: String) -> Data? {
        let fileName = url.lastPathComponent
        let didAccess = url.startAccessingSecurityScopedResource()
        defer { if didAccess { url.stopAccessingSecurityScopedResource() } }
        do {
            if let size = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize, size > limit {
                errorMessage = tooLargeMessage
                return nil
            }
            let content = try Data(contentsOf: url)
            guard content.count <= limit else {
                errorMessage = tooLargeMessage
                return nil
            }
            return content
        } catch {
            errorMessage = "Hisar couldn't read \(fileName). (\(describeError(error)))"
            return nil
        }
    }

    /// importFile reads the file at url, previews it for the personal vault, and opens the import sheet. A
    /// password-protected file (an encrypted Hisar export, a KeePass database, a password-protected Bitwarden export)
    /// shows the password step first; openCredentialImportFile then opens it.
    func importFile(from url: URL) async {
        guard status.isUnlocked, status.updateRequired == nil, !isCredentialImportShown else { return }
        errorMessage = nil
        isFileImport = true
        isCredentialImportShown = true
        isReceivingCredentialImport = true
        defer { isReceivingCredentialImport = false }
        let fileName = url.lastPathComponent
        guard let content = readPickedFile(at: url, limit: Self.importFileSizeLimit, tooLargeMessage: "the file is larger than 100 MB") else {
            if !isCredentialImportShown { errorMessage = nil }
            return
        }
        let allKnownVault = allVault
        let preview = await perform { backend -> ImportPreview in
            let allVault = allKnownVault.isEmpty ? try backend.listAllVault() : allKnownVault
            guard let vault = Self.chooseCredentialImportVault(allVault) else {
                throw BackendError(message: "You have no vault you can add items to.")
            }
            return try backend.prepareFileImport(vaultID: vault.id, fileName: fileName, content: content)
        }
        guard isCredentialImportShown else {
            // Closed or locked while preparing: drop what the backend just prepared, and any sentence about it.
            if preview == nil { errorMessage = nil }
            cancelBackendImport()
            return
        }
        credentialImportPreview = preview
    }

    /// chooseImportKeyFile gives the waiting KeePass database the key file at url, from the file picker.
    func chooseImportKeyFile(from url: URL) async {
        guard let preview = credentialImportPreview, preview.isPassphraseRequired, preview.isKeyFileAccepted else { return }
        errorMessage = nil
        let fileName = url.lastPathComponent
        guard let content = readPickedFile(at: url, limit: Self.importKeyFileSizeLimit,
                                           tooLargeMessage: "could not read \(fileName) as a key file; a key file is at most 10 MB") else { return }
        guard let chosen = await perform({ try $0.setImportKeyFile(fileName: fileName, content: content) }), isCredentialImportShown else { return }
        credentialImportPreview = chosen
    }

    /// removeImportKeyFile opens the waiting KeePass database with its password alone.
    func removeImportKeyFile() async {
        guard let preview = credentialImportPreview, preview.isPassphraseRequired, !preview.keyFileName.isEmpty else { return }
        guard let removed = await perform({ try $0.removeImportKeyFile() }), isCredentialImportShown else { return }
        credentialImportPreview = removed
    }

    /// openCredentialImportFile opens the waiting protected file with its passphrase or password, and a KeePass
    /// database's key file. A wrong one keeps the file waiting, with the backend's sentence, so the user can try again.
    func openCredentialImportFile(passphrase: String) async {
        guard let preview = credentialImportPreview, preview.isPassphraseRequired, credentialImportProgress == nil else { return }
        guard let opened = await perform({ try $0.openImportFile(passphrase: passphrase) }), isCredentialImportShown else { return }
        credentialImportPreview = opened
    }

    /// The vaults an import can go to: the personal vault and those the user may edit.
    var allCredentialImportVault: [VaultSummary] { allVault.filter(Self.isWritableVault) }

    nonisolated static func isWritableVault(_ vault: VaultSummary) -> Bool {
        vault.type == VaultSummary.typePersonal || vault.role != Member.vaultRoleReader
    }

    /// The vault an import starts in: the personal vault, else the first the user may edit.
    nonisolated static func chooseCredentialImportVault(_ allVault: [VaultSummary]) -> VaultSummary? {
        allVault.first { $0.type == VaultSummary.typePersonal } ?? allVault.first(where: isWritableVault)
    }

    // The token waits for unlocked vaults. Signed out it is dropped: tokens expire within minutes, so the user exports again.
    private func handlePendingCredentialImport() {
        guard let token = pendingCredentialImportToken, backend != nil else { return }
        guard status.isSignedIn else {
            pendingCredentialImportToken = nil
            credentialImportMessage = Self.signedOutCredentialImportMessage
            return
        }
        guard status.isUnlocked, status.updateRequired == nil, !isCredentialImportShown else { return }
        pendingCredentialImportToken = nil
        errorMessage = nil
        isCredentialImportShown = true
        isReceivingCredentialImport = true
        Task { await receiveCredentialImport(token: token) }
    }

    private func receiveCredentialImport(token: UUID) async {
        defer { isReceivingCredentialImport = false }
        let credentialData: Data
        do {
            credentialData = try await receiveExportedCredentials(token)
        } catch {
            if isCredentialImportShown {
                errorMessage = "Hisar couldn't receive the items from the other app. Export them again. (\(describeError(error)))"
            }
            return
        }
        let allKnownVault = allVault
        let preview = await perform { backend -> ImportPreview in
            let allVault = allKnownVault.isEmpty ? try backend.listAllVault() : allKnownVault
            guard let vault = Self.chooseCredentialImportVault(allVault) else {
                throw BackendError(message: "You have no vault you can add items to.")
            }
            return try backend.prepareCredentialExchangeImport(vaultID: vault.id, credentialData: credentialData)
        }
        guard isCredentialImportShown else {
            // Closed or locked while preparing: drop what the backend just prepared, and any sentence about it.
            if preview == nil { errorMessage = nil }
            cancelBackendImport()
            return
        }
        credentialImportPreview = preview
    }

    /// previewCredentialImport shows the import again for another vault, with that vault's duplicates.
    func previewCredentialImport(vaultID: String) async {
        guard credentialImportPreview != nil, credentialImportProgress == nil else { return }
        guard let preview = await perform({ try $0.previewImport(vaultID: vaultID) }), isCredentialImportShown else { return }
        credentialImportPreview = preview
    }

    /// mapCredentialImportGroup sends one source group, such as a collection of the other app, to another vault; the
    /// other groups stay where they are.
    func mapCredentialImportGroup(groupID: String, vaultID: String) async {
        guard credentialImportPreview != nil, credentialImportProgress == nil else { return }
        guard let preview = await perform({ try $0.mapImportGroup(groupID: groupID, vaultID: vaultID) }), isCredentialImportShown else { return }
        credentialImportPreview = preview
    }

    func startCredentialImport(isSkippingDuplicate: Bool) async {
        guard let preview = credentialImportPreview, credentialImportProgress == nil, !isImportingCredentials else { return }
        isImportingCredentials = true
        defer { isImportingCredentials = false }
        guard let progress = await perform(isBusyShown: false, { try $0.startImport(vaultID: preview.vaultID, isSkippingDuplicate: isSkippingDuplicate) }),
              isCredentialImportShown else { return }
        credentialImportProgress = progress
        await continueCredentialImportUntilDone()
    }

    /// continueCredentialImport is Retry: an error pauses the import where it was, and the backend continues from there.
    func continueCredentialImport() async {
        guard credentialImportProgress?.isDone == false, !isImportingCredentials else { return }
        isImportingCredentials = true
        defer { isImportingCredentials = false }
        await continueCredentialImportUntilDone()
    }

    // The backend saves a batch per call. The finished import lists the vaults again, which also gives AutoFill the passkeys.
    private func continueCredentialImportUntilDone() async {
        guard let backend else { return }
        errorMessage = nil
        while isCredentialImportShown, let progress = credentialImportProgress, !progress.isDone {
            do {
                let nextProgress = try await runInBackground { try backend.continueImport() }
                guard isCredentialImportShown else { return }
                credentialImportProgress = nextProgress
            } catch {
                if isCredentialImportShown {
                    errorMessage = describeError(error)
                }
                return
            }
        }
        guard isCredentialImportShown, credentialImportProgress?.isDone == true else { return }
        await refreshAll()
    }

    /// closeCredentialImport is Cancel and Done: it drops the import in the backend. Items a cancelled import already
    /// saved stay, so the vaults are listed again.
    func closeCredentialImport() {
        guard isCredentialImportShown else { return }
        let isPartlySaved = credentialImportProgress.map { !$0.isDone } ?? false
        cancelBackendImport()
        clearCredentialImport()
        errorMessage = nil
        if isPartlySaved {
            Task { await refreshAll() }
        }
        handlePendingCredentialImport()
    }

    // A batch being saved holds the backend until it ends, so the import is dropped in the background.
    private func cancelBackendImport() {
        guard let backend else { return }
        Task { try? await runInBackground { backend.cancelImport() } }
    }

    private func clearCredentialImport() {
        isCredentialImportShown = false
        isReceivingCredentialImport = false
        credentialImportPreview = nil
        credentialImportProgress = nil
        isFileImport = false
    }

    func saveItem(vaultID: String, item: ItemDetail) async -> ItemDetail? {
        guard let savedItem = await perform({ try $0.saveItem(vaultID: vaultID, item: item) }) else { return nil }
        storeItemSummary(vaultID: vaultID, item: savedItem)
        await publishAllCredentialIdentity()
        discardEditor()
        return savedItem
    }

    /// Puts a saved item in its vault's list as a summary without secrets, as core/app lists items.
    private func storeItemSummary(vaultID: String, item savedItem: ItemDetail) {
        var allItem = allItemByVaultID[vaultID] ?? []
        var summary = savedItem
        summary.password = ""
        summary.notes = ""
        summary.allField = []
        summary.oneTimePassword = ""
        if let card = savedItem.card {
            var cardSummary = ItemCard()
            cardSummary.type = card.type
            cardSummary.brand = card.brand
            cardSummary.last4 = card.last4
            summary.card = cardSummary
        }
        if let identity = savedItem.identity {
            var identitySummary = ItemIdentity()
            identitySummary.firstName = identity.firstName
            identitySummary.middleName = identity.middleName
            identitySummary.lastName = identity.lastName
            identitySummary.email = identity.email
            // As core/app's list summary: search also finds an identity by its address.
            identitySummary.street = identity.street.split(separator: "\n", maxSplits: 1).first.map(String.init) ?? ""
            identitySummary.city = identity.city
            identitySummary.country = identity.country
            summary.identity = identitySummary
        }
        if let credential = savedItem.apiCredential {
            var credentialSummary = ItemAPICredential()
            credentialSummary.service = credential.service
            credentialSummary.keyID = credential.keyID
            credentialSummary.host = credential.host
            summary.apiCredential = credentialSummary
        }
        if let address = savedItem.address {
            // As core/app's list summary: the first line of the street, the city and the country.
            summary.address = ItemAddress(street: address.street.split(separator: "\n", maxSplits: 1).first.map(String.init) ?? "", city: address.city, country: address.country)
        }
        if let server = savedItem.server {
            // As core/app's list summary: the host and port.
            summary.server = ItemServer(host: server.host, port: server.port)
        }
        if let database = savedItem.database {
            // As core/app's list summary: never the connection string or options.
            summary.database = ItemDatabase(engine: database.engine, engineName: database.engineName, host: database.host, port: database.port, name: database.name)
        }
        if let license = savedItem.softwareLicense {
            // As core/app's list summary: never the license key, purchase date or download URL.
            summary.softwareLicense = ItemSoftwareLicense(product: license.product, version: license.version, licensedTo: license.licensedTo, email: license.email)
        }
        if let index = allItem.firstIndex(where: { $0.id == savedItem.id }) {
            allItem[index] = summary
        } else {
            allItem.append(summary)
        }
        allItemByVaultID[vaultID] = allItem
    }

    /// The item's history, newest first, without values.
    func loadItemVersions(vaultID: String, itemID: String, onFailure: ((String) -> Void)? = nil) async -> ItemVersionList? {
        await perform(isBusyShown: false, onFailure: onFailure) { try $0.listAllItemVersion(vaultID: vaultID, itemID: itemID) }
    }

    /// One version of the item with its values.
    func loadItemVersion(vaultID: String, itemID: String, revision: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        await perform(isBusyShown: false, onFailure: onFailure) { try $0.getItemVersion(vaultID: vaultID, itemID: itemID, revision: revision) }
    }

    /// Saves the version's values as the item's current version on all devices with access; the version it replaces stays
    /// in the history.
    func restoreItemVersion(vaultID: String, itemID: String, revision: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let restoredItem = await perform(onFailure: onFailure, { try $0.restoreItemVersion(vaultID: vaultID, itemID: itemID, revision: revision) }) else { return nil }
        storeItemSummary(vaultID: vaultID, item: restoredItem)
        await publishAllCredentialIdentity()
        showNotice("Version restored.")
        return restoredItem
    }

    @discardableResult
    func deleteItem(vaultID: String, itemID: String) async -> Bool {
        guard await perform({ try $0.deleteItem(vaultID: vaultID, itemID: itemID) }) != nil else { return false }
        allItemByVaultID[vaultID]?.removeAll { $0.id == itemID }
        allPasskey.removeAll { $0.vaultID == vaultID && $0.itemID == itemID }
        await publishAllCredentialIdentity()
        return true
    }

    /// The vault's items deleted in the last 30 days, the most recently deleted first; nil when they could not be loaded.
    func listAllTrashedItem(vaultID: String, onFailure: ((String) -> Void)? = nil) async -> [TrashedItem]? {
        await perform(isBusyShown: false, onFailure: onFailure) { try $0.listAllTrashedItem(vaultID: vaultID) }
    }

    /// Whether the user may restore the vault's recently deleted items: an owner or editor, as for adding items.
    func canRestoreItem(vaultID: String) -> Bool {
        guard let vault = findVault(vaultID: vaultID) else { return false }
        return Self.isWritableVault(vault) && !vault.readIssues.contains { $0.kind == "vault-key" }
    }

    /// Brings a recently deleted item back into its vault with its ID, so favorites and secret references find it again.
    func restoreItem(vaultID: String, itemID: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let restored = await perform(onFailure: onFailure, { try $0.restoreItem(vaultID: vaultID, itemID: itemID) }) else { return nil }
        await refreshAll()
        showNotice("Restored \(restored.title).")
        return restored
    }

    func moveDestinations(vaultID: String) -> [VaultSummary] {
        guard let source = findVault(vaultID: vaultID), Self.isWritableVault(source) else { return [] }
        return allVault.filter { $0.id != vaultID && Self.isWritableVault($0) }
    }

    func moveItem(vaultID: String, itemID: String, targetVaultID: String) async -> ItemDetail? {
        guard moveDestinations(vaultID: vaultID).contains(where: { $0.id == targetVaultID }) else {
            errorMessage = "Choose another writable vault."
            return nil
        }
        guard let moved = await perform({ try $0.moveItem(vaultID: vaultID, itemID: itemID, targetVaultID: targetVaultID) }) else { return nil }
        await refreshAll()
        showNotice("Item moved.")
        return moved
    }

    /// The brand, last four digits and warnings for a card being typed; nil when the backend cannot answer.
    func describeCard(number: String, expiry: String) async -> CardDescription? {
        guard let backend else { return nil }
        return try? await runInBackground { try backend.describeCard(number: number, expiry: expiry) }
    }

    func convertToSecureNote(vaultID: String, itemID: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let convertedItem = await perform(onFailure: onFailure, { try $0.convertToSecureNote(vaultID: vaultID, itemID: itemID) }) else { return nil }
        if let index = allItemByVaultID[vaultID]?.firstIndex(where: { $0.id == itemID }) {
            allItemByVaultID[vaultID]?[index].category = convertedItem.category
            allItemByVaultID[vaultID]?[index].revision = convertedItem.revision
            allItemByVaultID[vaultID]?[index].canConvertToSecureNote = false
        }
        showNotice("Converted to a secure note.")
        return convertedItem
    }

    func deletePasskey(vaultID: String, itemID: String, credentialID: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let updatedItem = await perform(onFailure: onFailure, { try $0.deletePasskey(vaultID: vaultID, itemID: itemID, credentialID: credentialID) }) else { return nil }
        if let index = allItemByVaultID[vaultID]?.firstIndex(where: { $0.id == itemID }) {
            allItemByVaultID[vaultID]?[index].allPasskey = updatedItem.allPasskey
        }
        allPasskey.removeAll { $0.credentialID == credentialID }
        await publishAllCredentialIdentity()
        showNotice("Passkey deleted.")
        return updatedItem
    }

    /// The directory the app copies picked files into before attaching them, and saves attachments into for Quick Look and
    /// the share sheet; every file in it is deleted once used, when Hisar locks, and at launch.
    static var attachmentDirectory: URL {
        FileManager.default.temporaryDirectory.appendingPathComponent("Attachments", isDirectory: true)
    }

    static func removeAllAttachmentFile() {
        try? FileManager.default.removeItem(at: attachmentDirectory)
    }

    /// A new directory of its own inside attachmentDirectory, readable only by the app (complete file protection).
    private static func createAttachmentDirectory() throws -> URL {
        let directory = attachmentDirectory.appendingPathComponent(UUID().uuidString, isDirectory: true)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true, attributes: [.protectionKey: FileProtectionType.complete])
        return directory
    }

    private func updateAttachments(vaultID: String, item updatedItem: ItemDetail) {
        if let index = allItemByVaultID[vaultID]?.firstIndex(where: { $0.id == updatedItem.id }) {
            allItemByVaultID[vaultID]?[index].allAttachment = updatedItem.allAttachment
            allItemByVaultID[vaultID]?[index].revision = updatedItem.revision
        }
    }

    /// Attaches a file the user picked in the document picker: a security-scoped URL, copied into the app's own temporary
    /// directory, attached, and deleted.
    func addAttachment(vaultID: String, itemID: String, pickedURL: URL, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        let isAccessing = pickedURL.startAccessingSecurityScopedResource()
        defer { if isAccessing { pickedURL.stopAccessingSecurityScopedResource() } }
        let name = pickedURL.lastPathComponent
        let size = (try? pickedURL.resourceValues(forKeys: [.fileSizeKey]).fileSize).map(Int64.init) ?? 0
        if size > ItemAttachment.maximumSize {
            onFailure?(Self.attachmentTooLargeMessage)
            return nil
        }
        let directory: URL
        let copy: URL
        do {
            directory = try Self.createAttachmentDirectory()
            copy = directory.appendingPathComponent("upload")
            try FileManager.default.copyItem(at: pickedURL, to: copy)
        } catch {
            onFailure?("Hisar could not read \(name).")
            return nil
        }
        defer { try? FileManager.default.removeItem(at: directory) }
        return await attach(vaultID: vaultID, itemID: itemID, fileURL: copy, name: name, onFailure: onFailure)
    }

    /// Attaches a photo from the photo picker, named as Photos names it.
    func addAttachment(vaultID: String, itemID: String, data: Data, name: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        if Int64(data.count) > ItemAttachment.maximumSize {
            onFailure?(Self.attachmentTooLargeMessage)
            return nil
        }
        let directory: URL
        let copy: URL
        do {
            directory = try Self.createAttachmentDirectory()
            copy = directory.appendingPathComponent("upload")
            try data.write(to: copy, options: .completeFileProtection)
        } catch {
            onFailure?("Hisar could not read the photo.")
            return nil
        }
        defer { try? FileManager.default.removeItem(at: directory) }
        return await attach(vaultID: vaultID, itemID: itemID, fileURL: copy, name: name, onFailure: onFailure)
    }

    static let attachmentTooLargeMessage = "This file is larger than 100 MB, the most an attachment can be."

    private func attach(vaultID: String, itemID: String, fileURL: URL, name: String, onFailure: ((String) -> Void)?) async -> ItemDetail? {
        defer { attachmentProgress = nil }
        guard let updatedItem = await perform(isBusyShown: false, onFailure: onFailure, { try $0.addAttachment(vaultID: vaultID, itemID: itemID, fileURL: fileURL, name: name) }) else { return nil }
        updateAttachments(vaultID: vaultID, item: updatedItem)
        showNotice("File attached.")
        return updatedItem
    }

    /// Downloads and verifies the attachment into a temporary file for Quick Look and the share sheet; the view calls
    /// discardAttachmentFile once it is closed.
    func prepareAttachmentFile(vaultID: String, itemID: String, attachmentID: String, onFailure: ((String) -> Void)? = nil) async -> URL? {
        defer { attachmentProgress = nil }
        guard let directory = try? Self.createAttachmentDirectory() else {
            onFailure?("Hisar could not prepare the file.")
            return nil
        }
        guard let fileURL = await perform(isBusyShown: false, onFailure: onFailure, { try $0.saveAttachment(vaultID: vaultID, itemID: itemID, attachmentID: attachmentID, directory: directory) }) else {
            try? FileManager.default.removeItem(at: directory)
            return nil
        }
        return fileURL
    }

    func discardAttachmentFile(_ fileURL: URL) {
        let directory = fileURL.deletingLastPathComponent()
        guard directory.deletingLastPathComponent().standardizedFileURL == Self.attachmentDirectory.standardizedFileURL else { return }
        try? FileManager.default.removeItem(at: directory)
    }

    func removeAttachment(vaultID: String, itemID: String, attachmentID: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let updatedItem = await perform(onFailure: onFailure, { try $0.removeAttachment(vaultID: vaultID, itemID: itemID, attachmentID: attachmentID) }) else { return nil }
        updateAttachments(vaultID: vaultID, item: updatedItem)
        showNotice("Attachment removed.")
        return updatedItem
    }

    func loadOneTimeCode(vaultID: String, itemID: String) async -> OneTimeCode? {
        guard let backend else { return nil }
        return try? await runInBackground { try backend.getOneTimeCode(vaultID: vaultID, itemID: itemID) }
    }

    func copyField(vaultID: String, itemID: String, fieldName: String, label: String, onFailure: ((String) -> Void)? = nil) async {
        guard await perform(isBusyShown: false, onFailure: onFailure, { try $0.copyField(vaultID: vaultID, itemID: itemID, fieldName: fieldName) }) != nil else { return }
        copyCount += 1
        showNotice("\(label) copied. It clears in 90 seconds.")
    }

    func copySecretReference(vaultID: String, itemID: String, fieldName: String, onFailure: ((String) -> Void)? = nil) async {
        guard let reference = await perform(isBusyShown: false, onFailure: onFailure, { try $0.copySecretReference(vaultID: vaultID, itemID: itemID, fieldName: fieldName) }) else { return }
        copyCount += 1
        showNotice("Copied \(reference).")
    }

    // Not secret, so it stays on the pasteboard and may reach other devices: support details and diagnostics.
    func copyPlainText(_ text: String, label: String) {
        UIPasteboard.general.string = text
        copyCount += 1
        showNotice("\(label) copied")
    }

    func copyText(_ text: String, label: String) {
        guard PasteboardClipboard().setText(text) else { return }
        copyCount += 1
        showNotice("\(label) copied. It clears in 90 seconds.")
    }

    @discardableResult
    func setAutoLock(seconds: Int) async -> Bool {
        guard let newStatus = await perform(isBusyShown: false, { try $0.setAutoLock(seconds: seconds) }) else { return false }
        applyStatus(newStatus)
        return true
    }

    func loadAllDevice() async -> [Device]? {
        await perform(isBusyShown: false) { try $0.listAllDevice() }
    }

    // MARK: SSH certificates (docs/docs/security/ssh-agent.md#ssh-certificates)

    /// Makes an SSH key a certificate authority with policy, or changes its policy, and returns the key.
    func setSSHCertificateAuthority(vaultID: String, key: ItemDetail, policy: SSHCertificatePolicy) async -> ItemDetail? {
        guard let saved = await perform({ try $0.setSSHCertificateAuthority(vaultID: vaultID, itemID: key.id, policy: policy) }) else { return nil }
        storeItemSummary(vaultID: vaultID, item: saved)
        showNotice(key.certificateAuthority == nil ? "This key is now a certificate authority." : "Policy saved.")
        return saved
    }

    /// Stops an SSH key issuing certificates; those it issued stay valid until they expire.
    func removeSSHCertificateAuthority(vaultID: String, itemID: String, onFailure: ((String) -> Void)? = nil) async -> ItemDetail? {
        guard let saved = await perform(onFailure: onFailure, { try $0.removeSSHCertificateAuthority(vaultID: vaultID, itemID: itemID) }) else { return nil }
        storeItemSummary(vaultID: vaultID, item: saved)
        showNotice("This key is no longer a certificate authority.")
        return saved
    }

    /// The certificate authorities of every vault the user can open, those they may issue with first.
    func loadAllSSHCertificateAuthority() async -> [SSHCertificateAuthoritySummary]? {
        await perform(isBusyShown: false) { try $0.listAllSSHCertificateAuthority() }
    }

    /// Issues a user certificate for an SSH key. Like editing an item, it is the user's own action in the unlocked app
    /// and asks nothing more; the sheet shows what the certificate will say before the tap.
    func issueSSHCertificate(_ issue: SSHCertificateIssue) async -> IssuedSSHCertificate? {
        guard let issued = await perform({ try $0.issueSSHCertificate(issue) }) else { return nil }
        if issued.isSaved { storeItemSummary(vaultID: issue.keyVaultID, item: issued.key) }
        showNotice("Certificate issued.")
        return issued
    }

    // MARK: Service accounts (docs/docs/security/service-accounts.md)

    func loadAllServiceAccount() async -> [ServiceAccount]? {
        await perform(isBusyShown: false) { try $0.listAllServiceAccount() }
    }

    /// Creates a service account and returns its token, which the screen shows once; Hisar never stores it.
    func createServiceAccount(name: String, lifetimeDays: Int, isApprovalRequired: Bool, vaultIDs: [String]) async -> CreatedServiceAccount? {
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return await perform {
            try $0.createServiceAccount(name: trimmedName, lifetimeDays: lifetimeDays, isApprovalRequired: isApprovalRequired, vaultIDs: vaultIDs)
        }
    }

    @discardableResult
    func grantServiceAccountVault(_ serviceAccount: ServiceAccount, vault: VaultSummary) async -> Bool {
        guard await perform({ try $0.grantServiceAccountVault(serviceAccountID: serviceAccount.id, vaultID: vault.id) }) != nil else { return false }
        showNotice("\(serviceAccount.name) can now read \(vault.name).")
        return true
    }

    @discardableResult
    func revokeServiceAccountVault(_ serviceAccount: ServiceAccount, vault: ServiceAccount.Vault) async -> Bool {
        guard let revocation = await perform({ try $0.revokeServiceAccountVault(serviceAccountID: serviceAccount.id, vaultID: vault.vaultID) }) else { return false }
        showNotice(["\(serviceAccount.name) can no longer read \(vault.vaultName).", revocation.sentence].filter { !$0.isEmpty }.joined(separator: " "))
        return true
    }

    @discardableResult
    func deleteServiceAccount(_ serviceAccount: ServiceAccount) async -> Bool {
        guard let revocation = await perform({ try $0.deleteServiceAccount(serviceAccountID: serviceAccount.id) }) else { return false }
        showNotice(["Deleted \(serviceAccount.name). Its token no longer works.", revocation.sentence].filter { !$0.isEmpty }.joined(separator: " "))
        return true
    }

    @discardableResult
    func requireServiceAccountApproval(_ serviceAccount: ServiceAccount) async -> Bool {
        guard await perform({ try $0.requireServiceAccountApproval(serviceAccountID: serviceAccount.id) }) != nil else { return false }
        showNotice("Every sign-in of \(serviceAccount.name) now waits for your approval.")
        return true
    }

    @discardableResult
    func revokeDevice(_ device: Device) async -> Bool {
        deviceOperationErrorMessage = nil
        errorMessage = nil
        guard await perform({ try $0.revokeDevice(deviceID: device.id) }) != nil else {
            deviceOperationErrorMessage = errorMessage
            errorMessage = nil
            return false
        }
        showNotice("\(device.name) is signed out.")
        return true
    }

    func exportEmergencyKit(password: String) async -> EmergencyKitExport? {
        let epoch = lifecycleEpoch
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("EmergencyKit-\(UUID().uuidString)", isDirectory: true)
        let result = await perform { try $0.exportEmergencyKit(password: password, directory: directory) }
        guard let result, epoch == lifecycleEpoch else {
            try? FileManager.default.removeItem(at: directory)
            return nil
        }
        return result
    }

    func removeEmergencyKit(_ export: EmergencyKitExport) {
        removeEmergencyKitFile(path: export.emergencyKitPath)
    }

    /// Exports and Emergency Kits, a pending recovery's included, live in the temporary folder only while their screen is
    /// open, and no screen outlives the process. Whatever a killed process left there is deleted at launch, before any
    /// account opens. The prefixes are those of the folders the exports and kits are written to.
    static func deleteLeftoverKitFiles(in directory: URL = FileManager.default.temporaryDirectory) {
        let allName = (try? FileManager.default.contentsOfDirectory(atPath: directory.path)) ?? []
        for name in allName where ["Export-", "EmergencyKit-", "PendingRecovery-"].contains(where: { name.hasPrefix($0) }) {
            try? FileManager.default.removeItem(at: directory.appendingPathComponent(name))
        }
    }

    func removeEmergencyKitFile(path: String) {
        guard !path.isEmpty else { return }
        try? FileManager.default.removeItem(at: URL(fileURLWithPath: path).deletingLastPathComponent())
    }

    func changeMasterPassword(currentPassword: String, newPassword: String) async -> CredentialChangeResult? {
        guard let result = await perform({ try $0.changeMasterPassword(currentPassword: currentPassword, newPassword: newPassword) }) else { return nil }
        if !result.pendingOperationId.isEmpty {
            refreshStatus()
            await refreshPendingRecovery()
            openPendingRecovery(operationID: result.pendingOperationId)
            var seen = Set<String>()
            let problems = (result.problems + [result.localError, result.keychainError]).filter { !$0.isEmpty && seen.insert($0).inserted }
            errorMessage = problems.isEmpty ? nil : problems.joined(separator: "\n")
            return result
        }
        applyStatus(result.status)
        let warning = result.localError.isEmpty ? "" : " \(result.localError)"
        showNotice("Master password changed. \(AccountLifecycleLogic.describeSignedOutDevices(result.signedOutDeviceCount))\(warning)")
        return result
    }

    func replaceSecretKey(password: String) async -> CredentialChangeResult? {
        let epoch = lifecycleEpoch
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("EmergencyKit-\(UUID().uuidString)", isDirectory: true)
        guard let result = await perform({ try $0.replaceSecretKey(password: password, directory: directory) }) else { return nil }
        guard epoch == lifecycleEpoch else {
            removeEmergencyKitFile(path: result.emergencyKitPath)
            await refreshPendingRecovery()
            return nil
        }
        if result.status.emergencyKit != nil {
            removeEmergencyKitFile(path: result.emergencyKitPath)
            applyStatus(result.status)
            await refreshPendingRecovery(isPresenting: false)
            openEmergencyKit()
            return result
        }
        if !result.pendingOperationId.isEmpty {
            removeEmergencyKitFile(path: result.emergencyKitPath)
            refreshStatus()
            await refreshPendingRecovery()
            openPendingRecovery(operationID: result.pendingOperationId)
            var seen = Set<String>()
            let problems = (result.problems + [result.localError, result.keychainError]).filter { !$0.isEmpty && seen.insert($0).inserted }
            errorMessage = problems.isEmpty ? nil : problems.joined(separator: "\n")
            return result
        }
        removeEmergencyKitFile(path: result.emergencyKitPath)
        applyStatus(result.status)
        return result
    }


    func loadAccountDeletionPreview() async -> AccountDeletionPreview? {
        await perform(isBusyShown: false) { try $0.previewAccountDeletion() }
    }

    @discardableResult
    func deleteAccount(password: String, email: String, planVersion: String) async -> Bool {
        guard let newStatus = await perform({ try $0.deleteAccountWithPlan(password: password, email: email, planVersion: planVersion) }) else {
            refreshStatus()
            return false
        }
        applyStatus(newStatus)
        await credentialIdentityStore.removeAllIdentity()
        onboardingStep = nil
        pendingSignInLink = nil
        showNotice("Your Hisar account was deleted.")
        return true
    }

    func dismissSignedOutReason() {
        guard let backend else { return }
        applyStatus(backend.dismissSignedOutReason())
    }

    // isPresenting false reloads the records for the recovery bar without covering the screen, as for a clean sign-up.
    func refreshPendingRecovery(isPresenting: Bool = true) async {
        guard let backend else { return }
        let records: [PendingRecovery]
        do {
            records = try await runInBackground { try backend.listPendingRecovery() }
        } catch {
            if errorMessage == nil { errorMessage = describeError(error) }
            return
        }
        let hadNone = allPendingRecovery.isEmpty
        let attention = records.filter { $0.operationId != status.emergencyKit?.operationId }
        allPendingRecovery = attention
        let validSelection = selectedPendingRecoveryID.flatMap { id in attention.contains { $0.operationId == id } ? id : nil }
        selectPendingRecovery(validSelection ?? (attention.count == 1 ? attention[0].operationId : nil))
        if attention.isEmpty { closePendingRecovery() }
        else if hadNone && isPresenting && onboardingStep == nil { isPendingRecoveryShown = true }
    }

    func selectPendingRecovery(_ operationID: String?) {
        guard selectedPendingRecoveryID != operationID else { return }
        clearPendingRecoveryExport()
        selectedPendingRecoveryID = operationID
    }

    func openPendingRecovery(operationID: String? = nil) {
        if let operationID, allPendingRecovery.contains(where: { $0.operationId == operationID }) {
            selectPendingRecovery(operationID)
        } else if allPendingRecovery.count == 1 {
            selectPendingRecovery(allPendingRecovery[0].operationId)
        }
        isPendingRecoveryShown = !allPendingRecovery.isEmpty
    }

    func clearPendingRecoveryExport() {
        pendingDeliveryGeneration += 1
        if let export = pendingRecoveryExport { removeEmergencyKitFile(path: export.path) }
        pendingRecoveryExport = nil
    }

    func closePendingRecovery() {
        clearPendingRecoveryExport()
        isPendingRecoveryShown = false
    }

    @discardableResult
    func resumePendingRecovery(operationID: String, password: String, secretKey: String = "", priorSecretKey: String = "") async -> Bool {
        let epoch = lifecycleEpoch
        let result = await perform {
            if secretKey.isEmpty { return try $0.resumePendingRecovery(operationID: operationID, password: password) }
            return try $0.resumePendingRecoveryWithSecretKey(
                operationID: operationID, password: password,
                secretKey: VaultLogic.formatSecretKey(secretKey), priorSecretKey: VaultLogic.formatSecretKey(priorSecretKey)
            )
        }
        guard let result, epoch == lifecycleEpoch else {
            let recoveryError = errorMessage
            await refreshPendingRecovery()
            if let recoveryError { errorMessage = recoveryError }
            return false
        }
        refreshStatus()
        if status.isUnlocked { await refreshAll() }
        await refreshPendingRecovery()
        if status.emergencyKit?.operationId == operationID { openEmergencyKit() }
        if !result.problems.isEmpty { errorMessage = result.problems.joined(separator: "\n") }
        return result.setupState == "delivery-pending"
    }

    @discardableResult
    func discardPreparedRecovery(operationID: String, password: String) async -> Bool {
        guard await perform({ try $0.discardPreparedRecovery(operationID: operationID, password: password) }) != nil else { return false }
        clearPendingRecoveryExport()
        await refreshPendingRecovery()
        return true
    }

    @discardableResult
    func exportPendingRecoveryKit(operationID: String, password: String) async -> Bool {
        selectPendingRecovery(operationID)
        clearPendingRecoveryExport()
        let epoch = lifecycleEpoch
        let generation = pendingDeliveryGeneration
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("PendingRecovery-\(UUID().uuidString)", isDirectory: true)
        let result = await perform { try $0.exportPendingRecoveryEmergencyKit(operationID: operationID, password: password, directory: directory) }
        guard let result, epoch == lifecycleEpoch, generation == pendingDeliveryGeneration else {
            try? FileManager.default.removeItem(at: directory)
            // A lock, sign-out or account switch hides the Secret Key; a newer export, another record or closing the
            // screen is the user's own choice and needs no word.
            if result != nil && epoch != lifecycleEpoch {
                errorMessage = "Hisar locked, signed out or switched accounts while it prepared the Emergency Kit. Prepare it again."
            }
            return false
        }
        pendingRecoveryExport = result
        await refreshPendingRecovery()
        return true
    }

    func recordPendingKitDelivery(method: String?, path: String) async {
        guard let method, let export = pendingRecoveryExport, export.path == path, let exportID = export.exportId else { return }
        let epoch = lifecycleEpoch
        guard await perform({ try $0.recordPendingRecoveryEmergencyKitDelivery(exportID: exportID, method: method) }) != nil,
              epoch == lifecycleEpoch else { return }
        await refreshPendingRecovery(isPresenting: false)
    }

    @discardableResult
    func acknowledgePendingRecovery(operationID: String, password: String) async -> Bool {
        let epoch = lifecycleEpoch
        guard await perform({ try $0.acknowledgePendingRecovery(operationID: operationID, password: password) }) != nil else { return false }
        guard epoch == lifecycleEpoch else { return false }
        clearPendingRecoveryExport()
        await refreshPendingRecovery()
        return !allPendingRecovery.contains { $0.operationId == operationID }
    }

    // setTheme shows the theme at once and goes back to the one in use when it cannot be saved.
    func setTheme(_ newTheme: VaultTheme) async {
        let previousTheme = theme
        theme = newTheme
        guard let savedTheme = await perform(isBusyShown: false, { try $0.setTheme(newTheme) }) else {
            theme = previousTheme
            return
        }
        theme = savedTheme
    }

    /// loadWebsiteIcon asks the backend once per domain for the icon of a login's website; tiles read websiteIconByDomain.
    func loadWebsiteIcon(url: String) {
        guard isWebsiteIconsEnabled, let backend, let domain = Self.getWebsiteIconDomain(url),
              websiteIconByDomain[domain] == nil, websiteIconTaskByDomain[domain] == nil else { return }
        websiteIconTaskByDomain[domain] = Task { [weak self] in
            let icon = try? await runInBackground { try backend.getWebsiteIcon(url: url) }
            guard let self, !Task.isCancelled else { return }
            if let icon {
                self.websiteIconByDomain[domain] = icon
            }
        }
    }

    func getWebsiteIcon(url: String) -> Data? {
        Self.getWebsiteIconDomain(url).flatMap { websiteIconByDomain[$0] }
    }

    nonisolated static func getWebsiteIconDomain(_ url: String) -> String? {
        guard let components = URLComponents(string: url.trimmingCharacters(in: .whitespaces)), components.scheme?.lowercased() == "https",
              let host = components.host?.lowercased(), !host.isEmpty else { return nil }
        return host
    }

    private func forgetWebsiteIcons() {
        websiteIconTaskByDomain.values.forEach { $0.cancel() }
        websiteIconTaskByDomain = [:]
        websiteIconByDomain = [:]
    }

    func setWebsiteIconsEnabled(_ isEnabled: Bool) async {
        guard await perform(isBusyShown: false, { try $0.setWebsiteIconsEnabled(isEnabled) }) != nil else { return }
        isWebsiteIconsEnabled = isEnabled
        forgetWebsiteIcons()
    }

    static let unreadablePhotoMessage = "Hisar can't read this photo. Choose another one."

    func prepareItemIcon(_ photo: Data) async throws -> Data {
        guard let upload = Self.convertPhotoForIcon(photo) else {
            throw BackendError(message: Self.unreadablePhotoMessage)
        }
        guard let backend else { throw BackendError(message: "Hisar is not ready. Try again.") }
        return try await runInBackground { try backend.prepareItemIcon(upload) }
    }

    /// convertPhotoForIcon decodes any image UIKit reads, applies its orientation, scales it down to maxSide and encodes
    /// it as PNG when it has transparency, else as JPEG. It returns nil for data that is no image.
    nonisolated static func convertPhotoForIcon(_ photo: Data, maxSide: CGFloat = 512) -> Data? {
        guard let image = UIImage(data: photo), image.size.width > 0, image.size.height > 0 else { return nil }
        let scale = min(1, maxSide / max(image.size.width, image.size.height))
        let size = CGSize(width: max(1, (image.size.width * scale).rounded()), height: max(1, (image.size.height * scale).rounded()))
        let alphaInfo = image.cgImage?.alphaInfo
        let hasAlpha = [.first, .last, .premultipliedFirst, .premultipliedLast].contains(alphaInfo)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = !hasAlpha
        let resized = UIGraphicsImageRenderer(size: size, format: format).image { _ in
            image.draw(in: CGRect(origin: .zero, size: size))
        }
        return hasAlpha ? resized.pngData() : resized.jpegData(compressionQuality: 0.9)
    }

    @discardableResult
    func setExactHostMatch(_ isExact: Bool) async -> Bool {
        guard await perform(isBusyShown: false, { try $0.setExactHostMatch(isExact) }) != nil else { return false }
        isExactHostMatch = isExact
        return true
    }

    func setMacApprovalAllowed(_ isAllowed: Bool) async -> Bool {
        macApprovalErrorMessage = nil
        errorMessage = nil
        guard await perform(isBusyShown: false, { try $0.setMacApprovalAllowed(isAllowed) }) != nil else {
            macApprovalErrorMessage = errorMessage
            errorMessage = nil
            return false
        }
        isMacApprovalAllowed = isAllowed
        if isAllowed {
            await refreshPendingApproval()
        } else {
            for approval in allPendingApproval {
                allFinishedApprovalID.insert(approval.requestID)
            }
            allPendingApproval = []
            approvalListState = .unchecked
            approvalRememberChoices = [:]
            allAnnouncedApproval = []
            shownApprovalList = startedApprovalListCount
            presentedApproval = nil
            liveActivities.endAll()
        }
        return true
    }

    func refreshReceivedInvitationCount() async {
        guard let invitations = await perform(isBusyShown: false, { try $0.listAllShareInvitation() }) else { return }
        applyShareInvitations(invitations)
        guard let backend, let organizations = try? await runInBackground({ try backend.listAllOrganization() }), status.isUnlocked else { return }
        applyOrganizations(organizations)
    }

    func generatePassword(length: Int, isDigitIncluded: Bool, isSymbolIncluded: Bool) async -> String? {
        await perform(isBusyShown: false) { try $0.generatePassword(length: length, isDigitIncluded: isDigitIncluded, isSymbolIncluded: isSymbolIncluded) }
    }

    func generatePassphrase(wordCount: Int, separator: PassphraseSeparator, isCapitalized: Bool, isNumberIncluded: Bool) async -> GeneratedPassphrase? {
        await perform(isBusyShown: false) { try $0.generatePassphrase(wordCount: wordCount, separator: separator.rawValue, isCapitalized: isCapitalized, isNumberIncluded: isNumberIncluded) }
    }

    /// core/item's rating of a password for the strength meter, or the empty rating without a backend.
    func ratePassword(_ password: String) async -> PasswordStrength {
        guard let backend, let strength = try? await runInBackground({ try backend.ratePassword(password) }) else { return PasswordStrength() }
        return strength
    }

    /// core/item's rule for a new master password; a password it could not rate counts as refused.
    func checkMasterPassword(_ password: String) async -> MasterPasswordFeedback {
        guard let backend, let feedback = try? await runInBackground({ try backend.checkMasterPassword(password) }) else {
            return MasterPasswordFeedback(isBlocking: true)
        }
        return feedback
    }

    // Phone approvals: the Mac's open requests, listed while unlocked and in the foreground.
    func handleApprovalEvent(name: String, requestID: String) {
        switch name {
        case PhoneApproval.eventRequested:
            guard isInForeground else { return }
            // Recorded now, not in the listing's task: a sheet the user closes before that task runs must still cancel it.
            recordAnnouncedApproval(requestID: requestID)
            Task { await refreshPendingApproval() }
        case PhoneApproval.eventAnswered, PhoneApproval.eventResolved:
            removeApproval(requestID: requestID)
        default:
            break
        }
    }

    // refreshPendingApproval lists the open requests. announcedRequestID is a request the Mac announced: the first listing
    // that shows it, this one or a newer one that overtakes it, opens its sheet when none is open.
    func refreshPendingApproval(announcedRequestID: String? = nil) async {
        if let announcedRequestID {
            recordAnnouncedApproval(requestID: announcedRequestID)
        }
        guard status.isUnlocked, isInForeground, isMacApprovalAllowed, let backend else { return }
        startedApprovalListCount += 1
        let approvalList = startedApprovalListCount
        if allPendingApproval.isEmpty, approvalListState != .loaded { approvalListState = .loading }
        let allApproval: [PhoneApproval]
        do {
            allApproval = try await runInBackground { try backend.listAllPendingApproval() }
        } catch {
            guard status.isUnlocked, approvalList > shownApprovalList else { return }
            shownApprovalList = approvalList
            approvalListState = .failed
            return
        }
        // Listings run at once and can finish out of order: a poll that started before a request's own listing must not
        // take that request back off the list and close its sheet.
        guard status.isUnlocked, approvalList > shownApprovalList else { return }
        shownApprovalList = approvalList
        if approvalListState != .loaded { approvalListState = .loaded }
        let now = getCurrentDate()
        removeAllExpiredApproval()
        let allOpenApproval = allApproval.filter { !allFinishedApprovalID.contains($0.requestID) && !$0.isExpired(at: now) }
        // Assigning publishes even an equal list, and the poll would then redraw every screen every 15 seconds. A switch
        // whose tap ends during that redraw ignores the tap.
        if allOpenApproval != allPendingApproval {
            allPendingApproval = allOpenApproval
            approvalRememberChoices = approvalRememberChoices.filter { requestID, _ in allOpenApproval.contains { $0.requestID == requestID } }
        }
        openAnnouncedApproval(listedIn: approvalList)
        closeSheetOfFinishedApproval()
        startApprovalExpiryCheck()
        await liveActivities.sync(allPending: allPendingApproval)
        await performLiveActivityAction()
    }

    // Live Activities: Approve opens the request's sheet and Deny denies it, once Hisar is unlocked and has listed it.

    /// openApprovalLink handles hisar://approval/<request ID>, a Live Activity's Approve: the Approvals tab with that
    /// request's sheet, where Face ID approves it as always. A locked Hisar shows it after the unlock.
    func openApprovalLink(requestID: String) {
        pendingLiveActivityAction = LiveActivityAction(requestID: requestID, kind: .review)
        guard status.isUnlocked else { return }
        Task { await refreshPendingApproval() }
    }

    /// denyFromLiveActivity is a Live Activity's Deny. A denial needs no Face ID but is signed with the account's key:
    /// while Hisar is unlocked it denies at once, even from the background; a locked Hisar denies after the next unlock.
    func denyFromLiveActivity(requestID: String) async -> ApprovalActivityActions.DenyOutcome {
        guard status.isUnlocked, let backend else {
            pendingLiveActivityAction = LiveActivityAction(requestID: requestID, kind: .deny)
            return .needsApp
        }
        do {
            try await runInBackground { try backend.denyApproval(requestID: requestID) }
        } catch {
            guard Self.classifyApprovalError(describeError(error)) == .gone else {
                pendingLiveActivityAction = LiveActivityAction(requestID: requestID, kind: .deny)
                return .needsApp
            }
        }
        removeApproval(requestID: requestID)
        liveActivities.end(requestID: requestID)
        return .denied
    }

    /// takeLiveActivityDeny takes a Deny that came before the model started.
    func takeLiveActivityDeny(requestID: String) {
        pendingLiveActivityAction = LiveActivityAction(requestID: requestID, kind: .deny)
    }

    private func performLiveActivityAction() async {
        guard let action = pendingLiveActivityAction, status.isUnlocked, approvalListState == .loaded else { return }
        pendingLiveActivityAction = nil
        guard let approval = allPendingApproval.first(where: { $0.requestID == action.requestID }) else {
            liveActivities.end(requestID: action.requestID)
            showNotice("The request is no longer waiting")
            return
        }
        switch action.kind {
        case .review:
            selectedTab = .approvals
            presentApproval(approval)
        case .deny:
            await deny(approval)
        }
    }

    private func recordAnnouncedApproval(requestID: String) {
        guard status.isUnlocked, isInForeground, isMacApprovalAllowed else { return }
        allAnnouncedApproval.append(AnnouncedApproval(requestID: requestID, listedAfter: startedApprovalListCount))
    }

    // Opens the first announced request this listing shows, when no sheet is open. A request this listing reflects leaves
    // the queue: it opened, it is listed while another sheet is open (as one that arrived during that sheet always was),
    // or the listing started after its announcement and lacks it, so it was answered, withdrawn or expired.
    private func openAnnouncedApproval(listedIn approvalList: UInt64) {
        for announced in allAnnouncedApproval where approvalList > announced.listedAfter || allPendingApproval.contains(where: { $0.requestID == announced.requestID }) {
            allAnnouncedApproval.removeAll { $0.requestID == announced.requestID }
            if presentedApproval == nil, let approval = allPendingApproval.first(where: { $0.requestID == announced.requestID }) {
                presentApproval(approval)
            }
        }
    }

    func reviewApproval(_ approval: PhoneApproval) {
        guard allPendingApproval.contains(where: { $0.requestID == approval.requestID }) else { return }
        presentApproval(approval)
    }

    // The user closed the sheet: requests announced before that do not open one now; a request announced later still does.
    func closeApprovalSheet() {
        guard !isAnsweringApproval else { return }
        presentedApproval = nil
        allAnnouncedApproval = []
    }

    private func presentApproval(_ approval: PhoneApproval) {
        if presentedApproval?.requestID != approval.requestID {
            isApprovalPasswordRequired = !status.biometricAvailable
            approvalErrorMessage = nil
        }
        presentedApproval = approval
    }

    private func closeSheetOfFinishedApproval() {
        guard let presentedApproval, !allPendingApproval.contains(where: { $0.requestID == presentedApproval.requestID }) else { return }
        self.presentedApproval = nil
        isAnsweringApproval = false
        isApprovalPasswordRequired = false
        approvalErrorMessage = nil
    }

    private func removeApproval(requestID: String) {
        liveActivities.end(requestID: requestID)
        allFinishedApprovalID.insert(requestID)
        approvalRememberChoices.removeValue(forKey: requestID)
        allPendingApproval.removeAll { $0.requestID == requestID }
        allAnnouncedApproval.removeAll { $0.requestID == requestID }
        closeSheetOfFinishedApproval()
    }

    func removeAllExpiredApproval() {
        let now = getCurrentDate()
        for approval in allPendingApproval where approval.isExpired(at: now) {
            if presentedApproval?.requestID == approval.requestID {
                showNotice("This request expired. Start it again on your Mac if you still need it.")
            }
            removeApproval(requestID: approval.requestID)
        }
    }

    private func startApprovalExpiryCheck() {
        guard !allPendingApproval.isEmpty, approvalExpiryTask == nil else { return }
        approvalExpiryTask = Task { [weak self] in
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                guard let self, !Task.isCancelled else { return }
                self.removeAllExpiredApproval()
                if self.allPendingApproval.isEmpty {
                    self.approvalExpiryTask = nil
                    return
                }
            }
        }
    }

    // The event stream can miss requests on a phone (suspension, a dead connection), so the open requests are also polled.
    private func startApprovalPolling() {
        guard approvalPollTask == nil else { return }
        approvalPollTask = Task { [weak self] in
            while !Task.isCancelled, self != nil {
                await self?.refreshPendingApproval()
                try? await Task.sleep(nanoseconds: UInt64(Self.approvalPollInterval * 1_000_000_000))
            }
        }
    }

    private func stopApprovalPolling() {
        approvalPollTask?.cancel()
        approvalPollTask = nil
    }

    private func clearAllApproval() {
        stopApprovalPolling()
        approvalExpiryTask?.cancel()
        approvalExpiryTask = nil
        allPendingApproval = []
        approvalListState = .unchecked
        approvalRememberChoices = [:]
        allAnnouncedApproval = []
        // A listing still running started before the clear and must not bring the requests back.
        shownApprovalList = startedApprovalListCount
        presentedApproval = nil
        isAnsweringApproval = false
        isApprovalPasswordRequired = false
        approvalErrorMessage = nil
    }

    func rememberChoice(for approval: PhoneApproval) -> Bool {
        approval.resolveRememberChoice(approvalRememberChoices[approval.requestID])
    }

    func setRememberChoice(_ isRemembered: Bool, for approval: PhoneApproval) {
        approvalRememberChoices[approval.requestID] = approval.isRememberable && isRemembered
    }

    func approvePendingApproval(isRemembered: Bool) async {
        guard let approval = presentedApproval else { return }
        await approve(approval, isRemembered: isRemembered)
    }

    func approvePendingApproval(password: String, isRemembered: Bool? = nil) async {
        guard let approval = presentedApproval else { return }
        if let isRemembered { setRememberChoice(isRemembered, for: approval) }
        let isApprovalRemembered = rememberChoice(for: approval)
        await answerApproval(approval, successMessage: "Approved on your Mac") { backend, requestID in
            try backend.approveApprovalWithPassword(requestID: requestID, password: password, isRemembered: isApprovalRemembered)
        }
    }

    /// approvePendingApprovalWithSecurityKey confirms with an added security key instead of Face ID (docs/docs/security/accounts.md#approving-with-a-security-key).
    func approvePendingApprovalWithSecurityKey(isRemembered: Bool? = nil) async {
        guard let approval = presentedApproval, status.securityKeyApprovalReady else { return }
        if let isRemembered { setRememberChoice(isRemembered, for: approval) }
        let isApprovalRemembered = rememberChoice(for: approval)
        await answerApproval(approval, successMessage: "Approved on your Mac") { backend, requestID in
            try backend.approveApprovalWithSecurityKey(requestID: requestID, isRemembered: isApprovalRemembered)
        }
    }

    func denyPendingApproval() async {
        guard let approval = presentedApproval else { return }
        await deny(approval)
    }

    func approve(_ approval: PhoneApproval, isRemembered: Bool? = nil) async {
        if let isRemembered { setRememberChoice(isRemembered, for: approval) }
        let isApprovalRemembered = rememberChoice(for: approval)
        if !status.biometricAvailable {
            presentApproval(approval)
            isApprovalPasswordRequired = true
            return
        }
        await answerApproval(approval, successMessage: "Approved on your Mac") { backend, requestID in
            try backend.approveApproval(requestID: requestID, isRemembered: isApprovalRemembered)
        }
    }

    func deny(_ approval: PhoneApproval) async {
        await answerApproval(approval, successMessage: "Denied on your Mac") { backend, requestID in
            try backend.denyApproval(requestID: requestID)
        }
    }

    private func answerApproval(_ approval: PhoneApproval, successMessage: String, _ operation: @escaping (VaultBackend, String) throws -> Void) async {
        guard let backend, !isAnsweringApproval else { return }
        isAnsweringApproval = true
        if presentedApproval?.requestID == approval.requestID {
            approvalErrorMessage = nil
        }
        defer { isAnsweringApproval = false }
        do {
            try await runInBackground { try operation(backend, approval.requestID) }
            removeApproval(requestID: approval.requestID)
            showNotice(successMessage)
        } catch {
            let message = describeError(error)
            switch Self.classifyApprovalError(message) {
            case .gone:
                removeApproval(requestID: approval.requestID)
                showNotice("The request is no longer waiting")
            case .needsPassword:
                presentApproval(approval)
                isApprovalPasswordRequired = true
            case .cancelled:
                break
            case .other:
                presentApproval(approval)
                approvalErrorMessage = message
            }
        }
    }

    enum ApprovalErrorKind {
        case gone
        case needsPassword
        case cancelled
        case other
    }

    static func classifyApprovalError(_ message: String) -> ApprovalErrorKind {
        let lowercased = message.lowercased()
        if lowercased.contains("no longer waiting") {
            return .gone
        }
        if lowercased.contains("was cancelled") {
            return .cancelled
        }
        if lowercased.contains("master password") && !lowercased.contains("incorrect") {
            return .needsPassword
        }
        return .other
    }
}
