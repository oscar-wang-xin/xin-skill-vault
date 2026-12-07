<script setup lang="ts">
import type { FindingRow } from "@/lib/sample-data";
import AppIcon from "@/components/AppIcon.vue";

defineProps<{
  open: boolean;
  items: FindingRow[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "restore", item: FindingRow): void;
  (e: "restore-all"): void;
}>();
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true" aria-label="忽略规则">
      <div class="modal-head">
        <div>
          <h3>忽略规则</h3>
          <p>按 Agent + 技能内容指纹记忆；技能再次变化时会重新出现。</p>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" @click="emit('close')" aria-label="关闭">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div v-if="!items.length" class="muted">当前没有忽略记录。</div>
        <div v-for="f in items" :key="f.id" class="ignore-rule-row">
          <div class="ignore-rule-main">
            <b>{{ f.name }}</b>
            <span class="mono">{{ f.agent }} · {{ f.path }}</span>
          </div>
          <button class="btn sm" type="button" @click="emit('restore', f)">恢复</button>
        </div>
      </div>
      <div class="modal-foot">
        <button class="btn ghost" type="button" :disabled="!items.length" @click="emit('restore-all')">恢复全部</button>
        <div class="grow"></div>
        <button class="btn primary" type="button" @click="emit('close')">完成</button>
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
