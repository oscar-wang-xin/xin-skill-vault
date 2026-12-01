<script setup lang="ts">
/**
 * 市场页：来源筛选、搜索、排序、列表/卡片视图与安装/卸载。
 * 示例数据来自 lib/sample-data；安装状态由仓库 store 统一维护。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { RouterLink } from "vue-router";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";

import type { MarketItem } from "@/lib/types";
import { tagOf } from "@/lib/tags";
import { getMarketDetails, listMarket, serviceErrorText, type MarketItemDTO } from "@/services/vault";
import { loadMarketSources, marketSources, persistMarketSources } from "@/lib/market-sources";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import MarketSources, { type MarketSource } from "@/components/MarketSources.vue";
import MarketItemCard from "@/components/market/MarketItemCard.vue";
import MarketItemRow from "@/components/market/MarketItemRow.vue";
import MarketDetailModal from "@/components/market/MarketDetailModal.vue";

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

type Source = "all" | string;
const source = ref<Source>("all");
const sourceLabel = (id: Source) =>
  id === "all" ? "全部来源" : marketSources.value.find((s) => s.name === id)?.name || id;
/** 页签：全部 + 已启用的源 */
const sourceTabs = computed<Source[]>(() => ["all", ...marketSources.value.filter((s) => s.enabled).map((s) => s.name)]);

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
});

/** 市场条目的安装状态来自唯一数据源，不再各页存一份 */
const installedSkill = (m: MarketItem) => vault.skills.find((s) => s.slug === (m.slug || m.name));
const isInstalled = (m: MarketItem) => !!installedSkill(m);
const hasUpdate = (m: MarketItem) => {
  const skill = installedSkill(m);
  if (!skill) return false;
  const marketVersion = m.version && m.version !== "—" ? m.version : "";
  return (!!marketVersion && skill.version !== marketVersion)
    || (!!skill.latest && skill.latest !== skill.version);
};

const query = ref("");
const category = ref("all");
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

const menu = ref<"source" | "category" | "sort" | null>(null);
const searchOpen = ref(false);
const searchInput = ref<HTMLInputElement | null>(null);

const toggleMenu = (key: "source" | "category" | "sort") => {
  menu.value = menu.value === key ? null : key;
  searchOpen.value = false;
};
const pickSource = (s: Source) => {
  source.value = s;
  menu.value = null;
};
const pickCategory = (c: string) => {
  category.value = c;
  menu.value = null;
};
/** bodyEl 在 v-else 里，首屏加载完才存在，需要重新挂观察 */
const observeBody = () => {
  if (!bodyEl.value || !bodyRo) return;
  bodyRo.disconnect();
  bodyRo.observe(bodyEl.value);
  listNarrow.value = bodyEl.value.clientWidth < 860;
  listTiny.value = bodyEl.value.clientWidth < 700;
};

const openSearch = async () => {
  searchOpen.value = true;
  menu.value = null;
  await nextTick();
  searchInput.value?.focus();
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
  searchOpen.value = false;
};

const uninstalling = ref<MarketItem | null>(null);
const detailItem = ref<MarketItem | null>(null);
const busyMarketId = ref<string | null>(null);

const installsOf = (value: string) => {
  const num = Number.parseFloat(String(value).replace(/[^\d.]/g, ""));
  if (!Number.isFinite(num)) return 0;
  return String(value).includes("k") ? num * 1000 : num;
};

const categories = computed(() => {
  const set = new Set<string>();
  for (const m of items.value) for (const t of m.tags || []) set.add(t);
  return [...set].sort((a, b) => a.localeCompare(b, "zh-CN"));
});

const countOf = (s: Source) =>
  s === "all" ? items.value.length : items.value.filter((m) => m.source === s).length;

const installedCount = computed(() => items.value.filter((m) => isInstalled(m)).length);
const updatableCount = computed(() => items.value.filter((m) => hasUpdate(m)).length);

type InstallFilter = "all" | "installed" | "updatable" | "uninstalled";
const installFilter = ref<InstallFilter>("all");
const installTabs = computed(() => [
  { id: "all" as const, label: "全部", count: items.value.length },
  { id: "installed" as const, label: "已安装", count: installedCount.value },
  { id: "updatable" as const, label: "可更新", count: updatableCount.value },
  { id: "uninstalled" as const, label: "未安装", count: Math.max(0, items.value.length - installedCount.value) },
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
const prefetchMarketDetails = async () => {
  const candidates = items.value.filter((m) => {
    if (!isSkillsShItem(m)) return false;
    const url = m.homepage as string;
    return !m.desc || m.stars === undefined || !detailRevalidated.has(url);
  });
  if (!candidates.length) return;

  const urls: string[] = [];
  for (const m of candidates) {
    const url = m.homepage as string;
    const cached = detailCache[url];
    if (cached) applyDetail(m, cached);
    if (!detailLoading.has(url) && !detailRevalidated.has(url)) urls.push(url);
  }
  const unique = [...new Set(urls)];
  if (!unique.length) return;
  unique.forEach((url) => detailLoading.add(url));
  try {
    // 列表加载后主动补齐全部详情，不依赖滚动；仍按 60 个一批，避免一次压垮来源。
    for (let offset = 0; offset < unique.length; offset += 60) {
      const chunk = unique.slice(offset, offset + 60);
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
    }
    writeMarketCache(items.value, lastSync.value);
  } finally {
    unique.forEach((url) => {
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
    if (source.value !== "all" && m.source !== source.value) return false;
    if (installFilter.value === "installed" && !isInstalled(m)) return false;
    if (installFilter.value === "updatable" && !hasUpdate(m)) return false;
    if (installFilter.value === "uninstalled" && isInstalled(m)) return false;
    if (category.value !== "all" && !(m.tags || []).includes(category.value)) return false;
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

watch(
  () => items.value.map((m) => m.homepage || m.id).join("|"),
  () => { void prefetchMarketDetails(); },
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

watch([query, category, source, sortBy, sortDir, view, installFilter], () => { pageLimit.value = PAGE_SIZE; });

const resetFilters = () => {
  source.value = "all";
  query.value = "";
  category.value = "all";
  installFilter.value = "all";
  sortBy.value = "installs";
  sortDir.value = -1;
};


/* ---------- 页头动作 ---------- */
const lastSync = ref(cachedMarket?.lastSync || "刚刚");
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
    observeBody();
    const w = toolbarEl.value?.clientWidth ?? 0;
    toolbarTier.value = w >= 820 ? 2 : w >= 560 ? 1 : 0;
  })();

  toolbarRo = new ResizeObserver(([entry]) => {
    const w = entry.contentRect.width;
    toolbarTier.value = w >= 820 ? 2 : w >= 560 ? 1 : 0;
  });
  if (toolbarEl.value) toolbarRo.observe(toolbarEl.value);

  bodyRo = new ResizeObserver(([entry]) => {
    const w = entry.contentRect.width;
    listNarrow.value = w < 860;
    listTiny.value = w < 700;
  });
  observeBody();

  document.addEventListener("click", onDocClick);
  document.addEventListener("keydown", onKeydown);
});

watch([loading, view], async () => {
  await nextTick();
  observeBody();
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
  if (source.value !== "all" && !next.some((s) => s.enabled && s.name === source.value)) source.value = "all";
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

const finishInstall = async (m: MarketItem) => {
  if (m.site) {
    const result = await vault.installSiteSkill({ url: m.homepage || `https://skills.sh/site/${m.id}`, update: false });
    if (result) {
      ui.toast(`已安装站点技能 ${m.name} · v${result.version}（未分发）`, "ok");
      return;
    }
    ui.toast(`站点技能安装失败：${serviceErrorText(`${m.name} 的 well-known 索引不可用`)}`, "warn");
    return;
  }
  if (m.repo) {
    const result = await vault.installSkillsSh({
      source: m.repo,
      skillId: m.slug || m.name,
      name: m.name,
      version: m.version === "—" ? "" : m.version,
      update: false,
    });
    if (result) {
      ui.toast(`已安装 ${m.name} · v${result.version}（来自 skills.sh，未分发）`, "ok");
      return;
    }
    ui.toast(`skills.sh 安装失败：${serviceErrorText(`仓库里找不到 ${m.slug || m.name} 或网络错误`)}`, "warn");
    return;
  }
  if (m.downloadUrl) {
    const result = await vault.installMarket({
      url: m.downloadUrl,
      slug: m.slug || m.name,
      name: m.name,
      version: m.version,
      sourceUrl: m.homepage || m.source,
      update: false,
    });
    if (result) {
      ui.toast(`已安装 ${m.name} · v${result.version}（未分发，需要时去技能库手动分发）`, "ok");
      return;
    }
  }
  ui.toast(`${m.name} 安装失败：没有可用的市场下载地址`, "warn");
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
    <ViewHead>
      {{ marketSources.filter((s) => s.enabled).length }} 个源
      <span v-if="offline" class="offline-chip">离线 · 显示上次缓存</span>
      <span v-else-if="syncing"> · 正在同步…</span>
      <span v-else> · 上次同步 {{ lastSync }} · 启动优先本地缓存</span>
      <template #actions>
        <button v-if="updatableCount" class="btn" type="button" data-tip="更新所有已安装且有新版本的技能" @click="updateAll">
          <AppIcon name="download" :size="15" /> 全部更新 {{ updatableCount }}
        </button>
        <div v-if="urlInstallSuccess" class="mk-install-ok" role="status">
          <AppIcon name="check" :size="12" />
          <span>安装成功</span>
          <RouterLink
            class="mk-install-link"
            :to="{ path: '/library', query: { q: urlInstallSuccess.slug } }"
          >打开技能库查看</RouterLink>
        </div>
        <button
          class="btn"
          type="button"
          data-tip="从 GitHub 仓库、技能目录或 ZIP 网址安装 Skill"
          :disabled="urlInstalling"
          @click="installByURL"
        >
          <AppIcon name="link" :size="15" /> {{ urlInstalling ? "安装中…" : "网址安装" }}
        </button>
        <button class="btn" type="button" data-tip="检查各市场源是否可用，并刷新缓存" @click="checkRepos(true)">
          <AppIcon name="refresh" :size="15" /> 检查仓库
        </button>
        <button class="btn" type="button" data-tip="管理市场源与预置来源" @click="manageRepos">
          <AppIcon name="settings" :size="15" /> 管理市场
        </button>
      </template>
    </ViewHead>

    <div class="mk-tabs" role="tablist" aria-label="市场分类">
      <button
        v-for="tab in installTabs"
        :key="tab.id"
        class="mk-tab"
        :class="{ active: installFilter === tab.id }"
        type="button"
        role="tab"
        :aria-selected="installFilter === tab.id"
        @click="installFilter = tab.id"
      >
        {{ tab.label }}<span class="mk-tab-count">{{ tab.count }}</span>
      </button>
    </div>

    <div
      ref="toolbarEl"
      class="toolbar toolbar-tight mk-toolbar"
      :class="[`mk-t${toolbarTier}`, { searching: searchOpen }]"
    >
      <!-- 来源 -->
      <div class="mk-sel">
        <button
          class="btn sm mk-sel-btn"
          type="button"
          :aria-expanded="menu === 'source'"
          data-tip="按市场源筛选"
          @click.stop="toggleMenu('source')"
        >
          <AppIcon name="market" :size="13" />
          <span class="mk-sel-text">{{ sourceLabel(source) }}</span>
          <span class="chip-count">{{ countOf(source) }}</span>
          <AppIcon name="chevronDown" :size="12" />
        </button>
        <div v-if="menu === 'source'" class="mk-menu" role="menu">
          <button
            v-for="s in sourceTabs"
            :key="s"
            class="mk-menu-item"
            :class="{ on: source === s }"
            type="button"
            role="menuitem"
            @click="pickSource(s)"
          >
            <span>{{ sourceLabel(s) }}</span>
            <span class="muted">{{ countOf(s) }}</span>
          </button>
        </div>
      </div>

      <!-- 分类 -->
      <div class="mk-sel">
        <button
          class="btn sm mk-sel-btn"
          type="button"
          :aria-expanded="menu === 'category'"
          data-tip="按标签筛选"
          @click.stop="toggleMenu('category')"
        >
          <AppIcon name="tag" :size="13" />
          <span class="mk-sel-text">{{ category === "all" ? "全部标签" : tagOf(category).name }}</span>
          <AppIcon name="chevronDown" :size="12" />
        </button>
        <div v-if="menu === 'category'" class="mk-menu" role="menu">
          <button class="mk-menu-item" :class="{ on: category === 'all' }" type="button" @click="pickCategory('all')">
            <span>全部标签</span>
          </button>
          <button
            v-for="c in categories"
            :key="c"
            class="mk-menu-item"
            :class="{ on: category === c }"
            type="button"
            @click="pickCategory(c)"
          >
            <span>{{ tagOf(c).name }}</span>
          </button>
        </div>
      </div>

      <!-- 搜索：窄了收成图标，点开浮层输入 -->
      <div class="mk-search-wrap">
        <div v-show="toolbarTier > 0 || searchOpen" class="input-wrap mk-search">
          <AppIcon name="search" :size="14" />
          <input
            ref="searchInput"
            v-model="query"
            class="input"
            placeholder="搜索市场…"
            @keydown.esc="query = ''"
          />
        </div>
        <button
          v-if="toolbarTier === 0 && !searchOpen"
          class="btn sm mk-icon-btn"
          type="button"
          data-tip="搜索市场"
          aria-label="搜索市场"
          @click.stop="openSearch"
        >
          <AppIcon name="search" :size="14" />
        </button>
      </div>

      <!-- 排序：字段 + 方向 -->
      <div class="mk-sel">
        <button
          class="btn sm mk-sel-btn"
          type="button"
          :aria-expanded="menu === 'sort'"
          :data-tip="`排序：${sortLabel} · ${sortDir === 1 ? '升序' : '降序'}`"
          @click.stop="toggleMenu('sort')"
        >
          <span class="mk-sel-text">{{ sortLabel }}</span>
          <span class="mk-dir">{{ sortDir === 1 ? "↑" : "↓" }}</span>
        </button>
        <div v-if="menu === 'sort'" class="mk-menu" role="menu">
          <button
            v-for="opt in sortOptions"
            :key="opt.key"
            class="mk-menu-item"
            :class="{ on: sortBy === opt.key }"
            type="button"
            @click="setSort(opt.key)"
          >
            <span>{{ opt.label }}</span>
            <span class="muted">{{ sortBy === opt.key ? (sortDir === 1 ? "↑" : "↓") : "" }}</span>
          </button>
          <div class="mk-menu-sep"></div>
          <button class="mk-menu-item" type="button" @click="sortDir = sortDir === 1 ? -1 : 1">
            <span>方向</span>
            <span class="muted">{{ sortDir === 1 ? "升序 ↑" : "降序 ↓" }}</span>
          </button>
        </div>
      </div>

      <!-- 列表 / 卡片 -->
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

      <div class="grow"></div>
      <span v-if="toolbarTier >= 2" class="muted mk-count">已安装 {{ installedCount }} / {{ items.length }}</span>
    </div>

    <div class="cache-note">
      来自 {{ sourceLabel(source) }} 的技能 · 启动优先本地缓存 · 检查仓库时更新 · 安装只写入「技能库」，不会自动分发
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
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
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
          @install="install(m)"
          @update="update(m)"
          @open="openInstalled(m)"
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
      :busy="busyMarketId === detailItem.id"
      @close="closeMarketDetail"
      @install="install(detailItem)"
      @update="update(detailItem)"
      @uninstall="uninstallFromDetail"
      @open-library="openLibraryFromDetail"
    />
    <MarketSources
      :open="sourcesOpen"
      :sources="marketSources"
      @close="sourcesOpen = false"
      @change="onSourcesChange"
    />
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

.mk-search {
  width: 240px;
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

/* ---------- 顶部工具条：单行，窄了收成图标 ---------- */
.mk-toolbar {
  flex-wrap: nowrap;
  gap: 8px;
  overflow: visible;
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

.mk-search-wrap {
  flex: 1 1 200px;
  min-width: 0;
  display: flex;
}

.mk-search {
  width: 100%;
  min-width: 0;
}

.mk-t0 .mk-search-wrap {
  flex: 0 0 auto;
}

.mk-t0.searching .mk-search-wrap {
  flex: 1 1 150px;
}

.mk-icon-btn {
  width: 28px;
  padding: 0;
  justify-content: center;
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

.mk-tabs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  padding: 8px 20px 2px;
  flex: none;
}

.mk-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 11px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  color: var(--text-3);
  font-size: 11.5px;
  transition: all var(--dur) var(--ease);
}

.mk-tab:hover {
  color: var(--text);
  background: var(--panel-2);
}

.mk-tab.active {
  border-color: var(--border);
  background: var(--panel);
  color: var(--text);
  box-shadow: var(--shadow-sm);
}

.mk-tab-count {
  display: inline-grid;
  min-width: 17px;
  height: 16px;
  place-items: center;
  padding: 0 4px;
  border-radius: 99px;
  background: var(--panel-3);
  color: var(--text-4);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
}

.mk-tab.active .mk-tab-count {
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
