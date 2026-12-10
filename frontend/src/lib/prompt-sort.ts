import type { PromptRecord } from "@/lib/sample-data";

export type PromptSortBy = "updated" | "created" | "name" | "category";
export type SortDir = "asc" | "desc";

/**
 * 卡片默认排序用的更新时间。
 *
 * 用提示词级的 updated（后端取所有版本里最晚的写入时间），
 * 而不是展示版本的时间——置顶一个旧版本后，展示版本会变旧，
 * 但这条提示词确实刚更新过。
 */
const updatedOf = (p: PromptRecord) => String(p.updated || p.versions[0]?.at || "");

/**
 * 排序提示词卡片。
 *
 * 置顶优先于一切排序字段：多条置顶按 pinnedAt 倒序，最后置顶的排最前；
 * 未置顶的按用户选择的字段排序。取消置顶后自然回落到下面的规则。
 */
export function sortPrompts(
  items: PromptRecord[],
  sortBy: PromptSortBy,
  sortDir: SortDir,
  categoryOf: (p: PromptRecord) => string,
): PromptRecord[] {
  const dir = sortDir === "asc" ? 1 : -1;
  return [...items].sort((a, b) => {
    if (!!a.pinned !== !!b.pinned) return a.pinned ? -1 : 1;
    if (a.pinned && b.pinned && a.pinnedAt !== b.pinnedAt) {
      return String(b.pinnedAt || "").localeCompare(String(a.pinnedAt || ""));
    }
    let r: number;
    if (sortBy === "name") r = a.title.localeCompare(b.title, "zh-CN");
    else if (sortBy === "category") r = categoryOf(a).localeCompare(categoryOf(b), "zh-CN");
    else if (sortBy === "created") r = String(a.created).localeCompare(String(b.created));
    else r = updatedOf(a).localeCompare(updatedOf(b));
    if (r === 0) r = a.title.localeCompare(b.title, "zh-CN");
    return r * dir;
  });
}
