import { describe, expect, it } from "vitest";

import { filterAndSortMarket, installsOf, type MarketFilterOptions } from "@/lib/market-filter";
import type { MarketItem } from "@/lib/types";

const makeItem = (patch: Partial<MarketItem> & { id: string }): MarketItem =>
  ({
    name: patch.id,
    desc: "",
    description: "",
    author: "",
    source: "skills.sh",
    tags: [],
    icon: "📦",
    installed: false,
    version: "1.0.0",
    latest: "1.0.0",
    installs: "0",
    ...patch,
  }) as MarketItem;

const options = (patch: Partial<MarketFilterOptions> = {}): MarketFilterOptions => ({
  query: "",
  installFilter: "all",
  sortBy: "installs",
  sortDir: -1,
  favoriteIds: new Set<string>(),
  isInstalled: () => false,
  hasUpdate: () => false,
  ...patch,
});

describe("installsOf", () => {
  it("parses plain, grouped and abbreviated counts", () => {
    expect(installsOf("12,345")).toBe(12345);
    expect(installsOf("1.2k")).toBe(1200);
    expect(installsOf(340)).toBe(340);
    expect(installsOf("—")).toBe(0);
    expect(installsOf(undefined)).toBe(0);
  });
});

describe("filterAndSortMarket", () => {
  const items = [
    makeItem({ id: "alpha", name: "alpha", installs: "100", tags: ["design"] }),
    makeItem({ id: "beta", name: "beta", installs: "2,000" }),
    makeItem({ id: "gamma", name: "gamma", installs: "50" }),
  ];

  it("sorts by installs descending by default", () => {
    expect(filterAndSortMarket(items, options()).map((i) => i.id)).toEqual(["beta", "alpha", "gamma"]);
  });

  it("sorts by name in either direction", () => {
    const asc = filterAndSortMarket(items, options({ sortBy: "name", sortDir: 1 }));
    expect(asc.map((i) => i.id)).toEqual(["alpha", "beta", "gamma"]);
    const desc = filterAndSortMarket(items, options({ sortBy: "name", sortDir: -1 }));
    expect(desc.map((i) => i.id)).toEqual(["gamma", "beta", "alpha"]);
  });

  it("matches the query against name, desc, source and tags", () => {
    expect(filterAndSortMarket(items, options({ query: "design" })).map((i) => i.id)).toEqual(["alpha"]);
    expect(filterAndSortMarket(items, options({ query: "BETA" })).map((i) => i.id)).toEqual(["beta"]);
    expect(filterAndSortMarket(items, options({ query: "skills.sh" })).length).toBe(3);
  });

  it("filters by install state", () => {
    const installed = new Set(["beta"]);
    const isInstalled = (item: MarketItem) => installed.has(item.id);
    expect(filterAndSortMarket(items, options({ installFilter: "installed", isInstalled })).map((i) => i.id)).toEqual(["beta"]);
    expect(filterAndSortMarket(items, options({ installFilter: "uninstalled", isInstalled })).map((i) => i.id)).toEqual(["alpha", "gamma"]);
  });

  it("filters updatable and favorite", () => {
    const hasUpdate = (item: MarketItem) => item.id === "alpha";
    expect(filterAndSortMarket(items, options({ installFilter: "updatable", hasUpdate })).map((i) => i.id)).toEqual(["alpha"]);

    const favoriteIds = new Set(["gamma"]);
    expect(filterAndSortMarket(items, options({ installFilter: "favorite", favoriteIds })).map((i) => i.id)).toEqual(["gamma"]);
  });

  it("does not mutate the input list", () => {
    const before = items.map((i) => i.id);
    filterAndSortMarket(items, options({ sortBy: "name", sortDir: 1 }));
    expect(items.map((i) => i.id)).toEqual(before);
  });
});
