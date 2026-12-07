<script setup lang="ts">
import type { TrashItemDTO } from "@/services/vault";
import AppIcon from "@/components/AppIcon.vue";

const props = defineProps<{
  open: boolean;
  items: TrashItemDTO[];
  total?: number;
  loading?: boolean;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "restore", item: TrashItemDTO): void;
  (e: "load-more"): void;
}>();

const sizeText = (bytes: number) => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
};
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true" aria-label="回收站">
      <div class="modal-head">
        <div>
          <h3>回收站</h3>
          <p>删除和覆盖前的技能目录会保留在这里；技能可恢复，其他条目仅保留。</p>
          <p v-if="props.total !== undefined" class="muted trash-count">共 {{ props.total }} 项 · 当前显示 {{ props.items.length }} 项</p>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" @click="emit('close')" aria-label="关闭">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div v-if="!items.length && !props.loading" class="muted">回收站是空的。</div>
        <div v-for="item in items" :key="item.name" class="trash-row">
          <div class="trash-main">
            <b>{{ item.displayName || item.slug || item.name }}</b>
            <span class="mono">{{ item.slug || item.name }} · {{ sizeText(item.sizeBytes) }} · {{ item.modifiedAt.slice(0, 16).replace("T", " ") }}</span>
          </div>
          <button v-if="item.isSkill" class="btn sm" type="button" @click="emit('restore', item)">恢复</button>
          <span v-else class="badge outline">不可恢复</span>
        </div>
        <div v-if="props.loading" class="muted trash-loading">读取中…</div>
        <button
          v-if="props.total !== undefined && items.length < props.total"
          class="btn sm trash-more"
          type="button"
          :disabled="props.loading"
          @click="emit('load-more')"
        >加载更多</button>
      </div>
      <div class="modal-foot">
        <div class="grow"></div>
        <button class="btn primary" type="button" @click="emit('close')">完成</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.trash-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 0;
  border-bottom: 1px solid var(--border);
}
.trash-row:last-child { border-bottom: 0; }
.trash-count { margin-top: 4px; }
.trash-loading { padding: 8px 0; font-size: 11px; }
.trash-more { margin-top: 8px; }
.trash-main { display: flex; flex-direction: column; gap: 2px; min-width: 0; flex: 1; }
.trash-main span { font-size: 10.5px; color: var(--text-3); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
