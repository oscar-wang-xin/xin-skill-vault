/**
 * 技能库的「可更新」判定：按上游提交比对。
 *
 * skills.sh 的索引与详情页都不提供版本号（version 字段常年为空），没法比版本新旧；
 * 所以改成比「技能目录最后一次提交的 SHA」：安装时记下的 source_commit 与上游当前不同
 * → 有更新（与后端 CheckMarketUpdates 同一套口径）。
 * 没有 sourceRepo / sourceCommit 的技能（本地导入、手动安装）无从判定，跳过。
 */
import type { MarketItem, Skill } from "@/lib/types";
import { t } from "@/i18n";
import { checkMarketUpdates } from "@/services/vault";

export interface MarketUpdate {
  item: MarketItem;
  skill: Skill;
  /** 上游该目录当前提交的 SHA。 */
  commit?: string;
  date?: string;
  message?: string;
  url?: string;
}

/** 上游新提交的短说明：短 SHA · 日期；两者都缺时用「有更新」兜底，避免出现空白徽章或空占位。 */
export function updateCommitLabel(entry: MarketUpdate, fallback: string = t("library.has_update")): string {
  const parts: string[] = [];
  if (entry.commit) parts.push(entry.commit.slice(0, 7));
  if (entry.date) parts.push(entry.date.slice(0, 10));
  return parts.length ? parts.join(" · ") : fallback;
}

/**
 * 给「更新」用的最小市场条目：updateMarketItem 只看 repo + slug + name + path，
 * 有 repo 就走 skills.sh 安装（update: true）重装这个目录。
 * path 用技能记录里的仓库路径（空串 = 仓库根），更新时按它定位，
 * 不再靠目录名去猜——整仓安装的技能 slug 是仓库名，常和 SKILL.md 的 name 对不上。
 */
const itemForSkill = (skill: Skill): MarketItem => ({
  id: `skill:${skill.id}`,
  name: skill.name,
  desc: skill.desc ?? "",
  author: skill.author ?? "",
  source: skill.sourceLabel || "market",
  installs: "0",
  tags: [...(skill.tags ?? [])],
  icon: skill.icon || "📦",
  installed: true,
  version: "—",
  latest: "—",
  slug: skill.slug,
  repo: skill.sourceRepo,
  path: skill.sourcePath ?? "",
  homepage: skill.sourceUrl || undefined,
});

/**
 * 已安装技能里「上游有更新」的项。
 * force 为 true 时跳过后端 6 小时缓存，强制重新问 GitHub（手动「检查更新」用）。
 *
 * 返回 null 表示**这次没问成**（后端不可用 / 请求失败）——调用方不要把它当成
 * 「没有更新」，否则会把侧栏角标误清成 0。
 */
export async function loadMarketUpdates(skills: Skill[], force = false): Promise<MarketUpdate[] | null> {
  const repos = skills
    .filter((skill) => !!skill.sourceRepo && !!skill.sourceCommit)
    .map((skill) => ({
      slug: skill.slug,
      repo: skill.sourceRepo as string,
      path: skill.sourcePath,
      commit: skill.sourceCommit,
    }));
  if (!repos.length) return [];
  const items = await checkMarketUpdates(repos, force);
  if (!items) return null;
  const bySlug = new Map(skills.map((skill) => [skill.slug, skill]));
  const updates: MarketUpdate[] = [];
  for (const item of items) {
    if (!item.hasUpdate) continue;
    const skill = bySlug.get(item.slug);
    if (!skill) continue;
    updates.push({
      item: itemForSkill(skill),
      skill,
      commit: item.commit,
      date: item.date,
      message: item.message,
      url: item.url,
    });
  }
  return updates;
}
