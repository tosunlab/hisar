<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import type { ItemAttachment } from "../api";
import { addAttachment, removeAttachment, revealSavedAttachment, saveAttachment, store } from "../store";
import { isMacPlatform } from "../util";
import AppIcon from "./AppIcon.vue";
import AccountDialog from "./AccountDialog.vue";

const props = defineProps<{ attachments: ItemAttachment[]; canEdit: boolean; vaultName: string; vaultType: string; vaultId: string; itemId: string }>();
const maximumCount = 64;
const isFull = computed(() => props.attachments.length >= maximumCount);
const revealLabel = isMacPlatform() ? "Show in Finder" : "Show in folder";
// progress is this item's upload or download in progress, if any.
const progress = computed(() => (store.attachmentProgress?.itemID === props.itemId ? store.attachmentProgress : null));
const progressPercent = computed(() => (progress.value && progress.value.total > 0 ? Math.round((progress.value.done / progress.value.total) * 100) : 0));
const selectedAttachment = ref<ItemAttachment | null>(null);
const errorMessage = ref("");
const cancelButton = ref<HTMLButtonElement | null>(null);
let removeTrigger: HTMLElement | null = null;

function formatSize(size: number): string {
  if (size >= 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${size} bytes`;
}

function formatCreatedAt(timestamp: string): string {
  const date = new Date(timestamp);
  return Number.isNaN(date.getTime()) ? "" : date.toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

function description(): string {
  return props.vaultType === "personal"
    ? "It is removed from all your devices. It can't be undone."
    : `It is removed from ${props.vaultName || "this vault"} for everyone with access to the vault. It can't be undone.`;
}

async function requestRemove(attachment: ItemAttachment, event: Event): Promise<void> {
  removeTrigger = event.currentTarget as HTMLElement;
  errorMessage.value = "";
  selectedAttachment.value = attachment;
  await nextTick();
  cancelButton.value?.focus();
}

async function cancelRemove(): Promise<void> {
  selectedAttachment.value = null;
  await nextTick();
  removeTrigger?.focus();
}

async function confirmRemove(): Promise<void> {
  if (!selectedAttachment.value) return;
  if (!(await removeAttachment(selectedAttachment.value.id))) {
    errorMessage.value = store.errorMessage || "The attachment could not be removed.";
    return;
  }
  selectedAttachment.value = null;
  await nextTick();
  (document.querySelector<HTMLElement>('[data-testid="attachment-section"]') ?? document.querySelector<HTMLElement>('[data-testid="item-heading"]'))?.focus();
}
</script>

<template>
  <section
    class="card attachment-card"
    tabindex="-1"
    aria-label="Attachments"
    data-testid="attachment-section"
    v-bind="canEdit && !isFull ? { 'data-file-drop-target': '', 'data-vault-id': vaultId, 'data-item-id': itemId } : {}"
  >
    <p class="section-label">Attachments</p>
    <div v-for="attachment in attachments" :key="attachment.id" class="attachment" data-testid="attachment-row">
      <span class="attachment-icon" aria-hidden="true"><AppIcon name="file" :size="16" /></span>
      <span class="attachment-text">
        <span class="attachment-name" data-testid="attachment-name">{{ attachment.name }}</span>
        <span class="muted attachment-meta">
          <span data-testid="attachment-size">{{ formatSize(attachment.size) }}</span>
          <span v-if="formatCreatedAt(attachment.createdAt)"> · Added {{ formatCreatedAt(attachment.createdAt) }}</span>
        </span>
      </span>
      <button
        type="button"
        class="ghost icon-button"
        :aria-label="`Save ${attachment.name}`"
        title="Save to a file"
        data-testid="save-attachment"
        :disabled="store.isBusy"
        @click="saveAttachment(attachment.id)"
      >
        <AppIcon name="import" />
      </button>
      <button
        v-if="store.savedAttachment?.attachmentID === attachment.id"
        type="button"
        class="ghost icon-button"
        :aria-label="`${revealLabel}: ${attachment.name}`"
        :title="revealLabel"
        data-testid="reveal-attachment"
        @click="revealSavedAttachment"
      >
        <AppIcon name="folder" />
      </button>
      <button
        v-if="canEdit"
        type="button"
        class="ghost icon-button"
        :aria-label="`Remove ${attachment.name}`"
        title="Remove attachment"
        data-testid="remove-attachment"
        :disabled="store.isBusy"
        @click="requestRemove(attachment, $event)"
      >
        <AppIcon name="trash" />
      </button>
    </div>
    <div v-if="progress" class="attachment-progress" data-testid="attachment-progress">
      <span class="muted">{{ progress.direction === "upload" ? "Encrypting and uploading" : "Downloading" }} {{ progress.name }}…</span>
      <progress :value="progressPercent" max="100" :aria-label="`${progress.name}: ${progressPercent}%`" />
    </div>
    <template v-if="canEdit">
      <p v-if="isFull" class="muted attachment-hint" data-testid="attachment-hint">This item has as many attachments as it can have. Remove one to attach another.</p>
      <p v-else class="muted attachment-hint" data-testid="attachment-hint">Files of up to 100 MB, encrypted like the rest of the item. You can also drop files here.</p>
      <button type="button" class="ghost add-attachment" data-testid="add-attachment" :disabled="store.isBusy || isFull" @click="addAttachment">
        <AppIcon name="plus" /> Attach a file…
      </button>
    </template>
  </section>
  <AccountDialog v-if="selectedAttachment" :title="`Remove ${selectedAttachment.name}?`"
    :subtitle="description()" icon="file" is-danger :is-closable="!store.isBusy" @close="cancelRemove">
    <p v-if="errorMessage" class="error" role="alert">{{ errorMessage }}</p>
    <div class="row actions">
      <button ref="cancelButton" type="button" class="ghost" :disabled="store.isBusy" @click="cancelRemove">Cancel</button>
      <button type="button" class="danger-solid" data-testid="confirm-remove-attachment" :disabled="store.isBusy" @click="confirmRemove">Remove attachment</button>
    </div>
  </AccountDialog>
</template>

<style scoped>
.attachment-card {
  margin-top: 14px;
  padding: 14px 10px 10px 16px;
}

.section-label {
  margin: 0 0 6px;
}

.attachment {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 48px;
  border-bottom: 1px solid var(--color-border);
}

.attachment-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--color-border-strong);
  border-radius: 8px;
  color: var(--color-text-secondary);
}

.attachment-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}

.attachment-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attachment-meta,
.attachment-hint {
  font-size: var(--font-size-12);
}

.attachment-hint {
  margin: 4px 0 0;
}

.add-attachment {
  margin-top: 8px;
}

.attachment-progress {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 8px;
  font-size: var(--font-size-12);
}

.attachment-progress progress {
  width: 100%;
}

/* The Wails runtime marks the drop target while files are dragged over it. */
.attachment-card.file-drop-target-active {
  outline: 2px dashed var(--color-focus);
  outline-offset: -4px;
}
</style>
