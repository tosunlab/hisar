<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { api, getErrorMessage, type SecurityKeySummary } from "../api";
import { isSecurityKeyPINRequest, showNotice, store } from "../store";
import { describeApprovalMethod, describeSecurityKeyVerification, getThisDeviceName, listApprovalMethod, securityKeyTouchStatus } from "../util";
import AppIcon from "./AppIcon.vue";
import CredentialField from "./CredentialField.vue";

// Settings → Security → Security keys: the FIDO2 keys that unlock Hisar on this device instead of the master password.
const allKey = ref<SecurityKeySummary[]>([]);
const loadError = ref("");
type AddStep = "closed" | "details" | "waiting" | "pin";
const addStep = ref<AddStep>("closed");
const name = ref("");
const password = ref("");
const pin = ref("");
const addError = ref("");
const touchCount = ref(0);
const renamingID = ref("");
const newName = ref("");
const removingID = ref("");
const nameInput = ref<HTMLInputElement | null>(null);
const pinInput = ref<HTMLInputElement | null>(null);
let removeTouchListener: (() => void) | null = null;
let generation = 0;
// The approval method (docs/docs/security/accounts.md#approving-with-a-security-key): which confirms approval dialogs, once a key that can approve is added.
const approvalMethod = ref("");
const isSecurityKeyApprovalAvailable = ref(false);
const isBiometricApproval = ref(false);

async function loadApprovalMethod(): Promise<void> {
  try {
    const status = await api.getSSHAgentStatus();
    approvalMethod.value = status.approvalMethod;
    isSecurityKeyApprovalAvailable.value = status.isSecurityKeyApprovalAvailable;
    isBiometricApproval.value = status.isTouchIDApproval;
  } catch {
    isSecurityKeyApprovalAvailable.value = false;
  }
}

async function changeApprovalMethod(method: string): Promise<void> {
  try {
    const status = await api.setApprovalMethod(method);
    approvalMethod.value = status.approvalMethod;
    isSecurityKeyApprovalAvailable.value = status.isSecurityKeyApprovalAvailable;
  } catch (error) {
    store.errorMessage = getErrorMessage(error);
    await loadApprovalMethod();
  }
}

async function load(): Promise<void> {
  const current = ++generation;
  try {
    const listed = await api.listSecurityKeys();
    if (current === generation) {
      allKey.value = listed;
      loadError.value = "";
    }
    await loadApprovalMethod();
  } catch (error) {
    if (current === generation) loadError.value = getErrorMessage(error);
  }
}

async function openAdd(): Promise<void> {
  addStep.value = "details";
  name.value = allKey.value.length === 0 ? "Security key" : "Backup security key";
  password.value = "";
  pin.value = "";
  addError.value = "";
  await nextTick();
  nameInput.value?.select();
}

function closeAdd(): void {
  if (addStep.value === "waiting") api.cancelSecurityKey().catch(() => undefined);
  addStep.value = "closed";
  password.value = "";
  pin.value = "";
  addError.value = "";
}

async function submitAdd(): Promise<void> {
  addError.value = "";
  touchCount.value = 0;
  addStep.value = "waiting";
  try {
    const added = await api.addSecurityKey(password.value, name.value, pin.value);
    password.value = "";
    pin.value = "";
    addStep.value = "closed";
    showNotice(`${added.name} can now unlock Hisar on ${getThisDeviceName()}.`);
    store.status = await api.getStatus();
    await load();
  } catch (error) {
    const message = getErrorMessage(error);
    if (addStep.value === "closed") return;
    if (isSecurityKeyPINRequest(message)) {
      addStep.value = "pin";
      await nextTick();
      pinInput.value?.focus();
      return;
    }
    pin.value = "";
    addStep.value = "details";
    if (!/cancelled/i.test(message)) addError.value = message;
  }
}

function startRename(key: SecurityKeySummary): void {
  renamingID.value = key.id;
  newName.value = key.name;
}

async function submitRename(): Promise<void> {
  try {
    await api.renameSecurityKey(renamingID.value, newName.value);
    renamingID.value = "";
    await load();
  } catch (error) {
    store.errorMessage = getErrorMessage(error);
  }
}

async function remove(key: SecurityKeySummary): Promise<void> {
  try {
    store.status = await api.removeSecurityKey(key.id);
    removingID.value = "";
    showNotice(`${key.name} no longer unlocks Hisar on ${getThisDeviceName()}.`);
    await load();
  } catch (error) {
    store.errorMessage = getErrorMessage(error);
  }
}

function formatDate(value: string | undefined): string {
  if (!value) return "";
  return new Date(value).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

watch(() => store.status.state, (state) => {
  if (state === "unlocked") load();
  else closeAdd();
});

onMounted(() => {
  removeTouchListener = Events.On("security-key-touch", () => touchCount.value++);
  load();
});

onBeforeUnmount(() => {
  generation++;
  removeTouchListener?.();
  closeAdd();
});
</script>

<template>
  <div class="security-keys" data-testid="security-keys">
    <div class="setting">
      <div class="setting-text">
        <strong>Security keys</strong>
        <p class="muted">
          Touch a FIDO2 security key, such as a YubiKey, to unlock Hisar on {{ getThisDeviceName() }} instead of typing your master password. A key with a
          PIN asks for it every time. Your master password still unlocks Hisar, and is still needed after Hisar starts and at least every 14 days. A security
          key does not replace your Secret Key or Emergency Kit.
        </p>
      </div>
      <button v-if="addStep === 'closed'" data-testid="add-security-key" :disabled="allKey.length >= 10" @click="openAdd">Add a security key…</button>
    </div>
    <p v-if="loadError" class="error settings-note" role="alert">{{ loadError }}</p>
    <ul v-if="allKey.length > 0" class="key-list" data-testid="security-key-list">
      <li v-for="key in allKey" :key="key.id" class="key-row" data-testid="security-key-row">
        <AppIcon name="securityKey" :size="18" />
        <form v-if="renamingID === key.id" class="rename" @submit.prevent="submitRename">
          <input v-model="newName" name="securityKeyName" aria-label="Security key name" maxlength="64" required autofocus />
          <button type="button" class="ghost" @click="renamingID = ''">Cancel</button>
          <button class="primary" type="submit">Save</button>
        </form>
        <div v-else class="key-text">
          <strong>{{ key.name }}</strong>
          <span class="muted">
            {{ describeSecurityKeyVerification(key.isUserVerified) }} · Added {{ formatDate(key.addedAt) }}<template v-if="key.lastUsedAt"> · Last used {{ formatDate(key.lastUsedAt) }}</template>
          </span>
          <span v-if="!key.canApprove" class="muted" data-testid="security-key-unlock-only">Unlocks only. Remove it and add it again to approve requests with it.</span>
        </div>
        <template v-if="renamingID !== key.id">
          <template v-if="removingID === key.id">
            <button class="ghost" @click="removingID = ''">Cancel</button>
            <button class="danger-solid" data-testid="confirm-remove-security-key" @click="remove(key)">Remove</button>
          </template>
          <template v-else>
            <button class="ghost" data-testid="rename-security-key" @click="startRename(key)">Rename</button>
            <button class="ghost" data-testid="remove-security-key" @click="removingID = key.id">Remove</button>
          </template>
        </template>
      </li>
    </ul>

    <div v-if="isSecurityKeyApprovalAvailable" class="setting approval-method" data-testid="security-key-approval-method">
      <div class="setting-text">
        <strong id="approval-method-label">Approve requests with</strong>
        <p class="muted">{{ describeApprovalMethod(approvalMethod, isBiometricApproval) }} A key with a PIN asks for it each time. Your phone can still approve.</p>
      </div>
      <select
        name="approvalMethod"
        aria-labelledby="approval-method-label"
        data-testid="approval-method-menu"
        :value="approvalMethod"
        @change="changeApprovalMethod(($event.target as HTMLSelectElement).value)"
      >
        <option v-for="method in listApprovalMethod(isBiometricApproval)" :key="method.value" :value="method.value">{{ method.label }}</option>
      </select>
    </div>

    <form v-if="addStep === 'details'" class="settings-group-form add-form" data-testid="add-security-key-form" @submit.prevent="submitAdd">
      <label>
        <span>Name</span>
        <input ref="nameInput" v-model="name" name="securityKeyName" maxlength="64" required />
      </label>
      <label>
        <span>Master password</span>
        <CredentialField>
          <input v-model="password" name="securityKeyPassword" type="password" autocomplete="current-password" required />
        </CredentialField>
      </label>
      <p v-if="addError" class="error" role="alert" data-testid="add-security-key-error">{{ addError }}</p>
      <div class="row">
        <button type="button" class="ghost" @click="closeAdd">Cancel</button>
        <button class="primary" type="submit">Continue</button>
      </div>
    </form>

    <form v-else-if="addStep === 'pin'" class="settings-group-form add-form" data-testid="security-key-pin-form" @submit.prevent="submitAdd">
      <label>
        <span>Security key PIN</span>
        <input ref="pinInput" v-model="pin" name="securityKeyPIN" type="password" autocomplete="off" required />
      </label>
      <p class="muted">This key has a PIN, so Hisar will ask for it each time you unlock with the key.</p>
      <div class="row">
        <button type="button" class="ghost" @click="closeAdd">Cancel</button>
        <button class="primary" type="submit">Continue</button>
      </div>
    </form>

    <div v-else-if="addStep === 'waiting'" class="settings-group-form waiting" role="status" data-testid="security-key-waiting">
      <AppIcon name="securityKey" :size="22" />
      <p>{{ securityKeyTouchStatus(touchCount, true) }}</p>
      <button type="button" class="ghost" @click="closeAdd">Cancel</button>
    </div>
  </div>
</template>

<style scoped>
.security-keys {
  margin: 0 0 -1px;
  border-bottom: 1px solid var(--color-border);
}

.security-keys > .setting {
  padding: 10px 14px;
  border-bottom: none;
}

.security-keys .settings-group-form {
  margin: 0;
  padding-top: 10px;
  border-top: 1px solid var(--color-border);
  border-bottom: none;
}

.security-keys > .approval-method {
  border-top: 1px solid var(--color-border);
}

.key-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.key-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border-top: 1px solid var(--color-border);
  color: var(--color-text-muted);
}

.key-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.key-text strong {
  color: var(--color-text);
  font-weight: 500;
}

.key-text span {
  font-size: var(--font-size-12);
}

.rename {
  display: flex;
  flex: 1;
  gap: 8px;
}

.rename input {
  flex: 1;
}

.add-form {
  flex-direction: column;
  align-items: stretch;
}

.add-form label {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.add-form .row {
  justify-content: flex-end;
}

.waiting {
  align-items: center;
}

.waiting p {
  flex: 1;
  margin: 0;
}
</style>
