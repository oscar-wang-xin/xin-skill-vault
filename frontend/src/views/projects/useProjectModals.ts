/**
 * 项目页的弹层：新建 / 重命名 / 删除项目，配置 Agent，添加技能，单项技能的 Agent 分配。
 *
 * 所有写操作都先写后端；浏览器预览（无后端）保留本地回退。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { pickDirectory, serviceErrorText } from "@/services/vault";
import type { useProjectData } from "./useProjectData";
import type { useProjectSkills } from "./useProjectSkills";

type ProjectData = ReturnType<typeof useProjectData>;
type ProjectSkills = ReturnType<typeof useProjectSkills>;

type ModalKind =
  | ""
  | "new-project"
  | "rename-project"
  | "delete-project"
  | "proj-agents"
  | "add-skill"
  | "sync-skill"
  | "skill-agents";

export function useProjectModals(data: ProjectData, projectSkills: ProjectSkills) {
  const ui = useUiStore();
  const vault = useVault();
  const { previewMode, agentList, projects, projectId, current, pModes, skills, agentsForSkill } = data;
  const { checked, distributeProjectSkills, removeProjectSkills } = projectSkills;

  /* ---------- 弹层 ---------- */

  const modal = ref<ModalKind>("");
  const draftName = ref("");
  const draftPath = ref("");
  const renameDraft = ref("");
  const pickedAgents = ref<string[]>([]);
  const pickedSkills = ref<string[]>([]);
  const skillQuery = ref("");
  const activeSkillId = ref("");

  const closeModal = () => {
    modal.value = "";
  };

  const stamp = () => {
    const d = new Date();
    const p = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  };

  const openCreate = () => {
    draftName.value = "";
    draftPath.value = "";
    pickedAgents.value = agentList.value.filter((a) => a.detected).slice(0, 1).map((a) => a.id);
    modal.value = "new-project";
  };

  const browseDir = async () => {
    const selected = await pickDirectory();
    if (selected === null) {
      ui.toast(previewMode ? t("projects.preview_picker") : t("projects.picker_failed", { error: serviceErrorText(t("projects.check_permissions")) }), previewMode ? "info" : "warn");
      return;
    }
    if (selected) draftPath.value = selected;
  };

  const submitCreate = async () => {
    const name = draftName.value.trim();
    const path = draftPath.value.trim();
    if (!name) {
      ui.toast(t("projects.toast_name_required"), "warn");
      return;
    }
    if (!path) {
      ui.toast(t("projects.toast_dir_required"), "warn");
      return;
    }
    if (projects.value.some((p) => p.name === name)) {
      ui.toast(t("projects.toast_exists", { name }), "warn");
      return;
    }
    const created = await vault.createProject(name, path, pickedAgents.value);
    if (created) {
      projectId.value = created.id;
    } else if (previewMode && !vault.backendLoaded) {
      const id = `pr-${Date.now().toString(36)}`;
      vault.projects.unshift({ id, name, path, agents: [...pickedAgents.value], skills: [], created: stamp() });
      vault.projectModes[id] = {};
      projectId.value = id;
    } else {
      ui.toast(t("projects.toast_create_failed"), "warn");
      return;
    }
    checked.value = [];
    closeModal();
    ui.toast(t("projects.toast_created", { name }), "ok");
  };

  const openRename = () => {
    renameDraft.value = current.value.name;
    modal.value = "rename-project";
  };

  const submitRename = async () => {
    const name = renameDraft.value.trim();
    if (!name) {
      ui.toast(t("projects.toast_rename_empty"), "warn");
      return;
    }
    const ok = await vault.renameProject(current.value.id, name);
    if (!ok && previewMode && !vault.backendLoaded) {
      const target = vault.projects.find((p) => p.id === current.value.id);
      if (target) target.name = name;
    } else if (!ok) {
      ui.toast(t("projects.toast_rename_failed"), "warn");
      return;
    }
    closeModal();
    ui.toast(t("projects.toast_renamed", { name }), "ok");
  };

  const openDelete = () => {
    modal.value = "delete-project";
  };

  const confirmDelete = async () => {
    const target = current.value;
    const ok = await vault.deleteProject(target.id);
    if (!ok && vault.backendLoaded) {
      ui.toast(t("projects.toast_delete_failed"), "warn");
      return;
    }
    if (!ok) {
      const index = vault.projects.findIndex((p) => p.id === target.id);
      if (index >= 0) vault.projects.splice(index, 1);
      delete vault.projectModes[target.id];
    }
    projectId.value = vault.projects[0]?.id ?? "";
    checked.value = [];
    closeModal();
    ui.toast(t("projects.toast_removed", { name: target.name }), "warn");
  };

  const openProjectAgents = () => {
    pickedAgents.value = [...current.value.agents];
    modal.value = "proj-agents";
  };

  const submitProjectAgents = async () => {
    const pid = current.value.id;
    const picked = [...pickedAgents.value];
    const ok = await vault.saveProjectAgents(pid, picked);
    if (!ok && vault.backendLoaded) {
      ui.toast(t("projects.toast_agents_save_failed"), "warn");
      return;
    }
    if (!ok) {
      const target = vault.projects.find((p) => p.id === pid);
      if (target) target.agents = picked;
    }
    closeModal();
    ui.toast(t("projects.toast_agents_connected", { project: current.value.name, count: picked.length }), "ok");
  };

  const addableSkills = computed<Skill[]>(() => {
    const q = skillQuery.value.trim().toLowerCase();
    const assigned = new Set(skills.value.map((s) => s.id));
    return vault.skills
      .filter((s) => !assigned.has(s.id))
      .filter((s) => !q || `${s.name} ${s.slug} ${s.group}`.toLowerCase().includes(q));
  });

  const openAddSkill = () => {
    if (!current.value.agents.length) {
      ui.toast(t("projects.toast_connect_first"), "warn");
      openProjectAgents();
      return;
    }
    pickedSkills.value = [];
    pickedAgents.value = [...current.value.agents];
    skillQuery.value = "";
    modal.value = "add-skill";
  };

  const submitAddSkill = async () => {
    if (!pickedSkills.value.length) {
      ui.toast(t("projects.toast_pick_skills"), "warn");
      return;
    }
    if (!pickedAgents.value.length) {
      ui.toast(t("projects.toast_pick_agents"), "warn");
      return;
    }
    const ids = new Set(current.value.skills ?? []);
    for (const sid of pickedSkills.value) ids.add(sid);
    const nextRelations: Record<string, string[]> = {};
    for (const skillId of current.value.skills ?? []) {
      nextRelations[skillId] = [...(current.value.skillAgents?.[skillId] ?? current.value.agents)];
    }
    for (const skillId of pickedSkills.value) nextRelations[skillId] = [...pickedAgents.value];
    if (!(await vault.saveProjectSkills(current.value.id, [...ids], pModes.value[current.value.id] ?? {}, nextRelations))) {
      ui.toast(t("projects.toast_save_failed"), "warn");
      return;
    }
    await distributeProjectSkills([...pickedSkills.value]);
    ui.toast(t("projects.toast_added", { count: pickedSkills.value.length, name: current.value.name }), "ok");
    pickedSkills.value = [];
    closeModal();
  };

  const openSkillAgents = (s: Skill) => {
    activeSkillId.value = s.id;
    pickedAgents.value = agentsForSkill(current.value.id, s.id);
    modal.value = "skill-agents";
  };

  const submitSkillAgents = async () => {
    const ids = new Set(current.value.skills ?? []);
    if (pickedAgents.value.length) ids.add(activeSkillId.value);
    else ids.delete(activeSkillId.value);
    const nextRelations: Record<string, string[]> = {};
    for (const skillId of current.value.skills ?? []) {
      if (skillId === activeSkillId.value) {
        if (pickedAgents.value.length) nextRelations[skillId] = [...pickedAgents.value];
      } else {
        nextRelations[skillId] = [...(current.value.skillAgents?.[skillId] ?? current.value.agents)];
      }
    }
    if (!(await vault.saveProjectSkills(current.value.id, [...ids], pModes.value[current.value.id] ?? {}, nextRelations))) {
      ui.toast(t("projects.toast_save_failed"), "warn");
      return;
    }
    if (pickedAgents.value.length) await distributeProjectSkills([activeSkillId.value]);
    else await removeProjectSkills([activeSkillId.value]);
    closeModal();
    ui.toast(t("projects.toast_agents_updated", { count: pickedAgents.value.length }), "ok");
  };

  return {
    modal,
    draftName,
    draftPath,
    renameDraft,
    pickedAgents,
    pickedSkills,
    skillQuery,
    activeSkillId,
    closeModal,
    openCreate,
    browseDir,
    submitCreate,
    openRename,
    submitRename,
    openDelete,
    confirmDelete,
    openProjectAgents,
    submitProjectAgents,
    addableSkills,
    openAddSkill,
    submitAddSkill,
    openSkillAgents,
    submitSkillAgents,
  };
}
