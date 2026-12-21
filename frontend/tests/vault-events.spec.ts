/**
 * 变更事件的合并窗口：批量导入会连发上百个事件，只应该换来一次刷新。
 */
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  createVaultChangeQueue,
  mergeVaultScopes,
  notifyVaultChanged,
  onVaultChanged,
  type VaultChangeScope,
} from "@/lib/vault-events";

describe("mergeVaultScopes", () => {
  it("keeps the first scope when nothing else is pending", () => {
    expect(mergeVaultScopes(null, "skills")).toBe("skills");
    expect(mergeVaultScopes(null, "projects")).toBe("projects");
  });

  it("upgrades to all as soon as all or both scopes are pending", () => {
    expect(mergeVaultScopes("skills", "all")).toBe("all");
    expect(mergeVaultScopes("all", "skills")).toBe("all");
    expect(mergeVaultScopes("skills", "projects")).toBe("all");
    expect(mergeVaultScopes("projects", "skills")).toBe("all");
    expect(mergeVaultScopes("skills", "skills")).toBe("skills");
  });
});

describe("createVaultChangeQueue", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("collapses a burst of notifications into one merged callback", () => {
    vi.useFakeTimers();
    const seen: VaultChangeScope[] = [];
    const queue = createVaultChangeQueue((scope) => seen.push(scope), 200);

    queue.push("skills");
    queue.push("skills");
    queue.push("projects");
    expect(seen).toEqual([]);

    vi.advanceTimersByTime(200);
    expect(seen).toEqual(["all"]);
  });

  it("runs again after the window closes", () => {
    vi.useFakeTimers();
    const seen: VaultChangeScope[] = [];
    const queue = createVaultChangeQueue((scope) => seen.push(scope), 200);

    queue.push("skills");
    vi.advanceTimersByTime(200);
    queue.push("projects");
    vi.advanceTimersByTime(200);
    expect(seen).toEqual(["skills", "projects"]);
  });

  it("drops the pending callback when cancelled", () => {
    vi.useFakeTimers();
    const seen: VaultChangeScope[] = [];
    const queue = createVaultChangeQueue((scope) => seen.push(scope), 200);

    queue.push("all");
    queue.cancel();
    vi.advanceTimersByTime(1000);
    expect(seen).toEqual([]);
  });
});

describe("notifyVaultChanged / onVaultChanged", () => {
  it("delivers the scope and stops after unsubscribing", () => {
    const seen: VaultChangeScope[] = [];
    const off = onVaultChanged((scope) => seen.push(scope));
    notifyVaultChanged("skills");
    notifyVaultChanged();
    off();
    notifyVaultChanged("projects");
    expect(seen).toEqual(["skills", "all"]);
  });
});
