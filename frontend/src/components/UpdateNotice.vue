<script setup lang="ts">
import { computed } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useUpdateStore } from "@/stores/updates";

const updates = useUpdateStore();
const latest = computed(() => (updates.info?.latest || "").replace(/^v/i, ""));
const current = computed(() => (updates.info?.current || "").replace(/^v/i, ""));
</script>

<template>
  <Transition name="update-notice">
    <aside
      v-if="updates.hasUpdate && !updates.noticeDismissed && !updates.modalOpen"
      class="update-notice"
      role="status"
      aria-live="polite"
    >
      <div class="update-notice-icon">
        <AppIcon name="download" :size="15" />
      </div>
      <button class="update-notice-body" type="button" @click="updates.openModal">
        <span class="update-notice-kicker">{{ $t("update.kicker") }}</span>
        <b>{{ $t("update.found", { version: latest }) }}</b>
        <small>{{ $t("update.current_hint", { current }) }}</small>
      </button>
      <button class="update-notice-close" type="button" :aria-label="$t('update.close')" @click="updates.dismissNotice">
        ×
      </button>
    </aside>
  </Transition>
</template>

<style scoped>
.update-notice {
  position: fixed;
  right: 16px;
  bottom: 58px;
  z-index: 190;
  display: flex;
  align-items: flex-start;
  gap: 9px;
  width: min(330px, calc(100vw - 32px));
  padding: 11px 10px 11px 12px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
  box-shadow: var(--shadow-lg);
}

.update-notice-icon {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex: 0 0 28px;
  border-radius: 8px;
  color: var(--accent);
  background: var(--accent-soft);
}

.update-notice-body {
  min-width: 0;
  flex: 1;
  display: grid;
  gap: 2px;
  text-align: left;
  color: var(--text);
  background: transparent;
  border: 0;
  padding: 0;
  cursor: pointer;
}

.update-notice-kicker {
  font: 600 9.5px/1.4 var(--mono);
  letter-spacing: 0.06em;
  color: var(--accent);
  text-transform: uppercase;
}

.update-notice-body b {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 650;
}

.update-notice-body small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 10.5px;
  color: var(--text-3);
}

.update-notice-close {
  flex: 0 0 auto;
  width: 22px;
  height: 22px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-4);
  font-size: 16px;
  line-height: 1;
  cursor: pointer;
}

.update-notice-close:hover {
  color: var(--text);
  background: var(--panel-2);
}

.update-notice-enter-active,
.update-notice-leave-active {
  transition: opacity 160ms ease, transform 160ms ease;
}

.update-notice-enter-from,
.update-notice-leave-to {
  opacity: 0;
  transform: translateY(6px);
}
</style>
