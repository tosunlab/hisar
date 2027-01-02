<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { api, createEmptyItem, type SecurityKeySSHKeyType, type SSHKeyType } from "../api";
import { cancelEditing, createSecurityKeySSHKey, generateSSHKey, importSSHKey, isSecurityKeyPINRequest, store, takeRestoredDraft } from "../store";
import { isMacPlatform, securityKeyTouchStatus } from "../util";
import AppIcon from "./AppIcon.vue";
import ItemTile from "./ItemTile.vue";

type Mode = "generate" | "import" | "security-key";
// The security key's steps while it makes the key (docs/docs/security/ssh-agent.md#security-key-ssh-keys): waiting for the touch, or for the key's PIN.
type SecurityKeyStep = "details" | "waiting" | "pin";

const restored = takeRestoredDraft()?.sshKey;
// Security key SSH keys are made on a Mac or Linux computer with the key plugged in.
const isSecurityKeyAvailable = computed(() => store.status.securityKeySSHAvailable === true);
const mode = ref<Mode>(restored?.mode ?? "generate");
const title = ref(restored?.title ?? "");
const keyType = ref<SSHKeyType>(restored?.keyType ?? "ed25519");
const privateKeyText = ref(restored?.privateKeyText ?? "");
const passphrase = ref(restored?.passphrase ?? "");
const securityKeyType = ref<SecurityKeySSHKeyType>(restored?.securityKeyType ?? "ed25519");
const isSecurityKeyResident = ref(restored?.isSecurityKeyResident ?? false);
const isSecurityKeyPINRequired = ref(restored?.isSecurityKeyPINRequired ?? false);
const securityKeyStep = ref<SecurityKeyStep>("details");
const securityKeyPIN = ref("");
const securityKeyError = ref("");
const touchCount = ref(0);
const pinInput = ref<HTMLInputElement | null>(null);
const form = ref<HTMLFormElement | null>(null);
const shortcutModifier = isMacPlatform() ? "⌘" : "Ctrl+";
const allMode = computed<Mode[]>(() => (isSecurityKeyAvailable.value ? ["generate", "import", "security-key"] : ["generate", "import"]));
let removeTouchListener: (() => void) | null = null;

if (mode.value === "security-key" && !isSecurityKeyAvailable.value) mode.value = "generate";

watch([mode, title, keyType, privateKeyText, passphrase, securityKeyType, isSecurityKeyResident, isSecurityKeyPINRequired], () => {
  store.editorDraft = {
    mode: "create-ssh-key",
    vaultID: store.selectedVaultID,
    itemID: "",
    item: { ...createEmptyItem(), title: title.value },
    urlText: "",
    isDirty: mode.value !== "generate" || title.value !== "" || keyType.value !== "ed25519" || privateKeyText.value !== "" || passphrase.value !== "",
    sshKey: {
      mode: mode.value, title: title.value, keyType: keyType.value, privateKeyText: privateKeyText.value, passphrase: passphrase.value,
      securityKeyType: securityKeyType.value, isSecurityKeyResident: isSecurityKeyResident.value, isSecurityKeyPINRequired: isSecurityKeyPINRequired.value,
    },
  };
}, { immediate: true });

function handleShortcut(event: KeyboardEvent): void {
  const target = event.target;
  if (store.discardDraftPrompt || !(target instanceof Node) || !(target === document.body || form.value?.contains(target))) {
    return;
  }
  const isCommand = event.metaKey || event.ctrlKey;
  if (isCommand && !event.altKey && !event.shiftKey && (event.key.toLowerCase() === "s" || event.key === "Enter")) {
    event.preventDefault();
    if (!store.isBusy) form.value?.requestSubmit();
  } else if (event.key === "Escape" && !isCommand && !event.defaultPrevented) {
    event.preventDefault();
    if (!store.isBusy) void cancelEditing();
  }
}

onMounted(() => {
  window.addEventListener("keydown", handleShortcut);
  removeTouchListener = Events.On("security-key-touch", () => touchCount.value++);
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleShortcut);
  removeTouchListener?.();
  if (securityKeyStep.value === "waiting") api.cancelSecurityKey().catch(() => undefined);
  store.editorDraft = null;
  privateKeyText.value = "";
  passphrase.value = "";
  securityKeyPIN.value = "";
});

const allKeyTypeOption: { value: SSHKeyType; label: string; description: string }[] = [
  { value: "ed25519", label: "Ed25519", description: "Recommended. Small, fast and supported by current servers and GitHub." },
  { value: "rsa", label: "RSA 4096", description: "For older servers that do not accept Ed25519 keys." },
];

const allSecurityKeyTypeOption: { value: SecurityKeySSHKeyType; label: string; description: string }[] = [
  { value: "ed25519", label: "Ed25519-SK", description: "Recommended. Needs a FIDO2 key with Ed25519, such as a YubiKey 5, and OpenSSH 8.2 or later on servers." },
  { value: "ecdsa", label: "ECDSA-SK", description: "For security keys without Ed25519." },
];

function moveTab(event: KeyboardEvent): void {
  const modes = allMode.value;
  const index = modes.indexOf(mode.value);
  const nextIndex = event.key === "Home" ? 0 : event.key === "End" ? modes.length - 1 : (index + (event.key === "ArrowRight" ? 1 : -1) + modes.length) % modes.length;
  mode.value = modes[nextIndex]!;
  (event.currentTarget as HTMLElement).querySelector<HTMLButtonElement>(`#ssh-tab-${mode.value}`)?.focus();
}

// submitSecurityKey asks the connected key to make the SSH key; it waits for the touch, and asks for the key's PIN when
// the key has one.
async function submitSecurityKey(): Promise<void> {
  securityKeyError.value = "";
  touchCount.value = 0;
  securityKeyStep.value = "waiting";
  const message = await createSecurityKeySSHKey({
    title: title.value, keyType: securityKeyType.value, isResident: isSecurityKeyResident.value, isPINRequired: isSecurityKeyPINRequired.value,
    residentUserName: "", pin: securityKeyPIN.value,
  });
  if (message === "") {
    securityKeyPIN.value = "";
    securityKeyStep.value = "details";
    return;
  }
  if (isSecurityKeyPINRequest(message)) {
    securityKeyStep.value = "pin";
    await nextTick();
    pinInput.value?.focus();
    return;
  }
  securityKeyPIN.value = "";
  securityKeyStep.value = "details";
  if (!/cancelled/i.test(message)) securityKeyError.value = message;
}

function cancelSecurityKey(): void {
  if (securityKeyStep.value === "waiting") api.cancelSecurityKey().catch(() => undefined);
  securityKeyStep.value = "details";
  securityKeyPIN.value = "";
}

async function submitKey(): Promise<void> {
  if (mode.value === "security-key") {
    if (securityKeyStep.value !== "waiting" && title.value.trim() && !(securityKeyStep.value === "pin" && !securityKeyPIN.value)) await submitSecurityKey();
    return;
  }
  if (store.isBusy || !title.value.trim() || (mode.value === "import" && !privateKeyText.value.trim())) return;
  const saved = mode.value === "generate"
    ? await generateSSHKey(title.value, keyType.value)
    : await importSSHKey(title.value, privateKeyText.value, passphrase.value);
  if (saved) {
    privateKeyText.value = "";
    passphrase.value = "";
  }
}
</script>

<template>
  <form ref="form" class="ssh-key-form" @submit.prevent="submitKey">
    <header>
      <ItemTile :title="title || 'SSH key'" :size="52" icon="key" />
      <input v-model="title" class="title-input" name="title" placeholder="SSH key title" aria-label="Title" required autofocus />
    </header>

    <div class="segmented" role="tablist" aria-label="How to add the key" @keydown.right.prevent="moveTab" @keydown.left.prevent="moveTab" @keydown.home.prevent="moveTab" @keydown.end.prevent="moveTab">
      <button id="ssh-tab-generate" type="button" role="tab" aria-controls="ssh-panel-generate" :tabindex="mode === 'generate' ? 0 : -1" :aria-selected="mode === 'generate'" :class="{ active: mode === 'generate' }" @click="mode = 'generate'">
        Generate
      </button>
      <button id="ssh-tab-import" type="button" role="tab" aria-controls="ssh-panel-import" :tabindex="mode === 'import' ? 0 : -1" :aria-selected="mode === 'import'" :class="{ active: mode === 'import' }" @click="mode = 'import'">Import</button>
      <button
        v-if="isSecurityKeyAvailable"
        id="ssh-tab-security-key"
        type="button"
        role="tab"
        aria-controls="ssh-panel-security-key"
        data-testid="ssh-tab-security-key"
        :tabindex="mode === 'security-key' ? 0 : -1"
        :aria-selected="mode === 'security-key'"
        :class="{ active: mode === 'security-key' }"
        @click="mode = 'security-key'"
      >
        Security key
      </button>
    </div>

    <section v-if="mode === 'generate'" id="ssh-panel-generate" role="tabpanel" aria-labelledby="ssh-tab-generate">
    <div class="card editor-card" role="radiogroup" aria-label="Key type">
      <label v-for="option in allKeyTypeOption" :key="option.value" class="key-type" :class="{ selected: keyType === option.value }">
        <input v-model="keyType" type="radio" name="keyType" :value="option.value" />
        <span class="key-type-text">
          <strong>{{ option.label }}</strong>
          <span class="muted">{{ option.description }}</span>
        </span>
      </label>
    </div>
    </section>

    <section v-else-if="mode === 'security-key'" id="ssh-panel-security-key" role="tabpanel" aria-labelledby="ssh-tab-security-key" data-testid="ssh-panel-security-key">
      <div class="card editor-card" role="radiogroup" aria-label="Key type">
        <label v-for="option in allSecurityKeyTypeOption" :key="option.value" class="key-type" :class="{ selected: securityKeyType === option.value }">
          <input v-model="securityKeyType" type="radio" name="securityKeyType" :value="option.value" :disabled="securityKeyStep !== 'details'" />
          <span class="key-type-text">
            <strong>{{ option.label }}</strong>
            <span class="muted">{{ option.description }}</span>
          </span>
        </label>
      </div>
      <div class="card editor-card options">
        <label class="check">
          <input v-model="isSecurityKeyPINRequired" type="checkbox" data-testid="ssh-security-key-pin-required" :disabled="securityKeyStep !== 'details'" />
          <span class="key-type-text">
            <strong>Require the key's PIN to sign</strong>
            <span class="muted">Every signature then needs the PIN as well as a touch (verify-required).</span>
          </span>
        </label>
        <label class="check last">
          <input v-model="isSecurityKeyResident" type="checkbox" data-testid="ssh-security-key-resident" :disabled="securityKeyStep !== 'details'" />
          <span class="key-type-text">
            <strong>Store the key on the security key</strong>
            <span class="muted">A resident key can be loaded on another computer with ssh-keygen -K. It takes one of the key's few resident slots.</span>
          </span>
        </label>
      </div>
      <div v-if="securityKeyStep === 'waiting'" class="card editor-card touch" role="status" data-testid="ssh-security-key-waiting">
        <AppIcon name="securityKey" :size="20" />
        <span>{{ securityKeyTouchStatus(touchCount, false) }}</span>
      </div>
      <div v-else-if="securityKeyStep === 'pin'" class="card editor-card">
        <label class="last">
          <span>Security key PIN</span>
          <input ref="pinInput" v-model="securityKeyPIN" name="securityKeyPIN" type="password" autocomplete="off" data-testid="ssh-security-key-pin" />
        </label>
      </div>
      <p v-if="securityKeyError" class="error" role="alert" data-testid="ssh-security-key-error">{{ securityKeyError }}</p>
      <p class="hint muted">
        The private key is made on the security key and never leaves it. Hisar keeps the key handle, which signs nothing without the key: SSH and git
        signing then need the key plugged into this computer and a touch.
      </p>
    </section>

    <section v-else id="ssh-panel-import" class="card editor-card" role="tabpanel" aria-labelledby="ssh-tab-import">
      <label>
        <span>Private key</span>
        <textarea
          v-model="privateKeyText"
          name="privateKey"
          class="monospace"
          rows="7"
          spellcheck="false"
          autocomplete="off"
          placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
          required
        ></textarea>
      </label>
      <label class="last">
        <span>Passphrase (optional)</span>
        <input v-model="passphrase" name="passphrase" type="password" autocomplete="off" placeholder="Only if the key is protected by one" />
      </label>
      <p class="hint muted">Hisar stores the key without its passphrase; your vault encryption protects it. A security key's file from ssh-keygen -t ed25519-sk imports too.</p>
    </section>

    <div class="row footer">
      <span v-if="mode === 'security-key'" class="muted"><AppIcon name="securityKey" :size="12" /> The private key never leaves your security key</span>
      <span v-else class="muted"><AppIcon name="shield" :size="12" /> The private key never leaves Hisar's encrypted vault</span>
      <div class="spacer"></div>
      <button v-if="mode === 'security-key' && securityKeyStep !== 'details'" type="button" class="ghost" data-testid="ssh-security-key-cancel" @click="cancelSecurityKey">Cancel</button>
      <button v-else type="button" class="ghost" :disabled="store.isBusy" @click="cancelEditing">Cancel <kbd>Esc</kbd></button>
      <button
        class="primary"
        type="submit"
        data-testid="ssh-key-submit"
        :disabled="store.isBusy || !title.trim() || (mode === 'import' && !privateKeyText.trim()) || (mode === 'security-key' && securityKeyStep === 'pin' && !securityKeyPIN)"
        :title="`${shortcutModifier}S or ${shortcutModifier}↩`"
      >
        {{ mode === "generate" ? "Generate key" : mode === "import" ? "Import key" : securityKeyStep === "pin" ? "Continue" : "Create on security key" }} <kbd>{{ shortcutModifier }}S</kbd>
      </button>
    </div>
  </form>
</template>

<style scoped>
.ssh-key-form {
  max-width: 640px;
}

header {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 18px;
}

.title-input {
  padding: 6px 8px;
  border-color: transparent;
  background: transparent;
  font-size: var(--font-size-22);
  font-weight: 600;
}

.title-input:hover {
  border-color: var(--color-border);
}

.segmented {
  display: grid;
  grid-auto-columns: 1fr;
  grid-auto-flow: column;
  max-width: 400px;
  margin-bottom: 12px;
  padding: 3px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.segmented button {
  border: none;
  background: transparent;
  color: var(--color-text-muted);
}

.segmented button.active {
  background: var(--color-selected);
  color: var(--color-text);
  box-shadow: 0 1px 2px var(--color-shadow);
}

.editor-card {
  margin-bottom: 12px;
  padding: 16px;
}

.key-type {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin: 0 0 8px;
  padding: 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  cursor: pointer;
}

.key-type:last-child {
  margin-bottom: 0;
}

.key-type.selected {
  border-color: var(--color-border-strong);
  background: var(--color-surface-raised);
}

.key-type input {
  width: 15px;
  height: 15px;
  margin: 2px 0 0;
  accent-color: var(--color-primary);
}

.key-type-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.key-type-text .muted {
  font-size: var(--font-size-12);
}

label.last {
  margin-bottom: 0;
}

.hint {
  margin: 10px 0 0;
  font-size: var(--font-size-12);
}

.check {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin: 0 0 12px;
}

.check input {
  width: 15px;
  height: 15px;
  margin: 2px 0 0;
  accent-color: var(--color-primary);
}

.touch {
  display: flex;
  align-items: center;
  gap: 10px;
}

.error {
  margin: 0 0 12px;
  color: var(--color-danger);
  font-size: var(--font-size-12);
}

.footer {
  margin-top: 4px;
}

.footer .muted {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--font-size-11);
}
</style>
