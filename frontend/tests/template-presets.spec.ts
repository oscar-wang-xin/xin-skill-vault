import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  applyTemplatePreset,
  loadTemplatePresets,
  matchTemplatePresets,
  presetLabel,
  removeTemplatePreset,
  saveTemplatePreset,
} from "../src/lib/template-presets";

describe("template presets", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.useRealTimers();
  });

  it("保存后能读回来", () => {
    const saved = saveTemplatePreset({ 主题: "半导体", 读者: "采购" });
    expect(saved).not.toBeNull();
    const list = loadTemplatePresets();
    expect(list).toHaveLength(1);
    expect(list[0].values).toEqual({ 主题: "半导体", 读者: "采购" });
  });

  it("全空不保存", () => {
    expect(saveTemplatePreset({ a: "", b: "   " })).toBeNull();
    expect(loadTemplatePresets()).toHaveLength(0);
  });

  it("相同取值不重复新增，返回已有那条", () => {
    const first = saveTemplatePreset({ a: "1" });
    const second = saveTemplatePreset({ a: "1" });
    expect(second?.id).toBe(first?.id);
    expect(loadTemplatePresets()).toHaveLength(1);
  });

  it("最多保留 20 条，最旧的被挤掉", () => {
    for (let i = 0; i < 22; i += 1) {
      vi.setSystemTime(new Date(2026, 0, 1, 0, 0, i));
      saveTemplatePreset({ n: String(i) });
    }
    const list = loadTemplatePresets();
    expect(list).toHaveLength(20);
    expect(list.some((preset) => preset.values.n === "0")).toBe(false);
  });

  it("预设名由前两个值拼成，过长截断", () => {
    expect(presetLabel({ 主题: "半导体", 读者: "采购" })).toBe("半导体 · 采购");
    expect(presetLabel({ a: "x".repeat(40) })).toHaveLength(24);
    expect(presetLabel({ a: "", b: "只有这个" })).toBe("只有这个");
  });

  it("只匹配变量名有交集的预设，交集多的在前", () => {
    const broad = saveTemplatePreset({ a: "1", b: "2" })!;
    const narrow = saveTemplatePreset({ c: "3" })!;
    const list = loadTemplatePresets();
    expect(matchTemplatePresets(["a", "b"], list).map((p) => p.id)).toEqual([broad.id]);
    // a、c 各命中一个，两个都该出现（同分时按创建时间降序）
    const both = matchTemplatePresets(["a", "c"], list);
    expect(both).toHaveLength(2);
    expect(both.map((p) => p.id).sort()).toEqual([broad.id, narrow.id].sort());
    // 交集多的一定排在前面
    expect(matchTemplatePresets(["a", "b", "c"], list)[0].id).toBe(broad.id);
    expect(matchTemplatePresets(["z"], list)).toEqual([]);
  });

  it("套用时只填当前提示词有的字段", () => {
    const preset = saveTemplatePreset({ a: "1", b: "2", extra: "不该出现" })!;
    const next = applyTemplatePreset(["a", "b", "c"], { a: "old", c: "keep" }, preset);
    expect(next).toEqual({ a: "1", b: "2", c: "keep" });
  });

  it("删除后不再出现在列表里", () => {
    const preset = saveTemplatePreset({ a: "1" })!;
    removeTemplatePreset(preset.id);
    expect(loadTemplatePresets()).toHaveLength(0);
  });

  it("存储里是坏数据时按空列表处理", () => {
    localStorage.setItem("xsv2-template-presets-v1", "{not json");
    expect(loadTemplatePresets()).toEqual([]);
    localStorage.setItem("xsv2-template-presets-v1", JSON.stringify([{ id: 1 }, null]));
    expect(loadTemplatePresets()).toEqual([]);
  });
});
