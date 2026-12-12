/**
 * 提示词搜索：标题、标签、以及**所有版本**的标题与正文。
 *
 * 只匹配展示版本会漏掉旧版本里的内容 —— 置顶或新增版本之后，
 * 原来那版正文就再也搜不到了。
 */
export interface PromptSearchTarget {
  title: string;
  tags: readonly string[];
  versions: ReadonlyArray<{ title?: string; body?: string; version?: number }>;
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

/** 命中的位置与片段：用来在卡片上说明「为什么这条被搜出来」。 */
export interface PromptHit {
  where: "title" | "tag" | "version" | "body";
  /** 命中版本号；标题与标签命中时为空。 */
  version?: number;
  text: string;
  /** 片段是否被截断过（用于决定要不要加省略号）。 */
  clipped: boolean;
}

function snippet(text: string, at: number, length: number, context: number): { text: string; clipped: boolean } {
  const start = Math.max(0, at - context);
  const end = Math.min(text.length, at + length + context);
  const head = text.slice(start, end).replace(/\s+/g, " ").trim();
  return { text: head, clipped: start > 0 || end < text.length };
}

/**
 * 找出第一个命中位置并返回上下文片段（按标题 → 标签 → 各版本标题 → 各版本正文的顺序）。
 *
 * 与 promptMatches 的判定顺序一致，保证「能搜到」和「显示命中」不会互相矛盾。
 */
export function promptHit(target: PromptSearchTarget, query: string, context = 28): PromptHit | null {
  const q = String(query || "").trim().toLowerCase();
  if (!q) return null;

  const title = String(target.title || "");
  const titleAt = title.toLowerCase().indexOf(q);
  if (titleAt >= 0) {
    return { where: "title", text: title, clipped: false };
  }

  for (const tag of target.tags || []) {
    const value = String(tag);
    if (value.toLowerCase().includes(q)) {
      return { where: "tag", text: value, clipped: false };
    }
  }

  for (const v of target.versions || []) {
    const vTitle = String(v.title || "");
    if (vTitle.toLowerCase().includes(q)) {
      return { where: "version", version: v.version, text: vTitle, clipped: false };
    }
  }
  for (const v of target.versions || []) {
    const body = String(v.body || "");
    const at = body.toLowerCase().indexOf(q);
    if (at >= 0) {
      const { text, clipped } = snippet(body, at, q.length, context);
      return { where: "body", version: v.version, text, clipped };
    }
  }
  return null;
}
