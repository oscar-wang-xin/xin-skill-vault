import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

const feed = {
  schemaVersion: 1,
  version: "2026-12-04",
  updatedAt: "2026-12-04T12:00:00Z",
  title: "本期精选",
  description: "编辑挑选的常用技能",
  fromCache: false,
  stale: false,
  skills: [
    {
      id: "skill-vetter",
      name: "skill-vetter",
      title: "技能安全审查",
      summary: "安装第三方技能前检查权限、可疑命令与红旗项。",
      reason: "新技能先过一遍再入库。",
      tags: ["安全", "审查"],
      url: "https://example.com/vetter.zip",
      homepage: "https://skills.sh/example/skill-vetter",
      version: "1.0.0",
      author: "example",
      updatedAt: "2026-12-01",
    },
    {
      id: "pdf-toolkit",
      name: "pdf-toolkit",
      title: "PDF 工具集",
      summary: "PDF 解析、拆分合并与 OCR。",
      reason: "没有下载地址时只展示卡片。",
      tags: ["办公"],
      updatedAt: "2026-11-15",
    },
  ],
};

const getRecommendations = vi.fn(async () => feed);
const installFromURL = vi.fn(async () => ({ skillId: "sk_1", slug: "vetter", name: "vetter", version: "1.0.0", files: 3, bytes: 100 }));
const openExternalURL = vi.fn(async () => "ok" as const);

vi.mock("@/services/vault", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/services/vault")>();
  return {
    ...actual,
    getRecommendations: (...args: unknown[]) => getRecommendations(...(args as [])),
    installFromURL: (...args: unknown[]) => installFromURL(...(args as [])),
    openExternalURL: (...args: unknown[]) => openExternalURL(...(args as [])),
    serviceErrorText: (fallback: string) => fallback,
  };
});

vi.mock("@/lib/confirm", () => ({ confirmAction: async () => true }));

import MarketRecommend from "@/components/market/MarketRecommend.vue";

const mountIt = () =>
  mount(MarketRecommend, {
    global: { plugins: [createPinia()] },
  });

describe("market recommend panel", () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    getRecommendations.mockClear();
    installFromURL.mockClear();
  });

  it("renders cards with title, summary, reason, tags and meta", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(2));

    const text = wrapper.text();
    // 页签已表明「推荐」，页头不再重复标题
    expect(text).not.toContain("本期精选");
    expect(text).toContain("获取更新");
    expect(text).toContain("清单 v2026-12-04");
    expect(text).toContain("2026-12-04");
    expect(text).toContain("技能安全审查");
    expect(text).toContain("安装第三方技能前检查权限");
    expect(text).toContain("推荐说明");
    expect(text).toContain("安全");
    expect(text).toContain("v1.0.0");
    expect(text).toContain("by example");
    expect(text).toContain("2026-12-01");
  });

  it("disables install for entries without a url", async () => {
    getRecommendations.mockResolvedValueOnce({
      ...feed,
      skills: [{ id: "no-url", name: "no-url", title: "没有地址的技能", tags: [] }],
    } as never);
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(1));

    const install = wrapper.findAll(".mrec-card")[0].findAll("button").find((b) => b.text().includes("安装"));
    expect(install).toBeTruthy();
    expect(install!.attributes("disabled")).toBeDefined();
  });

  it("installs through the URL install path", async () => {
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(2));

    const first = wrapper.findAll(".mrec-card")[0];
    const install = first.findAll("button").find((b) => b.text().includes("安装"));
    await install!.trigger("click");
    await vi.waitFor(() => expect(installFromURL).toHaveBeenCalledTimes(1));
    expect(installFromURL.mock.calls[0][0]).toMatchObject({
      url: "https://example.com/vetter.zip",
      name: "skill-vetter",
      version: "1.0.0",
    });
  });

  it("shows the empty state when the feed has no skills", async () => {
    getRecommendations.mockResolvedValueOnce({ ...feed, skills: [] } as never);
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.text()).toContain("还没有推荐内容"));
    expect(wrapper.findAll(".mrec-card").length).toBe(0);
  });

  it("surfaces a download error while keeping cached cards", async () => {
    getRecommendations.mockResolvedValueOnce({ ...feed, fromCache: true, stale: true, error: "下载推荐清单失败" } as never);
    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.text()).toContain("下载推荐清单失败"));
    expect(wrapper.text()).toContain("离线 · 显示上次缓存");
    expect(wrapper.findAll(".mrec-card").length).toBe(2);
  });

  // 线上清单用的是 category / note / stars / installUrl，字段与旧版不同。
  it("renders the live feed shape with category, note and stars", async () => {
    getRecommendations.mockResolvedValueOnce({
      schemaVersion: 1,
      version: "1.0",
      updatedAt: "2026-12-05",
      fromCache: false,
      stale: false,
      skills: [
        {
          id: "qingyuna-answer-me-with-html",
          name: "answer-me-with-html",
          title: "answer-me-with-html",
          category: "设计与UI",
          summary: "Answer me with HTML.",
          note: "把 AI 回答渲染成一页可交互 HTML。",
          tags: [],
          version: "v0.6.4",
          author: "QingYunA",
          repo: "QingYunA/answer-me-with-html",
          stars: 6832,
          downloads: 0,
          installUrl: "https://github.com/QingYunA/answer-me-with-html",
          updatedAt: "2026-11-24",
        },
      ],
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(1));

    const text = wrapper.text();
    expect(text).toContain("设计与UI");
    expect(text).toContain("把 AI 回答渲染成一页可交互 HTML。");
    expect(text).toContain("6.8k");
    // 清单自带 v 前缀时不应重复成 vv0.6.4
    expect(text).toContain("v0.6.4");
    expect(text).not.toContain("vv0.6.4");

    const install = wrapper.findAll(".mrec-card")[0].findAll("button").find((b) => b.text().includes("安装"));
    expect(install!.attributes("disabled")).toBeUndefined();
    await install!.trigger("click");
    await vi.waitFor(() => expect(installFromURL).toHaveBeenCalledTimes(1));
    expect(installFromURL.mock.calls[0][0]).toMatchObject({
      url: "https://github.com/QingYunA/answer-me-with-html",
    });
  });

  // 分类用页签切换：默认显示全部，点某个页签只看该分类。
  it("switches cards with category tabs", async () => {
    getRecommendations.mockResolvedValueOnce({
      schemaVersion: 1,
      version: "1.0",
      updatedAt: "2026-12-05",
      fromCache: false,
      stale: false,
      skills: [
        { id: "a", name: "a", title: "设计一", category: "设计与UI", tags: [] },
        { id: "b", name: "b", title: "效率一", category: "效率", tags: [] },
        { id: "c", name: "c", title: "设计二", category: "设计与UI", tags: [] },
        { id: "d", name: "d", title: "无归类", tags: [] },
      ],
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(4));

    // 页签顺序跟随清单，未分类排最后；「全部」在最前
    const tabs = wrapper.findAll(".cat-tab");
    expect(tabs.map((t) => t.text().replace(/\d+$/, "").trim())).toEqual([
      "全部", "设计与UI", "效率", "未分类",
    ]);
    expect(wrapper.find(".cat-tab.on").text()).toContain("全部");

    // 切到「设计与UI」只留该分类的两张卡
    const designTab = wrapper.findAll(".cat-tab").find((t) => t.text().includes("设计与UI"));
    await designTab!.trigger("click");
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(2));
    expect(wrapper.text()).toContain("设计一");
    expect(wrapper.text()).toContain("设计二");
    expect(wrapper.text()).not.toContain("效率一");

    // 切回「全部」恢复四张
    const allTab = wrapper.findAll(".cat-tab").find((t) => t.text().includes("全部"));
    await allTab!.trigger("click");
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(4));
  });

  // 分类多时所有分类都要出现在页签栏里，不能截断（样式负责横向滚动）。
  it("renders a tab for every category when there are many", async () => {
    const many = Array.from({ length: 12 }, (_, i) => ({
      id: `s${i}`,
      name: `s${i}`,
      title: `技能${i}`,
      category: `分类${i}`,
      tags: [],
    }));
    getRecommendations.mockResolvedValueOnce({
      schemaVersion: 1,
      version: "1.0",
      updatedAt: "2026-12-05",
      fromCache: false,
      stale: false,
      skills: many,
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(12));

    // 12 个分类 + 「全部」，一个都不能少
    const tabs = wrapper.findAll(".cat-tab");
    expect(tabs.length).toBe(13);
    expect(tabs[0].text()).toContain("全部");
    expect(tabs[12].text()).toContain("分类11");
  });

  // 只有一个分类时不出页签，避免多出一个没意义的「全部」。
  it("hides tabs when every card shares one category", async () => {
    getRecommendations.mockResolvedValueOnce({
      schemaVersion: 1,
      version: "1.0",
      updatedAt: "2026-12-05",
      fromCache: false,
      stale: false,
      skills: [
        { id: "a", name: "a", title: "甲", category: "效率", tags: [] },
        { id: "b", name: "b", title: "乙", category: "效率", tags: [] },
      ],
    } as never);

    const wrapper = mountIt();
    await vi.waitFor(() => expect(wrapper.findAll(".mrec-card").length).toBe(2));
    expect(wrapper.findAll(".cat-tab").length).toBe(0);
  });
});
