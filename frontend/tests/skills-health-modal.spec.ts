import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { nextTick } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

const checkSkillsHealth = vi.fn();
vi.mock("../src/services/vault", () => ({
  checkSkillsHealth: (...args: unknown[]) => checkSkillsHealth(...args),
}));

const { default: SkillsHealthModal } = await import("../src/components/SkillsHealthModal.vue");

function report(overrides: Record<string, unknown> = {}) {
  return {
    checked: 5,
    issues: [],
    counts: { error: 0, warn: 0, info: 0 },
    healthy: true,
    tookMs: 12,
    ...overrides,
  };
}

async function mountWith(payload: unknown) {
  checkSkillsHealth.mockResolvedValue(payload);
  const wrapper = mount(SkillsHealthModal, {
    props: { open: true },
    global: { plugins: [createPinia()], stubs: { teleport: true } },
  });
  await nextTick();
  await nextTick();
  return wrapper;
}

describe("SkillsHealthModal", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    checkSkillsHealth.mockReset();
  });

  it("没有问题时显示通过状态与检查数量", async () => {
    const wrapper = await mountWith(report());
    expect(wrapper.text()).toContain("没有发现问题");
    expect(wrapper.text()).toContain("5");
    wrapper.unmount();
  });

  it("按严重度分组渲染条目", async () => {
    const wrapper = await mountWith(
      report({
        healthy: false,
        counts: { error: 1, warn: 2, info: 0 },
        issues: [
          { kind: "frontmatter", severity: "error", slug: "bad-a", detail: "解析失败", target: "/x/bad-a" },
          { kind: "missing-description", severity: "warn", slug: "no-desc", detail: "没有简介" },
          { kind: "missing-dependency", severity: "warn", slug: "dep", detail: "依赖不在库", target: "ghost" },
        ],
      }),
    );
    const text = wrapper.text();
    expect(text).toContain("bad-a");
    expect(text).toContain("no-desc");
    expect(text).toContain("dep");
    expect(text).toContain("1 个错误");
    // 分组标题各出现一次
    expect(wrapper.findAll(".hm-group")).toHaveLength(2);
    wrapper.unmount();
  });

  it("停用技能带标记", async () => {
    const wrapper = await mountWith(
      report({
        healthy: false,
        counts: { error: 0, warn: 1, info: 0 },
        issues: [
          { kind: "missing-description", severity: "warn", slug: "parked", detail: "没有简介", disabled: true },
        ],
      }),
    );
    expect(wrapper.find(".hm-disabled").exists()).toBe(true);
    wrapper.unmount();
  });

  it("后端失败时给出可重试的提示", async () => {
    const wrapper = await mountWith(null);
    expect(wrapper.text()).toContain("检查没能完成");
    wrapper.unmount();
  });
});
