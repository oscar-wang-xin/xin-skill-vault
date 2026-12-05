<script setup lang="ts">
/**
 * 市场页：来源筛选、搜索、排序、列表/卡片视图与安装/卸载。
 * 示例数据来自 lib/sample-data；安装状态由仓库 store 统一维护。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import { choiceAction } from "@/lib/choice";

import type { MarketItem } from "@/lib/types";
import { checkMarketUpdates, getMarketDetails, lastServiceError, listMarket, serviceErrorText, type MarketItemDTO } from "@/services/vault";
import { loadMarketSources, marketSources, persistMarketSources } from "@/lib/market-sources";
import { marketFavoriteIds, marketNote, setMarketFavorite } from "@/lib/market-favorites";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import MarketSources, { type MarketSource } from "@/components/MarketSources.vue";
import MarketItemCard from "@/components/market/MarketItemCard.vue";
import MarketItemRow from "@/components/market/MarketItemRow.vue";
import MarketDetailModal from "@/components/market/MarketDetailModal.vue";
import MarketRecommend from "@/components/market/MarketRecommend.vue";

const ui = useUiStore();
const vault = useVault();
vault.seedSampleData();

type SortBy = "installs" | "name";

/* 市场源：设置页与市场页共用；桌面端持久化到 config.json */
const sourcesOpen = ref(false);
const offline = ref(false);
const syncing = ref(false);

const MARKET_CACHE_KEY = "xsv2-market-items-v1";
const MARKET_CACHE_MAX_AGE = 30 * 24 * 60 * 60 * 1000;
type MarketCacheEntry = { at: number; lastSync: string; items: MarketItem[] };
const readMarketCache = (): MarketCacheEntry | null => {
  try {
    const raw = localStorage.getItem(MARKET_CACHE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as MarketCacheEntry;
    if (!Array.isArray(parsed.items) || !parsed.items.length) return null;
    if (Date.now() - parsed.at > MARKET_CACHE_MAX_AGE) return null;
    return parsed;
  } catch {
    return null;
  }
};
const cachedMarket = readMarketCache();
const writeMarketCache = (next: MarketItem[], syncedAt: string) => {
  try {
    localStorage.setItem(MARKET_CACHE_KEY, JSON.stringify({
      at: Date.now(),
      lastSync: syncedAt,
      items: next.slice(0, 1000),
    }));
  } catch {
    /* 本地缓存不可用不影响本次市场 */
  }
};


/** 市场条目只来自真实静态源；没有配置源时显示空状态。 */
const items = ref<MarketItem[]>(cachedMarket?.items ?? []);
const fromMarketDTO = (dto: MarketItemDTO, sourceName: string): MarketItem => ({
  id: dto.id,
  name: dto.name,
  desc: dto.description,
  description: dto.description,
  author: dto.author,
  source: sourceName || dto.source,
  official: dto.official,
  installs: dto.installs ? dto.installs.toLocaleString("en-US") : "0",
  tags: [...(dto.tags ?? [])],
  icon: dto.icon || "📦",
  installed: false,
  version: dto.version || "—",
  latest: dto.version || "—",
  slug: dto.slug,
  downloadUrl: dto.downloadUrl,
  repo: dto.repo,
  site: dto.site,
  homepage: dto.homepage,
  // 列表已带上详情缓存里的星标与下载量，不必再等一轮详情请求。
  stars: dto.stars || undefined,
});

/**
 * 这条市场条目对应的库内技能。
 *
 * 只认同源的技能：slug 相同但上游对不上的，是用户自己写的同名技能
 * （安装时会自动加来源后缀避开），不能当成"已安装"去谈更新。
 */
const sameUpstream = (skill: { sourceRepo?: string }, m: MarketItem) => {
  if (!skill.sourceRepo || !m.repo) return false;
  return skill.sourceRepo.toLowerCase() === m.repo.toLowerCase();
};
const installedSkill = (m: MarketItem) => {
  const slug = m.slug || m.name;
  const hit = vault.skills.find((s) => s.slug === slug);
  if (!hit) return undefined;
  // 市场技能，或上游指向同一个仓库，才算这条条目的安装副本。
  if (hit.source === "market" || sameUpstream(hit, m)) return hit;
  return undefined;
};
const isInstalled = (m: MarketItem) => !!installedSkill(m);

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
  if (!hint) return "上游有新内容";
  const when = hint.date ? `（${hint.date.slice(0, 10)}）` : "";
  return hint.message ? `上游新提交${when}：${hint.message}` : `上游有新提交${when}`;
};
const hasUpdate = (m: MarketItem) => {
  const skill = installedSkill(m);
  if (!skill) return false;
  if (upstreamUpdates.value.has(skill.slug)) return true;
  const marketVersion = m.version && m.version !== "—" ? m.version : "";
  return !!marketVersion && skill.version !== marketVersion;
};

const query = ref("");
const sortBy = ref<SortBy>("installs");
/** 排序方向：1 升序，-1 降序；默认安装量降序 */
const sortDir = ref<1 | -1>(-1);

const sortOptions: { key: SortBy; label: string }[] = [
  { key: "installs", label: "安装量" },
  { key: "name", label: "名称" },
];
const sortLabel = computed(() => sortOptions.find((o) => o.key === sortBy.value)?.label || "排序");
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

const installsOf = (value: string) => {
  const num = Number.parseFloat(String(value).replace(/[^\d.]/g, ""));
  if (!Number.isFinite(num)) return 0;
  return String(value).includes("k") ? num * 1000 : num;
};

const installedCount = computed(() => items.value.filter((m) => isInstalled(m)).length);
const updatableCount = computed(() => items.value.filter((m) => hasUpdate(m)).length);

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
/** 资源页的两个顶级页签：市场（来源列表）与推荐（远程清单）。 */
type ResourceTab = "market" | "recommend";
const resourceTab = ref<ResourceTab>("market");
/** 推荐面板实例：页头的「刷新清单」复用它内部的重载逻辑。 */
const recommendRef = ref<{ load: (refresh?: boolean) => Promise<void>; loading: boolean } | null>(null);
const recommendLoading = computed(() => !!recommendRef.value?.loading);
const refreshRecommend = () => {
  void recommendRef.value?.load(true);
};
const installTabs = computed(() => [
  { id: "all" as const, label: "全部", count: items.value.length },
  { id: "installed" as const, label: "已安装", count: installedCount.value },
  { id: "updatable" as const, label: "可更新", count: updatableCount.value },
  { id: "uninstalled" as const, label: "未安装", count: Math.max(0, items.value.length - installedCount.value) },
  { id: "favorite" as const, label: "收藏", count: favoriteCount.value },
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

const visibleItems = computed(() => {
  const q = query.value.trim().toLowerCase();
  const list = items.value.filter((m) => {
    if (installFilter.value === "installed" && !isInstalled(m)) return false;
    if (installFilter.value === "updatable" && !hasUpdate(m)) return false;
    if (installFilter.value === "uninstalled" && isInstalled(m)) return false;
    if (installFilter.value === "favorite" && !favoriteIds.value.has(m.id)) return false;
    if (!q) return true;
    return [m.name, m.author, m.desc, m.source, ...(m.tags || [])]
      .join(" ")
      .toLowerCase()
      .includes(q);
  });

  const dir = sortDir.value;
  const sorted = [...list];
  if (sortBy.value === "name") sorted.sort((a, b) => String(a.name).localeCompare(String(b.name)) * dir);
  else sorted.sort((a, b) => (installsOf(a.installs) - installsOf(b.installs)) * dir);
  return sorted;
});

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

let repoSeq = 0;
let searchTimer: number | undefined;
let searchSeq = 0;
let skillsShSearching = false;
let searchApplied = false;
const searchSkillsSh = async (q: string, seq: number) => {
  const sources = marketSources.value.filter((s) => s.enabled && s.kind === "skills.sh");
  if (!sources.length) {
    if (seq === searchSeq) skillsShSearching = false;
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
  skillsShSearching = false;
  searchApplied = true;
};

watch(query, (value) => {
  if (searchTimer) window.clearTimeout(searchTimer);
  const q = value.trim();
  searchSeq++;
  const seq = searchSeq;
  repoSeq++;
  if (!q) {
    const needsReset = skillsShSearching || searchApplied;
    skillsShSearching = false;
    searchApplied = false;
    if (needsReset) void checkRepos();
    return;
  }
  skillsShSearching = true;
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
const lastSync = ref(cachedMarket?.lastSync || "刚刚");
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
  if (seq !== repoSeq || query.value.trim()) return;
  if (merged.length) {
    items.value = merged;
    searchApplied = false;
    offline.value = false;
    const fetched = lastResult?.fetchedAt ? new Date(lastResult.fetchedAt) : null;
    lastSync.value = fetched && !Number.isNaN(fetched.getTime())
      ? fetched.toLocaleString("zh-CN", { hour12: false })
      : "刚刚";
    writeMarketCache(merged, lastSync.value);
    ui.toast(`已从 ${sources.length} 个市场源载入 ${merged.length} 个技能`, "ok");
    return;
  }
  if (errors.length) {
    offline.value = true;
    ui.toast(`市场源不可用：${errors.join(", ")}；保留当前列表`, "warn");
    return;
  }
  ui.toast("还没有可用的静态市场源，请先在「市场源」里添加 index.json 地址", "info");
};
const manageRepos = () => (sourcesOpen.value = true);

/** 从 GitHub 仓库/目录或 ZIP 网址安装单个技能。 */
type UrlInstallSuccess = { name: string; slug: string };
const urlInstalling = ref(false);
const urlInstallSuccess = ref<UrlInstallSuccess | null>(null);
const installByURL = async () => {
  if (urlInstalling.value) return;
  const raw = await promptAction({
    title: "网址安装",
    message: "支持 GitHub 仓库、技能目录、SKILL.md 或 ZIP 下载地址",
    label: "Skill 网址",
    placeholder: "https://github.com/owner/repo/tree/main/skills/name",
    confirmText: "安装",
    maxLength: 2048,
  });
  if (!raw) return;
  const url = raw.trim();
  if (!/^https?:\/\//i.test(url)) {
    ui.toast("安装失败：只支持 http/https 网址", "warn");
    return;
  }
  urlInstallSuccess.value = null;
  urlInstalling.value = true;
  try {
    const result = await vault.installMarket({ url, slug: "", name: "", version: "", sourceUrl: url, update: false });
    if (!result) {
      ui.toast(`安装失败：${serviceErrorText("无法安装该网址")}`, "warn");
      return;
    }
    const name = result.name || result.slug;
    const version = result.version ? ` v${result.version}` : "";
    urlInstallSuccess.value = { name, slug: result.slug };
    ui.toast(`已安装 ${name}${version}`, "ok");
  } finally {
    urlInstalling.value = false;
  }
};

const onSourcesChange = async (next: MarketSource[]) => {
  await persistMarketSources(next);
  // 删掉当前正在筛的源，回到全部
};

/* ---------- 安装 / 更新 / 卸载 ---------- */
const updateItem = async (m: MarketItem) => {
  if (m.site) {
    const result = await vault.installSiteSkill({ url: m.homepage || `https://skills.sh/site/${m.id}`, update: true });
    if (result) {
      ui.toast(`已更新站点技能 ${m.name} 到 v${result.version}，旧版本已进回收站`, "ok");
      return;
    }
    ui.toast(`站点技能更新失败：${serviceErrorText(m.name)}`, "warn");
    return;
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
      ui.toast(`已更新 ${m.name} 到 v${result.version}，旧版本已进回收站`, "ok");
      return;
    }
    ui.toast(`skills.sh 更新失败：${serviceErrorText(`仓库里找不到 ${m.slug || m.name}`)}`, "warn");
    return;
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
      ui.toast(`已更新 ${m.name} 到 v${result.version}，旧版本已进回收站`, "ok");
      return;
    }
  }
  ui.toast(`${m.name} 没有可用于更新的市场下载地址`, "warn");
};

const update = async (m: MarketItem) => {
  if (busyMarketId.value) return;
  busyMarketId.value = m.id;
  try {
    await updateItem(m);
  } finally {
    busyMarketId.value = null;
  }
};

const updateAll = async () => {
  const list = items.value.filter((m) => hasUpdate(m));
  if (!list.length) {
    ui.toast("当前没有可更新的技能", "info");
    return;
  }
  if (!(await confirmAction(`更新 ${list.length} 个已安装技能？每个旧版本都会先进入回收站。`, {
    title: "更新已安装技能",
    confirmText: "更新",
  }))) return;
  let failed = 0;
  for (const item of list) {
    try {
      await update(item);
    } catch {
      failed++;
    }
  }
  ui.toast(failed ? `更新完成，${failed} 个失败` : `已更新 ${list.length} 个技能`, failed ? "warn" : "ok");
};

const install = async (m: MarketItem) => {
  if (busyMarketId.value) return;
  if (isInstalled(m)) {
    ui.toast(`${m.name} 已在技能库中`, "warn");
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
    `技能库里已经有一个叫「${m.slug || m.name}」的技能，但不是从这条来源装的。\n要覆盖它，还是并存成另一个名字？`,
    [
      {
        value: "suffix",
        label: `并存为 ${suggested || `${m.slug || m.name}_来源后缀`}`,
        hint: "保留原有技能，市场版本另存一份",
      },
      {
        value: "overwrite",
        label: `覆盖 ${m.slug || m.name}`,
        hint: "原技能会先进回收站，可随时还原",
        tone: "danger",
      },
    ],
    { title: "技能同名" },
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
      ui.toast("已取消安装", "info");
      return;
    }
    resolved = choice === "suffix" ? "并存安装" : "覆盖安装";
    result = await installOnce(m, choice);
  }

  if (result) {
    const how = resolved ? `（${resolved}）` : "";
    ui.toast(`已安装 ${result.name || m.name} · v${result.version}${how}，未分发`, "ok");
    return;
  }
  if (m.site) {
    ui.toast(`站点技能安装失败：${serviceErrorText(`${m.name} 的 well-known 索引不可用`)}`, "warn");
    return;
  }
  if (m.repo) {
    ui.toast(`skills.sh 安装失败：${serviceErrorText(`仓库里找不到 ${m.slug || m.name} 或网络错误`)}`, "warn");
    return;
  }
  ui.toast(`${m.name} 安装失败：${serviceErrorText("没有可用的市场下载地址")}`, "warn");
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
  const skill = installedSkill(m);
  if (!skill) {
    uninstalling.value = null;
    return;
  }
  busyMarketId.value = m.id;
  try {
    const result = await vault.uninstallMarket(skill.id);
    if (!result) {
      ui.toast(`卸载失败：无法修改技能库`, "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(`卸载失败：${errors[0]?.message ?? "未知错误"}`, "warn");
      return;
    }
    uninstalling.value = null;
    if (detailItem.value?.id === m.id) detailItem.value = null;
    ui.toast(`已卸载 ${m.name}`, "ok");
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
  const real = installedSkill(m);
  if (real) ui.openSkill(real);
};

const uninstallFromDetail = () => {
  const m = detailItem.value;
  detailItem.value = null;
  if (m) askUninstall(m);
};
</script>

<template>
  <div class="view">
    <!-- 资源页顶级分类：市场 / 推荐，固定在页面最顶部 -->
    <div class="res-tabbar">
      <div class="res-tabs" role="tablist" aria-label="资源分类">
        <button
          class="res-tab"
          :class="{ active: resourceTab === 'market' }"
          type="button"
          role="tab"
          :aria-selected="resourceTab === 'market'"
          @click="resourceTab = 'market'"
        >
          <AppIcon name="market" :size="13" /> 市场
        </button>
        <button
          class="res-tab"
          :class="{ active: resourceTab === 'recommend' }"
          type="button"
          role="tab"
          :aria-selected="resourceTab === 'recommend'"
          @click="resourceTab = 'recommend'"
        >
          <AppIcon name="sparkles" :size="13" /> 推荐
        </button>
      </div>
    </div>

    <!-- 市场：来源列表、筛选与安装 -->
    <div v-if="resourceTab === 'market'" class="res-panel" role="tabpanel" aria-label="市场">
    <!-- 第一行：搜索（左）+ 网址安装等动作（右） -->
    <div ref="toolbarEl" class="mk-bar mk-bar-1" :class="`mk-t${toolbarTier}`">
      <div class="mk-search-wrap">
        <div class="input-wrap mk-search">
          <AppIcon name="search" :size="14" />
          <input
            ref="searchInput"
            v-model="query"
            class="input"
            :placeholder="toolbarTier === 0 ? '搜索…' : '搜索市场…'"
            aria-label="搜索市场"
            @keydown.esc="query = ''"
          />
        </div>
      </div>

      <div v-if="urlInstallSuccess" class="mk-install-ok" role="status">
        <AppIcon name="check" :size="12" />
        <span v-if="toolbarTier > 0">安装成功</span>
        <RouterLink
          class="mk-install-link"
          :to="{ path: '/library', query: { q: urlInstallSuccess.slug } }"
        >{{ toolbarTier > 0 ? "打开技能库查看" : "查看" }}</RouterLink>
      </div>

      <div class="grow"></div>

      <button
        v-if="updatableCount"
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        :data-tip="`更新所有已安装且有新版本的技能（${updatableCount}）`"
        :aria-label="`全部更新 ${updatableCount}`"
        @click="updateAll"
      >
        <AppIcon name="download" :size="15" /><span v-if="toolbarTier > 0">全部更新 {{ updatableCount }}</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        data-tip="从 GitHub 仓库、技能目录或 ZIP 网址安装 Skill"
        aria-label="网址安装"
        :disabled="urlInstalling"
        @click="installByURL"
      >
        <AppIcon name="link" :size="15" /><span v-if="toolbarTier > 0">{{ urlInstalling ? "安装中…" : "网址安装" }}</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        data-tip="检查各市场源是否可用，并刷新缓存"
        aria-label="检查仓库"
        @click="checkRepos(true)"
      >
        <AppIcon name="refresh" :size="15" /><span v-if="toolbarTier > 0">检查仓库</span>
      </button>
      <button
        class="btn"
        type="button"
        :class="{ 'icon-only': toolbarTier === 0 }"
        data-tip="管理市场源与预置来源"
        aria-label="管理市场"
        @click="manageRepos"
      >
        <AppIcon name="settings" :size="15" /><span v-if="toolbarTier > 0">管理市场</span>
      </button>
    </div>

    <!-- 第二行：安装状态（左）+ 排序、视图（右） -->
    <div class="mk-bar mk-bar-2" :class="`mk-t${toolbarTier}`">
      <div class="mk-subtabs" role="tablist" aria-label="安装状态">
        <button
          v-for="tab in installTabs"
          :key="tab.id"
          class="mk-subtab"
          :class="{ active: installFilter === tab.id }"
          type="button"
          role="tab"
          :aria-selected="installFilter === tab.id"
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
          data-tip="排序字段与方向"
          aria-label="排序"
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
            <span>{{ sortDir === -1 ? "改为正序" : "改为倒序" }}</span>
          </button>
        </div>
      </div>

      <!-- 视图：列表 / 卡片 -->
      <div class="mk-view" role="group" aria-label="显示方式">
        <button
          class="icon-btn sm"
          :class="{ on: view === 'list' }"
          type="button"
          aria-label="列表视图"
          data-tip="列表视图"
          @click="view = 'list'"
        >
          <AppIcon name="library" :size="14" />
        </button>
        <button
          class="icon-btn sm"
          :class="{ on: view === 'cards' }"
          type="button"
          aria-label="卡片视图"
          data-tip="卡片视图"
          @click="view = 'cards'"
        >
          <AppIcon name="overview" :size="14" />
        </button>
      </div>
      </div>
    </div>

    <div class="cache-note">
      <span v-if="offline" class="offline-chip">离线 · 显示上次缓存</span>
      <span v-else-if="syncing">正在同步…</span>
      <span v-else>{{ marketSources.filter((s) => s.enabled).length }} 个源 · 上次同步 {{ lastSync }}</span>
      <span class="cache-note-sep">·</span>
      启动优先本地缓存 · 检查仓库时更新 · 安装只写入「技能库」，不会自动分发
    </div>

    <div v-if="offline" class="offline-bar">
      <AppIcon name="alert" :size="13" />
      <span class="offline-text">网络不可用，显示上一次缓存的列表。</span>
      <button class="btn sm offline-retry" type="button" data-tip="重新尝试同步市场源" @click="checkRepos(true)">
        <AppIcon name="refresh" :size="12" /> 重试
      </button>
    </div>

    <div v-if="loading" class="sk-rows mk-skeleton" aria-busy="true" aria-label="正在拉取市场索引">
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
      v-else-if="!visibleItems.length"
      icon="search"
      title="没有符合条件的技能"
      desc="换个关键词，或把来源切回「全部来源」。"
    >
      <button class="btn sm empty-action" type="button" @click="resetFilters">清空筛选</button>
    </EmptyState>

    <div v-else ref="bodyEl" class="mk-body" :class="{ narrow: listNarrow, tiny: listTiny }">
      <!-- 卸载确认：说明会同时删掉已分配的 Skill -->
      <div v-if="uninstalling" class="mk-confirm mk-uninstall">
        <span class="mk-confirm-ico">
          <AppIcon name="trash" :size="13" />
        </span>
        <div class="mk-confirm-copy">
          <strong>卸载 {{ uninstalling.name }}</strong>
          <p class="mk-uninstall-text">卸载会删除技能库和所有已分配的对应 Skill。</p>
        </div>
        <div class="mk-confirm-actions">
          <button class="btn sm" type="button" :disabled="busyMarketId !== null" @click="cancelUninstall">取消</button>
          <button class="btn sm primary" type="button" :disabled="busyMarketId !== null" @click="confirmUninstall">{{ busyMarketId ? "卸载中…" : "卸载" }}</button>
        </div>
      </div>

      <!-- 列表视图 -->
      <div v-if="view === 'list'" class="mk-list" @scroll.passive="onMarketScroll">
        <MarketItemRow
          v-for="m in displayedItems"
          :key="m.id"
          :item="m"
          :installed="isInstalled(m)"
          :version="installedSkill(m)?.version || m.version"
          :updatable="hasUpdate(m)"
          :busy="busyMarketId === m.id"
          :favorite="isFavorite(m)"
          :update-hint="updateHint(m)"
          :note="noteOf(m.id)"
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
          @favorite="toggleFavorite(m)"
          @uninstall="askUninstall(m)"
        />
        <div v-if="remainingItems" class="mk-load-hint">继续滚动加载 · 剩余 {{ remainingItems }} 个</div>
      </div>

      <!-- 卡片视图 -->
      <div v-else class="mk-cards" @scroll.passive="onMarketScroll">
        <MarketItemCard
          v-for="m in displayedItems"
          :key="m.id"
          :item="m"
          :installed="isInstalled(m)"
          :version="installedSkill(m)?.version || m.version"
          :updatable="hasUpdate(m)"
          :busy="busyMarketId === m.id"
          :favorite="isFavorite(m)"
          :update-hint="updateHint(m)"
          :note="noteOf(m.id)"
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
          @favorite="toggleFavorite(m)"
          @uninstall="askUninstall(m)"
        />
        <div v-if="remainingItems" class="mk-load-hint">继续滚动加载 · 剩余 {{ remainingItems }} 个</div>
      </div>
    </div>
    <MarketDetailModal
      v-if="detailItem"
      :item="detailItem"
      :installed="isInstalled(detailItem)"
      :version="installedSkill(detailItem)?.version || detailItem.version"
      :updatable="hasUpdate(detailItem)"
      :favorite="isFavorite(detailItem)"
      :busy="busyMarketId === detailItem.id"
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
    </div>

    <!-- 推荐：远程精选清单 -->
    <div v-else class="res-panel" role="tabpanel" aria-label="推荐">
      <ViewHead>
        编辑精选的技能清单 · 缓存到本地，可离线查看
        <template #actions>
          <button class="btn" type="button" data-tip="重新下载推荐清单" :disabled="recommendLoading" @click="refreshRecommend">
            <span :class="recommendLoading ? 'spin' : ''"><AppIcon name="refresh" :size="15" /></span>
            {{ recommendLoading ? "刷新中…" : "刷新清单" }}
          </button>
        </template>
      </ViewHead>
      <MarketRecommend ref="recommendRef" />
    </div>
  </div>
</template>

<style scoped>
/* .input-wrap 里的搜索图标：AppIcon 外面还有一层 span，需重新定位 */
.input-wrap > .ico {
  position: absolute;
  left: 9px;
  color: var(--text-3);
  pointer-events: none;
}

/* 列表在 .view（overflow:hidden）里要自己滚动 */
.mk-list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

/* 行内简介显示两行，保留可读性 */
.mk-row .mk-desc {
  min-height: 0;
  -webkit-line-clamp: 2;
}

.mk-row .mk-tags {
  margin-top: 5px;
}

/* 高风险安装的二次确认条 */
.mk-confirm {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border-soft);
  background: var(--danger-soft);
}
.mk-confirm-ico {
  width: 24px;
  height: 24px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 7px;
  border: 1px solid var(--border);
  background: var(--panel);
  color: var(--danger);
}
.mk-confirm-copy {
  flex: 1;
  min-width: 0;
  color: var(--text-2);
}
.mk-confirm-copy strong {
  display: block;
  font-size: 11.5px;
  font-weight: 600;
}
.mk-uninstall-text {
  margin: 3px 0 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--text-3);
}

.mk-confirm-copy ul {
  margin: 4px 0 0;
  padding-left: 16px;
  font-size: 10.5px;
  line-height: 1.6;
  color: var(--text-3);
}
.mk-confirm-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

/* 工具条：紧贴页头；分类 / 排序下拉与计数压小一档 */
.toolbar-tight {
  padding-top: 2px;
}

.mk-cat {
  width: 104px;
  height: 27px;
  font-size: 11px;
}

.mk-sort {
  width: 110px;
  height: 27px;
  font-size: 11px;
}

.mk-count {
  font-size: 10.5px;
}

/* 骨架屏两条占位线的宽度 */
.sk-bar-sm {
  width: 38%;
}

.sk-bar-lg {
  width: 62%;
}

.empty {
  padding: 40px 20px;
}

.empty-action {
  margin-top: 10px;
}

/* 离线提示：页面级横幅 + 页头小标 */
.offline-chip {
  margin-left: 4px;
  padding: 0 5px;
  border-radius: 4px;
  background: color-mix(in oklab, var(--warn) 16%, transparent);
  color: var(--warn);
  font-size: 10px;
}

.offline-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin: 0 0 8px;
  padding: 6px 10px;
  border-radius: 7px;
  border: 1px solid color-mix(in oklab, var(--warn) 30%, transparent);
  background: color-mix(in oklab, var(--warn) 8%, transparent);
  color: color-mix(in oklab, var(--warn) 82%, var(--text));
  font-size: 11px;
}

.offline-text {
  flex: 1;
  min-width: 0;
}

.offline-retry {
  flex: none;
  height: 24px;
  padding: 0 8px;
  font-size: 10.5px;
}

/* ---------- 两行工具条：第一行搜索/动作，第二行状态/排序/视图 ---------- */
.mk-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: none;
}

.mk-bar-1 {
  padding: 8px 20px 4px;
}

.mk-bar-2 {
  padding: 2px 20px 6px;
}

.mk-bar > .btn,
.mk-bar > .icon-btn {
  flex: none;
}

/* 两行共用同一条右边界：`.grow` 吃掉剩余宽度，右侧控件始终贴齐 */
.mk-bar > .grow {
  flex: 1 1 auto;
  min-width: 0;
}

/* 第二行右侧控件成组：排序与视图作为一个整体贴右边界 */
.mk-bar-right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

/* 窄窗把右侧动作收成方图标，只留 tooltip */
.mk-bar .icon-only {
  width: 30px;
  padding: 0;
  gap: 0;
  justify-content: center;
}

.mk-sort-desc {
  transform: rotate(180deg);
}

.mk-menu-right {
  left: auto;
  right: 0;
}

.mk-sel {
  position: relative;
  flex: none;
}

.mk-sel-btn {
  gap: 5px;
  white-space: nowrap;
}

.mk-sel-text {
  max-width: 92px;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mk-t0 .mk-sel-text {
  display: none;
}

.mk-dir {
  font-size: 10px;
  color: var(--text-3);
}

.mk-menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 30;
  min-width: 172px;
  max-height: 280px;
  overflow: auto;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: 0 10px 28px rgba(0, 0, 0, 0.14);
}

.mk-menu-item {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 11.5px;
  color: var(--text-2);
  text-align: left;
}

.mk-menu-item:hover {
  background: var(--panel-2);
}

.mk-menu-item.on {
  color: var(--accent);
  background: var(--accent-soft);
}

.mk-menu-sep {
  border: 0;
  border-top: 1px solid var(--border-soft);
  margin: 4px 2px;
}

/* 搜索靠左、最宽 340px；变窄时先压自己的宽度，不动右侧按钮 */
.mk-search-wrap {
  flex: 1 1 180px;
  max-width: 340px;
  min-width: 120px;
  display: flex;
}

.mk-search {
  width: 100%;
  min-width: 0;
}

.mk-t1 .mk-search-wrap {
  max-width: 240px;
}

.mk-t0 .mk-search-wrap {
  flex: 1 1 120px;
  max-width: none;
}

.mk-view {
  display: flex;
  gap: 2px;
  flex: none;
  padding: 2px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel);
}

.mk-view .icon-btn.on {
  background: var(--accent-soft);
  color: var(--accent);
}

.mk-count {
  flex: none;
  white-space: nowrap;
}

/* ---------- 列表 / 卡片 ---------- */
.mk-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.mk-body .mk-list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.mk-row {
  flex-wrap: nowrap;
}

.mk-row .mk-main {
  min-width: 0;
}

.mk-row .mk-name {
  flex-wrap: nowrap;
  min-width: 0;
}

.mk-title {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mk-row .mk-meta {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.mk-row .mk-tags {
  flex-wrap: nowrap;
  overflow: hidden;
}

/* 折叠时介绍必须保留；只收起标签与来源徽标 */
.mk-body.narrow .mk-tags {
  display: none;
}

.mk-body.tiny .mk-meta,
.mk-body.tiny .mk-src {
  display: none;
}

/* 有更新：做成可点的文字按钮 */
.mk-update {
  flex: none;
  padding: 0 7px;
  height: 19px;
  border-radius: 99px;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--accent);
  background: var(--accent-soft);
  white-space: nowrap;
}

.mk-update:hover {
  background: var(--accent-soft-strong);
}

.mk-body.narrow .mk-act-label {
  display: none;
}

.mk-body.narrow .mk-act {
  padding: 0 7px;
}

/* 卡片视图 */
.mk-cards {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 8px 20px 30px;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(236px, 1fr));
  grid-auto-rows: max-content;
  gap: 10px;
  align-content: start;
}
.mk-load-hint {
  padding: 12px 0 4px;
  color: var(--text-4);
  font-size: 10.5px;
  text-align: center;
}
.mk-cards .mk-load-hint { grid-column: 1 / -1; }

/* 资源页顶级分类：胶囊轨道固定在页面最顶部 */
.res-tabbar {
  flex: none;
  padding: 10px 20px 0;
}

.res-tabs {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: var(--panel-3);
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, 0.05);
}

.res-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  padding: 0 14px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: background var(--dur) var(--ease), color var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
}

.res-tab :deep(svg) {
  opacity: 0.62;
  flex: none;
}

.res-tab:hover:not(.active) {
  color: var(--text-2);
  background: color-mix(in oklab, var(--panel) 58%, transparent);
}

.res-tab.active {
  color: var(--text);
  border-color: var(--border-soft);
  background: linear-gradient(180deg, color-mix(in oklab, var(--panel) 88%, #fff), var(--panel));
  box-shadow:
    0 2px 5px -3px rgba(16, 18, 22, 0.35),
    inset 0 1px 0 rgba(255, 255, 255, 0.95);
}

.res-tab.active :deep(svg) {
  opacity: 1;
  color: var(--accent);
}

/* 每个页签的内容独立成区，占满剩余高度 */
.res-panel {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

@media (max-width: 640px) {
  .res-tabbar {
    padding: 8px 12px 0;
  }

  .res-tab {
    padding: 0 11px;
    font-size: 11px;
  }
}

/* 市场页签内的安装状态筛选：次级胶囊，弱于顶级页签 */
.mk-subtabs {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 3px;
  min-width: 0;
  flex: 0 1 auto;
  overflow: hidden;
}

/* 窄档收紧标签内边距，保证四个标签单行放下 */
.mk-t0 .mk-subtab {
  padding: 0 6px;
  gap: 3px;
}

.mk-t0 .mk-subtab-count {
  padding: 0 3px;
}

.mk-subtab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 9px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  color: var(--text-3);
  font-size: 11px;
  /* 标签一律单行：窄窗时压缩计数与内边距，不折行 */
  white-space: nowrap;
  flex: none;
  transition: all var(--dur) var(--ease);
}

.mk-subtab:hover {
  color: var(--text);
  background: var(--panel-2);
}

.mk-subtab.active {
  border-color: var(--border);
  background: var(--panel);
  color: var(--text);
  box-shadow: var(--shadow-sm);
}

.mk-subtab-count {
  display: inline-grid;
  min-width: 16px;
  height: 15px;
  place-items: center;
  padding: 0 4px;
  border-radius: 99px;
  background: var(--panel-3);
  color: var(--text-4);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
}

.mk-subtab.active .mk-subtab-count {
  background: var(--accent-soft);
  color: var(--accent);
}

.mk-install-ok {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 9px;
  border: 1px solid color-mix(in srgb, var(--success) 22%, transparent);
  border-radius: 7px;
  background: var(--success-soft);
  color: var(--success);
  font-size: 10.5px;
  white-space: nowrap;
}

.mk-install-link {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--accent);
  font-size: 10.5px;
  text-decoration: underline;
  text-underline-offset: 2px;
  white-space: nowrap;
}

.mk-install-link:hover {
  color: var(--accent-strong, var(--accent));
}

/* 窄窗口让动作区单独一行，避免安装成功提示把页头说明挤成多行。 */
@media (max-width: 760px) {
  :deep(.view-head) {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  :deep(.vh-actions) {
    width: 100%;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
}
</style>
