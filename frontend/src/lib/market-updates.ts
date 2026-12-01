import { loadMarketSources, marketSources } from "@/lib/market-sources";
import type { MarketItem, Skill } from "@/lib/types";
import { listMarket, type MarketItemDTO } from "@/services/vault";

export interface MarketUpdate {
  item: MarketItem;
  skill: Skill;
}

const toItem = (dto: MarketItemDTO, sourceName: string): MarketItem => ({
  id: dto.id,
  name: dto.name,
  desc: dto.description,
  description: dto.description,
  author: dto.author,
  source: sourceName || dto.source,
  official: dto.official,
  installs: String(dto.installs ?? 0),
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

const hasUpdate = (item: MarketItem, skill: Skill) => {
  const marketVersion = item.version && item.version !== "—" ? item.version : "";
  return (!!marketVersion && skill.version !== marketVersion)
    || (!!skill.latest && skill.latest !== skill.version);
};

/** 读取已安装技能在已启用市场源中的可更新项。 */
export async function loadMarketUpdates(skills: Skill[], refresh = false): Promise<MarketUpdate[]> {
  await loadMarketSources();
  const sources = marketSources.value.filter((source) => source.enabled);
  if (!sources.length) return [];
  const bySlug = new Map(skills.map((skill) => [skill.slug, skill]));
  const updates: MarketUpdate[] = [];
  const seen = new Set<string>();
  for (const source of sources) {
    const result = await listMarket({
      sourceUrl: source.url,
      query: "",
      limit: 0,
      refresh,
    });
    if (!result) continue;
    for (const dto of result.items ?? []) {
      const item = toItem(dto, source.name);
      const slug = item.slug || item.name;
      if (seen.has(slug)) continue;
      seen.add(slug);
      const skill = bySlug.get(slug);
      if (skill && hasUpdate(item, skill)) updates.push({ item, skill });
    }
  }
  return updates;
}
