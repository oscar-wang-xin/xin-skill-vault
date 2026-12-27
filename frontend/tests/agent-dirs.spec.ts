import { describe, expect, it } from "vitest";

import { mergeAgentDirs } from "@/lib/agent-dirs";
import type { AgentDir } from "@/lib/types";

const catalog: AgentDir[] = [
  {
    id: "test-agent",
    name: "Test Agent",
    path: "~/.test-agent/skills",
    short: "TA",
    enabled: true,
    preset: true,
    kind: "system",
    detected: true,
  },
];

describe("mergeAgentDirs", () => {
  it("honors backend detected state instead of local browser probing", () => {
    const result = mergeAgentDirs(catalog, [], {});
    expect(result.list[0].detected).toBe(true);
  });

  it("keeps user overrides on system entries", () => {
    const result = mergeAgentDirs(catalog, [], { "test-agent": { enabled: false } });
    expect(result.list[0].enabled).toBe(false);
    expect(result.editedIds).toEqual(["test-agent"]);
  });

  it("clears stale detected and residual state when path changes", () => {
    const withResidual: AgentDir[] = [{ ...catalog[0], detected: false, residual: true }];
    const result = mergeAgentDirs(withResidual, [], {
      "test-agent": { path: "~/.moved-agent/skills" },
    });
    expect(result.list[0].detected).toBe(false);
    expect(result.list[0].residual).toBeUndefined();
    expect(result.list[0].path).toBe("~/.moved-agent/skills");
  });
});
