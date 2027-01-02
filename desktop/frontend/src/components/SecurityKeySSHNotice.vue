<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { api, type ApprovalEvent } from "../api";
import { approvalStore } from "../approval";
import AppIcon from "./AppIcon.vue";

// The approval window's notice while a security key SSH key signs (docs/docs/security/ssh-agent.md#security-key-ssh-keys): after the approval, or when a remembered
// approval covered the request, the security key needs its PIN, a touch, or to be plugged in. Cancel ends the signature.
const props = defineProps<{ approval: ApprovalEvent }>();
const emit = defineEmits<{ deny: [] }>();

const pin = ref("");
const pinInput = ref<HTMLInputElement | null>(null);
const keyName = computed(() => props.approval.keyTitle || "your SSH key");
const heading = computed(() => {
  switch (props.approval.securityKeyStep) {
    case "pin":
      return "Enter your security key’s PIN";
    case "connect":
      return "Connect your security key";
    default:
      return "Touch your security key";
  }
});
const requester = computed(() => props.approval.agentName || props.approval.appName || props.approval.clientName || "An app");
const purpose = computed(() => [props.approval.action || "use your SSH key", props.approval.target].filter(Boolean).join(" "));
const stepNote = computed(() => {
  switch (props.approval.securityKeyStep) {
    case "pin":
      return `“${keyName.value}” asks for its PIN to sign. Then touch the key.`;
    case "connect":
      return `Plug in the security key that holds “${keyName.value}”. Hisar signs as soon as it finds it.`;
    default:
      return `“${keyName.value}” signs when you touch the key. It blinks while it waits.`;
  }
});

async function submitPIN(): Promise<void> {
  if (!pin.value) {
    pinInput.value?.focus();
    return;
  }
  const typed = pin.value;
  pin.value = "";
  approvalStore.failureMessage = "";
  await api.respondApprovalWithSecurityKey(props.approval.requestID, typed, false).catch(() => undefined);
}

watch(
  () => props.approval.securityKeyStep,
  async (step) => {
    if (step === "pin") {
      await nextTick();
      pinInput.value?.focus();
    }
  },
  { immediate: true },
);
</script>

<template>
  <section class="notice" role="alertdialog" aria-labelledby="security-key-ssh-title" aria-describedby="security-key-ssh-note" data-testid="security-key-ssh-notice">
    <div class="drag-area"></div>
    <div class="icon" :class="{ 'is-waiting': approval.securityKeyStep !== 'pin' }"><AppIcon name="securityKey" :size="30" /></div>
    <h1 id="security-key-ssh-title">{{ heading }}</h1>
    <p class="subtitle" data-testid="security-key-ssh-purpose">{{ requester }} wants to {{ purpose }}</p>
    <p id="security-key-ssh-note" class="muted note" data-testid="security-key-ssh-step">{{ stepNote }}</p>
    <form v-if="approval.securityKeyStep === 'pin'" class="pin-row" data-testid="security-key-ssh-pin-form" @submit.prevent="submitPIN">
      <input ref="pinInput" v-model="pin" type="password" autocomplete="off" aria-label="Security key PIN" placeholder="Security key PIN" data-testid="security-key-ssh-pin" />
      <button class="primary" type="submit" :disabled="!pin">Continue</button>
    </form>
    <p v-if="approvalStore.failureMessage" class="failure" role="alert">{{ approvalStore.failureMessage }}</p>
    <div class="footer">
      <button class="ghost" data-testid="security-key-ssh-cancel" @click="emit('deny')">Cancel <kbd>Esc</kbd></button>
    </div>
  </section>
</template>

<style scoped>
.notice {
  box-sizing: border-box;
  width: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 0 28px 18px;
  text-align: center;
}

.drag-area {
  align-self: stretch;
  height: 24px;
  flex-shrink: 0;
  --wails-draggable: drag;
}

.icon {
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  margin-bottom: 12px;
  border-radius: 50%;
  background: var(--color-surface-raised);
  color: var(--color-primary);
}

.icon.is-waiting {
  animation: pulse 1.6s ease-in-out infinite;
}

@keyframes pulse {
  50% {
    box-shadow: 0 0 0 8px color-mix(in srgb, var(--color-primary) 18%, transparent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .icon.is-waiting {
    animation: none;
  }
}

h1 {
  margin: 0 0 6px;
  font-size: var(--font-size-17);
}

.subtitle {
  margin: 0 0 8px;
}

.note {
  margin: 0 0 14px;
  font-size: var(--font-size-12);
}

.pin-row {
  display: flex;
  gap: 8px;
  width: 100%;
  margin-bottom: 10px;
}

.pin-row input {
  flex: 1;
}

.failure {
  margin: 0 0 10px;
  color: var(--color-danger);
  font-size: var(--font-size-12);
}

.footer {
  display: flex;
  justify-content: flex-end;
  width: 100%;
}
</style>
