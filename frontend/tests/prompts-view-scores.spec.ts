/**
 * 提示词库卡片上的体检分数徽章。
 *
 * 分数（score / level）由 ListPrompts 的 DTO 一并带回：给分数就显示（按 level 上色 + data-tip），
 * 没给（示例数据 / 服务不可用）就整枚不显示、不报错。
 */
import { createPinia, setActivePinia } from "pinia";
import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("vue-router", () => ({ useRouter: () => ({ push: vi.fn() }) }));

const listPrompts = vi.fn();

vi.mock("@/services/vault", () => ({
  createPrompt: vi.fn(),
  createPromptCategory: vi.fn(),
  deletePrompt: vi.fn(),
  deletePromptCategory: vi.fn(),
  deletePromptVersion: vi.fn(),
  getAppConfig: vi.fn().mockResolvedValue(null),
  listPromptCategories: vi.fn().mockResolvedValue([]),
  listPrompts: (...args: unknown[]) => listPrompts(...args),
  renamePromptCategory: vi.fn(),
  pinPromptVersion: vi.fn(),
  pinPrompt: vi.fn(),
  updatePrompt: vi.fn(),
  exportPrompts: vi.fn(),
  importPrompts: vi.fn(),
  pickDirectory: vi.fn(),
  openExternalURL: vi.fn(),
  serviceErrorText: () => "服务不可用",
}));

import PromptsView from "@/views/PromptsView.vue";

const prompt = (id: string, title: string, extra: Record<string, unknown> = {}) => ({
  id,
  title,
  category: "未分类",
  body: "写一段产品介绍。",
  tags: [],
  version: 1,
  createdAt: "2026-12-19T10:00:00Z",
  updatedAt: "2026-12-19T10:00:00Z",
  ...extra,
});

const mountView = () => mount(PromptsView);

beforeEach(() => {
  setActivePinia(createPinia());
  listPrompts
    .mockReset()
    .mockResolvedValue([prompt("p1", "产品介绍", { score: 92, level: "A" }), prompt("p2", "周报")]);
});

describe("prompts view score badges", () => {
  it("shows a badge with score, level colour and tip when the DTO carries one", async () => {
    const wrapper = mountView();
    await flushPromises();

    expect(listPrompts).toHaveBeenCalled();
    const badges = wrapper.findAll(".pc-head .pc-score");
    // 只有拿到分数的那张卡有徽章
    expect(badges.length).toBe(1);
    expect(badges[0].text()).toContain("92");
    expect(badges[0].classes()).toContain("lv-a");
    expect(badges[0].attributes("data-tip")).toContain("92");
    expect(badges[0].attributes("data-tip")).toContain("A");
  });

  it("shows no badge at all when prompts carry no score", async () => {
    listPrompts.mockResolvedValue([prompt("p1", "产品介绍"), prompt("p2", "周报")]);
    const wrapper = mountView();
    await flushPromises();

    expect(wrapper.findAll(".prompt-card").length).toBe(2);
    expect(wrapper.findAll(".pc-head .pc-score").length).toBe(0);
  });
});
