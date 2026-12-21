/**
 * 「跟随系统」不能把用户手动选的主题永久覆盖掉。
 */
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";

import { useUiStore } from "@/stores/ui";

describe("theme mode", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
  });

  it("restores the manual theme after leaving follow-system", () => {
    const ui = useUiStore();
    ui.applyTheme("night");
    expect(ui.manualTheme).toBe("night");

    ui.setThemeMode("system");
    // jsdom 没有 matchMedia，按浅色处理：生效主题变成 mech-gray，但手动选择还留着。
    expect(ui.theme).toBe("mech-gray");
    expect(ui.manualTheme).toBe("night");
    expect(localStorage.getItem("xsv2-theme-manual")).toBe("night");

    ui.setThemeMode("manual");
    expect(ui.theme).toBe("night");
    expect(localStorage.getItem("xsv2-theme")).toBe("night");
  });

  it("picks the manual theme back up on the next start", () => {
    localStorage.setItem("xsv2-theme-mode", "system");
    localStorage.setItem("xsv2-theme", "mech-gray");
    localStorage.setItem("xsv2-theme-manual", "night");
    const ui = useUiStore();
    // 跟随系统期间生效的是系统主题
    expect(ui.theme).toBe("mech-gray");
    expect(ui.manualTheme).toBe("night");
    ui.setThemeMode("manual");
    expect(ui.theme).toBe("night");
  });
});
