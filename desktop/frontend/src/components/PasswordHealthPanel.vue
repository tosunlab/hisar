<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from "vue";
import type { PasswordHealthFinding } from "../api";
import { closePasswordHealth, loadPasswordHealth, openPasswordHealthItem, passwordHealth } from "../passwordHealth";
import { openSettings } from "../store";
import AppIcon from "./AppIcon.vue";

const kindLabels: Record<string, string> = {
  breached: "Breached",
  expired: "Expired",
  reused: "Reused",
  weak: "Weak",
  expiring: "Expires soon",
};

const report = computed(() => passwordHealth.report);

const allSummaryEntry = computed(() => {
  const summary = report.value?.summary;
  if (!summary) return [];
  return [
    { kind: "breached", label: "Breached", count: summary.breached },
    { kind: "reused", label: "Reused", count: summary.reused },
    { kind: "weak", label: "Weak", count: summary.weak },
    { kind: "expired", label: "Expired", count: summary.expired },
    { kind: "expiring", label: "Expires soon", count: summary.expiring },
  ];
});

function describeItemCount(count: number): string {
  return `${count} ${count === 1 ? "item" : "items"}`;
}

function openBreachSetting(): void {
  closePasswordHealth();
  void openSettings("security");
}

function isUrgent(finding: PasswordHealthFinding): boolean {
  return finding.kind === "breached" || finding.kind === "expired";
}

function closeOnEscape(event: KeyboardEvent): void {
  if (event.key === "Escape") {
    closePasswordHealth();
  }
}

onMounted(() => window.addEventListener("keydown", closeOnEscape));
onBeforeUnmount(() => window.removeEventListener("keydown", closeOnEscape));
</script>

<template>
  <div class="overlay" @click.self="closePasswordHealth">
    <div class="card panel" role="dialog" aria-modal="true" aria-labelledby="password-health-title" data-testid="password-health-panel" :aria-busy="passwordHealth.isLoading">
      <header class="panel-header">
        <span class="panel-icon"><AppIcon name="shield" :size="18" /></span>
        <div class="panel-heading">
          <h2 id="password-health-title">Password health</h2>
          <p class="muted">Hisar checks your items on this device. Your passwords are never sent anywhere.</p>
        </div>
        <button class="ghost icon-button" aria-label="Close" @click="closePasswordHealth"><AppIcon name="close" /></button>
      </header>

      <p v-if="passwordHealth.errorMessage" class="error" role="alert" data-testid="password-health-error">{{ passwordHealth.errorMessage }}</p>
      <p v-else-if="passwordHealth.isLoading && !report" class="muted" role="status">Checking your items…</p>

      <template v-if="report">
        <ul class="summary" data-testid="password-health-summary">
          <li v-for="entry in allSummaryEntry" :key="entry.kind" :class="{ none: entry.count === 0 }">
            <strong>{{ entry.count }}</strong>
            <span class="muted">{{ entry.label }}</span>
          </li>
        </ul>

        <p v-if="report.breachCheck === 'off'" class="notice" data-testid="password-health-breach-off">
          Breached passwords aren't checked on this device.
          <button class="link-button" data-testid="password-health-open-setting" @click="openBreachSetting">Turn on in Settings…</button>
        </p>
        <p v-else-if="report.breachCheck === 'failed'" class="notice warning" role="status" data-testid="password-health-breach-failed">{{ report.breachCheckError }}</p>
        <p v-if="report.unreadableItemCount > 0" class="notice" data-testid="password-health-unreadable">
          {{ describeItemCount(report.unreadableItemCount) }} couldn't be opened, so {{ report.unreadableItemCount === 1 ? "it wasn't" : "they weren't" }} checked.
        </p>

        <div class="card list-card">
          <p v-if="report.items.length === 0" class="empty" data-testid="password-health-empty">
            <strong>No problems found</strong>
            <span class="muted">Hisar checked {{ describeItemCount(report.itemCount) }}.</span>
          </p>
          <ul v-else class="item-list" data-testid="password-health-list">
            <li v-for="healthItem in report.items" :key="`${healthItem.vaultId}/${healthItem.itemId}`" class="health-item" :data-testid="`password-health-item-${healthItem.itemId}`">
              <button class="item-button" @click="openPasswordHealthItem(healthItem)">
                <span class="item-title">{{ healthItem.title || "Untitled" }}</span>
                <span class="muted item-vault">{{ healthItem.vaultName }}</span>
              </button>
              <ul class="finding-list">
                <li v-for="finding in healthItem.findings" :key="finding.kind" class="finding">
                  <span class="badge" :class="{ urgent: isUrgent(finding) }" :data-kind="finding.kind">{{ kindLabels[finding.kind] ?? finding.kind }}</span>
                  <span class="finding-text">
                    {{ finding.message }}
                    <template v-if="finding.sharedWith.length > 0">
                      <span class="muted">Also in:</span>
                      <template v-for="(other, index) in finding.sharedWith" :key="`${other.vaultId}/${other.itemId}`">
                        <button class="link-button" @click="openPasswordHealthItem(other)">{{ other.title || "Untitled" }}</button><span v-if="index < finding.sharedWith.length - 1">, </span>
                      </template>
                    </template>
                  </span>
                </li>
              </ul>
            </li>
          </ul>
        </div>
      </template>

      <div class="row actions">
        <button class="ghost" :disabled="passwordHealth.isLoading" data-testid="password-health-refresh" @click="loadPasswordHealth"><AppIcon name="refresh" /> Check again</button>
        <div class="spacer"></div>
        <button class="primary" @click="closePasswordHealth">Done</button>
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
  width: min(640px, 100%);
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

.panel-heading p {
  margin: 3px 0 0;
  font-size: var(--font-size-12);
}

.summary {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
  margin: 0 0 12px;
  padding: 0;
  list-style: none;
}

.summary li {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 8px 4px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius);
  background: var(--color-surface);
}

.summary strong {
  font-size: var(--font-size-15);
}

.summary li.none strong {
  color: var(--color-text-muted);
}

.summary span {
  font-size: var(--font-size-12);
}

.notice {
  margin: 0 0 12px;
  font-size: var(--font-size-12);
  color: var(--color-text-secondary);
}

.notice.warning {
  color: var(--color-warning);
}

.link-button {
  padding: 0;
  border: none;
  background: none;
  color: var(--color-accent-text);
  font: inherit;
  cursor: pointer;
}

.link-button:hover {
  text-decoration: underline;
}

.list-card {
  background: var(--color-surface);
}

.empty {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 16px;
  text-align: center;
}

.item-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.health-item {
  padding: 10px 12px;
}

.health-item + .health-item {
  border-top: 1px solid var(--color-border);
}

.item-button {
  display: flex;
  align-items: baseline;
  gap: 8px;
  width: 100%;
  padding: 0;
  border: none;
  background: none;
  color: var(--color-text);
  text-align: left;
  cursor: pointer;
}

.item-button:hover .item-title {
  text-decoration: underline;
}

.item-title {
  font-weight: 600;
}

.item-vault {
  font-size: var(--font-size-12);
}

.finding-list {
  margin: 6px 0 0;
  padding: 0;
  list-style: none;
}

.finding {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-top: 4px;
  font-size: var(--font-size-12);
}

.badge {
  flex: none;
  padding: 1px 6px;
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-small);
  color: var(--color-text-secondary);
}

.badge.urgent {
  border-color: var(--color-danger);
  color: var(--color-danger);
}

.finding-text {
  min-width: 0;
}

.actions {
  margin-top: 16px;
}
</style>
