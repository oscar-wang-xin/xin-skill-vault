<script setup lang="ts">
import { t } from "@/i18n";

import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentHead from "@/components/agents/AgentHead.vue";
import AgentBatchBar from "@/components/agents/AgentBatchBar.vue";
import AgentSkillList from "@/components/agents/AgentSkillList.vue";
import AgentBulkBar from "@/components/agents/AgentBulkBar.vue";
import AgentRail from "@/components/agents/AgentRail.vue";
import AgentDirToolbar from "@/components/agents/AgentDirToolbar.vue";
import AgentDirSkillList from "@/components/agents/AgentDirSkillList.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import type { Agent, Skill } from "@/lib/types";
import type { AgentDirEntry, DiscoveredAgentDirDTO } from "@/services/vault";
import { entryAgent, entryDisabled, entrySize, importNeedsUpdate, useAgentEntryList } from "@/lib/agent-entry-list";
import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import { localTime } from "@/lib/time";
import { useAgentSelection } from "@/composables/useAgentSelection";
import { useAgentEntryActions } from "@/composables/useAgentEntryActions";
import { confirmAction } from "@/lib/confirm";

import { useResizableWidth } from "@/composables/useResizableWidth";
import {
  beginBatchProgress,
  finishBatchProgress,
  updateBatchProgress,
  withBatchProgress,
} from "@/lib/batch-progress";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { discoverAgentDirs, listDistributionModes, openAgentDir, setDistributionMode, serviceErrorText } from "@/services/vault";

/**
 * Agent 页：左侧是 Agent 目录，右侧是这个目录里安装的技能。
 * 页面结构：
 * .view-head / .agent-body / .agent-layout / .agent-side / .agent-main
 * / .ag-head / .ag-bar / .ag-list / .ag-table / .ag-row / .ag-cards
 * 切换、勾选、模式、移除、导入都只改组件本地状态（当前只在界面内生效）。
 */

const ui = useUiStore();
const previewMode = import.meta.env.DEV;
const vault = useVault();
vault.seedSampleData();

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

const NEW_COLORS = ["#2563EB", "#0E9F74", "#B45309", "#7C3AED", "#DB2777", "#0891B2"];

/* ---------- Agent 列表 ---------- */

/** 与技能库共用同一份 Agent 列表，分发后的计数会同步 */
const INTERNAL_AGENT_ID = "xin-skill-vault";
const agents = computed<Agent[]>(() => vault.agents.filter((a) => a.id !== INTERNAL_AGENT_ID));

/* ---------- 技能：本地增删 + 每 Agent 模式覆盖 ---------- */

/** `${skillId}:${agentId}`：这一行已从该 Agent 删除 */
const removed = ref<string[]>([]);
/** 通过「添加技能」补进某个 Agent 的技能 id */
const extra = ref<Record<string, string[]>>({});
/** 链接 / 复制的本地覆盖 */
const modes = ref<Record<string, string>>({});
const checked = ref<string[]>([]);
const viewMode = ref<"list" | "card">("list");

const agentMainEl = ref<HTMLElement | null>(null);
const skillListW = ref(0);
let skillRo: ResizeObserver | null = null;
/**
 * 未测量到宽度时按「窄」处理：宁可先给紧凑布局，也不要因为
 * window.innerWidth 偏大而闪一下宽版再跳回紧凑版。
 */
const compactListMode = computed(() => skillListW.value < 900);
const compactToolbar = computed(() => skillListW.value < 960);
const compactHeader = computed(() => skillListW.value < 900);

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

const {
  busyEntry,
  toggleAgentEntry,
  deleteAgentEntry,
  linkAgentEntry,
  unlinkEntry,
  unlinkMode,
  unlinkBusy,
  openUnlink,
  closeUnlink,
  confirmUnlink,
} = useAgentEntryActions({
  current: () => current.value,
  toast: (message, tone) => ui.toast(message, tone),
  drawerShows: (agentId, slug) => ui.drawerAgent?.id === agentId && ui.drawerSkill?.slug === slug,
  closeDrawer: () => ui.closeSkill(),
  vault,
});

const isChecked = (id: string) => checked.value.includes(id);
const selectedCount = computed(() => skills.value.filter((s) => isChecked(s.id)).length);

/* ---------- Skill列表选择 ---------- */
const dirChecked = ref<string[]>([]);
const isDirChecked = (id: string) => dirChecked.value.includes(id);

/** 列表的搜索、排序、两种筛选与全选状态；选中集合仍由本页持有。 */
const {
  entryQuery,
  entrySortBy,
  entrySortDir,
  toggleEntrySortDir,
  vaultFilter,
  linkFilter,
  entryFilterCount,
  clearEntryFilters,
  visibleDirectoryEntries,
  allVisibleSelected,
  someVisibleSelected,
} = useAgentEntryList({ entries: directoryEntries, isChecked: isDirChecked });
watch(
  () => directoryEntries.value.map((entry) => entry.id).join("|"),
  () => {
    const ids = new Set(directoryEntries.value.map((entry) => entry.id));
    dirChecked.value = dirChecked.value.filter((id) => ids.has(id));
  },
);
const selectedDirEntries = computed(() =>
  directoryEntries.value.filter((entry) => isDirChecked(entry.id)),
);

/** 选中的条目中，能在技能库里找到对应 Skill 的部分；用于导出和去重删除。 */
const selectedVaultSkills = computed(() => {
  const result: Skill[] = [];
  const seen = new Set<string>();
  for (const skill of skills.value) {
    if (!isChecked(skill.id)) continue;
    result.push(skill);
    seen.add(skill.id);
  }
  for (const entry of selectedDirEntries.value) {
    const skill = skills.value.find((item) => item.slug === entry.slug);
    if (skill && !seen.has(skill.id)) {
      result.push(skill);
      seen.add(skill.id);
    }
  }
  return result;
});

/** 目录条目已覆盖的 Skill 不再重复走分发移除接口。 */
const deleteSelectedSkills = computed(() => {
  const entrySlugs = new Set(selectedDirEntries.value.map((entry) => entry.slug));
  return skills.value.filter((skill) => isChecked(skill.id) && !entrySlugs.has(skill.slug));
});

const deleteSelectedCount = computed(
  () => selectedDirEntries.value.length + deleteSelectedSkills.value.length,
);
const bulkDeleteBusy = ref(false);
const deleteProgress = ref<{ total: number; done: number; label: string } | null>(null);
const toggleDirEntry = (id: string) => {
  dirChecked.value = isDirChecked(id)
    ? dirChecked.value.filter((item) => item !== id)
    : [...dirChecked.value, id];
};

const selectAllDirEntries = () => {
  const visibleIds = visibleDirectoryEntries.value.map((entry) => entry.id);
  dirChecked.value = [...new Set([...dirChecked.value, ...visibleIds])];
};

const clearDirSelection = () => {
  dirChecked.value = [];
};

const toggleVisibleSelection = () => {
  if (allVisibleSelected.value) clearDirSelection();
  else selectAllDirEntries();
};

const importSelectedDirEntries = () => {
  const list = selectedDirEntries.value;
  if (!list.length) return;
  dirChecked.value = [];
  requestImport(list.map((entry) => ({ slug: entry.slug, name: entry.name })));
};

const modeOf = (id: string) =>
  modes.value[rowKey(current.value.id, id)] || current.value.mode || "symlink";
const modeLabel = (id: string) => (modeOf(id) === "copy" ? t("agents.copy") : t("agents.links"));
const findingOf = (s: Skill) =>
  vault.findings.find((f) => f.agentId === current.value.id && f.slug === s.slug);
const entryOf = (s: Skill) =>
  vault.agentEntries.find((e) => e.agentId === current.value.id && e.slug === s.slug);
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

/* ---------- 交互 ---------- */

const selectAgent = (a: Agent) => {
  if (a.id === agentId.value) return;
  // 解除链接弹窗绑定的是条目所属 Agent；切换后不再展示，避免误操作旧条目。
  unlinkEntry.value = null;
  agentId.value = a.id;
  rememberAgent(a.id);
  checked.value = [];
  dirChecked.value = [];
  ui.toast(
    a.detected ? t("agents.switched_to", { name: a.name }) : t("agents.not_detected", { name: a.name }),
    a.detected ? "info" : "warn",
  );
};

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

const loadModes = async () => {
  if (!vault.backendLoaded || !current.value?.id) return;
  const data = await listDistributionModes(current.value.id);
  if (data === null) return;
  const next: Record<string, string> = {};
  for (const item of data) next[rowKey(item.agentId, item.skillId)] = item.mode;
  modes.value = next;
};

const toggleMode = async (s: Skill) => {
  const next = modeOf(s.id) === "copy" ? "link" : "copy";
  const result = await setDistributionMode({ skillId: s.id, agentId: current.value.id, mode: next });
  if (!result) {
    if (previewMode && !vault.backendLoaded) {
      modes.value = { ...modes.value, [rowKey(current.value.id, s.id)]: next };
      ui.toast(t("agents.mode_changed_preview", { name: s.name, mode: next === "copy" ? t("agents.copy") : t("agents.link") }), "info");
      return;
    }
    ui.toast(t("agents.switch_failed", { error: serviceErrorText(t("agents.unable_to_write_to_distribution_target")) }), "warn");
    return;
  }
  modes.value = { ...modes.value, [rowKey(current.value.id, s.id)]: result.mode };
  ui.toast(t("agents.mode_changed", { name: s.name, mode: result.mode === "copy" ? t("agents.copy") : t("agents.link") }), "ok");
};

type ImportTarget = Pick<Skill, "slug" | "name">;

const pendingImport = ref<ImportTarget[]>([]);
const pendingClearSelection = ref(false);
const importChoice = ref<"keep" | "link">("keep");

const modeText = (mode: "keep" | "link") =>
  mode === "link" ? t("agents.replace_with_skill_library_link") : t("agents.keep_the_original_skill");

const runImport = async (list: ImportTarget[], mode: "keep" | "link") => {
  let ok = 0;
  let failed = 0;
  beginBatchProgress(t("agents.import_selected_skills"), list.length, t("agents.preparing_import"));
  try {
    for (const [index, skill] of list.entries()) {
      updateBatchProgress(index, t("agents.importing", { name: skill.name }));
      // 库里有同名技能才是「更新旧副本」，否则是首次入库；写死 true 会让新技能直接失败。
      const result = await vault.importAgentSkill({
        agentId: current.value.id,
        agentPath: current.value.path,
        slug: skill.slug,
        update: importNeedsUpdate(skill.slug, vault.skills.map((s) => s.slug)),
        mode,
        recordDistribution: true,
      });
      if (result) ok += 1;
      else failed += 1;
      updateBatchProgress(index + 1);
    }
    if (previewMode && !vault.backendLoaded && !ok) {
      ui.toast(t("agents.recorded_preview", { count: list.length }), "info");
      return;
    }
    updateBatchProgress(list.length, t("agents.refreshing_agent_list"));
    await loadModes();
    await vault.scanAgentDirs();
    ui.toast(
      t("agents.imported", { ok, mode: modeText(mode), failed: failed ? t("agents.failed_suffix", { count: failed }) : "" }),
      failed ? "warn" : "ok",
    );
  } finally {
    finishBatchProgress();
  }
};

const requestImport = (list: ImportTarget[], clearSelection = false) => {
  if (!list.length) return;
  if (vault.agentImportMode === "ask") {
    pendingImport.value = list;
    pendingClearSelection.value = clearSelection;
    importChoice.value = "keep";
    modal.value = "import-mode";
    return;
  }
  if (clearSelection) checked.value = [];
  void runImport(list, vault.agentImportMode);
};

const confirmImport = () => {
  const list = pendingImport.value;
  const mode = importChoice.value;
  const clear = pendingClearSelection.value;
  pendingImport.value = [];
  pendingClearSelection.value = false;
  closeModal();
  if (clear) checked.value = [];
  void runImport(list, mode);
};

const importSkill = (s: Skill) => requestImport([s]);

const importDirectoryEntry = (entry: AgentDirEntry) =>
  requestImport([{ slug: entry.slug, name: entry.name }]);

// 副本与技能库对不上时，用技能库的最新内容覆盖 Agent 目录里的副本。
// 走的是现有分发链路：overwrite 会先把旧副本移进回收站，再写新的。
const syncDirectoryEntry = async (entry: AgentDirEntry) => {
  const skill = vault.skills.find((s) => s.slug === entry.slug);
  if (!skill) {
    ui.toast(t("agents.unable_to_write_to_the_agent_directory"), "warn");
    return;
  }
  const result = await vault.distributeToAgents([skill.id], [entry.agentId], "copy", true);
  const errors = result?.errors ?? [];
  if (!result || errors.length) {
    ui.toast(t("agents.unable_to_write_to_the_agent_directory"), "warn");
    return;
  }
  ui.toast(t("agents.synced_from_vault", { name: entry.name }), "ok");
  await vault.scanAgentDirs(true);
};

const removeSkill = async (s: Skill) => {
  const result = await vault.removeFromAgent([s.id], current.value.id);
  if (!result) {
    if (!previewMode) {
      ui.toast(t("agents.delete_failed", { error: serviceErrorText(t("agents.unable_to_write_to_the_agent_directory")) }), "warn");
      return;
    }
    // 浏览器预览没有文件系统，只改界面状态。
    removed.value = [...new Set([...removed.value, rowKey(current.value.id, s.id)])];
    checked.value = checked.value.filter((id) => id !== s.id);
    ui.toast(t("agents.deleted_preview", { agent: current.value.name, name: s.name }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(t("agents.delete_failed", { error: errors[0]?.message ?? t("agents.unknown_error") }), "warn");
    return;
  }
  removed.value = [...new Set([...removed.value, rowKey(current.value.id, s.id)])];
  checked.value = checked.value.filter((id) => id !== s.id);
  ui.toast(
    result.removed
      ? t("agents.removed_named", { agent: current.value.name, name: s.name })
      : t("agents.no_distribution", { name: s.name }),
    result.removed ? "ok" : "warn",
  );
};

const batchImport = () => {
  if (!selectedCount.value) return;
  requestImport(skills.value.filter((s) => isChecked(s.id)), true);
};

const exportSelectedAgent = async () => {
  const list = selectedVaultSkills.value;
  if (!list.length) {
    ui.toast(t("agents.select_skills_from_the_vault_first"), "warn");
    return;
  }
  const result = await withBatchProgress(
    t("agents.export_selected_skills"),
    () => vault.exportSkills({ skillIds: list.map((skill) => skill.id) }),
    0,
    t("agents.packaging_skills"),
  );
  if (!result) {
    ui.toast(previewMode ? t("agents.browser_preview_cannot_export_skills_please_use_the_desktop_vers") : t("agents.export_failed_check_the_error_center"), "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(t("agents.exported", { count: list.length, path: result.path ?? "" }), "ok");
};

const batchRemove = async () => {
  if (bulkDeleteBusy.value) return;
  const entries = [...selectedDirEntries.value];
  const managed = [...deleteSelectedSkills.value];
  const total = entries.length + managed.length;
  if (!total) return;
  if (
    !(await confirmAction(
      t("agents.batch_delete_confirm", { agent: current.value.name, count: total }),
      {
        title: t("agents.delete_selected_skills"),
        confirmText: t("agents.delete"),
        tone: "danger",
      },
    ))
  ) {
    return;
  }
  bulkDeleteBusy.value = true;
  deleteProgress.value = { total, done: 0, label: t("agents.preparing_deletion") };
  try {
    let processed = 0;
    let removedCount = 0;
    const errors: string[] = [];
    const cascaded: string[] = [];
    for (const entry of entries) {
      deleteProgress.value = { total, done: processed, label: t("agents.deleting", { name: entry.name }) };
      // 批量场景不逐条扫描目录，结束后统一刷新一次，避免 80 次全量扫描。
      // 每条都按它自己的 Agent 删，避免弹窗/列表停在旧 Agent 时删错目录。
      const agent = entryAgent(entry, current.value);
      const deleted = await vault.deleteAgentSkill(
        {
          agentId: agent.id,
          agentName: agent.name,
          agentPath: agent.path,
          slug: entry.slug,
          disabled: entryDisabled(entry),
        },
        false,
      );
      processed += 1;
      if (deleted) {
        removedCount += 1;
        cascaded.push(...(deleted.cascadedLinks ?? []));
      } else {
        errors.push(entry.name);
      }
      deleteProgress.value = { total, done: processed, label: entry.name };
    }
    if (managed.length) {
      deleteProgress.value = { total, done: processed, label: t("agents.removing_vault_distribution") };
      const ids = managed.map((skill) => skill.id);
      const result = await vault.removeFromAgent(ids, current.value.id);
      let removedIds: string[] = [];
      if (result) {
        removedCount += result.removed;
        const managedErrors = result.errors ?? [];
        errors.push(...managedErrors.map((item) => item.message || item.path));
        if (!managedErrors.length && result.removed === ids.length) removedIds = ids;
      } else if (previewMode) {
        removedCount += managed.length;
        removedIds = ids;
      } else {
        errors.push(serviceErrorText(t("agents.unable_to_write_to_the_agent_directory")));
      }
      processed += managed.length;
      if (removedIds.length) {
        removed.value = [
          ...new Set([...removed.value, ...removedIds.map((id) => rowKey(current.value.id, id))]),
        ];
      }
    }
    dirChecked.value = [];
    checked.value = [];
    deleteProgress.value = { total, done: processed, label: t("agents.refreshing_agent_list") };
    await vault.scanAgentDirs(true);
    deleteProgress.value = { total, done: total, label: t("agents.deletion_complete") };
    if (errors.length) {
      ui.toast(t("agents.batch_delete_partial", { count: removedCount, failed: errors.length, error: errors[0] ?? "" }), "warn");
    } else if (removedCount && cascaded.length) {
      // 批量里若删掉了真实目录，把随之清理的快捷方式一并说明。
      ui.toast(t("agents.delete_copy_done", {
        name: t("agents.batch_count", { count: removedCount }),
        count: cascaded.length,
        targets: cascaded.join("、"),
      }), "info");
    } else if (removedCount) {
      ui.toast(t("agents.batch_deleted", { agent: current.value.name, count: removedCount }), "ok");
    } else {
      ui.toast(t("agents.nothing_was_deleted"), "warn");
    }
  } finally {
    bulkDeleteBusy.value = false;
    deleteProgress.value = null;
  }
};

const syncAgent = async () => {
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  ui.toast(t("agents.rescanned", { agent: current.value.name, path: current.value.path }), "ok");
};

const repairInvalidLinks = async () => {
  const invalid = directoryEntries.value.filter((entry) => entry.status === "invalid");
  if (!invalid.length) {
    ui.toast(t("agents.no_invalid_link_found"), "ok");
    return;
  }

  let repaired = 0;
  let deleted = 0;
  let skipped = 0;
  let failed = 0;
  for (const entry of invalid) {
    // 每条失效链接按它自己的 Agent 修复，避免列表跨 Agent 残留时改错目录。
    const agent = entryAgent(entry, current.value);
    const same = vault.skills.find((skill) => skill.slug === entry.slug);
    if (same) {
      const ok = await vault.repairAgentLink({
        agentId: agent.id,
        agentName: agent.name,
        agentPath: agent.path,
        slug: entry.slug,
        disabled: entryDisabled(entry),
      });
      if (ok) repaired++;
      else failed++;
      continue;
    }

    const remove = await confirmAction(
      t("agents.invalid_link_confirm", { name: entry.name }),
      { title: t("agents.invalid_link"), confirmText: t("agents.delete"), cancelText: t("agents.keep"), tone: "danger" },
    );
    if (!remove) {
      skipped++;
      continue;
    }
    const removed = await vault.deleteAgentSkill({
      agentId: agent.id,
      agentName: agent.name,
      agentPath: agent.path,
      slug: entry.slug,
      disabled: entryDisabled(entry),
    });
    if (removed) deleted++;
    else failed++;
  }

  const parts: string[] = [];
  if (repaired) parts.push(t("agents.repaired_part", { count: repaired }));
  if (deleted) parts.push(t("agents.deleted_part", { count: deleted }));
  if (skipped) parts.push(t("agents.kept_part", { count: skipped }));
  if (failed) parts.push(t("agents.failed_part", { count: failed }));
  ui.toast(parts.length ? t("agents.invalid_links", { parts: parts.join(", ") }) : t("agents.no_invalid_link_modified"), failed ? "warn" : "ok");
};

const openDetail = (s: Skill) => ui.openSkill(s);

/* ---------- 左栏宽度拖拽 ---------- */

const {
  width: sideW,
  start: startResize,
  stop: stopResize,
  reset: resetSide,
} = useResizableWidth({ initial: 248, min: 190, max: 420 });

/* ---------- 弹层 ---------- */

type ModalKind = "" | "new-agent" | "edit-agent" | "add-skill" | "import-mode";

const modal = ref<ModalKind>("");
const draftName = ref("");
const draftPath = ref("");
const picked = ref<string[]>([]);
const skillQuery = ref("");
const addMode = ref<"link" | "copy">("link");
const addSkillBusy = ref(false);

const closeModal = () => {
  modal.value = "";
};

const openNewAgent = () => {
  draftName.value = "";
  draftPath.value = "";
  modal.value = "new-agent";
};

const openEditAgent = () => {
  draftName.value = current.value.name;
  draftPath.value = current.value.path;
  modal.value = "edit-agent";
};

/** 在资源管理器中打开当前 Agent 的技能目录；失败时给出提示。 */
const openCurrentAgentDir = async () => {
  const opened = await openAgentDir(current.value.path);
  if (!opened) ui.toast(t("agents.unable_to_open_skill_directory"), "warn");
};

const openAddSkill = () => {
  picked.value = [];
  skillQuery.value = "";
  addMode.value = vault.distributeMode;
  addSkillBusy.value = false;
  modal.value = "add-skill";
};

const submitAgent = async () => {
  const name = draftName.value.trim();
  const path = draftPath.value.trim();
  if (!name) {
    ui.toast(t("agents.please_fill_in_the_agent_name"), "warn");
    return;
  }
  if (!path) {
    ui.toast(t("agents.please_fill_in_the_skill_directory_path"), "warn");
    return;
  }
  if (modal.value === "edit-agent") {
    const target = vault.agentDirs.find((a) => a.id === current.value.id);
    if (!target) {
      ui.toast(t("agents.agent_directory_does_not_exist"), "warn");
      return;
    }
    vault.upsertAgentDir({ ...target, name, path });
    await vault.refreshAgentDetection();
    ui.toast(t("agents.name_updated", { name }), "ok");
  } else {
    const id = `agent-${Date.now().toString(36)}`;
    const short = name.replace(/[^A-Za-z0-9]/g, "").slice(0, 2).toUpperCase() || "AG";
    vault.upsertAgentDir({
      id,
      name,
      short,
      color: NEW_COLORS[vault.agentDirs.length % NEW_COLORS.length],
      path,
      enabled: true,
      detected: true,
      kind: "user",
    });
    await vault.refreshAgentDetection();
    agentId.value = id;
    rememberAgent(id);
    checked.value = [];
    ui.toast(t("agents.added_agent", { name, path }), "ok");
  }
  closeModal();
};

/** 扫描本机：刷新已装状态，并找出清单外、还没纳管的技能目录 */
const scanning = ref(false);

/** 扫描失败的目录名，最多列两个，其余用「等 N 个」收口。 */
const scanErrorPaths = computed(() => {
  const list = vault.agentScanErrors;
  if (!list.length) return "";
  const names = list.slice(0, 2).map((item) => item.path.split(/[\\/]/).filter(Boolean).pop() || item.path);
  const joined = names.join(t("agents.scan_error_sep"));
  return list.length > names.length ? t("agents.scan_error_more", { names: joined }) : joined;
});

/**
 * 同一批读不了的目录只提醒一次：把路径排好拼成签名，关掉时记下来。
 * 修好之后错误清空、或者又冒出新的目录，签名就会变，提示会重新出现。
 */
const SCAN_ERRORS_DISMISSED_KEY = "xsv2-scan-errors-dismissed";

const scanErrorSignature = computed(() =>
  vault.agentScanErrors.map((item) => item.path).sort().join("\n"),
);

const dismissedScanErrors = ref(readDismissedScanErrors());

function readDismissedScanErrors(): string {
  try {
    return localStorage.getItem(SCAN_ERRORS_DISMISSED_KEY) ?? "";
  } catch {
    return "";
  }
}

const showScanErrors = computed(
  () => scanErrorSignature.value !== "" && scanErrorSignature.value !== dismissedScanErrors.value,
);

const dismissScanErrors = () => {
  const signature = scanErrorSignature.value;
  if (!signature) return;
  dismissedScanErrors.value = signature;
  try {
    localStorage.setItem(SCAN_ERRORS_DISMISSED_KEY, signature);
  } catch {
    // 存不进去只影响下次启动，不阻断本次关闭
  }
};
/** 扫描发现、可一键添加的目录；为空时不弹窗。 */
const discovered = ref<DiscoveredAgentDirDTO[]>([]);
const scanHost = async () => {
  if (scanning.value) return;
  scanning.value = true;
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  // 主动发现：从磁盘找所有技能目录，能捞出清单里没收录的 Agent。
  const found = (await discoverAgentDirs()) ?? [];
  discovered.value = found.filter((dir) => !dir.known);
  scanning.value = false;

  const detected = vault.agents.filter((a) => a.detected && a.id !== INTERNAL_AGENT_ID);
  if (discovered.value.length) {
    // 有未知目录时优先让用户确认，添加后再进入 Agent。
    ui.toast(t("agents.discovered_dirs", { count: discovered.value.length }), "info");
    return;
  }
  if (!detected.length) {
    ui.toast(t("agents.the_scan_is_completed_and_no_available_agent_directory_is_detect"), "info");
    return;
  }
  agentId.value = detected[0].id;
  rememberAgent(agentId.value);
  checked.value = [];
  const names = detected.slice(0, 3).map((a) => a.name).join("、");
  ui.toast(t("agents.scan_detected", { count: detected.length, names, more: detected.length > 3 ? t("agents.more_suffix") : "" }), "ok");
};

/** 把扫描发现的目录加进 Agent 配置。 */
const addDiscovered = async (dir: DiscoveredAgentDirDTO) => {
  const id = dir.presetId || `agent-${Date.now().toString(36)}`;
  const short = dir.name.replace(/[^A-Za-z0-9]/g, "").slice(0, 2).toUpperCase() || "AG";
  vault.upsertAgentDir({
    id,
    name: dir.name,
    short,
    color: NEW_COLORS[vault.agentDirs.length % NEW_COLORS.length],
    path: dir.path,
    enabled: true,
    detected: true,
    kind: dir.presetId ? "system" : "user",
  });
  discovered.value = discovered.value.filter((item) => item.path !== dir.path);
  await vault.refreshAgentDetection();
  agentId.value = id;
  rememberAgent(id);
  checked.value = [];
  ui.toast(t("agents.added_agent", { name: dir.name, path: dir.path }), "ok");
};

/** 一次性添加扫描出的全部目录。 */
const addAllDiscovered = async () => {
  const batch = [...discovered.value];
  for (const dir of batch) {
    await addDiscovered(dir);
  }
};

/** 还没进这个 Agent 的技能 */
const addableSkills = computed<Skill[]>(() => {
  const q = skillQuery.value.trim().toLowerCase();
  return vault.skills
    .filter((s) => !skillsOf(current.value.id).some((x) => x.id === s.id))
    .filter((s) => !q || `${s.name} ${s.slug} ${s.group}`.toLowerCase().includes(q));
});

/**
 * 与技能库行一致：目录名作主标题，SKILL.md 的 name 不同才作为标签补在后面。
 *
 * SKILL.md 的 name 允许重复（同一技能装了两份、目录名不同），列表按目录区分行；
 * 只看 name 会让人以为出现了重复项。
 */

const allAddableSelected = computed(
  () => addableSkills.value.length > 0 && addableSkills.value.every((s) => picked.value.includes(s.id)),
);
const someAddableSelected = computed(() => addableSkills.value.some((s) => picked.value.includes(s.id)));

const toggleAllAddable = () => {
  const ids = addableSkills.value.map((s) => s.id);
  if (allAddableSelected.value) {
    const visible = new Set(ids);
    picked.value = picked.value.filter((id) => !visible.has(id));
    return;
  }
  picked.value = [...new Set([...picked.value, ...ids])];
};

const submitAddSkill = async () => {
  if (addSkillBusy.value) return;
  if (!picked.value.length) {
    ui.toast(t("agents.select_the_skills_to_be_added_first"), "warn");
    return;
  }
  addSkillBusy.value = true;
  const added = [...picked.value];
  try {
    const result = await vault.distributeToAgents(added, [current.value.id], addMode.value);
    if (!result) {
      if (!previewMode) {
        ui.toast(t("agents.add_failed", { error: serviceErrorText(t("agents.unable_to_write_to_the_agent_directory")) }), "warn");
        picked.value = [];
        return;
      }
      extra.value = {
        ...extra.value,
        [current.value.id]: [...new Set([...(extra.value[current.value.id] ?? []), ...added])],
      };
      ui.toast(t("agents.recorded_preview", { count: added.length }), "info");
    } else {
      // 写入目录后强制重新扫描，避免复用启动阶段尚未完成的旧结果。
      await vault.scanAgentDirs(true);
      removed.value = removed.value.filter(
        (key) => !added.some((id) => key.startsWith(`${id}:`)),
      );
      if ((result.errors ?? []).length) {
        ui.toast(t("agents.add_failed", { error: result.errors?.[0]?.message ?? t("agents.unknown_error") }), "warn");
      } else {
        ui.toast(t("agents.distributed_count", { count: added.length, agent: current.value.name }), "ok");
      }
    }
    picked.value = [];
    closeModal();
  } finally {
    addSkillBusy.value = false;
  }
};

watch(agentMainEl, (el) => {
  skillRo?.disconnect();
  skillRo = null;
  if (!el) return;
  skillListW.value = el.clientWidth;
  // 与初始值保持同一测量基准：contentRect 已扣掉内边距，会偏小。
  skillRo = new ResizeObserver(() => {
    const width = el.clientWidth;
    if (width > 0) skillListW.value = width;
  });
  skillRo.observe(el);
});

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") closeModal();
};

// 后端就绪或切换 Agent 时重新扫描。backendLoaded 与 current.id 合在一个 watch 里，
// 首次挂载由 onMounted 负责，这里不再 immediate，避免重复扫一遍目录。
watch(
  () => [vault.backendLoaded, current.value.id] as const,
  () => {
    void loadModes();
    if (vault.backendLoaded) void vault.scanAgentDirs();
  },
);
onMounted(() => {
  // 首次进入 Agent 页以磁盘实际目录为准，避免使用上次探测结果。
  void (async () => {
    await vault.refreshAgentDetection();
    await vault.scanAgentDirs();
  })();
  window.addEventListener("keydown", onKey);
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  skillRo?.disconnect();
  stopResize();
});
</script>

<template>
  <div class="view">
    <ViewHead>
      {{ $t("agents.page_summary", { agents: detectedCount, skills: vault.skills.length }) }}
      <template #actions>
        <button
          class="btn"
          type="button"
          :disabled="scanning"
          :data-tip="$t('agents.check_the_common_agent_skill_directory_of_this_machine_and_find_')"
          @click="scanHost"
        >
          <span :class="scanning ? 'spin' : ''"><AppIcon name="refresh" :size="15" /></span>
          {{ scanning ? $t("agents.scanning") : $t("agents.scan_machine") }}
        </button>
        <button class="btn" type="button" :data-tip="$t('agents.register_a_new_agent_and_its_skill_directory')" @click="openNewAgent">
          <AppIcon name="plug" :size="15" /> {{ $t("agents.add_agent") }}
        </button>
      </template>
    </ViewHead>

    <!-- 首次进入先确定 Agent，避免先闪一个错误的技能列表 -->
    <ViewSkeleton
      v-if="!agentBooted"
      variant="panes"
      :count="5"
      class="agent-boot"
      :label="$t('agents.loading')"
    />

    <!-- 一个 Agent 都没有 -->
    <EmptyState
      v-else-if="!targets.length"
      class="empty-tall"
      icon="plug"
      :title="$t('agents.agent_has_not_been_detected')"
      :desc="$t('agents.empty_desc')"
    >
      <button class="btn sm primary empty-action" type="button" @click="openNewAgent">
        <AppIcon name="plus" :size="12" /> {{ $t("agents.add_agent") }}
      </button>
    </EmptyState>

    <div v-if="discovered.length" class="ag-discovered">
      <div class="ag-discovered-head">
        <div>
          <strong>{{ $t("agents.discovered_title") }}</strong>
          <p>{{ $t("agents.discovered_sub") }}</p>
        </div>
        <div class="ag-discovered-actions">
          <button class="btn sm" type="button" @click="discovered = []">{{ $t("agents.discovered_ignore") }}</button>
          <button class="btn sm primary" type="button" @click="addAllDiscovered">{{ $t("agents.discovered_add_all") }}</button>
        </div>
      </div>
      <ul class="ag-discovered-list">
        <li v-for="dir in discovered" :key="dir.path">
          <div class="ag-discovered-main">
            <span class="ag-discovered-name">{{ dir.name }}</span>
            <span class="badge">{{ $t("agents.discovered_count", { count: dir.count }) }}</span>
            <span class="ag-discovered-path mono">{{ dir.path }}</span>
          </div>
          <button class="btn sm" type="button" @click="addDiscovered(dir)">{{ $t("agents.discovered_add") }}</button>
        </li>
      </ul>
    </div>

    <div v-else class="agent-body">
      <div class="agent-layout" :style="{ '--agent-side-w': `${sideW}px` }">
        <AgentRail
          :agents="targets"
          :current-id="current.id"
          :count-of="countOf"
          @select="selectAgent"
        />

        <div
          class="agent-resizer"
          :data-tip="$t('agents.drag_to_adjust_the_left_width_double_click_to_reset')"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section id="agent-skill-layer" ref="agentMainEl" class="agent-main">
          <div v-if="showScanErrors" class="ag-scan-warn" role="status">
            <AppIcon name="alert" :size="14" />
            <span class="ag-scan-warn-text">
              {{ $t("agents.scan_errors", { count: vault.agentScanErrors.length }) }}
              <span class="ag-scan-warn-hint">{{ $t("agents.scan_errors_hint") }}</span>
            </span>
            <span class="ag-scan-warn-paths">{{ scanErrorPaths }}</span>
            <button
              class="ag-scan-warn-close"
              type="button"
              :aria-label="$t('agents.scan_errors_close')"
              :data-tip="$t('agents.scan_errors_close')"
              @click="dismissScanErrors"
            >
              <AppIcon name="x" :size="13" />
            </button>
          </div>

          <AgentHead
            :agent="current"
            :compact="compactHeader"
            :selected-dir-count="selectedDirEntries.length"
            :delete-count="deleteSelectedCount"
            :export-count="selectedVaultSkills.length"
            :bulk-busy="bulkDeleteBusy"
            @edit="openEditAgent"
            @import-selected="importSelectedDirEntries"
            @remove-selected="batchRemove"
            @export-selected="exportSelectedAgent"
            @repair="repairInvalidLinks"
            @refresh="syncAgent"
            @add-skill="openAddSkill"
            @open-dir="openCurrentAgentDir"
          />

          <AgentBatchBar
            v-if="!directoryEntries.length && hasSkills"
            :skill-count="skills.length"
            :mode="current.mode"
            :selected-count="selectedCount"
            :view-mode="viewMode"
            @check-all="checkAll"
            @check-none="checkNone"
            @batch-import="batchImport"
            @set-view="setView"
          />

          <section v-if="directoryEntries.length" class="ag-unmanaged">
            <AgentDirToolbar
              :query="entryQuery"
              :sort-by="entrySortBy"
              :sort-dir="entrySortDir"
              :vault-filter="vaultFilter"
              :link-filter="linkFilter"
              :filter-count="entryFilterCount"
              :total="visibleDirectoryEntries.length"
              :selected-count="selectedDirEntries.length"
              :all-selected="allVisibleSelected"
              :some-selected="someVisibleSelected"
              :compact="compactToolbar"
              :view-mode="viewMode"
              @update:query="entryQuery = $event"
              @update:sort-by="entrySortBy = $event"
              @update:vault-filter="vaultFilter = $event"
              @update:link-filter="linkFilter = $event"
              @clear-filters="clearEntryFilters"
              @toggle-sort-dir="toggleEntrySortDir"
              @toggle-all="toggleVisibleSelection"
              @set-view="setView"
            />
            <AgentDirSkillList
              :entries="visibleDirectoryEntries"
              :view-mode="viewMode"
              :compact-list-mode="compactListMode"
              :is-checked="isDirChecked"
              :is-busy="busyEntry"
              @open="openAgentEntry"
              @check="toggleDirEntry"
              @toggle="toggleAgentEntry"
              @link="linkAgentEntry"
              @unlink="openUnlink"
              @import-entry="importDirectoryEntry"
              @sync-entry="syncDirectoryEntry"
              @remove="deleteAgentEntry"
            />
          </section>

          <AgentSkillList
            :skills="skills"
            :has-directory-entries="directoryEntries.length > 0"
            :view-mode="viewMode"
            :compact-list-mode="compactListMode"
            :is-checked="isChecked"
            :status-of="statusOf"
            :mode-of="modeOf"
            :mode-label="modeLabel"
            :installed-at-of="installedAtOf"
            @open="openDetail"
            @check="toggleCheck"
            @toggle-mode="toggleMode"
            @import-skill="importSkill"
            @remove-skill="removeSkill"
            @add-skill="openAddSkill"
          />

        </section>
      </div>

      <AgentBulkBar
        v-if="selectedCount"
        :count="selectedCount"
        @import-selected="batchImport"
        @clear="checkNone"
      />
    </div>

    <!-- 批量删除进度：模态遮罩，完成前不允许操作页面 -->
    <Teleport to="body">
      <div v-if="deleteProgress" class="overlay delete-progress-overlay" role="presentation">
        <section
          class="modal delete-progress-modal"
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="delete-progress-title"
          aria-busy="true"
        >
          <div class="delete-progress-head">
            <span class="delete-progress-icon"><AppIcon name="trash" :size="18" /></span>
            <div>
              <h3 id="delete-progress-title">{{ $t("agents.deleting_selected_skills") }}</h3>
              <p>{{ deleteProgress.label }}</p>
            </div>
          </div>
          <div class="delete-progress-track" role="progressbar" :aria-valuenow="deleteProgress.done" :aria-valuemin="0" :aria-valuemax="deleteProgress.total">
            <div
              class="delete-progress-fill"
              :style="{ width: `${Math.round((deleteProgress.done / Math.max(1, deleteProgress.total)) * 100)}%` }"
            ></div>
          </div>
          <div class="delete-progress-meta">
            <span>{{ deleteProgress.done }} / {{ deleteProgress.total }}</span>
            <span>{{ $t("agents.do_not_close_the_window_or_repeat_the_action_while_deleting") }}</span>
          </div>
        </section>
      </div>
    </Teleport>

    <!-- 新建 / 编辑 Agent -->
    <div v-if="modal === 'new-agent' || modal === 'edit-agent'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ modal === 'edit-agent' ? $t("agents.edit_agent") : $t("agents.add_agent") }}</h3>
            <p>{{ modal === 'edit-agent' ? $t("agents.edit_sub") : $t("agents.add_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("agents.agent_name") }}</label>
            <input v-model="draftName" class="input" :placeholder="$t('agents.for_example_claude_code')" />
          </div>
          <div class="form-row">
            <label>{{ $t("agents.skill_catalog") }}</label>
            <input v-model="draftPath" class="input mono" placeholder="~/.claude/skills" />
            <div class="hint">{{ $t("agents.each_subfolder_in_the_directory_counts_as_one_skill_if_the_read_") }}</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitAgent">
            {{ modal === 'edit-agent' ? $t("agents.save") : $t("agents.add") }}
          </button>
        </div>
      </div>
    </div>

    <!-- 添加技能 -->
    <Teleport to="body" defer>
    <div v-if="modal === 'add-skill'" class="overlay" @click.self="closeModal">
      <div class="modal modal-mid" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.add_skills") }}</h3>
            <p>{{ $t("agents.import_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-snug">
          <div class="form-row">
            <label>{{ $t("agents.search_skills") }}</label>
            <input v-model="skillQuery" class="input" :placeholder="$t('agents.filter_by_name_slug_or_group')" />
          </div>
          <div class="form-row">
            <div class="pick-head">
              <label>{{ $t("agents.warehouse_skills") }} <span class="muted pick-hint">{{ $t("agents.addable_count", { count: addableSkills.length }) }}</span></label>
              <button
                class="chip ghost-chip pick-all"
                type="button"
                :disabled="!addableSkills.length"
                @click="toggleAllAddable"
              >
                <span class="checkbox" :class="{ on: allAddableSelected, partial: someAddableSelected }"></span>
                {{ $t("agents.select_all") }}
              </button>
            </div>
            <div class="pick-list">
              <label v-for="s in addableSkills" :key="s.id" class="pick-row slim skill-pick-row">
                <input v-model="picked" type="checkbox" :value="s.id" />
                <span class="skill-ico">{{ s.icon }}</span>
                <span class="skill-pick-main">
                  <span class="skill-pick-title">
                    <!-- 与技能库一致：目录名作主标题，后面始终跟 SKILL.md 名称标签 -->
                    <span class="pr-name">{{ folderName(s) }}</span>
                    <span
                      class="r-skillname"
                      :title="$t('library.skill_md_name', { name: skillName(s) })"
                    >{{ skillName(s) }}</span>
                    <span class="mono skill-pick-version">v{{ s.version || "—" }}</span>
                  </span>
                  <span class="skill-pick-desc">{{ s.desc || $t("agents.no_description") }}</span>
                </span>
              </label>
              <div v-if="!addableSkills.length" class="muted pick-empty">
                {{ $t("agents.there_are_no_skills_that_can_be_added_and_all_the_skills_in_the_") }}
              </div>
            </div>
          </div>
        </div>
        <div class="add-mode-bar">
          <span class="add-mode-label">{{ $t("agents.add_method") }}</span>
          <div class="seg add-mode-seg">
            <button type="button" :class="{ active: addMode === 'link' }" @click="addMode = 'link'">{{ $t("agents.links") }}</button>
            <button type="button" :class="{ active: addMode === 'copy' }" @click="addMode = 'copy'">{{ $t("agents.copy") }}</button>
          </div>
          <span class="muted add-mode-hint">{{ addMode === "link" ? $t("agents.link_mode_hint") : $t("agents.copy_mode_hint") }}</span>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("agents.picked_count", { count: picked.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" :disabled="addSkillBusy" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <button class="btn primary" type="button" :disabled="addSkillBusy" @click="submitAddSkill">{{ addSkillBusy ? $t("agents.adding") : $t("agents.add") }}</button>
        </div>
      </div>
    </div>
    </Teleport>

    <!-- Agent 技能导入方式 -->
    <div v-if="modal === 'import-mode'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.import_agent_skills") }}</h3>
            <p>{{ $t("agents.import_skills_sub", { name: current.name, count: pendingImport.length }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="import-mode-list">
            <label class="import-mode-option" :class="{ active: importChoice === 'keep' }">
              <input v-model="importChoice" type="radio" value="keep" />
              <span>
                <b>{{ $t("agents.keep_the_original_skill") }}</b>
                <small>{{ $t("agents.copy_into_the_skill_library_the_original_folder_in_the_agent_rem") }}</small>
              </span>
            </label>
            <label class="import-mode-option" :class="{ active: importChoice === 'link' }">
              <input v-model="importChoice" type="radio" value="link" />
              <span>
                <b>{{ $t("agents.replace_with_skill_library_link") }}</b>
                <small>{{ $t("agents.after_copying_into_the_skill_library_the_original_folder_is_repl") }}</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="confirmImport">{{ $t("agents.start_import") }}</button>
        </div>
      </div>
    </div>

    <div v-if="unlinkEntry" class="overlay" @click.self="closeUnlink">
      <div class="modal unlink-modal" role="dialog" aria-modal="true" :aria-label="$t('agents.unlink_from_vault')">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.unlink_from_vault") }}</h3>
            <p>{{ $t("agents.unlink_sub", { name: unlinkEntry.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" :aria-label="$t('agents.close')" @click="closeUnlink">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body">
          <div class="unlink-options">
            <label class="unlink-option" :class="{ active: unlinkMode === 'copy' }">
              <input v-model="unlinkMode" type="radio" value="copy" />
              <span>
                <b>{{ $t("agents.copy_to_this_directory") }}</b>
                <small>{{ $t("agents.copy_the_skill_library_content_to_the_agent_s_local_copy_and_the") }}</small>
              </span>
            </label>
            <label class="unlink-option danger" :class="{ active: unlinkMode === 'delete' }">
              <input v-model="unlinkMode" type="radio" value="delete" />
              <span>
                <b>{{ $t("agents.delete_the_link_directly") }}</b>
                <small>{{ $t("agents.only_the_link_in_this_agent_directory_is_deleted_and_the_skill_l") }}</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" :disabled="unlinkBusy" @click="closeUnlink">{{ $t("agents.cancel") }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" :disabled="unlinkBusy" @click="confirmUnlink">
            {{ unlinkBusy ? $t("agents.processing") : $t("agents.confirm_unlink") }}
          </button>
        </div>
      </div>
    </div>

    <SkillDrawer />
  </div>
</template>

<style scoped src="./AgentsView.css"></style>
