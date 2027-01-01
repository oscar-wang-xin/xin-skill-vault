<script setup lang="ts">
/**
 * 提示词页：分类、搜索、编辑与版本记录。
 * 类名沿用 .view / .view-head / .prompt-layout / .pcat-* / .prompt-card / .pd-* / .pv-* 。
 * 桌面端优先读 Go 服务；浏览器预览或服务不可用时保留示例数据。
 *
 * 脚本按功能块拆到 ./prompts/ 下的 composables（数据 / 筛选 / 编辑器 / 分类 / 导入导出 / 列宽），
 * 这里只负责组装：页签、键盘与焦点事件，以及模板用到的变量解构。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { tagOf } from "@/lib/tags";
import { useTablistKeys } from "@/composables/useTablistKeys";
import { useFeatureStore } from "@/stores/features";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import PromptBatchDialog from "@/components/prompts/PromptBatchDialog.vue";
import PromptAssetsDialog from "@/components/prompts/PromptAssetsDialog.vue";
import PromptInboxDialog from "@/components/prompts/PromptInboxDialog.vue";
import PromptTips from "@/components/prompts/PromptTips.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import { UNCATEGORIZED, usePromptData } from "./prompts/usePromptData";
import { usePromptFilters } from "./prompts/usePromptFilters";
import { usePromptEditor } from "./prompts/usePromptEditor";
import { usePromptCategories } from "./prompts/usePromptCategories";
import { usePromptTransfer } from "./prompts/usePromptTransfer";
import { usePromptPaneResize } from "./prompts/usePromptPaneResize";
import { MAX_PROMPT_ASSETS, usePromptAssets } from "./prompts/usePromptAssets";

const { onTablistKeydown } = useTablistKeys();

/* ---------- 顶部页签 ---------- */

/** 顶部页签：我的（本地提示词）与技巧（远程清单）。 */
type PromptTab = "mine" | "tips";
const promptTab = ref<PromptTab>("mine");
const features = useFeatureStore();

// 设置里关闭技巧后，正在技巧页也回到「我的」，避免留下不可见页签的内容。
watch(
  () => features.disablePromptTips,
  (disabled) => {
    if (disabled && promptTab.value === "tips") promptTab.value = "mine";
  },
  { immediate: true },
);

/* ---------- 功能块 ---------- */

const promptData = usePromptData();
const filters = usePromptFilters(promptData);
const editor = usePromptEditor(promptData);
const categoryActions = usePromptCategories(promptData, { category: filters.category, draft: editor.draft });
const transfer = usePromptTransfer(promptData, { category: filters.category });
const pane = usePromptPaneResize();

/* 收件箱弹窗：外部工具写进来的提示词，一键导入。 */
const inboxOpen = ref(false);
const onInboxImported = () => void refreshPrompts();

/* 多选 + 批量分类/打标签 */
const selectMode = ref(false);
// 用 Set 管理批量选择：单次点击 / 区间选择 O(k)，换一个新 Set 触发响应式更新。
const selectedIds = ref<Set<string>>(new Set());
const isSelected = (id: string) => selectedIds.value.has(id);
const lastSelectedId = ref<string | null>(null);
const batchOpen = ref(false);
const toggleSelectMode = () => {
  selectMode.value = !selectMode.value;
  if (!selectMode.value) {
    selectedIds.value = new Set();
    lastSelectedId.value = null;
  }
};
const toggleSelected = (id: string, shiftKey = false) => {
  const next = new Set(selectedIds.value);
  if (shiftKey && lastSelectedId.value) {
    const ids = visiblePrompts.value.map((p) => p.id);
    const a = ids.indexOf(lastSelectedId.value);
    const b = ids.indexOf(id);
    if (a >= 0 && b >= 0) {
      const [start, end] = a < b ? [a, b] : [b, a];
      for (const rangeId of ids.slice(start, end + 1)) next.add(rangeId);
      lastSelectedId.value = id;
      selectedIds.value = next;
      return;
    }
  }
  if (next.has(id)) next.delete(id);
  else next.add(id);
  lastSelectedId.value = id;
  selectedIds.value = next;
};
const selectAllVisible = () => {
  const ids = visiblePrompts.value.map((p) => p.id);
  const allSelected = ids.length > 0 && ids.every((id) => isSelected(id));
  selectedIds.value = allSelected ? new Set() : new Set(ids);
};
const onBatchDone = async () => {
  selectedIds.value = new Set();
  await refreshPrompts();
};

const {
  list,
  booting,
  categoryTree,
  categoryNames,
  counts,
  categoryLabel,
  categoryOf,
  versionTagOf,
  snippetOf,
  onTipAdded,
  loadPromptRoot,
  refreshPrompts,
} = promptData;
const { category, searchInput, sortBy, sortDir, visiblePrompts, cardRows } = filters;
const {
  open,
  editId,
  versionIdx,
  draft,
  bodyPreview,
  previewHtml,
  openPreviewLink,
  bodyEl,
  current,
  currentVersions,
  dirty,
  openEditor,
  openNew,
  loadVersion,
  requestClose,
  saveBusy,
  saveDraft,
  saveAsNew,
  pinVersion,
  pinCard,
  deleteCurrentPrompt,
  deleteVersion,
  copyDraft,
  copyCurrent,
  sendToPromptLab,
  applyMd,
} = editor;
const { editCategory, addCategory, deleteCategory } = categoryActions;
const { exporting, importing, exportPromptsRun, importPromptsRun } = transfer;
const { SIDE_W_DEFAULT, sideW, splitPct, startSideDrag, startSplitDrag } = pane;

/* ---------- 效果附件：按版本挂在提示词上的图片 / 视频 / PDF 等效果样例 ----------
 * 抽屉里只显示入口（当前版本的附件缩略条 + 「管理效果附件」按钮）；
 * 上传（拖文件 / 粘贴截图）与备注在 PromptAssetsDialog 弹窗里完成。 */
const { assets: promptAssets, loadAssets, reset: resetAssets, assetThumbURL, assetURL } = usePromptAssets();
/** 效果附件数量上限（与后端一致）。 */
const maxAssets = MAX_PROMPT_ASSETS;
/** 当前版本（右栏选中的版本）的 tag，例如 v3。 */
const currentAssetTag = computed(() => currentVersions.value[versionIdx.value]?.tag || "");
/** 当前版本的效果附件（附件按版本挂）。 */
const currentAssets = computed(() => promptAssets.value.filter((a) => a.tag === currentAssetTag.value));
/** 缩略图加载失败时退回原件（缩略图文件被删 / 损坏时不出现破图）。 */
function onStripThumbError(e: Event): void {
  const el = e.target as HTMLImageElement | null;
  if (!el || el.dataset.fallback === "1") return;
  const a = promptAssets.value.find((x) => x.id === el.dataset.assetId);
  if (!a) return;
  el.dataset.fallback = "1";
  el.src = assetURL(a);
}
/** 还没保存过的新提示词没有版本：先保存，再挂附件。 */
const canAttach = computed(() => !!editId.value && !!currentAssetTag.value);
/** 效果附件弹窗开着没有。 */
const assetsDialogOpen = ref(false);

watch(
  () => [open.value, editId.value] as const,
  ([isOpen, id]) => {
    if (isOpen && id) void loadAssets(id);
    else resetAssets();
    if (!isOpen) assetsDialogOpen.value = false;
  },
);

function openAssetsDialog(): void {
  if (canAttach.value) assetsDialogOpen.value = true;
}
/** 关弹窗后重新读一遍附件：缩略条的数量与缩略图要跟着弹窗里的增删更新。 */
function closeAssetsDialog(): void {
  assetsDialogOpen.value = false;
  if (editId.value) void loadAssets(editId.value);
}

/* ---------- 键盘 ---------- */
const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape" && open.value) requestClose();
};
/** 窗口重新获得焦点时刷新：浮窗里添加 / 置顶的提示词，切回主程序立即可见。 */
const onWindowFocus = () => {
  void refreshPrompts();
};
onMounted(() => {
  window.addEventListener("keydown", onKey);
  window.addEventListener("focus", onWindowFocus);
  void (async () => {
    await loadPromptRoot();
    await refreshPrompts();
  })();
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  window.removeEventListener("focus", onWindowFocus);
});
</script>

<template>
  <div class="view">
    <!-- 提示词页第一层控制：我的 / 技巧，固定在页面最顶部 -->
    <div class="prompt-tabbar">
      <div class="prompt-tabs" role="tablist" :aria-label="$t('prompts.prompt_views')" @keydown="onTablistKeydown">
        <button
          class="prompt-tab"
          :class="{ active: promptTab === 'mine' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'mine'" :tabindex="promptTab === 'mine' ? 0 : -1"
          @click="promptTab = 'mine'"
        >
          <AppIcon name="file" :size="13" /> {{ $t("prompts.mine") }}
        </button>
        <button
          v-if="!features.disablePromptTips"
          class="prompt-tab"
          :class="{ active: promptTab === 'tips' }"
          type="button"
          role="tab"
          :aria-selected="promptTab === 'tips'" :tabindex="promptTab === 'tips' ? 0 : -1"
          @click="promptTab = 'tips'"
        >
          <AppIcon name="sparkles" :size="13" /> {{ $t("prompts.tips") }}
        </button>
      </div>
    </div>

    <!-- 技巧页：远程清单，可一键加入「我的」 -->
    <PromptTips v-if="promptTab === 'tips' && !features.disablePromptTips" :on-added="onTipAdded" />

    <template v-else>
      <ViewHead>
        {{ $t("prompts.list_summary", { count: list.length }) }}
        <template #actions>
          <button
            class="btn"
            type="button"
            :data-tip="$t('prompts.inbox_tip')"
            @click="inboxOpen = true"
          >
            <AppIcon name="batchImport" :size="15" /> {{ $t("prompts.batch_import") }}
          </button>
          <button
            class="btn primary"
            type="button"
            :data-tip="$t('prompts.create_a_new_prompt_word_and_save_it_for_the_first_time_to_gener')"
            @click="openNew"
          >
            <AppIcon name="plus" :size="15" /> {{ $t("prompts.new_prompt_word") }}
          </button>
        </template>
      </ViewHead>

      <div class="prompt-layout" :style="{ '--prompt-side-w': `${sideW}px` }">
          <aside class="prompt-side">
            <div class="prompt-side-head">
              <span class="prompt-side-label">{{ $t("prompts.category") }}</span>
            </div>

          <ViewSkeleton
            v-if="booting"
            variant="rows"
            :count="4"
            class="pcat-boot"
            :label="$t('prompts.loading_categories')"
          />

          <div
            v-if="!booting"
            class="pcat-item fixed"
            :class="{ active: category === 'all' }"
            :data-tip="$t('prompts.show_all_prompt_words')"
            @click="category = 'all'"
          >
            <span class="pcat-name">{{ $t("prompts.all") }}</span>
            <i>{{ list.length }}</i>
          </div>

          <div v-if="!booting" class="pcat-list">
            <div
              v-for="c in categoryTree"
              :key="c.name"
              class="pcat-item"
              :class="{ active: category === c.name }"
              :style="{ paddingLeft: `${8 + c.depth * 14}px` }"
              :data-tip="$t('prompts.category_dir_tip', { path: c.path })"
              @click="category = c.name"
            >
              <div class="pcat-main">
                <span class="pcat-name">
                  <span v-if="c.depth" class="pcat-branch">└</span>{{ categoryLabel(c.name) }}
                </span>
              </div>
              <i>{{ counts[c.name] || 0 }}</i>
              <button
                class="pcat-edit"
                type="button"
                :data-tip="$t('prompts.edit_category')"
                @click.stop="editCategory(c)"
                :aria-label="$t('prompts.edit_category')">
                <AppIcon name="settings" :size="12" />
              </button>
              <button
                class="pcat-edit pcat-del"
                type="button"
                :data-tip="$t('prompts.delete_empty_categories')"
                @click.stop="deleteCategory(c)"
                :aria-label="$t('prompts.delete_category')">
                <AppIcon name="trash" :size="12" />
              </button>
            </div>
          </div>

          <button class="pcat-add" type="button" :data-tip="$t('prompts.create_a_new_category_and_specify_the_parent_and_save_directory')" @click="addCategory()">
            <AppIcon name="plus" :size="13" /> {{ $t("prompts.add_categories") }}
          </button>
        </aside>

        <div
          class="prompt-resizer"
          :data-tip="$t('prompts.drag_to_adjust_the_width_of_the_category_column_double_click_to_')"
          @pointerdown="startSideDrag"
          @dblclick="sideW = SIDE_W_DEFAULT"
        ></div>

        <section id="prompt-list-layer" class="prompt-main">
          <div class="prompt-toolbar">
            <button
              class="icon-btn sm"
              :class="{ active: selectMode }"
              type="button"
              :data-tip="$t('prompts.select_mode')"
              :aria-label="$t('prompts.select_mode')"
              @click="toggleSelectMode"
            >
              <AppIcon name="checkCircle" :size="14" />
            </button>
            <div class="input-wrap prompt-search">
              <AppIcon name="search" :size="14" />
              <input
                v-model="searchInput"
                class="input"
                :aria-label="$t('prompts.search_title_text_or_tags')"
                :placeholder="$t('prompts.search_title_text_or_tags')"
              />
            </div>
            <span class="muted prompt-count">{{ $t("prompts.item_count", { count: visiblePrompts.length }) }}</span>
            <div class="grow"></div>

            <template v-if="selectMode">
              <button
                class="btn sm select-all-btn"
                type="button"
                :data-tip="visiblePrompts.length > 0 && visiblePrompts.every((p) => isSelected(p.id))
                  ? $t('prompts.select_none')
                  : $t('prompts.select_all')"
                :aria-label="visiblePrompts.length > 0 && visiblePrompts.every((p) => isSelected(p.id))
                  ? $t('prompts.select_none')
                  : $t('prompts.select_all')"
                @click="selectAllVisible"
              >
                <AppIcon name="check" :size="12" />
                <span class="select-all-label">{{
                  visiblePrompts.length > 0 && visiblePrompts.every((p) => isSelected(p.id))
                    ? $t("prompts.select_none")
                    : $t("prompts.select_all")
                }}</span>
              </button>
              <button
                class="btn primary sm batch-action-btn"
                type="button"
                :disabled="selectedIds.size === 0"
                :data-tip="$t('prompts.batch_action', { count: selectedIds.size })"
                :aria-label="$t('prompts.batch_action', { count: selectedIds.size })"
                @click="batchOpen = true"
              >
                <AppIcon name="layers" :size="12" />
                <span class="batch-action-label">{{ $t("prompts.batch_action", { count: selectedIds.size }) }}</span>
              </button>
            </template>

            <button
              class="icon-btn sm"
              type="button"
              :disabled="exporting"
              :data-tip="$t('prompts.export_prompts_tip')"
              :aria-label="$t('prompts.export_prompts')"
              @click="exportPromptsRun"
            >
              <AppIcon name="download" :size="14" />
            </button>
            <button
              class="icon-btn sm"
              type="button"
              :disabled="importing"
              :data-tip="$t('prompts.import_prompts_tip')"
              :aria-label="$t('prompts.import_prompts')"
              @click="importPromptsRun"
            >
              <AppIcon name="upload" :size="14" />
            </button>
            <select v-model="sortBy" class="input prompt-sort" :data-tip="$t('prompts.sort_field')">
              <option value="updated">{{ $t("prompts.update_time") }}</option>
              <option value="created">{{ $t("prompts.creation_time") }}</option>
              <option value="name">{{ $t("prompts.name") }}</option>
              <option value="category">{{ $t("prompts.category") }}</option>
            </select>
            <button
              class="btn sort-dir"
              :class="sortDir"
              type="button"
              :data-tip="$t('prompts.switch_forward_reverse_order')"
              @click="sortDir = sortDir === 'asc' ? 'desc' : 'asc'"
                :aria-label="$t('prompts.switch_forward_reverse_order')">
              <AppIcon name="chevronDown" :size="12" />
              <span class="sort-dir-label">{{ sortDir === "asc" ? $t("prompts.sort_asc") : $t("prompts.sort_desc") }}</span>
            </button>
          </div>

          <div class="prompt-grid prompt-grid-inner">
            <ViewSkeleton
              v-if="booting"
              variant="cards"
              :count="6"
              class="empty-span"
              :label="$t('prompts.loading_prompts')"
            />
            <div
              v-for="row in cardRows"
              :key="row.p.id"
              class="prompt-card"
              :class="{
                pinned: row.p.pinned,
                selecting: selectMode,
                selected: isSelected(row.p.id),
              }"
              :role="selectMode ? 'checkbox' : undefined"
              :aria-checked="selectMode ? isSelected(row.p.id) : undefined"
              :aria-label="selectMode ? row.p.title : undefined"
              :tabindex="selectMode ? 0 : undefined"
              :data-tip="selectMode ? $t('prompts.toggle_selected') : $t('prompts.open_editing')"
              @click="selectMode ? toggleSelected(row.p.id, $event.shiftKey) : openEditor(row.p)"
              @keydown.enter.prevent="selectMode && toggleSelected(row.p.id)"
              @keydown.space.prevent="selectMode && toggleSelected(row.p.id)"
            >
              <div class="pc-head">
                <span v-if="selectMode" class="pc-check">
                  <AppIcon v-if="isSelected(row.p.id)" name="checkCircle" :size="15" />
                </span>
                <div class="pc-title">{{ row.p.title }}</div>
                <span
                  v-if="row.badge"
                  :class="row.badge.cls"
                  :data-tip="row.badge.tip"
                >{{ row.badge.text }}</span>
                <span class="badge outline">{{ categoryLabel(categoryOf(row.p)) }}</span>
                <button
                  class="pc-pin"
                  :class="{ on: row.p.pinned }"
                  type="button"
                  :aria-pressed="!!row.p.pinned"
                  :data-tip="row.p.pinned ? $t('prompts.unpin_card_tip') : $t('prompts.pin_card_tip')"
                  :aria-label="row.p.pinned ? $t('prompts.unpin') : $t('prompts.pin')"
                  @click.stop="pinCard(row.p)"
                >
                  <AppIcon name="pin" :size="12" />
                </button>
              </div>
              <div v-if="row.hit" class="pc-body pc-hit">
                <span class="pc-hit-where">{{ row.hitWhere }}</span>{{ row.hit.text }}{{ row.hit.clipped ? "…" : "" }}
              </div>
              <div v-else class="pc-body">{{ row.body }}</div>
              <div class="rowflex pc-tags">
                <span
                  v-for="tag in row.p.tags"
                  :key="tag"
                  class="tag"
                  :style="{ '--tag-c': tagOf(tag).color }"
                  :data-tip="$t('prompts.tags_tip', { tag })"
                >{{ tagOf(tag).name }}</span>
              </div>
              <div class="pc-foot">
                <span class="badge outline" :data-tip="$t('prompts.versions_tip', { count: row.p.versions.length })">{{ versionTagOf(row.p) }}</span>
                <span class="muted pc-time">{{ row.p.updated }}</span>
                <div class="grow"></div>
                <button class="btn sm" type="button" :data-tip="$t('prompts.copy_the_text_of_the_current_version')" @click.stop="copyCurrent(row.p)">
                  <AppIcon name="copy" :size="12" /> {{ $t("prompts.copy") }}
                </button>
              </div>
            </div>

            <EmptyState
              v-if="!booting && !visiblePrompts.length"
              class="empty-span"
              icon="sparkles"
              :title="$t('prompts.there_is_no_prompt_word_for_this_category')"
              :desc="$t('prompts.empty_desc')"
            >
              <button class="btn sm empty-action" type="button" :data-tip="$t('prompts.create_a_new_prompt_word_under_this_category')" @click="openNew">
                <AppIcon name="plus" :size="12" /> {{ $t("prompts.new_prompt_word") }}
              </button>
            </EmptyState>
          </div>
        </section>
        </div>
    </template>

    <Teleport to="body">
      <aside v-if="open" class="prompt-drawer" role="dialog" :aria-label="$t('prompts.prompt_word_editor')">
        <div class="pd-head">
          <div class="pd-title">
            <h3>{{ current ? $t("prompts.edit_prompt") : $t("prompts.new_prompt") }}</h3>
            <span class="pd-file" :data-tip="$t('prompts.each_version_is_saved_as_an_independent_markdown_document_md')">
              <AppIcon name="file" :size="10" /> .md
            </span>
            <span class="pd-dirty" :class="{ on: dirty }">{{ dirty ? $t("prompts.dirty") : $t("prompts.saved_state") }}</span>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('prompts.close_editor')" @click="requestClose" :aria-label="$t('prompts.close_editor')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>

        <div class="pd-body" :style="{ '--prompt-split': `${splitPct}%` }">
          <div class="pd-left">
            <div class="pd-version-bar">
              <span class="badge accent">{{ currentVersions[versionIdx]?.tag || $t("prompts.version_new") }}</span>
              <span class="muted">
                {{ $t("prompts.version_position", { current: currentVersions.length ? versionIdx + 1 : 0, total: currentVersions.length }) }}
              </span>
              <div class="grow"></div>
              <span class="muted mono pd-stamp">{{ currentVersions[versionIdx]?.at || "" }}</span>
            </div>

            <div class="pd-field">
              <label>{{ $t("prompts.title") }}</label>
              <input v-model="draft.title" class="input" :placeholder="$t('prompts.give_this_prompt_word_a_name')" />
            </div>

            <div class="pd-row">
              <div class="pd-field">
                <label>{{ $t("prompts.category") }}</label>
                <div class="pd-cat-picker">
                  <select v-model="draft.category" class="input">
                    <option v-for="c in categoryNames" :key="c" :value="c">{{ categoryLabel(c) }}</option>
                  </select>
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('prompts.new_category')"
                    :aria-label="$t('prompts.new_category')"
                    @click="addCategory(true)"
                  >
                    <AppIcon name="plus" :size="14" />
                  </button>
                </div>
              </div>
              <div class="pd-field">
                <label>{{ $t("prompts.tag") }}</label>
                <input v-model="draft.tags" class="input" :placeholder="$t('prompts.separate_by_commas')" />
              </div>
            </div>

            <div class="pd-field pd-body-field">
              <div class="pd-content-head">
                <label>{{ $t("prompts.content") }}</label>
                <div class="pd-content-actions">
                  <button class="btn sm ghost" type="button" :data-tip="$t('prompts.copy_the_content_of_the_current_version')" @click="copyDraft">
                    <AppIcon name="copy" :size="12" /> {{ $t("prompts.copy") }}
                  </button>
                  <button
                    class="btn sm ghost"
                    type="button"
                    :data-tip="$t('prompts.check_upgrade_tip')"
                    @click="sendToPromptLab"
                  >
                    <AppIcon name="sparkles" :size="12" /> {{ $t("prompts.check_upgrade") }}
                  </button>
                  <div class="md-view-switch" role="group" :aria-label="$t('prompts.edit_preview')">
                    <button type="button" :class="{ active: !bodyPreview }" @click="bodyPreview = false">
                      <AppIcon name="edit" :size="11" />{{ $t("prompts.edit") }}
                    </button>
                    <button type="button" :class="{ active: bodyPreview }" @click="bodyPreview = true">
                      <AppIcon name="eye" :size="11" />{{ $t("prompts.preview") }}
                    </button>
                  </div>
                </div>
              </div>
              <div v-if="!bodyPreview" class="md-toolbar">
                <template v-if="!bodyPreview">
                  <button class="md-btn" type="button" :data-tip="$t('prompts.bold_text')" @click="applyMd('bold')">B</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.italic_text')" @click="applyMd('italic')"><i>I</i></button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.secondary_title')" @click="applyMd('h2')">H2</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.unordered_list')" @click="applyMd('ul')">{{ $t("prompts.list") }}</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.ordered_list')" @click="applyMd('ol')">{{ $t("prompts.1_list") }}</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.quote')" @click="applyMd('quote')">&gt;</button>
                  <span class="md-sep"></span>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.inline_code')" @click="applyMd('code')">&lt;/&gt;</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.code_blocks')" @click="applyMd('codeblock')">```</button>
                  <button class="md-btn" type="button" :data-tip="$t('prompts.link_text_url')" @click="applyMd('link')">🔗</button>
                </template>
              </div>
              <textarea
                v-if="!bodyPreview"
                ref="bodyEl"
                v-model="draft.body"
                class="pd-textarea"
                :placeholder="$t('prompts.support_markdown_write_down_the_content_of_the_prompt_word')"
              ></textarea>
              <div v-else class="pd-preview" :aria-label="$t('prompts.markdown_preview')" @click="openPreviewLink">
                <div v-if="draft.body.trim()" class="pd-preview-body" v-html="previewHtml"></div>
                <div v-else class="pd-preview-empty">{{ $t("prompts.there_is_no_content_yet_switch_back_to_editing_and_start_writing") }}</div>
              </div>
            </div>

            <!-- 效果附件入口：抽屉里只放缩略条 + 管理按钮，上传与备注在弹窗里 -->
            <div class="pd-field pd-assets-field">
              <div class="pd-content-head">
                <label>{{ $t("prompts.asset_section") }}</label>
                <span v-if="canAttach" class="muted pd-assets-count">{{ currentAssetTag }} · {{ currentAssets.length }}/{{ maxAssets }}</span>
                <div class="grow"></div>
                <button
                  class="btn sm"
                  type="button"
                  :disabled="!canAttach"
                  :data-tip="canAttach ? $t('prompts.asset_hint') : $t('prompts.asset_need_save_first')"
                  @click="openAssetsDialog"
                >
                  <AppIcon name="layers" :size="12" />
                  <span>{{ $t("prompts.asset_manage") }}</span>
                </button>
              </div>
              <p v-if="!canAttach" class="muted pd-assets-empty">{{ $t("prompts.asset_need_save_first") }}</p>
              <div v-else-if="currentAssets.length" class="pa-strip">
                <button
                  v-for="a in currentAssets"
                  :key="a.id"
                  class="pa-chip"
                  type="button"
                  :title="a.fileName"
                  :aria-label="$t('prompts.asset_preview_aria', { name: a.fileName })"
                  @click="openAssetsDialog"
                >
                  <img
                    v-if="a.kind === 'image' && a.hasThumb"
                    :src="assetThumbURL(a)"
                    :data-asset-id="a.id"
                    alt=""
                    loading="lazy"
                    @error="onStripThumbError"
                  />
                  <AppIcon v-else-if="a.kind === 'video'" name="play" :size="14" />
                  <span v-else-if="a.kind === 'pdf'" class="pa-chip-pdf">PDF</span>
                  <AppIcon v-else name="file" :size="14" />
                </button>
              </div>
              <p v-else class="muted pd-assets-empty">{{ $t("prompts.asset_strip_empty") }}</p>
            </div>

            <div class="pd-foot">
              <button
                v-if="current"
                class="btn danger"
                type="button"
                :data-tip="$t('prompts.delete_the_entire_prompt_word_and_all_versions')"
                @click="deleteCurrentPrompt"
              >
                <AppIcon name="trash" :size="12" /> <span>{{ $t("prompts.delete_prompt_words") }}</span>
              </button>
              <button
                v-if="current"
                class="btn ghost"
                type="button"
                :disabled="currentVersions.length <= 1"
                :data-tip="currentVersions.length <= 1 ? $t('prompts.tip_keep_one') : $t('prompts.tip_delete_version')"
                @click="deleteVersion"
              >
                <AppIcon name="trash" :size="12" /> <span>{{ $t("prompts.delete_current_version") }}</span>
              </button>
              <button class="btn" type="button" :disabled="saveBusy" :data-tip="$t('prompts.generate_a_new_version_retain_history')" @click="saveAsNew">
                <AppIcon name="plus" :size="12" /> <span>{{ $t("prompts.save_as_new_version") }}</span>
              </button>
              <div class="grow"></div>
              <button class="btn primary" type="button" :disabled="saveBusy" :data-tip="$t('prompts.overwrite_the_currently_selected_version')" @click="saveDraft">
                {{ $t("prompts.save") }}
              </button>
            </div>
          </div>

          <div
            class="pd-splitter"
            :data-tip="$t('prompts.drag_to_adjust_the_left_and_right_width_double_click_to_reset')"
            @pointerdown="startSplitDrag"
            @dblclick="splitPct = 66"
          ></div>

          <div class="pd-right">
            <div class="pd-right-head">{{ $t("prompts.version_history") }} <span>{{ currentVersions.length }}</span></div>
            <div class="pv-list">
              <div
                v-for="(v, i) in currentVersions"
                :key="`${v.tag}-${v.at}`"
                class="pv-row"
                :class="{ active: i === versionIdx, pinned: v.pinned }"
              >
                <button class="pv-item" type="button" @click="loadVersion(i)">
                  <div class="pv-top">
                    <b>{{ v.tag }}</b>
                    <span>{{ v.title || draft.title || $t("prompts.untitled") }}</span>
                    <em>{{ categoryLabel(v.category || UNCATEGORIZED) }}</em>
                  </div>
                  <div class="pv-snippet">{{ snippetOf(v.body) }}</div>
                  <div class="pv-meta">
                    {{ (v.tags || []).map((t) => `#${t}`).join(" ") }}<span>{{ v.at }}</span>
                  </div>
                </button>
                <button
                  class="pv-pin"
                  :class="{ on: v.pinned }"
                  type="button"
                  :aria-pressed="!!v.pinned"
                  :data-tip="v.pinned ? $t('prompts.unpin_tip') : $t('prompts.pin_tip')"
                  :aria-label="v.pinned ? $t('prompts.unpin') : $t('prompts.pin')"
                  @click="pinVersion(v)"
                >
                  <AppIcon name="pin" :size="12" />
                </button>
              </div>
              <EmptyState v-if="!currentVersions.length" class="empty-tight" :desc="$t('prompts.versions_created_hint')" />
            </div>
          </div>
        </div>
      </aside>
    </Teleport>

    <PromptAssetsDialog :open="assetsDialogOpen" :prompt-id="editId || ''" :tag="currentAssetTag" @close="closeAssetsDialog" />
    <PromptInboxDialog :open="inboxOpen" @close="inboxOpen = false" @imported="onInboxImported" />
    <PromptBatchDialog
      :open="batchOpen"
      :ids="[...selectedIds]"
      :categories="categoryNames"
      @close="batchOpen = false"
      @done="onBatchDone"
    />
  </div>
</template>

<style scoped src="./PromptsView.css"></style>
