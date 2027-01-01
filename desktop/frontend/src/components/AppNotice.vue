<script setup lang="ts">
import { runNoticeAction, store } from "../store";
import AppIcon from "./AppIcon.vue";
</script>

<template>
  <div v-if="store.noticeMessage" class="notice" :class="{ 'notice-error': store.noticeKind === 'error' }" :role="store.noticeKind === 'error' ? 'alert' : 'status'" data-testid="notice">
    <AppIcon :name="store.noticeKind === 'error' ? 'warning' : 'check'" /> {{ store.noticeMessage }}
    <button v-if="store.noticeAction" type="button" class="ghost notice-action" data-testid="notice-action" @click="runNoticeAction">{{ store.noticeAction.label }}</button>
  </div>
</template>

<style scoped>
.notice-action {
  margin-left: 4px;
  padding: 2px 8px;
  font-size: var(--font-size-12);
  font-weight: 600;
}
</style>
