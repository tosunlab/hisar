<script setup lang="ts">
import { computed, ref } from "vue";
import type { SSHCertificatePolicy } from "../api";
import { setSSHCertificateAuthority, store } from "../store";
import { allSSHExtension, allValidityChoice, defaultSSHExtensionIDs, formatValidity, splitList } from "../sshCertificates";
import AccountDialog from "./AccountDialog.vue";

// policy is the authority's current policy, or null to make the key an authority.
const props = defineProps<{ keyTitle: string; vaultName: string; policy: SSHCertificatePolicy | null }>();
const emit = defineEmits<{ close: [] }>();

const defaultPrincipals = ref((props.policy?.defaultPrincipals ?? []).join(", "));
const allowedPrincipals = ref((props.policy?.allowedPrincipals ?? []).join(", "));
const defaultValiditySeconds = ref(props.policy?.defaultValiditySeconds || 8 * 3600);
const maximumValiditySeconds = ref(props.policy?.maximumValiditySeconds || 24 * 3600);
const allExtensionID = ref<string[]>([...(props.policy?.extensions ?? defaultSSHExtensionIDs)]);
const forceCommand = ref(props.policy?.forceCommand ?? "");
const sourceAddresses = ref((props.policy?.sourceAddresses ?? []).join(", "));

// The choices include the stored values, which a policy set from the command line may have.
const allMaximumChoice = computed(() => [...new Set([...allValidityChoice, maximumValiditySeconds.value])].sort((first, second) => first - second));
const allDefaultChoice = computed(() =>
  [...new Set([...allValidityChoice, defaultValiditySeconds.value])].filter((seconds) => seconds <= maximumValiditySeconds.value).sort((first, second) => first - second),
);
const hasPrincipal = computed(() => splitList(defaultPrincipals.value).length + splitList(allowedPrincipals.value).length > 0);

async function submitPolicy(): Promise<void> {
  if (defaultValiditySeconds.value > maximumValiditySeconds.value) {
    defaultValiditySeconds.value = maximumValiditySeconds.value;
  }
  const policy: SSHCertificatePolicy = {
    defaultPrincipals: splitList(defaultPrincipals.value),
    allowedPrincipals: splitList(allowedPrincipals.value),
    defaultValiditySeconds: defaultValiditySeconds.value,
    maximumValiditySeconds: maximumValiditySeconds.value,
    extensions: allSSHExtension.map((extension) => extension.id).filter((id) => allExtensionID.value.includes(id)),
    forceCommand: forceCommand.value.trim(),
    sourceAddresses: splitList(sourceAddresses.value),
  };
  if (await setSSHCertificateAuthority(policy)) {
    emit("close");
  }
}
</script>

<template>
  <AccountDialog
    :title="policy ? `Certificate policy of “${keyTitle}”` : `Use “${keyTitle}” as a certificate authority`"
    :subtitle="`Servers that trust this key let in the SSH keys it certifies. Everyone who may edit “${vaultName}” can issue certificates with it, and anyone who can read the vault could.`"
    icon="shield"
    :is-closable="!store.isBusy"
    data-testid="ssh-authority-dialog"
    @close="emit('close')"
  >
    <form class="policy-form" @submit.prevent="submitPolicy">
      <label>
        <span>Principals</span>
        <input v-model="defaultPrincipals" name="defaultPrincipals" placeholder="alper, deploy" autocomplete="off" spellcheck="false" data-testid="ssh-authority-principals" />
        <small class="muted">User names on your servers that certificates name unless the request picks others.</small>
      </label>
      <label>
        <span>Also allowed</span>
        <input v-model="allowedPrincipals" name="allowedPrincipals" placeholder="root" autocomplete="off" spellcheck="false" data-testid="ssh-authority-allowed" />
        <small class="muted">Principals a certificate may ask for besides those.</small>
      </label>
      <div class="row validity-row">
        <label>
          <span>Valid for</span>
          <select v-model.number="defaultValiditySeconds" name="defaultValidity" data-testid="ssh-authority-validity">
            <option v-for="seconds in allDefaultChoice" :key="seconds" :value="seconds">{{ formatValidity(seconds) }}</option>
          </select>
        </label>
        <label>
          <span>At most</span>
          <select v-model.number="maximumValiditySeconds" name="maximumValidity" data-testid="ssh-authority-maximum">
            <option v-for="seconds in allMaximumChoice" :key="seconds" :value="seconds">{{ formatValidity(seconds) }}</option>
          </select>
        </label>
      </div>
      <fieldset class="extensions">
        <legend>Certificates allow</legend>
        <label v-for="extension in allSSHExtension" :key="extension.id" class="checkbox">
          <input v-model="allExtensionID" type="checkbox" :value="extension.id" :data-testid="`ssh-authority-extension-${extension.id}`" />
          <span>{{ extension.label }}</span>
        </label>
      </fieldset>
      <label>
        <span>Only this command</span>
        <input v-model="forceCommand" name="forceCommand" placeholder="Any command" autocomplete="off" spellcheck="false" class="monospace" data-testid="ssh-authority-force-command" />
      </label>
      <label>
        <span>Only from</span>
        <input v-model="sourceAddresses" name="sourceAddresses" placeholder="Any address, or 10.0.0.0/8" autocomplete="off" spellcheck="false" data-testid="ssh-authority-source-addresses" />
      </label>
      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <div class="row actions">
        <button type="button" class="ghost" :disabled="store.isBusy" @click="emit('close')">Cancel</button>
        <button class="primary" type="submit" :disabled="store.isBusy || !hasPrincipal" data-testid="ssh-authority-save">{{ policy ? "Save policy" : "Use as certificate authority" }}</button>
      </div>
    </form>
  </AccountDialog>
</template>

<style scoped>
.policy-form small {
  display: block;
  margin-top: 4px;
  font-size: var(--font-size-11);
}

.validity-row {
  gap: 12px;
}

.validity-row label {
  flex: 1;
}

.extensions {
  border: 0;
  margin: 0;
  padding: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 6px 16px;
}

.extensions legend {
  margin-bottom: 6px;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.checkbox {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
