<script setup lang="ts">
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
import type { AgentDirEntry } from "@/services/vault";
import { entryDisabled, entrySize, useAgentEntryList } from "@/lib/agent-entry-list";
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
import { listDistributionModes, setDistributionMode, serviceErrorText } from "@/services/vault";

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
const nameCollator = new Intl.Collator("zh-Hans-CN", { numeric: true, sensitivity: "base" });

/** Agent 默认按已有技能数降序，再按名称升序。 */
const targets = computed<Agent[]>(() =>
  [...agents.value].sort((a, b) => {
    const diff = countOf(b.id) - countOf(a.id);
    if (diff !== 0) return diff;
    return nameCollator.compare(agentName(a), agentName(b)) || a.id.localeCompare(b.id);
  }),
);

const detectedCount = computed(() => agents.value.filter((a) => a.detected).length);

const LAST_AGENT_KEY = "xsv2-last-agent";
const rememberAgent = (id: string) => {
  if (id) localStorage.setItem(LAST_AGENT_KEY, id);
};

const agentId = ref<string>(localStorage.getItem(LAST_AGENT_KEY) || "");
const agentBooted = ref(false);
const agentsReady = computed(() => !import.meta.env.PROD || (vault.backendLoaded && vault.agentEntriesLoaded));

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
  () => targets.value.find((a) => a.id === agentId.value) ?? targets.value[0] ?? FALLBACK,
);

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
        updated: "刚刚",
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

const entryBusy = ref<string[]>([]);
const busyEntry = (id: string) => entryBusy.value.includes(id);
const withEntryBusy = async (id: string, task: () => Promise<void>) => {
  if (busyEntry(id)) return;
  entryBusy.value = [...entryBusy.value, id];
  try {
    await task();
  } finally {
    entryBusy.value = entryBusy.value.filter((item) => item !== id);
  }
};

const toggleAgentEntry = async (entry: AgentDirEntry) => {
  const disable = !entryDisabled(entry);
  if (disable && !(await confirmAction(
    `禁用会把这个技能移到 ${current.value.name} 自己的 .disabled/ 目录，只影响当前 Agent。继续？`,
    { title: "禁用 Agent 技能", confirmText: "禁用", tone: "danger" },
  ))) return;
  await withEntryBusy(entry.id, async () => {
    const ok = await vault.setAgentSkillEnabled({
      agentId: current.value.id,
      agentName: current.value.name,
      agentPath: current.value.path,
      slug: entry.slug,
      enabled: !disable,
    });
    ui.toast(ok ? (disable ? `已在 ${current.value.name} 禁用 ${entry.name}` : `已在 ${current.value.name} 启用 ${entry.name}`) : "操作失败：无法修改 Agent 技能目录", ok ? "ok" : "warn");
  });
};

const deleteAgentEntry = async (entry: AgentDirEntry) => {
  if (!(await confirmAction(`从 ${current.value.name} 删除「${entry.name}」？只会删除这个 Agent 目录中的链接或副本，技能库保持不动。`, {
    title: "删除 Agent 技能",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  await withEntryBusy(entry.id, async () => {
    const ok = await vault.deleteAgentSkill({
      agentId: current.value.id,
      agentName: current.value.name,
      agentPath: current.value.path,
      slug: entry.slug,
      disabled: entryDisabled(entry),
    });
    if (ok && ui.drawerAgent?.id === current.value.id && ui.drawerSkill?.slug === entry.slug) ui.closeSkill();
    ui.toast(ok ? `已从 ${current.value.name} 删除 ${entry.name}` : "删除失败：无法修改 Agent 技能目录", ok ? "ok" : "warn");
  });
};

const vaultSkillForEntry = (entry: AgentDirEntry) =>
  vault.skills.find((skill) => skill.slug === entry.slug);

const linkAgentEntry = async (entry: AgentDirEntry) => {
  const target = vaultSkillForEntry(entry);
  if (!target) {
    ui.toast(`技能库中没有同名 Skill：${entry.name}`, "warn");
    return;
  }
  if (!(await confirmAction(`关联会删除当前 Agent 目录中的本地副本，并建立指向技能库「${target.name}」的链接。继续？`, {
    title: "关联技能库",
    confirmText: "关联",
    tone: "danger",
  }))) return;
  await withEntryBusy(entry.id, async () => {
    const ok = await vault.linkAgentSkill({
      agentId: current.value.id,
      agentName: current.value.name,
      agentPath: current.value.path,
      slug: entry.slug,
      disabled: entryDisabled(entry),
    });
    ui.toast(ok ? `已关联 ${entry.name} 到技能库` : "关联失败：无法创建技能库链接", ok ? "ok" : "warn");
  });
};

const unlinkEntry = ref<AgentDirEntry | null>(null);
const unlinkMode = ref<"copy" | "delete">("copy");
const unlinkBusy = ref(false);

const openUnlink = (entry: AgentDirEntry) => {
  unlinkEntry.value = entry;
  unlinkMode.value = "copy";
  unlinkBusy.value = false;
};

const closeUnlink = () => {
  if (unlinkBusy.value) return;
  unlinkEntry.value = null;
};

const confirmUnlink = async () => {
  const entry = unlinkEntry.value;
  if (!entry || unlinkBusy.value) return;
  unlinkBusy.value = true;
  const ok = await vault.unlinkAgentSkill({
    agentId: current.value.id,
    agentName: current.value.name,
    agentPath: current.value.path,
    slug: entry.slug,
    disabled: entryDisabled(entry),
    mode: unlinkMode.value,
  });
  unlinkBusy.value = false;
  if (!ok) {
    ui.toast("解除链接失败：无法修改 Agent 技能目录", "warn");
    return;
  }
  if (unlinkMode.value === "delete" && ui.drawerAgent?.id === current.value.id && ui.drawerSkill?.slug === entry.slug) ui.closeSkill();
  ui.toast(unlinkMode.value === "copy" ? `已复制 ${entry.name} 到 Agent 目录并解除链接` : `已解除 ${entry.name} 的链接`, "ok");
  unlinkEntry.value = null;
};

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
const modeLabel = (id: string) => (modeOf(id) === "copy" ? "复制" : "链接");
const findingOf = (s: Skill) =>
  vault.findings.find((f) => f.agentId === current.value.id && f.slug === s.slug);
const entryOf = (s: Skill) =>
  vault.agentEntries.find((e) => e.agentId === current.value.id && e.slug === s.slug);
const statusOf = (s: Skill) => {
  const entry = entryOf(s);
  if (entry) {
    if (entry.status === "invalid") return { label: "无效链接", cls: "danger" };
    if (entry.status === "foreign-link") return { label: "非技能库链接", cls: "warn" };
    if (entry.linked) return { label: "已关联", cls: "success" };
    return { label: "未关联", cls: "outline" };
  }
  const finding = findingOf(s);
  if (!finding) return { label: "已分发", cls: "success" };
  if (finding.status === "missing") return { label: "目标缺失", cls: "danger" };
  if (finding.status === "changed") return { label: "有变更", cls: "warn" };
  return { label: finding.status === "unmanaged" ? "未入库" : "已分发", cls: "outline" };
};

/* ---------- 交互 ---------- */

const selectAgent = (a: Agent) => {
  if (a.id === agentId.value) return;
  agentId.value = a.id;
  rememberAgent(a.id);
  checked.value = [];
  dirChecked.value = [];
  ui.toast(
    a.detected ? `已切换到 ${a.name}` : `${a.name} 尚未探测到技能目录，先点「刷新」`,
    a.detected ? "info" : "warn",
  );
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
      ui.toast(`${s.name} 已切换为${next === "copy" ? "复制" : "链接"}模式（预览）`, "info");
      return;
    }
    ui.toast(`切换失败：${serviceErrorText("无法写入分发目标")}`, "warn");
    return;
  }
  modes.value = { ...modes.value, [rowKey(current.value.id, s.id)]: result.mode };
  ui.toast(`${s.name} 已切换为${result.mode === "copy" ? "复制" : "链接"}模式`, "ok");
};

type ImportTarget = Pick<Skill, "slug" | "name">;

const pendingImport = ref<ImportTarget[]>([]);
const pendingClearSelection = ref(false);
const importChoice = ref<"keep" | "link">("keep");

const modeText = (mode: "keep" | "link") =>
  mode === "link" ? "替换成技能库链接" : "保留原 Skill";

const runImport = async (list: ImportTarget[], mode: "keep" | "link") => {
  let ok = 0;
  let failed = 0;
  beginBatchProgress("批量入库技能", list.length, "准备导入…");
  try {
    for (const [index, skill] of list.entries()) {
      updateBatchProgress(index, `正在导入 ${skill.name}`);
      const result = await vault.importAgentSkill({
        agentId: current.value.id,
        agentPath: current.value.path,
        slug: skill.slug,
        update: true,
        mode,
        recordDistribution: true,
      });
      if (result) ok += 1;
      else failed += 1;
      updateBatchProgress(index + 1);
    }
    if (previewMode && !vault.backendLoaded && !ok) {
      ui.toast(`已记录 ${list.length} 个技能（预览模式）`, "info");
      return;
    }
    updateBatchProgress(list.length, "刷新 Agent 列表…");
    await loadModes();
    await vault.scanAgentDirs();
    ui.toast(
      `已导入 ${ok} 个技能（${modeText(mode)}）${failed ? `，${failed} 个失败` : ""}`,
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

const removeSkill = async (s: Skill) => {
  const result = await vault.removeFromAgent([s.id], current.value.id);
  if (!result) {
    if (!previewMode) {
      ui.toast(`删除失败：${serviceErrorText("无法写入 Agent 目录")}`, "warn");
      return;
    }
    // 浏览器预览没有文件系统，只改界面状态。
    removed.value = [...new Set([...removed.value, rowKey(current.value.id, s.id)])];
    checked.value = checked.value.filter((id) => id !== s.id);
    ui.toast(`已从 ${current.value.name} 删除 ${s.name}（预览模式）`, "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(`删除失败：${errors[0]?.message ?? "未知错误"}`, "warn");
    return;
  }
  removed.value = [...new Set([...removed.value, rowKey(current.value.id, s.id)])];
  checked.value = checked.value.filter((id) => id !== s.id);
  ui.toast(
    result.removed
      ? `已从 ${current.value.name} 移除 ${s.name}`
      : `没有可移除的分发：${s.name}`,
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
    ui.toast("先选择技能库中的技能", "warn");
    return;
  }
  const result = await withBatchProgress(
    "导出选中技能",
    () => vault.exportSkills({ skillIds: list.map((skill) => skill.id) }),
    0,
    "正在打包技能…",
  );
  if (!result) {
    ui.toast(previewMode ? "浏览器预览无法导出技能，请在桌面端使用" : "导出失败，请查看错误中心", "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(`已导出 ${list.length} 个技能：${result.path}`, "ok");
};

const batchRemove = async () => {
  if (bulkDeleteBusy.value) return;
  const entries = [...selectedDirEntries.value];
  const managed = [...deleteSelectedSkills.value];
  const total = entries.length + managed.length;
  if (!total) return;
  if (
    !(await confirmAction(
      `将从 ${current.value.name} 删除所选 ${total} 个技能条目。链接只删除链接本身，复制目录只删除该 Agent 下的副本；技能库源目录不会被删除。`,
      {
        title: "删除所选技能",
        confirmText: "删除",
        tone: "danger",
      },
    ))
  ) {
    return;
  }
  bulkDeleteBusy.value = true;
  deleteProgress.value = { total, done: 0, label: "准备删除…" };
  try {
    let processed = 0;
    let removedCount = 0;
    const errors: string[] = [];
    for (const entry of entries) {
      deleteProgress.value = { total, done: processed, label: `正在删除 ${entry.name}` };
      // 批量场景不逐条扫描目录，结束后统一刷新一次，避免 80 次全量扫描。
      const ok = await vault.deleteAgentSkill(
        {
          agentId: current.value.id,
          agentName: current.value.name,
          agentPath: current.value.path,
          slug: entry.slug,
          disabled: entryDisabled(entry),
        },
        false,
      );
      processed += 1;
      if (ok) removedCount += 1;
      else errors.push(entry.name);
      deleteProgress.value = { total, done: processed, label: entry.name };
    }
    if (managed.length) {
      deleteProgress.value = { total, done: processed, label: "移除技能库分发关系…" };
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
        errors.push(serviceErrorText("无法写入 Agent 目录"));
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
    deleteProgress.value = { total, done: processed, label: "刷新 Agent 列表…" };
    await vault.scanAgentDirs(true);
    deleteProgress.value = { total, done: total, label: "删除完成" };
    if (errors.length) {
      ui.toast(`已删除 ${removedCount} 个，失败 ${errors.length} 个：${errors[0]}`, "warn");
    } else if (removedCount) {
      ui.toast(`已从 ${current.value.name} 删除 ${removedCount} 个条目，技能库源目录未受影响`, "ok");
    } else {
      ui.toast("没有删除任何条目", "warn");
    }
  } finally {
    bulkDeleteBusy.value = false;
    deleteProgress.value = null;
  }
};

const syncAgent = async () => {
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  ui.toast(`已重新扫描 ${current.value.name} · ${current.value.path}`, "ok");
};

const repairInvalidLinks = async () => {
  const invalid = directoryEntries.value.filter((entry) => entry.status === "invalid");
  if (!invalid.length) {
    ui.toast("没有发现无效链接", "ok");
    return;
  }

  let repaired = 0;
  let deleted = 0;
  let skipped = 0;
  let failed = 0;
  for (const entry of invalid) {
    const same = vault.skills.find((skill) => skill.slug === entry.slug);
    if (same) {
      const ok = await vault.repairAgentLink({
        agentId: current.value.id,
        agentName: current.value.name,
        agentPath: current.value.path,
        slug: entry.slug,
        disabled: entryDisabled(entry),
      });
      if (ok) repaired++;
      else failed++;
      continue;
    }

    const remove = await confirmAction(
      `技能库中没有同名 Skill「${entry.name}」。是否删除这个无效链接？`,
      { title: "无效链接", confirmText: "删除", cancelText: "保留", tone: "danger" },
    );
    if (!remove) {
      skipped++;
      continue;
    }
    const ok = await vault.deleteAgentSkill({
      agentId: current.value.id,
      agentName: current.value.name,
      agentPath: current.value.path,
      slug: entry.slug,
      disabled: entryDisabled(entry),
    });
    if (ok) deleted++;
    else failed++;
  }

  const parts: string[] = [];
  if (repaired) parts.push(`重连 ${repaired} 个`);
  if (deleted) parts.push(`删除 ${deleted} 个`);
  if (skipped) parts.push(`保留 ${skipped} 个`);
  if (failed) parts.push(`失败 ${failed} 个`);
  ui.toast(parts.length ? `无效链接：${parts.join("，")}` : "没有修改无效链接", failed ? "warn" : "ok");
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
    ui.toast("请填写 Agent 名称", "warn");
    return;
  }
  if (!path) {
    ui.toast("请填写技能目录路径", "warn");
    return;
  }
  if (modal.value === "edit-agent") {
    const target = vault.agentDirs.find((a) => a.id === current.value.id);
    if (!target) {
      ui.toast("Agent 目录不存在", "warn");
      return;
    }
    vault.upsertAgentDir({ ...target, name, path });
    await vault.refreshAgentDetection();
    ui.toast(`已更新 ${name} 的名称与目录`, "ok");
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
    ui.toast(`已添加 Agent ${name} · ${path}`, "ok");
  }
  closeModal();
};

/** 扫描本机：找清单里还没纳管的 Agent 目录 */
const scanning = ref(false);
const scanHost = async () => {
  if (scanning.value) return;
  scanning.value = true;
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  scanning.value = false;
  const detected = vault.agents.filter((a) => a.detected && a.id !== INTERNAL_AGENT_ID);
  if (!detected.length) {
    ui.toast("扫描完成，没有探测到可用的 Agent 目录", "info");
    return;
  }
  agentId.value = detected[0].id;
  rememberAgent(agentId.value);
  checked.value = [];
  const names = detected.slice(0, 3).map((a) => a.name).join("、");
  ui.toast(`扫描完成，探测到 ${detected.length} 个 Agent：${names}${detected.length > 3 ? " 等" : ""}`, "ok");
};

/** 还没进这个 Agent 的技能 */
const addableSkills = computed<Skill[]>(() => {
  const q = skillQuery.value.trim().toLowerCase();
  return vault.skills
    .filter((s) => !skillsOf(current.value.id).some((x) => x.id === s.id))
    .filter((s) => !q || `${s.name} ${s.slug} ${s.group}`.toLowerCase().includes(q));
});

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
    ui.toast("先选择要添加的技能", "warn");
    return;
  }
  addSkillBusy.value = true;
  const added = [...picked.value];
  try {
    const result = await vault.distributeToAgents(added, [current.value.id], addMode.value);
    if (!result) {
      if (!previewMode) {
        ui.toast(`添加失败：${serviceErrorText("无法写入 Agent 目录")}`, "warn");
        picked.value = [];
        return;
      }
      extra.value = {
        ...extra.value,
        [current.value.id]: [...new Set([...(extra.value[current.value.id] ?? []), ...added])],
      };
      ui.toast(`已记录 ${added.length} 个技能（预览模式）`, "info");
    } else {
      // 写入目录后强制重新扫描，避免复用启动阶段尚未完成的旧结果。
      await vault.scanAgentDirs(true);
      removed.value = removed.value.filter(
        (key) => !added.some((id) => key.startsWith(`${id}:`)),
      );
      if ((result.errors ?? []).length) {
        ui.toast(`添加失败：${result.errors?.[0]?.message ?? "未知错误"}`, "warn");
      } else {
        ui.toast(`已分发 ${added.length} 个技能到 ${current.value.name}`, "ok");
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
      {{ detectedCount }} 个 Agent · {{ vault.skills.length }} 个技能 · 左侧选择 Agent，右侧管理它目录里的技能
      <template #actions>
        <button
          class="btn"
          type="button"
          :disabled="scanning"
          data-tip="检查本机常见的 Agent 技能目录，发现新目录会加入左侧列表"
          @click="scanHost"
        >
          <span :class="scanning ? 'spin' : ''"><AppIcon name="refresh" :size="15" /></span>
          {{ scanning ? "扫描中…" : "扫描本机" }}
        </button>
        <button class="btn" type="button" data-tip="注册一个新的 Agent 及其 skill 目录" @click="openNewAgent">
          <AppIcon name="plug" :size="15" /> 添加 Agent
        </button>
      </template>
    </ViewHead>

    <!-- 首次进入先确定 Agent，避免先闪一个错误的技能列表 -->
    <ViewSkeleton
      v-if="!agentBooted"
      variant="panes"
      :count="5"
      class="agent-boot"
      label="正在载入 Agent"
    />

    <!-- 一个 Agent 都没有 -->
    <EmptyState
      v-else-if="!targets.length"
      class="empty-tall"
      icon="plug"
      title="还没有检测到 Agent"
      desc="添加一个 Agent 目录后，这里会列出它已安装的技能。"
    >
      <button class="btn sm primary empty-action" type="button" @click="openNewAgent">
        <AppIcon name="plus" :size="12" /> 添加 Agent
      </button>
    </EmptyState>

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
          data-tip="拖动调整左侧宽度，双击复位"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section id="agent-skill-layer" ref="agentMainEl" class="agent-main">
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
              <h3 id="delete-progress-title">正在删除所选技能</h3>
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
            <span>删除期间请勿关闭窗口或重复操作</span>
          </div>
        </section>
      </div>
    </Teleport>

    <!-- 新建 / 编辑 Agent -->
    <div v-if="modal === 'new-agent' || modal === 'edit-agent'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ modal === 'edit-agent' ? '编辑 Agent' : '添加 Agent' }}</h3>
            <p>{{ modal === 'edit-agent' ? '修改展示名称与技能目录' : '注册一个新的 Agent 及其 skill 目录' }}</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>Agent 名称</label>
            <input v-model="draftName" class="input" placeholder="例如：Claude Code" />
          </div>
          <div class="form-row">
            <label>技能目录</label>
            <input v-model="draftPath" class="input mono" placeholder="~/.claude/skills" />
            <div class="hint">目录里每个子文件夹算一个技能；读取失败时保持「未探测」灰显。</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">取消</button>
          <button class="btn primary" type="button" @click="submitAgent">
            {{ modal === 'edit-agent' ? '保存' : '添加' }}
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
            <h3>添加技能</h3>
            <p>{{ current.name }} · 从仓库挑选技能导入这个目录</p>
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
          <div class="form-row">
            <div class="pick-head">
              <label>仓库技能 <span class="muted pick-hint">{{ addableSkills.length }} 个可添加</span></label>
              <button
                class="chip ghost-chip pick-all"
                type="button"
                :disabled="!addableSkills.length"
                @click="toggleAllAddable"
              >
                <span class="checkbox" :class="{ on: allAddableSelected, partial: someAddableSelected }"></span>
                全选
              </button>
            </div>
            <div class="pick-list">
              <label v-for="s in addableSkills" :key="s.id" class="pick-row slim skill-pick-row">
                <input v-model="picked" type="checkbox" :value="s.id" />
                <span class="skill-ico">{{ s.icon }}</span>
                <span class="skill-pick-main">
                  <span class="skill-pick-title">
                    <span class="pr-name">{{ s.name }}</span>
                    <span class="mono skill-pick-version">v{{ s.version || "—" }}</span>
                  </span>
                  <span class="skill-pick-desc">{{ s.desc || "暂无简介" }}</span>
                </span>
              </label>
              <div v-if="!addableSkills.length" class="muted pick-empty">
                没有可添加的技能，仓库里的技能都已经在这个 Agent 里了。
              </div>
            </div>
          </div>
        </div>
        <div class="add-mode-bar">
          <span class="add-mode-label">添加方式</span>
          <div class="seg add-mode-seg">
            <button type="button" :class="{ active: addMode === 'link' }" @click="addMode = 'link'">链接</button>
            <button type="button" :class="{ active: addMode === 'copy' }" @click="addMode = 'copy'">复制</button>
          </div>
          <span class="muted add-mode-hint">{{ addMode === "link" ? "不复制文件，技能库更新会即时生效" : "写入独立副本，之后更新需要重新添加" }}</span>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">已选 {{ picked.length }} 个</span>
          <div class="grow"></div>
          <button class="btn" type="button" :disabled="addSkillBusy" @click="closeModal">取消</button>
          <button class="btn primary" type="button" :disabled="addSkillBusy" @click="submitAddSkill">{{ addSkillBusy ? "添加中…" : "添加" }}</button>
        </div>
      </div>
    </div>
    </Teleport>

    <!-- Agent 技能导入方式 -->
    <div v-if="modal === 'import-mode'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>导入 Agent 技能</h3>
            <p>{{ current.name }} · {{ pendingImport.length }} 个技能</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" @click="closeModal" aria-label="关闭">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="import-mode-list">
            <label class="import-mode-option" :class="{ active: importChoice === 'keep' }">
              <input v-model="importChoice" type="radio" value="keep" />
              <span>
                <b>保留原 Skill</b>
                <small>复制进技能库，Agent 里原来的文件夹不动</small>
              </span>
            </label>
            <label class="import-mode-option" :class="{ active: importChoice === 'link' }">
              <input v-model="importChoice" type="radio" value="link" />
              <span>
                <b>替换成技能库链接</b>
                <small>复制进技能库后，原文件夹换成指向技能库的链接</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" @click="closeModal">取消</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="confirmImport">开始导入</button>
        </div>
      </div>
    </div>

    <div v-if="unlinkEntry" class="overlay" @click.self="closeUnlink">
      <div class="modal unlink-modal" role="dialog" aria-modal="true" aria-label="解除技能库链接">
        <div class="modal-head">
          <div>
            <h3>解除技能库链接</h3>
            <p>{{ unlinkEntry.name }} · 确认解除与技能库的链接</p>
          </div>
          <button class="icon-btn" type="button" data-tip="关闭" aria-label="关闭" @click="closeUnlink">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body">
          <div class="unlink-options">
            <label class="unlink-option" :class="{ active: unlinkMode === 'copy' }">
              <input v-model="unlinkMode" type="radio" value="copy" />
              <span>
                <b>复制到本目录</b>
                <small>把技能库内容复制成 Agent 本地副本，再解除链接。</small>
              </span>
            </label>
            <label class="unlink-option danger" :class="{ active: unlinkMode === 'delete' }">
              <input v-model="unlinkMode" type="radio" value="delete" />
              <span>
                <b>直接删除链接</b>
                <small>只删除这个 Agent 目录中的链接，技能库保持不动。</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" :disabled="unlinkBusy" @click="closeUnlink">取消</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" :disabled="unlinkBusy" @click="confirmUnlink">
            {{ unlinkBusy ? "处理中…" : "确认解除" }}
          </button>
        </div>
      </div>
    </div>

    <SkillDrawer />
  </div>
</template>

<style scoped>
.grow {
  flex: 1;
}

.pick-list {
  max-height: 320px;
}

.form-row .input.mono {
  font-family: var(--mono);
}

/* ── 弹层：正文上间距两档、加宽弹层 ──────────────────── */
.modal-body-tight {
  padding-top: 14px;
}

.modal-body-snug {
  padding-top: 12px;
}

.modal-mid {
  width: 560px;
}

/* ── 批量删除进度弹窗 ───────────────────────────────── */
.delete-progress-overlay {
  align-items: center;
  padding: 24px;
}

.delete-progress-modal {
  width: min(420px, 100%);
  padding: 20px;
  cursor: default;
}

.delete-progress-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
}

.delete-progress-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  background: var(--danger-soft);
  color: var(--danger);
}

.delete-progress-head h3 {
  margin: 1px 0 3px;
  font-size: 14px;
}

.delete-progress-head p {
  margin: 0;
  color: var(--text-3);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.delete-progress-track {
  height: 7px;
  margin-top: 18px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--panel-2);
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, 0.08);
}

.delete-progress-fill {
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--accent), var(--accent-hover));
  transition: width 160ms ease;
}

.delete-progress-meta {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin-top: 8px;
  color: var(--text-4);
  font-family: var(--mono);
  font-size: 9.5px;
}

/* ── 添加技能弹层里的选择列表 ────────────────────────── */
.pick-hint {
  font-weight: 400;
}

.pick-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 5px;
}

.pick-head label {
  margin-bottom: 0;
}

.pick-all {
  flex: none;
  height: 22px;
  padding: 0 7px;
  gap: 5px;
  font-size: 10.5px;
}

.pick-all .checkbox {
  pointer-events: none;
}

.pick-row.slim.skill-pick-row {
  align-items: flex-start;
  min-height: 48px;
  padding: 7px 6px;
  white-space: normal;
  overflow: visible;
}

.skill-pick-row .skill-ico {
  width: 22px;
  height: 22px;
  margin-top: 1px;
}

.skill-pick-row input {
  margin-top: 3px;
}

.skill-pick-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.skill-pick-title {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.skill-pick-title .pr-name {
  min-width: 0;
}

.skill-pick-version {
  flex: none;
  font-size: 9.5px;
  color: var(--text-4);
}

.skill-pick-desc {
  overflow: hidden;
  color: var(--text-3);
  font-size: 10px;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.add-mode-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  padding: 9px 16px;
  border-top: 1px solid var(--border);
  background: var(--panel-2);
  white-space: nowrap;
}

.add-mode-label {
  flex: none;
  font-size: 11px;
  font-weight: 550;
  color: var(--text-2);
}

.add-mode-seg {
  flex: none;
}

.add-mode-hint {
  min-width: 0;
  overflow: hidden;
  font-size: 10px;
  color: var(--text-4);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.pick-meta {
  font-size: 9.5px;
  color: var(--text-4);
}

.pick-empty {
  padding: 10px;
  font-size: 11.5px;
}

.pick-count {
  font-size: 11px;
}

/* 空状态留白；按钮 margin-top 要压过下面这条通用规则 */
.empty-tall {
  padding: 60px 20px;
}

.empty-compact {
  padding: 40px;
}

.empty .btn.empty-action {
  margin-top: 12px;
}

.empty .btn {
  margin-top: 10px;
}

.import-mode-list { display: flex; flex-direction: column; gap: 8px; }
.import-mode-option {
  display: flex; align-items: flex-start; gap: 9px; padding: 11px;
  border: 1px solid var(--border); border-radius: var(--radius);
  cursor: pointer; background: var(--panel);
}
.import-mode-option.active { border-color: var(--accent); background: var(--accent-soft); }
.import-mode-option input { margin-top: 2px; }
.import-mode-option span { display: flex; flex-direction: column; gap: 3px; }
.import-mode-option small { font-size: 10.5px; color: var(--text-3); line-height: 1.5; }

.unlink-options { display: flex; flex-direction: column; gap: 8px; }
.unlink-option {
  display: flex; align-items: flex-start; gap: 9px; padding: 11px;
  border: 1px solid var(--border); border-radius: var(--radius);
  cursor: pointer; background: var(--panel);
}
.unlink-option.active { border-color: var(--accent); background: var(--accent-soft); }
.unlink-option.danger.active { border-color: var(--danger); background: color-mix(in oklab, var(--danger) 8%, var(--panel)); }
.unlink-option input { margin-top: 2px; }
.unlink-option span { display: flex; flex-direction: column; gap: 3px; }
.unlink-option small { font-size: 10.5px; color: var(--text-3); line-height: 1.5; }

/* 扫描到但尚未进入技能库关系的目录条目 */
.ag-unmanaged {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  min-height: 0;
  margin: 0;
  overflow: hidden;
  border: 0;
  border-radius: 0;
  background: transparent;
}

.ag-unmanaged-head {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding: 9px 12px;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
}
.ag-unmanaged-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.ag-unmanaged-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.ag-unmanaged-cols {
  position: sticky;
  top: 0;
  z-index: 2;
  display: grid;
  grid-template-columns: 18px 26px minmax(260px, 1fr) auto auto;
  align-items: center;
  gap: 10px;
  min-width: 870px;
  padding: 6px 12px;
  border-bottom: 1px solid var(--border-soft);
  color: var(--text-4);
  font-size: 9.5px;
  background: var(--panel);
}
.ag-unmanaged-head b { font-size: 12px; }
.ag-unmanaged-head span { margin-left: 8px; font-size: 10.5px; color: var(--text-3); }
/* 窄窗：把次要操作收进更多菜单，Agent 选择改为横向条，技能列表占满剩余高度。 */
/* 占位与真实布局同宽同边距：侧栏 240px、内容区 20px 内边距 */
.agent-boot {
  --vs-side-w: 240px;
  flex: 1;
  min-height: 0;
  padding: 0 20px 18px;
}

/* 与 .agent-layout 的 780px 断点一致：窄窗变上下布局 */
@media (max-width: 780px) {
  .agent-boot {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    padding: 0 12px 12px;
  }
}

@media (max-width: 780px) {
  .agent-layout {
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: auto minmax(0, 1fr);
    gap: 10px;
    padding: 0 12px 12px;
    overflow: hidden;
  }

  .agent-side {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 6px;
    max-height: 70px;
    padding: 6px;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
  }

  .agent-side::-webkit-scrollbar {
    display: none;
  }

  .agent-side-label {
    display: none;
  }

  .agent-side .ag-item {
    width: 188px;
    flex: 0 0 188px;
    margin-top: 0 !important;
  }

  .agent-side .ag-item + .ag-item {
    margin-top: 0;
  }

  .agent-resizer {
    display: none;
  }

  .agent-main {
    min-width: 0;
  }


  .ag-list {
    min-height: 0;
    overscroll-behavior: contain;
    scrollbar-gutter: stable;
  }
}
</style>
