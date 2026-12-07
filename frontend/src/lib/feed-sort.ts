/**
 * 远程清单页的排序与搜索。
 *
 * 资源推荐与提示词技巧共用同一套规则：字段只有「添加日期」和「名称」，
 * 方向合成在排序值里，工具栏因此只需要一个控件。
 */

import { t } from "@/i18n";

export type FeedSort = "created-desc" | "created-asc" | "name-asc" | "name-desc";

/** 选项标签随语言变化，因此用函数而不是常量。 */
export const feedSortOptions = (): ReadonlyArray<{ value: FeedSort; label: string }> => [
  { value: "created-desc", label: t("market.sort_recent") },
  { value: "created-asc", label: t("market.sort_oldest") },
  { value: "name-asc", label: t("market.sort_name_asc") },
  { value: "name-desc", label: t("market.sort_name_desc") },
];

export const DEFAULT_FEED_SORT: FeedSort = "created-desc";

/** 名称比较：按本地语言排序，忽略大小写差异。 */
export function compareFeedName(a: string, b: string): number {
  return a.localeCompare(b, "zh-Hans-CN", { sensitivity: "base", numeric: true });
}

/**
 * 日期比较。
 *
 * 清单里的日期可能是 `2026-12-05`，也可能带时间，按字符串比较即可；
 * 缺日期的条目一律排在最后，不因正倒序改变——它们不是「更早」，只是未知。
 */
export function compareFeedDate(a: string, b: string, direction: 1 | -1): number {
  if (!a && !b) return 0;
  if (!a) return 1;
  if (!b) return -1;
  if (a === b) return 0;
  return a < b ? -direction : direction;
}

/** 按当前排序值重排；不修改入参。 */
export function sortFeed<T>(
  items: readonly T[],
  sort: FeedSort,
  pick: (item: T) => { created: string; name: string },
): T[] {
  const out = items.slice();
  out.sort((a, b) => {
    const left = pick(a);
    const right = pick(b);
    if (sort === "name-asc" || sort === "name-desc") {
      const cmp = compareFeedName(left.name, right.name);
      return sort === "name-asc" ? cmp : -cmp;
    }
    const direction = sort === "created-desc" ? -1 : 1;
    const cmp = compareFeedDate(left.created, right.created, direction);
    if (cmp !== 0) return cmp;
    // 同一天时按名称排，避免每次刷新顺序漂移
    return compareFeedName(left.name, right.name);
  });
  return out;
}

/** 关键词是否命中任意一个字段；空关键词视为全部命中。 */
export function feedMatches(query: string, fields: ReadonlyArray<string | undefined>): boolean {
  const needle = query.trim().toLowerCase();
  if (!needle) return true;
  return fields.some((field) => (field || "").toLowerCase().includes(needle));
}