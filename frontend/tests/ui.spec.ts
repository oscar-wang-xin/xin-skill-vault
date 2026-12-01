import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useUiStore } from "@/stores/ui";

describe("ui toasts", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("相同文案和类型只保留一条", () => {
    const ui = useUiStore();
    ui.toast("已保存", "ok");
    ui.toast("已保存", "ok");
    expect(ui.toasts).toHaveLength(1);
    ui.toast("已保存", "warn");
    expect(ui.toasts).toHaveLength(2);
    vi.advanceTimersByTime(2500);
    expect(ui.toasts).toHaveLength(0);
  });
});
