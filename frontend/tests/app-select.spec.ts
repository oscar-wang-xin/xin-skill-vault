/**
 * AppSelect：自绘下拉选择。
 *
 * 菜单 Teleport 到 body（stub 掉 teleport 方便在 wrapper 里查）；
 * 点选项 emit update:modelValue，Esc / Tab / 点外面都会收起。
 */
import { flushPromises, mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import AppSelect from "@/components/AppSelect.vue";

const OPTIONS = [
  { value: "a", label: "甲" },
  { value: "b", label: "乙" },
];

const mountSelect = () =>
  mount(AppSelect, {
    props: { modelValue: "a", options: OPTIONS, ariaLabel: "选一个" },
    global: { stubs: { teleport: true } },
  });

describe("AppSelect", () => {
  it("shows the selected label and opens a listbox with all options", async () => {
    const wrapper = mountSelect();
    expect(wrapper.find(".app-select-label").text()).toBe("甲");
    expect(wrapper.find(".app-select-menu").exists()).toBe(false);

    await wrapper.find(".app-select-btn").trigger("click");
    await flushPromises();

    expect(wrapper.find(".app-select-menu").exists()).toBe(true);
    expect(wrapper.findAll(".app-select-item").length).toBe(2);
    expect(wrapper.find(".app-select-btn").attributes("aria-expanded")).toBe("true");
    wrapper.unmount();
  });

  it("emits the picked value and closes the menu", async () => {
    const wrapper = mountSelect();
    await wrapper.find(".app-select-btn").trigger("click");
    await flushPromises();

    const items = wrapper.findAll(".app-select-item");
    expect(items[0].classes()).toContain("is-active");
    await items[1].trigger("click");

    expect(wrapper.emitted("update:modelValue")?.[0]).toEqual(["b"]);
    expect(wrapper.find(".app-select-menu").exists()).toBe(false);
    wrapper.unmount();
  });

  it("closes on Escape, Tab and an outside press", async () => {
    const wrapper = mountSelect();

    await wrapper.find(".app-select-btn").trigger("click");
    await flushPromises();
    await wrapper.find(".app-select-menu").trigger("keydown", { key: "Escape" });
    expect(wrapper.find(".app-select-menu").exists()).toBe(false);

    await wrapper.find(".app-select-btn").trigger("click");
    await flushPromises();
    await wrapper.find(".app-select-menu").trigger("keydown", { key: "Tab" });
    expect(wrapper.find(".app-select-menu").exists()).toBe(false);

    await wrapper.find(".app-select-btn").trigger("click");
    await flushPromises();
    document.body.dispatchEvent(new MouseEvent("mousedown", { bubbles: true }));
    await flushPromises();
    expect(wrapper.find(".app-select-menu").exists()).toBe(false);
    wrapper.unmount();
  });

  it("falls back to the first option label when modelValue is unknown", () => {
    const wrapper = mount(AppSelect, {
      props: { modelValue: "", options: OPTIONS },
      global: { stubs: { teleport: true } },
    });
    expect(wrapper.find(".app-select-label").text()).toBe("甲");
    wrapper.unmount();
  });
});
