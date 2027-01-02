<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { api, getErrorMessage, type CreatedServiceAccount, type ServiceAccount, type ServiceAccountApproval } from "../api";
import { copyText, store } from "../store";
import { useSettingsRowVisibility } from "../settingsSections";
import { formatDateTime, formatExpiresIn, formatTimeAgo } from "../util";
import AppIcon from "./AppIcon.vue";

// Service accounts (docs/docs/security/service-accounts.md): tokens that let CI read the vaults the user gives them. The token is shown once, right
// after it is created, and never again.

const approvalPollInterval = 5000;

const isRowVisible = useSettingsRowVisibility();
const allServiceAccount = ref<ServiceAccount[]>([]);
const allApproval = ref<ServiceAccountApproval[]>([]);
const hasLoaded = ref(false);
const isWorking = ref(false);
const errorMessage = ref("");
const notice = ref("");
const isCreating = ref(false);
const newName = ref("");
const newLifetimeDays = ref(90);
const isNewApprovalRequired = ref(false);
const newVaultIDs = ref<string[]>([]);
const created = ref<CreatedServiceAccount | null>(null);
const grantingServiceAccountID = ref("");
const grantVaultID = ref("");
const deletingServiceAccountID = ref("");
const requiringApprovalID = ref("");
const approvalPassword = ref("");
const passwordApprovalID = ref("");
const now = ref(new Date());
let pollTimer: ReturnType<typeof setInterval> | undefined;

// Only shared and organization vaults the user owns can be given (docs/docs/security/service-accounts.md).
const allGrantableVault = computed(() => store.allVault.filter((vault) => vault.role === "owner" && vault.type !== "personal"));

function listGrantableVaults(serviceAccount: ServiceAccount) {
  return allGrantableVault.value.filter((vault) => !serviceAccount.vaults.some((grant) => grant.vaultId === vault.id && !grant.isOutdated));
}

async function run<Result>(action: () => Promise<Result>): Promise<Result | undefined> {
  isWorking.value = true;
  errorMessage.value = "";
  notice.value = "";
  try {
    return await action();
  } catch (error) {
    errorMessage.value = getErrorMessage(error);
    return undefined;
  } finally {
    isWorking.value = false;
  }
}

async function load(): Promise<void> {
  const listed = await run(() => api.listAllServiceAccount());
  if (listed) {
    allServiceAccount.value = listed;
  }
  hasLoaded.value = true;
}

async function loadApprovals(): Promise<void> {
  now.value = new Date();
  try {
    allApproval.value = await api.listAllServiceAccountApproval();
  } catch {
    // A failed poll keeps the last list; the next poll tries again.
  }
}

function describeRotation(rotatedCount: number, rotationError: string): string {
  if (rotationError) {
    return `Hisar will rotate the keys it held on its next sync: ${rotationError}`;
  }
  return rotatedCount > 0 ? `Rotated the key of ${rotatedCount === 1 ? "1 vault" : `${rotatedCount} vaults`} it could read.` : "";
}

function startCreating(): void {
  created.value = null;
  newName.value = "";
  newLifetimeDays.value = 90;
  isNewApprovalRequired.value = false;
  newVaultIDs.value = [];
  isCreating.value = true;
}

async function submitCreate(): Promise<void> {
  const result = await run(() => api.createServiceAccount(newName.value.trim(), newLifetimeDays.value, isNewApprovalRequired.value, newVaultIDs.value));
  if (!result) {
    return;
  }
  isCreating.value = false;
  created.value = result;
  await load();
}

async function copyToken(): Promise<void> {
  if (created.value) {
    await copyText(created.value.token, "Token");
  }
}

function dismissToken(): void {
  created.value = null;
}

async function grant(serviceAccount: ServiceAccount): Promise<void> {
  if (!grantVaultID.value) {
    return;
  }
  const vaultID = grantVaultID.value;
  if (await run(async () => (await api.grantServiceAccountVault(serviceAccount.id, vaultID), true))) {
    grantingServiceAccountID.value = "";
    grantVaultID.value = "";
    await load();
  }
}

async function revoke(serviceAccount: ServiceAccount, vaultID: string): Promise<void> {
  const result = await run(() => api.revokeServiceAccountVault(serviceAccount.id, vaultID));
  if (result) {
    await load();
    notice.value = describeRotation(result.rotatedCount, result.rotationError);
  }
}

async function confirmDelete(serviceAccount: ServiceAccount): Promise<void> {
  const result = await run(() => api.deleteServiceAccount(serviceAccount.id));
  if (result) {
    deletingServiceAccountID.value = "";
    await load();
    notice.value = [`Deleted ${serviceAccount.name}. Its token no longer works.`, describeRotation(result.rotatedCount, result.rotationError)].filter(Boolean).join(" ");
  }
}

async function confirmRequireApproval(serviceAccount: ServiceAccount): Promise<void> {
  if (await run(async () => (await api.requireServiceAccountApproval(serviceAccount.id), true))) {
    requiringApprovalID.value = "";
    await load();
  }
}

async function answer(approval: ServiceAccountApproval, isApproved: boolean): Promise<void> {
  const password = passwordApprovalID.value === approval.requestId ? approvalPassword.value : "";
  const result = await run(async () => {
    await api.answerServiceAccountApproval(approval.requestId, isApproved, password);
    return true;
  });
  if (result) {
    passwordApprovalID.value = "";
    approvalPassword.value = "";
    await loadApprovals();
    return;
  }
  if (isApproved && errorMessage.value.includes("master password")) {
    passwordApprovalID.value = approval.requestId;
  }
}

function describeServiceAccount(serviceAccount: ServiceAccount): string {
  const expiry = serviceAccount.isExpired ? "Expired" : `Expires ${formatDateTime(serviceAccount.expiresAt)}`;
  const use = serviceAccount.lastUsedAt ? `Last used ${formatTimeAgo(serviceAccount.lastUsedAt)}` : "Never used";
  return `${expiry} · ${use}`;
}

onMounted(() => {
  void load();
  void loadApprovals();
  pollTimer = setInterval(() => void loadApprovals(), approvalPollInterval);
});

onBeforeUnmount(() => {
  if (pollTimer) {
    clearInterval(pollTimer);
  }
});
</script>

<template>
  <section v-show="isRowVisible('service-accounts')" class="settings-block" data-testid="service-accounts-section">
    <p class="section-label">Service accounts</p>

    <div v-if="allApproval.length > 0" class="settings-group" data-testid="service-account-approvals">
      <div v-for="approval in allApproval" :key="approval.requestId" class="setting" :data-testid="`service-account-approval-${approval.requestId}`">
        <span class="settings-row-icon"><AppIcon name="clock" :size="14" /></span>
        <div class="setting-text">
          <strong>{{ approval.serviceAccountName }} wants to sign in</strong>
          <p class="muted">
            From {{ approval.host || "an unknown address" }} · Reads {{ approval.vaultNames.length > 0 ? approval.vaultNames.join(", ") : "no vaults" }} · {{ formatExpiresIn(approval.expiresAt, now) }}
          </p>
          <p v-if="approval.context" class="muted">Reported by the runner: {{ approval.context }}</p>
          <form v-if="passwordApprovalID === approval.requestId" class="settings-group-form" @submit.prevent="answer(approval, true)">
            <input v-model="approvalPassword" type="password" aria-label="Master password" placeholder="Master password" autocomplete="current-password" autofocus />
          </form>
        </div>
        <button class="ghost" :disabled="isWorking" :data-testid="`deny-service-account-approval-${approval.requestId}`" @click="answer(approval, false)">Deny</button>
        <button class="primary" :disabled="isWorking" :data-testid="`approve-service-account-approval-${approval.requestId}`" @click="answer(approval, true)">Approve</button>
      </div>
    </div>

    <div v-if="created" class="settings-group token-panel" data-testid="service-account-token">
      <div class="setting">
        <div class="setting-text">
          <strong>Token for {{ created.serviceAccount.name }}</strong>
          <p class="warning-text">Anyone with this token can read these vaults until it expires. Hisar shows it only now.</p>
          <p class="muted">Store it as the CI secret HISAR_SERVICE_ACCOUNT_TOKEN.</p>
          <code class="token monospace" data-testid="service-account-token-text">{{ created.token }}</code>
          <p v-for="grantError in created.grantErrors" :key="grantError" class="warning-text">Couldn't give it {{ grantError }}</p>
        </div>
      </div>
      <div class="setting">
        <span class="setting-text"></span>
        <button data-testid="copy-service-account-token" @click="copyToken">Copy</button>
        <button class="primary" data-testid="dismiss-service-account-token" @click="dismissToken">Done</button>
      </div>
    </div>

    <form v-if="isCreating" class="settings-group" data-testid="create-service-account-form" @submit.prevent="submitCreate">
        <div class="setting">
          <div class="setting-text"><strong>Name</strong></div>
          <input v-model="newName" class="name-input" name="serviceAccountName" aria-label="Name" placeholder="GitHub deploy" autocomplete="off" autofocus required />
        </div>
        <div class="setting">
          <div class="setting-text"><strong>Expires after</strong></div>
          <select v-model.number="newLifetimeDays" aria-label="Expires after" data-testid="service-account-lifetime">
            <option :value="7">7 days</option>
            <option :value="30">30 days</option>
            <option :value="90">90 days</option>
            <option :value="180">180 days</option>
            <option :value="366">1 year</option>
          </select>
        </div>
        <div class="setting">
          <div class="setting-text">
            <strong>Require approval</strong>
            <p class="muted">Each sign-in waits until you approve it on your iPhone or here. A leaked token alone reads nothing. This can't be turned off later.</p>
          </div>
          <input v-model="isNewApprovalRequired" type="checkbox" aria-label="Require approval" data-testid="service-account-require-approval" />
        </div>
        <div v-for="vault in allGrantableVault" :key="vault.id" class="setting">
          <div class="setting-text"><strong>{{ vault.name }}</strong></div>
          <input v-model="newVaultIDs" type="checkbox" :value="vault.id" :aria-label="`Can read ${vault.name}`" :data-testid="`service-account-vault-${vault.id}`" />
        </div>
        <p v-if="allGrantableVault.length === 0" class="muted settings-note">Only shared vaults you own can be given to a service account. You can give vaults later.</p>
        <div class="setting">
          <span class="setting-text"></span>
          <button type="button" class="ghost" @click="isCreating = false">Cancel</button>
          <button class="primary" type="submit" data-testid="submit-service-account" :disabled="isWorking || !newName.trim()">Create</button>
        </div>
    </form>

    <p v-if="!hasLoaded" class="muted empty-note">Loading service accounts…</p>
    <div v-else class="settings-group">
      <div v-for="serviceAccount in allServiceAccount" :key="serviceAccount.id" class="setting" :data-testid="`service-account-${serviceAccount.id}`">
        <span class="settings-row-icon"><AppIcon name="terminal" :size="14" /></span>
        <div class="setting-text">
          <strong class="title-line">
            <span class="title-text">{{ serviceAccount.name }}</span>
            <span v-if="serviceAccount.requireApproval" class="tag accent">Requires approval</span>
            <span v-if="serviceAccount.isExpired" class="tag">Expired</span>
          </strong>
          <p class="muted">{{ describeServiceAccount(serviceAccount) }}</p>
          <p v-if="serviceAccount.vaults.length === 0" class="muted">Reads no vaults</p>
          <p v-for="vault in serviceAccount.vaults" :key="vault.vaultId" class="muted vault-line">
            Reads {{ vault.vaultName }}<span v-if="vault.isOutdated" class="warning-text"> · Needs the vault's new key</span>
            <button v-if="vault.isOutdated" class="link" :disabled="isWorking" @click="(grantVaultID = vault.vaultId), grant(serviceAccount)">Give again</button>
            <button class="link" :disabled="isWorking" :data-testid="`revoke-service-account-vault-${serviceAccount.id}-${vault.vaultId}`" @click="revoke(serviceAccount, vault.vaultId)">Take back</button>
          </p>
          <form v-if="grantingServiceAccountID === serviceAccount.id" class="settings-group-form" @submit.prevent="grant(serviceAccount)">
            <select v-model="grantVaultID" aria-label="Vault" data-testid="grant-service-account-vault">
              <option value="" disabled>Choose a vault</option>
              <option v-for="vault in listGrantableVaults(serviceAccount)" :key="vault.id" :value="vault.id">{{ vault.name }}</option>
            </select>
            <button type="button" class="ghost" @click="grantingServiceAccountID = ''">Cancel</button>
            <button class="primary" type="submit" :disabled="isWorking || !grantVaultID">Give</button>
          </form>
          <p v-if="requiringApprovalID === serviceAccount.id" class="revoke-note">Every sign-in will wait for your approval. This can't be turned off.</p>
          <p v-if="deletingServiceAccountID === serviceAccount.id" class="revoke-note">Its token stops working at once, and Hisar rotates the keys of the vaults it could read.</p>
        </div>
        <template v-if="deletingServiceAccountID === serviceAccount.id">
          <button class="ghost" @click="deletingServiceAccountID = ''">Cancel</button>
          <button class="danger-solid" data-testid="confirm-delete-service-account" :disabled="isWorking" @click="confirmDelete(serviceAccount)">Delete</button>
        </template>
        <template v-else-if="requiringApprovalID === serviceAccount.id">
          <button class="ghost" @click="requiringApprovalID = ''">Cancel</button>
          <button class="primary" data-testid="confirm-require-approval" :disabled="isWorking" @click="confirmRequireApproval(serviceAccount)">Require approval</button>
        </template>
        <template v-else>
          <button v-if="!serviceAccount.requireApproval" class="ghost" :data-testid="`require-approval-${serviceAccount.id}`" @click="requiringApprovalID = serviceAccount.id">Require approval…</button>
          <button class="ghost" :disabled="serviceAccount.isExpired" :data-testid="`grant-service-account-${serviceAccount.id}`" @click="(grantingServiceAccountID = serviceAccount.id), (grantVaultID = '')">Give vault…</button>
          <button class="danger" :data-testid="`delete-service-account-${serviceAccount.id}`" @click="deletingServiceAccountID = serviceAccount.id">Delete…</button>
        </template>
      </div>
      <div class="setting">
        <p class="muted setting-text">A service account lets CI run <code>hisar run</code>, <code>hisar read</code> and <code>hisar get</code> with a token, reading only the vaults you give it.</p>
        <button data-testid="create-service-account" :disabled="isCreating" @click="startCreating">Create service account…</button>
      </div>
    </div>
    <p v-if="notice" class="muted settings-note" data-testid="service-account-notice">{{ notice }}</p>
    <p v-if="errorMessage" class="error settings-note" role="alert" data-testid="service-account-error">{{ errorMessage }}</p>
  </section>
</template>

<style scoped>
.name-input {
  flex: 0 1 280px;
  min-width: 0;
}

.token {
  display: block;
  margin-top: 8px;
  padding: 8px;
  word-break: break-all;
  user-select: text;
  -webkit-user-select: text;
  font-size: var(--font-size-12);
}

.vault-line button.link {
  margin-left: 8px;
}

.setting-text .revoke-note {
  margin-top: 6px;
  color: var(--color-danger-text);
}
</style>
