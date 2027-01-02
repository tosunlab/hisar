import { nextTick, reactive, watch } from "vue";
import {
  type AccountDeletionPreview,
  type AgentGrant,
  type AgentHost,
  type AgentSession,
  type AgentSignIn,
  type AttachmentProgress,
  type AttachmentsDropped,
  type CredentialChangeResult,
  type PendingRecoverySummary,
  api,
  getErrorMessage,
  type BrowserPairingRequest,
  type BrowserStatus,
  type CommandLineStatus,
  type Device,
  type LauncherApp,
  type Organization,
  type OrganizationInvitation,
  type OrganizationMember,
  type OrganizationRole,
  type Organizations,
  type OrganizationSummary,
  type Person,
  type SentOrganizationInvitation,
  type Team,
  type TeamMember,
  type TeamVault,
  type ReceivedShareInvitation,
  type SentShareInvitation,
  type ShareAwaitingUnlock,
  type ShareInvitations,
  type ShareLink,
  type TrashedItem,
  type ShareLinkField,
  type ShareLinkRequest,
  type ImportFormat,
  type ImportPreview,
  type ImportProgress,
  type InviteLink,
  type ItemDetail,
  type ItemLocation,
  type ItemVersionList,
  type MainWindowAction,
  type SSHAgentStatus,
  type SSHKeyType,
  type SecurityKeySSHKeyType,
  type CreateSecurityKeySSHKeyRequest,
  type IssuedSSHCertificate,
  type SSHCertificateAuthoritySummary,
  type SSHCertificateIssue,
  type SSHCertificatePolicy,
  type SignUpResult,
  type Status,
  type UpdateRequirement,
  type UpdateStatus,
  type VaultMember,
  type VaultRole,
  type VaultSummary,
  type VaultActions,
  type RemovedVaultNotice,
  type VaultDeletionRequest,
  type ExportRequest,
  type ExportResult,
  type FavoriteItem,
  type WaitingVaultKeys,
} from "./api";
import { isSettingsSectionID, saveSelectedSectionID } from "./settingsSections";
import { allAddressKey, biometricUnlockOffNotice, biometricUnlockOnNotice, describeAgentSession, formatDatabaseLocation, formatFullName, formatRoleWithArticle, formatServerAddress, isApplicationCommand } from "./util";
import { forgetWebsiteIcons } from "./websiteicons";
import { closePasswordHealth, forgetPasswordHealth } from "./passwordHealth";

export type EditorMode = "view" | "edit" | "create" | "create-secure-note" | "create-credit-card" | "create-identity" | "create-api-credential" | "create-address" | "create-software-license" | "create-server" | "create-database" | "create-ssh-key";
export type ImportStep = "choose" | "passphrase" | "preview" | "saving" | "done";

export interface SSHCreationDraft {
  mode: "generate" | "import" | "security-key";
  title: string;
  keyType: SSHKeyType;
  securityKeyType?: SecurityKeySSHKeyType;
  isSecurityKeyResident?: boolean;
  isSecurityKeyPINRequired?: boolean;
  privateKeyText: string;
  passphrase: string;
}

// EditorDraft is what the item editor holds so far: kept across a lock, and compared with the item it started from.
export interface EditorDraft {
  mode: EditorMode;
  vaultID: string;
  itemID: string;
  item: ItemDetail;
  urlText: string;
  isDirty: boolean;
  sshKey?: SSHCreationDraft;
}

export interface DiscardDraftPrompt {
  title: string;
  answer: (isDiscarded: boolean) => void;
}

export interface ShareLinkDialog {
  mode: "item" | "text";
  vaultID: string;
  itemID: string;
  title: string;
  allField: ShareLinkField[];
}

export type VaultDialogMode = "rename" | "delete" | "leave" | "blocked";

// VaultDialog: blockedReason explains why the chosen action is not possible, in the "blocked" mode.
export interface VaultDialog {
  mode: VaultDialogMode;
  requestedAction: Exclude<VaultDialogMode, "blocked">;
  actions: VaultActions;
  blockedReason: string;
}

export interface ItemReference extends FavoriteItem {
  vaultRole: VaultSummary["role"];
}

// OrganizationAlert: title names the refused action, message is the server's sentence.
export interface OrganizationAlert {
  title: string;
  message: string;
}

export const store = reactive({
  status: {
    state: "signed-out",
    server: "",
    email: "",
    name: "",
    biometricAvailable: false,
    biometricEnabled: false,
    biometricReady: false,
    securityKeyAvailable: false,
    securityKeyCount: 0,
    securityKeyReady: false,
    isOffline: false,
    autoLockSeconds: 600,
    updateRequired: null,
  } as Status,
  allVault: [] as VaultSummary[],
  listVaultID: "",
  selectedVaultID: "",
  allItem: [] as ItemDetail[],
  selectedItem: null as ItemDetail | null,
  isCommitSigningSetupOpen: false,
  commitSigningItemID: "",
  // allFavorite holds the user's starred items of every vault; isFavoritesSelected shows them in the list instead of a vault.
  allFavorite: [] as FavoriteItem[],
  isFavoritesSelected: false,
  allItemReference: [] as ItemReference[],
  isAllItemsSelected: false,
  allItemsError: "",
  isLoadingAllItems: false,
  editorMode: "view" as EditorMode,
  editorDraft: null as EditorDraft | null,
  discardDraftPrompt: null as DiscardDraftPrompt | null,
  searchQuery: "",
  // selectedTag narrows the list to the items carrying it; "" shows every item.
  selectedTag: "",
  onboardingStep: "" as "" | "kit" | "biometric",
  interruptedKitOperationID: "",
  biometricResetReminder: null as { server: string; email: string } | null,
  pendingRecovery: [] as PendingRecoverySummary[],
  isRecoveryOpen: false,
  recoveryEpoch: 0,
  recoveryPasswordRejected: false,
  recoveryFactor: null as { operationId: string; secretKey: string } | null,
  pendingInvite: null as InviteLink | null,
  errorMessage: "",
  noticeMessage: "",
  // attachmentProgress is the attachment upload or download in progress, for the item's progress bar.
  attachmentProgress: null as AttachmentProgress | null,
  // savedAttachment is the last attachment saved, which the item offers to show in Finder.
  savedAttachment: null as { attachmentID: string; path: string } | null,
  // noticeKind is "error" for a failed copy, whose sentence shows where the copy was asked for.
  noticeKind: "done" as "done" | "error",
  // noticeAction is the notice's one button, such as Undo after a delete; null when it has none.
  noticeAction: null as { label: string; run: () => void } | null,
  isBusy: false,
  isSettingsOpen: false,
  sshAgentStatus: null as SSHAgentStatus | null,
  sshAgentErrorMessage: "",
  isSharingOpen: false,
  sharingErrors: {} as Record<string, string>,
  // isCreatingVault shows the new-vault form under the vault list.
  isCreatingVault: false,
  allVaultMember: [] as VaultMember[],
  allPerson: [] as Person[],
  shareInvitations: { received: [], sent: [], completionError: "" } as ShareInvitations,
  allShareAwaitingUnlock: [] as ShareAwaitingUnlock[],
  allDevice: [] as Device[],
  browserPairing: null as BrowserPairingRequest | null,
  browserStatus: null as BrowserStatus | null,
  updateStatus: null as UpdateStatus | null,
  commandLineStatus: null as CommandLineStatus | null,
  commandLineErrorMessage: "",
  allLauncherApp: [] as LauncherApp[],
  allAgentVaultID: [] as string[],
  allAgentSession: [] as AgentSession[],
  allAgentHost: [] as AgentHost[],
  allAgentGrant: [] as AgentGrant[],
  agentSignIn: { isAvailable: false, isEnabled: false, hasAccessibility: false } as AgentSignIn,
  agentErrors: { vaults: "", signIn: "", grants: "", sessions: "", hosts: "", alwaysWhileLocked: "" },
  alwaysAgentAccessWhileLocked: { isAvailable: false, isEnabled: false },
  isImportOpen: false,
  importStep: "choose" as ImportStep,
  allImportFormat: [] as ImportFormat[],
  importPreview: null as ImportPreview | null,
  importProgress: null as ImportProgress | null,
  isImportFileDeleted: false,
  allShareLink: [] as ShareLink[],
  isShareLinksOpen: false,
  // recentlyDeletedVaultID is the vault whose Recently deleted panel is open, "" when none is.
  recentlyDeletedVaultID: "",
  allTrashedItem: [] as TrashedItem[],
  shareLinkDialog: null as ShareLinkDialog | null,
  vaultDialog: null as VaultDialog | null,
  itemDetailDialog: null as "move" | "delete" | "history" | null,
  allRemovedVaultNotice: [] as RemovedVaultNotice[],
  organizations: { organizations: [], invitations: [] } as Organizations,
  // organizationByID holds the organizations this window opened: in Settings, an organization vault's sharing panel and Where.
  organizationByID: {} as Record<string, Organization>,
  // selectedOrganizationID is the organization Settings → Organizations shows; "" shows the list.
  selectedOrganizationID: "",
  organizationsErrorMessage: "",
  waitingVaultKeys: { waiting: [], deliveryError: "", rotationError: "" } as WaitingVaultKeys,
  // organizationAlert is a refused organization change: the action and the server's sentence.
  organizationAlert: null as OrganizationAlert | null,
});

export function countPendingInvitations(sectionID: string): number {
  if (sectionID === "people") {
    return store.shareInvitations.received.length + store.shareInvitations.sent.filter((invitation) => invitation.state === "accepted" && invitation.requiresConfirmation).length;
  }
  return sectionID === "organizations" ? store.organizations.invitations.length : 0;
}

let noticeTimer: ReturnType<typeof setTimeout> | undefined;
let navigationVersion = 0;

// showNotice shows a short sentence at the bottom of the window. A notice with an action, such as Undo, stays long
// enough to reach its button.
export function showNotice(message: string, kind: "done" | "error" = "done", action: { label: string; run: () => void } | null = null): void {
  store.noticeMessage = message;
  store.noticeKind = kind;
  store.noticeAction = action;
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    store.noticeMessage = "";
    store.noticeAction = null;
  }, kind === "error" || action ? 6000 : 2500);
}

// runNoticeAction runs the notice's button and dismisses the notice.
export function runNoticeAction(): void {
  const action = store.noticeAction;
  clearTimeout(noticeTimer);
  store.noticeMessage = "";
  store.noticeAction = null;
  action?.run();
}

export function clearError(): void {
  store.errorMessage = "";
}

// takeErrorMessage hands a failed action's error to the view that asked for it, to show there instead of the detail column.
// A lock keeps its message for the unlock screen.
export function takeErrorMessage(): string {
  if (store.status.state !== "unlocked") {
    return "";
  }
  const message = store.errorMessage;
  store.errorMessage = "";
  return message;
}

// showCopyFailure shows a failed copy's error as an error notice, which every pane shares, instead of in the detail column.
function showCopyFailure(): void {
  const message = takeErrorMessage();
  if (message) {
    showNotice(message, "error");
  }
}

// describeCopy is the notice after a copy, the iPhone's sentence.
function describeCopy(label: string): string {
  return `${label} copied. It clears in 90 seconds.`;
}

// runAction serializes UI actions and turns failures into a visible error message.
async function runAction<Result>(action: () => Promise<Result>, sharingErrorKey = ""): Promise<Result | undefined> {
  store.isBusy = true;
  store.errorMessage = "";
  store.recoveryPasswordRejected = false;
  const isSharingAction = store.isSharingOpen && sharingErrorKey !== "";
  if (isSharingAction) delete store.sharingErrors[sharingErrorKey];
  try {
    return await action();
  } catch (error) {
    const message = getErrorMessage(error);
    const passwordErrorPrefix = "pending-recovery-password: ";
    store.recoveryPasswordRejected = message.startsWith(passwordErrorPrefix);
    const shownMessage = store.recoveryPasswordRejected ? message.slice(passwordErrorPrefix.length) : message;
    if (isSharingAction) {
      if (store.isSharingOpen) store.sharingErrors[sharingErrorKey] = shownMessage;
    } else {
      store.errorMessage = shownMessage;
    }
    const rawMessage = error instanceof Error ? error.message : typeof error === "string" ? error : "";
    if (rawMessage === "Hisar is locked") {
      clearLockedVaultData();
      store.status = { ...store.status, state: "locked" };
    }
    return undefined;
  } finally {
    store.isBusy = false;
  }
}

function clearAllVaultData(): void {
  navigationVersion++;
  browserPairingGeneration++;
  store.browserPairing = null;
  if (store.browserStatus) store.browserStatus.pendingPairing = null;
  resetImport();
  forgetWebsiteIcons();
  forgetPasswordHealth();
  store.onboardingStep = "";
  store.isSettingsOpen = false;
  store.isSharingOpen = false;
  store.sharingErrors = {};
  store.isCreatingVault = false;
  store.allVaultMember = [];
  store.allPerson = [];
  store.shareInvitations = { received: [], sent: [], completionError: "" };
  store.allShareAwaitingUnlock = [];
  store.allDevice = [];
  store.allShareLink = [];
  store.isShareLinksOpen = false;
  store.recentlyDeletedVaultID = "";
  store.allTrashedItem = [];
  store.noticeAction = null;
  store.shareLinkDialog = null;
  store.vaultDialog = null;
  store.itemDetailDialog = null;
  store.allRemovedVaultNotice = [];
  store.organizations = { organizations: [], invitations: [] };
  store.organizationByID = {};
  store.selectedOrganizationID = "";
  store.organizationsErrorMessage = "";
  store.waitingVaultKeys = { waiting: [], deliveryError: "", rotationError: "" };
  store.organizationAlert = null;
  store.allVault = [];
  store.selectedVaultID = "";
  store.listVaultID = "";
  store.allItem = [];
  store.selectedItem = null;
  store.isCommitSigningSetupOpen = false;
  store.commitSigningItemID = "";
  store.allFavorite = [];
  store.isFavoritesSelected = false;
  store.allItemReference = [];
  store.isAllItemsSelected = false;
  store.allItemsError = "";
  store.isLoadingAllItems = false;
  store.editorMode = "view";
  store.editorDraft = null;
  store.discardDraftPrompt?.answer(false);
  store.searchQuery = "";
  store.selectedTag = "";
}

let sessionGeneration = 0;
let browserPairingGeneration = 0;
// draftKeptForUnlock is the editor's unsaved draft when the vault locked; the next unlock opens it again, and the editor
// it opens takes it as draftToRestore.
let draftKeptForUnlock: EditorDraft | null = null;
let draftToRestore: EditorDraft | null = null;

function clearLockedVaultData(): void {
  if (store.onboardingStep === "kit") store.interruptedKitOperationID = store.status.emergencyKit?.operationId ?? "";
  if (store.editorDraft) {
    draftKeptForUnlock = store.editorDraft;
  }
  sessionGeneration++;
  store.recoveryEpoch++;
  store.recoveryFactor = null;
  store.onboardingStep = "";
  clearAllVaultData();
}

async function applyStatus(status: Status): Promise<void> {
  const previous = store.status;
  if (status.state !== "unlocked") clearLockedVaultData();
  if (previous.server !== status.server || previous.email !== status.email || status.state === "signed-out") {
    store.interruptedKitOperationID = "";
  }
  const reminder = store.biometricResetReminder;
  if (status.state === "signed-out" || (reminder && (reminder.server !== status.server || reminder.email !== status.email)) || status.biometricEnabled) {
    store.biometricResetReminder = null;
  }
  store.status = status;
  if (status.state === "unlocked" && !status.updateRequired) {
    if (store.interruptedKitOperationID) {
      if (store.interruptedKitOperationID === status.emergencyKit?.operationId) store.onboardingStep = "kit";
      store.interruptedKitOperationID = "";
    }
    await loadAllVault();
    await restoreKeptDraft();
    if (settingsSectionAfterUnlock) {
      const sectionID = settingsSectionAfterUnlock;
      settingsSectionAfterUnlock = "";
      await openSettings(sectionID);
    }
  } else if (status.state !== "unlocked") {
    if (status.state === "signed-out") {
      draftKeptForUnlock = null;
      draftToRestore = null;
      settingsSectionAfterUnlock = "";
    }
  } else {
    clearAllVaultData();
  }
}

export async function loadStatus(): Promise<void> {
  const generation = sessionGeneration;
  await runAction(async () => {
    const status = await api.getStatus();
    if (generation === sessionGeneration) await applyStatus(status);
  });
  await loadPendingRecovery();
}

export function needsAttentionRecovery(): PendingRecoverySummary[] {
  return store.pendingRecovery.filter((record) => record.operationId !== store.status.emergencyKit?.operationId);
}

export async function loadPendingRecovery(isOpening = true): Promise<void> {
  try {
    const hadNone = needsAttentionRecovery().length === 0;
    store.pendingRecovery = await api.listPendingRecovery();
    if (needsAttentionRecovery().length === 0) store.isRecoveryOpen = false;
    else if (isOpening && hadNone && !store.onboardingStep) store.isRecoveryOpen = true;
  } catch (error) {
    store.errorMessage = getErrorMessage(error);
  }
}

export async function resumePendingRecovery(operationID: string, password: string, secretKey = "", priorSecretKey = ""): Promise<boolean> {
  const generation = sessionGeneration;
  const result = await runAction(() => api.resumePendingRecovery(operationID, password, secretKey, priorSecretKey));
  if (generation !== sessionGeneration) return false;
  if (result) {
    if (result.setupState === "delivery-pending" || (result.setupState === "needs-finishing" && result.status.state === "unlocked")) {
      await applyStatus(result.status);
    }
    if (generation !== sessionGeneration) return false;
    if (result.status.emergencyKit && result.status.state === "unlocked") {
      store.isRecoveryOpen = false;
      store.onboardingStep = "kit";
    }
    const warnings = [store.errorMessage, ...(result.problems ?? [])].filter(Boolean);
    await loadPendingRecovery();
    if (generation !== sessionGeneration) return false;
    store.errorMessage = [...warnings, store.errorMessage].filter(Boolean).join(" ");
  }
  return !!result && result.setupState === "delivery-pending";
}

export async function savePendingRecoveryKit(operationID: string, password: string): Promise<boolean> {
  const generation = sessionGeneration;
  const path = await runAction(() => api.savePendingRecoveryEmergencyKit(operationID, password));
  if (generation !== sessionGeneration) return false;
  return showSavedNotice(path);
}

export async function acknowledgePendingRecovery(operationID: string, password: string): Promise<boolean> {
  const generation = sessionGeneration;
  const operation = store.pendingRecovery.find((entry) => entry.operationId === operationID);
  const result = await runAction(async () => {
    await api.acknowledgePendingRecovery(operationID, password);
    return true;
  });
  if (generation !== sessionGeneration) return false;
  if (result) {
    await loadPendingRecovery();
    if (operation?.phase === "delivery-pending") store.isRecoveryOpen = false;
  }
  return result === true;
}

export async function discardPreparedRecovery(operationID: string, password: string): Promise<boolean> {
  const result = await runAction(async () => {
    await api.discardPreparedRecovery(operationID, password);
    return true;
  });
  if (result) await loadPendingRecovery();
  return result === true;
}

export function showUpdateRequired(requirement: UpdateRequirement): void {
  clearAllVaultData();
  store.status = { ...store.status, updateRequired: requirement };
}

export async function checkMinimumVersion(): Promise<boolean> {
  const status = await runAction(() => api.checkMinimumVersion());
  if (status) {
    await applyStatus(status);
  }
  return !store.status.updateRequired;
}

// updateNow installs through Sparkle when it can; development builds and signed-out apps get the download page.
export async function updateNow(): Promise<void> {
  const updateURL = store.status.updateRequired?.updateURL ?? "";
  const updateStatus = await api.getUpdateStatus().catch(() => null);
  if (updateStatus?.isAvailable && updateStatus.isSignedIn) {
    await runAction(() => api.checkForUpdates());
    return;
  }
  if (/^https:\/\//.test(updateURL)) {
    await runAction(() => api.openURL(updateURL));
  }
}

// settingsSectionAfterUnlock is the Settings section an invitation link opened while Hisar was locked; the next unlock
// shows it.
let settingsSectionAfterUnlock = "";

// openInviteLink follows Open in Hisar on an invite page. Signed out, Create account takes the invite. Signed in to the
// account an organization or a vault share invitation is for, Settings shows it to accept, after the unlock when
// Hisar is locked; any other account is told who the invitation is for.
export function openInviteLink(link: InviteLink | null): void {
  if (!link?.invite) {
    return;
  }
  if (store.status.state === "signed-out") {
    store.pendingInvite = link;
    return;
  }
  if (!link.invitation) {
    showNotice(`You're signed in as ${store.status.email}. Sign out to create an account with this invite.`);
    return;
  }
  // Both servers went through core's resolveServer, so they compare as written, the host's case aside.
  if (link.email !== store.status.email.trim().toLowerCase() || link.server.toLowerCase() !== store.status.server.toLowerCase()) {
    showNotice(`This invitation is for ${link.email} on ${link.server.replace(/^https:\/\//, "")}. You're signed in as ${store.status.email}.`);
    return;
  }
  const sectionID = link.invitation === "organization" ? "organizations" : "people";
  if (store.status.state === "unlocked") {
    void openSettings(sectionID);
    return;
  }
  settingsSectionAfterUnlock = sectionID;
  showNotice("Unlock Hisar to see the invitation.");
}

export async function takePendingInviteQuietly(): Promise<void> {
  try {
    openInviteLink(await api.takePendingInvite());
  } catch {
    return;
  }
}

export async function signIn(server: string, email: string, secretKey: string, password: string): Promise<boolean> {
  const generation = ++sessionGeneration;
  const status = await runAction(() => api.signIn(server, email, secretKey, password));
  if (generation !== sessionGeneration) {
    return false;
  }
  if (status) {
    await applyStatus(status);
  }
  return status !== undefined;
}

export function signUp(invite: string, email: string, name: string, password: string): Promise<boolean> {
  return finishSignUp(() => api.signUp(invite, email, name, password));
}

// signUpWithoutInvite creates an account on a server whose admin opened registration; the server's refusal is a
// sentence for the user.
export function signUpWithoutInvite(server: string, email: string, name: string, password: string): Promise<boolean> {
  return finishSignUp(() => api.signUpWithoutInvite(server, email, name, password));
}

function isWaitingOnlyForKit(result: SignUpResult): boolean {
  return !!result.status.emergencyKit;
}

async function finishSignUp(request: () => Promise<SignUpResult>): Promise<boolean> {
  const generation = ++sessionGeneration;
  const result = await runAction(request);
  if (generation !== sessionGeneration) {
    return false;
  }
  if (result) {
    if (result.pendingOperationId && !isWaitingOnlyForKit(result)) {
      await loadPendingRecovery();
      if (generation !== sessionGeneration) return false;
      store.recoveryFactor = result.secretKey ? { operationId: result.pendingOperationId, secretKey: result.secretKey } : null;
      store.isRecoveryOpen = true;
      if (result.setupState === "delivery-pending" || (result.setupState === "needs-finishing" && result.status.state === "unlocked")) await applyStatus(result.status);
      if (generation !== sessionGeneration) return false;
      store.errorMessage = [store.errorMessage, ...(result.problems ?? [])].filter(Boolean).join(" ");
      return true;
    }
    store.onboardingStep = result.status.emergencyKit ? "kit" : "";
    store.isRecoveryOpen = false;
    await applyStatus(result.status);
    if (generation !== sessionGeneration) return false;
    await loadPendingRecovery(false);
  }
  return result !== undefined;
}

// confirmSecretKeySaved ends the sign-up's pending record once its kit was saved, then offers Touch ID; on an error the
// Secret Key screen stays with it.
export async function confirmSecretKeySaved(): Promise<boolean> {
  const generation = sessionGeneration;
  const isAcknowledged = await runAction(async () => {
    await api.acknowledgeNewAccountRecovery();
    return true;
  });
  if (!isAcknowledged || generation !== sessionGeneration) return false;
  const status = await api.getStatus();
  if (generation !== sessionGeneration) return false;
  store.status = status;
  await loadPendingRecovery(false);
  if (generation !== sessionGeneration) return false;
  finishKitScreen();
  return true;
}

export async function postponeSecretKey(): Promise<void> {
  const generation = sessionGeneration;
  const postponed = await runAction(async () => {
    await api.postponeNewAccountEmergencyKit();
    return await api.getStatus();
  });
  if (!postponed || generation !== sessionGeneration) return;
  store.status = postponed;
  finishKitScreen();
}

function finishKitScreen(): void {
  store.interruptedKitOperationID = "";
  store.onboardingStep = store.status.biometricOfferAvailable ? "biometric" : "";
  if (!store.onboardingStep) void api.forgetNewAccountSecretKey().catch(() => undefined);
}

export function openEmergencyKit(): void {
  if (store.status.state !== "unlocked" || !store.status.emergencyKit) return;
  store.errorMessage = "";
  store.isRecoveryOpen = false;
  store.isSettingsOpen = false;
  store.onboardingStep = "kit";
}

export function closeEmergencyKit(): void {
  store.onboardingStep = "";
  store.interruptedKitOperationID = "";
  store.errorMessage = "";
}

export async function hideEmergencyKitReminder(): Promise<void> {
  const generation = sessionGeneration;
  await api.hideEmergencyKitReminder();
  const status = await api.getStatus();
  if (generation === sessionGeneration) store.status = status;
}

export async function authorizeEmergencyKit(password?: string): Promise<boolean> {
  const generation = sessionGeneration;
  const status = await runAction(async () => {
    if (password === undefined) await api.authorizeNewAccountEmergencyKitWithBiometric();
    else await api.authorizeNewAccountEmergencyKit(password);
    return await api.getStatus();
  });
  if (!status || generation !== sessionGeneration) return false;
  store.status = status;
  return !!status.emergencyKit?.isAuthorized;
}

function finishTouchIDOffer(): void {
  store.onboardingStep = "";
  store.errorMessage = "";
  api.forgetNewAccountSecretKey().catch(() => undefined);
}

// acceptTouchIDOffer does not use runAction: cancelling the Touch ID prompt keeps the offer open without an error.
export async function acceptTouchIDOffer(): Promise<boolean> {
  const generation = sessionGeneration;
  store.isBusy = true;
  try {
    const status = await api.enableNewAccountBiometricUnlock();
    if (generation !== sessionGeneration) return false;
    store.status = status;
    finishTouchIDOffer();
    if (!store.status.biometricSetupError) showNotice(biometricUnlockOnNotice());
    return true;
  } catch (error) {
    if (generation !== sessionGeneration) return false;
    const message = getErrorMessage(error);
    store.errorMessage = isCancelledTouchID(message) ? "" : message;
    return false;
  } finally {
    store.isBusy = false;
  }
}

export function declineTouchIDOffer(): void {
  finishTouchIDOffer();
}

function showSavedNotice(savedPath: string | undefined): boolean {
  if (!savedPath) {
    return false;
  }
  showNotice(`Emergency Kit saved to ${savedPath.split("/").pop()}`);
  return true;
}

export async function saveNewAccountEmergencyKit(): Promise<boolean> {
  const generation = sessionGeneration;
  const path = await runAction(() => api.saveNewAccountEmergencyKit());
  if (generation !== sessionGeneration) return false;
  const status = await api.getStatus();
  if (generation !== sessionGeneration) return false;
  store.status = status;
  return showSavedNotice(path);
}

export async function saveEmergencyKit(password: string): Promise<boolean> {
  return showSavedNotice(await runAction(() => api.saveEmergencyKit(password)));
}

export async function unlock(password: string): Promise<boolean> {
  const generation = ++sessionGeneration;
  const status = await runAction(() => api.unlock(password));
  if (generation !== sessionGeneration) return false;
  if (status) {
    await applyStatus(status);
  }
  return status !== undefined;
}

export function isCancelledTouchID(message: string): boolean {
  return /cancel/i.test(message);
}

// unlockWithBiometric does not use runAction: the prompt can wait long, and cancelling is not an error.
export async function unlockWithBiometric(): Promise<boolean> {
  const generation = ++sessionGeneration;
  const account = { server: store.status.server, email: store.status.email };
  const wasEnabled = store.status.biometricEnabled;
  try {
    const status = await api.unlockWithBiometric();
    if (generation !== sessionGeneration) return false;
    store.errorMessage = "";
    await applyStatus(status);
    return true;
  } catch (error) {
    if (generation !== sessionGeneration) return false;
    const message = getErrorMessage(error);
    if (!isCancelledTouchID(message)) {
      store.errorMessage = message;
    }
    const status = await api.getStatus().catch(() => undefined);
    if (generation !== sessionGeneration) return false;
    if (status) {
      if (wasEnabled && !status.biometricEnabled && status.state === "locked" && status.server === account.server && status.email === account.email) {
        store.biometricResetReminder = account;
      }
      store.status = status;
    }
    return false;
  }
}

// isSecurityKeyPINRequest is the backend's request for the security key's PIN (app.ErrSecurityKeyPINRequired), as
// getErrorMessage writes it.
export function isSecurityKeyPINRequest(message: string): boolean {
  return /^enter your security key's PIN\.?$/i.test(message);
}

// isQuietSecurityKeyError is what the lock screen does not show: a cancel, and no key connected when it asked by itself.
export function isQuietSecurityKeyError(message: string, isQuiet: boolean): boolean {
  return /cancelled/i.test(message) || (isQuiet && /^connect your security key and try again\.?$/i.test(message));
}

// unlockWithSecurityKey reports "pin" when the key needs its PIN, which the lock screen then asks for. Like the biometric
// unlock it does not use runAction: the key waits for a touch, and cancelling is not an error.
export async function unlockWithSecurityKey(pin: string, isQuiet = false): Promise<"unlocked" | "pin" | "failed"> {
  const generation = ++sessionGeneration;
  try {
    const status = await api.unlockWithSecurityKey(pin);
    if (generation !== sessionGeneration) return "failed";
    store.errorMessage = "";
    await applyStatus(status);
    return status.state === "unlocked" ? "unlocked" : "failed";
  } catch (error) {
    if (generation !== sessionGeneration) return "failed";
    const message = getErrorMessage(error);
    if (isSecurityKeyPINRequest(message)) {
      store.errorMessage = "";
      return "pin";
    }
    store.errorMessage = isQuietSecurityKeyError(message, isQuiet) ? "" : message;
    const status = await api.getStatus().catch(() => undefined);
    if (generation === sessionGeneration && status) store.status = status;
    return "failed";
  }
}

export async function enableBiometricUnlock(password: string): Promise<boolean> {
  const generation = sessionGeneration;
  const status = await runAction(() => api.enableBiometricUnlock(password));
  if (generation !== sessionGeneration) return false;
  if (status) {
    store.status = status;
    store.biometricResetReminder = null;
    if (!status.biometricSetupError) showNotice(biometricUnlockOnNotice());
  }
  return status !== undefined;
}

export async function disableBiometricUnlock(): Promise<void> {
  const generation = sessionGeneration;
  const status = await runAction(() => api.disableBiometricUnlock());
  if (generation !== sessionGeneration) return;
  if (status) {
    store.status = status;
    showNotice(biometricUnlockOffNotice());
  }
}

export async function lock(): Promise<void> {
  clearLockedVaultData();
  const status = await runAction(() => api.lock());
  if (status) {
    await applyStatus(status);
  }
}

// lockOnShortcut locks Hisar on ⌘L in any window, over every panel and dialog: it is the shortcut that protects the vault.
// It reports whether the key was that shortcut.
export function lockOnShortcut(event: KeyboardEvent): boolean {
  if (!isApplicationCommand(event) || event.altKey || event.shiftKey || event.key.toLowerCase() !== "l") {
    return false;
  }
  event.preventDefault();
  lock();
  return true;
}

// The backend also sends "locked" when the server signed this device out, so the screen follows the status it reports.
export async function handleLocked(): Promise<void> {
  clearLockedVaultData();
  const generation = sessionGeneration;
  store.status = { ...store.status, state: "locked" };
  store.errorMessage = "";
  let status: Status | undefined;
  try {
    status = await api.getStatus();
  } catch {
    return;
  }
  if (status && generation === sessionGeneration) {
    await applyStatus(status);
  }
}

export async function signOut(): Promise<void> {
  store.biometricResetReminder = null;
  clearLockedVaultData();
  const status = await runAction(() => api.signOut());
  // A sign-out that reports an error still ended the session on this device.
  await applyStatus(status ?? (await api.getStatus().catch(() => store.status)));
}

export async function changeMasterPassword(currentPassword: string, newPassword: string): Promise<CredentialChangeResult | undefined> {
  const generation = sessionGeneration;
  const result = await runAction(() => api.changeMasterPassword(currentPassword, newPassword));
  if (generation !== sessionGeneration) {
    return undefined;
  }
  if (result) {
    store.status = result.status;
    store.errorMessage = result.localError;
  }
  return result;
}

export async function replaceSecretKey(password: string): Promise<CredentialChangeResult | undefined> {
  const generation = sessionGeneration;
  const result = await runAction(() => api.replaceSecretKey(password));
  if (generation !== sessionGeneration) {
    return undefined;
  }
  if (result) {
    if (result.status.emergencyKit) {
      store.status = result.status;
      store.errorMessage = [result.keychainError, result.localError].filter(Boolean).join(" ");
      if (isSettingsWindow) {
        await openFromSettings("recovery");
      } else {
        store.onboardingStep = "kit";
      }
      return result;
    }
    if (result.pendingOperationId) {
      // Pending recovery covers the main window, which owns it: the Settings window hands it there and closes, so its
      // dialog never shows this change as finished.
      if (isSettingsWindow) {
        await openFromSettings("recovery");
        return undefined;
      }
      await loadPendingRecovery();
      if (generation !== sessionGeneration) return undefined;
      store.recoveryFactor = result.secretKey ? { operationId: result.pendingOperationId, secretKey: result.secretKey } : null;
      store.isRecoveryOpen = true;
      store.errorMessage = [result.localError, ...(result.problems ?? [])].filter(Boolean).join(" ");
      if (result.setupState === "delivery-pending" || (result.setupState === "needs-finishing" && result.status.state === "unlocked")) store.status = result.status;
      return result;
    }
    store.status = result.status;
    store.errorMessage = result.localError;
  }
  return result;
}


export async function loadAccountDeletionPreview(): Promise<AccountDeletionPreview | undefined> {
  return runAction(() => api.previewAccountDeletion());
}

// deleteAccount reports a deletion the server made even when the sign-out it caused already reached this app; only the
// status it returns is left out then, since a newer one is shown.
export async function deleteAccount(password: string, email: string, planVersion: string): Promise<boolean> {
  const generation = sessionGeneration;
  const status = await runAction(() => api.deleteAccount(password, email, planVersion));
  if (!status) {
    return false;
  }
  if (generation === sessionGeneration) {
    await applyStatus(status);
  }
  showNotice("Your account was deleted");
  return true;
}

export async function dismissSignedOutReason(): Promise<void> {
  try {
    store.status = await api.dismissSignedOutReason();
  } catch {
    store.status = { ...store.status, signedOutReason: "" };
  }
}

function clearUnavailableItemVault(): void {
  if (store.selectedVaultID && !store.allVault.some((vault) => vault.id === store.selectedVaultID)) {
    store.selectedVaultID = store.listVaultID;
    store.selectedItem = null;
    store.editorMode = "view";
  }
}

export async function loadAllVault(): Promise<void> {
  const allVault = await runAction(() => api.listAllVault());
  if (!allVault) {
    return;
  }
  store.allVault = allVault;
  clearUnavailableItemVault();
  await loadRemovedVaultNoticeQuietly();
  const stillExists = allVault.some((vault) => vault.id === store.listVaultID);
  if (!stillExists && allVault.length > 0) {
    // Opening the default vault must not supersede a launcher request waiting for this unlock.
    await loadVaultItems(findPersonalVaultID(allVault), navigationVersion);
  }
  await loadShareInvitationsQuietly();
  await loadAllShareLinkQuietly();
  await loadAllFavoriteQuietly();
  await refreshOrganizationsQuietly();
}

// restoreKeptDraft reopens the editor a lock closed, with what was typed, once its vault and item are on screen again.
// It keeps the navigation version like loadAllVault does, so a launcher request waiting for the unlock still wins.
async function restoreKeptDraft(): Promise<void> {
  const draft = draftKeptForUnlock;
  draftKeptForUnlock = null;
  if (!draft || !store.allVault.some((vault) => vault.id === draft.vaultID)) {
    return;
  }
  const version = navigationVersion;
  if (store.selectedVaultID !== draft.vaultID) {
    await loadVaultItems(draft.vaultID, version);
  }
  if (draft.itemID) {
    await loadSelectedItem(draft.itemID, version);
  }
  if (version !== navigationVersion || store.selectedVaultID !== draft.vaultID || (store.selectedItem?.id ?? "") !== draft.itemID) {
    return;
  }
  draftToRestore = draft;
  store.editorMode = draft.mode;
}

// takeRestoredDraft gives the editor the draft an unlock restored for the item it opens with, once.
export function takeRestoredDraft(): EditorDraft | null {
  const draft = draftToRestore;
  draftToRestore = null;
  return draft && draft.mode === store.editorMode && draft.vaultID === store.selectedVaultID && draft.itemID === (store.selectedItem?.id ?? "") ? draft : null;
}

// afterDiscardingDraft runs leave, which closes the editor, at once when nothing typed there would be lost; otherwise it
// asks first and runs leave only when the user chooses Discard.
function afterDiscardingDraft(leave: () => void | Promise<void>): Promise<void> {
  if (store.editorMode === "view" || !store.editorDraft?.isDirty) {
    return Promise.resolve(leave());
  }
  if (store.discardDraftPrompt) {
    return Promise.resolve();
  }
  const title = store.selectedItem?.title || store.editorDraft.item.title.trim();
  return new Promise((resolve) => {
    store.discardDraftPrompt = {
      title,
      answer: async (isDiscarded) => {
        store.discardDraftPrompt = null;
        if (isDiscarded) {
          await leave();
        }
        resolve();
      },
    };
  });
}

function findPersonalVaultID(allVault: VaultSummary[]): string {
  return (allVault.find((vault) => vault.type === "personal") ?? allVault[0]).id;
}

// loadRemovedVaultNoticeQuietly shows vaults another person deleted or removed this user from; each notice comes once.
export async function loadRemovedVaultNoticeQuietly(): Promise<void> {
  try {
    const allNotice = await api.listAllRemovedVault();
    if (allNotice.length > 0 && store.status.state === "unlocked") {
      store.allRemovedVaultNotice = [...store.allRemovedVaultNotice, ...allNotice];
    }
  } catch {
    return;
  }
}

export function dismissRemovedVaultNotice(vaultID: string): void {
  store.allRemovedVaultNotice = store.allRemovedVaultNotice.filter((notice) => notice.id !== vaultID);
}

export async function openVaultDialog(vaultID: string, mode: Exclude<VaultDialogMode, "blocked">): Promise<void> {
  const actions = await runAction(() => api.getVaultActions(vaultID));
  if (!actions) {
    return;
  }
  let blockedReason = "";
  if (mode === "delete" && !actions.canDelete) {
    blockedReason = actions.deleteBlockedReason;
  } else if (mode === "leave" && !actions.canLeave) {
    blockedReason = actions.leaveBlockedReason;
  } else if (mode === "rename" && !actions.canRename) {
    blockedReason = "Only an owner of this vault can rename it.";
  }
  store.vaultDialog = { mode: blockedReason ? "blocked" : mode, requestedAction: mode, actions, blockedReason };
}

export function closeVaultDialog(): void {
  store.vaultDialog = null;
  store.errorMessage = "";
}

export async function renameVault(name: string): Promise<boolean> {
  const vaultID = store.vaultDialog?.actions.vault.id ?? "";
  const oldName = store.vaultDialog?.actions.vault.name ?? "";
  const renamed = await runAction(() => api.renameVault(vaultID, name));
  if (!renamed) {
    return false;
  }
  store.vaultDialog = null;
  store.allVault = store.allVault.map((vault) => (vault.id === vaultID ? { ...vault, name: renamed.name } : vault));
  showNotice(`Renamed ${oldName} to ${renamed.name}. Secret references that use ${oldName} need the new name.`);
  return true;
}

export async function deleteVault(request: VaultDeletionRequest): Promise<boolean> {
  const vault = store.vaultDialog?.actions.vault;
  if (!vault) {
    return false;
  }
  const result = await runAction(() => api.deleteVault(vault.id, request));
  if (!result) {
    return false;
  }
  store.vaultDialog = null;
  await loadAllVault();
  await selectVault(request.moveToVaultId || findPersonalVaultID(store.allVault));
  if (request.moveToVaultId) {
    const movedText = result.movedCount === 1 ? "1 item" : `${result.movedCount} items`;
    showNotice(`Moved ${movedText} to ${result.targetVaultName} and deleted ${vault.name}.`);
  } else {
    showNotice(`Deleted ${vault.name}.`);
  }
  return true;
}

export async function leaveVault(): Promise<boolean> {
  const vault = store.vaultDialog?.actions.vault;
  if (!vault) {
    return false;
  }
  const left = await runAction(async () => {
    await api.leaveVault(vault.id);
    return true;
  });
  if (!left) {
    return false;
  }
  store.vaultDialog = null;
  await loadAllVault();
  await selectVault(findPersonalVaultID(store.allVault));
  showNotice(`You left ${vault.name}.`);
  return true;
}

// exportAllData returns undefined when the export failed or the save dialog was cancelled.
export async function exportAllData(request: ExportRequest): Promise<ExportResult | undefined> {
  const result = await runAction(() => api.exportAllData(request));
  return result && result.path ? result : undefined;
}

// loadShareInvitationsQuietly also lets the backend complete shares people accepted; failures stay silent like a background sync.
export async function loadShareInvitationsQuietly(): Promise<void> {
  try {
    const shareInvitations = await api.listAllShareInvitation();
    if (store.status.state === "unlocked") {
      store.shareInvitations = shareInvitations;
    }
  } catch {
    return;
  }
}

// loadShareAwaitingUnlockQuietly fills the lock screen's banner; the locked backend reads it with the saved session only.
export async function loadShareAwaitingUnlockQuietly(): Promise<void> {
  if (store.status.state !== "locked") {
    return;
  }
  try {
    const allShareAwaitingUnlock = await api.listAllShareAwaitingUnlock();
    if (store.status.state === "locked") {
      store.allShareAwaitingUnlock = allShareAwaitingUnlock;
    }
  } catch {
    return;
  }
}

export const syncInterval = 60_000;

// syncInBackground refreshes vaults and the open item without showing errors; the offline notice covers a lost connection.
export async function syncInBackground(): Promise<void> {
  if (store.status.state !== "unlocked" || store.isBusy || store.editorMode !== "view") {
    return;
  }
  const version = navigationVersion;
  const listVaultID = store.listVaultID;
  try {
    const allVault = await api.listAllVault();
    const status = await api.getStatus();
    if (store.status.state !== "unlocked" || status.state !== "unlocked") {
      return;
    }
    store.allVault = allVault;
    clearUnavailableItemVault();
    store.status = status;
    await loadRemovedVaultNoticeQuietly();
    await loadShareInvitationsQuietly();
    await loadAllShareLinkQuietly();
    await loadAllFavoriteQuietly();
    await refreshOrganizationsQuietly();
    if (store.isAllItemsSelected) {
      await loadAllItemReferences();
      return;
    }
    if (!allVault.some((vault) => vault.id === listVaultID)) {
      if (allVault.length > 0) {
        await selectVault(findPersonalVaultID(allVault));
      }
      return;
    }
    const allItem = sortAllItem(await api.listAllItem(listVaultID));
    if (store.editorMode !== "view" || version !== navigationVersion || store.listVaultID !== listVaultID) {
      return;
    }
    store.allItem = allItem;
    updateSelectedVaultSummary();
    const selectedItemID = store.selectedItem?.id;
    if (selectedItemID) {
      const vaultID = store.selectedVaultID;
      const isAvailable = vaultID !== listVaultID || allItem.some((vaultItem) => vaultItem.id === selectedItemID);
      const detail = isAvailable ? await api.getItem(vaultID, selectedItemID) : null;
      if (version === navigationVersion && store.editorMode === "view" && store.selectedVaultID === vaultID && store.selectedItem?.id === selectedItemID) {
        store.selectedItem = detail && isItemInCurrentResults(vaultID, selectedItemID) ? detail : null;
      }
    }
  } catch {
    return;
  }
}

// loadSettingsWindow loads what the Settings window shows besides its sections' own data: the status, the vaults
// Coding agents lists, invitations and organizations. It never loads items, removed-vault notices or pending recovery:
// the main window owns them, and a removed-vault notice comes only once.
export async function loadSettingsWindow(): Promise<void> {
  try {
    const status = await api.getStatus();
    store.status = status;
    if (status.state !== "unlocked") {
      return;
    }
    const allVault = await api.listAllVault();
    if (store.status.state === "unlocked") {
      store.allVault = allVault;
      clearUnavailableItemVault();
    }
  } catch {
    return;
  }
  await loadShareInvitationsQuietly();
  await refreshOrganizationsQuietly();
}

export function selectVault(vaultID: string): Promise<void> {
  return afterDiscardingDraft(() => loadVaultItems(vaultID, ++navigationVersion));
}

async function loadVaultItems(vaultID: string, version: number): Promise<void> {
  store.isFavoritesSelected = false;
  store.isAllItemsSelected = false;
  if (store.listVaultID !== vaultID) store.allItem = [];
  store.listVaultID = vaultID;
  store.selectedVaultID = vaultID;
  store.selectedItem = null;
  store.editorMode = "view";
  store.selectedTag = "";
  const allItem = await runAction(() => api.listAllItem(vaultID));
  if (version !== navigationVersion || store.listVaultID !== vaultID) {
    return;
  }
  store.allItem = allItem ? sortAllItem(allItem) : [];
  updateSelectedVaultSummary();
}

export async function createVault(name: string): Promise<boolean> {
  const vault = await runAction(() => api.createVault(name));
  if (!vault) {
    return false;
  }
  await loadAllVault();
  await selectVault(vault.id);
  return true;
}

// createOrganizationVault creates a vault the team owns; this app gives the team's other members its key.
export async function createOrganizationVault(organizationID: string, teamID: string, name: string): Promise<boolean> {
  const vault = await runAction(() => api.createOrganizationVault(organizationID, teamID, name));
  if (!vault) {
    return false;
  }
  await loadAllVault();
  await selectVault(vault.id);
  return true;
}

export async function loadAllFavoriteQuietly(): Promise<void> {
  try {
    store.allFavorite = await api.listAllFavoriteItem();
  } catch {
    return;
  }
}

// selectFavorites lists the starred items of every vault; picking one makes its vault the one item actions use.
export function selectFavorites(): Promise<void> {
  return afterDiscardingDraft(async () => {
    navigationVersion++;
    store.isFavoritesSelected = true;
    store.isAllItemsSelected = false;
    store.selectedTag = "";
    store.selectedItem = null;
    store.editorMode = "view";
    const allFavorite = await runAction(() => api.listAllFavoriteItem());
    if (allFavorite) {
      store.allFavorite = allFavorite;
    }
  });
}

export function selectFavoriteItem(favorite: FavoriteItem): Promise<void> {
  return afterDiscardingDraft(async () => {
    const version = ++navigationVersion;
    const detail = await runAction(() => api.getItem(favorite.vaultId, favorite.item.id));
    if (detail && version === navigationVersion && isItemInCurrentResults(favorite.vaultId, favorite.item.id)) {
      store.selectedVaultID = favorite.vaultId;
      store.selectedItem = detail;
      store.editorMode = "view";
    }
  });
}

export function filterAllFavorite(allFavorite: FavoriteItem[], query: string, tag = "", category = ""): FavoriteItem[] {
  const allVisibleItem = filterAllItem(
    allFavorite.map((favorite) => favorite.item),
    query,
    tag,
    category,
  );
  return allFavorite.filter((favorite) => allVisibleItem.includes(favorite.item));
}

export function selectAllItems(): Promise<void> {
  return afterDiscardingDraft(async () => {
    navigationVersion++;
    store.isAllItemsSelected = true;
    store.isFavoritesSelected = false;
    store.selectedItem = null;
    store.editorMode = "view";
    store.selectedTag = "";
    await loadAllItemReferences();
  });
}

let allItemsLoadVersion = 0;
async function loadAllItemReferences(): Promise<void> {
  const generation = sessionGeneration;
  const version = ++allItemsLoadVersion;
  store.isLoadingAllItems = true;
  store.allItemsError = "";
  try {
    const acquisitions = await Promise.all(store.allVault.map(async (vault) => ({ vault, items: await api.listAllItem(vault.id) })));
    if (generation !== sessionGeneration || version !== allItemsLoadVersion || !store.isAllItemsSelected) return;
    const references: ItemReference[] = [];
    for (const { vault, items } of acquisitions) {
      vault.readIssues = [...(vault.readIssues ?? []).filter((issue) => !issue.itemId), ...items.flatMap((item) => item.readIssue ? [item.readIssue] : [])];
      vault.itemCount = items.filter((item) => !item.readIssue).length;
      for (const item of items) {
        if (!item.readIssue) references.push({ vaultId: vault.id, vaultName: vault.name, vaultType: vault.type, vaultRole: vault.role, item });
      }
    }
    store.allItemReference = references.sort((a, b) => a.item.title.localeCompare(b.item.title, undefined, { sensitivity: "base" }));
  } catch (cause) {
    if (generation === sessionGeneration && version === allItemsLoadVersion && store.isAllItemsSelected) store.allItemsError = `Some vaults could not be loaded. ${getErrorMessage(cause)}`;
  } finally {
    if (generation === sessionGeneration && version === allItemsLoadVersion) store.isLoadingAllItems = false;
  }
}

// setItemFavorite stars or unstars an item of vaultID for this user; the people they share the vault with don't see it.
export async function setItemFavorite(vaultID: string, itemID: string, isFavorite: boolean): Promise<void> {
  const isSaved = await runAction(async () => {
    await api.setItemFavorite(vaultID, itemID, isFavorite);
    return true;
  });
  if (!isSaved) {
    return;
  }
  if (vaultID === store.selectedVaultID && store.selectedItem?.id === itemID) {
    store.selectedItem = { ...store.selectedItem, isFavorite };
  }
  if (vaultID === store.listVaultID) {
    store.allItem = store.allItem.map((vaultItem) => (vaultItem.id === itemID ? { ...vaultItem, isFavorite } : vaultItem));
  }
  store.allItemReference = store.allItemReference.map((reference) => reference.vaultId === vaultID && reference.item.id === itemID ? { ...reference, item: { ...reference.item, isFavorite } } : reference);
  await loadAllFavoriteQuietly();
  showNotice(isFavorite ? "Added to Favorites" : "Removed from Favorites");
}

export async function toggleSelectedItemFavorite(): Promise<void> {
  if (store.selectedItem && store.editorMode === "view") {
    await setItemFavorite(store.selectedVaultID, store.selectedItem.id, !store.selectedItem.isFavorite);
  }
}

export function sortAllItem(allItem: ItemDetail[]): ItemDetail[] {
  return [...allItem].sort((first, second) => first.title.localeCompare(second.title, undefined, { sensitivity: "base" }));
}

// filterAllItem keeps the items matching the search in their title, username, websites, tags, identity, API credential,
// address, software license, server or database summary, and carrying tag when one is selected.
export function filterAllItem(allItem: ItemDetail[], query: string, tag = "", category = ""): ItemDetail[] {
  const normalizedQuery = query.trim().toLowerCase();
  return allItem.filter((vaultItem) => {
    const allTag = vaultItem.tags ?? [];
    // An identity's list summary keeps its name, email and address, an API credential's its service, key ID and host, an
    // address's first street line, city and country. Lists show some of them under the title; search reads them all, so an
    // identity imported with an address is found by its city.
    const identity = vaultItem.identity;
    const identityText = identity ? [formatFullName(identity), identity.email, identity.street, identity.city, identity.country] : [];
    const credential = vaultItem.apiCredential;
    const credentialText = credential ? [credential.service, credential.keyId, credential.host] : [];
    const address = vaultItem.address;
    const addressText = address ? [address.street, address.city, address.country] : [];
    // A software license's summary keeps its product, version, licensed-to name and email, never the key.
    const license = vaultItem.softwareLicense;
    const licenseText = license ? [license.product, license.version, license.licensedTo, license.email] : [];
    // A server's summary keeps its host and port, which lists show as one address; its username is the item's own.
    const server = vaultItem.server;
    const serverText = server ? [formatServerAddress(server), server.host, server.port] : [];
    // A database's summary keeps its engine, address and name; never the connection string, which holds the password.
    const database = vaultItem.database;
    const databaseText = database ? [database.engineName, formatDatabaseLocation(database), database.host, database.port, database.name] : [];
    return (
      (category === "" || (vaultItem.category || "login") === category) &&
      (tag === "" || allTag.includes(tag)) &&
      (normalizedQuery === "" ||
        [vaultItem.title, vaultItem.username, ...vaultItem.urls, ...allTag, ...identityText, ...credentialText, ...addressText, ...licenseText, ...serverText, ...databaseText].some((text) =>
          text.toLowerCase().includes(normalizedQuery),
        ))
    );
  });
}

function isItemInCurrentResults(vaultID: string, itemID: string): boolean {
  if (store.isFavoritesSelected || store.isAllItemsSelected) {
    const allReference = store.isAllItemsSelected ? store.allItemReference : store.allFavorite;
    return filterAllFavorite(allReference, store.searchQuery, store.selectedTag).some((reference) => reference.vaultId === vaultID && reference.item.id === itemID);
  }
  return vaultID === store.listVaultID && filterAllItem(store.allItem.filter((item) => !item.readIssue), store.searchQuery, store.selectedTag).some((item) => item.id === itemID);
}

watch(
  () => [store.searchQuery, store.selectedTag, store.editorMode],
  () => {
    if (store.editorMode === "view" && store.selectedItem && !isItemInCurrentResults(store.selectedVaultID, store.selectedItem.id)) {
      store.selectedItem = null;
    }
  },
  { flush: "sync" },
);

export interface TagSummary {
  name: string;
  itemCount: number;
}

// listAllTag returns every tag of the items with how many carry it, sorted by name.
export function listAllTag(allItem: ItemDetail[]): TagSummary[] {
  const countByTag = new Map<string, number>();
  for (const vaultItem of allItem) {
    for (const tag of vaultItem.tags ?? []) {
      countByTag.set(tag, (countByTag.get(tag) ?? 0) + 1);
    }
  }
  return [...countByTag]
    .map(([name, itemCount]) => ({ name, itemCount }))
    .sort((first, second) => first.name.localeCompare(second.name, undefined, { sensitivity: "base" }));
}

// selectTag filters the list by the tag, and clears the filter when the tag is already selected.
export function selectTag(tag: string): Promise<void> {
  const nextTag = store.selectedTag === tag ? "" : tag;
  if (!store.isFavoritesSelected) {
    store.selectedTag = nextTag;
    return Promise.resolve();
  }
  // Sidebar tags belong to the loaded list, even while another vault's favorite is open.
  return afterDiscardingDraft(() => {
    store.selectedTag = nextTag;
    store.isFavoritesSelected = false;
    store.selectedVaultID = store.listVaultID;
    store.selectedItem = null;
    store.editorMode = "view";
  });
}

// updateSelectedVaultSummary makes the loaded list's vault summary describe store.allItem, its latest acquisition: the
// healthy items it counts and every record that did not open, so a record the list hides is still disclosed.
function updateSelectedVaultSummary(): void {
  const vault = store.allVault.find((candidate) => candidate.id === store.listVaultID);
  if (vault) {
    vault.itemCount = store.allItem.filter((vaultItem) => !vaultItem.readIssue).length;
    vault.readIssues = [...(vault.readIssues ?? []).filter((issue) => !issue.itemId), ...store.allItem.flatMap((vaultItem) => (vaultItem.readIssue ? [vaultItem.readIssue] : []))];
  }
}

export function selectItem(itemID: string): Promise<void> {
  return afterDiscardingDraft(() => loadSelectedItem(itemID, ++navigationVersion));
}

async function loadSelectedItem(itemID: string, version: number): Promise<void> {
  const vaultID = store.listVaultID;
  const detail = await runAction(() => api.getItem(vaultID, itemID));
  if (detail && version === navigationVersion && store.listVaultID === vaultID && isItemInCurrentResults(vaultID, itemID)) {
    store.selectedVaultID = vaultID;
    store.selectedItem = detail;
    store.editorMode = "view";
  }
}

// isSettingsWindow is true in the Settings window, which runs this code with a store of its own.
export const isSettingsWindow = new URLSearchParams(window.location.search).get("window") === "settings";

// openSettings opens Settings at sectionID, or at its last section when sectionID is "": in its own window, or as an
// overlay in the main window where there is none (the preview). The window opens after the unlock when Hisar is locked;
// an overlay already open closes first, so it opens at that section.
export async function openSettings(sectionID = ""): Promise<void> {
  if (sectionID !== "" && !isSettingsSectionID(sectionID)) {
    return;
  }
  if (sectionID !== "") {
    saveSelectedSectionID(sectionID);
  }
  if (await api.showSettingsWindow(sectionID).catch(() => false)) {
    return;
  }
  store.isSettingsOpen = false;
  await nextTick();
  store.isSettingsOpen = true;
}

// openPendingRecovery shows the recovery a Secret Key replacement left, such as one made in the Settings window.
async function openPendingRecovery(): Promise<void> {
  await loadStatus();
  if (store.status.emergencyKit) openEmergencyKit();
  else store.isRecoveryOpen = needsAttentionRecovery().length > 0;
}

const mainWindowActions: Record<MainWindowAction, () => Promise<void>> = {
  import: openImport,
  sharing: shareSelectedVault,
  recovery: openPendingRecovery,
  "commit-signing": async () => { store.isCommitSigningSetupOpen = true; },
};

export function isMainWindowAction(action: unknown): action is MainWindowAction {
  return typeof action === "string" && Object.hasOwn(mainWindowActions, action);
}

// openFromSettings runs a Settings action that leads to the main window: Import, the sharing panel of the vault selected
// there, or pending recovery. The Settings window closes and hands the action to the main window, whose App
// listens for it.
export async function openFromSettings(action: MainWindowAction): Promise<void> {
  if (isSettingsWindow) {
    await api.openInMainWindow(action);
    return;
  }
  store.isSettingsOpen = false;
  await mainWindowActions[action]();
}

const activityReportInterval = 30_000;
let lastActivityReport = 0;

// reportActivity tells the backend that the user works in a window, at most every 30 s, so auto-lock waits.
export function reportActivity(): void {
  const now = Date.now();
  if (store.status.state !== "unlocked" || now - lastActivityReport < activityReportInterval) {
    return;
  }
  lastActivityReport = now;
  api.reportActivity().catch(() => undefined);
}

// showItem follows a launcher's Open in Hisar: the item in its vault, in its editor when asked and the vault allows it.
// The window may not have heard yet about the unlock that came with the launcher's approval.
export function showItem(location: ItemLocation): Promise<void> {
  return afterDiscardingDraft(() => openShownItem(location));
}

async function openShownItem(location: ItemLocation): Promise<void> {
  const version = ++navigationVersion;
  if (store.status.state !== "unlocked") {
    await loadStatus();
  }
  if (version !== navigationVersion || store.status.state !== "unlocked" || store.status.updateRequired) {
    return;
  }
  store.isSettingsOpen = false;
  store.isSharingOpen = false;
  store.isShareLinksOpen = false;
  closePasswordHealth();
  await loadVaultItems(location.vaultID, version);
  if (version !== navigationVersion || store.selectedVaultID !== location.vaultID) {
    return;
  }
  await loadSelectedItem(location.itemID, version);
  if (version !== navigationVersion || store.selectedVaultID !== location.vaultID) {
    return;
  }
  const canEdit = store.allVault.some((vault) => vault.id === location.vaultID && vault.role !== "reader");
  if (location.isEditing && canEdit && store.selectedItem?.id === location.itemID) {
    startEditingItem();
  }
}

function startCreating(mode: EditorMode): Promise<void> {
  return afterDiscardingDraft(() => {
    store.selectedVaultID = store.listVaultID;
    store.selectedItem = null;
    store.editorMode = mode;
  });
}

export function startCreatingItem(): Promise<void> {
  return startCreating("create");
}

export function startCreatingSecureNote(): Promise<void> {
  return startCreating("create-secure-note");
}

export function startCreatingCard(): Promise<void> {
  return startCreating("create-credit-card");
}

export function startCreatingIdentity(): Promise<void> {
  return startCreating("create-identity");
}

export function startCreatingAPICredential(): Promise<void> {
  return startCreating("create-api-credential");
}

export function startCreatingAddress(): Promise<void> {
  return startCreating("create-address");
}

export function startCreatingSoftwareLicense(): Promise<void> {
  return startCreating("create-software-license");
}

export function startCreatingServer(): Promise<void> {
  return startCreating("create-server");
}

export function startCreatingDatabase(): Promise<void> {
  return startCreating("create-database");
}

export function startCreatingSSHKey(): Promise<void> {
  return startCreating("create-ssh-key");
}

async function showCreatedItem(created: ItemDetail): Promise<void> {
  const allItem = await runAction(() => api.listAllItem(store.listVaultID));
  if (allItem) {
    store.allItem = sortAllItem(allItem);
    updateSelectedVaultSummary();
  }
  store.selectedItem = created;
  store.editorMode = "view";
}

export async function generateSSHKey(title: string, keyType: SSHKeyType): Promise<boolean> {
  const created = await runAction(() => api.generateSSHKey(store.selectedVaultID, title, keyType));
  if (!created) {
    return false;
  }
  await showCreatedItem(created);
  showNotice("SSH key generated");
  return true;
}

// createSecurityKeySSHKey makes an sk- key on the connected security key and shows it; it returns the error for the
// form instead of showing it, so the form can ask for the key's PIN (isSecurityKeyPINRequest) or say what went wrong.
export async function createSecurityKeySSHKey(request: Omit<CreateSecurityKeySSHKeyRequest, "vaultID">): Promise<string> {
  store.isBusy = true;
  try {
    const created = await api.createSecurityKeySSHKey({ ...request, vaultID: store.selectedVaultID });
    store.isBusy = false;
    await showCreatedItem(created);
    showNotice("Security key SSH key created");
    return "";
  } catch (error) {
    return getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

export async function importSSHKey(title: string, privateKeyText: string, passphrase: string): Promise<boolean> {
  const created = await runAction(() => api.importSSHKey(store.selectedVaultID, title, privateKeyText, passphrase));
  if (!created) {
    return false;
  }
  await showCreatedItem(created);
  showNotice("SSH key imported");
  return true;
}

// replaceSelectedSSHKey shows an SSH key the backend changed (its authority policy or certificates), if it is still selected.
function replaceSelectedSSHKey(detail: ItemDetail): void {
  if (store.selectedItem?.id === detail.id) {
    store.selectedItem = detail;
  }
  store.allItem = store.allItem.map((vaultItem) => (vaultItem.id === detail.id ? { ...vaultItem, revision: detail.revision, certificateAuthority: detail.certificateAuthority } : vaultItem));
}

// setSSHCertificateAuthority makes the selected SSH key a certificate authority with policy, or changes its policy (docs/docs/security/ssh-agent.md#ssh-certificates).
export async function setSSHCertificateAuthority(policy: SSHCertificatePolicy): Promise<boolean> {
  const itemID = store.selectedItem?.id ?? "";
  const saved = await runAction(() => api.setSSHCertificateAuthority(store.selectedVaultID, itemID, policy));
  if (!saved) {
    return false;
  }
  const wasAuthority = !!store.selectedItem?.certificateAuthority;
  replaceSelectedSSHKey(saved);
  showNotice(wasAuthority ? "Policy saved" : "This key is now a certificate authority");
  return true;
}

export async function removeSSHCertificateAuthority(): Promise<boolean> {
  const itemID = store.selectedItem?.id ?? "";
  const saved = await runAction(() => api.removeSSHCertificateAuthority(store.selectedVaultID, itemID));
  if (!saved) {
    return false;
  }
  replaceSelectedSSHKey(saved);
  showNotice("This key is no longer a certificate authority");
  return true;
}

// loadSSHCertificateAuthorities lists the authorities the user can see, those they may issue with first.
export async function loadSSHCertificateAuthorities(): Promise<SSHCertificateAuthoritySummary[]> {
  return (await runAction(() => api.listAllSSHCertificateAuthority())) ?? [];
}

// issueSSHCertificate signs a certificate for the selected SSH key; the key then shows it, and the agent offers it.
export async function issueSSHCertificate(issue: Omit<SSHCertificateIssue, "keyVaultId" | "keyItemId">): Promise<IssuedSSHCertificate | undefined> {
  const keyItemID = store.selectedItem?.id ?? "";
  const issued = await runAction(() => api.issueSSHCertificate({ ...issue, keyVaultId: store.selectedVaultID, keyItemId: keyItemID }));
  if (!issued) {
    return undefined;
  }
  replaceSelectedSSHKey(issued.key);
  showNotice("Certificate issued");
  return issued;
}

export function startEditingItem(): void {
  if (store.selectedItem) {
    store.editorMode = "edit";
  }
}

export function cancelEditing(): Promise<void> {
  return afterDiscardingDraft(() => {
    store.editorMode = "view";
  });
}

export async function saveItem(detail: ItemDetail): Promise<boolean> {
  const saved = await runAction(() => api.saveItem(store.selectedVaultID, detail));
  if (!saved) {
    return false;
  }
  const allItem = await runAction(() => api.listAllItem(store.listVaultID));
  if (allItem) {
    store.allItem = sortAllItem(allItem);
    updateSelectedVaultSummary();
    dropMissingTagFilter();
  }
  if (store.isAllItemsSelected) await loadAllItemReferences();
  store.selectedItem = saved;
  store.editorMode = "view";
  if (saved.isFavorite) {
    await loadAllFavoriteQuietly();
  }
  showNotice("Saved");
  return true;
}

// dropMissingTagFilter clears the tag filter once no item carries the tag any more, so the list never stays empty behind
// a tag the sidebar no longer shows.
function dropMissingTagFilter(): void {
  if (store.selectedTag !== "" && !store.allItem.some((vaultItem) => (vaultItem.tags ?? []).includes(store.selectedTag))) {
    store.selectedTag = "";
  }
}

export async function convertToSecureNote(): Promise<void> {
  if (!store.selectedItem) {
    return;
  }
  const converted = await runAction(() => api.convertToSecureNote(store.selectedVaultID, store.selectedItem?.id ?? ""));
  if (!converted) {
    return;
  }
  if (store.selectedVaultID === store.listVaultID) {
    store.allItem = store.allItem.map((vaultItem) => (vaultItem.id === converted.id ? { ...vaultItem, category: converted.category, revision: converted.revision, canConvertToSecureNote: false } : vaultItem));
  }
  if (store.selectedItem?.id === converted.id) {
    store.selectedItem = converted;
  }
  if (converted.isFavorite) {
    await loadAllFavoriteQuietly();
  }
  showNotice("Converted to a secure note");
}

// deleteItem deletes an item of vaultID, the selected vault unless the item comes from another vault's favorite.
export async function deleteItem(itemID: string, vaultID = store.selectedVaultID): Promise<boolean> {
  const deleted = await runAction(async () => {
    await api.deleteItem(vaultID, itemID);
    return true;
  });
  if (!deleted) {
    return false;
  }
  if (vaultID === store.listVaultID) {
    store.allItem = store.allItem.filter((vaultItem) => vaultItem.id !== itemID);
    updateSelectedVaultSummary();
    dropMissingTagFilter();
  } else {
    const vault = store.allVault.find((candidate) => candidate.id === vaultID);
    if (vault) {
      vault.itemCount = Math.max(0, vault.itemCount - 1);
    }
  }
  store.allFavorite = store.allFavorite.filter((favorite) => !(favorite.item.id === itemID && favorite.vaultId === vaultID));
  store.allItemReference = store.allItemReference.filter((reference) => !(reference.item.id === itemID && reference.vaultId === vaultID));
  if (vaultID === store.selectedVaultID && store.selectedItem?.id === itemID) {
    store.selectedItem = null;
    store.editorMode = "view";
  }
  showNotice("Deleted", "done", { label: "Undo", run: () => void undoDeletion(vaultID, itemID) });
  return true;
}

// undoDeletion restores an item the user just deleted; a refusal shows in the notice, where Undo was.
async function undoDeletion(vaultID: string, itemID: string): Promise<void> {
  if (!(await restoreItem(vaultID, itemID)) && store.errorMessage) {
    showNotice(store.errorMessage, "error");
    store.errorMessage = "";
  }
}

// restoreItem brings a recently deleted item back into its vault with its ID.
export async function restoreItem(vaultID: string, itemID: string): Promise<boolean> {
  const restored = await runAction(() => api.restoreItem(vaultID, itemID));
  if (!restored) {
    return false;
  }
  store.allTrashedItem = store.allTrashedItem.filter((trashedItem) => trashedItem.item.id !== itemID);
  const vault = store.allVault.find((candidate) => candidate.id === vaultID);
  if (vault) {
    vault.itemCount += 1;
  }
  if (vaultID === store.listVaultID && !store.isFavoritesSelected) {
    await reloadSelectedVaultItems();
  }
  if (store.isAllItemsSelected) await loadAllItemReferences();
  if (restored.isFavorite) await loadAllFavoriteQuietly();
  showNotice(`Restored ${restored.title}`);
  return true;
}

// openRecentlyDeleted lists the items deleted from a vault in the last 30 days, which can be restored.
export async function openRecentlyDeleted(vaultID: string): Promise<void> {
  store.errorMessage = "";
  store.allTrashedItem = [];
  store.recentlyDeletedVaultID = vaultID;
  const allTrashedItem = await runAction(() => api.listAllTrashedItem(vaultID));
  if (allTrashedItem && store.recentlyDeletedVaultID === vaultID) {
    store.allTrashedItem = allTrashedItem;
  }
}

export function closeRecentlyDeleted(): void {
  store.recentlyDeletedVaultID = "";
  store.allTrashedItem = [];
  store.errorMessage = "";
}

// reloadSelectedVaultItems lists the vault on screen again, as summaries without secrets.
async function reloadSelectedVaultItems(): Promise<void> {
  if (store.isAllItemsSelected) {
    await loadAllItemReferences();
    return;
  }
  const allItem = await runAction(() => api.listAllItem(store.listVaultID));
  if (allItem) {
    store.allItem = sortAllItem(allItem);
    updateSelectedVaultSummary();
  }
}

// loadItemVersions lists an item's history, newest first; undefined after an error, which store.errorMessage shows.
export function loadItemVersions(vaultID: string, itemID: string): Promise<ItemVersionList | undefined> {
  return runAction(() => api.listItemVersions(vaultID, itemID));
}

// loadItemVersion returns one version of an item with its values.
export function loadItemVersion(vaultID: string, itemID: string, revision: string): Promise<ItemDetail | undefined> {
  return runAction(() => api.getItemVersion(vaultID, itemID, revision));
}

// restoreItemVersion saves a version as the item's current one, shows it, and lists the vault on screen again.
export async function restoreItemVersion(vaultID: string, itemID: string, revision: string): Promise<boolean> {
  const restored = await runAction(() => api.restoreItemVersion(vaultID, itemID, revision));
  if (!restored) {
    return false;
  }
  if (vaultID === store.listVaultID || store.isAllItemsSelected) {
    await reloadSelectedVaultItems();
  }
  if (vaultID === store.selectedVaultID && store.selectedItem?.id === itemID) {
    store.selectedItem = restored;
  }
  if (restored.isFavorite) {
    await loadAllFavoriteQuietly();
  }
  showNotice("Version restored");
  return true;
}

// retryReads reads every vault and the one on screen again, after a recovery action or when the user retries.
export async function retryReads(): Promise<void> {
  await loadAllVault();
  if (store.isAllItemsSelected) {
    await loadAllItemReferences();
    return;
  }
  if (store.allVault.some((vault) => vault.id === store.listVaultID)) {
    await reloadSelectedVaultItems();
  }
}

// moveItem moves an item of vaultID to targetVaultID; it keeps its ID, so it stays a favorite.
export async function moveItem(vaultID: string, itemID: string, targetVaultID: string): Promise<boolean> {
  const moved = await runAction(() => api.moveItem(vaultID, itemID, targetVaultID));
  if (!moved) {
    return false;
  }
  if (vaultID === store.listVaultID) {
    store.allItem = store.allItem.filter((vaultItem) => vaultItem.id !== itemID);
    dropMissingTagFilter();
  } else if (targetVaultID === store.listVaultID) {
    await reloadSelectedVaultItems();
  }
  for (const vault of store.allVault) {
    if (vault.id === vaultID) {
      vault.itemCount = Math.max(0, vault.itemCount - 1);
    } else if (vault.id === targetVaultID) {
      vault.itemCount += 1;
    }
  }
  if (vaultID === store.selectedVaultID && store.selectedItem?.id === itemID) {
    store.selectedItem = null;
    store.editorMode = "view";
  }
  await loadAllFavoriteQuietly();
  if (store.isAllItemsSelected) await loadAllItemReferences();
  const targetName = store.allVault.find((vault) => vault.id === targetVaultID)?.name ?? "the vault";
  showNotice(`Moved ${moved.title} to ${targetName}`);
  return true;
}

// duplicateItem saves a copy of the item in its vault and opens the copy when that vault is on screen.
export async function duplicateItem(vaultID: string, itemID: string): Promise<boolean> {
  const copied = await runAction(() => api.duplicateItem(vaultID, itemID));
  if (!copied) {
    return false;
  }
  const vault = store.allVault.find((candidate) => candidate.id === vaultID);
  if (vault) {
    vault.itemCount += 1;
  }
  if (vaultID === store.listVaultID && !store.isFavoritesSelected) {
    store.selectedVaultID = vaultID;
    await reloadSelectedVaultItems();
    store.selectedItem = copied;
    store.editorMode = "view";
  }
  if (store.isAllItemsSelected) await loadAllItemReferences();
  showNotice(`Duplicated as ${copied.title}`);
  return true;
}

export async function deletePasskey(credentialID: string): Promise<boolean> {
  if (!store.selectedItem) {
    return false;
  }
  const itemID = store.selectedItem.id;
  const updated = await runAction(() => api.deletePasskey(store.selectedVaultID, itemID, credentialID));
  if (updated) {
    if (store.selectedVaultID === store.listVaultID) {
    store.allItem = store.allItem.map((vaultItem) => (vaultItem.id === itemID ? { ...vaultItem, passkeys: updated.passkeys } : vaultItem));
    }
    if (store.selectedItem?.id === itemID) {
      store.selectedItem = updated;
    }
    showNotice("Passkey deleted");
  }
  return !!updated;
}

// applyAttachmentChange shows the item an attachment change saved, in the list and as the selection.
function applyAttachmentChange(itemID: string, updated: ItemDetail): void {
  if (store.selectedVaultID === store.listVaultID) {
    store.allItem = store.allItem.map((vaultItem) =>
      vaultItem.id === itemID ? { ...vaultItem, revision: updated.revision, attachments: updated.attachments } : vaultItem,
    );
  }
  if (store.selectedItem?.id === itemID) {
    store.selectedItem = updated;
  }
}

// addAttachment asks for a file in a native dialog, encrypts it and attaches it to the selected item.
export async function addAttachment(): Promise<void> {
  if (!store.selectedItem) {
    return;
  }
  const itemID = store.selectedItem.id;
  const before = (store.selectedItem.attachments ?? []).length;
  const updated = await runAction(() => api.addAttachment(store.selectedVaultID, itemID));
  store.attachmentProgress = null;
  if (updated) {
    applyAttachmentChange(itemID, updated);
    if ((updated.attachments ?? []).length > before) {
      showNotice("File attached");
    }
  }
}

// saveAttachment asks where to save an attachment in a native dialog, then downloads and verifies it there.
export async function saveAttachment(attachmentID: string): Promise<void> {
  if (!store.selectedItem) {
    return;
  }
  const itemID = store.selectedItem.id;
  const path = await runAction(() => api.saveAttachment(store.selectedVaultID, itemID, attachmentID));
  store.attachmentProgress = null;
  if (path) {
    store.savedAttachment = { attachmentID, path };
    showNotice("Attachment saved");
  }
}

export async function revealSavedAttachment(): Promise<void> {
  const saved = store.savedAttachment;
  if (saved) {
    await runAction(() => api.revealSavedAttachment(saved.path));
  }
}

// showAttachmentProgress shows an upload's or download's progress until it ends.
export function showAttachmentProgress(progress: AttachmentProgress | null): void {
  store.attachmentProgress = progress && progress.done < progress.total ? progress : null;
}

// showDroppedAttachments shows the item after files dropped on it were attached, or why they were not.
export function showDroppedAttachments(result: AttachmentsDropped | null): void {
  store.attachmentProgress = null;
  if (!result) {
    return;
  }
  if (result.error) {
    showNotice(getErrorMessage(new Error(result.error)), "error");
    return;
  }
  const updated = result.item ? normalizeDroppedItem(result.item) : null;
  if (!updated || result.vaultID !== store.selectedVaultID) {
    return;
  }
  const before = store.allItem.find((vaultItem) => vaultItem.id === result.itemID)?.attachments?.length ?? 0;
  applyAttachmentChange(result.itemID, updated);
  if ((updated.attachments ?? []).length > before) {
    showNotice("Files attached");
  }
}

function normalizeDroppedItem(item: NonNullable<AttachmentsDropped["item"]>): ItemDetail {
  return { ...item, urls: item.urls ?? [], tags: item.tags ?? [], fields: item.fields ?? [], passkeys: item.passkeys ?? [], androidApps: item.androidApps ?? [] };
}

export async function removeAttachment(attachmentID: string): Promise<boolean> {
  if (!store.selectedItem) {
    return false;
  }
  const itemID = store.selectedItem.id;
  const updated = await runAction(() => api.removeAttachment(store.selectedVaultID, itemID, attachmentID));
  if (updated) {
    applyAttachmentChange(itemID, updated);
    showNotice("Attachment removed");
  }
  return !!updated;
}

export async function copyField(fieldName: string, label: string): Promise<void> {
  if (store.selectedItem) {
    await copyItemField(store.selectedVaultID, store.selectedItem.id, fieldName, label);
  }
}

// copyItemField copies a field of any vault's item, such as a favorite's from another vault, without selecting it.
export async function copyItemField(vaultID: string, itemID: string, fieldName: string, label: string): Promise<void> {
  const copied = await runAction(async () => {
    await api.copyField(vaultID, itemID, fieldName);
    return true;
  });
  if (copied) {
    showNotice(describeCopy(label));
  } else {
    showCopyFailure();
  }
}

export async function copySecretReference(fieldName: string): Promise<void> {
  if (!store.selectedItem) {
    return;
  }
  const itemID = store.selectedItem.id;
  const reference = await runAction(() => api.copySecretReference(store.selectedVaultID, itemID, fieldName));
  if (reference) {
    showNotice(`Copied ${reference}.`);
  } else {
    showCopyFailure();
  }
}

// openWebsite only opens http(s) links, so stored items cannot launch other URL schemes.
export async function openWebsite(link: string): Promise<void> {
  const normalizedLink = link.includes("://") ? link : `https://${link}`;
  let protocol = "";
  try {
    protocol = new URL(normalizedLink).protocol;
  } catch {
    protocol = "";
  }
  if (protocol !== "https:" && protocol !== "http:") {
    store.errorMessage = "Only http and https websites can be opened";
    return;
  }
  await runAction(() => api.openURL(normalizedLink));
}

export function getSelectedVault(): VaultSummary | undefined {
  return store.allVault.find((vault) => vault.id === store.selectedVaultID);
}

export function getFirstName(member: { name: string; email: string }): string {
  return member.name.trim().split(/\s+/)[0] || member.email;
}

export async function loadSharing(): Promise<void> {
  const vaultID = store.selectedVaultID;
  const organizationID = getSelectedVault()?.organizationId;
  if (organizationID) {
    const organization = await runAction(() => api.getOrganization(organizationID), "load");
    if (organization) {
      store.organizationByID = { ...store.organizationByID, [organizationID]: organization };
    }
    return;
  }
  const result = await runAction(() => Promise.all([api.listAllVaultMember(vaultID), api.listAllShareInvitation()]), "load");
  if (result && vaultID === store.selectedVaultID) {
    [store.allVaultMember, store.shareInvitations] = result;
  }
}

export async function openSharing(): Promise<void> {
  store.allVaultMember = [];
  store.sharingErrors = {};
  store.isSharingOpen = true;
  await loadSharing();
}

// shareSelectedVault opens the selected vault's sharing panel. A personal vault is never shared, so the new-vault form
// opens instead, for a vault to share.
async function shareSelectedVault(): Promise<void> {
  if ((getSelectedVault()?.type ?? "personal") === "personal") {
    store.isCreatingVault = true;
    return;
  }
  await openSharing();
}

export function closeSharing(): void {
  store.isSharingOpen = false;
  store.errorMessage = "";
  store.sharingErrors = {};
}

// shareVault sends a share invitation; the server answers the same whether or not the email has an account.
export async function shareVault(email: string, role: VaultRole, vaultID = store.selectedVaultID, errorKey = "invite"): Promise<boolean> {
  const shared = await runAction(async () => {
    await api.shareVault(vaultID, email, role);
    return true;
  }, errorKey);
  if (shared) {
    if (vaultID === store.selectedVaultID) await loadSharing();
    else await loadShareInvitationsQuietly();
    showNotice(`Invitation sent to ${email.trim().toLowerCase()}`);
  }
  return shared === true;
}

export function getAllSentShareInvitation(vaultID: string): SentShareInvitation[] {
  return store.shareInvitations.sent.filter((invitation) => invitation.vaultId === vaultID);
}

export async function acceptShareInvitation(invitation: ReceivedShareInvitation): Promise<boolean> {
  const accepted = await runAction(async () => {
    await api.acceptShareInvitation(invitation.id);
    return true;
  });
  await loadShareInvitationsQuietly();
  if (accepted) {
    showNotice(`Accepted. The vault appears once ${getFirstName({ name: invitation.invitedByName, email: invitation.invitedByEmail })}'s Hisar finishes sharing`);
  }
  return accepted === true;
}

export async function declineShareInvitation(invitation: ReceivedShareInvitation): Promise<boolean> {
  const declined = await runAction(async () => {
    await api.declineShareInvitation(invitation.id);
    return true;
  });
  await loadShareInvitationsQuietly();
  if (declined) {
    showNotice("Invitation declined");
  }
  return declined === true;
}

export async function cancelShareInvitation(invitation: SentShareInvitation): Promise<boolean> {
  const cancelled = await runAction(async () => {
    await api.cancelShareInvitation(invitation.id);
    return true;
  }, invitation.id);
  await loadShareInvitationsQuietly();
  if (cancelled) {
    showNotice(`Invitation to ${invitation.email} cancelled`);
  }
  return cancelled === true;
}

export async function confirmShareRecipient(invitation: SentShareInvitation): Promise<boolean> {
  const confirmed = await runAction(async () => {
    await api.confirmShareRecipient(invitation.id, invitation.reviewToken);
    return true;
  }, invitation.id);
  const confirmationError = store.errorMessage;
  await loadSharing();
  await loadShareInvitationsQuietly();
  if (!confirmed) store.errorMessage = confirmationError;
  if (confirmed) showNotice(`Shared ${invitation.vaultName} with ${invitation.email}`);
  return confirmed === true;
}

export async function changeVaultMemberRole(member: VaultMember, role: VaultRole): Promise<boolean> {
  const vaultID = store.selectedVaultID;
  const changed = await runAction(async () => {
    await api.changeVaultMemberRole(vaultID, member.accountId, role);
    return true;
  }, member.accountId);
  const refusal = store.errorMessage;
  await loadSharing();
  if (!changed) store.errorMessage = refusal;
  if (changed) {
    showNotice(`${getFirstName(member)} is now ${role === "owner" ? "an owner" : `a ${role}`}`);
  }
  return changed === true;
}

// removeVaultMember also reloads the items: the vault was re-encrypted, so every item has a new revision.
export async function removeVaultMember(member: VaultMember): Promise<boolean> {
  const vaultID = store.selectedVaultID;
  const removed = await runAction(async () => {
    await api.removeVaultMember(vaultID, member.accountId);
    return true;
  }, member.accountId);
  if (!removed) {
    return false;
  }
  await loadSharing();
  const allItem = await runAction(() => api.listAllItem(vaultID), member.accountId);
  if (allItem && vaultID === store.listVaultID) {
    store.allItem = sortAllItem(allItem);
    store.selectedItem = null;
    store.editorMode = "view";
  }
  showNotice(`Removed ${getFirstName(member)} and re-encrypted the vault`);
  return true;
}

// Organizations load quietly for the vault list and its banners; Settings → Organizations says why its list could not
// load, like the SSH agent section. A refused change shows the server's sentence in an alert named after the action.

export function getOrganizationName(organizationID: string): string {
  return store.organizations.organizations.find((organization) => organization.id === organizationID)?.name
    || `Organization ${organizationID.slice(0, 8)}`;
}

function applyOrganizations(organizations: Organizations): void {
  store.organizations = organizations;
  const allOrganizationID = new Set(organizations.organizations.map((organization) => organization.id));
  store.organizationByID = organizations.isCached ? {} : Object.fromEntries(Object.entries(store.organizationByID).filter(([organizationID]) => allOrganizationID.has(organizationID)));
  if (!allOrganizationID.has(store.selectedOrganizationID)) {
    store.selectedOrganizationID = "";
  }
}

async function loadOrganizationQuietly(organizationID: string): Promise<void> {
  try {
    const organization = await api.getOrganization(organizationID);
    if (store.status.state === "unlocked") {
      store.organizationByID = { ...store.organizationByID, [organizationID]: organization };
    }
  } catch {
    return;
  }
}

// refreshOrganizationsQuietly reloads the organizations with the invitations to them, the vaults waiting for a key (the
// backend first gives and re-encrypts what this app can), every organization this window loaded (Settings, a sharing
// panel, the new-vault form's Where) and the organizations on screen.
export async function refreshOrganizationsQuietly(): Promise<void> {
  try {
    const organizations = await api.listAllOrganization();
    if (store.status.state !== "unlocked") {
      return;
    }
    applyOrganizations(organizations);
    const waitingVaultKeys = await api.listAllWaitingVaultKey();
    if (store.status.state !== "unlocked") {
      return;
    }
    store.waitingVaultKeys = waitingVaultKeys;
  } catch {
    return;
  }
  const allReloadedOrganizationID = new Set(Object.keys(store.organizationByID));
  if (store.isSettingsOpen && store.selectedOrganizationID) {
    allReloadedOrganizationID.add(store.selectedOrganizationID);
  }
  const sharedOrganizationID = getSelectedVault()?.organizationId;
  if (store.isSharingOpen && sharedOrganizationID && store.organizations.organizations.some((organization) => organization.id === sharedOrganizationID)) {
    allReloadedOrganizationID.add(sharedOrganizationID);
  }
  for (const organizationID of allReloadedOrganizationID) {
    await loadOrganizationQuietly(organizationID);
  }
}

// loadOrganizations fills Settings → Organizations and keeps the reason there when the list could not load.
export async function loadOrganizations(): Promise<void> {
  try {
    const organizations = await api.listAllOrganization();
    if (store.status.state === "unlocked") {
      applyOrganizations(organizations);
      store.organizationsErrorMessage = "";
    }
  } catch (error) {
    store.organizationsErrorMessage = getErrorMessage(error);
  }
}

// loadAllOrganizationQuietly loads every organization with its teams, for the new-vault form's Where.
export async function loadAllOrganizationQuietly(): Promise<string> {
  try {
    const organizations = await api.listAllOrganization();
    if (store.status.state !== "unlocked") {
      return "Hisar is locked.";
    }
    if (organizations.isCached) {
      applyOrganizations(organizations);
      return "Connect to the Hisar server to load teams.";
    }
    const allOrganization = await Promise.all(organizations.organizations.map((organization) => api.getOrganization(organization.id)));
    if (store.status.state !== "unlocked") {
      return "Hisar is locked.";
    }
    applyOrganizations(organizations);
    for (const organization of allOrganization) {
      store.organizationByID = { ...store.organizationByID, [organization.id]: organization };
    }
    return "";
  } catch (error) {
    return getErrorMessage(error);
  }
}

export async function openOrganization(organizationID: string): Promise<void> {
  store.selectedOrganizationID = organizationID;
  const organization = await runAction(() => api.getOrganization(organizationID));
  if (organization) {
    store.organizationByID = { ...store.organizationByID, [organizationID]: organization };
  }
}

async function reloadAllVaultQuietly(): Promise<void> {
  try {
    const allVault = await api.listAllVault();
    if (store.status.state !== "unlocked") {
      return;
    }
    store.allVault = allVault;
    clearUnavailableItemVault();
    if (allVault.length > 0 && !allVault.some((vault) => vault.id === store.listVaultID)) {
      await selectVault(findPersonalVaultID(allVault));
    }
  } catch {
    return;
  }
}

// changeOrganization runs one change and refreshes the organizations on screen; isChangingAccess also reloads the vault
// list, as the change can give or take vaults and roles.
async function changeOrganization(title: string, change: () => Promise<unknown>, notice: string, isChangingAccess = false): Promise<boolean> {
  const isChanged = await runAction(async () => {
    await change();
    return true;
  });
  if (!isChanged && store.status.state === "unlocked") {
    store.organizationAlert = { title, message: store.errorMessage };
    store.errorMessage = "";
  }
  await refreshOrganizationsQuietly();
  if (isChanged && isChangingAccess) {
    await reloadAllVaultQuietly();
  }
  if (isChanged && notice) {
    showNotice(notice);
  }
  return isChanged === true;
}

export async function createOrganization(name: string): Promise<boolean> {
  let created: OrganizationSummary | undefined;
  const isCreated = await changeOrganization(`Couldn't create ${name.trim() || "the organization"}`, async () => (created = await api.createOrganization(name)), "");
  if (created) {
    await openOrganization(created.id);
  }
  return isCreated;
}

export async function renameOrganization(organization: Organization, name: string): Promise<boolean> {
  return changeOrganization(`Couldn't rename ${organization.name}`, () => api.renameOrganization(organization.id, name), `Renamed the organization to ${name.trim()}`);
}

export async function deleteOrganization(organization: Organization): Promise<boolean> {
  return changeOrganization(`Couldn't delete ${organization.name}`, () => api.deleteOrganization(organization.id), `Deleted ${organization.name}.`);
}

export async function leaveOrganization(organization: Organization): Promise<boolean> {
  return changeOrganization(`Couldn't leave ${organization.name}`, () => api.leaveOrganization(organization.id), `You left ${organization.name}.`, true);
}

// inviteToOrganization: the server answers the same whether or not the email has an account.
export async function inviteToOrganization(organization: Organization, email: string, role: OrganizationRole): Promise<boolean> {
  return changeOrganization(`Couldn't invite ${email.trim()} to ${organization.name}`, () => api.inviteToOrganization(organization.id, email, role), `Invitation sent to ${email.trim().toLowerCase()}`);
}

export async function cancelOrganizationInvitation(organization: Organization, invitation: SentOrganizationInvitation): Promise<boolean> {
  return changeOrganization(`Couldn't cancel the invitation to ${invitation.email} for ${organization.name}`, () => api.cancelOrganizationInvitation(organization.id, invitation.id), `Invitation to ${invitation.email} cancelled`);
}

export async function setOrganizationMemberRole(organization: Organization, member: OrganizationMember, role: OrganizationRole): Promise<boolean> {
  return changeOrganization(
    `Couldn't make ${getFirstName(member)} ${formatRoleWithArticle(role)} of ${organization.name}`,
    () => api.setOrganizationMemberRole(organization.id, member.accountId, role),
    `${getFirstName(member)} is now ${formatRoleWithArticle(role)}`,
  );
}

export async function removeOrganizationMember(organization: Organization, member: OrganizationMember): Promise<boolean> {
  return changeOrganization(
    `Couldn't remove ${getFirstName(member)} from ${organization.name}`,
    () => api.removeOrganizationMember(organization.id, member.accountId),
    `Removed ${getFirstName(member)} from ${organization.name}`,
    true,
  );
}

export async function createTeam(organization: Organization, name: string): Promise<boolean> {
  return changeOrganization(`Couldn't create ${name.trim() || "the team"} in ${organization.name}`, () => api.createTeam(organization.id, name), "");
}

export async function renameTeam(organization: Organization, team: Team, name: string): Promise<boolean> {
  return changeOrganization(`Couldn't rename ${team.name} in ${organization.name}`, () => api.renameTeam(organization.id, team.id, name), `Renamed the team to ${name.trim()}`);
}

export async function deleteTeam(organization: Organization, team: Team): Promise<boolean> {
  return changeOrganization(`Couldn't delete ${team.name} from ${organization.name}`, () => api.deleteTeam(organization.id, team.id), `Deleted ${team.name}.`, true);
}

export async function addTeamMember(organization: Organization, team: Team, member: OrganizationMember): Promise<boolean> {
  return changeOrganization(`Couldn't add ${getFirstName(member)} to ${team.name}`, () => api.addTeamMember(organization.id, team.id, member.accountId), `Added ${getFirstName(member)} to ${team.name}`, true);
}

export async function removeTeamMember(organization: Organization, team: Team, member: TeamMember): Promise<boolean> {
  return changeOrganization(`Couldn't remove ${getFirstName(member)} from ${team.name}`, () => api.removeTeamMember(organization.id, team.id, member.accountId), `Removed ${getFirstName(member)} from ${team.name}`, true);
}

// giveVaultToTeam gives an organization vault to a team, or changes the role the team has it with.
export async function giveVaultToTeam(organization: Organization, team: Team, vaultID: string, role: VaultRole): Promise<boolean> {
  const isChange = team.vaults.some((teamVault) => teamVault.vaultId === vaultID);
  const vaultName = store.allVault.find((vault) => vault.id === vaultID)?.name || "the vault";
  return changeOrganization(
    isChange ? `Couldn't change ${team.name}'s role for ${vaultName}` : `Couldn't give ${vaultName} to ${team.name}`,
    () => api.giveVaultToTeam(organization.id, team.id, vaultID, role),
    isChange ? `${team.name} is now ${formatRoleWithArticle(role)} of the vault` : `Gave the vault to ${team.name}`,
    true,
  );
}

export async function takeVaultFromTeam(organization: Organization, team: Team, teamVault: TeamVault): Promise<boolean> {
  return changeOrganization(
    `Couldn't take ${teamVault.canOpen ? teamVault.name : "the vault"} back from ${team.name}`,
    () => api.takeVaultFromTeam(organization.id, team.id, teamVault.vaultId),
    `Took ${teamVault.canOpen ? teamVault.name : "the vault"} back from ${team.name}`,
    true,
  );
}

export async function acceptOrganizationInvitation(invitation: OrganizationInvitation): Promise<boolean> {
  const accepted = await runAction(async () => {
    await api.acceptOrganizationInvitation(invitation.id);
    return true;
  });
  await refreshOrganizationsQuietly();
  if (accepted) {
    showNotice(`You joined ${invitation.organizationName}. Its vaults appear once an admin adds you to a team.`);
  }
  return accepted === true;
}

export async function declineOrganizationInvitation(invitation: OrganizationInvitation): Promise<boolean> {
  const declined = await runAction(async () => {
    await api.declineOrganizationInvitation(invitation.id);
    return true;
  });
  await refreshOrganizationsQuietly();
  if (declined) {
    showNotice("Invitation declined");
  }
  return declined === true;
}

// describeTeamVault names a team's vault, or says this device has no key for it.
export function describeTeamVault(teamVault: TeamVault): string {
  return teamVault.canOpen ? teamVault.name : "A vault you can't open";
}

// OrganizationVault is a vault of an organization with the names of the teams that have it; name is "" when this
// device has no key for it.
export interface OrganizationVault {
  vaultId: string;
  name: string;
  canOpen: boolean;
  allTeamName: string[];
}

// listAllOrganizationVault lists the vaults the organization's teams have and those this device opens, named first.
export function listAllOrganizationVault(organization: Organization): OrganizationVault[] {
  const vaultByID = new Map<string, OrganizationVault>();
  for (const team of organization.teams) {
    for (const teamVault of team.vaults) {
      const organizationVault = vaultByID.get(teamVault.vaultId) ?? { vaultId: teamVault.vaultId, name: teamVault.name, canOpen: teamVault.canOpen, allTeamName: [] };
      organizationVault.allTeamName.push(team.name);
      vaultByID.set(teamVault.vaultId, organizationVault);
    }
  }
  for (const vault of store.allVault) {
    if (vault.organizationId === organization.id && !vaultByID.has(vault.id)) {
      vaultByID.set(vault.id, { vaultId: vault.id, name: vault.name, canOpen: true, allTeamName: [] });
    }
  }
  return [...vaultByID.values()].sort(
    (first, second) => Number(second.canOpen) - Number(first.canOpen) || first.name.localeCompare(second.name, undefined, { sensitivity: "base" }),
  );
}

export async function loadSettingsData(): Promise<void> {
  const result = await runAction(() => Promise.all([api.listAllPerson(), api.listAllDevice(), api.listAllShareInvitation()]));
  if (result) {
    [store.allPerson, store.allDevice, store.shareInvitations] = result;
  }
}

// invitePerson asks the server to email a sign-up invite; the answer does not say whether the person has an account.
export async function invitePerson(email: string): Promise<boolean> {
  const invited = await runAction(async () => {
    await api.invitePerson(email);
    return true;
  });
  if (invited) {
    showNotice(`Invitation sent to ${email.trim().toLowerCase()}`);
  }
  return invited === true;
}

export async function revokeDevice(device: Device): Promise<boolean> {
  const revoked = await runAction(async () => {
    await api.revokeDevice(device.id);
    return true;
  });
  if (!revoked) {
    return false;
  }
  const allDevice = await runAction(() => api.listAllDevice());
  if (allDevice) {
    store.allDevice = allDevice;
  }
  showNotice(`${device.name} was signed out`);
  return true;
}

// SSH agent actions report errors inside the settings section, not as a page error.
export async function loadSSHAgentStatus(): Promise<void> {
  try {
    store.sshAgentStatus = await api.getSSHAgentStatus();
    store.sshAgentErrorMessage = "";
  } catch (error) {
    store.sshAgentErrorMessage = getErrorMessage(error);
  }
}

async function changeSSHConfig(change: () => Promise<SSHAgentStatus>, notice: string): Promise<void> {
  store.isBusy = true;
  try {
    const status = await change();
    store.sshAgentStatus = status;
    store.sshAgentErrorMessage = "";
    showNotice(status.backupPath ? `${notice}; backup saved` : notice);
  } catch (error) {
    const message = getErrorMessage(error);
    await loadSSHAgentStatus();
    store.sshAgentErrorMessage = message;
  } finally {
    store.isBusy = false;
  }
}

export async function configureSSHConfig(): Promise<void> {
  await changeSSHConfig(() => api.configureSSHConfig(), "SSH now uses Hisar");
}

export async function removeSSHConfig(): Promise<void> {
  await changeSSHConfig(() => api.removeSSHConfig(), "Removed Hisar from the SSH config");
}

export async function setCompactSSHApproval(isCompact: boolean): Promise<void> {
  await changeSSHConfig(() => api.setCompactSSHApproval(isCompact), isCompact ? "SSH approvals now show as a compact card" : "SSH approvals now show the full dialog");
}

export async function setPhoneApproval(isEnabled: boolean): Promise<void> {
  await changeSSHConfig(() => api.setPhoneApproval(isEnabled), isEnabled ? "Your smart device can now approve requests" : "Requests are approved only on this Mac");
}

export async function setSigningRemember(seconds: number): Promise<void> {
  const notice = seconds > 0 ? "Commit signing dialogs can now remember an app and repository" : "Every commit signature asks again";
  await changeSSHConfig(() => api.setSigningRemember(seconds), notice);
}

export async function setSSHRemember(seconds: number): Promise<void> {
  const notice = seconds < 0 ? "Remembered SSH approvals now last until Hisar locks" : "Remembered SSH approvals now last 1 hour";
  await changeSSHConfig(() => api.setSSHRemember(seconds), notice);
}

export function showBrowserPairing(request: BrowserPairingRequest | null): void {
  if (!request) {
    browserPairingGeneration++;
    store.browserPairing = null;
    if (store.browserStatus) store.browserStatus.pendingPairing = null;
  } else void restoreBrowserPairing();
}

export async function cancelBrowserPairing(): Promise<void> {
  showBrowserPairing(null);
  await api.cancelBrowserPairing().catch(() => undefined);
}

export async function loadBrowserStatus(): Promise<void> {
  const generation = sessionGeneration;
  const pairingGeneration = browserPairingGeneration;
  try {
    const status = await api.getBrowserStatus();
    if (generation === sessionGeneration && pairingGeneration === browserPairingGeneration) store.browserStatus = status;
  } catch {
    if (generation === sessionGeneration && pairingGeneration === browserPairingGeneration) store.browserStatus = null;
  }
}

// restoreBrowserPairing shows a pairing that started before the window loaded; later ones arrive as events.
export async function restoreBrowserPairing(): Promise<void> {
  const generation = sessionGeneration;
  const pairingGeneration = ++browserPairingGeneration;
  await loadBrowserStatus();
  if (generation === sessionGeneration && pairingGeneration === browserPairingGeneration && store.status.state === "unlocked") store.browserPairing = store.browserStatus?.pendingPairing ?? null;
}

export async function removePairedBrowser(instanceID: string): Promise<boolean> {
  const browserStatus = await runAction(() => api.removePairedBrowser(instanceID));
  if (!browserStatus) {
    return false;
  }
  store.browserStatus = browserStatus;
  showNotice("Browser removed; it must be paired again to use Hisar");
  return true;
}

export async function setAutoLock(seconds: number): Promise<void> {
  const status = await runAction(() => api.setAutoLock(seconds));
  if (status) {
    store.status = status;
  }
}

export async function setExactHostMatch(isExactHostMatch: boolean): Promise<void> {
  const browserStatus = await runAction(() => api.setExactHostMatch(isExactHostMatch));
  if (browserStatus) {
    store.browserStatus = browserStatus;
  }
}

// Command-line tool actions report errors inside the settings section, like the SSH agent's.
export async function loadCommandLineStatus(): Promise<void> {
  try {
    store.commandLineStatus = await api.getCommandLineStatus();
    store.commandLineErrorMessage = "";
  } catch (error) {
    store.commandLineErrorMessage = getErrorMessage(error);
  }
}

async function changeCommandLine(change: () => Promise<CommandLineStatus>, notice: string): Promise<void> {
  store.isBusy = true;
  try {
    store.commandLineStatus = await change();
    store.commandLineErrorMessage = "";
    showNotice(notice);
  } catch (error) {
    const message = getErrorMessage(error);
    await loadCommandLineStatus();
    store.commandLineErrorMessage = message;
  } finally {
    store.isBusy = false;
  }
}

export async function installCommandLineTool(): Promise<void> {
  await changeCommandLine(() => api.installCommandLineTool(), "Installed the hisar command");
}

export async function uninstallCommandLineTool(): Promise<void> {
  await changeCommandLine(() => api.uninstallCommandLineTool(), "Removed the hisar command");
}

// setCommandLineIntegration reloads the launchers too: turning the integration off ends every approval.
export async function setCommandLineIntegration(isEnabled: boolean): Promise<void> {
  await changeCommandLine(
    () => api.setCommandLineIntegration(isEnabled),
    isEnabled ? "hisar can use Hisar after you approve each terminal" : "hisar signs in on its own now",
  );
  await loadLauncherApps();
}

export async function loadLauncherApps(): Promise<void> {
  try {
    store.allLauncherApp = await api.listAllLauncherApp();
  } catch (error) {
    store.commandLineErrorMessage = getErrorMessage(error);
  }
}

export async function revokeLauncherApp(launcherApp: LauncherApp): Promise<void> {
  store.isBusy = true;
  try {
    store.allLauncherApp = await api.revokeLauncherApp(launcherApp.path);
    store.commandLineErrorMessage = "";
    showNotice(`${launcherApp.name} asks again the next time it uses Hisar`);
  } catch (error) {
    store.commandLineErrorMessage = getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

// Coding agent settings report errors inside their section, like the command-line tool's.
export async function loadAgentVaults(): Promise<void> {
  try {
    store.allAgentVaultID = await api.listAllAgentVaultID();
    store.agentErrors.vaults = "";
  } catch (error) {
    store.agentErrors.vaults = getErrorMessage(error);
  }
}

export async function setVaultAvailableToAgents(vault: VaultSummary, isAvailable: boolean): Promise<void> {
  store.isBusy = true;
  try {
    store.allAgentVaultID = await api.setVaultAvailableToAgents(vault.id, isAvailable);
    store.agentErrors.vaults = "";
    showNotice(isAvailable ? `Coding agents can use ${vault.name} after you approve` : `${vault.name} is invisible to coding agents now`);
  } catch (error) {
    const message = getErrorMessage(error);
    await loadAgentVaults();
    store.agentErrors.vaults = message;
  } finally {
    store.isBusy = false;
  }
}

export async function loadAgentSessions(): Promise<void> {
  await Promise.all([
    api.listAllAgentSession().then(
      (sessions) => { store.allAgentSession = sessions; store.agentErrors.sessions = ""; },
      (error) => { store.agentErrors.sessions = getErrorMessage(error); },
    ),
    api.listAllAgentHost().then(
      (hosts) => { store.allAgentHost = hosts; store.agentErrors.hosts = ""; },
      (error) => { store.agentErrors.hosts = getErrorMessage(error); },
    ),
    api.listAllAgentGrant().then(
      (grants) => { store.allAgentGrant = grants; store.agentErrors.grants = ""; },
      (error) => { store.agentErrors.grants = getErrorMessage(error); },
    ),
  ]);
}

export async function revokeAgentGrant(grant: AgentGrant): Promise<void> {
  store.isBusy = true;
  try {
    store.allAgentGrant = await api.revokeAgentGrant(grant.id);
    store.agentErrors.grants = "";
    showNotice(`${grant.harnessName} asks again the next time it needs ${grant.name}`);
  } catch (error) {
    store.agentErrors.grants = getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

export async function loadAgentSignIn(): Promise<void> {
  try {
    store.agentSignIn = await api.getAgentSignIn();
    store.agentErrors.signIn = "";
  } catch (error) {
    store.agentErrors.signIn = getErrorMessage(error);
  }
}

export async function loadAlwaysAgentAccessWhileLocked(): Promise<void> {
  try {
    store.alwaysAgentAccessWhileLocked = await api.getAlwaysAgentAccessWhileLocked();
    store.agentErrors.alwaysWhileLocked = "";
  } catch (error) {
    store.agentErrors.alwaysWhileLocked = getErrorMessage(error);
  }
}

export async function setAlwaysAgentAccessWhileLocked(isEnabled: boolean): Promise<void> {
  store.isBusy = true;
  try {
    store.alwaysAgentAccessWhileLocked = await api.setAlwaysAgentAccessWhileLocked(isEnabled);
    store.agentErrors.alwaysWhileLocked = "";
  } catch (error) {
    await loadAlwaysAgentAccessWhileLocked();
    store.agentErrors.alwaysWhileLocked = getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

export async function setAgentSignInEnabled(isEnabled: boolean): Promise<void> {
  store.isBusy = true;
  try {
    store.agentSignIn = await api.setAgentSignInEnabled(isEnabled);
    store.agentErrors.signIn = "";
    showNotice(isEnabled ? "Coding agents can ask Hisar to sign in to websites" : "Coding agents can no longer ask Hisar to sign in");
  } catch (error) {
    const message = getErrorMessage(error);
    await loadAgentSignIn();
    store.agentErrors.signIn = message;
  } finally {
    store.isBusy = false;
  }
}

export async function revokeAgentSession(session: AgentSession): Promise<void> {
  store.isBusy = true;
  try {
    store.allAgentSession = await api.revokeAgentSession(session.pid, session.startTime);
    store.agentErrors.sessions = "";
    showNotice(`${describeAgentSession(session)} asks again the next time it uses a secret`);
  } catch (error) {
    store.agentErrors.sessions = getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

export async function forgetAgentHost(host: AgentHost): Promise<void> {
  store.isBusy = true;
  try {
    store.allAgentHost = await api.forgetAgentHost(host.path, host.teamID);
    store.agentErrors.hosts = "";
    showNotice(`${host.name} shares one approval for its command-line requests again`);
  } catch (error) {
    store.agentErrors.hosts = getErrorMessage(error);
  } finally {
    store.isBusy = false;
  }
}

// handleUnlockedElsewhere follows an unlock from the approval window.
export async function handleUnlockedElsewhere(): Promise<void> {
  if (store.status.state !== "unlocked") {
    await loadStatus();
  }
}

export async function loadUpdateStatus(): Promise<void> {
  try {
    store.updateStatus = await api.getUpdateStatus();
  } catch {
    store.updateStatus = null;
  }
}

export async function checkForUpdates(): Promise<void> {
  const updateStatus = await runAction(() => api.checkForUpdates());
  if (updateStatus) {
    store.updateStatus = updateStatus;
    if (!updateStatus.isNotifyOnly) {
      showNotice("Checking for updates…");
    } else if (updateStatus.availableVersion) {
      showNotice(`Hisar ${updateStatus.availableVersion} is available`);
    } else {
      showNotice("Hisar is up to date");
    }
  }
}

// installUpdate downloads, verifies and installs the version a check found. An AppImage update quits Hisar and starts
// the new version; a package or a Flatpak bundle opens in the system's software installer.
export async function installUpdate(): Promise<void> {
  const availableVersion = store.updateStatus?.availableVersion;
  const installKind = store.updateStatus?.installKind;
  showNotice(`Downloading Hisar ${availableVersion}…`);
  const updateStatus = await runAction(() => api.installUpdate());
  if (updateStatus) {
    store.updateStatus = updateStatus;
    if (installKind !== "appimage") {
      showNotice(`Hisar ${availableVersion} is verified. Install it in your software installer, then open Hisar again.`);
    }
  }
}

export async function setAutomaticUpdateCheck(isEnabled: boolean): Promise<void> {
  const updateStatus = await runAction(() => api.setAutomaticUpdateCheck(isEnabled));
  if (updateStatus) {
    store.updateStatus = updateStatus;
  }
}

export async function copyText(text: string, label: string): Promise<void> {
  const copied = await runAction(async () => {
    await api.copyText(text);
    return true;
  });
  if (copied) {
    showNotice(describeCopy(label));
  } else {
    showCopyFailure();
  }
}

function resetImport(): void {
  store.isImportOpen = false;
  store.importStep = "choose";
  store.importPreview = null;
  store.importProgress = null;
  store.isImportFileDeleted = false;
}

export async function openImport(): Promise<void> {
  resetImport();
  store.isSettingsOpen = false;
  store.isSharingOpen = false;
  store.errorMessage = "";
  store.isImportOpen = true;
  if (store.allImportFormat.length === 0) {
    store.allImportFormat = (await runAction(() => api.listAllImportFormat())) ?? [];
  }
}

export function closeImport(): void {
  if (store.importStep === "saving" && (store.isBusy || !store.errorMessage)) {
    return;
  }
  if (store.importPreview || store.importProgress) {
    api.cancelImport().catch(() => undefined);
  }
  resetImport();
  store.errorMessage = "";
}

export function getAllEditableVault(): VaultSummary[] {
  return store.allVault.filter((vault) => vault.role !== "reader");
}

export async function chooseImportFile(vaultID: string, format: string): Promise<boolean> {
  const preview = await runAction(() => api.chooseImportFile(vaultID, format));
  if (!preview?.fileName) {
    return false;
  }
  store.importPreview = preview;
  store.importStep = preview.isPassphraseRequired ? "passphrase" : "preview";
  return true;
}

// chooseImportKeyFile picks the key file of the waiting KeePass database; removeImportKeyFile forgets it.
export async function chooseImportKeyFile(): Promise<void> {
  const preview = await runAction(() => api.chooseImportKeyFile());
  if (preview) {
    store.importPreview = preview;
  }
}

export async function removeImportKeyFile(): Promise<void> {
  const preview = await runAction(() => api.removeImportKeyFile());
  if (preview) {
    store.importPreview = preview;
  }
}

// openImportFile opens the waiting encrypted Hisar export, KeePass database or password-protected Bitwarden export; a
// wrong password keeps the password step, with the error.
export async function openImportFile(passphrase: string): Promise<boolean> {
  const preview = await runAction(() => api.openImportFile(passphrase));
  if (!preview) {
    return false;
  }
  store.importPreview = preview;
  store.importStep = "preview";
  return true;
}

export async function changeImportVault(vaultID: string): Promise<void> {
  const preview = await runAction(() => api.previewImport(vaultID));
  if (preview) {
    store.importPreview = preview;
  }
}

export async function mapImportGroup(groupID: string, vaultID: string): Promise<void> {
  const preview = await runAction(() => api.mapImportGroup(groupID, vaultID));
  if (preview) store.importPreview = preview;
}

export async function startImport(isSkippingDuplicate: boolean): Promise<void> {
  if (!store.importPreview) {
    return;
  }
  const vaultID = store.importPreview.vaultId;
  store.importStep = "saving";
  const progress = await runAction(() => api.startImport(vaultID, isSkippingDuplicate));
  if (!progress) {
    store.importStep = "preview";
    return;
  }
  store.importProgress = progress;
  await continueImport();
}

// continueImport saves the queued items batch by batch; after an error the user can continue where it stopped.
export async function continueImport(): Promise<void> {
  while (store.isImportOpen && store.importProgress && !store.importProgress.isDone) {
    const progress = await runAction(() => api.continueImport());
    if (!progress) {
      return;
    }
    store.importProgress = progress;
  }
  if (store.isImportOpen && store.importProgress?.isDone) {
    await finishImport(store.importProgress);
  }
}

async function finishImport(progress: ImportProgress): Promise<void> {
  store.importStep = "done";
  const allVault = await runAction(() => api.listAllVault());
  if (allVault) {
    store.allVault = allVault;
    clearUnavailableItemVault();
  }
  // A mixed import reports no single vault; the reviewed groups name every destination.
  const allDestinationID = [progress.vaultId, ...(store.importPreview?.groups ?? []).map((group) => group.vaultId)];
  if (store.listVaultID && allDestinationID.includes(store.listVaultID)) {
    const allItem = await runAction(() => api.listAllItem(store.listVaultID));
    if (allItem) {
      store.allItem = sortAllItem(allItem);
    }
  }
  await loadAllFavoriteQuietly();
  showNotice(`Imported ${progress.savedCount} ${progress.savedCount === 1 ? "item" : "items"} into ${progress.vaultName}`);
}

export async function deleteImportFile(): Promise<boolean> {
  const fileName = store.importProgress?.fileName ?? "the export file";
  const deleted = await runAction(async () => {
    await api.deleteImportFile();
    return true;
  });
  if (deleted) {
    store.isImportFileDeleted = true;
    showNotice(`Deleted ${fileName}`);
  }
  return deleted === true;
}

export async function loadAllShareLinkQuietly(): Promise<void> {
  try {
    const allShareLink = await api.listAllShareLink();
    if (store.status.state === "unlocked") {
      store.allShareLink = allShareLink;
    }
  } catch {
    return;
  }
}

export function getAllShareLinkForItem(vaultID: string, itemID: string): ShareLink[] {
  return store.allShareLink.filter((shareLink) => shareLink.vaultID === vaultID && shareLink.itemID === itemID);
}

export function hasShareableField(detail: ItemDetail): boolean {
  // A card's, an identity's, an API credential's, an address's and a software license's values come in card, identity,
  // apiCredential, address and softwareLicense, not in fields.
  const card = detail.card;
  const allCardValue = card ? [card.cardholder, card.type, card.number, card.expiry, card.securityCode, card.pin, card.billingAddress] : [];
  const hasCardValue = card ? [...allCardValue, ...allAddressKey.map((key) => card[key])].some((value) => value) : false;
  const hasAddressValue = detail.address ? Object.values(detail.address).some((value) => value) : false;
  const hasLicenseValue = detail.softwareLicense ? Object.values(detail.softwareLicense).some((value) => value) : false;
  // A server's linked SSH key is not shared: the link names an item the recipient cannot open.
  const hasServerValue = detail.server ? Boolean(detail.server.host || detail.server.port) : false;
  const database = detail.database;
  const hasDatabaseValue = database ? [database.engine, database.host, database.port, database.name, database.options].some((value) => value) : false;
  const hasIdentityValue = detail.identity ? Object.values(detail.identity).some((value) => value) : false;
  const credential = detail.apiCredential;
  const hasCredentialValue = credential ? [credential.service, credential.keyId, credential.secret, credential.host, credential.expiry].some((value) => value) : false;
  return Boolean(
    detail.username ||
      detail.password ||
      detail.notes ||
      detail.urls.length > 0 ||
      detail.fields.some((field) => field.value) ||
      hasCardValue ||
      hasIdentityValue ||
      hasCredentialValue ||
      hasAddressValue ||
      hasLicenseValue ||
      hasServerValue ||
      hasDatabaseValue,
  );
}

export async function openShareLinks(): Promise<void> {
  store.errorMessage = "";
  store.isShareLinksOpen = true;
  const allShareLink = await runAction(() => api.listAllShareLink());
  if (allShareLink) {
    store.allShareLink = allShareLink;
  }
}

export function closeShareLinks(): void {
  store.isShareLinksOpen = false;
  store.errorMessage = "";
}

export function openShareLinkSource(shareLink: ShareLink): Promise<void> {
  return afterDiscardingDraft(async () => {
    const version = ++navigationVersion;
    const result = await runAction(() => Promise.all([
      api.getItem(shareLink.vaultID, shareLink.itemID),
      api.listAllItem(shareLink.vaultID),
    ]));
    if (version !== navigationVersion || store.status.state !== "unlocked") return;
    if (!result) {
      store.errorMessage = `Source item unavailable. ${store.errorMessage}`;
      return;
    }
    const [detail, items] = result;
    store.selectedVaultID = shareLink.vaultID;
    store.allItem = sortAllItem(items);
    store.selectedItem = detail;
    store.isFavoritesSelected = false;
    store.searchQuery = "";
    store.selectedTag = "";
    store.editorMode = "view";
    closeShareLinks();
  });
}

export async function openItemShareLinkDialog(): Promise<void> {
  const selectedItem = store.selectedItem;
  if (!selectedItem) {
    return;
  }
  const vaultID = store.selectedVaultID;
  const allField = await runAction(() => api.listAllShareLinkField(vaultID, selectedItem.id));
  if (!allField) {
    return;
  }
  if (allField.length === 0) {
    store.errorMessage = "This item has nothing to share";
    return;
  }
  store.shareLinkDialog = { mode: "item", vaultID, itemID: selectedItem.id, title: selectedItem.title, allField };
}

export function openTextShareLinkDialog(): void {
  store.errorMessage = "";
  store.shareLinkDialog = { mode: "text", vaultID: "", itemID: "", title: "", allField: [] };
}

export function closeShareLinkDialog(): void {
  store.shareLinkDialog = null;
  store.errorMessage = "";
}

export async function createShareLink(request: ShareLinkRequest): Promise<ShareLink | undefined> {
  const created = await runAction(() => api.createShareLink(request));
  if (created) {
    await loadAllShareLinkQuietly();
  }
  return created;
}

export async function copyShareLink(shareLink: ShareLink): Promise<void> {
  const copied = await runAction(async () => {
    await api.copyShareLink(shareLink.id);
    return true;
  });
  if (copied) {
    showNotice(describeCopy("Link"));
  } else {
    showCopyFailure();
  }
}

export async function revokeShareLink(shareLink: ShareLink): Promise<boolean> {
  const revoked = await runAction(async () => {
    await api.revokeShareLink(shareLink.id);
    return true;
  });
  await loadAllShareLinkQuietly();
  if (revoked) {
    showNotice(`Link to ${shareLink.title} revoked`);
  }
  return revoked === true;
}
