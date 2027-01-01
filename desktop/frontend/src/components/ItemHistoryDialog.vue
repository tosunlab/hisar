<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import type { ItemDetail, ItemVersion, ItemVersionList } from "../api";
import { buildVersionRows, describeVersionChanges, formatVersionTime } from "../itemVersion";
import { copyText, loadItemVersion, loadItemVersions, restoreItemVersion, store } from "../store";
import AccountDialog from "./AccountDialog.vue";
import AppIcon from "./AppIcon.vue";

const props = defineProps<{ vaultID: string; itemID: string; title: string }>();
const emit = defineEmits<{ close: [] }>();

// history is null while the versions load. shownVersion is the version whose values are on screen, with its number in
// the list; isConfirmingRestore asks before Restore this version saves it.
const history = ref<ItemVersionList | null>(null);
const shownVersion = ref<{ version: ItemVersion; number: number; detail: ItemDetail } | null>(null);
const allRevealedRow = ref<number[]>([]);
const isConfirmingRestore = ref(false);
const allRow = computed(() => (shownVersion.value ? buildVersionRows(shownVersion.value.detail) : []));

onMounted(async () => {
  store.errorMessage = "";
  history.value = (await loadItemVersions(props.vaultID, props.itemID)) ?? { versions: [], canRestore: false };
});

function canOpen(version: ItemVersion): boolean {
  return !version.isDeleted && !version.isUnavailable;
}

async function showVersion(version: ItemVersion, index: number): Promise<void> {
  const detail = await loadItemVersion(props.vaultID, props.itemID, version.revision);
  if (detail) {
    allRevealedRow.value = [];
    isConfirmingRestore.value = false;
    shownVersion.value = { version, number: index + 1, detail };
  }
}

function showList(): void {
  shownVersion.value = null;
  allRevealedRow.value = [];
  isConfirmingRestore.value = false;
  store.errorMessage = "";
}

function toggleReveal(index: number): void {
  allRevealedRow.value = allRevealedRow.value.includes(index) ? allRevealedRow.value.filter((other) => other !== index) : [...allRevealedRow.value, index];
}

async function confirmRestore(): Promise<void> {
  if (shownVersion.value && (await restoreItemVersion(props.vaultID, props.itemID, shownVersion.value.version.revision))) {
    emit("close");
  }
}

function maskSecret(secret: string): string {
  return "•".repeat(Math.min(Math.max(secret.length, 10), 20));
}

function describeAuthor(version: ItemVersion): string {
  return version.updatedBy ? ` by ${version.updatedBy}` : "";
}
</script>

<template>
  <AccountDialog
    :title="`History of “${title}”`"
    subtitle="Earlier versions of this item, newest first, for as long as the Hisar server keeps item history."
    icon="clock"
    :is-closable="!store.isBusy"
    data-testid="item-history-dialog"
    @close="emit('close')"
  >
    <p v-if="history === null" class="muted" data-testid="item-history-loading">Loading…</p>
    <template v-else-if="shownVersion === null">
      <p v-if="history.versions.length === 0 && !store.errorMessage" class="muted" data-testid="item-history-empty">The server keeps no versions of this item.</p>
      <ol class="versions" data-testid="item-history-versions">
        <li v-for="(version, index) in history.versions" :key="version.revision">
          <button
            type="button"
            class="version"
            :disabled="!canOpen(version) || store.isBusy"
            :data-testid="`item-version-${index + 1}`"
            @click="showVersion(version, index)"
          >
            <span class="version-heading">
              <span>{{ formatVersionTime(version.updatedAt) }}{{ describeAuthor(version) }}</span>
              <span v-if="version.isCurrent" class="badge" data-testid="item-version-current">Current</span>
            </span>
            <span class="muted version-changes">{{ describeVersionChanges(version, index === history.versions.length - 1) }}</span>
          </button>
        </li>
      </ol>
      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <div class="row actions">
        <button type="button" class="ghost" :disabled="store.isBusy" data-dialog-initial-focus @click="emit('close')">Done</button>
      </div>
    </template>
    <template v-else>
      <p class="version-title" data-testid="item-version-heading">
        Version {{ shownVersion.number }}, saved {{ formatVersionTime(shownVersion.version.updatedAt) }}{{ describeAuthor(shownVersion.version) }}
      </p>
      <div class="card field-card" data-testid="item-version-fields">
        <div v-for="(row, index) in allRow" :key="index" class="field">
          <span class="field-label">{{ row.name }}</span>
          <span class="field-value" :class="{ monospace: row.concealed, notes: row.name === 'Notes' }" :data-testid="`item-version-value-${row.name}`">
            {{ row.concealed && !allRevealedRow.includes(index) ? maskSecret(row.value) : row.value }}
          </span>
          <span class="field-actions">
            <button
              v-if="row.concealed"
              type="button"
              class="ghost icon-button"
              :aria-label="`${allRevealedRow.includes(index) ? 'Hide' : 'Reveal'} ${row.name}`"
              :title="allRevealedRow.includes(index) ? 'Hide' : 'Reveal'"
              @click="toggleReveal(index)"
            >
              <AppIcon :name="allRevealedRow.includes(index) ? 'eyeOff' : 'eye'" />
            </button>
            <button type="button" class="ghost icon-button" :aria-label="`Copy ${row.name}`" title="Copy" @click="copyText(row.value, row.name)">
              <AppIcon name="copy" />
            </button>
          </span>
        </div>
      </div>
      <p v-if="(shownVersion.detail.passkeys ?? []).length > 0 || (shownVersion.detail.attachments ?? []).length > 0" class="muted">
        Restoring a version keeps the item's current passkeys and attachments.
      </p>
      <div v-if="isConfirmingRestore" class="confirm-restore" data-testid="item-version-confirm">
        <p>Restore this version? It becomes the current version of “{{ title }}” on all devices with access. The current version stays in the history.</p>
      </div>
      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <div class="row actions">
        <button type="button" class="ghost" :disabled="store.isBusy" data-testid="item-version-back" @click="isConfirmingRestore ? (isConfirmingRestore = false) : showList()">
          {{ isConfirmingRestore ? "Cancel" : "Back" }}
        </button>
        <template v-if="history.canRestore && !shownVersion.version.isCurrent">
          <button v-if="!isConfirmingRestore" type="button" class="primary" :disabled="store.isBusy" data-testid="item-version-restore" @click="isConfirmingRestore = true">
            Restore this version…
          </button>
          <button v-else type="button" class="primary" :disabled="store.isBusy" data-testid="item-version-restore-confirm" @click="confirmRestore">Restore</button>
        </template>
      </div>
      <p v-if="!history.canRestore" class="muted" data-testid="item-version-reader">Only owners and editors of this vault can restore a version.</p>
    </template>
  </AccountDialog>
</template>

<style scoped>
.versions {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 0 0 12px;
  padding: 0;
  list-style: none;
}

.version {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  width: 100%;
  padding: 8px 10px;
  text-align: left;
}

.version-heading {
  display: flex;
  align-items: center;
  gap: 8px;
}

.version-changes {
  font-size: 0.9em;
}

.version-title {
  margin: 0 0 10px;
  font-weight: 600;
}

.field {
  display: grid;
  grid-template-columns: minmax(96px, 30%) 1fr auto;
  align-items: center;
  gap: 8px;
  padding: 6px 0;
}

.field-label {
  color: var(--color-text-secondary);
}

.field-value {
  overflow-wrap: anywhere;
}

.field-value.notes {
  white-space: pre-wrap;
}

.field-actions {
  display: flex;
  gap: 2px;
}

.confirm-restore {
  margin-top: 12px;
}
</style>
