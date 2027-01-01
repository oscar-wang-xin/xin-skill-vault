<script setup lang="ts">
/**
 * 效果附件预览弹层：图片放大、视频播放、PDF 内嵌阅读；其他格式给文件卡 + 用系统程序打开。
 * 资源走内嵌资源服务 /__prompt-assets/<id>，不经过 base64 绑定。
 */
import { computed, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { promptAssetURL } from "@/services/vault";
import { formatAssetSize, type PromptAsset } from "@/views/prompts/usePromptAssets";

const props = defineProps<{ asset: PromptAsset | null }>();
const emit = defineEmits<{ close: []; "open-system": [asset: PromptAsset] }>();

const open = computed(() => !!props.asset);
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(open, modalEl);

const src = computed(() => (props.asset ? promptAssetURL(props.asset.id) : ""));
/** 图片原件加载失败（文件被删 / 损坏）：显示占位文案，不再停在破图上。 */
const imgFailed = ref(false);
watch(
  () => props.asset?.id,
  () => {
    imgFailed.value = false;
  },
);

function close(): void {
  emit("close");
}

// 捕获阶段监听 Esc：先于页面（抽屉）的 window keydown 拿到事件并拦下，避免同时关掉抽屉。
const onKey = (e: KeyboardEvent) => {
  if (!open.value || e.key !== "Escape") return;
  e.stopPropagation();
  close();
};

watch(open, (value) => {
  if (value) window.addEventListener("keydown", onKey, true);
  else window.removeEventListener("keydown", onKey, true);
});

/** 点空白处关闭：沿用全局弹窗的 backdrop 模式判断。 */
const onBackdrop = () => {
  if (document.documentElement.dataset.dialogMode !== "backdrop") return;
  close();
};
</script>

<template>
  <Teleport to="body">
    <div v-if="open && asset" class="overlay asset-overlay" @click.self="onBackdrop">
      <div
        ref="modalEl"
        tabindex="-1"
        class="modal asset-modal"
        role="dialog"
        aria-modal="true"
        :aria-label="$t('prompts.asset_preview_title')"
      >
        <header class="asset-head">
          <div class="asset-head-main">
            <h3 :title="asset.fileName">{{ asset.fileName }}</h3>
            <span class="asset-meta">{{ asset.tag }} · {{ formatAssetSize(asset.size) }}</span>
          </div>
          <button
            class="btn sm ghost"
            type="button"
            :data-tip="$t('prompts.asset_close')"
            :aria-label="$t('prompts.asset_close')"
            @click="close"
          >
            <AppIcon name="x" :size="13" />
          </button>
        </header>

        <div class="asset-body" :class="`kind-${asset.kind}`">
          <div class="asset-stage" :class="`kind-${asset.kind}`">
            <template v-if="asset.kind === 'image'">
              <img v-if="!imgFailed" class="asset-img" :src="src" :alt="asset.fileName" @click="close" @error="imgFailed = true" />
              <div v-else class="asset-other">
                <AppIcon name="file" :size="30" />
                <p class="asset-other-name">{{ asset.fileName }}</p>
                <p class="asset-other-hint">{{ $t("prompts.asset_image_broken") }}</p>
              </div>
            </template>
            <video v-else-if="asset.kind === 'video'" class="asset-video" :src="src" controls autoplay playsinline></video>
            <iframe v-else-if="asset.kind === 'pdf'" class="asset-pdf" :src="src" :title="asset.fileName"></iframe>
            <div v-else class="asset-other">
              <AppIcon name="file" :size="30" />
              <p class="asset-other-name">{{ asset.fileName }}</p>
              <p class="asset-other-hint">{{ $t("prompts.asset_other_kind") }}</p>
            </div>
            <!-- 鼠标移到附件上时悬浮显示备注（PDF 内嵌框不吃 hover，备注常驻在底栏） -->
            <div v-if="asset.note && asset.kind !== 'pdf'" class="asset-hover-note">{{ asset.note }}</div>
          </div>
        </div>

        <footer class="asset-foot">
          <p class="asset-note" :class="{ empty: !asset.note }">{{ asset.note || $t("prompts.asset_no_note") }}</p>
          <button class="btn sm" type="button" @click="emit('open-system', asset)">
            <AppIcon name="external" :size="12" /> {{ $t("prompts.asset_open_system") }}
          </button>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.asset-overlay {
  /* 在效果附件弹窗（.overlay 默认 100）之上 */
  z-index: 110;
}

.asset-modal {
  width: min(920px, calc(100vw - 48px));
  max-height: calc(100vh - 48px);
  display: flex;
  flex-direction: column;
  padding: 0;
  overflow: hidden;
}

.asset-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px 10px 16px;
  border-bottom: 1px solid var(--border);
  flex-shrink: 0;
}

.asset-head-main {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.asset-head h3 {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.asset-meta {
  font-size: 11px;
  color: var(--muted-foreground);
  white-space: nowrap;
}

.asset-body {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--muted, rgba(0, 0, 0, 0.03));
  overflow: auto;
}

.asset-img {
  display: block;
  max-width: 100%;
  max-height: 62vh;
  object-fit: contain;
  cursor: zoom-out;
}

.asset-video {
  display: block;
  width: 100%;
  max-height: 62vh;
  background: #000;
}

.asset-pdf {
  width: 100%;
  height: 62vh;
  border: 0;
  background: #fff;
}

.asset-other {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 42px 24px;
  text-align: center;
  color: var(--muted-foreground);
}

.asset-other-name {
  margin: 4px 0 0;
  color: var(--foreground);
  font-weight: 600;
  font-size: 13px;
  word-break: break-all;
}

.asset-other-hint {
  margin: 0;
  font-size: 12px;
}

/* 舞台：包住预览内容，hover 时在底部浮出备注 */
.asset-stage {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  max-width: 100%;
}

.asset-stage.kind-video,
.asset-stage.kind-pdf {
  width: 100%;
}

.asset-hover-note {
  position: absolute;
  left: 50%;
  bottom: 12px;
  transform: translateX(-50%);
  max-width: min(80%, 560px);
  padding: 6px 10px;
  border-radius: 8px;
  background: rgba(20, 22, 27, 0.82);
  color: #fff;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
  text-align: center;
  opacity: 0;
  transition: opacity 0.15s ease;
  pointer-events: none;
  z-index: 1;
}

.asset-stage:hover .asset-hover-note {
  opacity: 1;
}

.asset-foot {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 16px;
  border-top: 1px solid var(--border);
  flex-shrink: 0;
}

.asset-note {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}

.asset-note.empty {
  color: var(--muted-foreground);
}
</style>
