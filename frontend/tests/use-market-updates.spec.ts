import { ref } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { MarketItem, Skill } from "../src/lib/types";

const loadMarketUpdates = vi.fn();
vi.mock("../src/lib/market-updates", () => ({
  loadMarketUpdates: (...args: unknown[]) => loadMarketUpdates(...args),
}));

const { useMarketUpdates } = await import("../src/composables/useMarketUpdates");
const { updatableSkillCount, setUpdatableSkillCount } = await import("../src/lib/updatable-skills");

function skill(slug: string): Skill {
  return { id: `sk_${slug}`, slug, name: slug, version: "1.0.0" } as Skill;
}

function item(slug: string): MarketItem {
  return { id: slug, name: slug, slug, version: "—" } as MarketItem;
}

describe("useMarketUpdates", () => {
  beforeEach(() => {
    loadMarketUpdates.mockReset();
    setUpdatableSkillCount(0);
  });

  it("检查更新后 hasUpdate 只对有上游新提交的技能为真，并写入侧栏角标数", async () => {
    const skills = ref([skill("a"), skill("b")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a"), commit: "abc1234" }]);
    const { checkSkillUpdates, marketUpdates, hasUpdate } = useMarketUpdates({
      skills,
      toast: vi.fn(),
      updateItem: vi.fn(),
    });

    await checkSkillUpdates();
    expect(marketUpdates.value).toHaveLength(1);
    expect(hasUpdate(skills.value[0])).toBe(true);
    expect(hasUpdate(skills.value[1])).toBe(false);
    expect(updatableSkillCount.value).toBe(1);
  });

  it("手动检查时把 force 透传给 loadMarketUpdates", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([]);
    const { checkSkillUpdates } = useMarketUpdates({ skills, toast: vi.fn(), updateItem: vi.fn() });

    await checkSkillUpdates(true);
    expect(loadMarketUpdates).toHaveBeenCalledWith(skills.value, true);
  });

  it("更新成功后移除该条并更新角标", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a"), commit: "abc1234" }]);
    const toast = vi.fn();
    const { checkSkillUpdates, applySkillUpdate, marketUpdates, hasUpdate } = useMarketUpdates({
      skills,
      toast,
      updateItem: vi.fn().mockResolvedValue(true),
    });

    await checkSkillUpdates();
    await applySkillUpdate(skills.value[0]);
    expect(marketUpdates.value).toHaveLength(0);
    expect(hasUpdate(skills.value[0])).toBe(false);
    expect(updatableSkillCount.value).toBe(0);
    expect(toast).toHaveBeenCalledWith(expect.stringContaining("a"), "ok");
  });

  it("更新失败时提示警告", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a"), commit: "abc1234" }]);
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
