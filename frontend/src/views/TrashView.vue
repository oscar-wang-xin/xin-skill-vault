<script setup lang="ts">
import { t } from "@/i18n";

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
    ui.toast(t("ui.unable_to_read_the_recycle_bin"), "warn");
    return;
  }
  items.value = page.items ?? [];
  checked.value = new Set();
};

/**
 * 还原/清除后同步技能库。
 *
 * 这里原来调 refreshFromBackend(true)：全盘扫描 + 整库重拉 + 审计/项目/分组全刷。
 * 还原只是把一个停用的技能挪回技能目录，轻量刷新一次视图数据就够；
 * 清除的条目早已不在技能库里，技能库内容根本没变。
 */
const refreshSkills = async () => {
  await vault.refreshViewData("skills");
};

const restoreOne = async (item: TrashItemDTO) => {
  if (busy.value || !item.isSkill) return;
  busy.value = true;
  const ok = await restoreTrash(item.name);
  busy.value = false;
  if (!ok) {
    ui.toast(t("ui.restore_failed", { error: serviceErrorText(t("ui.the_skill_library_already_has_a_skill_with_the_same_name_or_the_")) }), "warn");
    return;
  }
  await load();
  await refreshSkills();
  ui.toast(t("ui.restored_named", { name: item.displayName || item.slug || item.name }), "ok");
};

const purgeOne = async (item: TrashItemDTO) => {
  if (busy.value) return;
  if (!(await confirmAction(t("ui.purge_confirm", { name: item.displayName || item.slug || item.name }), {
    title: t("ui.clear_recycle_bin_entries"),
    confirmText: t("ui.clear"),
    tone: "danger",
  }))) return;
  busy.value = true;
  const result = await purgeTrash([item.name]);
  busy.value = false;
  if (!result) {
    ui.toast(t("ui.purge_failed", { error: serviceErrorText(t("ui.backend_is_unavailable")) }), "warn");
    return;
  }
  // 清除的是已经停用、不在技能列表里的条目：只需要重读回收站列表。
  await load();
  ui.toast(t("ui.purged_named", { name: item.displayName || item.slug || item.name }), "ok");
};

const restoreSelected = async () => {
  if (busy.value) return;
  const targets = restorableSelected.value;
  if (!targets.length) {
    ui.toast(t("ui.none_of_the_selected_entries_are_restoreable_skills"), "info");
    return;
  }
  if (!(await confirmAction(t("ui.restore_batch_confirm", { count: targets.length }), {
    title: t("ui.restore_skills"),
    confirmText: t("ui.restore"),
  }))) return;
  busy.value = true;
  let ok = 0;
  beginBatchProgress(t("ui.restore_skills_in_batches"), targets.length, t("ui.preparing_restore"));
  try {
    for (const [index, item] of targets.entries()) {
      updateBatchProgress(index, t("ui.restoring_named", { name: item.displayName || item.slug || item.name }));
      if (await restoreTrash(item.name)) ok += 1;
      updateBatchProgress(index + 1);
    }
    updateBatchProgress(targets.length, t("ui.refreshing_the_skill_vault"));
    await load();
    await refreshSkills();
  } finally {
    finishBatchProgress();
    busy.value = false;
  }
  const failed = targets.length - ok;
  ui.toast(failed ? t("ui.restore_partial", { ok, failed }) : t("ui.restored_count", { count: ok }), failed ? "warn" : "ok");
};

const purgeSelected = async () => {
  if (busy.value || !selectedNames.value.length) return;
  if (!(await confirmAction(t("ui.purge_batch_confirm", { count: selectedNames.value.length }), {
    title: t("ui.batch_clear_the_recycle_bin"),
    confirmText: t("ui.clear"),
    tone: "danger",
  }))) return;
  busy.value = true;
  const result = await withBatchProgress(
    t("ui.batch_clear_the_recycle_bin"),
    () => purgeTrash(selectedNames.value),
    0,
    t("ui.permanently_deleting_selected_items"),
  );
  busy.value = false;
  if (!result) {
    ui.toast(t("ui.purge_failed", { error: serviceErrorText(t("ui.backend_is_unavailable")) }), "warn");
    return;
  }
  await load();
  const failed = result.failed?.length ?? 0;
  ui.toast(failed ? t("ui.purge_partial", { count: result.removed, failed }) : t("ui.purged_count", { count: result.removed }), failed ? "warn" : "ok");
};

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="view trash-page">
    <ViewHead>{{ $t("ui.deactivated_skills_go_to_the_recycle_bin_restore_re_enables_them") }}</ViewHead>

    <div class="trash-toolbar">
      <label class="trash-all" for="trash-all">
        <input id="trash-all" type="checkbox" :checked="allChecked" :disabled="!items.length || busy" @change="toggleAll" />
        <span>{{ $t("ui.select_all") }}</span>
      </label>
      <span class="trash-summary">
        {{ $t("ui.trash_summary", { count: items.length, size: sizeText(totalBytes) }) }}
        <template v-if="selectedItems.length">{{ $t("ui.trash_selected", { count: selectedItems.length }) }}</template>
      </span>
      <div class="grow"></div>
      <button class="btn sm" type="button" :disabled="busy || !restorableSelected.length" @click="restoreSelected">
        <AppIcon name="refresh" :size="13" /> {{ $t("ui.batch_restore") }}
      </button>
      <button class="btn sm trash-danger" type="button" :disabled="busy || !selectedNames.length" @click="purgeSelected">
        <AppIcon name="trash" :size="13" /> {{ $t("ui.batch_clear") }}
      </button>
      <button class="btn sm" type="button" :disabled="loading || busy" @click="load">
        <AppIcon name="refresh" :size="13" /> {{ $t("ui.refresh") }}
      </button>
    </div>

    <div class="trash-panel">
      <EmptyState
        v-if="!loading && !items.length"
        icon="trash"
        :title="$t('ui.recycle_bin_is_empty')"
        :desc="$t('ui.trash_empty_desc')"
      />
      <div v-else class="trash-list" :class="{ loading }">
        <div v-for="item in items" :key="item.name" class="trash-row">
          <input
            class="trash-check"
            type="checkbox"
            :checked="checked.has(item.name)"
            :aria-label="$t('ui.select_item', { name: item.displayName || item.name })"
            :disabled="busy"
            @change="setChecked(item.name, ($event.target as HTMLInputElement).checked)"
          />
          <div class="trash-ico"><AppIcon name="trash" :size="15" /></div>
          <div class="trash-main">
            <div class="trash-name">
              {{ item.displayName || item.slug || item.name }}
              <span v-if="!item.isSkill" class="badge outline">{{ $t("ui.non_recoverable") }}</span>
            </div>
            <div class="trash-sub">
              <span class="mono">{{ item.slug || item.name }}</span>
              <span>{{ sizeText(item.sizeBytes) }}</span>
              <span>{{ $t("ui.disabled_at", { date: dateText(item.modifiedAt) }) }}</span>
            </div>
          </div>
          <div class="trash-actions">
            <button
              class="btn sm"
              type="button"
              :disabled="busy || !item.isSkill"
              :data-tip="item.isSkill ? $t('ui.restore_tip') : $t('ui.not_restorable')"
              @click="restoreOne(item)"
            >
              <AppIcon name="refresh" :size="12" /> {{ $t("ui.restore") }}
            </button>
            <button
              class="btn sm trash-danger"
              type="button"
              :disabled="busy"
              :data-tip="$t('ui.completely_delete_from_disk_and_cannot_be_restored')"
              @click="purgeOne(item)"
            >
              <AppIcon name="trash" :size="12" /> {{ $t("ui.clear") }}
            </button>
          </div>
        </div>
        <div v-if="loading" class="trash-loading">{{ $t("ui.loading") }}</div>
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
