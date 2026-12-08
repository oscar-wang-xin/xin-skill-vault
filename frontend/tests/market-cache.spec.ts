import { describe, expect, it } from "vitest";

import { matchInstalledSkill } from "@/composables/useMarketCache";
import type { MarketItem } from "@/lib/types";

const market = (patch: Partial<MarketItem> = {}): MarketItem =>
  ({
    id: "m1",
    name: "demo",
    slug: "demo",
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
    repo: "acme/skills",
    ...patch,
  }) as MarketItem;

const skill = (patch: Record<string, unknown>) =>
  ({ slug: "demo", source: "scan", ...patch }) as { slug: string; source: string; sourceRepo?: string };

describe("matchInstalledSkill", () => {
  it("treats a market-sourced skill as installed", () => {
    expect(matchInstalledSkill(market(), [skill({ source: "market" })])).toBeTruthy();
  });

  it("accepts a scanned skill whose upstream repo matches", () => {
    expect(matchInstalledSkill(market(), [skill({ source: "scan", sourceRepo: "ACME/Skills" })])).toBeTruthy();
  });

  it("rejects a same-name skill from another upstream", () => {
    expect(matchInstalledSkill(market(), [skill({ source: "scan", sourceRepo: "other/repo" })])).toBeUndefined();
  });

  it("rejects a scanned skill without upstream info", () => {
    expect(matchInstalledSkill(market(), [skill({ source: "scan" })])).toBeUndefined();
  });

  it("returns undefined when nothing matches the slug", () => {
    expect(matchInstalledSkill(market(), [skill({ slug: "other" })])).toBeUndefined();
  });
});
