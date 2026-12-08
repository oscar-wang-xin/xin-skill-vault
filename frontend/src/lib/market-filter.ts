/**
 * 市场列表的筛选与排序。
 *
 * 纯函数，便于单测；页面只负责把当前筛选条件与收藏集合传进来。
 */
import type { MarketItem } from "@/lib/types";

export type MarketInstallFilter = "all" | "installed" | "updatable" | "uninstalled" | "favorite";
export type MarketSortBy = "installs" | "name";

export interface MarketFilterOptions {
  query: string;
  installFilter: MarketInstallFilter;
  sortBy: MarketSortBy;
  sortDir: 1 | -1;
  /** 已收藏条目的 id 集合。 */
  favoriteIds: Set<string>;
  isInstalled: (item: MarketItem) => boolean;
  hasUpdate: (item: MarketItem) => boolean;
}

/**
 * 下载量文本 → 数值："12,345" → 12345、"1.2k" → 1200；无法解析时按 0 处理。
 */
export const installsOf = (value: string | number | undefined): number => {
  if (typeof value === "number") return Number.isFinite(value) ? value : 0;
  const raw = String(value ?? "");
  const num = Number.parseFloat(raw.replace(/[^\d.]/g, ""));
  if (!Number.isFinite(num)) return 0;
  return raw.includes("k") ? num * 1000 : num;
};

/** 按关键词、安装状态筛选后再排序；搜索结果同样参与排序。 */
export const filterAndSortMarket = (items: MarketItem[], options: MarketFilterOptions): MarketItem[] => {
  const q = options.query.trim().toLowerCase();
  const keep = items.filter((item) => {
    if (options.installFilter === "installed" && !options.isInstalled(item)) return false;
    if (options.installFilter === "updatable" && !options.hasUpdate(item)) return false;
    if (options.installFilter === "uninstalled" && options.isInstalled(item)) return false;
    if (options.installFilter === "favorite" && !options.favoriteIds.has(item.id)) return false;
    if (!q) return true;
    return [item.name, item.author, item.desc, item.source, ...(item.tags || [])]
      .join(" ")
      .toLowerCase()
      .includes(q);
  });

  const sorted = [...keep];
  const dir = options.sortDir;
  if (options.sortBy === "name") {
    sorted.sort((a, b) => String(a.name).localeCompare(String(b.name)) * dir);
  } else {
    sorted.sort((a, b) => (installsOf(a.installs) - installsOf(b.installs)) * dir);
  }
  return sorted;
};
