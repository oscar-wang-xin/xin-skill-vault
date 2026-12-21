/**
 * 项目页的数据层：项目列表（以后端 store 为准）、当前项目、Agent 展示信息，
 * 以及「项目 → Agent → 技能」分配关系的派生。
 */
import { computed, ref, watch } from "vue";

import { t } from "@/i18n";
import type { Skill } from "@/lib/types";
import { useVault } from "@/stores/vault";

export interface ProjectRec {
  id: string;
  name: string;
  path: string;
  agents: string[];
  skills?: string[];
  skillAgents?: Record<string, string[]>;
  created?: string;
}

export function useProjectData() {
  const previewMode = import.meta.env.DEV;
  const vault = useVault();

  const FALLBACK: ProjectRec = { id: "", name: "", path: "", agents: [], created: "" };

  const agentList = computed(() => vault.agents);
  const findAgent = (id: string) => agentList.value.find((a) => a.id === id);
  const agentName = (id: string) => findAgent(id)?.name ?? id;
  const agentShort = (id: string) => findAgent(id)?.short ?? id.slice(0, 2).toUpperCase();
  const agentIcon = (id: string) => findAgent(id)?.icon ?? "";
  const agentColor = (id: string) => findAgent(id)?.color ?? "#94a3b8";

  /* ---------- 数据：以后端 store 为准 ---------- */

  const projects = computed<ProjectRec[]>(() => vault.projects as ProjectRec[]);

  /** 项目列表随后端就绪才可信；这之前用占位，别把「还没读完」显示成「还没有项目」。
   *  浏览器预览没有后端，backendLoaded 永远为假，不能一直占位。 */
  const booting = computed(() => !previewMode && !vault.backendLoaded);
  const pModes = computed<Record<string, Record<string, string>>>(() => vault.projectModes);
  const pSkills = computed<Record<string, Record<string, string[]>>>(() => {
    const map: Record<string, Record<string, string[]>> = {};
    for (const project of projects.value) {
      const byAgent: Record<string, string[]> = {};
      for (const agentId of project.agents) byAgent[agentId] = [];
      for (const skillId of project.skills ?? []) {
        // 空数组是用户明确“此技能不分配给任何 Agent”，不能回退成全部 Agent。
        const targets = project.skillAgents?.[skillId] ?? [];
        for (const agentId of targets) {
          if (!byAgent[agentId]) continue;
          byAgent[agentId].push(skillId);
        }
      }
      map[project.id] = byAgent;
    }
    return map;
  });

  const projectId = ref<string>("");
  watch(
    projects,
    (list) => {
      if (!list.some((p) => p.id === projectId.value)) projectId.value = list[0]?.id ?? "";
    },
    { immediate: true },
  );
  const current = computed<ProjectRec>(
    () => projects.value.find((p) => p.id === projectId.value) ?? projects.value[0] ?? FALLBACK,
  );

  /* ---------- 派生 ---------- */

  const agentsOf = (pid: string): Record<string, string[]> => ({ ...(pSkills.value[pid] ?? {}) });

  const agentsWithout = (pid: string, skillId: string): Record<string, string[]> => {
    const map = agentsOf(pid);
    for (const agentId of Object.keys(map)) {
      map[agentId] = map[agentId].filter((id) => id !== skillId);
    }
    return map;
  };

  const agentsExcept = (pid: string, skillIds: Set<string>): Record<string, string[]> => {
    const map = agentsOf(pid);
    for (const agentId of Object.keys(map)) {
      map[agentId] = map[agentId].filter((id) => !skillIds.has(id));
    }
    return map;
  };

  const skillIdsOf = (pid: string): string[] => {
    const map = pSkills.value[pid] ?? {};
    const seen = new Set<string>();
    for (const list of Object.values(map)) for (const id of list ?? []) seen.add(id);
    return [...seen];
  };

  const skills = computed<Skill[]>(() =>
    skillIdsOf(current.value.id)
      .map((id) => vault.skills.find((s) => s.id === id))
      .filter((s): s is Skill => !!s),
  );

  const agentsForSkill = (pid: string, sid: string): string[] => {
    const map = pSkills.value[pid] ?? {};
    return Object.keys(map).filter((aid) => (map[aid] ?? []).includes(sid));
  };

  const modeLabel = (sid: string): string =>
    pModes.value[current.value.id]?.[sid] === "copy" ? t("projects.mode_copy") : t("projects.mode_link");

  return {
    previewMode,
    agentList,
    findAgent,
    agentName,
    agentShort,
    agentIcon,
    agentColor,
    projects,
    booting,
    pModes,
    pSkills,
    projectId,
    current,
    agentsOf,
    agentsWithout,
    agentsExcept,
    skillIdsOf,
    skills,
    agentsForSkill,
    modeLabel,
  };
}
