<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import type { IssuedSSHCertificate, SSHCertificateAuthoritySummary } from "../api";
import { copyText, issueSSHCertificate, loadSSHCertificateAuthorities, store } from "../store";
import { allSSHExtension, allValidityChoice, describeExtensions, formatCertificateExpiry, formatValidity, splitList } from "../sshCertificates";
import AccountDialog from "./AccountDialog.vue";
import AppIcon from "./AppIcon.vue";

const props = defineProps<{ keyTitle: string }>();
const emit = defineEmits<{ close: [] }>();

const allAuthority = ref<SSHCertificateAuthoritySummary[]>([]);
const isLoading = ref(true);
const authorityKey = ref("");
const allPrincipal = ref<string[]>([]);
const validitySeconds = ref(0);
const allExtensionID = ref<string[]>([]);
const forceCommand = ref("");
const sourceAddresses = ref("");
const issued = ref<IssuedSSHCertificate | null>(null);

const buildAuthorityKey = (authority: SSHCertificateAuthoritySummary) => `${authority.vaultId}/${authority.itemId}`;
const authority = computed(() => allAuthority.value.find((candidate) => buildAuthorityKey(candidate) === authorityKey.value));
const policy = computed(() => authority.value?.policy);
const allAllowedPrincipal = computed(() => [...new Set([...(policy.value?.defaultPrincipals ?? []), ...(policy.value?.allowedPrincipals ?? [])])]);
const allValidity = computed(() => {
  const maximum = policy.value?.maximumValiditySeconds ?? 0;
  return [...new Set([...allValidityChoice, policy.value?.defaultValiditySeconds ?? 0, maximum])].filter((seconds) => seconds > 0 && seconds <= maximum).sort((first, second) => first - second);
});
const allPolicyExtension = computed(() => allSSHExtension.filter((extension) => (policy.value?.extensions ?? []).includes(extension.id)));
// summary is the sentence the certificate will be issued as, the one the command line's approval shows.
const summary = computed(() => {
  if (!authority.value || allPrincipal.value.length === 0) return "";
  return `A certificate for “${props.keyTitle}” as ${allPrincipal.value.join(", ")}, valid for ${formatValidity(validitySeconds.value)}, signed by “${authority.value.title}”.`;
});

// Choosing an authority starts from its policy: its default principals, validity and extensions.
watch(authority, (chosen) => {
  allPrincipal.value = [...(chosen?.policy.defaultPrincipals ?? [])];
  if (allPrincipal.value.length === 0 && chosen?.policy.allowedPrincipals?.length) allPrincipal.value = [chosen.policy.allowedPrincipals[0]];
  validitySeconds.value = chosen?.policy.defaultValiditySeconds ?? 0;
  allExtensionID.value = [...(chosen?.policy.extensions ?? [])];
  forceCommand.value = chosen?.policy.forceCommand ?? "";
  sourceAddresses.value = (chosen?.policy.sourceAddresses ?? []).join(", ");
});

onMounted(async () => {
  allAuthority.value = await loadSSHCertificateAuthorities();
  isLoading.value = false;
  const first = allAuthority.value.find((candidate) => candidate.canIssue);
  if (first) authorityKey.value = buildAuthorityKey(first);
});

async function submitIssue(): Promise<void> {
  if (!authority.value) return;
  const result = await issueSSHCertificate({
    authorityVaultId: authority.value.vaultId,
    authorityItemId: authority.value.itemId,
    principals: allPrincipal.value,
    validitySeconds: validitySeconds.value,
    extensions: allExtensionID.value,
    forceCommand: forceCommand.value.trim(),
    sourceAddresses: splitList(sourceAddresses.value),
  });
  if (result) issued.value = result;
}
</script>

<template>
  <AccountDialog
    :title="issued ? 'Certificate issued' : `Issue a certificate for “${keyTitle}”`"
    subtitle="Servers that trust the certificate authority let this key in as the principals you choose, until the certificate expires. It can't be taken back sooner."
    icon="shield"
    :is-closable="!store.isBusy"
    data-testid="ssh-issue-dialog"
    @close="emit('close')"
  >
    <div v-if="issued" class="issued" data-testid="ssh-issued-certificate">
      <p>
        {{ formatCertificateExpiry(issued.certificate.validBefore) }} · as {{ (issued.certificate.principals ?? []).join(", ") }} ·
        {{ describeExtensions(issued.certificate.extensions) }}
      </p>
      <p class="muted">
        {{ issued.isSaved ? "Hisar's SSH agent now offers it with this key; ssh uses it on its own." : "It is not saved, since you may not edit this key's vault. Copy it beside the public key." }}
      </p>
      <code class="monospace certificate-text">{{ issued.certificate.text }}</code>
      <div class="row actions">
        <button type="button" data-testid="ssh-copy-issued" @click="copyText(issued.certificate.text, 'Certificate')"><AppIcon name="copy" /> Copy certificate</button>
        <div class="spacer"></div>
        <button class="primary" type="button" data-testid="ssh-issue-done" @click="emit('close')">Done</button>
      </div>
    </div>
    <p v-else-if="isLoading" class="muted">Looking for certificate authorities…</p>
    <div v-else-if="allAuthority.length === 0" data-testid="ssh-no-authority">
      <p class="muted">No certificate authority yet. Open the SSH key servers should trust and choose Use as certificate authority.</p>
      <div class="row actions">
        <button class="primary" type="button" @click="emit('close')">Close</button>
      </div>
    </div>
    <form v-else class="issue-form" @submit.prevent="submitIssue">
      <label>
        <span>Certificate authority</span>
        <select v-model="authorityKey" name="authority" data-testid="ssh-issue-authority">
          <option v-for="candidate in allAuthority" :key="buildAuthorityKey(candidate)" :value="buildAuthorityKey(candidate)" :disabled="!candidate.canIssue">
            {{ candidate.title }} · {{ candidate.vaultName }}{{ candidate.canIssue ? "" : " (only its vault's editors can issue)" }}
          </option>
        </select>
      </label>
      <template v-if="policy">
        <fieldset class="choices">
          <legend>Sign in as</legend>
          <label v-for="principal in allAllowedPrincipal" :key="principal" class="checkbox">
            <input v-model="allPrincipal" type="checkbox" :value="principal" :data-testid="`ssh-issue-principal-${principal}`" />
            <span class="monospace">{{ principal }}</span>
          </label>
        </fieldset>
        <label>
          <span>Valid for</span>
          <select v-model.number="validitySeconds" name="validity" data-testid="ssh-issue-validity">
            <option v-for="seconds in allValidity" :key="seconds" :value="seconds">{{ formatValidity(seconds) }}</option>
          </select>
        </label>
        <fieldset v-if="allPolicyExtension.length > 0" class="choices">
          <legend>Allow</legend>
          <label v-for="extension in allPolicyExtension" :key="extension.id" class="checkbox">
            <input v-model="allExtensionID" type="checkbox" :value="extension.id" :data-testid="`ssh-issue-extension-${extension.id}`" />
            <span>{{ extension.label }}</span>
          </label>
        </fieldset>
        <label>
          <span>Only this command</span>
          <input v-model="forceCommand" name="forceCommand" :disabled="!!policy.forceCommand" placeholder="Any command" autocomplete="off" spellcheck="false" class="monospace" />
        </label>
        <label>
          <span>Only from</span>
          <input
            v-model="sourceAddresses"
            name="sourceAddresses"
            :disabled="(policy.sourceAddresses ?? []).length > 0"
            placeholder="Any address, or 10.0.0.0/8"
            autocomplete="off"
            spellcheck="false"
          />
        </label>
        <p v-if="summary" class="summary" data-testid="ssh-issue-summary">{{ summary }}</p>
      </template>
      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <div class="row actions">
        <button type="button" class="ghost" :disabled="store.isBusy" @click="emit('close')">Cancel</button>
        <button class="primary" type="submit" :disabled="store.isBusy || !authority?.canIssue || allPrincipal.length === 0" data-testid="ssh-issue-confirm">Issue certificate</button>
      </div>
    </form>
  </AccountDialog>
</template>

<style scoped>
.choices {
  border: 0;
  margin: 0;
  padding: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
}

.choices legend {
  margin-bottom: 6px;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.checkbox {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.summary {
  margin: 4px 0 0;
  padding: 8px 10px;
  border-radius: var(--radius);
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  font-size: var(--font-size-12);
}

.certificate-text {
  display: block;
  max-height: 96px;
  overflow: auto;
  padding: 8px 10px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  font-size: var(--font-size-11);
  overflow-wrap: anywhere;
  user-select: text;
  -webkit-user-select: text;
}

.issued p {
  margin: 0 0 8px;
}
</style>
