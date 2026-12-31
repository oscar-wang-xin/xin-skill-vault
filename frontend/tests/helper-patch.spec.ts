import { describe, expect, it } from "vitest";

import { helperConfigPatch } from "@/lib/helper-patch";
import type { HelperConfigDTO } from "@/services/vault";

function base(): HelperConfigDTO {
  return {
    enabled: true,
    edge: "right",
    y: 0.5,
    defaultExpanded: false,
    hoverExpand: true,
    toggleHotkey: "Ctrl+Alt+P",
    collectHotkey: "Ctrl+Alt+S",
    collectCategoryMode: "last",
    fixedCategory: "未分类",
    wordHandle: true,
    restoreClipboard: true,
    autoStart: false,
    lastCollectCategory: "未分类",
  };
}

describe("helperConfigPatch", () => {
  it("没有改动时返回空补丁", () => {
    expect(helperConfigPatch(base(), base())).toEqual({});
  });

  it("只挑出相对同步快照改过的字段", () => {
    const synced = base();
    const h = { ...synced, hoverExpand: false, toggleHotkey: "Ctrl+Shift+X" };
    expect(helperConfigPatch(h, synced)).toEqual({ hoverExpand: false, toggleHotkey: "Ctrl+Shift+X" });
  });

  it("设置页挂着旧快照时，改别的开关不会把托盘改过的 enabled 一起回写", () => {
    // 场景：设置页在 enabled=false 时挂载；随后托盘把 enabled 改成 true；
    // 用户只在设置页改了 hoverExpand → 补丁里不能有 enabled。
    const synced = { ...base(), enabled: false };
    const h = { ...synced, hoverExpand: false };
    const patch = helperConfigPatch(h, synced);
    expect(patch).toEqual({ hoverExpand: false });
    expect("enabled" in patch).toBe(false);

    // save = 最新磁盘配置(enabled=true) 合并补丁 → enabled 保持 true
    const fresh = { ...base(), enabled: true };
    expect({ ...fresh, ...patch }.enabled).toBe(true);
  });
});
