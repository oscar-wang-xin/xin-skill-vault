import { describe, expect, it } from "vitest";

import { findNewAgents, shortOf, PRESET_AGENT_DIRS } from "@/lib/agent-scan";
import type { Agent, AgentDir } from "@/lib/types";

const agent = (id: string, path: string): Agent => ({
  id,
  name: id,
  short: "XX",
  color: "#000",
  path,
  detected: true,
  writable: true,
  count: 0,
  mode: "symlink",
});

const dir = (id: string, path: string, enabled = true): AgentDir => ({
  id,
  name: id,
  path,
  enabled,
});

describe("findNewAgents", () => {
  it("只返回启用且未纳管的目录", () => {
    const dirs = [dir("a", "~/.a/skills"), dir("b", "~/.b/skills", false)];
    const found = findNewAgents([], dirs, () => true);
    expect(found.map((a) => a.id)).toEqual(["a"]);
  });

  it("按 id 或路径去重，不会重复加入", () => {
    const dirs = [dir("a", "~/.a/skills"), dir("b", "~/.b/skills")];
    const existing = [agent("a", "~/.x/other")];
    const found = findNewAgents(existing, dirs, () => true);
    expect(found.map((a) => a.id)).toEqual(["b"]);
  });

  it("短名缺失时从名字推导", () => {
    const dirs: AgentDir[] = [{ id: "x", name: "Cursor", path: "~/.cursor/skills", enabled: true }];
    expect(findNewAgents([], dirs)[0].short).toBe("CU");
    expect(shortOf("英文 Agent")).toBe("AG");
  });

  it("预置清单带品牌图标，扫描时一并带过去", () => {
    const cursor = PRESET_AGENT_DIRS.find((d) => d.id === "cursor")!;
    expect(cursor.icon).toBe("cursor");
    const found = findNewAgents([], [cursor], () => true);
    expect(found[0].icon).toBe("cursor");
  });

  it("预置清单本身没有重复 id 或路径", () => {
    expect(new Set(PRESET_AGENT_DIRS.map((d) => d.id)).size).toBe(PRESET_AGENT_DIRS.length);
    expect(new Set(PRESET_AGENT_DIRS.map((d) => d.path)).size).toBe(PRESET_AGENT_DIRS.length);
  });
});

describe("本机探测", () => {
  it("默认只发现本机存在的目录", () => {
    const dirs: AgentDir[] = [
      { id: "a", name: "A", path: "~/.a/skills", enabled: true },
      { id: "b", name: "B", path: "~/.b/skills", enabled: true },
    ];
    const found = findNewAgents([], dirs, (p) => p === "~/.a/skills");
    expect(found.map((d) => d.id)).toEqual(["a"]);
  });
});
