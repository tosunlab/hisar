<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from "vue";
import { closeRecentlyDeleted, restoreItem, store } from "../store";
import { formatDateTime, formatRestorableFor } from "../util";
import AppIcon from "./AppIcon.vue";

const vault = computed(() => store.allVault.find((candidate) => candidate.id === store.recentlyDeletedVaultID));
const canRestore = computed(() => vault.value?.role === "owner" || vault.value?.role === "editor");

function closeOnEscape(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    closeRecentlyDeleted();
  }
}

onMounted(() => window.addEventListener("keydown", closeOnEscape));
onBeforeUnmount(() => window.removeEventListener("keydown", closeOnEscape));
</script>

<template>
  <div class="overlay" @click.self="closeRecentlyDeleted">
    <div class="card panel" role="dialog" aria-modal="true" aria-labelledby="recently-deleted-title" data-testid="recently-deleted-panel">
      <header class="panel-header">
        <span class="panel-icon"><AppIcon name="trash" :size="18" /></span>
        <div class="panel-heading">
          <h2 id="recently-deleted-title">Recently deleted<template v-if="vault"> in {{ vault.name }}</template></h2>
          <p class="muted">Items deleted in the last 30 days. Restore one to bring it back for everyone with access to the vault.</p>
        </div>
        <button class="ghost icon-button" aria-label="Close" @click="closeRecentlyDeleted"><AppIcon name="close" /></button>
      </header>

      <p v-if="store.errorMessage" class="error" role="alert">{{ store.errorMessage }}</p>
      <p v-if="vault && !canRestore" class="muted reader-note">Readers can't restore items. Ask an owner or editor of the vault.</p>

      <div class="card list-card">
        <p v-if="store.allTrashedItem.length === 0" class="muted empty" data-testid="recently-deleted-empty">{{ store.isBusy ? "Loading…" : "No recently deleted items." }}</p>
        <ul v-else class="trash-list">
          <li v-for="trashedItem in store.allTrashedItem" :key="trashedItem.item.id" class="trash-row" data-testid="recently-deleted-row">
            <div class="trash-text">
              <strong class="trash-title">{{ trashedItem.item.title }}</strong>
              <span class="trash-meta muted">
                <span>Deleted {{ formatDateTime(trashedItem.deletedAt) }}</span>
                <span aria-hidden="true">·</span>
                <span :title="formatDateTime(trashedItem.expiresAt)">{{ formatRestorableFor(trashedItem.expiresAt) }}</span>
              </span>
            </div>
            <button
              v-if="canRestore"
              class="ghost"
              :disabled="store.isBusy"
              :aria-label="`Restore ${trashedItem.item.title}`"
              :data-testid="`restore-item-${trashedItem.item.id}`"
              @click="restoreItem(store.recentlyDeletedVaultID, trashedItem.item.id)"
            >
              Restore
            </button>
          </li>
        </ul>
      </div>

      <div class="row actions">
        <div class="spacer"></div>
        <button class="primary" @click="closeRecentlyDeleted">Done</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: var(--color-backdrop);
}

.panel {
  width: min(580px, 100%);
  max-height: 100%;
  padding: 20px 22px;
  overflow-y: auto;
  background: var(--color-panel);
  box-shadow: 0 24px 64px var(--color-shadow);
}

.panel-header {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 18px;
}

.panel-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  flex: none;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-large);
  background: var(--color-surface-raised);
  color: var(--color-text-secondary);
}

.panel-heading {
  flex: 1;
  min-width: 0;
}

h2 {
  margin: 0;
  font-size: var(--font-size-15);
  font-weight: 600;
}

.panel-heading p,
.reader-note {
  margin: 3px 0 0;
  font-size: var(--font-size-12);
}

.reader-note {
  margin: 0 0 10px;
}

.list-card {
  background: var(--color-surface);
}

.empty {
  margin: 0;
  padding: 12px 14px;
  font-size: var(--font-size-12);
}

.trash-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.trash-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 10px 10px 14px;
  border-bottom: 1px solid var(--color-border);
}

.trash-row:last-child {
  border-bottom: none;
}

.trash-text {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.trash-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.trash-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  font-size: var(--font-size-11);
}

.actions {
  margin-top: 16px;
}
</style>
