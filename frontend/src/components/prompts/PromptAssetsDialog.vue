<script setup lang="ts">
/**
 * 效果附件弹窗：上部是上传区（把文件拖进来 / Ctrl+V 粘贴截图 / 点击选择文件），
 * 下部是已添加的附件列表与备注。
 *
 * 附件按版本挂在提示词上；预览复用 PromptAssetPreview（图片放大 / 视频 / PDF）。
 */
import { computed, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import PromptAssetPreview from "@/components/prompts/PromptAssetPreview.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { formatAssetSize, MAX_PROMPT_ASSETS, usePromptAssets } from "@/views/prompts/usePromptAssets";

const props = defineProps<{ open: boolean; promptId: string; tag: string }>();
const emit = defineEmits<{ close: [] }>();

const {
  assets,
  previewAsset,
  uploading,
  loadAssets,
  reset,
  handlePaste,
  handleDrop,
  pickFiles,
  removeAsset,
  saveNote,
  openPreview,
  closePreview,
  openWithSystem,
  assetURL,
  assetThumbURL,
} = usePromptAssets();

/** 这个弹窗只显示当前版本的附件。 */
const tagAssets = computed(() => assets.value.filter((a) => a.tag === props.tag));
const dragOver = ref(false);
/** 数量上限（与后端一致，模板里展示用）。 */
const maxAssets = MAX_PROMPT_ASSETS;

/** 缩略图加载失败时退回原件（缩略图文件被删 / 损坏时列表里不出现破图）。 */
function onThumbError(e: Event): void {
  const el = e.target as HTMLImageElement | null;
  if (!el || el.dataset.fallback === "1") return;
  const a = assets.value.find((x) => x.id === el.dataset.assetId);
  if (!a) return;
  el.dataset.fallback = "1";
  el.src = assetURL(a);
}

const modalEl = ref<HTMLElement | null>(null);
const openRef = computed(() => props.open);
useFocusTrap(openRef, modalEl);

watch(
  () => [props.open, props.promptId] as const,
  ([isOpen, id]) => {
    if (isOpen && id) void loadAssets(id);
    if (!isOpen) reset();
  },
);

function close(): void {
  emit("close");
}

function onDrop(e: DragEvent): void {
  dragOver.value = false;
  handleDrop(e, props.promptId, props.tag);
}

/** 点空白处关闭：沿用全局弹窗的 backdrop 模式判断。 */
const onBackdrop = () => {
  if (document.documentElement.dataset.dialogMode !== "backdrop") return;
  close();
};

// 捕获阶段监听：Esc 先交给上层预览弹层处理（它自己关），否则关弹窗、不落到页面。
const onKey = (e: KeyboardEvent) => {
  if (!props.open || e.key !== "Escape") return;
  if (previewAsset.value) return;
  e.stopPropagation();
  close();
};

/** 弹窗开着时，Ctrl+V 粘贴截图直接加为当前版本的效果附件。 */
const onWindowPaste = (e: ClipboardEvent) => {
  if (!props.open || previewAsset.value) return;
  handlePaste(e, props.promptId, props.tag);
};

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      window.addEventListener("keydown", onKey, true);
      window.addEventListener("paste", onWindowPaste, true);
    } else {
      window.removeEventListener("keydown", onKey, true);
      window.removeEventListener("paste", onWindowPaste, true);
      dragOver.value = false;
    }
  },
);
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay pa-dialog-overlay" @click.self="onBackdrop">
      <div
        ref="modalEl"
        tabindex="-1"
        class="modal pa-dialog"
        role="dialog"
        aria-modal="true"
        :aria-label="$t('prompts.asset_dialog_title')"
      >
        <header class="pa-dialog-head">
          <h3>{{ $t("prompts.asset_dialog_title") }}</h3>
          <span class="pa-dialog-sub">{{ tag }} · {{ tagAssets.length }}/{{ maxAssets }}</span>
          <button
            class="btn sm ghost pa-dialog-close"
            type="button"
            :aria-label="$t('prompts.asset_close')"
            :data-tip="$t('prompts.asset_close')"
            @click="close"
          >
            <AppIcon name="x" :size="13" />
          </button>
        </header>

        <div class="pa-dialog-body">
          <!-- 上部：上传区（拖文件 / 粘贴截图 / 点击选择） -->
          <button
            class="pa-drop"
            :class="{ over: dragOver }"
            type="button"
            :disabled="uploading"
            @click="pickFiles(promptId, tag)"
            @dragover.prevent="dragOver = true"
            @dragleave.prevent="dragOver = false"
            @drop.prevent="onDrop"
          >
            <AppIcon name="upload" :size="20" />
            <span class="pa-drop-title">{{
              uploading ? $t("prompts.asset_uploading") : dragOver ? $t("prompts.asset_drop_here") : $t("prompts.asset_drop_title")
            }}</span>
            <span class="pa-drop-hint">{{ $t("prompts.asset_drop_paste") }}</span>
          </button>

          <!-- 下部：已添加的附件 + 备注 -->
          <div class="pa-list">
            <p v-if="!tagAssets.length" class="pa-list-empty">{{ $t("prompts.asset_list_empty") }}</p>
            <div v-for="a in tagAssets" :key="a.id" class="pa-row">
              <button
                class="pa-row-thumb"
                type="button"
                :data-tip="$t('prompts.asset_preview_aria', { name: a.fileName })"
                :aria-label="$t('prompts.asset_preview_aria', { name: a.fileName })"
                @click="openPreview(a)"
              >
                <img
                  v-if="a.kind === 'image' && a.hasThumb"
                  :src="assetThumbURL(a)"
                  :alt="a.fileName"
                  :data-asset-id="a.id"
                  loading="lazy"
                  @error="onThumbError"
                />
                <img v-else-if="a.kind === 'image'" :src="assetURL(a)" :alt="a.fileName" loading="lazy" />
                <AppIcon v-else-if="a.kind === 'video'" name="play" :size="16" />
                <span v-else-if="a.kind === 'pdf'" class="pa-pdf">PDF</span>
                <AppIcon v-else name="file" :size="16" />
              </button>
              <div class="pa-row-main">
                <div class="pa-row-top">
                  <span class="pa-row-name" :title="a.fileName">{{ a.fileName }}</span>
                  <span class="pa-row-size">{{ formatAssetSize(a.size) }}</span>
                </div>
                <input
                  class="input pa-note"
                  type="text"
                  :value="a.note"
                  :placeholder="$t('prompts.asset_note_placeholder')"
                  :aria-label="$t('prompts.asset_note_placeholder')"
                  @change="saveNote(a, ($event.target as HTMLInputElement).value)"
                />
              </div>
              <div class="pa-row-ops">
                <button
                  class="icon-btn"
                  type="button"
                  :data-tip="$t('prompts.asset_open_system')"
                  :aria-label="$t('prompts.asset_open_system')"
                  @click="openWithSystem(a)"
                >
                  <AppIcon name="external" :size="13" />
                </button>
                <button
                  class="icon-btn pa-del"
                  type="button"
                  :data-tip="$t('prompts.asset_delete_title')"
                  :aria-label="$t('prompts.asset_delete_aria', { name: a.fileName })"
                  @click="removeAsset(a)"
                >
                  <AppIcon name="trash" :size="13" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
  <PromptAssetPreview :asset="previewAsset" @close="closePreview" @open-system="openWithSystem" />
</template>

<style scoped>
/* 弹层阶梯：抽屉 61 < 附件弹窗 90 < 全局确认框 100 < 附件预览 110 */
.pa-dialog-overlay {
  z-index: 90;
}

.pa-dialog {
  width: min(680px, calc(100vw - 48px));
  max-height: min(84vh, 720px);
  display: flex;
  flex-direction: column;
  padding: 0;
  overflow: hidden;
}

.pa-dialog-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 12px 12px 16px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.pa-dialog-head h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
}

.pa-dialog-sub {
  font-size: 11px;
  color: var(--text-3);
}

.pa-dialog-close {
  margin-left: auto;
}

.pa-dialog-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 14px 16px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.pa-drop {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 26px 16px;
  border: 1.5px dashed var(--border-strong, var(--border));
  border-radius: 12px;
  background: transparent;
  color: var(--text-2);
  cursor: pointer;
  transition: border-color var(--dur) var(--ease), background var(--dur) var(--ease), color var(--dur) var(--ease);
}

.pa-drop:hover,
.pa-drop.over {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent);
}

.pa-drop:disabled {
  cursor: progress;
  opacity: 0.75;
}

.pa-drop-title {
  font-size: 13px;
  font-weight: 600;
}

.pa-drop-hint {
  font-size: 11.5px;
  color: var(--text-3);
}

.pa-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.pa-list-empty {
  margin: 0;
  padding: 14px 0 4px;
  text-align: center;
  font-size: 12px;
  color: var(--text-3);
}

.pa-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
}

.pa-row-thumb {
  flex: none;
  width: 56px;
  height: 56px;
  padding: 0;
  border: 0;
  border-radius: 8px;
  overflow: hidden;
  background: var(--accent-soft);
  color: var(--accent);
  display: grid;
  place-items: center;
  cursor: zoom-in;
}

.pa-row-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.pa-pdf {
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.pa-row-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.pa-row-top {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.pa-row-name {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  font-weight: 550;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pa-row-size {
  flex: none;
  font-size: 10.5px;
  color: var(--text-3);
}

.pa-note {
  height: 28px;
  font-size: 12px;
}

.pa-row-ops {
  flex: none;
  display: flex;
  gap: 4px;
}

.pa-del:hover {
  color: var(--danger);
  background: var(--danger-soft);
}
</style>
