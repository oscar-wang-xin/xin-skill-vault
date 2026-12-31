/**
 * 市场列表的本地快照：读写 localStorage、把后端 DTO 映射成界面模型。
 *
 * 缓存的意义是首屏立刻有内容：后端抓取回来之前先渲染上次的列表，
 * 抓取成功后再覆盖。超过 30 天的快照直接丢弃，避免展示早已下架的条目。
 */
import { t } from "@/i18n";
import type { MarketItem } from "@/lib/types";
import type { MarketItemDTO } from "@/services/vault";

const MARKET_CACHE_KEY = "xsv2-market-items-v1";
const MARKET_CACHE_MAX_AGE = 30 * 24 * 60 * 60 * 1000;

export type MarketCacheEntry = { at: number; lastSync: string; items: MarketItem[] };

/** 读取可用的本地快照；内容为空、结构不符或过期都返回 null。 */
export const readMarketCache = (): MarketCacheEntry | null => {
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

/** 写入快照；本地存储不可用不影响本次浏览。 */
export const writeMarketCache = (next: MarketItem[], syncedAt: string) => {
  try {
    localStorage.setItem(
      MARKET_CACHE_KEY,
      JSON.stringify({ at: Date.now(), lastSync: syncedAt, items: next.slice(0, 1000) }),
    );
  } catch {
    /* 本地缓存不可用不影响本次市场 */
  }
};

/** 上次同步时间：没有快照时显示「刚刚」，由调用方在抓取后覆盖。 */
export const initialLastSync = (cached: MarketCacheEntry | null) => cached?.lastSync || t("market.just");

/** 后端 DTO → 界面模型。列表已带详情缓存里的星标与下载量，不必再等一轮请求。 */
export const fromMarketDTO = (dto: MarketItemDTO, sourceName: string): MarketItem => ({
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
  stars: dto.stars || undefined,
});

/**
 * 这条市场条目对应的库内技能。
 *
 * 只认同源的技能：slug 相同但上游对不上的，是用户自己写的同名技能
 * （安装时会自动加来源后缀避开），不能当成「已安装」去谈更新。
 */
export const matchInstalledSkill = <T extends { slug: string; source: string; sourceRepo?: string }>(
  m: MarketItem,
  skills: T[],
): T | undefined => {
  const slug = m.slug || m.name;
  const hit = skills.find((s) => s.slug === slug);
  if (!hit) return undefined;
  // 市场技能，或上游指向同一个仓库，才算这条条目的安装副本。
  const sameUpstream = !!hit.sourceRepo && !!m.repo && hit.sourceRepo.toLowerCase() === m.repo.toLowerCase();
  return hit.source === "market" || sameUpstream ? hit : undefined;
};

/**
 * 技能库里是否已有同 slug 的条目——不管它是从市场装的、网址装的，还是手动放进去的。
 *
 * 只用于把「安装」按钮换成禁用的「已安装」：同 slug 但非同源的技能不能再被市场
 * 「安装」一份（否则要么冲突、要么并存出两份）。更新 / 卸载仍按 matchInstalledSkill
 * 的同源判定，别拿这个函数去驱动它们。
 */
export const vaultHasSkillSlug = <T extends { slug: string }>(m: MarketItem, skills: T[]): boolean => {
  const slug = m.slug || m.name;
  if (!slug) return false;
  return skills.some((s) => s.slug === slug);
};
