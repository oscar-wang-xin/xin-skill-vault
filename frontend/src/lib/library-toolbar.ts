/**
 * 技能库工具栏的行为：三档折叠、筛选弹层、搜索框开合与快捷键。
 *
 * 模板仍留在页面里（三档结构差异大，硬抽组件只会把绑定搬个地方），
 * 但断点判断、点外关闭、`/` 与 Ctrl+F 聚焦这些容易出错的部分收在这里。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type ComputedRef, type Ref } from "vue";

import { t } from "@/i18n";
import type { RepoFilter, ViewMode } from "@/lib/library-filters";

/**
 * 0 = 两行全展开（>= 1180）
 * 1 = 一行：搜索 + 筛选菜单 + 全部分发动作（>= 720）
 * 2 = 一行：搜索图标 + 筛选菜单 + 已选 + 分发 + 更多菜单（< 720）
 */
export type Tier = 0 | 1 | 2;

/** 工具栏宽度 → 档位；边界值归入更宽的一档，和 CSS 断点一致。 */
export const tierForWidth = (width: number): Tier => (width >= 1180 ? 0 : width >= 720 ? 1 : 2);

export interface LibraryToolbarOptions {
  filter: Ref<RepoFilter>;
  query: Ref<string>;
  viewMode: Ref<ViewMode>;
  repoFilters: ComputedRef<{ id: RepoFilter; label: string; n: number }[]>;
  /** 只有技能库与收藏页签才响应搜索快捷键。 */
  isVaultTab: ComputedRef<boolean>;
}

export function useLibraryToolbar({ filter, query, viewMode, repoFilters, isVaultTab }: LibraryToolbarOptions) {
  const tier = ref<Tier>(0);
  const filterOpen = ref(false);
  const searchOpen = ref(false);
  const rowsEl = ref<HTMLElement | null>(null);
  const searchEl = ref<HTMLInputElement | null>(null);
  const rowsW = ref(0);
  let observer: ResizeObserver | null = null;

  /** 档 2 里还放得下两个 28px 图标时，把导入/刷新也露出来。 */
  const compactRoom = computed(() => rowsW.value >= 300);
  /** 内容宽度低于 800px 时强制卡片视图，避免列表列被挤扁。 */
  const autoGrid = computed(() => rowsW.value > 0 && rowsW.value < 800);
  const effectiveViewMode = computed<ViewMode>(() => (autoGrid.value ? "grid" : viewMode.value));

  const syncTier = (width: number) => {
    rowsW.value = width;
    const next = tierForWidth(width);
    if (next === tier.value) return;
    tier.value = next;
    filterOpen.value = false;
    searchOpen.value = false;
  };

  /** 当前筛选的显示名，窄窗按钮上直接用。 */
  const filterLabel = computed(() => repoFilters.value.find((item) => item.id === filter.value)?.label ?? t("library.filter_all"));

  const toggleFilter = () => {
    filterOpen.value = !filterOpen.value;
  };

  const pickFilter = (id: RepoFilter) => {
    filter.value = id;
    filterOpen.value = false;
  };

  const openSearch = async () => {
    searchOpen.value = true;
    await nextTick();
    searchEl.value?.focus();
  };

  /** 收起搜索时把条件一起清掉：否则列表会莫名其妙变空，而输入框已经不见了。 */
  const closeSearch = () => {
    searchOpen.value = false;
    query.value = "";
  };

  /** `/` 或 Ctrl/⌘+F 直接聚焦搜索。 */
  const onSearchKey = (event: KeyboardEvent) => {
    const el = event.target as HTMLElement | null;
    const typing =
      !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
    const slash = event.key === "/" && !typing && !event.ctrlKey && !event.metaKey && !event.altKey;
    const find = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "f";
    if (!slash && !find) return;
    if (!isVaultTab.value) return;
    event.preventDefault();
    if (tier.value === 2) {
      void openSearch();
      return;
    }
    // 宽档有常驻输入框，直接聚焦
    rowsEl.value?.querySelector<HTMLInputElement>(".lib-search input")?.focus();
  };

  /** 点菜单外部关闭筛选弹层。 */
  const onDocClick = (event: MouseEvent) => {
    const el = event.target as HTMLElement;
    if (el.closest(".pop-wrap")) return;
    filterOpen.value = false;
  };

  onMounted(() => {
    document.addEventListener("click", onDocClick);
    window.addEventListener("keydown", onSearchKey);
  });

  onBeforeUnmount(() => {
    window.removeEventListener("keydown", onSearchKey);
    document.removeEventListener("click", onDocClick);
    observer?.disconnect();
    observer = null;
  });

  watch(rowsEl, (el) => {
    observer?.disconnect();
    observer = null;
    if (!el) return;
    syncTier(el.clientWidth);
    // 与初始值保持同一测量基准：contentRect 已扣掉内边距，会偏小 40px。
    observer = new ResizeObserver(() => {
      const width = el.clientWidth;
      if (width > 0) syncTier(width);
    });
    observer.observe(el);
  });

  return {
    tier,
    filterOpen,
    searchOpen,
    rowsEl,
    searchEl,
    compactRoom,
    autoGrid,
    effectiveViewMode,
    filterLabel,
    toggleFilter,
    pickFilter,
    openSearch,
    closeSearch,
  };
}