<script setup lang="ts">
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";

export interface SyncReportRow {
  name: string;
  agent: string;
  direction: string;
  ok: boolean;
  message: string;
  skillId?: string;
  agentId?: string;
  status?: string;
  slug?: string;
}

// defineProps 必须先声明：焦点陷阱会在 setup 阶段立刻读取 props.open。
const props = defineProps<{
  open: boolean;
  rows: SyncReportRow[];
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => props.open), modalEl);

const emit = defineEmits<{ (e: "close"): void; (e: "retry"): void }>();

const success = computed(() => props.rows.filter((row) => row.ok).length);
const failed = computed(() => props.rows.length - success.value);
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div ref="modalEl" tabindex="-1" class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <div>
          <h3>{{ $t("report.title") }}</h3>
          <p>{{ failed ? $t("report.success_failed", { ok: success, failed }) : $t("report.success", { count: success }) }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="emit('close')" :aria-label="$t('dialog.close')">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div v-for="row in rows" :key="`${row.name}-${row.agent}-${row.direction}`" class="report-row">
          <span class="report-state" :class="{ bad: !row.ok }">
            <AppIcon :name="row.ok ? 'check' : 'alert'" :size="12" />
          </span>
          <div class="report-main">
            <b>{{ row.name }}</b>
            <span>{{ row.direction }} · {{ row.agent }}</span>
            <small v-if="!row.ok">{{ row.message }}</small>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <button v-if="failed" class="btn" type="button" @click="emit('retry')">{{ $t("report.retry") }}</button>
        <div class="grow"></div>
        <button class="btn primary" type="button" @click="emit('close')">{{ $t("report.done") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.report-row {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 9px 0;
  border-bottom: 1px solid var(--border);
}
.report-row:last-child { border-bottom: 0; }
.report-state {
  width: 22px;
  height: 22px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 50%;
  background: var(--accent-soft);
  color: var(--accent);
}
.report-state.bad { background: var(--danger-soft, rgba(220, 38, 38, .12)); color: var(--danger); }
.report-main { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.report-main b { font-size: 12px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.report-main span, .report-main small { font-size: 10.5px; color: var(--text-3); }
.report-main small { color: var(--danger); }
</style>
