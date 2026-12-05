import { beforeEach, describe, expect, it, vi } from "vitest";

describe("market favorites", () => {
  beforeEach(() => {
    localStorage.clear();
    // 模块内部有缓存，重置后靠重新导入拿干净状态
    vi.resetModules();
  });

  it("starts empty", async () => {
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketFavoriteIds()).toEqual([]);
    expect(mod.isMarketFavorite("demo-1")).toBe(false);
  });

  it("persists ids to localStorage", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketFavorite("demo-1", true);
    mod.setMarketFavorite("demo-2", true);

    expect(mod.marketFavoriteIds().sort()).toEqual(["demo-1", "demo-2"]);
    expect(JSON.parse(localStorage.getItem("xsv2-market-favorites-v1")!)).toEqual([
      "demo-1",
      "demo-2",
    ]);
  });

  it("removes an id when unfavorited", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketFavorite("demo-1", true);
    mod.setMarketFavorite("demo-1", false);

    expect(mod.isMarketFavorite("demo-1")).toBe(false);
    expect(mod.marketFavoriteIds()).toEqual([]);
  });

  it("toggles and reports the next state", async () => {
    const mod = await import("@/lib/market-favorites");
    expect(mod.toggleMarketFavorite("demo-1")).toBe(true);
    expect(mod.toggleMarketFavorite("demo-1")).toBe(false);
  });

  it("ignores a corrupted store", async () => {
    localStorage.setItem("xsv2-market-favorites-v1", "{not json");
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketFavoriteIds()).toEqual([]);
  });

  it("drops non-string entries", async () => {
    localStorage.setItem("xsv2-market-favorites-v1", JSON.stringify(["ok", 42, null]));
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketFavoriteIds()).toEqual(["ok"]);
  });

  it("reads a favorite written by an earlier session", async () => {
    localStorage.setItem("xsv2-market-favorites-v1", JSON.stringify(["saved"]));
    const mod = await import("@/lib/market-favorites");
    expect(mod.isMarketFavorite("saved")).toBe(true);
  });
});
