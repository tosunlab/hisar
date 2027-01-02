<script setup lang="ts">
import { computed, ref } from "vue";
import { copyText, removeSSHCertificateAuthority, store } from "../store";
import { describeExtensions, formatCertificateExpiry, formatValidity } from "../sshCertificates";
import { isSecurityKeySSHKeyType } from "../util";
import AppIcon from "./AppIcon.vue";
import AccountDialog from "./AccountDialog.vue";
import SSHCertificateAuthorityDialog from "./SSHCertificateAuthorityDialog.vue";
import SSHCertificateIssueDialog from "./SSHCertificateIssueDialog.vue";

// canEdit: the user may edit the key's vault, which changing its authority and saving certificates on it need.
defineProps<{ canEdit: boolean; vaultName: string }>();

const openDialog = ref<"" | "policy" | "issue" | "remove">("");
const selectedKey = computed(() => store.selectedItem);
const authority = computed(() => selectedKey.value?.certificateAuthority ?? null);
// A security key SSH key cannot be an authority: Hisar signs certificates with the authority's private key itself.
const canBeAuthority = computed(() => !isSecurityKeySSHKeyType(selectedKey.value?.keyType ?? ""));
const allCertificate = computed(() => selectedKey.value?.sshCertificates ?? []);
const policyRows = computed(() => {
  const policy = authority.value?.policy;
  if (!policy) return [];
  return [
    { name: "Principals", value: (policy.defaultPrincipals ?? []).join(", ") || "Chosen per certificate", isMonospace: true },
    { name: "Also allowed", value: (policy.allowedPrincipals ?? []).join(", "), isMonospace: true },
    { name: "Valid for", value: `${formatValidity(policy.defaultValiditySeconds)}, at most ${formatValidity(policy.maximumValiditySeconds)}`, isMonospace: false },
    { name: "Allows", value: describeExtensions(policy.extensions), isMonospace: false },
    { name: "Only from", value: (policy.sourceAddresses ?? []).join(", "), isMonospace: true },
    { name: "Only this command", value: policy.forceCommand, isMonospace: true },
  ].filter((row) => row.value !== "");
});

async function confirmRemove(): Promise<void> {
  if (await removeSSHCertificateAuthority()) openDialog.value = "";
}
</script>

<template>
  <section v-if="selectedKey" class="card ssh-certificates" data-testid="ssh-certificate-panel">
    <template v-if="authority">
      <div class="row heading-row">
        <div class="heading-text">
          <strong><AppIcon name="shield" /> Certificate authority</strong>
          <p class="muted">Servers that trust this key let in the SSH keys it certifies. Everyone who may edit “{{ vaultName }}” can issue certificates with it.</p>
        </div>
      </div>
      <p v-if="authority.policyError" class="error" role="alert">{{ authority.policyError }}</p>
      <dl class="policy" data-testid="ssh-authority-policy">
        <template v-for="row in policyRows" :key="row.name">
          <dt>{{ row.name }}</dt>
          <dd :class="{ monospace: row.isMonospace }">{{ row.value }}</dd>
        </template>
      </dl>
      <div class="trust-line">
        <span class="trust-label">On servers, in the file <span class="monospace">TrustedUserCAKeys</span> names</span>
        <div class="command-row">
          <code class="monospace" data-testid="ssh-trusted-user-ca-line">{{ authority.trustedUserCAKeysLine }}</code>
          <button class="ghost icon-button" aria-label="Copy the TrustedUserCAKeys line" title="Copy" @click="copyText(authority.trustedUserCAKeysLine, 'TrustedUserCAKeys line')"><AppIcon name="copy" /></button>
        </div>
      </div>
      <div class="trust-line">
        <span class="trust-label">On computers, in <span class="monospace">~/.ssh/known_hosts</span>, to trust host certificates</span>
        <div class="command-row">
          <code class="monospace" data-testid="ssh-known-hosts-line">{{ authority.knownHostsLine }}</code>
          <button class="ghost icon-button" aria-label="Copy the known_hosts line" title="Copy" @click="copyText(authority.knownHostsLine, 'known_hosts line')"><AppIcon name="copy" /></button>
        </div>
      </div>
      <div v-if="canEdit" class="row actions">
        <button data-testid="ssh-edit-policy" @click="openDialog = 'policy'"><AppIcon name="edit" /> Edit policy</button>
        <div class="spacer"></div>
        <button class="ghost" data-testid="ssh-remove-authority" @click="openDialog = 'remove'">Stop being a certificate authority</button>
      </div>
    </template>
    <div v-else-if="canEdit && canBeAuthority" class="row heading-row">
      <div class="heading-text">
        <strong>Certificate authority</strong>
        <p class="muted">Sign short-lived certificates with this key, so servers trust one key instead of everyone's. Hisar's SSH agent then stops offering it.</p>
      </div>
      <button data-testid="ssh-use-as-authority" @click="openDialog = 'policy'"><AppIcon name="shield" /> Use as certificate authority</button>
    </div>

    <div class="certificates">
      <div class="row heading-row">
        <div class="heading-text">
          <strong>Certificates</strong>
          <p v-if="allCertificate.length === 0" class="muted">A certificate lets this key sign in to servers that trust a certificate authority, until it expires.</p>
        </div>
        <button class="primary" data-testid="ssh-issue-certificate" @click="openDialog = 'issue'"><AppIcon name="plus" /> Issue certificate</button>
      </div>
      <ul v-if="allCertificate.length > 0" class="certificate-list">
        <li v-for="certificate in allCertificate" :key="certificate.serial" class="certificate-row" data-testid="ssh-certificate">
          <div class="certificate-text">
            <span>as <span class="monospace">{{ (certificate.principals ?? []).join(", ") }}</span> · by {{ certificate.authorityTitle || certificate.authorityFingerprint }}</span>
            <small class="muted">{{ formatCertificateExpiry(certificate.validBefore) }} · {{ describeExtensions(certificate.extensions) }}</small>
          </div>
          <button class="ghost icon-button" aria-label="Copy certificate" title="Copy" @click="copyText(certificate.text, 'Certificate')"><AppIcon name="copy" /></button>
        </li>
      </ul>
    </div>

    <SSHCertificateAuthorityDialog
      v-if="openDialog === 'policy'"
      :key-title="selectedKey.title"
      :vault-name="vaultName"
      :policy="authority?.policy ?? null"
      @close="openDialog = ''"
    />
    <SSHCertificateIssueDialog v-if="openDialog === 'issue'" :key-title="selectedKey.title" @close="openDialog = ''" />
    <AccountDialog
      v-if="openDialog === 'remove'"
      :title="`Stop using “${selectedKey.title}” as a certificate authority?`"
      subtitle="Hisar stops issuing certificates with it. Certificates it issued stay valid until they expire, and servers trust the key until you take it out of TrustedUserCAKeys."
      icon="shield"
      is-danger
      :is-closable="!store.isBusy"
      data-testid="ssh-remove-authority-dialog"
      @close="openDialog = ''"
    >
      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <div class="row actions">
        <button type="button" class="ghost" :disabled="store.isBusy" data-dialog-initial-focus @click="openDialog = ''">Cancel</button>
        <button type="button" class="danger-solid" :disabled="store.isBusy" data-testid="ssh-remove-authority-confirm" @click="confirmRemove">Stop issuing</button>
      </div>
    </AccountDialog>
  </section>
</template>

<style scoped>
.ssh-certificates {
  margin-top: 12px;
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.heading-row {
  align-items: flex-start;
  gap: 12px;
}

.heading-text {
  flex: 1;
  min-width: 0;
}

.heading-text strong {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.heading-text p {
  margin: 4px 0 0;
  font-size: var(--font-size-12);
}

.policy {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 4px 12px;
  margin: 0;
  font-size: var(--font-size-12);
}

.policy dt {
  color: var(--color-text-secondary);
}

.policy dd {
  margin: 0;
  overflow-wrap: anywhere;
}

.trust-label {
  font-size: var(--font-size-11);
  color: var(--color-text-secondary);
}

.command-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  padding: 6px 6px 6px 10px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.command-row code {
  flex: 1;
  min-width: 0;
  font-size: var(--font-size-11);
  overflow-wrap: anywhere;
  user-select: text;
  -webkit-user-select: text;
}

.actions {
  gap: 8px;
}

.certificates {
  border-top: 1px solid var(--color-border);
  padding-top: 10px;
}

.certificate-list {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.certificate-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 6px 8px 12px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
}

.certificate-text {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: var(--font-size-12);
}
</style>
