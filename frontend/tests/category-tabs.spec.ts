import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";

import CategoryTabs from "@/components/CategoryTabs.vue";

const mountIt = (categories: string[], active: string) =>
  mount(CategoryTabs, { props: { categories, active } });

describe("category tabs", () => {
  it("puts 全部 first with the total count", () => {
    const wrapper = mountIt(["效率", "效率", "写作"], "all");
    const tabs = wrapper.findAll(".cat-tab");
    expect(tabs.length).toBe(3);
    expect(tabs[0].text()).toContain("全部");
    expect(tabs[0].text()).toContain("3");
  });

  it("keeps the order categories first appear in", () => {
    const wrapper = mountIt(["设计与UI", "效率", "设计与UI"], "all");
    const labels = wrapper.findAll(".cat-tab").map((t) => t.text().replace(/\d+$/, "").trim());
    expect(labels).toEqual(["全部", "设计与UI", "效率"]);
  });

  it("sorts 未分类 last and counts blank categories as uncategorized", () => {
    const wrapper = mountIt(["", "效率", "  "], "all");
    const labels = wrapper.findAll(".cat-tab").map((t) => t.text().replace(/\d+$/, "").trim());
    expect(labels).toEqual(["全部", "效率", "未分类"]);
  });

  // 只有一种分类时不出页签，避免多出一个没意义的「全部」
  it("renders nothing when every item shares one category", () => {
    const wrapper = mountIt(["效率", "效率"], "all");
    expect(wrapper.findAll(".cat-tab").length).toBe(0);
  });

  it("marks the active tab and emits on click", async () => {
    const wrapper = mountIt(["效率", "写作"], "写作");
    const tabs = wrapper.findAll(".cat-tab");
    expect(tabs[2].classes()).toContain("on");
    expect(tabs[2].attributes("aria-selected")).toBe("true");

    await tabs[1].trigger("click");
    expect(wrapper.emitted("select")?.[0]).toEqual(["效率"]);
  });

  // 两个使用方（提示词技巧页、资源推荐页）都把它放进纵向 flex 容器，
  // 一旦恢复默认可收缩，卡片内容一多就会被压成只露半行字的细条。
  // jsdom 不解析 scoped 样式，只能对源码本身设守卫。
  it("keeps the tab bar from shrinking inside a column flex parent", async () => {
    const { readFile } = await import("node:fs/promises");
    const { resolve } = await import("node:path");
    // vitest 跑在 jsdom 环境下，import.meta.url 不是 file: 协议，按工作目录定位
    const source = await readFile(resolve(process.cwd(), "src/components/CategoryTabs.vue"), "utf8");
    const block = source.slice(source.indexOf(".cat-tabs {"), source.indexOf(".cat-tabs::-webkit-scrollbar"));
    expect(block).toMatch(/flex:\s*none/);
  });
});
