<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";

import { t } from "@/i18n";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { pickDirectory, serviceErrorText } from "@/services/vault";
import type { ProjectSkillDiffDTO } from "@/services/vault";
import ProjectSkillSyncModal from "@/components/projects/ProjectSkillSyncModal.vue";
import ProjectSyncReportModal, { type SyncReportRow } from "@/components/projects/ProjectSyncReportModal.vue";

/**
 * 项目页：左侧项目索引，右侧项目详情（目录、接入的 Agent、技能表）。
 * 页面结构：
 * .view-head / .project-body / .project-layout / .project-side / .project-main
 * / .pj-head / .pj-bar / .pj-list / .pj-table / .pj-row / .pj-foot-note / .pa-chip
 * 新建、重命名、移除、配置 Agent、增删技能都写回后端（浏览器预览保留本地回退）。
 */

interface ProjectRec {
  id: string;
  name: string;
  path: string;
  agents: string[];
  skills?: string[];
  skillAgents?: Record<string, string[]>;
  created?: string;
}

const ui = useUiStore();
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

const distributeProjectSkills = async (ids: string[]) => {
  if (!ids.length) return;
  const result = await vault.distributeProject(
    current.value.id,
    ids,
    vault.distributeMode,
    pModes.value[current.value.id] ?? {},
  );
  const errors = result?.errors ?? [];
  if (errors.length > 0) {
    ui.toast(t("projects.toast_distribute_failed", { count: errors.length, error: errors[0]?.message ?? "" }), "warn");
  }
};

const syncSkill = ref<Skill | null>(null);
const syncAgent = ref("");
const syncDiff = ref<ProjectSkillDiffDTO | null>(null);
const syncBusy = ref(false);
const syncAgents = computed(() =>
  syncSkill.value
    ? agentsForSkill(current.value.id, syncSkill.value.id).map((id) => ({
        id,
        name: agentName(id),
        icon: agentIcon(id),
        short: agentShort(id),
        color: agentColor(id),
      }))
    : [],
);
const loadSyncDiff = async () => {
  if (!syncSkill.value || !syncAgent.value) return;
  syncBusy.value = true;
  syncDiff.value = await vault.compareProjectSkill({
    projectId: current.value.id,
    agentId: syncAgent.value,
    slug: syncSkill.value.slug,
  });
  syncBusy.value = false;
};

const checkingCopies = ref(false);
const syncReport = ref<SyncReportRow[]>([]);
const syncReportOpen = ref(false);
const checkProjectCopies = async () => {
  if (!skills.value.length) {
    ui.toast(t("projects.toast_empty"), "warn");
    return;
  }
  checkingCopies.value = true;
  const diffs = await vault.compareProjectSkills(current.value.id);
  checkingCopies.value = false;
  if (!diffs) {
    ui.toast(t("projects.toast_check_failed", { error: serviceErrorText(t("projects.backend_unavailable")) }), "warn");
    return;
  }
  const newer = diffs.filter((item) => item.status === "project-newer").length;
  const missing = diffs.filter((item) => item.status === "missing" || item.status === "invalid").length;
  ui.toast(t("projects.toast_check_result", { count: diffs.length, newer, missing }), newer || missing ? "warn" : "ok");
  if (newer) {
    const first = diffs.find((item) => item.status === "project-newer");
    const skill = first ? skills.value.find((item) => item.id === first.skillId) : undefined;
    if (skill) await openProjectSync(skill);
  }
};

const runProjectSyncItems = async (actionable: ProjectSkillDiffDTO[]) => {
  checkingCopies.value = true;
  let ok = 0;
  let failed = 0;
  const report: SyncReportRow[] = [];
  beginBatchProgress(t("projects.batch_sync_title"), actionable.length, t("projects.batch_prepare"));
  try {
    for (const [index, item] of actionable.entries()) {
      updateBatchProgress(index, t("projects.batch_syncing", { slug: item.slug }));
      const skill = skills.value.find((candidate) => candidate.id === item.skillId);
      if (!skill) {
        failed++;
        report.push({ name: item.slug, agent: agentName(item.agentId), direction: t("projects.direction_unknown"), ok: false, message: t("projects.err_missing"), skillId: item.skillId, agentId: item.agentId, status: item.status, slug: item.slug });
        updateBatchProgress(index + 1);
        continue;
      }
      if (item.status === "project-newer") {
        const result = await vault.importProjectSkill({ projectId: current.value.id, agentId: item.agentId, slug: item.slug, update: true });
        if (result) ok++;
        else failed++;
        report.push({
          name: skill.name,
          agent: agentName(item.agentId),
          direction: t("projects.direction_pull"),
          ok: !!result,
          message: result ? "" : serviceErrorText(t("projects.err_pull")),
          skillId: item.skillId,
          agentId: item.agentId,
          status: item.status,
          slug: item.slug,
        });
      } else {
        const result = await vault.distributeProject(current.value.id, [item.skillId], vault.distributeMode);
        const success = !!result && !result.errors?.length;
        if (success) ok++;
        else failed++;
        report.push({
          name: skill.name,
          agent: agentName(item.agentId),
          direction: t("projects.direction_push"),
          ok: success,
          message: success ? "" : result?.errors?.[0]?.message ?? serviceErrorText(t("projects.err_push")),
          skillId: item.skillId,
          agentId: item.agentId,
          status: item.status,
          slug: item.slug,
        });
      }
      updateBatchProgress(index + 1);
    }
    syncReport.value = report;
    syncReportOpen.value = true;
    ui.toast(t("projects.toast_sync_done", { ok, failed }), failed ? "warn" : "ok");
  } finally {
    checkingCopies.value = false;
    finishBatchProgress();
  }
};

const syncAllProjectCopies = async () => {
  if (checkingCopies.value) return;
  if (!skills.value.length) {
    ui.toast(t("projects.toast_empty"), "warn");
    return;
  }
  const diffs = await vault.compareProjectSkills(current.value.id);
  if (!diffs) {
    ui.toast(t("projects.toast_check_failed", { error: serviceErrorText(t("projects.backend_unavailable")) }), "warn");
    return;
  }
  const actionable = diffs.filter((item) => item.status === "project-newer" || item.status === "library-newer" || item.status === "missing");
  if (!actionable.length) {
    ui.toast(t("projects.toast_all_same"), "info");
    return;
  }
  if (!(await confirmAction(t("projects.confirm_sync", { count: actionable.length }), {
    title: t("projects.batch_sync_title"),
    confirmText: t("projects.confirm_sync_action"),
  }))) return;
  await runProjectSyncItems(actionable);
};

const retryProjectSync = async () => {
  const failed = syncReport.value.filter((row) => !row.ok && row.skillId && row.agentId && row.status);
  syncReportOpen.value = false;
  if (!failed.length) return;
  await runProjectSyncItems(failed.map((row) => ({
    projectId: current.value.id,
    agentId: row.agentId || "",
    skillId: row.skillId || "",
    slug: row.slug || "",
    status: row.status || "",
  } as ProjectSkillDiffDTO)));
};

const openProjectSync = async (s: Skill) => {
  const agents = agentsForSkill(current.value.id, s.id);
  if (!agents.length) {
    ui.toast(t("projects.toast_no_agents"), "warn");
    return;
  }
  syncSkill.value = s;
  syncAgent.value = agents[0] ?? "";
  syncDiff.value = null;
  modal.value = "sync-skill";
  await loadSyncDiff();
};

const closeSync = () => {
  syncSkill.value = null;
  syncDiff.value = null;
  syncBusy.value = false;
  closeModal();
};

const applySync = async (direction: "pull" | "push") => {
  if (!syncSkill.value || !syncAgent.value) return;
  if (direction === "pull" && !(await confirmAction(t("projects.confirm_pull", { name: syncSkill.value.name }), {
    title: t("projects.confirm_pull_title"),
    confirmText: t("projects.confirm_pull_action"),
    tone: "danger",
  }))) return;
  syncBusy.value = true;
  if (direction === "pull") {
    const result = await vault.importProjectSkill({
      projectId: current.value.id,
      agentId: syncAgent.value,
      slug: syncSkill.value.slug,
      update: true,
    });
    syncBusy.value = false;
    if (!result) {
      ui.toast(serviceErrorText(t("projects.err_sync")), "warn");
      return;
    }
    ui.toast(t("projects.toast_pulled", { name: syncSkill.value.name }), "ok");
  } else {
    const result = await vault.distributeProject(
      current.value.id,
      [syncSkill.value.id],
      vault.distributeMode,
    );
    syncBusy.value = false;
    if (!result || result.errors?.length) {
      ui.toast(t("projects.toast_push_failed", { error: result?.errors?.[0]?.message ?? serviceErrorText(t("projects.backend_unavailable")) }), "warn");
      return;
    }
    ui.toast(t("projects.toast_pushed", { name: syncSkill.value.name }), "ok");
  }
  closeSync();
};

const removeProjectSkills = async (ids: string[]) => {
  if (!ids.length) return;
  await vault.removeProjectDistribution(current.value.id, ids);
};

const checked = ref<string[]>([]);
const isChecked = (id: string) => checked.value.includes(id);
const selectedCount = computed(() => skills.value.filter((s) => isChecked(s.id)).length);

/* ---------- 数据改写 ---------- */

const dropSkill = async (pid: string, sid: string) => {
  const project = vault.projects.find((p) => p.id === pid);
  if (!project) return;
  const ids = (project.skills ?? []).filter((id) => id !== sid);
  if (!(await vault.saveProjectSkills(pid, ids, pModes.value[pid] ?? {}, agentsWithout(pid, sid)))) {
    ui.toast(t("projects.toast_save_failed"), "warn");
  }
};

/* ---------- 列表交互 ---------- */

const openProject = (p: ProjectRec) => {
  if (p.id === projectId.value) return;
  projectId.value = p.id;
  checked.value = [];
  ui.toast(t("projects.toast_opened", { name: p.name }), "info");
};

const toggleCheck = (s: Skill) => {
  if (isChecked(s.id)) {
    checked.value = checked.value.filter((id) => id !== s.id);
    ui.toast(t("projects.toast_unselected", { name: s.name }), "info");
    return;
  }
  checked.value = [...checked.value, s.id];
  ui.toast(t("projects.toast_selected", { name: s.name }), "info");
};

const checkAll = () => {
  checked.value = skills.value.map((s) => s.id);
  ui.toast(t("projects.toast_all_selected", { project: current.value.name, count: checked.value.length }), "info");
};

const checkNone = () => {
  if (!checked.value.length) return;
  checked.value = [];
  ui.toast(t("projects.toast_selection_cleared"), "info");
};

const removeSkill = async (s: Skill) => {
  await dropSkill(current.value.id, s.id);
  await removeProjectSkills([s.id]);
  checked.value = checked.value.filter((id) => id !== s.id);
  ui.toast(t("projects.toast_skill_removed", { project: current.value.name, name: s.name }), "warn");
};

const batchRemove = async () => {
  if (!selectedCount.value) return;
  const total = selectedCount.value;
  const remove = new Set(checked.value);
  const ids = (current.value.skills ?? []).filter((id) => !remove.has(id));
  beginBatchProgress(t("projects.batch_remove_title"), total, t("projects.batch_remove_update"));
  try {
    if (!(await vault.saveProjectSkills(current.value.id, ids, pModes.value[current.value.id] ?? {}, agentsExcept(current.value.id, remove)))) {
      ui.toast(t("projects.toast_save_failed"), "warn");
      return;
    }
    updateBatchProgress(total, t("projects.batch_remove_dist"));
    await removeProjectSkills([...checked.value]);
    checked.value = [];
    ui.toast(t("projects.toast_batch_removed", { project: current.value.name, count: total }), "warn");
  } finally {
    finishBatchProgress();
  }
};

const openDetail = (s: Skill) => ui.openSkill(s);

/* ---------- 左栏宽度拖拽 ---------- */

const sideW = ref(280);
const MIN_SIDE = 210;
const MAX_SIDE = 420;
let dragging = false;
let dragFromX = 0;
let dragFromW = 0;

const onResizeMove = (e: PointerEvent) => {
  if (!dragging) return;
  sideW.value = Math.min(MAX_SIDE, Math.max(MIN_SIDE, dragFromW + (e.clientX - dragFromX)));
};
const stopResize = () => {
  dragging = false;
  window.removeEventListener("pointermove", onResizeMove);
  window.removeEventListener("pointerup", stopResize);
};
const startResize = (e: PointerEvent) => {
  dragging = true;
  dragFromX = e.clientX;
  dragFromW = sideW.value;
  window.addEventListener("pointermove", onResizeMove);
  window.addEventListener("pointerup", stopResize);
};
const resetSide = () => {
  sideW.value = 280;
};

/* ---------- 弹层 ---------- */

type ModalKind =
  | ""
  | "new-project"
  | "rename-project"
  | "delete-project"
  | "proj-agents"
  | "add-skill"
  | "sync-skill"
  | "skill-agents";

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

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") closeModal();
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  stopResize();
});
</script>

<template>
  <div class="view">
    <ViewHead>
      {{ $t("projects.count", { count: projects.length }) }}
      <template #actions>
        <button class="btn primary" type="button" :data-tip="$t('projects.tip_new')" @click="openCreate">
          <AppIcon name="plus" :size="15" /> {{ $t("projects.new") }}
        </button>
      </template>
    </ViewHead>

    <!-- 项目列表来自后端，读完之前先占位，避免闪一下「还没有项目」 -->
    <ViewSkeleton
      v-if="booting"
      variant="panes"
      :count="5"
      class="project-boot"
      :label="$t('projects.loading')"
    />

    <!-- 还没有项目 -->
    <EmptyState
      v-else-if="!projects.length"
      class="empty-tall"
      icon="groups"
      :title="$t('projects.empty_title')"
      :desc="$t('projects.empty_desc')"
    >
      <button class="btn sm primary empty-action" type="button" @click="openCreate">
        <AppIcon name="plus" :size="12" /> {{ $t("projects.new") }}
      </button>
    </EmptyState>

    <div v-else class="project-body">
      <div class="project-layout" :style="{ '--project-side-w': `${sideW}px` }">
        <aside class="project-side">
          <div class="project-side-label">{{ $t("projects.side") }}</div>
          <button
            v-for="p in projects"
            :key="p.id"
            class="pj-item"
            :class="{ active: p.id === current.id }"
            type="button"
            :data-tip="p.path"
            :aria-current="p.id === current.id"
            @click="openProject(p)"
              :aria-label="p.path">
            <span class="pjc-ico pjc-ico-sm"><AppIcon name="groups" :size="14" /></span>
            <span class="pj-meta"
              ><b>{{ p.name }}</b><span class="mono">{{ p.path }}</span></span
            >
            <span class="pj-count">{{ skillIdsOf(p.id).length }}</span>
          </button>
        </aside>

        <div
          class="project-resizer"
          :data-tip="$t('projects.resize')"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section class="project-main">
          <div class="pj-head">
            <span class="pjc-ico lg"><AppIcon name="groups" :size="16" /></span>
            <div class="pj-title">
              <h2>
                {{ current.name }}
                <button class="icon-btn sm" type="button" :data-tip="$t('projects.rename')" @click="openRename" :aria-label="$t('projects.rename')">
                  <AppIcon name="note" :size="13" />
                </button>
              </h2>
              <span class="mono">{{ current.path }}</span>
            </div>
            <div class="pj-actions">
              <button
                class="btn sm"
                type="button"
                :disabled="checkingCopies || !skills.length"
                :data-tip="$t('projects.tip_check')"
                @click="checkProjectCopies"
              >
                <AppIcon name="refresh" :size="12" /> {{ checkingCopies ? $t("projects.checking") : $t("projects.check_diff") }}
              </button>
              <button
                class="btn sm"
                type="button"
                :disabled="checkingCopies || !skills.length"
                :data-tip="$t('projects.tip_sync_all')"
                @click="syncAllProjectCopies"
              >
                <AppIcon name="distribute" :size="12" /> {{ $t("projects.sync_all") }}
              </button>
              <button
                class="btn sm"
                type="button"
                :data-tip="$t('projects.tip_agents')"
                @click="openProjectAgents"
              >
                <AppIcon name="plug" :size="12" /> {{ $t("projects.config_agents") }}
              </button>
              <button class="btn sm" type="button" :data-tip="$t('projects.tip_remove')" @click="openDelete">
                <AppIcon name="trash" :size="12" /> {{ $t("projects.remove") }}
              </button>
              <button
                class="btn primary add-skill-cta"
                type="button"
                :disabled="!current.agents.length"
                :data-tip="current.agents.length ? $t('projects.tip_add_skill') : $t('projects.tip_add_skill_disabled')"
                @click="openAddSkill"
              >
                <AppIcon name="plus" :size="14" /> {{ $t("projects.add_skill") }}
              </button>
            </div>
          </div>

          <div class="pj-bar">
            <span>{{ $t("projects.skill_count", { count: skills.length }) }}</span>
            <span class="muted">·</span>
            <span>{{ $t("projects.created", { date: current.created || '—' }) }}</span>
            <div class="grow"></div>
            <span class="pj-selected">{{ selectedCount ? $t("projects.selected", { count: selectedCount }) : "" }}</span>
            <button class="chip ghost-chip" type="button" :data-tip="$t('projects.tip_select_all')" @click="checkAll">
              {{ $t("projects.select_all") }}
            </button>
            <button class="chip ghost-chip" type="button" :data-tip="$t('projects.tip_select_none')" @click="checkNone">{{ $t("projects.select_none") }}</button>
            <button
              class="btn sm"
              type="button"
              :disabled="!selectedCount"
              :data-tip="$t('projects.tip_batch_remove')"
              @click="batchRemove"
            >
              <AppIcon name="trash" :size="12" /> {{ $t("projects.batch_remove") }}
            </button>
            <template v-if="current.agents.length">
              <span v-for="aid in current.agents" :key="aid" class="pa-chip">
                <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" :title="agentName(aid)" />
                {{ agentName(aid) }}<i>{{ (pSkills[current.id]?.[aid] || []).length }}</i>
              </span>
            </template>
            <span v-else class="muted pj-empty-note">{{ $t("projects.no_agents") }}</span>
          </div>

          <div v-if="skills.length" class="pj-list">
            <div class="pj-table">
              <div class="pj-row pj-row-head">
                <span>#</span>
                <span></span>
                <span>{{ $t("projects.col_skill") }}</span>
                <span>{{ $t("projects.col_mode") }}</span>
                <span>Agent</span>
                <span>{{ $t("projects.col_actions") }}</span>
              </div>
              <div
                v-for="(s, i) in skills"
                :key="s.id"
                class="pj-row"
                :class="{ checked: isChecked(s.id) }"
                :data-tip="$t('projects.tip_view')"
                @click="openDetail(s)"
              >
                <span class="pj-idx">{{ i + 1 }}</span>
                <button
                  class="checkbox"
                  :class="{ on: isChecked(s.id) }"
                  type="button"
                  :data-tip="$t('projects.tip_pick')"
                  @click.stop="toggleCheck(s)"
              :aria-label="$t('projects.tip_pick')">
                  <AppIcon name="check" :size="10" />
                </button>
                <div class="pj-skill">
                  <div class="skill-ico">{{ s.icon }}</div>
                  <div class="r-main">
                    <div class="r-name">
                      <span class="r-folder">{{ folderName(s) }}</span>
                      <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(s) })">{{ skillName(s) }}</span>
                      <span class="slug">v{{ s.version }}</span>
                    </div>
                    <div class="r-desc">{{ s.desc }}</div>
                  </div>
                </div>
                <span class="badge" :class="modeLabel(s.id) === $t('projects.mode_copy') ? 'info' : 'success'">{{ modeLabel(s.id) }}</span>
                <span class="pj-agents">
                  <AgentGlyph
                    v-for="aid in agentsForSkill(current.id, s.id)"
                    :key="aid"
                    :icon="agentIcon(aid)"
                    :short="agentShort(aid)"
                    :color="agentColor(aid)"
                    :size="16"
                    :title="agentName(aid)"
                  />
                  <i>{{ agentsForSkill(current.id, s.id).length }}/{{ current.agents.length }}</i>
                </span>
                <div class="pj-row-actions">
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('projects.tip_compare')"
                    :aria-label="$t('projects.tip_compare')"
                    @click.stop="openProjectSync(s)"
                  >
                    <AppIcon name="download" :size="12" />
                  </button>
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('projects.tip_supported')"
                    @click.stop="openSkillAgents(s)"
              :aria-label="$t('projects.tip_supported')">
                    <AppIcon name="plug" :size="12" />
                  </button>
                  <button class="icon-btn sm" type="button" :data-tip="$t('projects.tip_remove_skill')" @click.stop="removeSkill(s)" :aria-label="$t('projects.tip_remove_skill')">
                    <AppIcon name="x" :size="12" />
                  </button>
                </div>
              </div>
            </div>
          </div>

          <EmptyState
            v-else
            class="empty-mid"
            icon="library"
            :title="$t('projects.empty_skills_title')"
            :desc="current.agents.length
              ? $t('projects.empty_skills_with_agents')
              : $t('projects.empty_skills_no_agents')"
          >
            <button
              class="btn sm primary empty-action"
              type="button"
              @click="current.agents.length ? openAddSkill() : openProjectAgents()"
            >
              <AppIcon :name="current.agents.length ? 'plus' : 'plug'" :size="12" />
              {{ current.agents.length ? $t("projects.add_skill") : $t("projects.config_agents") }}
            </button>
          </EmptyState>

          <div class="pj-foot-note">
            <AppIcon name="checkCircle" :size="12" />
            {{ $t("projects.footer") }}
          </div>
        </section>
      </div>

      <div v-if="selectedCount" class="bulkbar">
        <span>{{ $t("projects.picked_skills", { count: selectedCount }) }}</span>
        <button class="btn sm" type="button" @click="batchRemove">
          <AppIcon name="trash" :size="12" /> {{ $t("projects.batch_remove") }}
        </button>
        <button class="icon-btn sm" type="button" :data-tip="$t('projects.tip_select_none')" @click="checkNone" :aria-label="$t('projects.tip_select_none')">
          <AppIcon name="x" :size="12" />
        </button>
      </div>
    </div>

    <!-- 新建项目 -->
    <div v-if="modal === 'new-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.create_title") }}</h3>
            <p>{{ $t("projects.create_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_name") }}</label>
            <input v-model="draftName" class="input" :placeholder="$t('projects.name_placeholder')" />
          </div>
          <div class="form-row">
            <label>{{ $t("projects.label_dir") }}</label>
            <div class="dir-input">
              <input v-model="draftPath" class="input mono" placeholder="D:\Workspace\acme" />
              <button class="btn" type="button" @click="browseDir">{{ $t("projects.browse") }}</button>
            </div>
            <div class="hint">{{ $t("projects.dir_hint") }}</div>
          </div>
          <div class="form-row">
            <label>{{ $t("projects.label_agents") }}</label>
            <div class="pick-list">
              <label
                v-for="a in agentList"
                :key="a.id"
                class="pick-row slim"
                :style="a.detected ? undefined : { opacity: 0.55 }"
              >
                <input v-model="pickedAgents" type="checkbox" :value="a.id" />
                <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="16" />
                <span class="pr-name">{{ a.name }}</span>
                <span class="pa-path mono">{{ a.path }}</span>
              </label>
            </div>
            <div class="hint">{{ $t("projects.agents_hint") }}</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitCreate">{{ $t("projects.create") }}</button>
        </div>
      </div>
    </div>

    <!-- 重命名项目 -->
    <div v-if="modal === 'rename-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.rename_title") }}</h3>
            <p>{{ current.path }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_name") }}</label>
            <input v-model="renameDraft" class="input" :placeholder="$t('projects.rename_placeholder')" />
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitRename">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <!-- 移除项目 -->
    <div v-if="modal === 'delete-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.remove_title") }}</h3>
            <p>{{ $t("projects.remove_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="muted del-copy">
            {{ $t("projects.remove_confirm", { name: current.name }) }}<br />
            <span class="mono del-path">{{ current.path }}</span>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="confirmDelete">{{ $t("projects.remove") }}</button>
        </div>
      </div>
    </div>

    <!-- 配置 Agent -->
    <div v-if="modal === 'proj-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.config_agents") }}</h3>
            <p>{{ $t("projects.config_agents_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_agent_dir") }}</label>
            <div class="pick-list">
              <label
                v-for="a in agentList"
                :key="a.id"
                class="pick-row slim"
                :style="a.detected ? undefined : { opacity: 0.55 }"
              >
                <input v-model="pickedAgents" type="checkbox" :value="a.id" />
                <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="16" />
                <span class="pr-name">{{ a.name }}</span>
                <span class="pa-path mono">{{ a.path }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked", { count: pickedAgents.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitProjectAgents">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <!-- 添加技能 -->
    <div v-if="modal === 'add-skill'" class="overlay" @click.self="closeModal">
      <div class="modal modal-wide" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.add_skill") }}</h3>
            <p>{{ $t("projects.add_skill_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-snug">
          <div class="form-row">
            <label>{{ $t("projects.search_skills") }}</label>
            <input v-model="skillQuery" class="input" :placeholder="$t('projects.search_placeholder')" />
          </div>
          <div class="pick-two">
            <div class="pick-col">
              <div class="pick-head"><span>{{ $t("projects.repo_skills") }}</span><span>{{ addableSkills.length }}</span></div>
              <div class="pick-list">
                <label v-for="s in addableSkills" :key="s.id" class="pick-row slim">
                  <input v-model="pickedSkills" type="checkbox" :value="s.id" />
                  <span class="skill-ico">{{ s.icon }}</span>
                  <span class="pr-name">{{ folderName(s) }}</span>
                  <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(s) })">{{ skillName(s) }}</span>
                  <span class="mono pick-meta">v{{ s.version }}</span>
                </label>
                <div v-if="!addableSkills.length" class="muted pick-empty">
                  {{ $t("projects.no_addable") }}
                </div>
              </div>
            </div>
            <div class="pick-col">
              <div class="pick-head"><span>{{ $t("projects.supported_agents") }}</span><span>{{ pickedAgents.length }}</span></div>
              <div class="pick-list">
                <label v-for="aid in current.agents" :key="aid" class="pick-row slim">
                  <input v-model="pickedAgents" type="checkbox" :value="aid" />
                  <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" />
                  <span class="pr-name">{{ agentName(aid) }}</span>
                </label>
              </div>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked_skills", { count: pickedSkills.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitAddSkill">{{ $t("projects.add") }}</button>
        </div>
      </div>
    </div>

    <!-- 单个技能的 Agent 归属 -->
    <div v-if="modal === 'skill-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.skill_agents_title") }}</h3>
            <p>{{ current.name }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_agent_dir") }}</label>
            <div class="pick-list">
              <label v-for="aid in current.agents" :key="aid" class="pick-row slim">
                <input v-model="pickedAgents" type="checkbox" :value="aid" />
                <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" />
                <span class="pr-name">{{ agentName(aid) }}</span>
                <span class="mono pick-meta">{{ findAgent(aid)?.path }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked", { count: pickedAgents.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitSkillAgents">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <ProjectSyncReportModal
      :open="syncReportOpen"
      :rows="syncReport"
      @close="syncReportOpen = false"
      @retry="retryProjectSync"
    />

    <ProjectSkillSyncModal
      :open="modal === 'sync-skill'"
      :skill="syncSkill"
      :agents="syncAgents"
      :agent-id="syncAgent"
      :diff="syncDiff"
      :busy="syncBusy"
      @close="closeSync"
      @change-agent="(id) => { syncAgent = id; loadSyncDiff(); }"
      @pull="applySync('pull')"
      @push="applySync('push')"
    />

    <SkillDrawer />
  </div>
</template>

<style scoped>
/* 占位与真实布局同宽同边距：左侧 280px、内容区 20px 内边距 */
.project-boot {
  --vs-side-w: 280px;
  flex: 1;
  min-height: 0;
  padding: 0 20px 18px;
}

/* 与 .project-layout 的收窄断点一致，避免加载完成时从上下布局跳成左右分栏 */
@media (max-width: 900px) {
  .project-boot {
    grid-template-columns: minmax(0, 1fr);
  }
}

.grow {
  flex: 1;
}

.pick-list {
  max-height: 300px;
}

.pick-two .pick-list {
  max-height: 240px;
}

.form-row .input.mono {
  font-family: var(--mono);
}

/* ── 侧栏项目条目：图标框压到 28px ───────────────────── */
.pjc-ico-sm {
  width: 28px;
  height: 28px;
}

/* ── 工具条 / 表格里的灰色小字 ───────────────────────── */
.pj-empty-note {
  font-size: 10.5px;
}

/* ── 弹层：正文上间距两档、加宽弹层 ──────────────────── */
.modal-body-tight {
  padding-top: 14px;
}

.modal-body-snug {
  padding-top: 12px;
}

.modal-wide {
  width: 640px;
}

/* ── 移除确认弹层里的正文与路径 ──────────────────────── */
.del-copy {
  font-size: 12px;
  line-height: 1.6;
}

.del-path {
  font-size: 10.5px;
}

/* ── 选择列表：已选计数、版本号/路径、空列表提示 ─────── */
.pick-count {
  font-size: 11px;
}

.pick-meta {
  font-size: 9.5px;
  color: var(--text-4);
}

.pick-empty {
  padding: 10px;
  font-size: 11.5px;
}

/* 空状态的两档留白；按钮的 margin-top 要压过下面这条通用规则 */
.empty-tall {
  padding: 70px 20px;
}

.empty-mid {
  padding: 50px 20px;
}

.empty .btn.empty-action {
  margin-top: 12px;
}

.empty .btn {
  margin-top: 10px;
}

</style>
