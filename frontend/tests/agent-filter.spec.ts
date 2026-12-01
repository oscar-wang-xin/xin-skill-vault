import { describe, expect, it } from "vitest";

import { sortAgentDirs } from "@/lib/agent-filter";
import type { AgentDir } from "@/lib/types";

const dir = (name: string, path: string, enabled: boolean, kind: "system" | "user" = "system"): AgentDir => ({
  id: name,
  name,
  path,
  enabled,
  kind,
});

const base = [
  dir("Cursor", "~/.cursor/skills", true),
  dir("Claude Code", "~/.claude/skills", false),
  dir("Grok Build", "~/.grok/skills", true),
  dir("我的私有技能", "~/my-skills", true, "user"),
];

const query = (patch: Partial<Parameters<typeof sortAgentDirs>[1]>) => ({
  q: "",
  status: "all" as const,
  sortKey: "enabled" as const,
  sortDir: -1 as const,
  ...patch,
});

describe("Agent 列表搜索 / 筛选 / 排序", () => {
  it("按名称或目录搜索，忽略大小写", () => {
    expect(sortAgentDirs(base, query({ q: "grok" })).map((d) => d.name)).toEqual(["Grok Build"]);
    expect(sortAgentDirs(base, query({ q: ".cursor" })).map((d) => d.name)).toEqual(["Cursor"]);
  });

  it("按启用状态筛选", () => {
    expect(sortAgentDirs(base, query({ status: "on" })).map((d) => d.name)).toEqual([
      "我的私有技能",
      "Cursor",
      "Grok Build",
    ]);
    expect(sortAgentDirs(base, query({ status: "off" })).map((d) => d.name)).toEqual(["Claude Code"]);
  });

  it("按名称正序 / 倒序", () => {
    const asc = sortAgentDirs(base, query({ sortKey: "name", sortDir: 1 })).map((d) => d.name);
    const desc = sortAgentDirs(base, query({ sortKey: "name", sortDir: -1 })).map((d) => d.name);
    expect(asc[0]).toBe("我的私有技能");
    expect(desc[0]).toBe("Grok Build");
    expect([...asc].reverse()).toEqual(desc);
  });

  it("按启用状态排序，同状态内仍按名称", () => {
    const asc = sortAgentDirs(base, query({ sortKey: "enabled", sortDir: 1 }));
    expect(asc.map((d) => d.enabled)).toEqual([false, true, true, true]);
    expect(asc.slice(1).map((d) => d.name)).toEqual(["我的私有技能", "Cursor", "Grok Build"]);

    const desc = sortAgentDirs(base, query({ sortKey: "enabled", sortDir: -1 }));
    expect(desc.map((d) => d.enabled)).toEqual([true, true, true, false]);
    expect(desc.slice(0, 3).map((d) => d.name)).toEqual(["我的私有技能", "Cursor", "Grok Build"]);
    expect(desc[3].name).toBe("Claude Code");
  });

  it("搜索与状态筛选可叠加", () => {
    const found = sortAgentDirs(base, query({ q: "grok", status: "on" }));
    expect(found.map((d) => d.name)).toEqual(["Grok Build"]);
    expect(sortAgentDirs(base, query({ q: "grok", status: "off" }))).toEqual([]);
  });
});

describe("默认排序", () => {
  it("启用在前，同状态按名称 A→Z", () => {
    const sorted = sortAgentDirs(base, { q: "", status: "all", sortKey: "enabled", sortDir: -1 });
    expect(sorted.map((d) => [d.name, d.enabled])).toEqual([
      ["我的私有技能", true],
      ["Cursor", true],
      ["Grok Build", true],
      ["Claude Code", false],
    ]);
  });
});
