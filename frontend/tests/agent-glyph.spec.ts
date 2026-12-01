import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import AgentGlyph from "@/components/AgentGlyph.vue";

describe("AgentGlyph", () => {
  it("优先渲染品牌 SVG", () => {
    const wrapper = mount(AgentGlyph, { props: { icon: "codex", short: "CX" } });
    expect(wrapper.find("svg").exists()).toBe(true);
    expect(wrapper.find("path").attributes("d")).toBeTruthy();
    expect(wrapper.text()).toBe("");
  });

  it("没有品牌图标时保留完整 emoji", () => {
    const wrapper = mount(AgentGlyph, { props: { icon: "🧑‍💻", short: "DV" } });
    expect(wrapper.find("svg").exists()).toBe(false);
    expect(wrapper.text()).toBe("🧑‍💻");
  });

  it("没有图标时使用缩写", () => {
    const wrapper = mount(AgentGlyph, { props: { icon: "", short: "CC" } });
    expect(wrapper.find("svg").exists()).toBe(false);
    expect(wrapper.text()).toBe("CC");
  });
});
