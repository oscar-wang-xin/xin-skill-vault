import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  loadScenes,
  removeScene,
  resolveScene,
  saveScene,
  sceneSummary,
  touchScene,
} from "../src/lib/distribute-scenes";

describe("distribute scenes", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.useRealTimers();
  });

  it("保存后能读回来，默认命名带数量", () => {
    const scene = saveScene({ skillIds: ["s1", "s2"], agentIds: ["a1"], mode: "link" });
    expect(scene?.name).toBe("2 技能 · 1 Agent");
    const list = loadScenes();
    expect(list).toHaveLength(1);
    expect(list[0].skillIds).toEqual(["s1", "s2"]);
    expect(list[0].mode).toBe("link");
  });

  it("缺技能或缺 Agent 时不保存", () => {
    expect(saveScene({ skillIds: [], agentIds: ["a1"], mode: "link" })).toBeNull();
    expect(saveScene({ skillIds: ["s1"], agentIds: [], mode: "link" })).toBeNull();
    expect(loadScenes()).toHaveLength(0);
  });

  it("技能、Agent、方式都相同的配方不重复新增", () => {
    const first = saveScene({ skillIds: ["s2", "s1"], agentIds: ["a1"], mode: "copy" });
    const second = saveScene({ skillIds: ["s1", "s2"], agentIds: ["a1"], mode: "copy" });
    expect(second?.id).toBe(first?.id);
    expect(loadScenes()).toHaveLength(1);
  });

  it("方式不同算两个场景", () => {
    saveScene({ skillIds: ["s1"], agentIds: ["a1"], mode: "link" });
    saveScene({ skillIds: ["s1"], agentIds: ["a1"], mode: "copy" });
    expect(loadScenes()).toHaveLength(2);
  });

  it("最多 20 条，最旧的被挤掉", () => {
    for (let i = 0; i < 22; i += 1) {
      vi.setSystemTime(new Date(2026, 0, 1, 0, 0, i));
      saveScene({ skillIds: [`s${i}`], agentIds: ["a1"], mode: "link" });
    }
    const list = loadScenes();
    expect(list).toHaveLength(20);
    expect(list.some((scene) => scene.skillIds[0] === "s0")).toBe(false);
  });

  it("自定义名字会保留", () => {
    expect(saveScene({ name: "前端三件套", skillIds: ["s1"], agentIds: ["a1"], mode: "link" })?.name).toBe("前端三件套");
  });

  it("resolveScene 过滤掉已不存在的技能与 Agent", () => {
    const scene = saveScene({ skillIds: ["s1", "s2", "gone"], agentIds: ["a1", "gone"], mode: "link" })!;
    const resolved = resolveScene(scene, [{ id: "s1" }, { id: "s2" }], [{ id: "a1" }]);
    expect(resolved.skillIds).toEqual(["s1", "s2"]);
    expect(resolved.agentIds).toEqual(["a1"]);
    expect(resolved.missingSkills).toBe(1);
    expect(resolved.missingAgents).toBe(1);
    expect(resolved.usable).toBe(true);
  });

  it("全部失效时 usable 为 false", () => {
    const scene = saveScene({ skillIds: ["s1"], agentIds: ["a1"], mode: "link" })!;
    expect(resolveScene(scene, [], [{ id: "a1" }]).usable).toBe(false);
    expect(resolveScene(scene, [{ id: "s1" }], []).usable).toBe(false);
  });

  it("touchScene 记录最近一次执行结果", () => {
    const scene = saveScene({ skillIds: ["s1"], agentIds: ["a1"], mode: "link" })!;
    touchScene(scene.id, 6, 1);
    const stored = loadScenes()[0];
    expect(stored.lastRun?.ok).toBe(6);
    expect(stored.lastRun?.failed).toBe(1);
  });

  it("删除后不在列表里", () => {
    const scene = saveScene({ skillIds: ["s1"], agentIds: ["a1"], mode: "link" })!;
    removeScene(scene.id);
    expect(loadScenes()).toHaveLength(0);
  });

  it("坏数据按空列表处理", () => {
    localStorage.setItem("xsv2-distribute-scenes-v1", "not json");
    expect(loadScenes()).toEqual([]);
    localStorage.setItem(
      "xsv2-distribute-scenes-v1",
      JSON.stringify([{ id: "x", name: "no arrays", mode: "link" }]),
    );
    expect(loadScenes()).toEqual([]);
  });

  it("summary 文案与默认命名一致", () => {
    expect(sceneSummary(2, 1)).toBe("2 技能 · 1 Agent");
  });
});
