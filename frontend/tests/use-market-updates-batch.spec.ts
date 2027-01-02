import { ref } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { MarketItem, Skill } from "../src/lib/types";

const loadMarketUpdates = vi.fn();
vi.mock("../src/lib/market-updates", () => ({
  loadMarketUpdates: (...args: unknown[]) => loadMarketUpdates(...args),
}));

const confirmAction = vi.fn();
vi.mock("../src/lib/confirm", () => ({
  confirmAction: (...args: unknown[]) => confirmAction(...args),
}));

const { useMarketUpdates } = await import("../src/composables/useMarketUpdates");
const { updatableSkillCount, setUpdatableSkillCount } = await import("../src/lib/updatable-skills");
const { batchProgress } = await import("../src/lib/batch-progress");

function skill(slug: string): Skill {
  return { id: `sk_${slug}`, slug, name: slug, version: "1.0.0" } as Skill;
}

function item(slug: string): MarketItem {
  return { id: slug, name: slug, slug, version: "—" } as MarketItem;
}

describe("useMarketUpdates · 批量更新", () => {
  beforeEach(() => {
    loadMarketUpdates.mockReset();
    confirmAction.mockReset();
    setUpdatableSkillCount(0);
  });

  it("确认后逐条更新全部可更新技能，结束后清空可更新列表并汇总提示", async () => {
    const skills = ref([skill("a"), skill("b"), skill("c")]);
    loadMarketUpdates.mockResolvedValue([
      { skill: skills.value[0], item: item("a"), commit: "c1" },
      { skill: skills.value[1], item: item("b"), commit: "c2" },
    ]);
    confirmAction.mockResolvedValue(true);
    const updateItem = vi.fn().mockResolvedValue(true);
    const toast = vi.fn();
    const { checkSkillUpdates, applyAllSkillUpdates, marketUpdates } = useMarketUpdates({
      skills,
      toast,
      updateItem,
    });

    await checkSkillUpdates();
    await applyAllSkillUpdates();
    await vi.waitFor(() => expect(marketUpdates.value).toHaveLength(0));
    expect(updateItem).toHaveBeenCalledTimes(2);
    expect(updateItem.mock.calls.map((c) => (c[0] as MarketItem).slug)).toEqual(["a", "b"]);
    expect(updatableSkillCount.value).toBe(0);
    expect(batchProgress.open).toBe(false);
    expect(toast).toHaveBeenLastCalledWith(expect.any(String), "ok");
  });

  it("取消确认时不执行任何更新", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([{ skill: skills.value[0], item: item("a"), commit: "c1" }]);
    confirmAction.mockResolvedValue(false);
    const updateItem = vi.fn().mockResolvedValue(true);
    const { checkSkillUpdates, applyAllSkillUpdates } = useMarketUpdates({
      skills,
      toast: vi.fn(),
      updateItem,
    });

    await checkSkillUpdates();
    await applyAllSkillUpdates();
    expect(updateItem).not.toHaveBeenCalled();
  });

  it("没有可更新的技能时不弹确认框，直接提示", async () => {
    const skills = ref([skill("a")]);
    loadMarketUpdates.mockResolvedValue([]);
    const toast = vi.fn();
    const updateItem = vi.fn();
    const { checkSkillUpdates, applyAllSkillUpdates } = useMarketUpdates({ skills, toast, updateItem });

    await checkSkillUpdates();
    await applyAllSkillUpdates();
    expect(confirmAction).not.toHaveBeenCalled();
    expect(updateItem).not.toHaveBeenCalled();
    expect(toast).toHaveBeenCalledWith(expect.any(String), "ok");
  });

  it("部分失败时汇总提示 warn，成功的条目仍从可更新列表移除", async () => {
    const skills = ref([skill("a"), skill("b")]);
    loadMarketUpdates.mockResolvedValue([
      { skill: skills.value[0], item: item("a"), commit: "c1" },
      { skill: skills.value[1], item: item("b"), commit: "c2" },
    ]);
    confirmAction.mockResolvedValue(true);
    const updateItem = vi.fn().mockResolvedValueOnce(true).mockResolvedValueOnce(false);
    const toast = vi.fn();
    const { checkSkillUpdates, applyAllSkillUpdates, marketUpdates } = useMarketUpdates({
      skills,
      toast,
      updateItem,
    });

    await checkSkillUpdates();
    await applyAllSkillUpdates();
    await vi.waitFor(() => expect(updateItem).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(batchProgress.open).toBe(false));
    expect(marketUpdates.value.map((m) => m.skill.slug)).toEqual(["b"]);
    expect(toast).toHaveBeenLastCalledWith(expect.any(String), "warn");
  });
});
