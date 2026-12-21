/**
 * 技能库的 Agent 索引与单条分发切换。
 *
 * 索引按 id 建表：查名字、算圆点都是 O(1)，不再每行扫一遍 agents（同 AgentsView entryIndex）。
 * 单条技能的「分发到 / 从 Agent 移除」也收在这里，页面只负责渲染与布局。
 */
import { computed, type ComputedRef } from "vue";

import { t } from "@/i18n";
import type { AgentDot } from "@/components/library/SkillRow.vue";
import type { Agent, Skill } from "@/lib/types";
import { serviceErrorText } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

export interface LibraryAgentsOptions {
  agents: ComputedRef<Agent[]>;
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
}

export function useLibraryAgents({ agents, ui, vault }: LibraryAgentsOptions) {
  /** Agent 索引：查名字、算圆点都按 id O(1)，不再每行扫一遍 agents。 */
  const agentIndex = computed(() => {
    const map = new Map<string, Agent>();
    for (const agent of agents.value) map.set(agent.id, agent);
    return map;
  });
  const agentOf = (id: string) => agentIndex.value.get(id);
  const agentName = (id: string) => agentOf(id)?.name ?? id;

  /** 只渲染真实存在的 Agent；图标、emoji、字母缩写由 AgentGlyph 统一回退。 */
  const dotsOf = (ids: string[] = [], size = 18): AgentDot[] =>
    ids
      .filter((id) => agentIndex.value.has(id))
      .map((id) => {
        const a = agentIndex.value.get(id);
        return {
          id,
          icon: a?.icon ?? "",
          short: a?.short ?? "",
          name: a?.name ?? id,
          color: a?.color ?? "#94a3b8",
          size,
        };
      });

  const detectedAgents = computed(() => agents.value.filter((a) => a.detected).length);

  const toggleAgent = async (s: Skill, agentId: string) => {
    if (!s.enabled) {
      ui.toast(t("library.the_skill_has_been_disabled_enable_it_first_before_distributing"), "warn");
      return;
    }
    if (s.agents.includes(agentId)) {
      await removeAgent(s, agentId);
      return;
    }
    const result = await vault.distributeToAgents([s.id], [agentId], vault.distributeMode);
    if (!result) {
      ui.toast(t("library.distribute_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
      return;
    }
    if (result.errors?.length) {
      ui.toast(t("library.distribute_failed", { error: result.errors[0]?.message ?? t("library.unknown_error") }), "warn");
      return;
    }
    ui.toast(t("library.distributed_to", { name: agentName(agentId) }), "ok");
  };

  const removeAgent = async (s: Skill, agentId: string) => {
    const result = await vault.removeFromAgent([s.id], agentId);
    if (!result) {
      ui.toast(t("library.remove_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("library.remove_failed", { error: errors[0]?.message ?? t("library.unknown_error") }), "warn");
      return;
    }
    ui.toast(t("library.removed_from", { agent: agentOf(agentId)?.name ?? agentId, name: s.name }), "ok");
  };

  return {
    agentIndex,
    agentOf,
    agentName,
    dotsOf,
    detectedAgents,
    toggleAgent,
    removeAgent,
  };
}
