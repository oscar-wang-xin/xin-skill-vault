import { computed, nextTick, ref } from "vue";
import { beforeEach, describe, expect, it } from "vitest";

import { useAgentSelection } from "../src/composables/useAgentSelection";
import type { Agent } from "../src/lib/types";

const FALLBACK = { id: "", name: "", short: "", color: "", icon: "", path: "" } as unknown as Agent;

function makeAgent(id: string, name: string): Agent {
  return { id, name, short: "", color: "", icon: "", path: `/x/${id}`, detected: true } as Agent;
}

const counts: Record<string, number> = { a: 5, b: 2, c: 2 };

function setup(agents: Agent[], saved: string | null) {
  if (saved === null) localStorage.removeItem("xsv2-last-agent");
  else localStorage.setItem("xsv2-last-agent", saved);
  const list = ref(agents);
  return useAgentSelection({
    agents: list,
    countOf: (id) => counts[id] ?? 0,
    agentName: (a) => a.name || a.id,
    ready: computed(() => true),
    fallback: FALLBACK,
  });
}

describe("useAgentSelection", () => {
  beforeEach(() => localStorage.clear());

  it("默认按技能数降序，同数按名称升序", () => {
    const { targets } = setup([makeAgent("b", "Beta"), makeAgent("a", "Alpha"), makeAgent("c", "Charlie")], null);
    expect(targets.value.map((a) => a.id)).toEqual(["a", "b", "c"]);
  });

  it("首次进入用上次记住的 Agent", async () => {
    const { current, agentId } = setup([makeAgent("a", "Alpha"), makeAgent("b", "Beta")], "b");
    await nextTick();
    expect(agentId.value).toBe("b");
    expect(current.value.id).toBe("b");
  });

  it("记住的 Agent 不在了就退到第一个", async () => {
    const { current } = setup([makeAgent("a", "Alpha"), makeAgent("b", "Beta")], "gone");
    await nextTick();
    expect(current.value.id).toBe("a");
  });

  it("rememberAgent 会写进 localStorage", () => {
    const { rememberAgent } = setup([makeAgent("a", "Alpha")], null);
    rememberAgent("a");
    expect(localStorage.getItem("xsv2-last-agent")).toBe("a");
  });
});
