<script setup lang="ts">
import type { FindingRow } from "@/lib/sample-data";
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";

const props = defineProps<{
  open: boolean;
  items: FindingRow[];
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => props.open), modalEl);

const emit = defineEmits<{
  (e: "close"): void;
  (e: "restore", item: FindingRow): void;
  (e: "restore-all"): void;
}>();
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div ref="modalEl" tabindex="-1" class="modal" role="dialog" aria-modal="true" :aria-label="$t('library.ignore_rules')">
      <div class="modal-head">
        <div>
          <h3>{{ $t("library.ignore_rules") }}</h3>
          <p>{{ $t("library.press_agent_skill_content_fingerprint_memory_it_will_reappear_wh") }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('library.close')" @click="emit('close')" :aria-label="$t('library.close')">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div v-if="!items.length" class="muted">{{ $t("library.there_are_currently_no_ignored_records") }}</div>
        <div v-for="f in items" :key="f.id" class="ignore-rule-row">
          <div class="ignore-rule-main">
            <b>{{ f.name }}</b>
            <span class="mono">{{ f.agent }} · {{ f.path }}</span>
          </div>
          <button class="btn sm" type="button" @click="emit('restore', f)">{{ $t("library.recovery") }}</button>
        </div>
      </div>
      <div class="modal-foot">
        <button class="btn ghost" type="button" :disabled="!items.length" @click="emit('restore-all')">{{ $t("library.restore_all") }}</button>
        <div class="grow"></div>
        <button class="btn primary" type="button" @click="emit('close')">{{ $t("library.complete") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.ignore-rule-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 0;
  border-bottom: 1px solid var(--border);
}
.ignore-rule-row:last-child { border-bottom: 0; }
.ignore-rule-main { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; }
.ignore-rule-main span { font-size: 10.5px; color: var(--text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
