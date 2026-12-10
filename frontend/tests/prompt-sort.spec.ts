import { describe, expect, it } from "vitest";
import type { PromptRecord } from "@/lib/sample-data";
import { sortPrompts } from "@/lib/prompt-sort";

const card = (over: Partial<PromptRecord>): PromptRecord => ({
  id: over.id || over.title || "p",
  title: "标题",
  category: "未分类",
  created: "2026-12-01 10:00",
  updated: "2026-12-01 10:00",
  tags: [],
  versions: [{ tag: "v1", at: "2026-12-01 10:00", title: "标题", category: "未分类", tags: [], body: "" }],
  ...over,
});

const byCategory = (p: PromptRecord) => p.category;

describe("sortPrompts", () => {
  it("未置顶时按更新时间倒序", () => {
    // 「更新时间」是提示词级的 updated，后端取所有版本里最晚的写入时间。
    const a = card({ id: "a", title: "A", updated: "2026-12-03 10:00" });
    const b = card({ id: "b", title: "B", updated: "2026-12-02 10:00" });
    const c = card({ id: "c", title: "C", updated: "2026-12-01 10:00" });
    const out = sortPrompts([c, a, b], "updated", "desc", byCategory);
    expect(out.map((p) => p.id)).toEqual(["a", "b", "c"]);
  });

  it("置顶旧版本不影响这条提示词的更新排序", () => {
    // 展示版本是旧的（v1 被置顶），但 updated 是刚写过的，应排在前面。
    const fresh = card({
      id: "fresh", title: "刚更新", updated: "2026-12-10 10:00",
      versions: [{ tag: "v1", at: "2026-01-01 10:00", title: "刚更新", category: "未分类", tags: [], body: "" }],
    });
    const stale = card({ id: "stale", title: "很久没动", updated: "2026-11-01 10:00" });
    const out = sortPrompts([stale, fresh], "updated", "desc", byCategory);
    expect(out.map((p) => p.id)).toEqual(["fresh", "stale"]);
  });

  it("置顶卡片排在最前，与排序字段无关", () => {
    const a = card({ id: "a", title: "A", updated: "2026-12-09 10:00" });
    const b = card({ id: "b", title: "B", updated: "2026-12-01 10:00", pinned: true, pinnedAt: "2026-12-10T00:00:00Z" });
    const out = sortPrompts([a, b], "name", "asc", byCategory);
    expect(out.map((p) => p.id)).toEqual(["b", "a"]);
  });

  it("多条置顶按置顶时间倒序，最后置顶的在最前", () => {
    const a = card({ id: "a", pinned: true, pinnedAt: "2026-12-10T01:00:00Z" });
    const b = card({ id: "b", pinned: true, pinnedAt: "2026-12-10T03:00:00Z" });
    const c = card({ id: "c", pinned: true, pinnedAt: "2026-12-10T02:00:00Z" });
    const d = card({ id: "d" });
    const out = sortPrompts([a, b, c, d], "updated", "desc", byCategory);
    expect(out.map((p) => p.id)).toEqual(["b", "c", "a", "d"]);
  });

  it("取消置顶后回落到普通排序", () => {
    const a = card({ id: "a", title: "A" });
    const b = card({ id: "b", title: "B" });
    const pinned = card({ id: "p", title: "P", pinned: true, pinnedAt: "2026-12-10T03:00:00Z" });
    expect(sortPrompts([a, b, pinned], "name", "asc", byCategory).map((p) => p.id)).toEqual(["p", "a", "b"]);

    const unpinned = { ...pinned, pinned: false };
    expect(sortPrompts([a, b, unpinned], "name", "asc", byCategory).map((p) => p.id)).toEqual(["a", "b", "p"]);
  });

  it("整组置顶都在未置顶之前，且组内顺序稳定", () => {
    const pins = [
      card({ id: "p1", pinned: true, pinnedAt: "2026-12-10T01:00:00Z" }),
      card({ id: "p2", pinned: true, pinnedAt: "2026-12-10T05:00:00Z" }),
    ];
    const rest = [card({ id: "r1" }), card({ id: "r2" })];
    const out = sortPrompts([...rest, ...pins], "updated", "desc", byCategory);
    expect(out.slice(0, 2).map((p) => p.id)).toEqual(["p2", "p1"]);
    expect(out.slice(2).every((p) => !p.pinned)).toBe(true);
  });
});
