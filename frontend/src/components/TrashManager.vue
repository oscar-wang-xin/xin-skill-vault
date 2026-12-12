<script setup lang="ts">
import { computed, ref } from "vue";

import type { TrashItemDTO } from "@/services/vault";
import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { localTime } from "@/lib/time";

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

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => props.open), modalEl);

const sizeText = (bytes: number) => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
};
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <div ref="modalEl" tabindex="-1" class="modal" role="dialog" aria-modal="true" :aria-label="$t('ui.trash')">
      <div class="modal-head">
        <div>
          <h3>{{ $t("ui.trash") }}</h3>
          <p>{{ $t("ui.the_skills_directory_before_deletion_and_overwriting_will_remain") }}</p>
          <p v-if="props.total !== undefined" class="muted trash-count">{{ $t("ui.trash_manager_count", { total: props.total, shown: props.items.length }) }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('ui.close')" @click="emit('close')" :aria-label="$t('ui.close')">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div v-if="!items.length && !props.loading" class="muted">{{ $t("ui.the_recycle_bin_is_empty") }}</div>
        <div v-for="item in items" :key="item.name" class="trash-row">
          <div class="trash-main">
            <b>{{ item.displayName || item.slug || item.name }}</b>
            <span class="mono">{{ item.slug || item.name }} · {{ sizeText(item.sizeBytes) }} · {{ localTime(item.modifiedAt) }}</span>
          </div>
          <button v-if="item.isSkill" class="btn sm" type="button" @click="emit('restore', item)">{{ $t("ui.recovery") }}</button>
          <span v-else class="badge outline">{{ $t("ui.non_recoverable_2") }}</span>
        </div>
        <div v-if="props.loading" class="muted trash-loading">{{ $t("ui.loading") }}</div>
        <button
          v-if="props.total !== undefined && items.length < props.total"
          class="btn sm trash-more"
          type="button"
          :disabled="props.loading"
          @click="emit('load-more')"
        >{{ $t("ui.load_more") }}</button>
      </div>
      <div class="modal-foot">
        <div class="grow"></div>
        <button class="btn primary" type="button" @click="emit('close')">{{ $t("ui.complete") }}</button>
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
