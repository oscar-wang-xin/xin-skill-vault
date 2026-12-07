/**
 * 导航快捷键（G 开头的两段式组合）。
 *
 * 这些组合一直显示在侧边栏 tooltip 里，但此前没有实现，
 * 按下去毫无反应。这里把「按 G 是否需要第二键」「什么情况下让位」钉住。
 */
import { describe, expect, it } from "vitest";

import { routes } from "@/router";

/** 复刻 App.vue 里的映射规则，确保 meta 书写格式被覆盖。 */
const buildMap = () => {
  const map = new Map<string, string>();
  for (const r of routes) {
    const shortcut = String(r.meta?.shortcut ?? "").trim().toLowerCase();
    if (shortcut.startsWith("g ") && shortcut.length === 3) {
      map.set(shortcut.slice(2), r.path);
    }
  }
  return map;
};

describe("navigation shortcuts", () => {
  it("exposes a second key for every navigable route", () => {
    const map = buildMap();
    const navigable = routes.filter((r) => r.meta?.titleKey && !r.meta?.hidden);
    expect(map.size).toBe(navigable.length);
  });

  it("maps the documented keys to the right pages", () => {
    const map = buildMap();
    expect(map.get("o")).toBe("/overview");
    expect(map.get("l")).toBe("/library");
    expect(map.get("d")).toBe("/agent");
    expect(map.get("m")).toBe("/market");
    expect(map.get("j")).toBe("/projects");
    expect(map.get("p")).toBe("/prompts");
    expect(map.get("s")).toBe("/settings");
    expect(map.get("t")).toBe("/trash");
  });

  // 同一个字母不能指向两个页面，否则按下去不知道去哪。
  it("has no duplicate second keys", () => {
    const seen = new Map<string, string>();
    for (const r of routes) {
      const shortcut = String(r.meta?.shortcut ?? "").trim().toLowerCase();
      if (!shortcut.startsWith("g ")) continue;
      const key = shortcut.slice(2);
      expect(seen.has(key)).toBe(false);
      seen.set(key, r.path);
    }
    expect(seen.size).toBeGreaterThan(0);
  });

  // 快捷键格式必须是「G + 空格 + 单字符」，界面上也是这么显示的。
  it("uses the documented G-key format", () => {
    for (const r of routes) {
      const shortcut = String(r.meta?.shortcut ?? "").trim();
      if (!shortcut) continue;
      expect(shortcut).toMatch(/^G [A-Z]$/);
    }
  });
});
