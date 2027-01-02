<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { api } from "../api";
import {
  addApproval,
  approvalStore,
  authorizeApproval,
  authorizeWithPassword,
  authorizeWithSecurityKey,
  choosePassword,
  chooseSecurityKey,
  denyApproval,
  failApproval,
  loadAllPendingApproval,
  removeApproval,
  setGrantDuration,
  setRemembered,
  setSignInLogin,
} from "../approval";
import { startThemeSync } from "../theme";
import { biometricScanPrefix, getThisDeviceName, tryBiometricAgain } from "../util";
import AppIcon, { type IconName } from "./AppIcon.vue";
import HisarLogo from "./HisarLogo.vue";
import ApprovalQueue from "./ApprovalQueue.vue";
import CredentialField from "./CredentialField.vue";
import SecurityKeySSHNotice from "./SecurityKeySSHNotice.vue";

const allCompactAction: Record<string, string> = {
  push: "Push",
  pull: "Pull",
  fetch: "Fetch",
  clone: "Clone",
  "sign-in": "Sign in",
  "sign-commit": "Sign a commit",
  "sign-tag": "Sign a tag",
  "use-key": "Use SSH key",
};

const allGrantDurationLabel: Record<string, string> = {
  once: "Only this time",
  hour: "For 1 hour",
  day: "For 1 day",
  always: "Always",
};

const allLauncherAllowance: { icon: IconName; text: string }[] = [
  { icon: "search", text: "See the titles, usernames and websites of the items in every vault" },
  { icon: "copy", text: "Copy or paste their usernames, passwords and one-time codes" },
];

const password = ref("");
const securityKeyPIN = ref("");
const securityKeyPINInput = ref<HTMLInputElement | null>(null);
const securityKeyTouchCount = ref(0);
const isAlwaysAgentAccessWhileLockedEnabled = ref(false);
const promptSlot = ref<HTMLElement | null>(null);
const passwordInput = ref<HTMLInputElement | null>(null);
const denyButton = ref<HTMLButtonElement | null>(null);
const fullHeading = ref<HTMLHeadingElement | null>(null);
const contentElement = ref<HTMLElement | null>(null);
const dialogBody = ref<HTMLElement | null>(null);
const approval = computed(() => approvalStore.allApproval[0]);
const now = ref(Date.now());
const timeoutAt = computed(() => Date.parse(approval.value?.timeoutAt ?? ""));
const secondsLeft = computed(() => Math.max(0, Math.ceil((timeoutAt.value - now.value) / 1000)));
const isExpired = computed(() => Number.isFinite(timeoutAt.value) && secondsLeft.value === 0);
const expiryText = computed(() =>
  isExpired.value
    ? `No answer in ${Math.ceil((approval.value?.timeoutMilliseconds ?? 0) / 1000)} seconds.`
    : `Expires in ${secondsLeft.value} ${secondsLeft.value === 1 ? "second" : "seconds"}`,
);
const queuedApprovals = computed(() => approvalStore.allApproval.slice(1).map((pending) => ({
  requestID: pending.requestID,
  requester: pending.isForwarded ? pending.forwardedFromHost || "Another computer" : pending.agentName || pending.appName,
  purpose: [pending.action || "use Hisar", pending.kind === "ssh-key" ? pending.target : ""].filter(Boolean).join(" "),
  seconds: Math.max(0, Math.ceil((Date.parse(pending.timeoutAt) - now.value) / 1000)),
})));
let countdownTimer: ReturnType<typeof setInterval> | undefined;
const isCommandLine = computed(() => approval.value?.kind === "command-line");
// isSecurityKeyNotice: a security key SSH key signs after the approval, and the window asks for its touch or PIN.
const isSecurityKeyNotice = computed(() => approval.value?.kind === "security-key-ssh");
const isAgent = computed(() => approval.value?.kind === "agent");
const isLauncher = computed(() => approval.value?.kind === "launcher");
// isLauncherShare is one share link a launcher asks for: the item's fields and the link's limits instead of the allowances.
const isLauncherShare = computed(() => isLauncher.value && approval.value?.purpose === "share-link");
const isForwarded = computed(() => approval.value?.isForwarded === true);
const isSigning = computed(() => approval.value?.purpose === "sign-commit" || approval.value?.purpose === "sign-tag");
const isCompactShown = computed(() => approval.value?.isCompact === true && !approvalStore.isExpanded);
// An agent request that requires presence shows the master password field on a Mac without Touch ID: a bare Approve
// would be a click any program controlling the screen can make.
// canUseSecurityKey: Settings chose the security key and the dialog did not fall back from it for want of a connected key.
const canUseSecurityKey = computed(() => approval.value?.isSecurityKeyOffered === true && !approvalStore.isSecurityKeyDeclined);
const isPresenceByPassword = computed(() => approval.value?.requiresPresence === true && approval.value.isTouchIDApproval !== true && !canUseSecurityKey.value);
// With the security key chosen and none connected, the dialog takes Touch ID where it can, otherwise the master password:
// a click alone never approves.
const isSecurityKeyByPassword = computed(
  () => approval.value?.isSecurityKeyApproval === true && approvalStore.isSecurityKeyDeclined && (approval.value.isTouchIDApproval !== true || approval.value.isUnlockRequired),
);
const isPasswordShown = computed(
  () => approval.value?.isPasswordUnlock === true || approvalStore.isPasswordChosen || isPresenceByPassword.value || isSecurityKeyByPassword.value,
);
const isSecurityKeyUsed = computed(
  () => canUseSecurityKey.value && !isPasswordShown.value && (approvalStore.isSecurityKeyChosen || approval.value?.isSecurityKeyApproval === true),
);
const isWaitingForSecurityKey = computed(() => approvalStore.isAuthorizing && isSecurityKeyUsed.value);
// The PIN field shows once the key asked for its PIN, and hides while the key waits for the touch that follows it.
const isSecurityKeyPINShown = computed(() => isSecurityKeyUsed.value && approvalStore.isSecurityKeyPINShown && !approvalStore.isAuthorizing);
// canChooseSecurityKey offers "Use security key" where Touch ID starts first, or after the dialog fell back from it.
const canChooseSecurityKey = computed(() => approval.value?.isSecurityKeyOffered === true && !isSecurityKeyUsed.value);
const isSignIn = computed(() => isAgent.value && approval.value?.purpose === "sign-in");
const allLogin = computed(() => approval.value?.allLogin ?? []);
const allGrantDuration = computed(() => (isAgent.value ? (approval.value?.allGrantDuration ?? []) : []));
const agentGrantLifetime = computed(() => {
  if (approvalStore.grantDuration === "once") return "";
  const duration = approvalStore.grantDuration === "day" ? "1 day" : "1 hour";
  const revoke = "Revoke in Settings → Developer tools → Coding agents → Allowed without asking, or sign out.";
  switch (approval.value?.grantHolderScope) {
    case "harness":
      return `Saved for ${harnessName.value} across sessions and Hisar restarts. ${approvalStore.grantDuration === "always" ? "Until you revoke it or sign out." : `Locking pauses access but does not remove this grant. Ends in ${duration}.`} ${revoke}`;
    case "session":
      return `Ends in ${duration} or when this agent session ends. Locking pauses access. ${revoke}`;
    case "connection":
      return `Ends in ${duration} or when this connection ends. Locking pauses access. ${revoke}`;
    default:
      return "";
  }
});
const isTouchIDUsed = computed(() => approval.value?.isTouchIDApproval === true && !isPasswordShown.value && !isSecurityKeyUsed.value);
const isWaitingForTouchID = computed(() => approvalStore.isAuthorizing && isTouchIDUsed.value);
const canChoosePassword = computed(() => approval.value?.isTouchIDApproval === true && !isPasswordShown.value);
const phoneNote = computed(() => {
  if (approval.value?.phoneApprovalState === "pending") return "Sending to your smart device…";
  if (approval.value?.phoneApprovalState === "failed") return "Could not send this request to your smart device. Approve or deny on this Mac.";
  if (approval.value?.isPhoneApproval) return "or approve on your smart device";
  return approval.value?.isTooLongForPhone ? "This request is too long to approve on your phone." : "";
});

// isAppRequester is an app approvals are remembered for; a Linux desktop app ("desktop-app") is only named, so its
// requests are remembered for the program.
const isAppRequester = computed(() => !approval.value?.requesterKind || approval.value.requesterKind === "app");

// inlineAppName is the app inside a sentence: "iTerm2" or "Konsole", or "a background process".
const inlineAppName = computed(() => {
  const appName = approval.value?.appName ?? "";
  if (isAppRequester.value || approval.value?.requesterKind === "desktop-app" || /^[A-Z]{2}/.test(appName)) {
    return appName;
  }
  return appName.charAt(0).toLowerCase() + appName.slice(1);
});

const requesterName = computed(() => {
  const current = approval.value;
  if (!current) {
    return "";
  }
  if (current.isForwarded) {
    return current.forwardedFromHost || "Another computer";
  }
  if (current.kind === "agent") {
    return current.agentName;
  }
  if (current.kind === "command-line" && current.appName !== current.clientName) {
    return `hisar in ${inlineAppName.value}`;
  }
  return current.appName;
});

// harnessName is the agent harness an agent request comes from inside, such as omp; the title marks it as checked when
// Hisar recognized it by its code signature, and names the app it runs in after it ("omp ✓ in Tern").
const harnessName = computed(() => (approval.value?.kind === "agent" ? approval.value.harnessName : ""));
const isHarnessSigned = computed(() => harnessName.value !== "" && approval.value?.agentNameSource === "signature");
const harnessPlace = computed(() => (harnessName.value ? (approval.value?.agentName ?? "").slice(harnessName.value.length) : ""));
const signedHarnessText = computed(() => `Hisar recognized ${harnessName.value} by its code signature`);
const isAgentNameGiven = computed(() => approval.value?.kind === "agent" && approval.value.agentNameSource === "agent");

const allChainProcess = computed(() => (approval.value?.isForwarded ? [] : (approval.value?.allChainProcess ?? [])));
const chainText = computed(() => allChainProcess.value.map((process) => process.name).join(" ← "));
const chainTitle = computed(() => allChainProcess.value.map((process) => process.commandLine || process.name).join("\n"));
const appSigner = computed(() => (approval.value?.isForwarded || !isAppRequester.value ? "" : (approval.value?.appSigner ?? "")));
const appWarning = computed(() => (approval.value?.isForwarded ? "" : (approval.value?.appWarning ?? "")));

const purposeText = computed(() => {
  const current = approval.value;
  if (!current) {
    return "";
  }
  if (current.kind === "command-line" || current.kind === "agent" || current.kind === "launcher" || current.kind === "passkey") {
    return current.action || "use Hisar";
  }
  return [current.action || "use your SSH key", current.target].filter(Boolean).join(" ");
});

const subtitle = computed(() => {
  const current = approval.value;
  if (!current) {
    return "";
  }
  if (current.kind === "command-line") {
    return current.terminalName ? `from the terminal session ${current.terminalName}` : "from the command line";
  }
  if (current.kind === "agent") {
    if (harnessName.value) {
      return `via ${current.clientName}`;
    }
    return current.appName ? `via ${current.clientName} in ${inlineAppName.value}` : `via ${current.clientName}`;
  }
  if (current.kind === "launcher") {
    return isLauncherShare.value ? "for this link only" : "until Hisar locks";
  }
  if (current.kind === "passkey") {
    return "Confirm it is you to continue in your browser.";
  }
  return current.keyTitle ? `with your SSH key “${current.keyTitle}”` : "Unlock Hisar to use your SSH keys";
});

const allDetailLine = computed(() => {
  const current = approval.value;
  if (!current) {
    return [];
  }
  if (current.kind === "launcher") {
    return isLauncherShare.value ? [current.commandLine] : [];
  }
  if (current.kind === "command-line") {
    const program = current.action ? current.commandLine : current.clientPath || current.clientName;
    return [program, current.terminalName ? `/dev/${current.terminalName}` : ""].filter(Boolean);
  }
  if (current.kind === "agent") {
    if (current.purpose === "connect") {
      return [current.clientPath || current.clientName, current.terminalName ? `/dev/${current.terminalName}` : ""].filter(Boolean);
    }
    if (current.purpose === "sign-in") {
      return [current.browserName ? `${current.website} in ${current.browserName}` : current.website];
    }
    return [current.commandLine, current.workingDirectory].filter(Boolean);
  }
  if (isSigning.value) {
    const firstLine = current.commitSubject ? `“${current.commitSubject}”` : current.commandLine || "a commit";
    return [firstLine, [current.repositoryPath, current.branch].filter(Boolean).join(" · ")].filter(Boolean);
  }
  const location = [current.repositoryPath, current.hostAndPort].filter(Boolean).join(" · ");
  return [current.commandLine || current.clientPath || current.clientName, location].filter(Boolean);
});

// isCommandShownWhole: the first detail line of a command-line or agent request may be a command it runs, so it wraps
// and scrolls, never cut.
const isCommandShownWhole = computed(() => approval.value?.kind === "command-line" || approval.value?.kind === "agent");

const allSecretName = computed(() => approval.value?.allSecretName ?? []);
const rememberLabel = computed(
  () =>
    approval.value?.rememberLabel ||
    `Approve SSH requests from ${isAppRequester.value ? approval.value?.appName : approval.value?.clientName} with this key ${approval.value?.rememberPeriod === "until Hisar locks" ? "until Hisar locks" : `for up to ${(approval.value?.rememberPeriod || "for 1 hour").replace(/^for /, "")}`}`,
);
const rememberNote = computed(() => {
  const current = approval.value;
  if (current?.kind !== "ssh-key" || current.agentName || isSigning.value || current.isForwarded) return "";
  return current.rememberPeriod === "until Hisar locks" ? "Any host." : "Any host. Ends when Hisar locks.";
});
const commandLineAllowance = computed(() => {
  const lines = approval.value?.allowance?.split("\n") ?? [];
  return { permissions: lines.slice(0, -1), note: lines.at(-1) };
});

// commandLineApproved is who approving a command-line request approves, by ApprovalEvent.coverage.
const commandLineApproved = computed(() => {
  switch (approval.value?.coverage) {
    case "app":
      return `hisar in ${inlineAppName.value}`;
    case "connection":
      return "this connection";
    default:
      return "this terminal";
  }
});

const unlockNote = computed(() => {
  if (isAgent.value || isLauncherShare.value) {
    return "Hisar is locked; unlocking it also approves this request.";
  }
  if (isLauncher.value) {
    return `Hisar is locked; unlocking it also approves ${approval.value?.appName}.`;
  }
  return isCommandLine.value ? `Hisar is locked; unlocking it also approves ${commandLineApproved.value}.` : "Hisar is locked; approving also unlocks it.";
});

const durationNote = computed(() => {
  if (isLauncher.value) {
    return isLauncherShare.value ? "" : "You can revoke it sooner in Settings → Developer tools.";
  }
  return isCommandLine.value && approval.value?.lifetime ? `Lasts ${approval.value.lifetime}.` : "";
});

const agentNote = computed(() => {
  const current = approval.value;
  if (!current || current.kind !== "agent") {
    return "";
  }
  if (current.purpose === "connect") {
    return `Lets ${current.agentName} list and search the vaults available to agents until 10 minutes after its last request, or until Hisar locks. Using a secret asks unless an earlier approval covers it.`;
  }
  return current.isConnectionApproval ? `Approving also lets ${current.agentName} list and search the vaults available to agents.` : "";
});

const compactSubtitle = computed(() => {
  const current = approval.value;
  if (!current) {
    return "";
  }
  const place = isSigning.value ? current.repositoryPath || "a commit" : current.target || current.hostAndPort || "SSH";
  return current.keyTitle ? `${place} with “${current.keyTitle}”` : place;
});

const signInNote = computed(() =>
  isSignIn.value ? `Hisar enters the username, password and one-time code and submits them. ${approval.value?.agentName} gets no password or one-time code from Hisar.` : "",
);

const securityKeyLabel = computed(() => {
  if (securityKeyTouchCount.value === 0) {
    return "Connect your security key. Hisar is looking for it…";
  }
  return approval.value?.isUnlockRequired ? "Touch your security key to unlock and approve" : "Touch your security key to approve";
});
const touchIDLabel = computed(() => (approval.value?.isUnlockRequired ? `${biometricScanPrefix()} to unlock and approve` : `${biometricScanPrefix()} to approve`));
const passwordButtonLabel = computed(() => (approval.value?.isUnlockRequired ? "Unlock" : "Approve"));
const approveButtonLabel = computed(() => {
  if (isForwarded.value) {
    return "Approve once";
  }
  return approval.value?.isUnlockRequired ? "Unlock" : "Approve";
});

let allRemoveListener: (() => void)[] = [];

// sendPromptFrame places macOS's Touch ID view over the slot, so touching the sensor approves without a click.
async function sendPromptFrame(): Promise<void> {
  await nextTick();
  const slot = promptSlot.value;
  if (!slot) {
    return;
  }
  const rectangle = slot.getBoundingClientRect();
  await api.setApprovalTouchIDFrame(rectangle.x, rectangle.y, rectangle.width, rectangle.height).catch(() => undefined);
}

// fitWindow sizes the window to the dialog or the compact card. The dialog's height includes what its body scrolls, so a
// tall dialog asks for its full height; the window is capped at the screen and the body scrolls the rest.
async function fitWindow(): Promise<void> {
  await nextTick();
  const content = contentElement.value;
  if (!content || !approval.value) {
    return;
  }
  const body = dialogBody.value;
  const scrolledHeight = body ? body.scrollHeight - body.clientHeight : 0;
  await api.fitSSHApprovalWindow(isCompactShown.value, Math.ceil(content.getBoundingClientRect().height + scrolledHeight)).catch(() => undefined);
  if (isWaitingForTouchID.value) {
    await sendPromptFrame();
  }
}

async function startAuthorizing(): Promise<void> {
  const current = approval.value;
  if (!current || isSecurityKeyNotice.value || approvalStore.isAuthorizing || Date.now() >= timeoutAt.value) {
    return;
  }
  if (isSecurityKeyUsed.value) {
    securityKeyTouchCount.value = 0;
    await authorizeWithSecurityKey(current.requestID, "");
    return;
  }
  if (isTouchIDUsed.value) {
    approvalStore.isAuthorizing = true;
    await sendPromptFrame();
  }
  await authorizeApproval(current.requestID);
}

async function submitPassword(): Promise<void> {
  const current = approval.value;
  if (!current || approvalStore.isAuthorizing || Date.now() >= timeoutAt.value) {
    return;
  }
  if (!password.value) {
    passwordInput.value?.focus();
    return;
  }
  const typedPassword = password.value;
  password.value = "";
  await authorizeWithPassword(current.requestID, typedPassword);
}

async function submitSecurityKeyPIN(): Promise<void> {
  const current = approval.value;
  if (!current || approvalStore.isAuthorizing || Date.now() >= timeoutAt.value || !securityKeyPIN.value) {
    return;
  }
  const typedPIN = securityKeyPIN.value;
  securityKeyPIN.value = "";
  securityKeyTouchCount.value = 0;
  await authorizeWithSecurityKey(current.requestID, typedPIN);
}

async function useSecurityKey(): Promise<void> {
  await chooseSecurityKey();
  await startAuthorizing();
}

async function usePassword(): Promise<void> {
  await choosePassword(isSecurityKeyUsed.value);
  approvalStore.isExpanded = true;
  await nextTick();
  passwordInput.value?.focus();
}

function deny(): void {
  if (approval.value) {
    denyApproval(approval.value.requestID);
  }
}

async function expandCompact(): Promise<void> {
  approvalStore.isExpanded = true;
  await nextTick();
  fullHeading.value?.focus();
}

watch(
  () => approval.value?.requestID,
  async (requestID) => {
    password.value = "";
    securityKeyPIN.value = "";
    now.value = Date.now();
    clearInterval(countdownTimer);
    if (!requestID) {
      api.clearApprovalTouchIDFrame().catch(() => undefined);
      return;
    }
    api.getAlwaysAgentAccessWhileLocked().then((setting) => {
      if (approval.value?.requestID === requestID) {
        isAlwaysAgentAccessWhileLockedEnabled.value = setting.isEnabled;
      }
    }).catch(() => { isAlwaysAgentAccessWhileLockedEnabled.value = false; });
    countdownTimer = setInterval(() => {
      now.value = Date.now();
    }, 250);
    await nextTick();
    if (isSecurityKeyNotice.value) {
      return;
    }
    if (isPasswordShown.value) {
      passwordInput.value?.focus();
    } else if (isForwarded.value) {
      denyButton.value?.focus();
    } else if (isSecurityKeyUsed.value || approval.value?.isTouchIDApproval) {
      startAuthorizing();
    }
  },
  { immediate: true },
);

// With no security key connected, the dialog goes on with Touch ID where it can.
watch(
  () => approvalStore.isSecurityKeyDeclined,
  async (isDeclined) => {
    if (isDeclined && isTouchIDUsed.value) {
      await nextTick();
      startAuthorizing();
    } else if (isDeclined && isPasswordShown.value) {
      await nextTick();
      passwordInput.value?.focus();
    }
  },
);

watch(isSecurityKeyPINShown, async (isShown) => {
  if (isShown) {
    await nextTick();
    securityKeyPINInput.value?.focus();
  }
});

watch(
  () => [approval.value?.requestID, approval.value?.securityKeyStep, isCompactShown.value, isPasswordShown.value, approvalStore.failureMessage, approvalStore.allApproval.length, approvalStore.grantDuration, isAlwaysAgentAccessWhileLockedEnabled.value, isWaitingForTouchID.value, isExpired.value, isWaitingForSecurityKey.value, isSecurityKeyPINShown.value],
  () => fitWindow(),
);

watch(isExpired, (expired) => {
  if (expired) {
    password.value = "";
    api.clearApprovalTouchIDFrame().catch(() => undefined);
  }
});

function handleKey(event: KeyboardEvent): void {
  if (!approval.value || isExpired.value) {
    return;
  }
  if (event.key === "Escape") {
    event.preventDefault();
    deny();
    return;
  }
  if (isSecurityKeyNotice.value) {
    return;
  }
  const isInteractive = event.target instanceof Element && event.target.closest("button, input, select, textarea, a[href], summary, [contenteditable]:not([contenteditable='false']), [role='button'], [role='combobox']");
  if (event.key !== "Enter" || isInteractive) {
    return;
  }
  event.preventDefault();
  if (isPasswordShown.value) {
    submitPassword();
  } else if (isSecurityKeyPINShown.value) {
    submitSecurityKeyPIN();
  } else if (isForwarded.value) {
    deny();
  } else if (!approvalStore.isAuthorizing) {
    startAuthorizing();
  }
}

onMounted(() => {
  allRemoveListener = [
    startThemeSync(),
    Events.On("ssh-approval", (event) => addApproval(event.data)),
    Events.On("ssh-approval-closed", (event) => removeApproval(event.data)),
    Events.On("ssh-approval-failed", (event) => failApproval(event.data.requestID, event.data.message, event.data.securityKeyReason ?? "")),
    Events.On("security-key-touch", () => securityKeyTouchCount.value++),
  ];
  loadAllPendingApproval();
  window.addEventListener("keydown", handleKey);
  window.addEventListener("resize", sendPromptFrame);
});

onBeforeUnmount(() => {
  clearInterval(countdownTimer);
  allRemoveListener.forEach((removeListener) => removeListener());
  window.removeEventListener("keydown", handleKey);
  window.removeEventListener("resize", sendPromptFrame);
  api.clearApprovalTouchIDFrame().catch(() => undefined);
});
</script>

<template>
  <main class="approval-window" :class="{ 'is-compact': isCompactShown }">
    <div ref="contentElement" class="approval-content">
      <template v-if="approval">
        <template v-if="isSecurityKeyNotice">
          <SecurityKeySSHNotice :approval="approval" @deny="deny" />
          <ApprovalQueue :requests="queuedApprovals" @deny="denyApproval" @resize="fitWindow" />
        </template>
        <section
          v-else-if="isExpired"
          :class="isCompactShown ? 'compact-card expired-notice' : 'dialog expired-notice'"
          role="alertdialog"
          aria-labelledby="approval-title"
          aria-describedby="approval-expiry"
          data-testid="ssh-approval"
        >
          <h1 id="approval-title">Request denied</h1>
          <p id="approval-expiry" class="expiry is-warning" role="status" data-testid="approval-expiry">{{ expiryText }}</p>
        </section>
        <section
          v-else-if="isCompactShown"
          class="compact-card"
          role="alertdialog"
          aria-labelledby="approval-title"
          :title="chainText ? `Show details\n${chainText}` : 'Show details'"
          data-testid="ssh-approval"
          @click="expandCompact"
        >
          <div class="requester-icon small" aria-hidden="true">
            <img v-if="approval.appIconURL" :src="approval.appIconURL" alt="" data-testid="app-icon" />
            <span v-else class="icon-fallback"><AppIcon name="terminal" :size="20" /></span>
            <span class="hisar-badge"><HisarLogo :size="13" /></span>
          </div>
          <div class="compact-body">
            <p id="approval-title" class="compact-title" data-testid="approval-compact-title">
              <strong data-testid="approval-app">{{ approval.appName }}</strong> · {{ allCompactAction[approval.purpose] ?? "Use SSH key" }}
            </p>
            <p class="compact-subtitle">{{ compactSubtitle }}</p>
            <p v-if="Number.isFinite(timeoutAt)" class="expiry" :class="{ 'is-warning': secondsLeft < 10 }" data-testid="approval-expiry">{{ expiryText }}</p>
            <p v-if="appWarning" class="compact-subtitle app-warning-line" data-testid="approval-app-warning">
              <AppIcon name="warning" :size="12" /> {{ approval.appSigner }} — check this is the app you expect
            </p>
            <p v-if="phoneNote" class="compact-subtitle phone-note" data-testid="approval-phone">{{ phoneNote }}</p>
            <p v-if="approvalStore.failureMessage" class="failure" role="alert">{{ approvalStore.failureMessage }}</p>
            <div class="compact-actions">
              <button class="link" aria-expanded="false" data-testid="show-approval-details" @click.stop="expandCompact">Show details</button>
              <div v-if="isWaitingForTouchID" class="compact-touch-id" data-testid="approval-touch-id">
                <div ref="promptSlot" class="prompt-slot small">
                  <AppIcon v-if="!api.hasNativeTouchIDView" name="fingerprint" :size="20" />
                </div>
                <span>{{ isSigning ? `${biometricScanPrefix()} to sign` : `${biometricScanPrefix()} to approve ${approval.rememberPeriod || "for 1 hour"}` }}</span>
              </div>
              <button v-else class="link" data-testid="authorize-approval" @click.stop="startAuthorizing">{{ tryBiometricAgain() }}</button>
              <button class="compact-deny" data-testid="deny-approval" @click.stop="deny">Deny</button>
            </div>
            <ApprovalQueue :requests="queuedApprovals" @deny="denyApproval" @resize="fitWindow" />
          </div>
        </section>

        <section v-else class="dialog" role="alertdialog" aria-labelledby="approval-title" aria-describedby="approval-subtitle" data-testid="ssh-approval">
          <div class="drag-area"></div>
          <div ref="dialogBody" class="dialog-body" data-testid="approval-body">
            <div v-if="isForwarded" class="forwarded-banner" role="note" data-testid="approval-forwarded">
              <AppIcon name="warning" :size="16" />
              <p>
                <strong>Forwarded from another computer</strong> — this request comes from
                <strong class="monospace">{{ approval.forwardedFromHost || "a remote host" }}</strong> through agent forwarding, not from {{ getThisDeviceName() }}
              </p>
            </div>

            <header class="request-header">
              <div class="requester-icon" aria-hidden="true">
                <img v-if="approval.appIconURL && !isForwarded" :src="approval.appIconURL" alt="" data-testid="app-icon" />
                <span v-else class="icon-fallback"><AppIcon :name="isForwarded ? 'globe' : isLauncher ? 'search' : 'terminal'" :size="28" /></span>
                <span class="hisar-badge"><HisarLogo :size="18" /></span>
              </div>
              <div class="request-text">
                <span v-if="isSigning" class="signing-badge" data-testid="approval-signing-badge">
                  <AppIcon name="edit" :size="12" /> {{ approval.purpose === "sign-tag" ? "Sign a tag" : "Sign a commit" }}
                </span>
                <h1 id="approval-title" ref="fullHeading" tabindex="-1">
                  <span v-if="harnessName" data-testid="approval-app">
                    {{ harnessName
                    }}<span v-if="isHarnessSigned" class="checked-name" :title="signedHarnessText" :aria-label="signedHarnessText" data-testid="approval-harness-checked"
                      ><AppIcon name="check" :size="10" /></span
                    >{{ harnessPlace }}
                  </span>
                  <span v-else data-testid="approval-app">{{ requesterName }}</span> wants to {{ purposeText }}
                </h1>
                <p id="approval-subtitle" class="subtitle" :title="approval.fingerprint">{{ subtitle }}</p>
                <p v-if="Number.isFinite(timeoutAt)" class="expiry" :class="{ 'is-warning': secondsLeft < 10 }" data-testid="approval-expiry">{{ expiryText }}</p>
                <p v-if="phoneNote" class="phone-note" data-testid="approval-phone">{{ phoneNote }}</p>
                <p v-if="approval.projectName" class="agent-line" data-testid="approval-project">
                  <AppIcon name="folder" :size="12" /> <span class="agent-line-text" :title="approval.projectPath">{{ approval.projectName }}</span>
                </p>
                <p v-else-if="isAgentNameGiven" class="agent-line" data-testid="approval-agent-name-given">
                  <AppIcon name="tag" :size="12" /> <span class="agent-line-text">“{{ approval.agentName }}” is the name the agent gave</span>
                </p>
                <p v-if="isHarnessSigned" class="agent-line" data-testid="approval-agent-verification">{{ harnessName }} verified by signature.</p>
                <template v-else-if="approval.agentNameSource === 'process'">
                  <p class="agent-line" data-testid="approval-agent-verification">Agent identified by its program name or path, not a verified signature.</p>
                  <details class="agent-program" data-testid="approval-agent-program" @toggle="fitWindow">
                    <summary>Agent program details</summary>
                    <template v-if="approval.harnessProgramPath">
                      <p>Kernel-reported executable</p>
                      <code>{{ approval.harnessProgramPath }}</code>
                      <template v-if="approval.harnessProgramEntrypoint">
                        <p>Script or entry point</p>
                        <code>{{ approval.harnessProgramEntrypoint }}</code>
                      </template>
                    </template>
                    <p v-else>The matched agent program details are unavailable. The hisar client path does not identify the agent program.</p>
                  </details>
                </template>
                <p v-if="chainText || appSigner" class="requester-line" data-testid="approval-requester">
                  <span v-if="chainText" class="chain" :title="chainTitle" data-testid="approval-chain">{{ chainText }}</span>
                  <span v-if="appSigner" class="signer" :class="{ 'is-unverified': appWarning }" :title="approval.appPath" data-testid="approval-signer">
                    <AppIcon :name="appWarning ? 'warning' : 'shield'" :size="11" /> {{ isAgent ? "Host app · " : "" }}{{ appSigner }}
                  </span>
                </p>
              </div>
            </header>

            <div v-if="appWarning" class="app-warning" role="note" data-testid="approval-app-warning">
              <AppIcon name="warning" :size="15" />
              <p>{{ appWarning }}</p>
            </div>

            <div v-if="allDetailLine.length > 0" class="detail-box" data-testid="approval-details">
              <code
                v-for="(line, index) in allDetailLine"
                :key="index"
                class="detail-line"
                :class="{ secondary: index > 0, whole: index === 0 && isCommandShownWhole }"
                :title="line"
                >{{ line }}</code
              >
            </div>

            <div v-if="isCommandLine && commandLineAllowance.permissions.length" class="launcher-allowance" data-testid="approval-command-line-allowance">
              <ul>
                <li v-for="permission in commandLineAllowance.permissions" :key="permission"><AppIcon name="check" :size="14" /> {{ permission }}</li>
              </ul>
              <p class="muted">{{ commandLineAllowance.note }}</p>
              <p v-if="durationNote" class="muted note" data-testid="approval-duration">{{ durationNote }}</p>
            </div>

            <div v-if="isLauncher && !isLauncherShare" class="launcher-allowance" data-testid="approval-launcher-note">
              <ul>
                <li v-for="allowance in allLauncherAllowance" :key="allowance.text"><AppIcon :name="allowance.icon" :size="14" /> {{ allowance.text }}</li>
              </ul>
              <p class="muted">It cannot change or export anything, and every share link asks you first.</p>
            </div>

            <div v-if="(isCommandLine || isAgent || isLauncherShare) && allSecretName.length > 0" class="secret-list" data-testid="approval-secrets">
              <p class="secret-heading">{{ allSecretName.length + approval.moreSecretCount === 1 ? "Secret" : "Secrets" }}</p>
              <ul>
                <li v-for="(name, index) in allSecretName" :key="index" :title="name"><AppIcon name="key" :size="12" /> {{ name }}</li>
                <li v-if="approval.moreSecretCount > 0" class="muted">and {{ approval.moreSecretCount }} more</li>
              </ul>
            </div>

            <div v-if="isSignIn" class="secret-list" data-testid="approval-logins">
              <p class="secret-heading">Login</p>
              <p v-if="allLogin.length === 0" class="muted" data-testid="approval-login-locked">Hisar shows the login saved for this website after you unlock it.</p>
              <ul v-else-if="allLogin.length === 1">
                <li :title="`${allLogin[0].vaultName} › ${allLogin[0].title}`" data-testid="approval-login">
                  <AppIcon name="key" :size="12" /> {{ allLogin[0].vaultName }} › {{ allLogin[0].title }}, {{ allLogin[0].username }}
                </li>
              </ul>
              <div v-else class="login-choice" role="radiogroup" aria-label="Login">
                <label v-for="(login, index) in allLogin" :key="index" class="login-option" :data-testid="`approval-login-${index}`">
                  <input
                    type="radio"
                    name="signInLogin"
                    :value="index"
                    :checked="approvalStore.loginIndex === index"
                    :aria-label="[login.username, `${login.vaultName} › ${login.title}`].filter(Boolean).join(', ')"
                    @change="setSignInLogin(approval.requestID, index)"
                  />
                  <span class="login-text">
                    <span v-if="login.username" class="login-username">{{ login.username }}</span>
                    <span class="login-item">{{ login.vaultName }} › {{ login.title }}</span>
                    </span>
                </label>
              </div>
              <p class="muted sign-in-note" data-testid="approval-sign-in-note">{{ signInNote }}</p>
            </div>

            <div v-if="approval.warning" class="reveal-warning" role="note" data-testid="approval-warning">
              <AppIcon name="eye" :size="15" />
              <p>{{ approval.warning }}</p>
            </div>

            <label v-if="approval.isRememberable" class="remember">
              <input
                type="checkbox"
                name="isRemembered"
                :checked="approvalStore.isRemembered"
                @change="setRemembered(approval.requestID, ($event.target as HTMLInputElement).checked)"
              />
              <span>{{ rememberLabel }}<small v-if="rememberNote" class="muted" data-testid="approval-remember-note">{{ ` ${rememberNote}` }}</small></span>
            </label>

            <div v-if="allGrantDuration.length > 0" class="grant-duration" data-testid="approval-grant-duration">
              <label>
                Approve for
                <select
                  name="grantDuration"
                  aria-label="How long to approve it"
                  data-testid="approval-grant-duration-menu"
                  :value="approvalStore.grantDuration"
                  @change="setGrantDuration(approval.requestID, ($event.target as HTMLSelectElement).value)"
                >
                  <option v-for="duration in allGrantDuration" :key="duration" :value="duration">{{ allGrantDurationLabel[duration] ?? duration }}</option>
                </select>
              </label>
              <p v-if="approval.grantScope" class="muted" data-testid="approval-grant-scope">{{ approval.grantScope }}</p>
              <p v-if="agentGrantLifetime" class="muted" data-testid="approval-grant-note">{{ agentGrantLifetime }}</p>
              <p v-if="approvalStore.grantDuration === 'always'" class="muted" data-testid="approval-always-lock-note">
                {{ isAlwaysAgentAccessWhileLockedEnabled
                  ? "Agents can use this permission while Hisar is locked, until Hisar quits."
                  : 'Hisar still asks after it locks; turn on “Use Always permissions while Hisar is locked” in Settings to allow it.' }}
              </p>
            </div>
          </div>

          <p v-if="approval.isSecurityKeySSHKey" class="unlock-note" data-testid="approval-security-key-ssh-note">
            <AppIcon name="securityKey" :size="13" />
            {{ approval.isSecurityKeyPINRequired ? "This key is on a security key: after you approve, enter its PIN and touch it to sign." : "This key is on a security key: after you approve, touch it to sign." }}
          </p>
          <p v-if="approval.isUnlockRequired" class="unlock-note" data-testid="approval-unlock-note">
            <AppIcon name="lock" :size="13" />
            {{ unlockNote }}
          </p>
          <p v-if="approvalStore.failureMessage" class="failure" role="alert">{{ approvalStore.failureMessage }}</p>

          <form v-if="isSecurityKeyPINShown" class="password-row" data-testid="approval-security-key-pin-form" @submit.prevent="submitSecurityKeyPIN">
            <input
              ref="securityKeyPINInput"
              v-model="securityKeyPIN"
              type="password"
              name="approvalSecurityKeyPIN"
              aria-label="Security key PIN"
              placeholder="Security key PIN"
              autocomplete="off"
              data-testid="approval-security-key-pin"
            />
            <button type="submit" class="primary" data-testid="submit-security-key-pin" :disabled="approvalStore.isAuthorizing || !securityKeyPIN">Continue</button>
          </form>

          <form v-if="isPasswordShown" class="password-row" @submit.prevent="submitPassword">
            <CredentialField>
            <input
              ref="passwordInput"
              v-model="password"
              type="password"
              name="approvalPassword"
              aria-label="Master password"
              placeholder="Master password"
              autocomplete="current-password"
              data-testid="approval-password"
            />
            </CredentialField>
            <button type="submit" class="primary" data-testid="submit-password" :disabled="approvalStore.isAuthorizing || !password">{{ passwordButtonLabel }}</button>
          </form>

          <p v-if="durationNote && !isCommandLine" class="muted note" data-testid="approval-duration">{{ durationNote }}</p>
          <p v-if="agentNote" class="muted note" data-testid="approval-agent-note">{{ agentNote }}</p>

          <footer class="footer-bar">
            <div v-if="isWaitingForSecurityKey" class="touch-id" role="status" data-testid="approval-security-key">
              <div class="prompt-slot">
                <AppIcon name="securityKey" :size="26" />
              </div>
              <div class="touch-id-text">
                <span>{{ securityKeyLabel }}</span>
                <button class="link" data-testid="use-password" @click="usePassword">or use your master password</button>
              </div>
            </div>
            <div v-else-if="isSecurityKeyPINShown" class="touch-id manual">
              <button class="link" data-testid="use-password" @click="usePassword">Use your master password instead</button>
            </div>
            <div v-else-if="isWaitingForTouchID" class="touch-id" data-testid="approval-touch-id">
              <div ref="promptSlot" class="prompt-slot">
                <AppIcon v-if="!api.hasNativeTouchIDView" name="fingerprint" :size="26" />
              </div>
              <div class="touch-id-text">
                <span>{{ touchIDLabel }}</span>
                <button class="link" data-testid="use-password" @click="usePassword">or use your master password</button>
                <button v-if="canChooseSecurityKey" class="link" data-testid="use-security-key" @click="useSecurityKey">or use your security key</button>
              </div>
            </div>
            <div v-else-if="!isPasswordShown" class="touch-id manual">
              <button
                :class="{ primary: !isForwarded }"
                data-testid="authorize-approval"
                :disabled="approvalStore.isAuthorizing"
                @click="startAuthorizing"
              >
                <AppIcon v-if="isSecurityKeyUsed" name="securityKey" :size="16" />
                <AppIcon v-else-if="isTouchIDUsed" name="fingerprint" :size="16" />
                {{ approvalStore.failureMessage && !isForwarded ? "Try again" : approveButtonLabel }}
              </button>
              <button v-if="canChoosePassword || isSecurityKeyUsed" class="link" data-testid="use-password" @click="usePassword">or use your master password</button>
              <button v-if="canChooseSecurityKey" class="link" data-testid="use-security-key" @click="useSecurityKey">or use your security key</button>
            </div>
            <div v-else-if="canChooseSecurityKey" class="touch-id manual">
              <button class="link" data-testid="use-security-key" @click="useSecurityKey">Use your security key instead</button>
            </div>
            <span v-else class="footer-spacer"></span>
            <button ref="denyButton" :class="{ primary: isForwarded }" data-testid="deny-approval" @click="deny">Deny</button>
          </footer>
          <ApprovalQueue :requests="queuedApprovals" @deny="denyApproval" @resize="fitWindow" />
        </section>
        <ApprovalQueue v-if="isExpired" :requests="queuedApprovals" @deny="denyApproval" @resize="fitWindow" />
      </template>
      <p v-else class="muted no-request">No requests waiting.</p>
    </div>
  </main>
</template>

<style scoped>
.agent-program {
  margin-top: 8px;
  font-size: var(--font-size-12);
}

.agent-program code {
  overflow-wrap: anywhere;
}

.expiry {
  margin: 6px 0 0;
  color: var(--color-text-secondary);
  font-size: var(--font-size-12);
}

.expiry.is-warning {
  color: var(--color-warning);
}

.approval-content > .expired-notice {
  padding: 30px 28px;
}

.expired-notice h1 {
  margin: 0;
}

.approval-window {
  height: 100vh;
  overflow: hidden;
  background: var(--color-panel);
}

.approval-window.is-compact {
  background: var(--color-surface);
}

.approval-content {
  display: flex;
  flex-direction: column;
}

.drag-area {
  height: 30px;
  flex-shrink: 0;
  --wails-draggable: drag;
}

.dialog {
  display: flex;
  flex-direction: column;
  max-height: 100vh;
  padding: 0 28px;
}

.dialog-body {
  flex: 0 1 auto;
  min-height: 0;
  margin: 0 -28px;
  padding: 0 28px;
  overflow-y: auto;
}

.forwarded-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin: 0 0 16px;
  padding: 10px 12px;
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius);
  background: var(--color-danger-background);
  color: var(--color-danger-text);
  font-size: var(--font-size-12);
  line-height: 1.45;
}

.forwarded-banner .icon {
  margin-top: 1px;
  color: var(--color-danger);
}

.forwarded-banner p {
  margin: 0;
}

.forwarded-banner strong {
  color: inherit;
}

.request-header {
  display: flex;
  align-items: flex-start;
  gap: 16px;
}

.requester-icon {
  position: relative;
  flex: none;
  width: 64px;
  height: 64px;
}

.requester-icon img {
  width: 64px;
  height: 64px;
  object-fit: contain;
}

.icon-fallback {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  border: 1px solid var(--color-border-strong);
  border-radius: 13px;
  background: var(--color-surface-raised);
  color: var(--color-text-secondary);
}

.hisar-badge {
  position: absolute;
  right: -4px;
  bottom: -4px;
  display: inline-flex;
  padding: 2px;
  border-radius: 7px;
  background: var(--color-panel);
}

.requester-icon.small {
  width: 36px;
  height: 36px;
}

.requester-icon.small img {
  width: 36px;
  height: 36px;
}

.requester-icon.small .icon-fallback {
  border-radius: 9px;
}

.requester-icon.small .hisar-badge {
  right: -3px;
  bottom: -3px;
  padding: 1.5px;
  border-radius: 5px;
  background: var(--color-surface);
}

.request-text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  min-width: 0;
  padding-top: 2px;
}

.signing-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-bottom: 6px;
  padding: 2px 8px 2px 7px;
  border: 1px solid var(--color-warning-border);
  border-radius: 999px;
  background: var(--color-warning-background);
  color: var(--color-warning);
  font-size: var(--font-size-11);
  font-weight: 600;
  letter-spacing: 0.01em;
}

h1 {
  margin: 0;
  font-size: var(--font-size-15);
  font-weight: 600;
  line-height: 1.3;
  overflow-wrap: anywhere;
}

.subtitle {
  margin: 4px 0 0;
  color: var(--color-text-secondary);
  font-size: var(--font-size-13);
  overflow-wrap: anywhere;
}

.checked-name {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 15px;
  height: 15px;
  margin-left: 4px;
  vertical-align: 1px;
  border-radius: 50%;
  background: var(--color-success);
  color: var(--color-surface);
}

.agent-line {
  display: flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  margin: 6px 0 0;
  color: var(--color-text-secondary);
  font-size: var(--font-size-12);
}

.agent-line .icon {
  flex: none;
}

.agent-line-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.requester-line {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
  margin: 8px 0 0;
  font-size: var(--font-size-11);
  color: var(--color-text-muted);
}

.chain {
  font-family: "SF Mono", ui-monospace, Menlo, monospace;
  overflow-wrap: anywhere;
  user-select: text;
  -webkit-user-select: text;
}

.signer {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.signer.is-unverified,
.compact-subtitle.app-warning-line {
  color: var(--color-danger);
}

.app-warning {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-top: 16px;
  padding: 10px 12px;
  border: 1px solid var(--color-danger-border);
  border-radius: var(--radius);
  background: var(--color-danger-background);
  color: var(--color-danger-text);
  font-size: var(--font-size-12);
  line-height: 1.45;
}

.app-warning .icon {
  flex: none;
  margin-top: 1px;
  color: var(--color-danger);
}

.app-warning p {
  margin: 0;
}

.detail-box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 22px;
  padding: 12px 14px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-background);
}

.detail-line {
  overflow: hidden;
  font-family: "SF Mono", ui-monospace, Menlo, monospace;
  font-size: var(--font-size-12);
  line-height: 1.5;
  white-space: nowrap;
  text-overflow: ellipsis;
  color: var(--color-text);
  user-select: text;
  -webkit-user-select: text;
}

.detail-line.secondary {
  color: var(--color-text-muted);
}

.detail-line.whole {
  max-height: 9em;
  overflow-y: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  text-overflow: clip;
}

.launcher-allowance {
  margin-top: 22px;
  padding: 12px 14px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-background);
  font-size: var(--font-size-13);
}

.launcher-allowance ul {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.launcher-allowance li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  line-height: 1.4;
}

.launcher-allowance li .icon {
  flex: none;
  margin-top: 1px;
  color: var(--color-text-secondary);
}

.launcher-allowance p {
  margin: 8px 0 0 22px;
  font-size: var(--font-size-12);
}

.secret-list {
  margin-top: 14px;
}

.secret-heading {
  margin: 0 0 6px 2px;
  font-size: var(--font-size-11);
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  color: var(--color-text-muted);
}

.secret-list ul {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.secret-list li {
  display: flex;
  align-items: center;
  gap: 7px;
  overflow: hidden;
  font-size: var(--font-size-13);
  white-space: nowrap;
  text-overflow: ellipsis;
}

.reveal-warning {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-top: 14px;
  padding: 10px 12px;
  border: 1px solid var(--color-warning-border);
  border-radius: var(--radius);
  background: var(--color-warning-background);
  color: var(--color-warning);
  font-size: var(--font-size-12);
  line-height: 1.45;
}

.reveal-warning .icon {
  flex: none;
  margin-top: 1px;
}

.reveal-warning p {
  margin: 0;
}

.remember {
  display: flex;
  align-items: center;
  gap: 9px;
  margin: 20px 0 0 2px;
  font-size: var(--font-size-13);
  font-weight: 400;
  color: var(--color-text);
}

.remember input {
  width: auto;
  margin: 0;
}

.unlock-note,
.failure {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 12px 0 0;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.failure {
  color: var(--color-danger);
}

.grant-duration {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 20px 0 0 2px;
  font-size: var(--font-size-13);
  color: var(--color-text);
}

.grant-duration label {
  display: flex;
  align-items: center;
  gap: 9px;
  margin: 0;
  font-weight: 400;
}


.grant-duration select {
  width: auto;
  margin: 0;
}

.grant-duration p {
  margin: 0;
  font-size: var(--font-size-12);
}

.login-choice {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.login-option {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin: 0 0 0 2px;
  font-size: var(--font-size-13);
  font-weight: 400;
  color: var(--color-text);
}

.login-option input {
  width: auto;
  flex: none;
  margin: 2px 0 0;
}

.login-text {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  overflow-wrap: anywhere;
}

.login-username {
  font-weight: 500;
}

.login-item {
  font-size: var(--font-size-12);
  color: var(--color-text-muted);
}

.sign-in-note {
  margin: 8px 0 0 2px;
  font-size: var(--font-size-12);
}

.password-row {
  display: flex;
  gap: 8px;
  margin-top: 12px;
}

.password-row input {
  flex: 1;
}

.note {
  margin: 12px 0 0;
  font-size: var(--font-size-11);
}

.footer-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 26px -28px 0;
  padding: 16px 28px 18px;
  border-top: 1px solid var(--color-border);
  background: var(--color-surface);
}

.touch-id {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-right: auto;
  min-width: 0;
}

.touch-id.manual {
  gap: 14px;
}

.touch-id-text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 1px;
  font-size: var(--font-size-13);
}

.touch-id-text .link,
.touch-id.manual .link {
  font-size: var(--font-size-12);
  color: var(--color-text-muted);
}

.prompt-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 40px;
  height: 40px;
  color: var(--color-danger);
}

.prompt-slot.small {
  width: 26px;
  height: 26px;
}

.footer-spacer {
  margin-right: auto;
}

.phone-note {
  font-size: var(--font-size-12);
  color: var(--color-text-muted);
}

.request-text > .phone-note {
  margin: 6px 0 0;
}

.compact-card {
  display: flex;
  gap: 12px;
  padding: 14px 14px 12px;
  cursor: pointer;
}

.compact-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.compact-title,
.compact-subtitle {
  margin: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.compact-title {
  font-size: var(--font-size-13);
}

.compact-subtitle {
  margin-top: 1px;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.compact-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 10px;
}

.compact-touch-id {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-right: auto;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.compact-actions .link {
  margin-right: auto;
  font-size: var(--font-size-12);
}

.compact-deny {
  padding: 4px 12px;
  font-size: var(--font-size-12);
}

.no-request {
  margin: 40px auto;
}
</style>
