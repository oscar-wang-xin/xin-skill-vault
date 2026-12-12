/**
 * 提示词搜索：标题、标签、以及**所有版本**的标题与正文。
 *
 * 只匹配展示版本会漏掉旧版本里的内容 —— 置顶或新增版本之后，
 * 原来那版正文就再也搜不到了。
 */
export interface PromptSearchTarget {
  title: string;
  tags: readonly string[];
  versions: ReadonlyArray<{ title?: string; body?: string }>;
}

export function promptMatches(target: PromptSearchTarget, query: string): boolean {
  const q = String(query || "").trim().toLowerCase();
  if (!q) return true;
  if (String(target.title || "").toLowerCase().includes(q)) return true;
  if ((target.tags || []).some((tag) => String(tag).toLowerCase().includes(q))) return true;
  return (target.versions || []).some(
    (v) =>
      String(v.title || "").toLowerCase().includes(q) ||
      String(v.body || "").toLowerCase().includes(q),
  );
}
