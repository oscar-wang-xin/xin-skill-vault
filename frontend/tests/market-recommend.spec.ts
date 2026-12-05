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
const openExternalURL = vi.fn(async () => true);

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
    expect(text).toContain("本期精选");
    expect(text).toContain("清单 v2026-12-04");
    expect(text).toContain("2026-12-04");
    expect(text).toContain("技能安全审查");
    expect(text).toContain("安装第三方技能前检查权限");
    expect(text).toContain("推荐理由");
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
});
