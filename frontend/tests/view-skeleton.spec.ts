/**
 * 页面首屏骨架。
 *
 * 总览、Agent、项目、提示词四页的正文都来自后端，冷启动要等扫描完成。
 * 这里守住四种形态的结构契约：占位数量、读屏属性，以及和真实布局对齐的尺寸。
 */
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";

import ViewSkeleton from "@/components/ViewSkeleton.vue";

describe("view skeleton", () => {
  it("renders four stat blocks for the overview", () => {
    const wrapper = mount(ViewSkeleton, { props: { variant: "stats" } });
    expect(wrapper.findAll(".vs-stat").length).toBe(4);
  });

  it("renders a side column and a main column for two-pane pages", () => {
    const wrapper = mount(ViewSkeleton, { props: { variant: "panes", count: 3 } });
    expect(wrapper.findAll(".vs-side-row").length).toBe(3);
    // 主区比侧栏多一行标题占位
    expect(wrapper.findAll(".vs-main-row").length).toBe(4);
  });

  it("renders the requested number of rows", () => {
    const wrapper = mount(ViewSkeleton, { props: { variant: "rows", count: 5 } });
    expect(wrapper.findAll(".vs-row").length).toBe(5);
  });

  it("renders the requested number of cards", () => {
    const wrapper = mount(ViewSkeleton, { props: { variant: "cards", count: 6 } });
    expect(wrapper.findAll(".vs-card").length).toBe(6);
  });

  // 加载占位必须让读屏软件知道「还在忙」，否则用户以为内容为空。
  it("announces a busy status to assistive tech", () => {
    const wrapper = mount(ViewSkeleton, { props: { label: "正在载入项目" } });
    const root = wrapper.find(".view-skeleton");
    expect(root.attributes("role")).toBe("status");
    expect(root.attributes("aria-busy")).toBe("true");
    expect(root.attributes("aria-label")).toBe("正在载入项目");
  });

  // 骨架不应包含任何可聚焦元素，避免键盘用户误把占位当成真内容。
  it("keeps the placeholder non-interactive", () => {
    for (const variant of ["stats", "panes", "rows", "cards"] as const) {
      const wrapper = mount(ViewSkeleton, { props: { variant, count: 2 } });
      expect(wrapper.findAll("button").length).toBe(0);
      expect(wrapper.findAll("a").length).toBe(0);
      expect(wrapper.findAll("[tabindex]").length).toBe(0);
    }
  });

  // 列宽必须与真实网格一致，否则加载完成时内容会跳一下。
  it("matches the real grid metrics", async () => {
    const { readFile } = await import("node:fs/promises");
    const { resolve } = await import("node:path");
    const source = await readFile(resolve(process.cwd(), "src/components/ViewSkeleton.vue"), "utf8");
    // 提示词卡片网格
    expect(source).toContain("minmax(272px, 1fr)");
    // Agent / 项目页的默认侧栏宽度（项目页由 --vs-side-w 覆盖成 280px）
    expect(source).toContain("var(--vs-side-w, 240px)");
    // 与总览页指标条一致的四列
    expect(source).toContain("repeat(4, minmax(0, 1fr))");
  });
});