<script setup lang="ts">

/**
 * 技巧明细弹窗：与卡片同一套信息，用更大的窗口展示。
 *
 * 复用全局弹窗模式（模态 / 点空白关闭），Esc 关闭，预览图单独放大。
 */
import { computed, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { renderMarkdown } from "@/lib/markdown";
import { onMarkdownLinkClick } from "@/lib/markdown-links";
import { useUiStore } from "@/stores/ui";
import { previewKind, safePreviewHtml } from "@/lib/preview-media";
import { useFocusTrap } from "@/composables/useFocusTrap";
import type { PromptTipDTO } from "@/services/vault";

const props = defineProps<{ tip: PromptTipDTO | null }>();
const emit = defineEmits<{ close: []; copy: [tip: PromptTipDTO]; add: [tip: PromptTipDTO] }>();

const ui = useUiStore();

/** 远程正文里的链接：拦下默认导航，https 交给系统浏览器。 */
const onMdLinkClick = (event: MouseEvent) => {
  onMarkdownLinkClick(event, { toast: (text, tone) => ui.toast(text, tone ?? "warn") });
};

const zoomed = ref(false);

const open = computed(() => !!props.tip);
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(open, modalEl);
const added = computed(() => !!props.tip?.addedId);
const body = computed(() => renderMarkdown(props.tip?.content || ""));

/** 没有可显示的预览图时，明细里不出现预览栏目。 */
const previewType = computed(() => previewKind(props.tip?.preview));
/**
 * 内联 SVG 来自远程清单，v-html 前必须消毒（见 preview-media）。
 * 消毒后一点图形都不剩时不显示预览入口，避免点开一块空白。
 */
const previewHtml = computed(() => safePreviewHtml(props.tip?.preview));
const hasPreview = computed(() => (previewType.value === "svg" ? previewHtml.value !== "" : previewType.value !== ""));

function formatDate(raw?: string): string {
  if (!raw) return "";
  const match = raw.match(/^(\d{4})-(\d{2})-(\d{2})/);
  if (match) return `${match[1]}-${match[2]}-${match[3]}`;
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}`;
}

const close = () => {
  zoomed.value = false;
  emit("close");
};

const onKey = (e: KeyboardEvent) => {
  if (!open.value) return;
  if (e.key === "Escape") {
    if (zoomed.value) zoomed.value = false;
    else close();
  }
};

watch(open, (value) => {
  if (value) window.addEventListener("keydown", onKey);
  else window.removeEventListener("keydown", onKey);
});

/** 点空白处：沿用全局弹窗模式，只有非模态时才关。 */
const onBackdrop = () => {
  const mode = document.documentElement.dataset.dialogMode;
  if (mode !== "backdrop") return;
  close();
};
</script>

<template>
  <Teleport to="body">
    <div v-if="open && tip" class="overlay tip-overlay" @click.self="onBackdrop">
      <div ref="modalEl" tabindex="-1" class="modal tip-modal" role="dialog" aria-modal="true" :aria-label="$t('prompts.tip_modal_aria', { title: tip.title })">
        <header class="tip-head">
          <div class="tip-head-main">
            <span class="tip-ico"><AppIcon name="sparkles" :size="15" /></span>
            <h3 :title="tip.title">{{ tip.title }}</h3>
          </div>
          <button class="btn sm ghost tip-close" type="button" :data-tip="$t('prompts.close_esc')"
          :aria-label="$t('prompts.close_esc')" @click="close">
            <AppIcon name="x" :size="13" />
          </button>
        </header>

        <div class="tip-meta">
          <span v-if="tip.category" class="tip-cat">{{ tip.category }}</span>
          <span v-if="formatDate(tip.createdAt)" class="tip-date">{{ $t("prompts.tip_created", { date: formatDate(tip.createdAt) }) }}</span>
          <span v-if="tip.source" class="tip-date">{{ $t("prompts.tip_source", { source: tip.source }) }}</span>
        </div>

        <section class="tip-section">
          <span class="tip-label">{{ $t("prompts.prompts") }}</span>
          <div class="tip-body" v-html="body" @click="onMdLinkClick"></div>
        </section>

        <section v-if="tip.summary" class="tip-section">
          <span class="tip-label">{{ $t("prompts.description") }}</span>
          <p class="tip-summary">{{ tip.summary }}</p>
        </section>

        <section v-if="hasPreview" class="tip-section">
          <span class="tip-label">{{ $t("prompts.preview_image") }}</span>
          <button class="tip-thumb" type="button" :data-tip="$t('prompts.click_to_enlarge')"
          :aria-label="$t('prompts.click_to_enlarge')" @click="zoomed = true">
            <div v-if="previewHtml" class="tip-thumb-svg" v-html="previewHtml"></div>
            <img v-else :src="tip.preview" :alt="$t('prompts.preview_alt', { title: tip.title })" />
          </button>
        </section>

        <!-- 与卡片保持同一顺序与样式：预览图标靠左，加入我的无重点色，复制提示词最右且为重点色 -->
        <footer class="tip-actions">
          <button
            v-if="hasPreview"
            class="tip-preview-btn"
            type="button"
            :data-tip="$t('prompts.view_preview_image')"
            @click="zoomed = true"
          >
            <AppIcon name="eye" :size="13" />
            <span>{{ $t("prompts.preview_image") }}</span>
          </button>
          <span v-else class="tip-foot-spacer"></span>

          <div class="tip-foot-actions">
            <button v-if="added" class="btn sm" type="button" disabled :data-tip="$t('prompts.this_tip_is_already_in_mine')">
              <AppIcon name="check" :size="12" /> {{ $t("prompts.added") }}
            </button>
            <button v-else class="btn sm" type="button" @click="emit('add', tip)">
              <AppIcon name="plus" :size="12" /> {{ $t("prompts.add_to_mine") }}
            </button>
            <button class="btn sm primary" type="button" @click="emit('copy', tip)">
              <AppIcon name="copy" :size="12" /> {{ $t("prompts.copy_prompt") }}
            </button>
          </div>
        </footer>
      </div>

      <!-- 预览图放大：只覆盖弹窗区域，不挡窗口关闭按钮 -->
      <div v-if="zoomed" class="tip-zoom" @click="zoomed = false">
        <div class="tip-zoom-bar">
          <span class="tip-zoom-hint">{{ $t("prompts.click_outside_the_image_to_close") }}</span>
          <button class="tip-zoom-close" type="button" :data-tip="$t('prompts.close_preview_esc')" @click.stop="zoomed = false">
            <AppIcon name="x" :size="13" />
            <span>{{ $t("prompts.close") }}</span>
          </button>
        </div>
        <div class="tip-zoom-body" @click.stop>
          <div v-if="previewHtml" class="tip-zoom-svg" v-html="previewHtml"></div>
          <img v-else :src="tip.preview" :alt="$t('prompts.preview_alt_zoom', { title: tip.title })" />
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.tip-modal {
  /* 定位上下文：放大层只覆盖弹窗，不会压住窗口右上角的关闭按钮 */
  position: relative;
  width: min(760px, calc(100vw - 64px));
  max-height: calc(100vh - 96px);
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px 14px;
  overflow: hidden;
}

.tip-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.tip-head-main {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  min-width: 0;
}

.tip-ico {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex: none;
  border-radius: 8px;
  color: var(--accent);
  background: var(--accent-soft);
}

.tip-head h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 650;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.tip-close {
  flex: none;
}

.tip-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.tip-cat {
  padding: 1px 8px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 650;
  color: #fff;
  background: var(--accent);
}

.tip-date {
  font-size: 10.5px;
  color: var(--text-4);
}

.tip-section {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-height: 0;
}

.tip-label {
  font-size: 10.5px;
  font-weight: 650;
  color: var(--text-3);
  letter-spacing: 0.02em;
}

/* 完整提示词固定高度，超出滚动，避免长文把弹窗撑爆 */
.tip-body {
  height: clamp(160px, 34vh, 320px);
  overflow: auto;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel-2);
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-2);
  word-break: break-word;
}

.tip-body :deep(p) {
  margin: 0 0 8px;
}

.tip-body :deep(p:last-child) {
  margin-bottom: 0;
}

.tip-body :deep(pre) {
  overflow-x: auto;
  padding: 9px;
  border-radius: 7px;
  background: var(--panel);
}

.tip-summary {
  margin: 0;
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-2);
  max-height: 120px;
  overflow: auto;
}

.tip-thumb {
  padding: 0;
  border: 1px solid var(--border);
  border-radius: 9px;
  overflow: hidden;
  background: var(--panel-2);
  cursor: zoom-in;
  max-width: 100%;
}

.tip-thumb img {
  display: block;
  max-width: 100%;
  max-height: 200px;
  object-fit: contain;
}

/* 内联 SVG 预览在弹窗里也按宽度自适应 */
.tip-thumb-svg {
  width: 100%;
  line-height: 0;
}

.tip-thumb-svg :deep(svg) {
  display: block;
  width: 100%;
  height: auto;
  max-height: 200px;
}

/* 与卡片一致：预览图标靠左，按钮组靠右 */
.tip-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--border-soft);
  margin-top: 2px;
}

.tip-foot-spacer {
  flex: 1 1 auto;
}

.tip-foot-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.tip-preview-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel-2);
  color: var(--text-3);
  font-size: 10.5px;
  font-weight: 550;
  line-height: 1.5;
  cursor: pointer;
  flex: none;
  transition: border-color 140ms ease, color 140ms ease, background 140ms ease;
}

.tip-preview-btn:hover {
  border-color: var(--border-strong);
  color: var(--text-2);
  background: var(--panel);
}

/* 放大预览：只覆盖弹窗区域（absolute 相对 .tip-modal）。
   顶部留一条操作栏放关闭按钮，避免用户去够窗口的 ×。 */
.tip-zoom {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  background: rgb(8 10 14 / 82%);
  border-radius: inherit;
  z-index: 2;
  cursor: zoom-out;
}

.tip-zoom-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex: none;
  padding: 10px 12px;
}

.tip-zoom-hint {
  font-size: 10.5px;
  color: rgb(255 255 255 / 62%);
}

.tip-zoom-close {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 11px;
  border: 1px solid rgb(255 255 255 / 22%);
  border-radius: 8px;
  background: rgb(255 255 255 / 12%);
  color: #fff;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.5;
  cursor: pointer;
  transition: background 140ms ease, border-color 140ms ease;
}

.tip-zoom-close:hover {
  background: rgb(255 255 255 / 22%);
  border-color: rgb(255 255 255 / 38%);
}

/* 图片区自己吃掉点击，避免点图就关 */
.tip-zoom-body {
  display: grid;
  place-items: center;
  flex: 1 1 auto;
  min-height: 0;
  padding: 0 24px 24px;
  cursor: default;
}

.tip-zoom img {
  max-width: 100%;
  max-height: 100%;
  border-radius: 10px;
  box-shadow: 0 18px 48px rgb(0 0 0 / 45%);
}

.tip-zoom-svg {
  width: min(1100px, 92vw);
  line-height: 0;
  border-radius: 10px;
  overflow: hidden;
  box-shadow: 0 18px 48px rgb(0 0 0 / 45%);
}

.tip-zoom-svg :deep(svg) {
  display: block;
  width: 100%;
  height: auto;
}

@media (max-width: 720px) {
  .tip-modal {
    width: calc(100vw - 24px);
    max-height: calc(100vh - 48px);
    padding: 13px 14px 12px;
  }
}
</style>
