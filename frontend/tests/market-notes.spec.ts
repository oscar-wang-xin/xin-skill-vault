import { beforeEach, describe, expect, it, vi } from "vitest";

const NOTES_KEY = "xsv2-market-notes-v1";

describe("market notes", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.resetModules();
  });

  it("starts empty", async () => {
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketNote("demo")).toBe("");
  });

  it("saves and reads back a note", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketNote("demo", "适合代码审查");
    expect(mod.marketNote("demo")).toBe("适合代码审查");
    expect(JSON.parse(localStorage.getItem(NOTES_KEY)!)).toEqual({ demo: "适合代码审查" });
  });

  it("trims whitespace on save", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketNote("demo", "   前后有空格   ");
    expect(mod.marketNote("demo")).toBe("前后有空格");
  });

  it("removes the entry when cleared", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketNote("demo", "some note");
    mod.setMarketNote("demo", "");
    expect(mod.marketNote("demo")).toBe("");
    expect(JSON.parse(localStorage.getItem(NOTES_KEY)!)).toEqual({});
  });

  it("keeps notes separate per item", async () => {
    const mod = await import("@/lib/market-favorites");
    mod.setMarketNote("a", "first");
    mod.setMarketNote("b", "second");
    expect(mod.marketNote("a")).toBe("first");
    expect(mod.marketNote("b")).toBe("second");
  });

  it("reads notes written by an earlier session", async () => {
    localStorage.setItem(NOTES_KEY, JSON.stringify({ saved: "earlier" }));
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketNote("saved")).toBe("earlier");
  });

  it("ignores a corrupted store", async () => {
    localStorage.setItem(NOTES_KEY, "{not json");
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketNote("demo")).toBe("");
  });

  it("drops non-string values", async () => {
    localStorage.setItem(NOTES_KEY, JSON.stringify({ ok: "text", bad: 42, nil: null }));
    const mod = await import("@/lib/market-favorites");
    expect(mod.marketNote("ok")).toBe("text");
    expect(mod.marketNote("bad")).toBe("");
    expect(mod.marketNote("nil")).toBe("");
  });
});
