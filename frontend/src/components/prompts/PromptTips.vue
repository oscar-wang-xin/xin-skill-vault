<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 提示词页的「技巧」页签：展示远程技巧清单。
 *
 * 每次进入页面或点「获取更新」都重新下载，缓存只在下载失败时兜底。
 * 点「加入我的」把该条技巧写成一条提示词；分类不存在时后端会自动创建。
 * 点卡片本身打开明细弹窗，展示完整提示词与预览图。
 */
import { computed, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import CategoryTabs from "@/components/CategoryTabs.vue";
import CardGridSkeleton from "@/components/CardGridSkeleton.vue";
import EmptyState from "@/components/EmptyState.vue";
import FeedToolbar from "@/components/FeedToolbar.vue";
import PromptTipModal from "@/components/prompts/PromptTipModal.vue";
import PromptTipPreview from "@/components/prompts/PromptTipPreview.vue";
import { ALL_TAB, UNCATEGORIZED } from "@/lib/categories";
import { DEFAULT_FEED_SORT, feedMatches, sortFeed, type FeedSort } from "@/lib/feed-sort";
import { renderMarkdown } from "@/lib/markdown";
import { onMarkdownLinkClick } from "@/lib/markdown-links";
import { hasPreview, previewKind, safePreviewHtml } from "@/lib/preview-media";
import { addPromptTip, getPromptTips, serviceErrorText } from "@/services/vault";
import type { PromptTipDTO, PromptTipFeedDTO } from "@/services/vault";
import { useUiStore } from "@/stores/ui";

/** 加入成功后通知父页面刷新「我的」列表与分类。 */
const props = defineProps<{ onAdded?: () => void }>();
const { onAdded } = props;

const ui = useUiStore();

/** 远程正文里的链接：拦下默认导航（不然整个 webview 会被导航走），https 交给系统浏览器。 */
const onMdLinkClick = (event: MouseEvent) => {
  onMarkdownLinkClick(event, { toast: (text, tone) => ui.toast(text, tone ?? "warn") });
};

const feed = ref<PromptTipFeedDTO | null>(null);
const loading = ref(false);
const error = ref("");
const adding = ref("");
const loaded = ref(false);
const detail = ref<PromptTipDTO | null>(null);

const tips = computed(() => feed.value?.tips ?? []);
const updatedAt = computed(() => formatDate(feed.value?.updatedAt));

const activeCategory = ref<string>(ALL_TAB);
/** 工具栏：搜索关键词与排序方式。 */
const query = ref("");
const sort = ref<FeedSort>(DEFAULT_FEED_SORT);

/** 交给 CategoryTabs 的原始分类名，分组与计数由组件内部完成。 */
const categoryNames = computed(() => tips.value.map((tip) => tip.category || ""));

/** 清单刷新后若选中的分类已不存在，自动回到「全部」。 */
const ensureActiveCategory = () => {
  if (activeCategory.value === ALL_TAB) return;
  const exists = categoryNames.value.some((name) => ((name || "").trim() || UNCATEGORIZED) === activeCategory.value);
  if (!exists) activeCategory.value = ALL_TAB;
};

/** 当前页签下的技巧：分类 → 关键词 → 排序。 */
const visibleTips = computed(() => {
  const inCategory =
    activeCategory.value === ALL_TAB
      ? tips.value
      : tips.value.filter((tip) => ((tip.category || "").trim() || UNCATEGORIZED) === activeCategory.value);
  const matched = inCategory.filter((tip) =>
    feedMatches(query.value, [tip.title, tip.summary, tip.content, tip.category, tip.source]),
  );
  return sortFeed(matched, sort.value, (tip) => ({
    created: tip.createdAt || "",
    name: tip.title || "",
  }));
});

/** 有搜索词时显示「命中 / 总数」，让用户知道过滤掉了多少；单位写在模板里，随片段规则翻译。 */
const countLabel = computed(() =>
  query.value.trim()
    ? `${visibleTips.value.length} / ${tips.value.length}`
    : `${tips.value.length}`,
);

const selectCategory = (name: string) => {
  activeCategory.value = name;
};

function formatDate(raw?: string): string {
  if (!raw) return "";
  // 清单可能写 "2026-12-05 21:37:32"，也可能是 ISO；能直接解析就用原值里的日期部分。
  const match = raw.match(/^(\d{4})-(\d{2})-(\d{2})/);
  if (match) return `${match[1]}-${match[2]}-${match[3]}`;
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}`;
}

/** 「我的」里已有该条目标记为已加入。 */
const isAdded = (tip: PromptTipDTO): boolean => !!tip.addedId;

const load = async (refresh = false) => {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  const result = await getPromptTips(refresh);
  loading.value = false;
  loaded.value = true;
  if (!result) {
    error.value = serviceErrorText(t("prompts.failed_to_read_the_tips_feed"));
    return;
  }
  feed.value = result;
  if (result.error) error.value = result.error;
  ensureActiveCategory();
};

const add = async (tip: PromptTipDTO) => {
  if (isAdded(tip)) return;
  adding.value = tip.id;
  const result = await addPromptTip({
    title: tip.title,
    content: tip.content,
    category: tip.category,
    sourceTipId: tip.id,
  });
  adding.value = "";
  if (!result) {
    ui.toast(t("prompts.add_failed", { error: serviceErrorText(t("prompts.please_try_again_later")) }), "warn");
    return;
  }
  ui.toast(t("prompts.added_to_category", { category: tip.category || t("prompts.uncategorized"), title: tip.title }), "ok");
  // 就地更新标记，不必整份重新下载。
  const current = feed.value;
  if (current) {
    current.tips = (current.tips ?? []).map((t) => (t.id === tip.id ? { ...t, addedId: result.id } : t));
  }
  // 弹窗开着时同步标记，避免弹窗里还显示「加入我的」
  if (detail.value?.id === tip.id) {
    detail.value = { ...detail.value, addedId: result.id };
  }
  onAdded?.();
};

/** 复制提示词正文到剪贴板。 */
const copy = async (tip: PromptTipDTO) => {
  try {
    await navigator.clipboard.writeText(tip.content);
    ui.toast(t("prompts.prompt_copied_to_the_clipboard"), "ok");
  } catch {
    ui.toast(t("prompts.copy_failed_select_the_text_manually"), "warn");
  }
};

/** 卡片上的提示词区域是固定高度，超出部分滚动。 */
const promptPreview = (tip: PromptTipDTO): string => renderMarkdown(tip.content || "");

/**
 * 没有可显示的预览图时，卡片上不出现预览入口。
 *
 * 内联 SVG 要看消毒后的结果：整段只剩 `<svg onload=…>` 这种没有图形的，
 * 和图片地址一样按「没有预览」处理。清单变了才重算一次，不在模板里逐条消毒。
 */
const previewable = computed(() => {
  const map = new Map<string, boolean>();
  for (const tip of tips.value) {
    map.set(
      tip.id,
      previewKind(tip.preview) === "svg" ? safePreviewHtml(tip.preview) !== "" : hasPreview(tip.preview),
    );
  }
  return map;
});
const canPreview = (tip: PromptTipDTO): boolean => previewable.value.get(tip.id) ?? false;

/** 预览图在弹窗里单独打开，避免卡片被大图撑开。 */
const previewTip = ref<PromptTipDTO | null>(null);
const openPreview = (tip: PromptTipDTO) => {
  previewTip.value = tip;
};
const closePreview = () => {
  previewTip.value = null;
};

const openDetail = (tip: PromptTipDTO) => {
  detail.value = tip;
};
const closeDetail = () => {
  detail.value = null;
};

onMounted(() => {
  void load();
});

defineExpose({ load, loading });
</script>

<template>
  <div class="ptips">
    <div class="ptips-head">
      <div class="ptips-meta">
        <span v-if="tips.length" class="ptips-chip">{{ $t("prompts.tips_count", { count: countLabel }) }}</span>
        <span v-if="updatedAt" class="ptips-sub" :data-tip="$t('prompts.when_the_feed_itself_was_updated')">{{ $t("prompts.updated_at", { time: updatedAt }) }}</span>
        <span v-if="error" class="ptips-chip warn" :data-tip="$t('prompts.download_failed_showing_the_last_cached_copy')">{{ $t("prompts.offline_show_last_cache") }}</span>
      </div>
      <FeedToolbar v-model:query="query" v-model:sort="sort" :placeholder="$t('prompts.search_tips_by_title_or_content')" />
      <button class="btn sm primary ptips-refresh" type="button" :disabled="loading" :data-tip="$t('prompts.download_the_tips_feed_again')" @click="load(true)">
        <span :class="loading ? 'spin' : ''"><AppIcon name="refresh" :size="12" /></span>
        <span class="btn-label">{{ loading ? $t("prompts.fetching") : $t("prompts.fetch_updates") }}</span>
      </button>
    </div>

    <p v-if="error" class="ptips-error">{{ error }}</p>

    <!-- 首次拉清单时正文是空的，先用骨架撑住版面，避免一片白 -->
    <CardGridSkeleton
      v-if="loading && !loaded"
      :count="6"
      :label="$t('prompts.loading_tips')"
    />

    <EmptyState
      v-else-if="loaded && !tips.length && !error"
      icon="sparkles"
      :title="$t('prompts.no_tips_yet')"
      :desc="$t('prompts.feed_missing')"
    />

    <template v-else>
      <!-- 分类页签：与资源推荐页共用同一个组件，样式和交互保持完全一致 -->
      <CategoryTabs
        :categories="categoryNames"
        :active="activeCategory"
        @select="selectCategory"
      />

      <div class="ptips-grid">
        <EmptyState
          v-if="!visibleTips.length"
          class="ptips-empty"
          icon="search"
          :title="$t('prompts.no_matching_tips')"
          :desc="$t('prompts.search_empty')"
        />
        <article
          v-for="tip in visibleTips"
          :key="tip.id"
          class="ptips-card"
          role="button"
          tabindex="0"
          :aria-label="$t('prompts.view_tip_aria', { title: tip.title })"
          @click="openDetail(tip)"
          @keydown.enter.prevent="openDetail(tip)"
          @keydown.space.prevent="openDetail(tip)"
        >
          <!-- 1. 题目 -->
          <header class="ptips-title-row">
            <span class="ptips-ico"><AppIcon name="sparkles" :size="14" /></span>
            <b :title="tip.title">{{ tip.title }}</b>
          </header>

          <!-- 2. 分类与时间 -->
          <div class="ptips-meta-row">
            <span v-if="tip.category" class="ptips-cat">{{ tip.category }}</span>
            <span v-if="formatDate(tip.createdAt)" class="ptips-date">{{ formatDate(tip.createdAt) }}</span>
          </div>

          <!-- 3. 固定高度的提示词正文 -->
          <div class="ptips-prompt" v-html="promptPreview(tip)" @click="onMdLinkClick"></div>

          <!-- 4. 介绍说明：固定高度、宽松行距，不与提示词挤压 -->
          <p class="ptips-summary" :class="{ empty: !tip.summary }">{{ tip.summary || $t("prompts.no_summary") }}</p>

          <!-- 5. 操作栏：预览图标靠左，按钮靠右 -->
          <footer class="ptips-card-foot" @click.stop>
            <button
              v-if="canPreview(tip)"
              class="ptips-preview-btn"
              type="button"
              :data-tip="$t('prompts.view_preview_image')"
              :aria-label="$t('prompts.view_preview_aria', { title: tip.title })"
              @click="openPreview(tip)"
            >
              <AppIcon name="eye" :size="13" />
              <span>{{ $t("prompts.preview_image") }}</span>
            </button>
            <span v-else class="ptips-foot-spacer"></span>

            <div class="ptips-foot-actions">
              <button
                v-if="isAdded(tip)"
                class="btn sm"
                type="button"
                disabled
                :data-tip="$t('prompts.this_tip_is_already_in_mine')"
              ><AppIcon name="check" :size="12" /> {{ $t("prompts.added") }}</button>
              <button
                v-else
                class="btn sm"
                type="button"
                :disabled="adding === tip.id"
                :data-tip="$t('prompts.add_to_my_prompts_the_category_is_created_if_missing')"
                @click="add(tip)"
              ><AppIcon name="plus" :size="12" /> {{ adding === tip.id ? $t("prompts.adding") : $t("prompts.add_mine") }}</button>
              <button
                class="btn sm primary"
                type="button"
                :data-tip="$t('prompts.copy_the_prompt_to_the_clipboard')"
                @click="copy(tip)"
              ><AppIcon name="copy" :size="12" /> {{ $t("prompts.copy_prompt") }}</button>
            </div>
          </footer>
        </article>
      </div>
    </template>

    <PromptTipModal :tip="detail" @close="closeDetail" @copy="copy" @add="add" />
    <PromptTipPreview
      :tip="previewTip"
      :kind="previewKind(previewTip?.preview)"
      @close="closePreview"
    />
  </div>
</template>

<style scoped>
.ptips {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 4px 20px 28px;
  overflow: auto;
  flex: 1;
  min-height: 0;
}

/* 更新信息、搜索、排序与刷新按钮固定一行；窄了先收信息，再收按钮文字。 */
.ptips-head {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: nowrap;
  container-type: inline-size;
}

.ptips-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
}

.ptips-chip {
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 10px;
  color: var(--text-3);
  background: var(--accent-soft);
}

.ptips-chip.warn {
  color: var(--warning);
  background: var(--warning-soft);
}

.ptips-sub {
  font-size: 10.5px;
  color: var(--text-4);
}

.ptips-error {
  margin: 0;
  font-size: 11px;
  color: var(--warning);
}

.ptips-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

/* 卡片与技能库卡片同一底色与阴影，悬停抬升，强调立体感 */
.ptips-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  box-shadow: var(--shadow-sm);
  min-width: 0;
  cursor: pointer;
  transition:
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease),
    transform var(--dur) var(--ease);
}

.ptips-card:hover {
  border-color: var(--border-strong);
  box-shadow: var(--shadow-md);
  transform: translateY(-1px);
}

.ptips-card:focus-visible {
  outline: none;
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--ring);
}

/* 1. 题目 */
.ptips-title-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.ptips-ico {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  flex: none;
  border-radius: 7px;
  color: var(--accent);
  background: var(--accent-soft);
}

.ptips-title-row b {
  font-size: 12.5px;
  font-weight: 650;
  line-height: 1.45;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  line-clamp: 2;
  -webkit-box-orient: vertical;
}

/* 2. 分类与时间 */
.ptips-meta-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  min-height: 18px;
}

.ptips-cat {
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10px;
  font-weight: 650;
  line-height: 1.5;
  color: #fff;
  background: var(--accent);
  white-space: nowrap;
}

.ptips-date {
  font-size: 10px;
  color: var(--text-4);
}

/* 3. 固定高度的提示词区域 */
.ptips-prompt {
  height: 76px;
  overflow: auto;
  padding: 8px 9px;
  border-radius: 8px;
  background: var(--accent-soft);
  font-size: 11px;
  line-height: 1.55;
  color: var(--text-2);
  word-break: break-word;
}

.ptips-prompt :deep(p) {
  margin: 0 0 4px;
}

.ptips-prompt :deep(p:last-child) {
  margin-bottom: 0;
}

.ptips-prompt :deep(code) {
  font-size: 10.5px;
}

/* 4. 说明与预览图 */
/* 说明：固定三行高、行距放宽，和上方的提示词区留出明确间隔 */
.ptips-summary {
  margin: 0;
  padding-top: 2px;
  font-size: 11.5px;
  line-height: 1.75;
  color: var(--text-3);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
  /* 三行行高 + 上内边距，保证同排卡片高度一致 */
  height: calc(3 * 1.75em + 2px);
  flex: 1 1 auto;
}

.ptips-summary.empty {
  color: var(--text-4);
  font-style: italic;
}

/* 5. 操作栏：预览图标靠左，按钮组靠右 */
.ptips-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--border-soft);
  margin-top: 2px;
}

.ptips-foot-spacer {
  flex: 1 1 auto;
}

.ptips-foot-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

/* 预览入口：图标 + 文字，低调不抢按钮 */
.ptips-preview-btn {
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

.ptips-preview-btn:hover {
  border-color: var(--border-strong);
  color: var(--text-2);
  background: var(--panel);
}

@media (max-width: 720px) {
  .ptips {
    padding: 4px 12px 22px;
  }

  .ptips-grid {
    grid-template-columns: 1fr;
  }
}

/* 搜索命不中时整行提示，不要留一张空格子 */
.ptips-empty {
  grid-column: 1 / -1;
}

/* 工具栏收窄：先收说明文字，最后整组信息让位给搜索框。 */
@container (max-width: 780px) {
  .ptips-sub {
    display: none;
  }
}

@container (max-width: 480px) {
  .ptips-meta {
    display: none;
  }
}

@container (max-width: 380px) {
  .ptips-refresh .btn-label {
    display: none;
  }
}
</style>
