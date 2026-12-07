/**
 * 远程清单的排序与搜索。
 *
 * 两个页面共用同一套规则，这里守住三条：
 * 日期缺失的条目永远排最后、同日期按名称稳定排序、搜索忽略大小写。
 */
import { describe, expect, it } from "vitest";

import { compareFeedDate, feedMatches, sortFeed, type FeedSort } from "@/lib/feed-sort";

type Item = { created: string; name: string; text?: string };

const pick = (item: Item) => ({ created: item.created, name: item.name });
const names = (list: Item[]) => list.map((item) => item.name);

const items: Item[] = [
  { created: "2026-11-01", name: "beta" },
  { created: "2026-12-01", name: "alpha" },
  { created: "", name: "zulu" },
  { created: "2026-11-01", name: "aardvark" },
];

describe("feed sort", () => {
  it("sorts by newest first by default", () => {
    expect(names(sortFeed(items, "created-desc", pick))).toEqual([
      "alpha",
      "aardvark",
      "beta",
      "zulu",
    ]);
  });

  it("sorts by oldest first but keeps unknown dates at the end", () => {
    expect(names(sortFeed(items, "created-asc", pick))).toEqual([
      "aardvark",
      "beta",
      "alpha",
      "zulu",
    ]);
  });

  it("sorts by name in both directions", () => {
    expect(names(sortFeed(items, "name-asc", pick))).toEqual([
      "aardvark",
      "alpha",
      "beta",
      "zulu",
    ]);
    expect(names(sortFeed(items, "name-desc", pick))).toEqual([
      "zulu",
      "beta",
      "alpha",
      "aardvark",
    ]);
  });

  it("does not mutate the source list", () => {
    const before = names(items);
    sortFeed(items, "name-asc", pick);
    expect(names(items)).toEqual(before);
  });

  // 缺日期的条目不是「更早」，两个方向都应该沉底。
  it("treats a missing date as unknown in both directions", () => {
    expect(compareFeedDate("", "2026-01-01", 1)).toBe(1);
    expect(compareFeedDate("", "2026-01-01", -1)).toBe(1);
    expect(compareFeedDate("2026-01-01", "", -1)).toBe(-1);
    expect(compareFeedDate("", "", -1)).toBe(0);
  });

  it("accepts every sort value without throwing", () => {
    const sorts: FeedSort[] = ["created-desc", "created-asc", "name-asc", "name-desc"];
    for (const sort of sorts) {
      expect(sortFeed(items, sort, pick)).toHaveLength(items.length);
    }
  });
});

describe("feed search", () => {
  it("matches any field, ignoring case", () => {
    expect(feedMatches("ALPHA", ["alpha"])).toBe(true);
    expect(feedMatches("alp", ["", undefined, "the alpha skill"])).toBe(true);
    expect(feedMatches("gamma", ["alpha", "beta"])).toBe(false);
  });

  it("treats a blank query as match-all", () => {
    expect(feedMatches("", [])).toBe(true);
    expect(feedMatches("   ", [""])).toBe(true);
  });
});