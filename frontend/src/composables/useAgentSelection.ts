/**
 * Agent 页的「当前选中」状态：默认排序、首次定位、跨会话记忆。
 *
 * 从 AgentsView 抽出来：这段只关心选中哪一个 Agent 与怎么记住它，
 * 与页面布局和具体操作无关。
 */
import { computed, ref, watch, type ComputedRef, type Ref } from "vue";

import type { Agent } from "@/lib/types";

const LAST_AGENT_KEY = "xsv2-last-agent";

export interface AgentSelectionOptions {
  agents: Ref<Agent[]>;
  /** 某个 Agent 已有的技能数，用于默认排序。 */
  countOf: (agentId: string) => number;
  agentName: (agent: Agent) => string;
  /** 后端数据就绪：生产环境要等库与目录条目都加载完。 */
  ready: ComputedRef<boolean>;
  /** 一个 Agent 都没有时用的占位项。 */
  fallback: Agent;
}

export function useAgentSelection({ agents, countOf, agentName, ready, fallback }: AgentSelectionOptions) {
  const nameCollator = new Intl.Collator("zh-Hans-CN", { numeric: true, sensitivity: "base" });

  /** 默认按已有技能数降序，再按名称升序。 */
  const targets = computed<Agent[]>(() =>
    [...agents.value].sort((a, b) => {
      const diff = countOf(b.id) - countOf(a.id);
      if (diff !== 0) return diff;
      return nameCollator.compare(agentName(a), agentName(b)) || a.id.localeCompare(b.id);
    }),
  );

  const rememberAgent = (id: string) => {
    if (id) localStorage.setItem(LAST_AGENT_KEY, id);
  };

  const agentId = ref<string>(localStorage.getItem(LAST_AGENT_KEY) || "");
  const agentBooted = ref(false);
  const agentsReady = ready;

  /** 首次进入用上次的 Agent；它不在了就退到第一个。 */
  const bootAgent = () => {
    if (!agentsReady.value) {
      agentBooted.value = false;
      return;
    }
    if (!targets.value.length) {
      agentBooted.value = true;
      return;
    }
    if (!agentBooted.value) {
      const saved = localStorage.getItem(LAST_AGENT_KEY) || "";
      const picked = targets.value.some((a) => a.id === saved) ? saved : targets.value[0].id;
      agentId.value = picked;
      rememberAgent(picked);
      agentBooted.value = true;
      return;
    }
    if (!targets.value.some((a) => a.id === agentId.value)) {
      agentId.value = targets.value[0].id;
      rememberAgent(agentId.value);
    }
  };

  watch(
    [() => agentsReady.value, () => targets.value.map((a) => a.id).join("|")],
    bootAgent,
    { immediate: true },
  );

  const current = computed<Agent>(
    () => targets.value.find((a) => a.id === agentId.value) ?? targets.value[0] ?? fallback,
  );

  return { targets, agentId, agentBooted, agentsReady, rememberAgent, bootAgent, current };
}
