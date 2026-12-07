<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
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
  pModes.value[current.value.id]?.[sid] === "copy" ? "复制" : "链接";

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
    ui.toast(`项目分发有 ${errors.length} 个失败：${errors[0]?.message ?? "未知错误"}`, "warn");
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
    ui.toast("项目里还没有技能", "warn");
    return;
  }
  checkingCopies.value = true;
  const diffs = await vault.compareProjectSkills(current.value.id);
  checkingCopies.value = false;
  if (!diffs) {
    ui.toast(`检查失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const newer = diffs.filter((item) => item.status === "project-newer").length;
  const missing = diffs.filter((item) => item.status === "missing" || item.status === "invalid").length;
  ui.toast(`检查 ${diffs.length} 个技能：项目里的版本较新 ${newer}，缺失/读不了 ${missing}`, newer || missing ? "warn" : "ok");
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
  beginBatchProgress("同步项目技能", actionable.length, "准备同步…");
  try {
    for (const [index, item] of actionable.entries()) {
      updateBatchProgress(index, `正在同步 ${item.slug}`);
      const skill = skills.value.find((candidate) => candidate.id === item.skillId);
      if (!skill) {
        failed++;
        report.push({ name: item.slug, agent: agentName(item.agentId), direction: "未知方向", ok: false, message: "技能库里找不到这个技能", skillId: item.skillId, agentId: item.agentId, status: item.status, slug: item.slug });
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
          direction: "项目 → 技能库",
          ok: !!result,
          message: result ? "" : serviceErrorText("项目里的版本没有同步成功"),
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
          direction: "技能库 → 项目",
          ok: success,
          message: success ? "" : result?.errors?.[0]?.message ?? serviceErrorText("项目分发没有成功"),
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
    ui.toast(`同步完成：成功 ${ok} 个，失败 ${failed} 个`, failed ? "warn" : "ok");
  } finally {
    checkingCopies.value = false;
    finishBatchProgress();
  }
};

const syncAllProjectCopies = async () => {
  if (checkingCopies.value) return;
  if (!skills.value.length) {
    ui.toast("项目里还没有技能", "warn");
    return;
  }
  const diffs = await vault.compareProjectSkills(current.value.id);
  if (!diffs) {
    ui.toast(`检查失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const actionable = diffs.filter((item) => item.status === "project-newer" || item.status === "library-newer" || item.status === "missing");
  if (!actionable.length) {
    ui.toast("所有技能都一致，没有需要同步的内容", "info");
    return;
  }
  if (!(await confirmAction(`同步 ${actionable.length} 个技能？项目里的版本较新时会更新技能库，技能库较新时会更新项目。`, {
    title: "同步项目技能",
    confirmText: "同步",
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
    ui.toast("项目还没有配置 Agent，无法同步", "warn");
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
  if (direction === "pull" && !(await confirmAction(`用项目里的「${syncSkill.value.name}」覆盖技能库里的版本？旧副本会进入回收站。`, {
    title: "覆盖技能库版本",
    confirmText: "覆盖",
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
      ui.toast(serviceErrorText("同步失败：项目目录不可读、技能为市场安装或后端不可用"), "warn");
      return;
    }
    ui.toast(`已从项目同步回仓库：${syncSkill.value.name}`, "ok");
  } else {
    const result = await vault.distributeProject(
      current.value.id,
      [syncSkill.value.id],
      vault.distributeMode,
    );
    syncBusy.value = false;
    if (!result || result.errors?.length) {
      ui.toast(`分发失败：${result?.errors?.[0]?.message ?? serviceErrorText("后端不可用")}`, "warn");
      return;
    }
    ui.toast(`已把技能库里的版本分发到项目：${syncSkill.value.name}`, "ok");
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
    ui.toast("保存项目技能失败", "warn");
  }
};

/* ---------- 列表交互 ---------- */

const openProject = (p: ProjectRec) => {
  if (p.id === projectId.value) return;
  projectId.value = p.id;
  checked.value = [];
  ui.toast(`已打开项目 ${p.name}`, "info");
};

const toggleCheck = (s: Skill) => {
  if (isChecked(s.id)) {
    checked.value = checked.value.filter((id) => id !== s.id);
    ui.toast(`已取消选择 ${s.name}`, "info");
    return;
  }
  checked.value = [...checked.value, s.id];
  ui.toast(`已选择 ${s.name}`, "info");
};

const checkAll = () => {
  checked.value = skills.value.map((s) => s.id);
  ui.toast(`已全选 ${current.value.name} 的 ${checked.value.length} 个技能`, "info");
};

const checkNone = () => {
  if (!checked.value.length) return;
  checked.value = [];
  ui.toast("已清空选择", "info");
};

const removeSkill = async (s: Skill) => {
  await dropSkill(current.value.id, s.id);
  await removeProjectSkills([s.id]);
  checked.value = checked.value.filter((id) => id !== s.id);
  ui.toast(`已从 ${current.value.name} 移除 ${s.name}`, "warn");
};

const batchRemove = async () => {
  if (!selectedCount.value) return;
  const total = selectedCount.value;
  const remove = new Set(checked.value);
  const ids = (current.value.skills ?? []).filter((id) => !remove.has(id));
  beginBatchProgress("批量移除项目技能", total, "更新项目技能…");
  try {
    if (!(await vault.saveProjectSkills(current.value.id, ids, pModes.value[current.value.id] ?? {}, agentsExcept(current.value.id, remove)))) {
      ui.toast("保存项目技能失败", "warn");
      return;
    }
    updateBatchProgress(total, "移除项目分发…");
    await removeProjectSkills([...checked.value]);
    checked.value = [];
    ui.toast(`已从 ${current.value.name} 批量移除 ${total} 个技能`, "warn");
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
    ui.toast(previewMode ? "浏览器预览无法打开系统目录选择器，可手动输入路径" : `无法打开目录选择器：${serviceErrorText("请检查目录权限")}`, previewMode ? "info" : "warn");
    return;
  }
  if (selected) draftPath.value = selected;
};

const submitCreate = async () => {
  const name = draftName.value.trim();
  const path = draftPath.value.trim();
  if (!name) {
    ui.toast("请填写项目名称", "warn");
    return;
  }
  if (!path) {
    ui.toast("请填写项目目录", "warn");
    return;
  }
  if (projects.value.some((p) => p.name === name)) {
    ui.toast(`项目 ${name} 已存在，换一个名字`, "warn");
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
    ui.toast("新建项目失败，请检查名称或路径", "warn");
    return;
  }
  checked.value = [];
  closeModal();
  ui.toast(`已新建项目 ${name}`, "ok");
};

const openRename = () => {
  renameDraft.value = current.value.name;
  modal.value = "rename-project";
};

const submitRename = async () => {
  const name = renameDraft.value.trim();
  if (!name) {
    ui.toast("项目名称不能为空", "warn");
    return;
  }
  const ok = await vault.renameProject(current.value.id, name);
  if (!ok && previewMode && !vault.backendLoaded) {
    const target = vault.projects.find((p) => p.id === current.value.id);
    if (target) target.name = name;
  } else if (!ok) {
    ui.toast("重命名失败，名称可能已存在", "warn");
    return;
  }
  closeModal();
  ui.toast(`已重命名为 ${name}`, "ok");
};

const openDelete = () => {
  modal.value = "delete-project";
};

const confirmDelete = async () => {
  const target = current.value;
  const ok = await vault.deleteProject(target.id);
  if (!ok && vault.backendLoaded) {
    ui.toast("删除项目失败", "warn");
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
  ui.toast(`已移除项目 ${target.name}（磁盘文件保留）`, "warn");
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
    ui.toast("保存项目 Agent 失败", "warn");
    return;
  }
  if (!ok) {
    const target = vault.projects.find((p) => p.id === pid);
    if (target) target.agents = picked;
  }
  closeModal();
  ui.toast(`已为 ${current.value.name} 接入 ${picked.length} 个 Agent`, "ok");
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
    ui.toast("先为项目接入一个 Agent 目录，再挑选技能", "warn");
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
    ui.toast("先选择要添加的技能", "warn");
    return;
  }
  if (!pickedAgents.value.length) {
    ui.toast("至少选择一个支持该技能的 Agent", "warn");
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
    ui.toast("保存项目技能失败", "warn");
    return;
  }
  await distributeProjectSkills([...pickedSkills.value]);
  ui.toast(`已添加 ${pickedSkills.value.length} 个技能到 ${current.value.name}`, "ok");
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
    ui.toast("保存项目技能失败", "warn");
    return;
  }
  if (pickedAgents.value.length) await distributeProjectSkills([activeSkillId.value]);
  else await removeProjectSkills([activeSkillId.value]);
  closeModal();
  ui.toast(`已更新该技能支持的 Agent（${pickedAgents.value.length} 个）`, "ok");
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
      {{ projects.length }} 个项目 · 每个项目单独挑选技能，并指定它给哪些 Agent 使用
      <template #actions>
        <button class="btn primary" type="button" data-tip="为项目目录单独挑选要用的技能" @click="openCreate">
          <AppIcon name="plus" :size="15" /> 新建项目
        </button>
      </template>
    </ViewHead>

    <!-- 项目列表来自后端，读完之前先占位，避免闪一下「还没有项目」 -->
    <ViewSkeleton
      v-if="booting"
      variant="panes"
      :count="5"
      class="project-boot"
      label="正在载入项目"
    />

    <!-- 还没有项目 -->
    <EmptyState
      v-else-if="!projects.length"
      class="empty-tall"
      icon="groups"
      title="还没有项目"
      desc="新建一个项目，把它的目录接进来，就能按项目挑选 skill。"
    >
      <button class="btn sm primary empty-action" type="button" @click="openCreate">
        <AppIcon name="plus" :size="12" /> 新建项目
      </button>
    </EmptyState>

    <div v-else class="project-body">
      <div class="project-layout" :style="{ '--project-side-w': `${sideW}px` }">
        <aside class="project-side">
          <div class="project-side-label">项目</div>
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
          data-tip="拖动调整左侧宽度，双击复位"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section class="project-main">
          <div class="pj-head">
            <span class="pjc-ico lg"><AppIcon name="groups" :size="16" /></span>
            <div class="pj-title">
              <h2>
                {{ current.name }}
                <button class="icon-btn sm" type="button" data-tip="重命名项目" @click="openRename" aria-label="重命名项目">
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
                data-tip="检查项目里的技能和技能库是否一致"
                @click="checkProjectCopies"
              >
                <AppIcon name="refresh" :size="12" /> {{ checkingCopies ? "检查中…" : "检查差异" }}
              </button>
              <button
                class="btn sm"
                type="button"
                :disabled="checkingCopies || !skills.length"
                data-tip="一次处理所有有差异的技能"
                @click="syncAllProjectCopies"
              >
                <AppIcon name="distribute" :size="12" /> 全部同步
              </button>
              <button
                class="btn sm"
                type="button"
                data-tip="选择这个项目接入哪些 Agent 目录"
                @click="openProjectAgents"
              >
                <AppIcon name="plug" :size="12" /> 配置 Agent
              </button>
              <button class="btn sm" type="button" data-tip="只从列表移除，不删除目录" @click="openDelete">
                <AppIcon name="trash" :size="12" /> 移除
              </button>
              <button
                class="btn primary add-skill-cta"
                type="button"
                :disabled="!current.agents.length"
                :data-tip="current.agents.length ? '挑选技能，并选择它在这个项目里支持哪些 Agent' : '先配置 Agent 才能添加技能'"
                @click="openAddSkill"
              >
                <AppIcon name="plus" :size="14" /> 添加技能
              </button>
            </div>
          </div>

          <div class="pj-bar">
            <span>{{ skills.length }} 个技能</span>
            <span class="muted">·</span>
            <span>创建于 {{ current.created || '—' }}</span>
            <div class="grow"></div>
            <span class="pj-selected">{{ selectedCount ? `已选 ${selectedCount}` : '' }}</span>
            <button class="chip ghost-chip" type="button" data-tip="全选当前项目的技能" @click="checkAll">
              全选
            </button>
            <button class="chip ghost-chip" type="button" data-tip="清空选择" @click="checkNone">全不选</button>
            <button
              class="btn sm"
              type="button"
              :disabled="!selectedCount"
              data-tip="从项目中批量移除选中的技能"
              @click="batchRemove"
            >
              <AppIcon name="trash" :size="12" /> 批量移除
            </button>
            <template v-if="current.agents.length">
              <span v-for="aid in current.agents" :key="aid" class="pa-chip">
                <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" :title="agentName(aid)" />
                {{ agentName(aid) }}<i>{{ (pSkills[current.id]?.[aid] || []).length }}</i>
              </span>
            </template>
            <span v-else class="muted pj-empty-note">未接入 Agent</span>
          </div>

          <div v-if="skills.length" class="pj-list">
            <div class="pj-table">
              <div class="pj-row pj-row-head">
                <span>#</span>
                <span></span>
                <span>技能</span>
                <span>方式</span>
                <span>Agent</span>
                <span>操作</span>
              </div>
              <div
                v-for="(s, i) in skills"
                :key="s.id"
                class="pj-row"
                :class="{ checked: isChecked(s.id) }"
                data-tip="查看技能详情"
                @click="openDetail(s)"
              >
                <span class="pj-idx">{{ i + 1 }}</span>
                <button
                  class="checkbox"
                  :class="{ on: isChecked(s.id) }"
                  type="button"
                  data-tip="选择此技能"
                  @click.stop="toggleCheck(s)"
              aria-label="选择此技能">
                  <AppIcon name="check" :size="10" />
                </button>
                <div class="pj-skill">
                  <div class="skill-ico">{{ s.icon }}</div>
                  <div class="r-main">
                    <div class="r-name">{{ s.name }}<span class="slug">v{{ s.version }}</span></div>
                    <div class="r-desc">{{ s.slug }}</div>
                  </div>
                </div>
                <span class="badge" :class="modeLabel(s.id) === '复制' ? 'info' : 'success'">{{ modeLabel(s.id) }}</span>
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
                    data-tip="对比并同步项目里的版本"
                    aria-label="对比并同步项目里的版本"
                    @click.stop="openProjectSync(s)"
                  >
                    <AppIcon name="download" :size="12" />
                  </button>
                  <button
                    class="icon-btn sm"
                    type="button"
                    data-tip="选择这个技能支持哪些 Agent"
                    @click.stop="openSkillAgents(s)"
              aria-label="选择这个技能支持哪些 Agent">
                    <AppIcon name="plug" :size="12" />
                  </button>
                  <button class="icon-btn sm" type="button" data-tip="从项目中移除" @click.stop="removeSkill(s)" aria-label="从项目中移除">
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
            title="这个项目还没有技能"
            :desc="current.agents.length
              ? '添加技能时，可以一起选择它支持哪些 Agent。'
              : '先为项目接入一个 Agent 目录，再挑选技能。'"
          >
            <button
              class="btn sm primary empty-action"
              type="button"
              @click="current.agents.length ? openAddSkill() : openProjectAgents()"
            >
              <AppIcon :name="current.agents.length ? 'plus' : 'plug'" :size="12" />
              {{ current.agents.length ? '添加技能' : '配置 Agent' }}
            </button>
          </EmptyState>

          <div class="pj-foot-note">
            <AppIcon name="checkCircle" :size="12" />
            链接模式下与仓库共享文件；复制模式在项目目录生成独立副本。
          </div>
        </section>
      </div>

      <div v-if="selectedCount" class="bulkbar">
        <span>已选 {{ selectedCount }} 个技能</span>
        <button class="btn sm" type="button" @click="batchRemove">
          <AppIcon name="trash" :size="12" /> 批量移除
        </button>
        <button class="icon-btn sm" type="button" data-tip="清空选择" @click="checkNone" aria-label="清空选择">
          <AppIcon name="x" :size="12" />
        </button>
      </div>
    </div>

    <!-- 新建项目 -->
    <div v-if="modal === 'new-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>新建项目</h3>
            <p>接入项目目录，只在项目内分发 skill</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>项目名称</label>
            <input v-model="draftName" class="input" placeholder="例如：Acme 官网" />
          </div>
          <div class="form-row">
            <label>项目目录</label>
            <div class="dir-input">
              <input v-model="draftPath" class="input mono" placeholder="D:\Workspace\acme" />
              <button class="btn" type="button" @click="browseDir">浏览…</button>
            </div>
            <div class="hint">可以手动输入，也可以点「浏览…」从最近目录选择；会在此目录下创建 agent/skills。</div>
          </div>
          <div class="form-row">
            <label>接入哪些 Agent</label>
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
            <div class="hint">未探测到的 Agent 会灰显；保存后在本地生效（当前只在界面内生效）。</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitCreate">创建项目</button>
        </div>
      </div>
    </div>

    <!-- 重命名项目 -->
    <div v-if="modal === 'rename-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>重命名项目</h3>
            <p>{{ current.path }}</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>项目名称</label>
            <input v-model="renameDraft" class="input" placeholder="项目名称" />
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitRename">保存</button>
        </div>
      </div>
    </div>

    <!-- 移除项目 -->
    <div v-if="modal === 'delete-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>移除项目</h3>
            <p>只从列表移除，不会删除磁盘上的文件</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="muted del-copy">
            确定要移除 <b>{{ current.name }}</b> 吗？<br />
            <span class="mono del-path">{{ current.path }}</span>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="confirmDelete">移除</button>
        </div>
      </div>
    </div>

    <!-- 配置 Agent -->
    <div v-if="modal === 'proj-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>配置 Agent</h3>
            <p>{{ current.name }} · 选择这个项目接入哪些 Agent 目录</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>Agent 目录</label>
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
          <span class="muted pick-count">已选 {{ pickedAgents.length }} 个</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitProjectAgents">保存</button>
        </div>
      </div>
    </div>

    <!-- 添加技能 -->
    <div v-if="modal === 'add-skill'" class="overlay" @click.self="closeModal">
      <div class="modal modal-wide" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>添加技能</h3>
            <p>{{ current.name }} · 选技能，再选它支持哪些 Agent</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-snug">
          <div class="form-row">
            <label>搜索技能</label>
            <input v-model="skillQuery" class="input" placeholder="按名称、slug 或分组过滤" />
          </div>
          <div class="pick-two">
            <div class="pick-col">
              <div class="pick-head"><span>仓库技能</span><span>{{ addableSkills.length }} 个</span></div>
              <div class="pick-list">
                <label v-for="s in addableSkills" :key="s.id" class="pick-row slim">
                  <input v-model="pickedSkills" type="checkbox" :value="s.id" />
                  <span class="skill-ico">{{ s.icon }}</span>
                  <span class="pr-name">{{ s.name }}</span>
                  <span class="mono pick-meta">v{{ s.version }}</span>
                </label>
                <div v-if="!addableSkills.length" class="muted pick-empty">
                  没有可添加的技能。
                </div>
              </div>
            </div>
            <div class="pick-col">
              <div class="pick-head"><span>支持的 Agent</span><span>{{ pickedAgents.length }} 个</span></div>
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
          <span class="muted pick-count">已选 {{ pickedSkills.length }} 个技能</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitAddSkill">添加</button>
        </div>
      </div>
    </div>

    <!-- 单个技能的 Agent 归属 -->
    <div v-if="modal === 'skill-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>选择支持的 Agent</h3>
            <p>{{ current.name }}</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>Agent 目录</label>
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
          <span class="muted pick-count">已选 {{ pickedAgents.length }} 个</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitSkillAgents">保存</button>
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
