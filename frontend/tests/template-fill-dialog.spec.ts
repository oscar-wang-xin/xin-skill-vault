import { mount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { nextTick } from "vue";
import { afterEach, describe, expect, it } from "vitest";

import TemplateFillDialog from "../src/components/TemplateFillDialog.vue";
import { fillTemplateAction, resolveTemplateFill, templateFillState } from "../src/lib/template-fill";
import { loadTemplatePresets, saveTemplatePreset } from "../src/lib/template-presets";

afterEach(() => {
  if (templateFillState.value) resolveTemplateFill(null);
  localStorage.clear();
});

describe("TemplateFillDialog", () => {
  it("按变量数量渲染输入框", async () => {
    void fillTemplateAction("标题", ["主题", "读者"]);
    const wrapper = mount(TemplateFillDialog, { attachTo: document.body, global: { plugins: [createPinia()], stubs: { teleport: true } } });
    await nextTick();
    expect(wrapper.findAll(".tf-field input")).toHaveLength(2);
    wrapper.unmount();
  });

  it("填值后点复制返回填好的对象", async () => {
    const pending = fillTemplateAction("标题", ["主题", "读者"]);
    const wrapper = mount(TemplateFillDialog, { attachTo: document.body, global: { plugins: [createPinia()], stubs: { teleport: true } } });
    await nextTick();

    const inputs = wrapper.findAll(".tf-field input");
    await inputs[0].setValue("半导体");
    await inputs[1].setValue("采购");
    await wrapper.find(".tf-foot .btn.primary").trigger("click");

    await expect(pending).resolves.toEqual({ 主题: "半导体", 读者: "采购" });
    expect(templateFillState.value).toBeNull();
    wrapper.unmount();
  });

  it("留空的变量保留空串，由复制流程决定原样保留占位符", async () => {
    const pending = fillTemplateAction("标题", ["a", "b"]);
    const wrapper = mount(TemplateFillDialog, { attachTo: document.body, global: { plugins: [createPinia()], stubs: { teleport: true } } });
    await nextTick();

    await wrapper.findAll(".tf-field input")[0].setValue("1");
    await wrapper.find(".tf-foot .btn.primary").trigger("click");

    await expect(pending).resolves.toEqual({ a: "1", b: "" });
    wrapper.unmount();
  });

  it("按 Esc 返回 null", async () => {
    const pending = fillTemplateAction("标题", ["a"]);
    const wrapper = mount(TemplateFillDialog, { attachTo: document.body, global: { plugins: [createPinia()], stubs: { teleport: true } } });
    await nextTick();

    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await expect(pending).resolves.toBeNull();
    wrapper.unmount();
  });
});

describe("TemplateFillDialog presets", () => {
  it("有匹配预设时显示 chip", async () => {
    saveTemplatePreset({ 主题: "半导体", 读者: "采购" });
    void fillTemplateAction("标题", ["主题", "读者"]);
    const wrapper = mount(TemplateFillDialog, {
      attachTo: document.body,
      global: { plugins: [createPinia()], stubs: { teleport: true } },
    });
    await nextTick();
    expect(wrapper.findAll(".tf-preset")).toHaveLength(1);
    expect(wrapper.find(".tf-preset-apply").text()).toContain("半导体");
    wrapper.unmount();
  });

  it("变量名对不上的预设不显示", async () => {
    saveTemplatePreset({ 完全无关: "x" });
    void fillTemplateAction("标题", ["主题"]);
    const wrapper = mount(TemplateFillDialog, {
      attachTo: document.body,
      global: { plugins: [createPinia()], stubs: { teleport: true } },
    });
    await nextTick();
    expect(wrapper.findAll(".tf-preset")).toHaveLength(0);
    wrapper.unmount();
  });

  it("点 chip 填入对应字段，点保存后出现在列表里", async () => {
    saveTemplatePreset({ 主题: "半导体" });
    const pending = fillTemplateAction("标题", ["主题", "读者"]);
    const wrapper = mount(TemplateFillDialog, {
      attachTo: document.body,
      global: { plugins: [createPinia()], stubs: { teleport: true } },
    });
    await nextTick();

    await wrapper.find(".tf-preset-apply").trigger("click");
    const inputs = wrapper.findAll(".tf-field input");
    expect((inputs[0].element as HTMLInputElement).value).toBe("半导体");

    await inputs[1].setValue("采购");
    // 保存当前取值（两个都非空，与既有预设不同，应新增一条）
    await wrapper.findAll(".tf-foot .btn")[1].trigger("click");
    expect(loadTemplatePresets()).toHaveLength(2);

    await wrapper.find(".tf-foot .btn.primary").trigger("click");
    await expect(pending).resolves.toEqual({ 主题: "半导体", 读者: "采购" });
    wrapper.unmount();
  });
});
