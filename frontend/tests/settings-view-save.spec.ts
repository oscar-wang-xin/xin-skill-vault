/**
 * 设置页的「整份配置」写回串行化。
 *
 * 设置页没有保存按钮：任何改动都即时写盘。连点几次主题卡就会并发发出多份整份配置，
 * 完成顺序不保证——旧快照后落盘就会盖掉新状态。这里断言：
 * 并发只产生两次写入，且补写那一次用的是最新状态。
 */
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createSerializedSave } from "@/lib/serialized-save";
import { useUiStore } from "@/stores/ui";

const saveAppConfig = vi.fn();
const getAppConfig = vi.fn();

vi.mock("@/services/vault", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/services/vault")>();
  return {
    ...actual,
    saveAppConfig: (...args: unknown[]) => saveAppConfig(...args),
    getAppConfig: (...args: unknown[]) => getAppConfig(...args),
    getTrashStats: async () => null,
    listTrashPage: async () => null,
    serviceErrorText: (fallback: string) => fallback,
  };
});

vi.mock("vue-router", () => ({ useRoute: () => ({ query: {} }) }));

import SettingsView from "@/views/SettingsView.vue";

const configPayload = () => ({
  promptRoot: "C:\\Users\\x\\.xin-skill-vault\\prompts",
  language: "zh",
  startupBehavior: "window",
  closeBehavior: "ask",
  autoCheckUpdate: true,
  theme: "mech-gray",
  fontSize: 13,
  density: "cozy",
  motion: true,
  dialogMode: "modal",
  linkMode: "junction",
  distributeMode: "link",
  conflictBehavior: "ask",
  driftBehavior: "diff",
  ignoreRules: "",
  batchAbort: true,
  agentImportMode: "ask",
  updateRepo: "",
  updateMirrors: [],
  updateManifests: [],
  marketAutoRefresh: true,
  marketRefreshMinutes: 30,
  logRetentionDays: 3,
  trashRetentionDays: 0,
  backupDir: "",
  backupKeep: 5,
  autoBackupDaily: false,
  recommendUrl: "https://example.com/recommend.json",
  promptTipsUrl: "https://example.com/prompt-tips.json",
  disableRecommend: false,
  disablePromptTips: false,
});

describe("createSerializedSave", () => {
  it("collapses a burst of writes into a running one plus a single follow-up", async () => {
    const seen: string[] = [];
    const releases: Array<() => void> = [];
    const save = createSerializedSave<string>((label) => {
      seen.push(label);
      return new Promise((resolve) => releases.push(() => resolve(true)));
    });

    const first = save.run("a");
    const second = save.run("b");
    const third = save.run("c");
    expect(seen).toEqual(["a"]);
    expect(save.busy()).toBe(true);

    releases.shift()!();
    await flushPromises();
    // 中间那次被最后一次覆盖：只补写一次
    expect(seen).toEqual(["a", "c"]);

    releases.shift()!();
    await Promise.all([first, second, third]);
    expect(seen).toEqual(["a", "c"]);
    expect(save.busy()).toBe(false);
  });

  it("does not leave the queue stuck when a write rejects", async () => {
    let fail = true;
    const save = createSerializedSave<string>(async (label) => {
      if (fail) {
        fail = false;
        throw new Error(`write failed: ${label}`);
      }
      return true;
    });

    await expect(save.run("a")).rejects.toThrow("write failed: a");
    expect(save.busy()).toBe(false);
    await expect(save.run("b")).resolves.toBe(true);
  });
});

describe("settings view saves", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    saveAppConfig.mockReset();
    getAppConfig.mockReset().mockResolvedValue(configPayload());
  });

  it("serializes rapid theme changes and writes the newest state last", async () => {
    const written: Array<{ theme: string }> = [];
    const releases: Array<() => void> = [];
    saveAppConfig.mockImplementation((cfg: { theme: string }) => {
      written.push(cfg);
      return new Promise((resolve) => releases.push(() => resolve(cfg)));
    });

    const wrapper = mount(SettingsView, { global: { plugins: [createPinia()] } });
    await flushPromises();

    const cards = wrapper.findAll(".theme-card");
    expect(cards.length).toBeGreaterThanOrEqual(3);
    await cards[0].trigger("click");
    await cards[1].trigger("click");
    await cards[2].trigger("click");
    await flushPromises();

    // 三次点击只发出一次写
    expect(written.length).toBe(1);

    releases.shift()!();
    await flushPromises();
    // 期间攒下的改动补写一次，且用的是最新选中的主题
    expect(written.length).toBe(2);
    const ui = useUiStore();
    expect(written[1].theme).toBe(ui.theme);

    releases.shift()!();
    await flushPromises();
    expect(written.length).toBe(2);
    wrapper.unmount();
  });
});
