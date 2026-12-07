/**
 * 卡片网格骨架屏。
 *
 * 资源推荐页与提示词技巧页都要先拉远程清单，清单回来前正文是空的。
 * 这里守住骨架的结构契约：占位卡片数量、读屏属性、以及收窄的断点样式。
 */
import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";

import CardGridSkeleton from "@/components/CardGridSkeleton.vue";

describe("card grid skeleton", () => {
  it("renders the requested number of placeholder cards", () => {
    const wrapper = mount(CardGridSkeleton, { props: { count: 6 } });
    expect(wrapper.findAll(".sk-card").length).toBe(6);
  });

  it("falls back to six cards without props", () => {
    const wrapper = mount(CardGridSkeleton);
    expect(wrapper.findAll(".sk-card").length).toBe(6);
  });

  // 加载占位必须让读屏软件知道「还在忙」，否则用户以为内容为空。
  it("announces a busy status to assistive tech", () => {
    const wrapper = mount(CardGridSkeleton, { props: { label: "正在拉取推荐清单" } });
    const root = wrapper.find(".card-skeleton");
    expect(root.attributes("role")).toBe("status");
    expect(root.attributes("aria-busy")).toBe("true");
    expect(root.attributes("aria-label")).toBe("正在拉取推荐清单");
  });

  // 骨架不应包含任何可聚焦元素，避免键盘用户误把占位当成真内容。
  it("keeps the placeholder non-interactive", () => {
    const wrapper = mount(CardGridSkeleton, { props: { count: 3 } });
    expect(wrapper.findAll("button").length).toBe(0);
    expect(wrapper.findAll("a").length).toBe(0);
    expect(wrapper.findAll("[tabindex]").length).toBe(0);
  });

  // 断点必须与真实网格一致，否则加载前后列数会跳。
  it("matches the real grid breakpoint", async () => {
    const { readFile } = await import("node:fs/promises");
    const { resolve } = await import("node:path");
    const source = await readFile(resolve(process.cwd(), "src/components/CardGridSkeleton.vue"), "utf8");
    expect(source).toContain("minmax(300px, 1fr)");
    expect(source).toMatch(/@media \(max-width: 780px\)/);
  });
});
