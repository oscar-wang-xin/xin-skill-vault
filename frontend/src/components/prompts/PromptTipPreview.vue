<script setup lang="ts">

/**
 * 技巧预览图弹窗。
 *
 * 清单里的 preview 既可能是图片地址，也可能是内联 SVG 源码，
 * 所以按传入的 kind 分别渲染：svg 用 v-html（先过消毒），url 用 <img>。
 */
import { computed, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { safePreviewHtml } from "@/lib/preview-media";
import { useFocusTrap } from "@/composables/useFocusTrap";
import type { PromptTipDTO } from "@/services/vault";

const props = defineProps<{
  tip: PromptTipDTO | null;
  kind: "svg" | "url" | "";
}>();
const emit = defineEmits<{ close: [] }>();

/** 内联 SVG 是远程内容：v-html 只用消毒后的结果（见 lib/preview-media）。 */
const svg = computed(() => (props.kind === "svg" ? safePreviewHtml(props.tip?.preview) : ""));
const url = computed(() => (props.kind === "url" ? (props.tip?.preview || "").trim() : ""));
// svg 消毒后什么都不剩时不弹窗，别给用户一块空白。
const open = computed(() => !!props.tip && (props.kind === "svg" ? svg.value !== "" : props.kind !== ""));
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(open, modalEl);

const close = () => emit("close");

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") close();
};

watch(open, (value) => {
  if (value) window.addEventListener("keydown", onKey);
  else window.removeEventListener("keydown", onKey);
});

/** 点空白处：沿用全局弹窗模式，只有非模态时才关。 */
const onBackdrop = () => {
  if (document.documentElement.dataset.dialogMode !== "backdrop") return;
  close();
};
</script>

<template>
  <Teleport to="body">
    <div v-if="open && tip" class="overlay tip-preview-overlay" @click.self="onBackdrop">
      <div ref="modalEl" tabindex="-1" class="modal tip-preview" role="dialog" aria-modal="true" :aria-label="$t('prompts.preview_aria', { title: tip.title })">
        <header class="tp-head">
          <b>{{ tip.title }}</b>
          <button class="btn sm tp-close" type="button" :data-tip="$t('prompts.close_preview_esc')" @click="close">
            <AppIcon name="x" :size="13" />
            <span>{{ $t("prompts.close") }}</span>
          </button>
        </header>
        <div class="tp-body">
          <div v-if="kind === 'svg'" class="tp-svg" v-html="svg"></div>
          <img v-else :src="url" :alt="$t('prompts.preview_aria', { title: tip.title })" />
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.tip-preview {
  width: min(820px, calc(100vw - 64px));
  max-height: calc(100vh - 96px);
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px 16px;
  overflow: hidden;
}

.tp-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.tp-head b {
  font-size: 13px;
  font-weight: 650;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

/* 关闭按钮给足视觉重量：用户不必去够窗口的 × */
.tp-close {
  flex: none;
  gap: 4px;
}

.tp-body {
  display: grid;
  place-items: center;
  min-height: 0;
  overflow: auto;
  border-radius: 10px;
  background: var(--panel-2);
}

/* 内联 SVG 撑满宽度并保持比例 */
.tp-svg {
  width: 100%;
  line-height: 0;
}

.tp-svg :deep(svg) {
  display: block;
  width: 100%;
  height: auto;
}

.tp-body img {
  display: block;
  max-width: 100%;
  max-height: calc(100vh - 220px);
  object-fit: contain;
}

@media (max-width: 720px) {
  .tip-preview {
    width: calc(100vw - 24px);
    max-height: calc(100vh - 48px);
  }
}
</style>
