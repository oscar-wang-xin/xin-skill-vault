<script setup lang="ts">
/**
 * 使用帮助：渲染仓库里的 `docs/help.md`。
 *
 * 与 GitHub 上是同一份文件，不在前端另写一套说明——
 * 否则两边必然漂移，改一处忘一处。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { locale, t } from "@/i18n";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { openExternalWithToast } from "@/lib/external-link";
import { HELP_MARKDOWN, helpVersion } from "@/lib/help-doc";
import { renderMarkdown } from "@/lib/markdown";
import { useUiStore } from "@/stores/ui";
import AppIcon from "@/components/AppIcon.vue";
import { APP_META } from "@/lib/app-meta";

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const ui = useUiStore();

const panel = ref<HTMLElement | null>(null);
const bodyEl = ref<HTMLElement | null>(null);
const title = ref("");
const toc = ref<Array<{ id: string; text: string }>>([]);

useFocusTrap(
  computed(() => props.open),
  panel,
);

const html = computed(() => renderMarkdown(HELP_MARKDOWN));

/** 帮助文档写的适用版本与当前程序版本是否一致。 */
const versionGap = computed(() => {
  const documented = helpVersion(HELP_MARKDOWN);
  return documented && documented !== APP_META.version ? documented : "";
});

/**
 * 渲染后给 h2 补锚点并收集目录。
 *
 * marked 不给标题加 id，这里在 DOM 上补，避免为了目录去改共享的渲染器。
 */
const buildToc = async () => {
  await nextTick();
  if (!bodyEl.value) return;
  const heads = Array.from(bodyEl.value.querySelectorAll("h2"));
  const items: Array<{ id: string; text: string }> = [];
  heads.forEach((node, index) => {
    const id = `help-sec-${index}`;
    node.id = id;
    const text = node.textContent?.trim() || "";
    // 「目录」这一节本身不进目录，否则第一项点下去只是回到开头。
    if (text === "目录") return;
    items.push({ id, text });
  });
  toc.value = items;
  const firstTitle = bodyEl.value.querySelector("h1");
  title.value = firstTitle?.textContent?.trim() || t("help.title");
};

const goto = (id: string) => {
  const target = bodyEl.value?.querySelector(`#${id}`);
  target?.scrollIntoView({ block: "start", behavior: "smooth" });
};

/**
 * 正文里的链接分两类：
 * - 站外 http(s) → 用系统浏览器打开（在桌面壳里直接跳会白屏）
 * - 相对路径（如 ../SECURITY.md）→ 软件内没有对应页面，忽略
 *
 * http 会被 service 层的协议校验拦下（只放行 https 与本机 http），
 * 拦下时 toast 里直接给出被拦的地址，用户能复制到浏览器里。
 */
const onBodyClick = (event: MouseEvent) => {
  const anchor = (event.target as HTMLElement | null)?.closest("a");
  if (!anchor) return;
  const href = anchor.getAttribute("href") || "";
  event.preventDefault();
  if (/^https?:\/\//i.test(href)) {
    void openExternalWithToast(href, (text, tone) => ui.toast(text, tone ?? "warn"));
    return;
  }
  if (href.startsWith("#")) {
    const target = bodyEl.value?.querySelector(href);
    target?.scrollIntoView({ block: "start", behavior: "smooth" });
  }
};

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && props.open) {
    event.preventDefault();
    emit("close");
  }
};

watch(
  () => props.open,
  (open) => {
    if (open) {
      bodyEl.value?.scrollTo?.({ top: 0 });
      void buildToc();
    }
  },
  { immediate: true },
);

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay help-overlay" @click.self="emit('close')">
      <div
        ref="panel"
        class="modal help-modal"
        role="dialog"
        aria-modal="true"
        tabindex="-1"
        :aria-label="$t('help.title')"
      >
        <div class="modal-head help-head">
          <div class="help-head-main">
            <AppIcon name="file" :size="15" />
            <b>{{ $t("help.title") }}</b>
            <span class="badge outline">v{{ APP_META.version }}</span>
            <span v-if="versionGap" class="badge warn" :data-tip="$t('help.version_gap_tip', { version: versionGap })">
              {{ $t("help.version_gap", { version: versionGap }) }}
            </span>
          </div>
          <button class="btn sm icon-only" type="button" :aria-label="$t('ui.close')" @click="emit('close')">
            <AppIcon name="x" :size="13" />
          </button>
        </div>

        <div class="help-body">
          <nav class="help-toc" :aria-label="$t('help.toc')">
            <button
              v-for="item in toc"
              :key="item.id"
              class="help-toc-item"
              type="button"
              @click="goto(item.id)"
            >
              {{ item.text }}
            </button>
          </nav>

          <div ref="bodyEl" class="help-content markdown" @click="onBodyClick">
            <div v-if="locale === 'en'" class="badge warn help-lang-notice">{{ $t("help.lang_notice") }}</div>
            <!-- eslint-disable-next-line vue/no-v-html -->
            <div v-html="html"></div>
          </div>
        </div>

        <div class="modal-foot help-foot">
          <span class="muted">{{ $t("help.footer_hint") }}</span>
          <div class="grow"></div>
          <button class="btn sm primary" type="button" @click="emit('close')">{{ $t("ui.close") }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.help-modal {
  width: min(1040px, 93vw);
  height: min(86vh, 900px);
  display: flex;
  flex-direction: column;
}

.help-head {
  flex: none;
  /* .modal-head 默认让按钮靠 .icon-btn 的 margin-left 推右，
     这里用空间分配更稳，免得结构一变就挤到标题旁边。 */
  justify-content: space-between;
  align-items: center;
}

.help-head-main {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.help-body {
  flex: 1;
  display: grid;
  grid-template-columns: 208px minmax(0, 1fr);
  min-height: 0;
}

.help-toc {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 12px 10px 16px 4px;
  border-right: 1px solid var(--border-soft);
  overflow: auto;
}

.help-toc-item {
  padding: 4px 8px;
  border-radius: 6px;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--text-3);
  text-align: left;
}

.help-toc-item:hover {
  background: var(--panel-2);
  color: var(--accent);
}

.help-content {
  padding: 14px 20px 24px;
  overflow: auto;
  min-width: 0;
}

.help-lang-notice {
  display: block;
  margin-bottom: 14px;
}

.help-content :deep(h1) {
  font-size: 17px;
  margin: 0 0 10px;
}

.help-content :deep(h2) {
  font-size: 14px;
  margin: 22px 0 8px;
  padding-bottom: 5px;
  border-bottom: 1px solid var(--border-soft);
  scroll-margin-top: 8px;
}

.help-content :deep(h3) {
  font-size: 12.5px;
  margin: 14px 0 6px;
}

.help-content :deep(p),
.help-content :deep(li) {
  font-size: 12px;
  line-height: 1.75;
  color: var(--text-2);
}

.help-content :deep(ul),
.help-content :deep(ol) {
  padding-left: 20px;
  margin: 6px 0 10px;
}

.help-content :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 8px 0 14px;
  font-size: 11.5px;
}

.help-content :deep(th),
.help-content :deep(td) {
  border: 1px solid var(--border-soft);
  padding: 5px 8px;
  text-align: left;
  vertical-align: top;
}

.help-content :deep(th) {
  background: var(--panel-2);
  font-weight: 600;
}

.help-content :deep(code) {
  font-family: var(--mono);
  font-size: 11px;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--panel-3);
}

.help-content :deep(pre) {
  padding: 9px 11px;
  border-radius: 8px;
  background: var(--panel-3);
  overflow: auto;
  margin: 8px 0 12px;
}

.help-content :deep(pre code) {
  padding: 0;
  background: none;
}

.help-content :deep(blockquote) {
  margin: 8px 0 12px;
  padding: 7px 11px;
  border-left: 3px solid var(--accent);
  background: var(--accent-soft);
  border-radius: 0 6px 6px 0;
}

.help-content :deep(blockquote p) {
  margin: 0;
  color: var(--text-2);
}

.help-content :deep(a) {
  color: var(--accent);
  text-decoration: none;
}

.help-content :deep(a:hover) {
  text-decoration: underline;
}

.help-content :deep(hr) {
  border: none;
  border-top: 1px solid var(--border-soft);
  margin: 16px 0;
}

.help-foot {
  flex: none;
}

.help-foot .muted {
  font-size: 10.5px;
}

@media (max-width: 720px) {
  .help-body {
    grid-template-columns: minmax(0, 1fr);
  }

  .help-toc {
    display: none;
  }
}
</style>
