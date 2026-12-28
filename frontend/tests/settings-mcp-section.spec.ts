/**
 * MCP 设置独立分区：与「通用」同级，不再嵌在通用页末尾。
 */
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const getAppConfig = vi.fn();
const saveAppConfig = vi.fn();
const routeQuery = vi.fn(() => ({} as Record<string, string>));

vi.mock("@/services/vault", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/services/vault")>();
  return {
    ...actual,
    getAppConfig: (...args: unknown[]) => getAppConfig(...args),
    saveAppConfig: (...args: unknown[]) => saveAppConfig(...args),
    getTrashStats: async () => null,
    listTrashPage: async () => null,
    serviceErrorText: (fallback: string) => fallback,
  };
});

vi.mock("vue-router", () => ({ useRoute: () => ({ query: routeQuery() }) }));

vi.mock("@/bindings/xinskillvault/internal/vault/service.js", () => ({
  McpDoctor: async () => ({ ok: false, exists: false, toolCount: 0, skillCount: 0, promptCount: 0, configSnippet: "" }),
  GetStorageUsage: async () => null,
}));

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
  autoBackup: false,
  mcpAllowWrite: false,
  helperEnabled: true,
  helperHidden: false,
  wordHandle: true,
  restoreClipboard: true,
  autoStart: false,
  collectCategoryMode: "last",
  fixedCategory: "未分类",
  hoverExpand: true,
  defaultExpanded: false,
  toggleHotkey: "Ctrl+Alt+P",
  collectHotkey: "Ctrl+Alt+S",
});

describe("settings MCP section", () => {
  beforeEach(() => {
    localStorage.clear();
    setActivePinia(createPinia());
    getAppConfig.mockReset().mockResolvedValue(configPayload());
    saveAppConfig.mockReset().mockResolvedValue(true);
    routeQuery.mockReset().mockReturnValue({});
  });

  const mountView = async () => {
    const wrapper = mount(SettingsView, { global: { plugins: [createPinia()] } });
    await flushPromises();
    return wrapper;
  };

  it("exposes MCP as a top-level section next to General", async () => {
    const wrapper = await mountView();
    const nav = wrapper.findAll("button").map((b) => b.text());
    expect(nav).toContain("通用");
    expect(nav).toContain("MCP");

    // 通用分区不再包含 MCP 标题
    const generalBtn = wrapper.findAll("button").find((b) => b.text() === "通用")!;
    await generalBtn.trigger("click");
    expect(wrapper.find(".set-panel h2").text()).toBe("通用");
    expect(wrapper.find(".set-panel").text()).not.toContain("MCP server（本地只读）");

    // MCP 分区独立渲染
    const mcpBtn = wrapper.findAll("button").find((b) => b.text() === "MCP")!;
    await mcpBtn.trigger("click");
    expect(wrapper.find(".set-panel h2").text()).toBe("MCP server（本地只读）");
  });

  it("supports ?section=mcp deep link", async () => {
    routeQuery.mockReturnValue({ section: "mcp" });
    const wrapper = await mountView();
    expect(wrapper.find(".set-panel h2").text()).toBe("MCP server（本地只读）");
  });
});
