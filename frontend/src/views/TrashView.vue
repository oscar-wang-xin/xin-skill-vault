<script setup lang="ts">
/**
 * 回收站：.disabled 中停用的技能集中在这里，可还原或彻底清除。
 * 还原走服务端 RestoreTrash，清除走批量 PurgeTrash。
 */
import { computed, onMounted, ref } from "vue";
import { confirmAction } from "@/lib/confirm";
import {
  beginBatchProgress,
  finishBatchProgress,
  updateBatchProgress,
  withBatchProgress,
} from "@/lib/batch-progress";

import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import {
  listTrashPage,
  purgeTrash,
  restoreTrash,
  serviceErrorText,
  type TrashItemDTO,
} from "@/services/vault";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";

const ui = useUiStore();
const vault = useVault();

const items = ref<TrashItemDTO[]>([]);
const loading = ref(false);
const busy = ref(false);
const checked = ref<Set<string>>(new Set());

const selectedItems = computed(() => items.value.filter((item) => checked.value.has(item.name)));
const selectedNames = computed(() => selectedItems.value.map((item) => item.name));
const restorableSelected = computed(() => selectedItems.value.filter((item) => item.isSkill));
const allChecked = computed(() => items.value.length > 0 && items.value.every((item) => checked.value.has(item.name)));
const totalBytes = computed(() => items.value.reduce((sum, item) => sum + (item.sizeBytes || 0), 0));

const sizeText = (bytes: number) => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
};

const dateText = (iso: string) => {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
};

const setChecked = (name: string, on: boolean) => {
  const next = new Set(checked.value);
  if (on) next.add(name);
  else next.delete(name);
  checked.value = next;
};

const toggleAll = () => {
  checked.value = allChecked.value ? new Set() : new Set(items.value.map((item) => item.name));
};

const load = async () => {
  loading.value = true;
  const page = await listTrashPage({ offset: 0, limit: -1 });
  loading.value = false;
  if (!page) {
    ui.toast("无法读取回收站", "warn");
    return;
  }
  items.value = page.items ?? [];
  checked.value = new Set();
};

const refreshVault = async () => {
  await vault.refreshFromBackend(true);
};

const restoreOne = async (item: TrashItemDTO) => {
  if (busy.value || !item.isSkill) return;
  busy.value = true;
  const ok = await restoreTrash(item.name);
  busy.value = false;
  if (!ok) {
    ui.toast(`还原失败：${serviceErrorText("技能库已有同名技能或条目不可恢复")}`, "warn");
    return;
  }
  await load();
  await refreshVault();
  ui.toast(`已还原：${item.displayName || item.slug || item.name}`, "ok");
};

const purgeOne = async (item: TrashItemDTO) => {
  if (busy.value) return;
  if (!(await confirmAction(`彻底删除「${item.displayName || item.slug || item.name}」？\n\n这会从磁盘删除，无法恢复。`, {
    title: "清除回收站条目",
    confirmText: "清除",
    tone: "danger",
  }))) return;
  busy.value = true;
  const result = await purgeTrash([item.name]);
  busy.value = false;
  if (!result) {
    ui.toast(`清除失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  await load();
  await refreshVault();
  ui.toast(`已清除：${item.displayName || item.slug || item.name}`, "ok");
};

const restoreSelected = async () => {
  if (busy.value) return;
  const targets = restorableSelected.value;
  if (!targets.length) {
    ui.toast("选中的条目都不是可还原技能", "info");
    return;
  }
  if (!(await confirmAction(`还原选中的 ${targets.length} 个技能？\n\n非技能条目会被跳过。`, {
    title: "还原技能",
    confirmText: "还原",
  }))) return;
  busy.value = true;
  let ok = 0;
  beginBatchProgress("批量还原技能", targets.length, "准备还原…");
  try {
    for (const [index, item] of targets.entries()) {
      updateBatchProgress(index, `正在还原 ${item.displayName || item.slug || item.name}`);
      if (await restoreTrash(item.name)) ok += 1;
      updateBatchProgress(index + 1);
    }
    updateBatchProgress(targets.length, "刷新技能库…");
    await load();
    await refreshVault();
  } finally {
    finishBatchProgress();
    busy.value = false;
  }
  const failed = targets.length - ok;
  ui.toast(failed ? `已还原 ${ok} 个，${failed} 个失败` : `已还原 ${ok} 个技能`, failed ? "warn" : "ok");
};

const purgeSelected = async () => {
  if (busy.value || !selectedNames.value.length) return;
  if (!(await confirmAction(`彻底删除选中的 ${selectedNames.value.length} 项？\n\n这会从磁盘删除，无法恢复。`, {
    title: "批量清除回收站",
    confirmText: "清除",
    tone: "danger",
  }))) return;
  busy.value = true;
  const result = await withBatchProgress(
    "批量清除回收站",
    () => purgeTrash(selectedNames.value),
    0,
    "正在彻底删除所选条目…",
  );
  busy.value = false;
  if (!result) {
    ui.toast(`清除失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  await load();
  await refreshVault();
  const failed = result.failed?.length ?? 0;
  ui.toast(failed ? `已清除 ${result.removed} 项，${failed} 项失败` : `已清除 ${result.removed} 项`, failed ? "warn" : "ok");
};

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="view trash-page">
    <ViewHead>停用的技能会进入回收站；还原会重新启用，清除会从磁盘彻底删除。</ViewHead>

    <div class="trash-toolbar">
      <label class="trash-all" for="trash-all">
        <input id="trash-all" type="checkbox" :checked="allChecked" :disabled="!items.length || busy" @change="toggleAll" />
        <span>全选</span>
      </label>
      <span class="trash-summary">
        共 {{ items.length }} 项 · {{ sizeText(totalBytes) }}
        <template v-if="selectedItems.length"> · 已选 {{ selectedItems.length }}</template>
      </span>
      <div class="grow"></div>
      <button class="btn sm" type="button" :disabled="busy || !restorableSelected.length" @click="restoreSelected">
        <AppIcon name="refresh" :size="13" /> 批量还原
      </button>
      <button class="btn sm trash-danger" type="button" :disabled="busy || !selectedNames.length" @click="purgeSelected">
        <AppIcon name="trash" :size="13" /> 批量清除
      </button>
      <button class="btn sm" type="button" :disabled="loading || busy" @click="load">
        <AppIcon name="refresh" :size="13" /> 刷新
      </button>
    </div>

    <div class="trash-panel">
      <EmptyState
        v-if="!loading && !items.length"
        icon="trash"
        title="回收站是空的"
        desc="禁用技能后会出现在这里，确认不需要后再清除。"
      />
      <div v-else class="trash-list" :class="{ loading }">
        <div v-for="item in items" :key="item.name" class="trash-row">
          <input
            class="trash-check"
            type="checkbox"
            :checked="checked.has(item.name)"
            :aria-label="`选择 ${item.displayName || item.name}`"
            :disabled="busy"
            @change="setChecked(item.name, ($event.target as HTMLInputElement).checked)"
          />
          <div class="trash-ico"><AppIcon name="trash" :size="15" /></div>
          <div class="trash-main">
            <div class="trash-name">
              {{ item.displayName || item.slug || item.name }}
              <span v-if="!item.isSkill" class="badge outline">不可还原</span>
            </div>
            <div class="trash-sub">
              <span class="mono">{{ item.slug || item.name }}</span>
              <span>{{ sizeText(item.sizeBytes) }}</span>
              <span>禁用 {{ dateText(item.modifiedAt) }}</span>
            </div>
          </div>
          <div class="trash-actions">
            <button
              class="btn sm"
              type="button"
              :disabled="busy || !item.isSkill"
              :data-tip="item.isSkill ? '移回技能库' : '该条目不是完整技能，无法还原'"
              @click="restoreOne(item)"
            >
              <AppIcon name="refresh" :size="12" /> 还原
            </button>
            <button
              class="btn sm trash-danger"
              type="button"
              :disabled="busy"
              data-tip="从磁盘彻底删除，无法恢复"
              @click="purgeOne(item)"
            >
              <AppIcon name="trash" :size="12" /> 清除
            </button>
          </div>
        </div>
        <div v-if="loading" class="trash-loading">读取中…</div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.trash-page {
  display: flex;
  flex-direction: column;
  min-height: 0;
}

.trash-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 4px 20px 10px;
  border-bottom: 1px solid var(--border);
  flex: none;
}

.trash-all,
.trash-summary {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 11.5px;
  color: var(--text-2);
}

.trash-summary {
  color: var(--text-3);
}

.trash-check,
.trash-all input {
  accent-color: var(--accent);
  cursor: pointer;
}

.trash-panel {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px 20px 40px;
}

.trash-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-width: 980px;
}

.trash-list.loading {
  opacity: .55;
}

.trash-row {
  display: grid;
  grid-template-columns: 18px 32px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  min-height: 58px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
}

.trash-check {
  margin: 0;
  width: 14px;
  height: 14px;
}

.trash-ico {
  width: 30px;
  height: 30px;
  display: grid;
  place-items: center;
  border-radius: 7px;
  color: var(--text-3);
  background: var(--panel-2);
}

.trash-main {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.trash-name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.trash-name .badge {
  flex: none;
  font-weight: 500;
}

.trash-sub {
  display: flex;
  flex-wrap: wrap;
  gap: 5px 12px;
  min-width: 0;
  font-size: 10.5px;
  color: var(--text-3);
}

.trash-sub .mono {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.trash-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}

.trash-danger {
  color: var(--danger);
}

.trash-danger:hover {
  color: var(--danger) !important;
  border-color: color-mix(in oklab, var(--danger) 45%, var(--border));
}

.trash-loading {
  padding: 10px 0;
  font-size: 11px;
  color: var(--text-3);
}

@media (max-width: 700px) {
  .trash-toolbar {
    padding-inline: 14px;
  }
  .trash-panel {
    padding: 10px 14px 30px;
  }
  .trash-row {
    grid-template-columns: 18px 30px minmax(0, 1fr);
  }
  .trash-actions {
    grid-column: 2 / -1;
    justify-content: flex-end;
  }
}
</style>
