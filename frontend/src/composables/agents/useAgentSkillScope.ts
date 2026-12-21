/**
 * Agent 页的「当前 Agent 的技能」范围：本地增删覆盖、每 Agent 模式、目录索引与行状态。
 *
 * 从 AgentsView 抽出来：这段只关心「这个 Agent 有哪些技能、每一行长什么样」，
 * 与弹层、导入导出等交互无关，单独放便于测试。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import { useAgentSelection } from "@/composables/useAgentSelection";
import { entryDisabled, entrySize } from "@/lib/agent-entry-list";
import { localTime } from "@/lib/time";
import type { Agent, Skill } from "@/lib/types";
import type { AgentDirEntry, AgentFinding } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

/** 技能库自身也记在 Agent 列表里，但不在这一页展示。 */
export const INTERNAL_AGENT_ID = "xin-skill-vault";

const FALLBACK: Agent = {
  id: "",
  name: "",
  short: "",
  color: "#94a3b8",
  path: "",
  detected: false,
  writable: false,
  count: 0,
  mode: "symlink",
};

export interface AgentSkillScopeOptions {
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
}

export function useAgentSkillScope({ ui, vault }: AgentSkillScopeOptions) {
  /** 与技能库共用同一份 Agent 列表，分发后的计数会同步 */
  const agents = computed<Agent[]>(() => vault.agents.filter((a) => a.id !== INTERNAL_AGENT_ID));

  /** `${skillId}:${agentId}`：这一行已从该 Agent 删除 */
  const removed = ref<string[]>([]);
  /** 通过「添加技能」补进某个 Agent 的技能 id */
  const extra = ref<Record<string, string[]>>({});
  /** 链接 / 复制的本地覆盖 */
  const modes = ref<Record<string, string>>({});
  const checked = ref<string[]>([]);
  const viewMode = ref<"list" | "card">("list");

  const rowKey = (agent: string, skill: string) => `${skill}:${agent}`;

  const skillsOf = (agent: string): Skill[] =>
    vault.skills.filter(
      (s) => (s.agents ?? []).includes(agent) || (extra.value[agent] ?? []).includes(s.id),
    );

  const countOf = (agent: string) => {
    const scanned = vault.agentEntries.filter((entry) => entry.agentId === agent).length;
    return scanned || skillsOf(agent).filter((s) => !removed.value.includes(rowKey(agent, s.id))).length;
  };

  const agentName = (a: Agent) => a.name || a.id;
  // 选中哪个 Agent、怎么记住它，交给 composable；页面只管布局与操作。
  const { targets, agentId, agentBooted, rememberAgent, current } = useAgentSelection({
    agents,
    countOf,
    agentName,
    ready: computed(() => !import.meta.env.PROD || (vault.backendLoaded && vault.agentEntriesLoaded)),
    fallback: FALLBACK,
  });

  const detectedCount = computed(() => agents.value.filter((a) => a.detected).length);

  const skills = computed<Skill[]>(() =>
    skillsOf(current.value.id).filter((s) => !removed.value.includes(rowKey(current.value.id, s.id))),
  );

  /** 当前 Agent 目录扫描到的全部 Skill。 */
  const directoryEntries = computed<AgentDirEntry[]>(() =>
    vault.agentEntries.filter((entry) => entry.agentId === current.value.id),
  );

  /** 当前 Agent 是否已经有任何 Skill（含已扫描到、尚未并入关系的条目）。 */
  const hasSkills = computed(() => skills.value.length > 0 || directoryEntries.value.length > 0);

  /* ---------- Skill 列表：搜索、排序与筛选由 lib/agent-entry-list 提供 ---------- */
  const skillForEntry = (entry: AgentDirEntry): Skill => {
    const actual = vault.skills.find((item) => item.slug === entry.slug);
    const base: Skill = actual
      ? { ...actual }
      : {
          id: `agent:${current.value.id}:${entry.slug}:${entry.status}`,
          slug: entry.slug,
          name: entry.name,
          icon: "📦",
          desc: entry.detail || entry.path,
          tags: [],
          version: "—",
          source: "dir",
          sourceLabel: current.value.name,
          updated: t("agents.just"),
          updatedAt: 0,
          size: entrySize(entry.sizeBytes),
          files: 0,
          hash: entry.hash || "",
          enabled: true,
          agents: [current.value.id],
          group: current.value.name,
          note: false,
        };
    return {
      ...base,
      vaultLinked: entry.linked,
      name: entry.name || base.name,
      slug: entry.slug,
      enabled: !entryDisabled(entry),
      agents: [...new Set([...(base.agents || []), current.value.id])],
      sourceLabel: current.value.name,
      author: "",
    };
  };

  const openAgentEntry = (entry: AgentDirEntry) => {
    const queue = directoryEntries.value.map((item) => skillForEntry(item));
    ui.openSkill(skillForEntry(entry), queue, {
      id: current.value.id,
      name: current.value.name,
      path: current.value.path,
    });
  };

  const isChecked = (id: string) => checked.value.includes(id);
  const selectedCount = computed(() => skills.value.filter((s) => isChecked(s.id)).length);

  const toggleCheck = (s: Skill) => {
    if (isChecked(s.id)) {
      checked.value = checked.value.filter((id) => id !== s.id);
      ui.toast(t("agents.unselected", { name: s.name }), "info");
      return;
    }
    checked.value = [...checked.value, s.id];
    ui.toast(t("agents.selected_named", { name: s.name }), "info");
  };

  const checkAll = () => {
    checked.value = skills.value.map((s) => s.id);
    ui.toast(t("agents.all_selected", { agent: current.value.name, count: checked.value.length }), "info");
  };

  const checkNone = () => {
    if (!checked.value.length) return;
    checked.value = [];
    ui.toast(t("agents.cleared_selection"), "info");
  };

  const setView = (mode: "list" | "card") => {
    viewMode.value = mode;
  };

  const modeOf = (id: string) =>
    modes.value[rowKey(current.value.id, id)] || current.value.mode || "symlink";
  const modeLabel = (id: string) => (modeOf(id) === "copy" ? t("agents.copy") : t("agents.links"));

  /**
   * 当前 Agent 的扫描结果 / 差异按 slug 建索引。
   *
   * 原来每行都 `agentEntries.find(...)`：行数 × 条目数，勾选或 hover 都会重跑整轮。
   * 索引随 agentEntries / current 变化重算，查表是 O(1)。
   */
  const entryIndex = computed(() => {
    const map = new Map<string, AgentDirEntry>();
    for (const entry of vault.agentEntries) {
      if (entry.agentId === current.value.id) map.set(entry.slug, entry);
    }
    return map;
  });
  const findingIndex = computed(() => {
    const map = new Map<string, AgentFinding>();
    for (const finding of vault.findings) {
      if (finding.agentId === current.value.id) map.set(finding.slug, finding);
    }
    return map;
  });
  const findingOf = (s: Skill) => findingIndex.value.get(s.slug);
  const entryOf = (s: Skill) => entryIndex.value.get(s.slug);
  /** 分发时间来自分发关系表，扫描结果里带出来；库外条目没有记录。 */
  const installedAtOf = (s: Skill) => localTime(entryOf(s)?.installedAt || "");
  const statusOf = (s: Skill) => {
    const entry = entryOf(s);
    if (entry) {
      if (entry.status === "invalid") return { label: t("agents.invalid_link"), cls: "danger" };
      if (entry.status === "foreign-link") return { label: t("agents.non_skill_library_link"), cls: "warn" };
      if (entry.linked) return { label: t("agents.associated"), cls: "success" };
      return { label: t("agents.not_associated"), cls: "outline" };
    }
    const finding = findingOf(s);
    if (!finding) return { label: t("agents.distributed"), cls: "success" };
    if (finding.status === "missing") return { label: t("agents.missing_target"), cls: "danger" };
    if (finding.status === "changed") return { label: t("agents.there_are_changes"), cls: "warn" };
    return { label: finding.status === "unmanaged" ? t("agents.not_in_vault") : t("agents.distributed"), cls: "outline" };
  };

  return {
    agents,
    removed,
    extra,
    modes,
    checked,
    viewMode,
    rowKey,
    skillsOf,
    countOf,
    agentName,
    targets,
    agentId,
    agentBooted,
    rememberAgent,
    current,
    detectedCount,
    skills,
    directoryEntries,
    hasSkills,
    skillForEntry,
    openAgentEntry,
    isChecked,
    selectedCount,
    toggleCheck,
    checkAll,
    checkNone,
    setView,
    modeOf,
    modeLabel,
    entryOf,
    installedAtOf,
    statusOf,
  };
}
