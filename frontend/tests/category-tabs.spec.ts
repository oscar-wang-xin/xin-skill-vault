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
});
