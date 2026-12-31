<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 市场页：来源筛选、搜索、排序、列表/卡片视图与安装/卸载。
 * 示例数据来自 lib/sample-data；安装状态由仓库 store 统一维护。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";

import { choiceAction } from "@/lib/choice";

import type { MarketItem } from "@/lib/types";
import { checkMarketUpdates, getMarketDetails, lastServiceError, listMarket, serviceErrorText } from "@/services/vault";
import { setMarketSkillCount } from "@/lib/market-count";
import { enqueueSkillUpdate, isPendingKey, isRunningKey } from "@/lib/skill-update-queue";
import { loadMarketSources, marketSources, persistMarketSources } from "@/lib/market-sources";
import MarketURLInstallDialog from "@/components/market/MarketURLInstallDialog.vue";
import { marketFavoriteIds, marketNote, setMarketFavorite } from "@/lib/market-favorites";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { useTablistKeys } from "@/composables/useTablistKeys";
import AppIcon from "@/components/AppIcon.vue";
import {
  fromMarketDTO,
  initialLastSync,
  matchInstalledSkill,
  readMarketCache,
  vaultHasSkillSlug,
  writeMarketCache,
} from "@/composables/useMarketCache";
import { filterAndSortMarket } from "@/lib/market-filter";
import EmptyState from "@/components/EmptyState.vue";
import MarketSources, { type MarketSource } from "@/components/MarketSources.vue";
import MarketItemCard from "@/components/market/MarketItemCard.vue";
import MarketItemRow from "@/components/market/MarketItemRow.vue";
import MarketDetailModal from "@/components/market/MarketDetailModal.vue";

const ui = useUiStore();
const vault = useVault();
vault.seedSampleData();
const { onTablistKeydown } = useTablistKeys();

type SortBy = "installs" | "name";

/* 市场源：设置页与市场页共用；桌面端持久化到 config.json */
const sourcesOpen = ref(false);
const offline = ref(false);
const syncing = ref(false);

const cachedMarket = readMarketCache();

/** 市场条目只来自真实静态源；没有配置源时显示空状态。 */
const items = ref<MarketItem[]>(cachedMarket?.items ?? []);
/**
 * 上次同步时间。
 *
 * 必须声明在 prefetchMarketDetails 之前：那个函数由 immediate watcher 在
 * setup 阶段调用，如果这里晚于调用点，空队列分支会读到未初始化的绑定
 * （Cannot access 'lastSync' before initialization）。
 */
const lastSync = ref(initialLastSync(cachedMarket));

const installedSkill = (m: MarketItem) => matchInstalledSkill(m, vault.skills);
const isInstalled = (m: MarketItem) => !!installedSkill(m);
/** 库里同 slug 的技能（不分来源）；「已安装」状态与「在技能库中查看」用它。 */
const vaultSkill = (m: MarketItem) =>
  installedSkill(m) ?? vault.skills.find((s) => s.slug === (m.slug || m.name));
/** 库里已有同 slug 的技能（不管来源）：这一项不再给「安装」，按钮显示禁用的「已安装」。 */
const isInVault = (m: MarketItem) => isInstalled(m) || vaultHasSkillSlug(m, vault.skills);

/**
 * 备注快照：市场备注存在 localStorage 里，本身没有响应性。
 * 这里按 id 存一份镜像，弹窗保存后调 refreshNotes 让列表跟着更新。
 */
const noteMap = ref<Record<string, string>>({});
const refreshNotes = () => {
  const next: Record<string, string> = {};
  for (const m of items.value) {
    const text = marketNote(m.id);
    if (text) next[m.id] = text;
  }
  noteMap.value = next;
};
const noteOf = (id: string) => noteMap.value[id] || "";

/**
 * 上游仓库有新提交的技能 slug。
 *
 * skills.sh 的索引和详情页都不带版本号，所以版本比对这条路走不通；
 * 真正可用的是仓库最后推送时间与本地技能目录的修改时间之差。
 */
const upstreamUpdates = ref<Set<string>>(new Set());
/** 上游更新的细节：提交说明、时间与 compare 链接，用于 tooltip。 */
const upstreamHints = ref<Map<string, { message: string; date: string; url: string }>>(new Map());
const updateHint = (m: MarketItem) => {
  const skill = installedSkill(m);
  if (!skill) return "";
  const hint = upstreamHints.value.get(skill.slug);
  if (!hint) return t("market.new_content_upstream");
  const when = hint.date ? `（${hint.date.slice(0, 10)}）` : "";
  return hint.message ? t("market.upstream_commit_msg", { when, message: hint.message }) : t("market.upstream_commit", { when });
};
/** 只按上游提交 SHA 判定，不再退回版本号比对。 */
const hasUpdate = (m: MarketItem) => {
  const skill = installedSkill(m);
  return !!skill && upstreamUpdates.value.has(skill.slug);
};

const query = ref("");
const sortBy = ref<SortBy>("installs");
/** 排序方向：1 升序，-1 降序；默认安装量降序 */
const sortDir = ref<1 | -1>(-1);

const sortOptions: { key: SortBy; label: string }[] = [
  { key: "installs", label: t("market.installation_volume") },
  { key: "name", label: t("market.name") },
];
const sortLabel = computed(() => sortOptions.find((o) => o.key === sortBy.value)?.label || t("market.sort"));
const setSort = (key: SortBy) => {
  if (sortBy.value === key) {
    sortDir.value = sortDir.value === 1 ? -1 : 1;
    return;
  }
  sortBy.value = key;
  sortDir.value = key === "installs" ? -1 : 1;
};

/** 视图：列表（默认）/ 卡片 */
type ViewMode = "list" | "cards";
const VIEW_KEY = "xsv2-market-view-v2";
const view = ref<ViewMode>(localStorage.getItem(VIEW_KEY) === "list" ? "list" : "cards");
watch(view, (v) => localStorage.setItem(VIEW_KEY, v));

/** 工具栏折叠层级：2 宽 / 1 中 / 0 窄（全部收成图标） */
const toolbarEl = ref<HTMLElement | null>(null);
const toolbarTier = ref(2);
let toolbarRo: ResizeObserver | null = null;

/** 列表区域宽度：窄了就把次要信息收起来 */
const bodyEl = ref<HTMLElement | null>(null);
const listNarrow = ref(false);
const listTiny = ref(false);
let bodyRo: ResizeObserver | null = null;

const menu = ref<"sort" | null>(null);
const searchInput = ref<HTMLInputElement | null>(null);

const toggleMenu = (key: "sort") => {
  menu.value = menu.value === key ? null : key;
};
/** 选排序字段；字段不变时翻转方向，和点表头的行为一致。 */
const pickSort = (key: SortBy) => {
  menu.value = null;
  setSort(key);
};
/** 只翻转方向，不换字段。 */
const flipSortDir = () => {
  menu.value = null;
  sortDir.value = sortDir.value === 1 ? -1 : 1;
};
const onDocClick = (e: MouseEvent) => {
  const target = e.target as Node | null;
  if (toolbarEl.value?.contains(target)) return;
  menu.value = null;
};
const onKeydown = (e: KeyboardEvent) => {
  if (e.key !== "Escape") return;
  if (detailItem.value) {
    detailItem.value = null;
    return;
  }
  menu.value = null;
};

const uninstalling = ref<MarketItem | null>(null);
const detailItem = ref<MarketItem | null>(null);
const busyMarketId = ref<string | null>(null);

const installedCount = computed(() => items.value.filter((m) => isInVault(m)).length);
const updatableCount = computed(() => items.value.filter((m) => hasUpdate(m)).length);
/** 批量更新正在跑或已排队：按钮要显示状态并禁用，避免「确认完没反应」。 */
const batchUpdating = computed(() => isRunningKey("market:all") || isPendingKey("market:all"));

type InstallFilter = "all" | "installed" | "updatable" | "uninstalled" | "favorite";
const installFilter = ref<InstallFilter>("all");

/** 收藏条目 ID 集合；市场条目未入库，收藏存在本地。 */
const favoriteIds = ref<Set<string>>(new Set(marketFavoriteIds()));
const favoriteCount = computed(() => items.value.filter((m) => favoriteIds.value.has(m.id)).length);
const isFavorite = (item: MarketItem) => favoriteIds.value.has(item.id);
/** 切换收藏：先写本地再刷新集合，卡片星标即时响应。 */
const toggleFavorite = (item: MarketItem) => {
  setMarketFavorite(item.id, !isFavorite(item));
  favoriteIds.value = new Set(marketFavoriteIds());
};
const installTabs = computed(() => [
  { id: "all" as const, label: t("market.all"), count: items.value.length },
  { id: "installed" as const, label: t("market.installed"), count: installedCount.value },
  { id: "updatable" as const, label: t("market.updatable"), count: updatableCount.value },
  { id: "uninstalled" as const, label: t("market.not_installed"), count: Math.max(0, items.value.length - installedCount.value) },
  { id: "favorite" as const, label: t("market.favorites"), count: favoriteCount.value },
]);

const PAGE_SIZE = 100;
const pageLimit = ref(PAGE_SIZE);
const displayedItems = computed(() => visibleItems.value.slice(0, pageLimit.value));
const remainingItems = computed(() => Math.max(0, visibleItems.value.length - displayedItems.value.length));

const DETAIL_CACHE_KEY = "xsv2-market-details-v1";
const DETAIL_CACHE_TTL = 30 * 24 * 60 * 60 * 1000;
type DetailCacheEntry = { description: string; installs: number; stars: number; at: number };
const readDetailCache = (): Record<string, DetailCacheEntry> => {
  try {
    const raw = localStorage.getItem(DETAIL_CACHE_KEY);
    const parsed = raw ? JSON.parse(raw) as Record<string, DetailCacheEntry> : {};
    const now = Date.now();
    return Object.fromEntries(Object.entries(parsed).filter(([, entry]) =>
      entry && typeof entry.at === "number" && now - entry.at < DETAIL_CACHE_TTL));
  } catch {
    return {};
  }
};
const detailCache = readDetailCache();
const detailLoading = new Set<string>();
/** 本次会话已向后台确认过的详情，避免缓存命中后永远不刷新。 */
const detailRevalidated = new Set<string>();
const compactCount = (value: number) => {
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(1).replace(/\.0$/, "")}B`;
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
  return String(value);
};
const saveDetailCache = () => {
  try {
    const entries = Object.entries(detailCache).slice(-1000);
    localStorage.setItem(DETAIL_CACHE_KEY, JSON.stringify(Object.fromEntries(entries)));
  } catch {
    /* 本地缓存不可用不影响本次展示 */
  }
};
const isSkillsShItem = (m: MarketItem) =>
  !!m.homepage && /^https?:\/\/(www\.)?skills\.sh\//i.test(m.homepage);
const applyDetail = (m: MarketItem, detail: DetailCacheEntry) => {
  if (detail.description) {
    m.desc = detail.description;
    m.description = detail.description;
  }
  if (detail.installs > 0) m.installs = compactCount(detail.installs);
  if (detail.stars > 0) m.stars = detail.stars;
};
/** 每批请求的详情条数；后端并发 6，一批 40 条约几十秒抓完。 */
const DETAIL_BATCH = 40;
/** 单次预取最多处理的地址数，避免打开页面就朝来源打几百个请求。 */
const DETAIL_PREFETCH_MAX = 120;

/** 只有缺简介才算真正需要详情；星标缺失不阻塞列表展示。 */
const needsDetail = (m: MarketItem) => isSkillsShItem(m) && !m.desc;

/**
 * 检查已安装技能在上游仓库是否有新提交。
 *
 * 用「目录最后一次提交的 SHA」判定，而不是整个仓库的推送时间：
 * 一个仓库常有多个技能，别处的改动不该让这里全部标成可更新。
 * 只查已安装的条目——未安装的技能没有本地副本，谈不上更新。
 */
const checkUpstream = async (list: MarketItem[]) => {
  const repos: { slug: string; repo: string; path?: string; ref?: string; commit?: string }[] = [];
  for (const m of list) {
    if (!m.repo) continue;
    const skill = installedSkill(m);
    if (!skill) continue;
    repos.push({
      slug: skill.slug,
      repo: skill.sourceRepo || m.repo,
      path: skill.sourcePath,
      commit: skill.sourceCommit,
    });
  }
  if (!repos.length) {
    upstreamUpdates.value = new Set();
    return;
  }
  const items = await checkMarketUpdates(repos);
  if (!items) return;
  const next = new Set<string>();
  upstreamHints.value = new Map();
  for (const item of items) {
    if (!item.hasUpdate) continue;
    next.add(item.slug);
    upstreamHints.value.set(item.slug, {
      message: item.message || "",
      date: item.date || "",
      url: item.url || "",
    });
  }
  upstreamUpdates.value = next;
};

/**
 * 补齐技能简介与下载量。
 *
 * skills.sh 的列表接口只给名称和安装量，简介要逐个详情页抓。列表一次返回几百条，
 * 全量抓会让首屏长时间停在「正在获取简介」，所以：
 *   1. 先吃本地详情缓存，命中的立即渲染；
 *   2. 只对缺信息的条目发请求，优先当前可见的一屏；
 *   3. 单次预取有上限，滚动或翻页时再补下一批。
 */
const prefetchMarketDetails = async (targets?: MarketItem[]) => {
  const list = targets?.length ? targets : displayedItems.value;
  const pending: string[] = [];
  for (const m of list) {
    if (!needsDetail(m)) continue;
    const url = m.homepage as string;
    const cached = detailCache[url];
    if (cached) {
      applyDetail(m, cached);
      continue;
    }
    if (detailLoading.has(url) || detailRevalidated.has(url)) continue;
    if (!pending.includes(url)) pending.push(url);
  }
  const queue = pending.slice(0, DETAIL_PREFETCH_MAX);
  if (!queue.length) {
    writeMarketCache(items.value, lastSync.value);
    return;
  }

  queue.forEach((url) => detailLoading.add(url));
  try {
    for (let offset = 0; offset < queue.length; offset += DETAIL_BATCH) {
      const chunk = queue.slice(offset, offset + DETAIL_BATCH);
      const details = await getMarketDetails(chunk);
      if (!details) continue;
      const byURL = new Map(details.map((item) => [item.url, item]));
      for (const url of chunk) {
        const detail = byURL.get(url);
        if (!detail) continue;
        const entry: DetailCacheEntry = {
          description: detail.description,
          installs: detail.installs,
          stars: detail.stars,
          at: Date.now(),
        };
        detailCache[url] = entry;
        for (const m of items.value) {
          if (m.homepage === url) applyDetail(m, entry);
        }
      }
      saveDetailCache();
      writeMarketCache(items.value, lastSync.value);
    }
  } finally {
    queue.forEach((url) => {
      detailLoading.delete(url);
      detailRevalidated.add(url);
    });
  }
};

const onMarketScroll = (e: Event) => {
  const el = e.currentTarget as HTMLElement;
  if (remainingItems.value > 0 && el.scrollTop + el.clientHeight >= el.scrollHeight - 240) {
    pageLimit.value += PAGE_SIZE;
  }
};

const visibleItems = computed(() =>
  filterAndSortMarket(items.value, {
    query: query.value,
    installFilter: installFilter.value,
    sortBy: sortBy.value,
    sortDir: sortDir.value,
    favoriteIds: favoriteIds.value,
    isInstalled: isInVault,
    hasUpdate,
  }),
);

/** 列表内容变化时补齐详情，并把本地备注同步进快照（悬停显示用）。 */
watch(
  () => displayedItems.value.map((m) => m.id).join("|"),
  () => {
    refreshNotes();
    void prefetchMarketDetails();
  },
  { flush: "post", immediate: true },
);

/** 列表或技能库变化时重新判断上游是否有更新；后端有 6 小时缓存，重复调用不会打网络。 */
watch(
  [
    () => items.value.map((m) => m.id).join("|"),
    () => vault.skills.map((s) => `${s.slug}@${s.updatedStamp || ""}`).join("|"),
  ],
  () => { void checkUpstream(items.value); },
  { flush: "post", immediate: true },
);

/**
 * 两条序列各管一件事，别串线：
 * - `repoSeq`：整量抓取（checkRepos）谁最新——只有新一轮整量抓取才能作废在飞的那次；
 * - `searchSeq`：搜索（searchSkillsSh）谁最新——输入变化作废在飞的搜索。
 *
 * 搜索框每敲一个字都 `repoSeq++` 的话，挂载时那次整量抓取会在返回时被整份丢弃：
 * items 不更新、缓存不写、市场技能总数也不更新。真要防止旧抓取覆盖搜索结果，
 * checkRepos 末尾的 `if (query.value.trim()) return;` 已经在做这件事。
 */
let repoSeq = 0;
let searchTimer: number | undefined;
let searchSeq = 0;
// 响应式：空状态要据此区分「搜索中」和「真的没有」。
const skillsShSearching = ref(false);
let searchApplied = false;
const searchSkillsSh = async (q: string, seq: number) => {
  const sources = marketSources.value.filter((s) => s.enabled && s.kind === "skills.sh");
  if (!sources.length) {
    if (seq === searchSeq) skillsShSearching.value = false;
    return;
  }
  const names = new Set(sources.map((s) => s.name));
  const results: MarketItem[] = [];
  for (const src of sources) {
    const result = await listMarket({ sourceUrl: src.url, query: q, limit: 200, refresh: false });
    for (const item of result?.items ?? []) results.push(fromMarketDTO(item, src.name));
  }
  if (seq !== searchSeq || query.value.trim() !== q) return;
  const rest = items.value.filter((m) => !names.has(m.source));
  items.value = [...rest, ...results];
  skillsShSearching.value = false;
  searchApplied = true;
};

watch(query, (value) => {
  if (searchTimer) window.clearTimeout(searchTimer);
  const q = value.trim();
  searchSeq++;
  const seq = searchSeq;
  if (!q) {
    const needsReset = skillsShSearching.value || searchApplied;
    skillsShSearching.value = false;
    searchApplied = false;
    // 清空搜索要回到整量列表：这一次 checkRepos 自己会 repoSeq++，作废旧抓取。
    if (needsReset) void checkRepos();
    return;
  }
  skillsShSearching.value = true;
  searchTimer = window.setTimeout(() => void searchSkillsSh(q, seq), 320);
});

watch([query, sortBy, sortDir, view, installFilter], () => { pageLimit.value = PAGE_SIZE; });

const resetFilters = () => {
  query.value = "";
  installFilter.value = "all";
  sortBy.value = "installs";
  sortDir.value = -1;
};

/* ---------- 页头动作 ---------- */
/** 工具栏宽度 → 折叠档位：2 宽 / 1 中 / 0 窄。 */
const syncToolbarTier = (width: number) => {
  if (width <= 0) return;
  toolbarTier.value = width >= 760 ? 2 : width >= 520 ? 1 : 0;
};

/** 有本地快照时先渲染，网络刷新在后台进行。 */
const loading = ref(!cachedMarket);
onMounted(() => {
  void (async () => {
    await loadMarketSources();
    const hasEnabled = marketSources.value.some((source) => source.enabled);
    if (hasEnabled) {
      await checkRepos();
    } else {
      loading.value = false;
      setMarketSkillCount(0);
    }
    await nextTick();
    syncToolbarTier(toolbarEl.value?.clientWidth ?? 0);
  })();

  document.addEventListener("click", onDocClick);
  document.addEventListener("keydown", onKeydown);
});

/**
 * 观察器必须跟随元素重建：切到「推荐」页签时市场面板会被 v-if 卸载，
 * 回来时是全新的 DOM 节点，观察旧节点会让档位永远停在最后一次的窄状态。
 */
watch(toolbarEl, (el) => {
  toolbarRo?.disconnect();
  toolbarRo = null;
  if (!el) return;
  syncToolbarTier(el.clientWidth);
  // 统一用 clientWidth 判定：contentRect 已扣掉左右内边距，会和初始值差 40px。
  toolbarRo = new ResizeObserver(() => syncToolbarTier(el.clientWidth));
  toolbarRo.observe(el);
});

watch(bodyEl, (el) => {
  bodyRo?.disconnect();
  bodyRo = null;
  if (!el) return;
  const apply = (width: number) => {
    listNarrow.value = width < 860;
    listTiny.value = width < 700;
  };
  apply(el.clientWidth);
  bodyRo = new ResizeObserver(() => apply(el.clientWidth));
  bodyRo.observe(el);
});

/** 列表出现/消失、切换视图时父容器会重建，交给上面的 watch(bodyEl) 处理。 */
watch([loading, view], async () => {
  await nextTick();
  if (bodyEl.value) {
    listNarrow.value = bodyEl.value.clientWidth < 860;
    listTiny.value = bodyEl.value.clientWidth < 700;
  }
});

onBeforeUnmount(() => {
  // 搜索定时器不清理的话，输入后 320ms 内切走页面仍会发请求并写已销毁组件的状态。
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = undefined;
  searchSeq++;
  toolbarRo?.disconnect();
  bodyRo?.disconnect();
  document.removeEventListener("click", onDocClick);
  document.removeEventListener("keydown", onKeydown);
});
const checkRepos = async (force = false) => {
  const seq = ++repoSeq;
  const hadItems = items.value.length > 0;
  loading.value = !hadItems;
  syncing.value = true;
  const sources = marketSources.value.filter((s) => s.enabled);
  const merged: MarketItem[] = [];
  const errors: string[] = [];
  let lastResult: Awaited<ReturnType<typeof listMarket>> = null;
  const results = await Promise.all(sources.map(async (src) => ({
    src,
    result: await listMarket({ sourceUrl: src.url, refresh: force, limit: 0, query: "" }),
  })));
  for (const { src, result } of results) {
    if (result) lastResult = result;
    if (!result) {
      errors.push(src.name);
      continue;
    }
    for (const item of result.items ?? []) {
      merged.push(fromMarketDTO(item, src.name));
    }
  }
  loading.value = false;
  syncing.value = false;
  await loadMarketSources();
  if (seq !== repoSeq) return;
  // 侧栏「资源」徽标显示市场技能总数：只在本次全量拉取无错误时更新
  if (!errors.length) setMarketSkillCount(merged.length);
  if (query.value.trim()) return;
  if (merged.length) {
    items.value = merged;
    searchApplied = false;
    offline.value = false;
    const fetched = lastResult?.fetchedAt ? new Date(lastResult.fetchedAt) : null;
    lastSync.value = fetched && !Number.isNaN(fetched.getTime())
      ? fetched.toLocaleString("zh-CN", { hour12: false })
      : t("market.just");
    writeMarketCache(merged, lastSync.value);
    ui.toast(t("market.loaded", { sources: sources.length, items: merged.length }), "ok");
    return;
  }
  if (errors.length) {
    offline.value = true;
    ui.toast(t("market.sources_unavailable", { errors: errors.join(", ") }), "warn");
    return;
  }
  ui.toast(t("market.there_is_no_static_market_source_available_yet_please_add_the_in"), "info");
};
const manageRepos = () => (sourcesOpen.value = true);

/** 打开网址安装弹窗；输入、安装与结果都在弹窗里完成。 */
const urlDialogOpen = ref(false);
const installByURL = () => (urlDialogOpen.value = true);

const onSourcesChange = async (next: MarketSource[]) => {
  await persistMarketSources(next);
  // 源变了（新增 / 删掉 / 改启用）：重新拉一次列表，新源的内容才会出现。
  void checkRepos();
};

/* ---------- 安装 / 更新 / 卸载 ---------- */
/**
 * 更新单个市场技能；返回是否成功。
 *
 * quiet 用于批量更新：逐条弹 toast 会刷屏，改成全部结束后汇总一条。
 */
const updateItem = async (m: MarketItem, quiet = false): Promise<boolean> => {
  const say = (msg: string, tone: "ok" | "warn") => {
    if (!quiet) ui.toast(msg, tone);
  };
  if (m.site) {
    const result = await vault.installSiteSkill({ url: m.homepage || `https://skills.sh/site/${m.id}`, update: true });
    if (result) {
      say(t("market.site_updated", { name: m.name, version: result.version }), "ok");
      return true;
    }
    say(t("market.site_update_failed", { error: serviceErrorText(m.name) }), "warn");
    return false;
  }
  if (m.repo) {
    const result = await vault.installSkillsSh({
      source: m.repo,
      skillId: m.slug || m.name,
      name: m.name,
      version: m.version === "—" ? "" : m.version,
      update: true,
    });
    if (result) {
      say(t("market.updated_market", { name: m.name, version: result.version }), "ok");
      return true;
    }
    say(t("market.skillssh_update_failed", { error: serviceErrorText(t("market.repo_missing", { name: m.slug || m.name })) }), "warn");
    return false;
  }
  if (m.downloadUrl) {
    const result = await vault.installMarket({
      url: m.downloadUrl,
      slug: m.slug || m.name,
      name: m.name,
      version: m.version,
      sourceUrl: m.homepage || m.source,
      update: true,
    });
    if (result) {
      say(t("market.updated_market", { name: m.name, version: result.version }), "ok");
      return true;
    }
  }
  say(t("market.no_update_url", { name: m.name }), "warn");
  return false;
};

/**
 * 更新一条技能。更新是独占操作，所以走串行队列：
 * 正在更新时点另一条不会「没反应」，而是排进队列并提示。
 */
const update = (m: MarketItem) => {
  const key = m.slug || m.id;
  const queued = enqueueSkillUpdate({
    key,
    name: m.name,
    run: async () => {
      busyMarketId.value = m.id;
      try {
        return await updateItem(m);
      } finally {
        busyMarketId.value = null;
      }
    },
  });
  if (queued && isPendingKey(key)) ui.toast(t("market.update_queued", { name: m.name }), "info");
};

const updateAll = async () => {
  const list = items.value.filter((m) => hasUpdate(m));
  if (!list.length) {
    ui.toast(t("market.there_are_currently_no_skills_that_can_be_updated"), "info");
    return;
  }
  // 已经在批量更新（或已排在队列里）：先给出回执，别让用户确认完什么也没发生。
  if (isRunningKey("market:all") || isPendingKey("market:all")) {
    ui.toast(t("market.update_all_running"), "info");
    return;
  }
  if (!(await confirmAction(t("market.update_confirm", { count: list.length }), {
    title: t("market.update_installed_skills"),
    confirmText: t("market.update"),
  }))) return;
  // 批量更新耗时长，必须有进度条：既防误以为卡死，也不允许重复点。
  // 整批作为队列里的一个任务：正在更新单条时点「全部更新」会排队，而不是被丢掉。
  const queued = enqueueSkillUpdate({
    key: "market:all",
    name: t("market.update_all", { count: list.length }),
    run: async () => {
      let failed = 0;
      let done = 0;
      beginBatchProgress(t("market.update_all", { count: list.length }), list.length, t("batch.processing"));
      try {
        for (const item of list) {
          try {
            if (!(await updateItem(item, true))) failed++;
          } catch {
            failed++;
          }
          done++;
          updateBatchProgress(done, item.name);
        }
      } finally {
        finishBatchProgress();
      }
      ui.toast(failed ? t("market.update_partial", { count: failed }) : t("market.updated_count", { count: list.length }), failed ? "warn" : "ok");
      return failed === 0;
    },
  });
  // 前面还有别的更新在跑：已入队，明确告诉用户「排在后面」。
  if (queued && isPendingKey("market:all")) {
    ui.toast(t("market.update_all_queued", { count: list.length }), "info");
  }
};

const install = async (m: MarketItem) => {
  if (busyMarketId.value) return;
  if (isInVault(m)) {
    ui.toast(t("market.already_in_vault", { name: m.name }), "warn");
    return;
  }
  busyMarketId.value = m.id;
  try {
    await finishInstall(m);
  } finally {
    busyMarketId.value = null;
  }
};

/** 同名冲突时问用户：覆盖库里的那份，还是并存到带来源后缀的目录。 */
const askCollision = async (m: MarketItem, suggested: string) => {
  const choice = await choiceAction(
    t("market.name_conflict", { name: m.slug || m.name }),
    [
      {
        value: "suffix",
        label: t("market.keep_as", { name: suggested || `${m.slug || m.name}_${t("market.source_suffix")}` }),
        hint: t("market.keep_the_existing_skill_and_save_the_market_version_separately"),
      },
      {
        value: "overwrite",
        label: t("market.overwrite", { name: m.slug || m.name }),
        hint: t("market.the_existing_skill_moves_to_the_trash_first_and_can_be_restored_"),
        tone: "danger",
      },
    ],
    { title: t("market.name_conflict") },
  );
  return choice as "suffix" | "overwrite" | null;
};

/** 装一次；遇到同名冲突返回 null，由调用方决定下一步。 */
const installOnce = async (m: MarketItem, resolve?: "suffix" | "overwrite") => {
  if (m.site) {
    return vault.installSiteSkill({
      url: m.homepage || `https://skills.sh/site/${m.id}`,
      update: false,
      resolve,
    });
  }
  if (m.repo) {
    return vault.installSkillsSh({
      source: m.repo,
      skillId: m.slug || m.name,
      name: m.name,
      version: m.version === "—" ? "" : m.version,
      update: false,
      resolve,
    });
  }
  if (m.downloadUrl) {
    return vault.installMarket({
      url: m.downloadUrl,
      slug: m.slug || m.name,
      name: m.name,
      version: m.version,
      sourceUrl: m.homepage || m.source,
      update: false,
      resolve,
    });
  }
  return null;
};

const finishInstall = async (m: MarketItem) => {
  let result = await installOnce(m);
  let resolved = "";

  // 冲突时后端把建议的后缀名放在 detail 里，拿来当按钮文案。
  if (!result && lastServiceError.value?.code === "E_CONFLICT") {
    const suggested = lastServiceError.value.detail || "";
    const choice = await askCollision(m, suggested);
    if (!choice) {
      ui.toast(t("market.installation_cancelled"), "info");
      return;
    }
    resolved = choice === "suffix" ? t("market.install_alongside") : t("market.install_and_replace");
    result = await installOnce(m, choice);
  }

  if (result) {
    const how = resolved ? `（${resolved}）` : "";
    ui.toast(t("market.installed_undistributed", { name: result.name || m.name, version: result.version, how }), "ok");
    return;
  }
  if (m.site) {
    ui.toast(t("market.site_install_failed", { error: serviceErrorText(t("market.well_known_unavailable", { name: m.name })) }), "warn");
    return;
  }
  if (m.repo) {
    ui.toast(t("market.skillssh_install_failed", { error: serviceErrorText(t("market.repo_missing", { name: m.slug || m.name })) }), "warn");
    return;
  }
  ui.toast(t("market.install_failed_named", { name: m.name, error: serviceErrorText(t("market.no_market_download_url_available")) }), "warn");
};

const askUninstall = (m: MarketItem) => {
  uninstalling.value = m;
};

const cancelUninstall = () => {
  uninstalling.value = null;
};

const confirmUninstall = async () => {
  const m = uninstalling.value;
  if (!m || busyMarketId.value) return;
  const skill = vaultSkill(m);
  if (!skill) {
    uninstalling.value = null;
    return;
  }
  busyMarketId.value = m.id;
  try {
    // 市场装的那份走「卸载」（后端只允许 source=market 的技能）；库里其他来源的同名技能
    // 走通用删除（同样进回收站，可从回收站恢复）。
    const result =
      skill.source === "market" ? await vault.uninstallMarket(skill.id) : await vault.deleteSkill(skill.id);
    if (!result) {
      ui.toast(t("market.uninstall_failed_vault"), "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("market.uninstall_failed", { error: errors[0]?.message ?? t("market.unknown_error") }), "warn");
      return;
    }
    uninstalling.value = null;
    if (detailItem.value?.id === m.id) detailItem.value = null;
    ui.toast(t("market.uninstalled", { name: m.name }), "ok");
  } finally {
    busyMarketId.value = null;
  }
};

/** 市场卡片/列表点击统一打开市场详情；安装按钮独立处理。 */
const openInstalled = (m: MarketItem) => {
  detailItem.value = m;
};

const closeMarketDetail = () => {
  detailItem.value = null;
};

const openLibraryFromDetail = () => {
  const m = detailItem.value;
  detailItem.value = null;
  if (!m) return;
  const real = vaultSkill(m);
  if (real) ui.openSkill(real);
};

const uninstallFromDetail = () => {
  const m = detailItem.value;
  detailItem.value = null;
  if (m) askUninstall(m);
};
</script>

<template>
  <div class="res-panel" role="tabpanel" :aria-label="$t('market.market')">
    <!-- 第一行：搜索（左）+ 网址安装等动作（右） -->
    <div ref="toolbarEl" class="mk-bar mk-bar-1" :class="`mk-t${toolbarTier}`">
      <div class="mk-search-wrap">
        <div class="input-wrap mk-search">
          <AppIcon name="search" :size="14" />
          <input
            ref="searchInput"
            v-model="query"
            class="input"
            :placeholder="toolbarTier === 0 ? $t('market.search_short') : $t('market.search_market')"
            :aria-label="$t('market.search_market')"
            @keydown.esc="query = ''"
          />
        </div>
      </div>

      <div class="grow"></div>

      <button
        v-if="updatableCount"
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        :disabled="batchUpdating"
        :data-tip="batchUpdating ? $t('market.update_all_running') : $t('market.update_all_tip', { count: updatableCount })"
        :aria-label="$t('market.update_all_aria', { count: updatableCount })"
        @click="updateAll"
      >
        <AppIcon name="download" :size="15" /><span v-if="toolbarTier > 0">{{
          batchUpdating ? $t("market.update_queued_label") : $t("market.update_all", { count: updatableCount })
        }}</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        :data-tip="$t('market.install_a_skill_from_a_github_repository_skills_directory_or_zip')"
        :aria-label="$t('market.install_from_url')"
        @click="installByURL"
      >
        <AppIcon name="link" :size="15" /><span v-if="toolbarTier > 0">{{ $t("market.install_from_url") }}</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        :data-tip="$t('market.fetch_updates_from_remote_markets')"
        :aria-label="$t('market.update_market')"
        @click="checkRepos(true)"
      >
        <AppIcon name="refresh" :size="15" /><span v-if="toolbarTier > 0">{{ $t("market.update_market") }}</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        :data-tip="$t('market.manage_market_sources_and_preset_sources')"
        :aria-label="$t('market.manage_market')"
        @click="manageRepos"
      >
        <AppIcon name="settings" :size="15" /><span v-if="toolbarTier > 0">{{ $t("market.manage_market") }}</span>
      </button>
    </div>

    <!-- 第二行：安装状态（左）+ 排序、视图（右） -->
    <div class="mk-bar mk-bar-2" :class="`mk-t${toolbarTier}`">
      <div class="mk-subtabs" role="tablist" :aria-label="$t('market.install_status')" @keydown="onTablistKeydown">
        <button
          v-for="tab in installTabs"
          :key="tab.id"
          class="mk-subtab"
          :class="{ active: installFilter === tab.id }"
          type="button"
          role="tab"
          :aria-selected="installFilter === tab.id" :tabindex="installFilter === tab.id ? 0 : -1"
          @click="installFilter = tab.id"
        >
          {{ tab.label }}<span class="mk-subtab-count">{{ tab.count }}</span>
        </button>
      </div>

      <div class="grow"></div>

      <!-- 右侧控件成组：排序 + 视图，统一贴右边界 -->
      <div class="mk-bar-right">
      <!-- 排序：字段 + 方向 -->
      <div class="mk-sel">
        <button
          class="btn sm mk-sel-btn"
          type="button"
          :aria-expanded="menu === 'sort'"
          :data-tip="$t('market.sort_field_and_direction')"
          :aria-label="$t('market.sort')"
          @click.stop="toggleMenu('sort')"
        >
          <AppIcon name="filter" :size="13" />
          <span v-if="toolbarTier > 0" class="mk-sel-text">{{ sortLabel }}</span>
          <AppIcon
            v-if="toolbarTier > 0"
            name="chevronDown"
            :size="11"
            :class="{ 'mk-sort-desc': sortDir === -1 }"
          />
        </button>
        <div v-if="menu === 'sort'" class="mk-menu mk-menu-right" role="menu">
          <button
            v-for="opt in sortOptions"
            :key="opt.key"
            class="mk-menu-item"
            :class="{ on: sortBy === opt.key }"
            type="button"
            role="menuitem"
            @click.stop="pickSort(opt.key)"
          >
            <span>{{ opt.label }}</span>
            <AppIcon
              v-if="sortBy === opt.key"
              name="chevronDown"
              :size="11"
              :class="{ 'mk-sort-desc': sortDir === -1 }"
            />
          </button>
          <div class="mk-menu-sep"></div>
          <button class="mk-menu-item" type="button" role="menuitem" @click.stop="flipSortDir">
            <span>{{ sortDir === -1 ? $t("market.change_to_asc") : $t("market.change_to_desc") }}</span>
          </button>
        </div>
      </div>

      <!-- 视图：列表 / 卡片 -->
      <div class="mk-view" role="group" :aria-label="$t('market.display_mode')">
        <button
          class="icon-btn sm"
          :class="{ on: view === 'list' }"
          type="button"
          :aria-label="$t('market.list_view')"
          :data-tip="$t('market.list_view')"
          @click="view = 'list'"
        >
          <AppIcon name="library" :size="14" />
        </button>
        <button
          class="icon-btn sm"
          :class="{ on: view === 'cards' }"
          type="button"
          :aria-label="$t('market.card_view')"
          :data-tip="$t('market.card_view')"
          @click="view = 'cards'"
        >
          <AppIcon name="overview" :size="14" />
        </button>
      </div>
      </div>
    </div>

    <div class="cache-note">
      <span v-if="offline" class="offline-chip">{{ $t("market.offline_show_last_cache") }}</span>
      <span v-else-if="syncing">{{ $t("market.syncing") }}</span>
      <span v-else>{{ $t("market.sources_sync", { count: marketSources.filter((s) => s.enabled).length, time: lastSync }) }}</span>
      <span class="cache-note-sep">·</span>
      {{ $t("market.starts_from_the_local_cache_refreshes_when_updating_the_market_i") }}
    </div>

    <div v-if="offline" class="offline-bar">
      <AppIcon name="alert" :size="13" />
      <span class="offline-text">{{ $t("market.network_unavailable_showing_the_previous_cached_list") }}</span>
      <button class="btn sm offline-retry" type="button" :data-tip="$t('market.retry_synchronizing_market_sources')" @click="checkRepos(true)">
        <AppIcon name="refresh" :size="12" /> {{ $t("market.retry") }}
      </button>
    </div>

    <div v-if="loading" class="sk-rows mk-skeleton" aria-busy="true" :aria-label="$t('market.pulling_market_index')">
      <div v-for="n in 4" :key="n" class="sk-row">
        <div class="sk-ico" />
        <div class="sk-meta">
          <div class="sk-line sk-bar-sm" />
          <div class="sk-line sk-bar-lg" />
        </div>
        <div class="sk-pill" />
      </div>
    </div>

    <EmptyState
      v-else-if="!visibleItems.length && skillsShSearching"
      icon="search"
      :title="$t('market.searching')"
      :desc="$t('market.searching_desc')"
    />

    <EmptyState
      v-else-if="!visibleItems.length"
      icon="search"
      :title="$t('market.there_are_no_skills_that_meet_the_criteria')"
      :desc="$t('market.empty_filter_desc')"
    >
      <button class="btn sm empty-action" type="button" @click="resetFilters">{{ $t("market.clear_filters") }}</button>
    </EmptyState>

    <div v-else ref="bodyEl" class="mk-body" :class="{ narrow: listNarrow, tiny: listTiny }">
      <!-- 卸载确认：说明会同时删掉已分配的 Skill -->
      <div v-if="uninstalling" class="mk-confirm mk-uninstall">
        <span class="mk-confirm-ico">
          <AppIcon name="trash" :size="13" />
        </span>
        <div class="mk-confirm-copy">
          <strong>{{ $t("market.uninstall_named", { name: uninstalling.name }) }}</strong>
          <p class="mk-uninstall-text">{{ $t(isInstalled(uninstalling) ? "market.uninstalling_deletes_the_skill_library_and_all_assigned_correspo" : "market.uninstalling_deletes_the_same_name_vault_skill_and_its_agent_distributions") }}</p>
        </div>
        <div class="mk-confirm-actions">
          <button class="btn sm" type="button" :disabled="busyMarketId !== null" @click="cancelUninstall">{{ $t("market.cancel") }}</button>
          <button class="btn sm primary" type="button" :disabled="busyMarketId !== null" @click="confirmUninstall">{{ busyMarketId ? $t("market.uninstalling") : $t("market.uninstall") }}</button>
        </div>
      </div>

      <!-- 列表视图 -->
      <div v-if="view === 'list'" class="mk-list" @scroll.passive="onMarketScroll">
        <MarketItemRow
          v-for="m in displayedItems"
          :key="m.id"
          :item="m"
          :in-vault="isInVault(m)"
          :version="installedSkill(m)?.version || m.version"
          :updatable="hasUpdate(m)"
          :busy="busyMarketId === m.id"
          :queued="isPendingKey(m.slug || m.id)"
          :favorite="isFavorite(m)"
          :update-hint="updateHint(m)"
          :note="noteOf(m.id)"
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
          @favorite="toggleFavorite(m)"
          @uninstall="askUninstall(m)"
        />
        <div v-if="remainingItems" class="mk-load-hint">{{ $t("market.load_more", { count: remainingItems }) }}</div>
      </div>

      <!-- 卡片视图 -->
      <div v-else class="mk-cards" @scroll.passive="onMarketScroll">
        <MarketItemCard
          v-for="m in displayedItems"
          :key="m.id"
          :item="m"
          :in-vault="isInVault(m)"
          :version="installedSkill(m)?.version || m.version"
          :updatable="hasUpdate(m)"
          :busy="busyMarketId === m.id"
          :queued="isPendingKey(m.slug || m.id)"
          :favorite="isFavorite(m)"
          :update-hint="updateHint(m)"
          :note="noteOf(m.id)"
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
          @favorite="toggleFavorite(m)"
          @uninstall="askUninstall(m)"
        />
        <div v-if="remainingItems" class="mk-load-hint">{{ $t("market.load_more", { count: remainingItems }) }}</div>
      </div>
    </div>
    <MarketDetailModal
      v-if="detailItem"
      :item="detailItem"
      :installed="isInstalled(detailItem)"
      :in-vault="isInVault(detailItem)"
      :version="installedSkill(detailItem)?.version || detailItem.version"
      :updatable="hasUpdate(detailItem)"
      :favorite="isFavorite(detailItem)"
      :busy="busyMarketId === detailItem.id"
      :queued="isPendingKey(detailItem.slug || detailItem.id)"
      @close="closeMarketDetail"
      @install="install(detailItem)"
      @update="update(detailItem)"
      @uninstall="uninstallFromDetail"
      @favorite="toggleFavorite(detailItem)"
      @note-change="refreshNotes"
      @open-library="openLibraryFromDetail"
    />
    <MarketSources
      :open="sourcesOpen"
      :sources="marketSources"
      @close="sourcesOpen = false"
      @change="onSourcesChange"
    />

    <MarketURLInstallDialog v-model:open="urlDialogOpen" />
  </div>
</template>

<style scoped src="./MarketPanel.css"></style>
