import { ref } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { MarketItem, Skill } from "../src/lib/types";

const loadMarketUpdates = vi.fn();
vi.mock("../src/lib/market-updates", () => ({
  loadMarketUpdates: (...args: unknown[]) => loadMarketUpdates(...args),
}));

const { useMarketUpdates } = await import("../src/composables/useMarketUpdates");

function skill(slug: string, version = "1.0.0"): Skill {
  return { id: `sk_${slug}`, slug, name: slug, version } as Skill;
}

function item(slug: string, version: string): MarketItem {
  return { id: slug, name: slug, slug, version } as MarketItem;
}

describe("useMarketUpdates", () => {
  beforeEach(() => loadMarketUpdates.mockReset());

  it("检查更新后写入 latest，消失时清掉", async () => {
    const skills = ref([skill("a"), skill("b")]);
    skills.value[1].latest = "0.9.0";
    loadMarketUpdates.mockResolvedValue([
      { skill: skills.value[0], item: item("a", "2.0.0") },
    ]);
    const { checkSkillUpdates, marketUpdates } = useMarketUpdates({
      skills,
      toast: vi.fn(),
      updateItem: vi.fn(),
    });

    await checkSkillUpdates();
    expect(marketUpdates.value).toHaveLength(1);
    expect(skills.value[0].latest).toBe("2.0.0");
    // b 没有更新，旧的 latest 要被清掉
    expect(skills.value[1].latest).toBeUndefined();
  });

  it("更新成功后移除该条并清 latest", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a", "2.0.0") }]);
    const toast = vi.fn();
    const { checkSkillUpdates, applySkillUpdate, marketUpdates } = useMarketUpdates({
      skills,
      toast,
      updateItem: vi.fn().mockResolvedValue(true),
    });

    await checkSkillUpdates();
    await applySkillUpdate(skills.value[0]);
    expect(marketUpdates.value).toHaveLength(0);
    expect(skills.value[0].latest).toBeUndefined();
    expect(toast).toHaveBeenCalledWith(expect.stringContaining("a"), "ok");
  });

  it("更新失败时提示警告", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a", "2.0.0") }]);
    const toast = vi.fn();
    const { checkSkillUpdates, applySkillUpdate } = useMarketUpdates({
      skills,
      toast,
      updateItem: vi.fn().mockResolvedValue(false),
    });

    await checkSkillUpdates();
    await applySkillUpdate(skills.value[0]);
    expect(toast).toHaveBeenCalledWith(expect.stringContaining("a"), "warn");
  });
});
