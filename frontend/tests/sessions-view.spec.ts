import { flushPromises, mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";

const toast = vi.fn();

vi.mock("@/stores/ui", () => ({
  useUiStore: () => ({ toast }),
}));

const confirmAction = vi.fn(async () => true);

vi.mock("@/lib/confirm", () => ({
  confirmAction: (...args: unknown[]) => confirmAction(...args),
}));

const listSessions = vi.fn();
const scanCleanup = vi.fn();
const deleteSessions = vi.fn();
const runCleanup = vi.fn();
const searchSessions = vi.fn();
const revealSessionPath = vi.fn();

vi.mock("@/services/vault", () => ({
  listSessions: (...args: unknown[]) => listSessions(...args),
  scanCleanup: (...args: unknown[]) => scanCleanup(...args),
  deleteSessions: (...args: unknown[]) => deleteSessions(...args),
  runCleanup: (...args: unknown[]) => runCleanup(...args),
  searchSessions: (...args: unknown[]) => searchSessions(...args),
  revealSessionPath: (...args: unknown[]) => revealSessionPath(...args),
  serviceErrorText: (fallback: string) => fallback,
}));

import SessionsView from "@/views/SessionsView.vue";

function sessionsPayload() {
  return {
    sessions: [
      {
        id: "claude:a",
        sourceId: "claude",
        source: "Claude Code",
        project: "D:\\Workspace\\alma\\app\\xin-crm",
        title: "关于合同三层模型",
        path: "C:\\Users\\x\\.claude\\projects\\p\\a.jsonl",
        size: 409 * 1024 * 1024,
        updated: "2026-12-12T14:03:00Z",
      },
      {
        id: "codex:b",
        sourceId: "codex",
        source: "Codex",
        project: "D:\\Workspace\\codex\\app",
        title: "",
        path: "C:\\Users\\x\\.codex\\sessions\\b.jsonl",
        size: 106 * 1024 * 1024,
        updated: "2026-12-01T21:05:00Z",
      },
    ],
    missing: [],
    totalSize: 515 * 1024 * 1024,
  };
}

function cleanupPayload() {
  return {
    items: [
      {
        ruleId: "codex-old-releases",
        label: "Codex 旧版本",
        category: "version",
        path: "C:\\Users\\x\\.codex\\packages\\standalone\\releases\\0.174.0-x",
        version: "0.174.0",
        size: 540 * 1024 * 1024,
        files: 46,
        modified: "2026-12-01T10:00:00Z",
        keep: false,
        risk: "safe",
        evidence: "旧版本可重新下载",
      },
      {
        ruleId: "codex-old-releases",
        label: "Codex 旧版本",
        category: "version",
        path: "C:\\Users\\x\\.codex\\packages\\standalone\\releases\\0.177.3-x",
        version: "0.177.3",
        size: 553 * 1024 * 1024,
        files: 46,
        modified: "2026-12-12T10:00:00Z",
        keep: true,
        risk: "safe",
        evidence: "当前版本",
      },
    ],
    infos: [
      {
        label: "OpenCode 数据库",
        path: "C:\\Users\\x\\.local\\share\\opencode\\opencode.db",
        size: 298 * 1024 * 1024,
        kind: "database",
        reason: "删文件等于整库损坏",
      },
      {
        label: "WorkBuddy 数据",
        path: "C:\\Users\\x\\.workbuddy",
        size: 0,
        kind: "storage",
        reason: "Electron 私有存储",
      },
    ],
    reclaim: 540 * 1024 * 1024,
    total: 1093 * 1024 * 1024,
    missing: [],
  };
}

beforeEach(() => {
  listSessions.mockReset().mockResolvedValue(sessionsPayload());
  scanCleanup.mockReset().mockResolvedValue(cleanupPayload());
  deleteSessions.mockReset().mockResolvedValue({ moved: ["C:\\Users\\x\\.claude\\projects\\p\\a.jsonl"], failed: [] });
  runCleanup.mockReset().mockResolvedValue({ moved: ["C:\\Users\\x\\.codex\\packages\\standalone\\releases\\0.174.0-x"], failed: [] });
  searchSessions.mockReset().mockResolvedValue({
    hits: [{ sourceId: "claude", source: "Claude Code", project: "D:\\x", path: "a.jsonl", line: 3, excerpt: "…三层模型…", updated: "2026-12-12T14:03:00Z" }],
    files: 2,
    scanned: 1000,
    truncated: false,
    tookMs: 42,
  });
  revealSessionPath.mockReset().mockResolvedValue(true);
  confirmAction.mockReset().mockResolvedValue(true);
  toast.mockReset();
});

// 表头也是 .ag-row，数据行要排除它。
const sessionRows = (w: ReturnType<typeof mount>) => w.findAll(".ss-row:not(.ag-row-head)");
const cleanupRows = (w: ReturnType<typeof mount>) => w.findAll(".ss-cln-row:not(.ag-row-head)");
const infoRows = (w: ReturnType<typeof mount>) => w.findAll(".ss-info-row:not(.ag-row-head)");

describe("sessions view", () => {
  it("lists agents on the left and sessions on the right", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    const items = wrapper.findAll(".agent-side .ag-item");
    // 「全部」+ Claude Code + Codex
    expect(items.length).toBe(3);
    expect(items[0].text()).toContain("全部");
    expect(items[1].text()).toContain("Claude Code");

    const rows = sessionRows(wrapper);
    expect(rows.length).toBe(2);
    expect(rows[0].text()).toContain("关于合同三层模型");
    // 空标题要显示占位，不能是空白行
    expect(rows[1].text()).toContain("未命名会话");
  });

  it("uses the same table header and custom checkbox as the agent page", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    const head = wrapper.find(".ss-row.ag-row-head");
    expect(head.text()).toContain("会话");
    expect(head.text()).toContain("项目");
    // 勾选是自定义 checkbox，不是原生 input
    const row = sessionRows(wrapper)[0];
    expect(row.find("button.checkbox").exists()).toBe(true);
    expect(row.find("input[type=checkbox]").exists()).toBe(false);
  });

  it("lists index-only sessions without open or delete actions", async () => {
    listSessions.mockResolvedValue({
      sessions: [
        {
          id: "cherry:s1",
          sourceId: "cherry",
          source: "Cherry Studio",
          project: "",
          title: "Cherry Assistant",
          path: "",
          size: 0,
          updated: "2026-07-27T08:30:24Z",
        },
      ],
      missing: [],
      totalSize: 0,
    });
    const wrapper = mount(SessionsView);
    await flushPromises();

    const row = sessionRows(wrapper)[0];
    expect(row.text()).toContain("Cherry Assistant");
    expect(row.find(".ss-nofile").exists()).toBe(true);
    // 没有文件就不给「目录」和「删除」
    expect(row.findAll(".ss-actions button").length).toBe(0);
  });

  it("filters the list by the selected agent", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    await wrapper.findAll(".agent-side .ag-item")[1].trigger("click");
    expect(sessionRows(wrapper).length).toBe(1);
  });

  it("searches transcripts and renders excerpts", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    const input = wrapper.find(".ss-search input");
    await input.setValue("三层模型");
    await input.trigger("keydown.enter");
    await flushPromises();

    expect(searchSessions).toHaveBeenCalledWith("三层模型");
    const hit = wrapper.find(".ss-hit-text");
    expect(hit.text()).toContain("三层模型");
  });

  /**
   * 搜索序号守卫：先搜 foo 再搜 foobar，foo 后返回时不能覆盖新结果，
   * 而且「正在搜」的开关只能由最新那次请求来关——否则会永远转圈。
   */
  it("drops a stale search response and keeps the searching flag honest", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    const releases: Array<(value: unknown) => void> = [];
    searchSessions.mockImplementation(
      () => new Promise((resolve) => releases.push(resolve)),
    );

    const hit = (excerpt: string) => ({
      hits: [{ sourceId: "claude", source: "Claude Code", project: "D:\\x", path: "a.jsonl", line: 1, excerpt, updated: "2026-12-12T14:03:00Z" }],
      files: 1,
      scanned: 100,
      truncated: false,
      tookMs: 5,
    });

    const input = wrapper.find(".ss-search input");
    await input.setValue("foo");
    await input.trigger("keydown.enter");
    expect(wrapper.find(".ss-searching").exists()).toBe(true);

    await input.setValue("foobar");
    await input.trigger("keydown.enter");
    expect(releases.length).toBe(2);

    // 旧查询先回来：结果与状态都不能动
    releases[0](hit("旧查询的命中"));
    await flushPromises();
    expect(wrapper.find(".ss-hit-text").exists()).toBe(false);
    expect(wrapper.find(".ss-searching").exists()).toBe(true);

    // 最新查询回来：结果落地，转圈收掉
    releases[1](hit("新查询的命中"));
    await flushPromises();
    expect(wrapper.find(".ss-hit-text").text()).toContain("新查询的命中");
    expect(wrapper.find(".ss-searching").exists()).toBe(false);
  });

  it("shows a skeleton during the first scan instead of an empty state", async () => {
    let release!: (value: unknown) => void;
    listSessions.mockReturnValue(
      new Promise((resolve) => {
        release = resolve;
      }),
    );
    const wrapper = mount(SessionsView);
    await flushPromises();

    // 扫描中：不能先闪一个「未检测到会话」
    expect(wrapper.find(".ss-empty").exists()).toBe(false);
    expect(wrapper.findAll(".sk-line").length).toBeGreaterThan(0);

    release(sessionsPayload());
    await flushPromises();

    expect(sessionRows(wrapper).length).toBe(2);
    expect(wrapper.findAll(".sk-line").length).toBe(0);
  });

  it("asks before deleting and lists what will go", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    await sessionRows(wrapper)[0].find(".ss-danger").trigger("click");
    await flushPromises();

    expect(confirmAction).toHaveBeenCalledTimes(1);
    const [message, options] = confirmAction.mock.calls[0] as [string, { tone: string; details: string[] }];
    expect(message).toContain("移到系统回收站");
    expect(options.tone).toBe("danger");
    const preview = options.details.join("\n");
    expect(preview).toContain("关于合同三层模型");
    expect(preview).toContain("合计");
    // 确认之后才真正调用后端
    expect(deleteSessions).toHaveBeenCalledTimes(1);
  });

  it("deletes nothing when the confirmation is dismissed", async () => {
    confirmAction.mockResolvedValue(false);
    const wrapper = mount(SessionsView);
    await flushPromises();

    await sessionRows(wrapper)[0].find(".ss-danger").trigger("click");
    await flushPromises();

    expect(confirmAction).toHaveBeenCalledTimes(1);
    expect(deleteSessions).not.toHaveBeenCalled();
  });

  it("switches to cleanup and marks the kept version as disabled", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    await wrapper.findAll(".res-tab")[1].trigger("click");
    await flushPromises();

    expect(scanCleanup).toHaveBeenCalled();
    const rows = cleanupRows(wrapper);
    expect(rows.length).toBe(2);
    expect(rows[1].classes()).toContain("dim");
    expect(rows[1].find("button.checkbox").attributes("disabled")).toBeDefined();

    // 勾选可清理项后工具栏按钮才可用（tab 上的「清理」不算）
    const cleanButton = () => wrapper.find(".cln-bar .btn.danger");
    expect(cleanButton().attributes("disabled")).toBeDefined();

    await rows[0].trigger("click");
    expect(cleanButton().attributes("disabled")).toBeUndefined();
  });

  it("lists objects that must not be deleted, with unknown sizes as a dash", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    await wrapper.findAll(".res-tab")[1].trigger("click");
    await flushPromises();

    const rows = infoRows(wrapper);
    expect(rows.length).toBe(2);
    expect(rows[0].text()).toContain("OpenCode 数据库");
    expect(rows[0].text()).toContain("298 MB");
    // 未统计大小的项显示破折号，不能显示 0 B
    expect(rows[1].text()).toContain("—");
    expect(rows[1].text()).not.toContain("0 B");
    expect(rows[0].find(".ss-lock").exists()).toBe(true);
  });

  it("refuses to pick an item whose tool is running", async () => {
    const payload = cleanupPayload();
    scanCleanup.mockResolvedValue({
      ...payload,
      items: [{ ...payload.items[0], blocked: "codex.exe" }, payload.items[1]],
    });
    const wrapper = mount(SessionsView);
    await flushPromises();

    await wrapper.findAll(".res-tab")[1].trigger("click");
    await flushPromises();

    const row = cleanupRows(wrapper)[0];
    expect(row.text()).toContain("codex.exe");
    expect(row.find("button.checkbox").attributes("disabled")).toBeDefined();

    await row.trigger("click");
    // 勾不上，清理按钮保持禁用
    expect(wrapper.find(".cln-bar .btn.danger").attributes("disabled")).toBeDefined();
  });

  it("moves picked items to the trash and reloads", async () => {
    const wrapper = mount(SessionsView);
    await flushPromises();

    await wrapper.findAll(".res-tab")[1].trigger("click");
    await flushPromises();
    await cleanupRows(wrapper)[0].trigger("click");

    await wrapper.find(".cln-bar .btn.danger").trigger("click");
    await flushPromises();

    expect(runCleanup).toHaveBeenCalledWith(["C:\\Users\\x\\.codex\\packages\\standalone\\releases\\0.174.0-x"]);
    // 删除后重新扫描，不是本地删掉一行
    expect(scanCleanup).toHaveBeenCalledTimes(2);
    expect(toast).toHaveBeenCalled();
  });
});
