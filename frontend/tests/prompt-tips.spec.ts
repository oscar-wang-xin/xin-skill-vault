import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

const feed = {
  schemaVersion: 1,
  updatedAt: "2026-12-05 21:37:32",
  fromCache: false,
  stale: false,
  tips: [
    {
      id: "p1",
      title: "UI 设计关键词",
      category: "页面生成",
      summary: "把 UI 拆成七个元素。",
      content: "你是一个前端UI设计师。",
      source: "manual",
      createdAt: "2026-12-05",
    },
    {
      id: "p2",
      title: "写作润色",
      category: "写作",
      summary: "让文字更顺。",
      content: "请润色以下文字。",
    },
  ],
};

const getPromptTips = vi.fn(async () => feed);
const addPromptTip = vi.fn(async () => ({ id: "new_1", title: "UI 设计关键词", category: "页面生成" }));

vi.mock("@/services/vault", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/services/vault")>();
  return {
    ...actual,
    getPromptTips: (...args: unknown[]) => getPromptTips(...(args as [])),
    addPromptTip: (...args: unknown[]) => addPromptTip(...(args as [])),
    serviceErrorText: (fallback: string) => fallback,
  };
});

import PromptTips from "@/components/prompts/PromptTips.vue";

const mountIt = () =>
  mount(PromptTips, {
    global: { plugins: [createPinia()] },
    attachTo: document.body,
  });

describe("prompt tips panel", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    getPromptTips.mockClear();
    addPromptTip.mockClear();
  });

  it("renders the four card blocks plus an action bar", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const card = wrapper.findAll(".ptips-card")[0];
    // 1 题目 2 分类与时间 3 固定高度提示词 4 说明 5 操作栏
    expect(card.find(".ptips-title-row").exists()).toBe(true);
    expect(card.find(".ptips-meta-row").exists()).toBe(true);
    expect(card.find(".ptips-prompt").exists()).toBe(true);
    expect(card.find(".ptips-summary").exists()).toBe(true);
    expect(card.find(".ptips-card-foot").exists()).toBe(true);

    expect(card.text()).toContain("UI 设计关键词");
    expect(card.text()).toContain("页面生成");
    expect(card.text()).toContain("2026-12-05");
  });

  it("switches cards with category tabs", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const tabs = wrapper.findAll(".cat-tab");
    expect(tabs.map((t) => t.text().replace(/\d+$/, "").trim())).toEqual(["全部", "页面生成", "写作"]);

    const writeTab = tabs.find((t) => t.text().includes("写作"));
    await writeTab!.trigger("click");
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(1));
    expect(wrapper.text()).toContain("写作润色");
    expect(wrapper.text()).not.toContain("UI 设计关键词");
  });

  it("copies the prompt body instead of previewing inline", async () => {
    const writeText = vi.fn(async () => {});
    Object.assign(navigator, { clipboard: { writeText } });

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const card = wrapper.findAll(".ptips-card")[0];
    // 卡片上不再有「预览」按钮
    expect(card.findAll("button").some((b) => b.text().includes("预览"))).toBe(false);

    const copyBtn = card.findAll("button").find((b) => b.text().includes("复制"));
    expect(copyBtn).toBeTruthy();
    await copyBtn!.trigger("click");
    await vi.waitFor(() => expect(writeText).toHaveBeenCalledWith("你是一个前端UI设计师。"));
  });

  // 清单里的 preview 可能是内联 SVG，只显示一个小图标，点开才是图。
  it("shows a preview icon for tips with an inline svg preview", async () => {
    getPromptTips.mockResolvedValueOnce({
      ...feed,
      tips: [
        { ...feed.tips[0], preview: '<svg xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10"/></svg>' },
        feed.tips[1],
      ],
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const [withPreview, without] = wrapper.findAll(".ptips-card");
    const icon = withPreview.find(".ptips-preview-btn");
    expect(icon.exists()).toBe(true);
    // 卡片里不再直接渲染大图
    expect(withPreview.find("img").exists()).toBe(false);
    // 没有预览图的卡片不显示该入口
    expect(without.find(".ptips-preview-btn").exists()).toBe(false);

    await icon.trigger("click");
    await vi.waitFor(() => expect(document.body.querySelector(".tip-preview")).toBeTruthy());
    expect(document.body.querySelector(".tip-preview .tp-svg svg")).toBeTruthy();
  });

  // 操作栏：加入我的不带重点色，复制提示词在最右且为重点色。
  it("orders the action bar with the primary copy button last", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const buttons = wrapper.findAll(".ptips-card")[0].findAll(".ptips-foot-actions button");
    expect(buttons.map((b) => b.text().trim().replace(/\s+/g, " "))).toEqual(["加入我的", "复制提示词"]);

    const add = buttons[0];
    const copy = buttons[1];
    expect(add.classes()).not.toContain("primary");
    expect(copy.classes()).toContain("primary");
  });

  // 没有预览图时，卡片和明细都不该出现预览入口或预览栏目。
  it("hides every preview affordance when a tip has no preview image", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const card = wrapper.findAll(".ptips-card")[0];
    expect(card.find(".ptips-preview-btn").exists()).toBe(false);

    await card.trigger("click");
    const modal = document.body.querySelector(".tip-modal");
    expect(modal).toBeTruthy();
    // 明细里的预览栏目和入口按钮都不渲染
    expect(modal!.querySelector(".tip-thumb")).toBeNull();
    expect(modal!.querySelector(".tip-preview-btn")).toBeNull();
    expect(modal!.textContent).not.toContain("预览图");
  });

  it("opens the detail modal when a card is clicked", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    await wrapper.findAll(".ptips-card")[0].trigger("click");

    const modal = document.body.querySelector(".tip-modal");
    expect(modal).toBeTruthy();
    const text = modal!.textContent ?? "";
    expect(text).toContain("UI 设计关键词");
    expect(text).toContain("页面生成");
    expect(text).toContain("你是一个前端UI设计师。");
    expect(text).toContain("把 UI 拆成七个元素。");
  });

  it("adds a tip from the card and marks it as added", async () => {
    const onAdded = vi.fn();
    const wrapper = mount(PromptTips, {
      props: { onAdded },
      global: { plugins: [createPinia()] },
    });
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(2));

    const card = wrapper.findAll(".ptips-card")[0];
    const addBtn = card.findAll("button").find((b) => b.text().includes("加入我的"));
    await addBtn!.trigger("click");

    await vi.waitFor(() => expect(addPromptTip).toHaveBeenCalledTimes(1));
    expect(addPromptTip.mock.calls[0][0]).toMatchObject({
      title: "UI 设计关键词",
      content: "你是一个前端UI设计师。",
      category: "页面生成",
      sourceTipId: "p1",
    });
    await vi.waitFor(() => expect(onAdded).toHaveBeenCalled());
    expect(card.text()).toContain("已加入");
  });

  it("disables the button for tips already in mine", async () => {
    getPromptTips.mockResolvedValueOnce({
      ...feed,
      tips: [{ ...feed.tips[0], addedId: "existing_prompt" }],
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".ptips-card").length).toBe(1));

    const btn = wrapper.findAll(".ptips-card")[0].findAll("button").find((b) => b.text().includes("已加入"));
    expect(btn).toBeTruthy();
    expect(btn!.attributes("disabled")).toBeDefined();
  });

  it("shows the empty state when the feed has no tips", async () => {
    getPromptTips.mockResolvedValueOnce({ ...feed, tips: [] } as never);
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.text()).toContain("还没有技巧内容"));
    expect(wrapper.findAll(".ptips-card").length).toBe(0);
  });

  it("surfaces a download error while keeping cached tips", async () => {
    getPromptTips.mockResolvedValueOnce({ ...feed, fromCache: true, stale: true, error: "下载技巧清单失败" } as never);
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.text()).toContain("下载技巧清单失败"));
    expect(wrapper.text()).toContain("离线 · 显示上次缓存");
    expect(wrapper.findAll(".ptips-card").length).toBe(2);
  });
});
