<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { api } from "../api";
import { loadShareAwaitingUnlockQuietly, signOut, store, unlock, unlockWithBiometric, unlockWithSecurityKey } from "../store";
import { biometricReauthReason, biometricUnavailableNow, biometricWaitingStatus, describePerson, getSignOutCopy, isMacPlatform, securityKeyTouchStatus, unlockWithBiometric as unlockWithBiometricLabel } from "../util";
import AppIcon from "./AppIcon.vue";
import HisarLogo from "./HisarLogo.vue";
import PendingRecoveryReminder from "./PendingRecoveryReminder.vue";
import CredentialField from "./CredentialField.vue";
import SecretKeyHelp from "./SecretKeyHelp.vue";

const signOutCopy = computed(() => getSignOutCopy(true, store.status.emergencyKit));
const isHelpShown = ref(false);
const kitReminder = computed(() => store.interruptedKitOperationID
  ? "Hisar locked while you were saving your Emergency Kit. Unlock to continue."
  : store.status.emergencyKit?.savedBy
    ? "Your Emergency Kit needs confirmation. Unlock Hisar to continue."
    : "Your Emergency Kit isn't saved yet. Unlock Hisar to save it.");
const password = ref("");
const isConfirmingSignOut = ref(false);
const isWaitingForTouchID = ref(false);
const promptSlot = ref<HTMLElement | null>(null);
const passwordInput = ref<HTMLInputElement | null>(null);
const signOutLink = ref<HTMLButtonElement | null>(null);
// securityKeyStep is the security key unlock: "waiting" while Hisar asks the key, "pin" while it asks for the key's PIN.
const securityKeyStep = ref<"idle" | "waiting" | "pin">("idle");
const securityKeyPIN = ref("");
const securityKeyTouchCount = ref(0);
const securityKeyPINInput = ref<HTMLInputElement | null>(null);
let removeSecurityKeyTouchListener: (() => void) | null = null;
const cancelSignOutButton = ref<HTMLButtonElement | null>(null);

async function confirmSignOut(): Promise<void> {
  isConfirmingSignOut.value = true;
  await nextTick();
  cancelSignOutButton.value?.focus();
}

async function cancelSignOut(): Promise<void> {
  isConfirmingSignOut.value = false;
  await nextTick();
  signOutLink.value?.focus();
}

function sendPromptFrame(): void {
  const slot = promptSlot.value;
  if (!slot || !isWaitingForTouchID.value) {
    return;
  }
  const rectangle = slot.getBoundingClientRect();
  api.setTouchIDPromptFrame(rectangle.x, rectangle.y, rectangle.width, rectangle.height).catch(() => undefined);
}

async function startTouchID(): Promise<void> {
  if (isWaitingForTouchID.value) {
    return;
  }
  isWaitingForTouchID.value = true;
  await nextTick();
  sendPromptFrame();
  await unlockWithBiometric();
  isWaitingForTouchID.value = false;
  api.clearTouchIDPromptFrame().catch(() => undefined);
  nextTick(() => {
    if (!isConfirmingSignOut.value) passwordInput.value?.focus();
  });
}

function cancelTouchID(): void {
  if (isWaitingForTouchID.value) {
    api.cancelTouchIDPrompt().catch(() => undefined);
  }
}

// startSecurityKey asks a connected security key to unlock. isQuiet is the lock screen asking by itself, which shows no
// error when no key is connected.
async function startSecurityKey(isQuiet = false): Promise<void> {
  if (securityKeyStep.value === "waiting") return;
  cancelTouchID();
  const pin = securityKeyPIN.value;
  securityKeyPIN.value = "";
  securityKeyTouchCount.value = 0;
  securityKeyStep.value = "waiting";
  const result = await unlockWithSecurityKey(pin, isQuiet);
  if (result === "pin") {
    securityKeyStep.value = "pin";
    await nextTick();
    securityKeyPINInput.value?.focus();
    return;
  }
  securityKeyStep.value = "idle";
  if (result !== "unlocked") nextTick(() => passwordInput.value?.focus());
}

function cancelSecurityKey(): void {
  if (securityKeyStep.value === "waiting") api.cancelSecurityKey().catch(() => undefined);
  securityKeyStep.value = "idle";
  securityKeyPIN.value = "";
}

async function submitUnlock(): Promise<void> {
  cancelTouchID();
  cancelSecurityKey();
  await unlock(password.value);
  password.value = "";
}

const layoutObserver = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(sendPromptFrame);

// On Linux the fingerprint reader must not be claimed while the window is unfocused, and fprintd shows no prompt of its
// own, so Hisar starts the scan only while focused and stops it on blur. The Mac starts it immediately.
function resumeFingerprintOnFocus(): void {
  if (store.status.biometricReady && !isWaitingForTouchID.value) {
    startTouchID();
  }
}

onMounted(() => {
  loadShareAwaitingUnlockQuietly();
  window.addEventListener("focus", loadShareAwaitingUnlockQuietly);
  window.addEventListener("resize", sendPromptFrame);
  layoutObserver?.observe(document.body);
  passwordInput.value?.focus();
  removeSecurityKeyTouchListener = Events.On("security-key-touch", () => securityKeyTouchCount.value++);
  if (store.status.biometricReady && (isMacPlatform() || document.hasFocus())) {
    startTouchID();
  } else if (store.status.securityKeyReady) {
    startSecurityKey(true);
  }
  if (!isMacPlatform()) {
    window.addEventListener("blur", cancelTouchID);
    window.addEventListener("focus", resumeFingerprintOnFocus);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener("focus", loadShareAwaitingUnlockQuietly);
  store.allShareAwaitingUnlock = [];
  window.removeEventListener("resize", sendPromptFrame);
  layoutObserver?.disconnect();
  if (!isMacPlatform()) {
    window.removeEventListener("blur", cancelTouchID);
    window.removeEventListener("focus", resumeFingerprintOnFocus);
  }
  cancelTouchID();
  cancelSecurityKey();
  removeSecurityKeyTouchListener?.();
  api.clearTouchIDPromptFrame().catch(() => undefined);
});
</script>

<template>
  <div class="page">
    <div class="title-bar"></div>
    <div class="page-body">
      <div class="unlock">
        <HisarLogo :size="32" />
        <div class="heading">
          <h1>Hisar is locked</h1>
          <p class="muted" data-testid="locked-account">{{ store.status.email }} · {{ store.status.server.replace(/^https?:\/\//, "") }}</p>
        </div>
        <p v-if="store.status.emergencyKit" class="muted" data-testid="locked-kit-reminder">{{ kitReminder }}</p>
        <PendingRecoveryReminder />
        <ul v-if="store.allShareAwaitingUnlock.length > 0" class="awaiting-list" data-testid="share-awaiting-unlock">
          <li v-for="awaiting in store.allShareAwaitingUnlock" :key="awaiting.invitationId" class="awaiting" role="status">
            <AppIcon name="users" :size="15" />
            <span><strong>{{ describePerson(awaiting.recipientName, awaiting.recipientEmail) }}</strong> accepted your invitation to a vault. Unlock to finish sharing.</span>
          </li>
        </ul>
        <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
        <p v-if="store.status.biometricSetupError" class="muted" role="status" data-testid="biometric-setup-error">{{ store.status.biometricSetupError }}</p>

        <form class="unlock-form" @submit.prevent="submitUnlock">
          <label class="password-field">
            <AppIcon name="lock" />
            <CredentialField>
            <input
              ref="passwordInput"
              v-model="password"
              name="password"
              type="password"
              aria-label="Master password"
              placeholder="Master password"
              autocomplete="current-password"
              required
            />
            </CredentialField>
            <button
              v-if="store.status.biometricReady"
              type="button"
              class="touch-id-button"
              :class="{ waiting: isWaitingForTouchID }"
              :aria-label="unlockWithBiometricLabel()"
              :title="unlockWithBiometricLabel()"
              data-testid="use-touch-id"
              @click="startTouchID"
            >
              <span ref="promptSlot" class="prompt-slot" data-testid="touch-id-slot">
                <AppIcon v-if="!isWaitingForTouchID || !api.hasNativeTouchIDView" name="fingerprint" />
              </span>
            </button>
          </label>
          <p v-if="store.status.biometricEnabled && !store.status.biometricReady && !store.status.biometricSetupError" class="muted" data-testid="biometric-password-reason">
            {{ store.status.biometricAvailable ? biometricReauthReason() : biometricUnavailableNow() }}
          </p>
          <button class="primary" type="submit" :disabled="store.isBusy">{{ store.isBusy ? "Unlocking…" : "Unlock" }}</button>
        </form>
        <form v-if="securityKeyStep === 'pin'" class="unlock-form" data-testid="security-key-pin-form" @submit.prevent="startSecurityKey()">
          <label class="password-field">
            <AppIcon name="securityKey" />
            <input
              ref="securityKeyPINInput"
              v-model="securityKeyPIN"
              name="securityKeyPIN"
              type="password"
              aria-label="Security key PIN"
              placeholder="Security key PIN"
              autocomplete="off"
              required
            />
          </label>
          <button type="button" class="ghost" @click="cancelSecurityKey">Cancel</button>
          <button class="primary" type="submit">Unlock</button>
        </form>
        <div v-else-if="securityKeyStep === 'waiting'" class="security-key-waiting" role="status" data-testid="security-key-waiting">
          <AppIcon name="securityKey" />
          <span>{{ securityKeyTouchStatus(securityKeyTouchCount, false) }}</span>
          <button type="button" class="link" @click="cancelSecurityKey">Cancel</button>
        </div>
        <button v-else-if="store.status.securityKeyReady" type="button" class="ghost security-key-button" data-testid="use-security-key" @click="startSecurityKey()">
          <AppIcon name="securityKey" /> Unlock with security key
        </button>
        <p class="muted status" aria-live="polite" data-testid="unlock-status">
          {{ isWaitingForTouchID ? biometricWaitingStatus() : "" }}
        </p>
        <button class="link" @click="isHelpShown = true">Can't find your Secret Key?</button>

        <div class="sign-out">
          <button v-if="!isConfirmingSignOut" ref="signOutLink" class="link" @click="confirmSignOut">Sign out of this device</button>
          <div v-else class="card confirm" @keydown.esc.stop.prevent="cancelSignOut">
            <p><strong>{{ signOutCopy.title }}</strong></p>
            <p>{{ signOutCopy.message }}</p>
            <div class="row">
              <button ref="cancelSignOutButton" class="ghost" @click="cancelSignOut">Cancel</button>
              <button class="danger-solid" data-testid="confirm-sign-out" @click="signOut"><AppIcon name="signOut" /> Sign out</button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
  <SecretKeyHelp v-if="isHelpShown" @close="isHelpShown = false" />
</template>

<style scoped>
.awaiting-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
}

.awaiting {
  display: flex;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius);
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: var(--font-size-12);
  line-height: 1.4;
}

.awaiting strong {
  color: var(--color-text);
}

.awaiting svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-text-muted);
}

.unlock {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 18px;
  width: min(360px, 100%);
}

.heading {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

h1 {
  margin: 0;
  font-size: var(--font-size-17);
  font-weight: 600;
}

.heading p {
  margin: 0;
  font-size: var(--font-size-12);
}

.unlock-form {
  display: flex;
  gap: 8px;
  width: 100%;
}

.password-field {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 8px;
  height: 36px;
  margin: 0;
  padding: 0 5px 0 11px;
  box-sizing: border-box;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius);
  background: var(--color-surface);
  color: var(--color-text-muted);
}

.password-field:focus-within {
  border-color: var(--color-focus);
  box-shadow: 0 0 0 3px var(--color-focus-ring);
}

.password-field input,
.password-field input:hover,
.password-field input:focus {
  flex: 1;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  box-shadow: none;
  color: var(--color-text);
  outline: none;
}

.touch-id-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: var(--color-selected);
  color: var(--color-danger);
}

.touch-id-button.waiting {
  background: transparent;
}

.prompt-slot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
}

.security-key-waiting {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 10px 12px;
  box-sizing: border-box;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius);
  background: var(--color-surface);
  color: var(--color-text-secondary);
  font-size: var(--font-size-12);
}

.security-key-waiting span {
  flex: 1;
}

.security-key-button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.status {
  margin: -6px 0 0;
  font-size: var(--font-size-12);
}

.error {
  width: 100%;
  margin: 0;
}

.sign-out {
  margin-top: 6px;
  text-align: center;
  font-size: var(--font-size-12);
}

.confirm {
  padding: 14px 16px;
}

.confirm p {
  margin: 0 0 10px;
}

.confirm .row {
  justify-content: center;
}
</style>
