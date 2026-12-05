<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import type { Agent, Skill } from "@/lib/types";
import type { AgentDirEntry } from "@/services/vault";
import { confirmAction } from "@/lib/confirm";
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
const moreOpen = ref(false);
const moreRef = ref<HTMLElement | null>(null);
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

const entryDisabled = (entry: AgentDirEntry) => !!entry.disabled || entry.status === "disabled";
const showEntrySlug = (entry: AgentDirEntry) =>
  Boolean(entry.slug) && entry.slug.toLowerCase() !== entry.name.toLowerCase();
const entryVaultLabel = (entry: AgentDirEntry) => (entry.managed ? "已入库" : "未入库");
const entryVaultClass = (entry: AgentDirEntry) => (entry.managed ? "success" : "outline");
const entryLinkLabel = (entry: AgentDirEntry) => {
  if (entry.status === "invalid") return "无效链接";
  if (entry.status === "foreign-link") return "非技能库链接";
  return entry.linked ? "已链接" : "未连接";
};
const entryLinkClass = (entry: AgentDirEntry) => {
  if (entry.status === "invalid") return "danger";
  if (entry.status === "foreign-link") return "warn";
  return entry.linked ? "success" : "outline";
};

/* ---------- Skill 列表搜索 / 排序 ---------- */
type EntrySort = "name" | "status" | "size" | "path";
const entrySortOptions: { value: EntrySort; label: string }[] = [
  { value: "name", label: "名称" },
  { value: "status", label: "状态" },
  { value: "size", label: "大小" },
  { value: "path", label: "路径" },
];
const entryQuery = ref("");
const entrySortBy = ref<EntrySort>("name");
const entrySortDir = ref<"asc" | "desc">("asc");
const sortMenuOpen = ref(false);
const sortMenuRef = ref<HTMLElement | null>(null);
const chooseEntrySort = (value: EntrySort) => {
  entrySortBy.value = value;
  sortMenuOpen.value = false;
};

/* ---------- Skill 列表筛选 ---------- */
type VaultFilter = "all" | "managed" | "unmanaged";
type LinkFilter = "all" | "linked" | "unlinked" | "invalid";
const vaultFilter = ref<VaultFilter>("all");
const linkFilter = ref<LinkFilter>("all");
const filterMenuOpen = ref(false);
const filterMenuRef = ref<HTMLElement | null>(null);
const entryFilterCount = computed(() =>
  (vaultFilter.value === "all" ? 0 : 1) + (linkFilter.value === "all" ? 0 : 1));
const setVaultFilter = (value: VaultFilter) => {
  vaultFilter.value = value;
};
const setLinkFilter = (value: LinkFilter) => {
  linkFilter.value = value;
};
const clearEntryFilters = () => {
  vaultFilter.value = "all";
  linkFilter.value = "all";
  filterMenuOpen.value = false;
};
const visibleDirectoryEntries = computed<AgentDirEntry[]>(() => {
  const query = entryQuery.value.trim().toLowerCase();
  const list = directoryEntries.value.filter((entry) => {
    if (vaultFilter.value === "managed" && !entry.managed) return false;
    if (vaultFilter.value === "unmanaged" && entry.managed) return false;
    if (linkFilter.value === "linked" && !entry.linked) return false;
    if (linkFilter.value === "unlinked" && (entry.linked || entry.status === "invalid")) return false;
    if (linkFilter.value === "invalid" && entry.status !== "invalid") return false;
    if (!query) return true;
    return [
      entry.name,
      entry.slug,
      entry.path,
      entry.detail,
      entryVaultLabel(entry),
      entryLinkLabel(entry),
    ]
      .filter(Boolean)
      .join(" ")
      .toLowerCase()
      .includes(query);
  });
  const direction = entrySortDir.value === "asc" ? 1 : -1;
  return [...list].sort((a, b) => {
    let diff: number;
    if (entrySortBy.value === "status") {
      diff = `${entryVaultLabel(a)} ${entryLinkLabel(a)}`.localeCompare(`${entryVaultLabel(b)} ${entryLinkLabel(b)}`, "zh-Hans-CN");
    } else if (entrySortBy.value === "size") {
      diff = (a.sizeBytes ?? 0) - (b.sizeBytes ?? 0);
    } else if (entrySortBy.value === "path") {
      diff = a.path.localeCompare(b.path, "zh-Hans-CN", { numeric: true });
    } else {
      diff = nameCollator.compare(a.name, b.name) || a.slug.localeCompare(b.slug);
    }
    return diff * direction;
  });
});
const toggleEntrySortDir = () => {
  entrySortDir.value = entrySortDir.value === "asc" ? "desc" : "asc";
};
const allVisibleSelected = computed(
  () => visibleDirectoryEntries.value.length > 0 && visibleDirectoryEntries.value.every((entry) => isDirChecked(entry.id)),
);
const someVisibleSelected = computed(
  () => !allVisibleSelected.value && visibleDirectoryEntries.value.some((entry) => isDirChecked(entry.id)),
);
const entrySize = (bytes?: number) => {
  if (!bytes || bytes <= 0) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
};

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
  moreOpen.value = false;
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

const sideW = ref(248);
const MIN_SIDE = 190;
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
  sideW.value = 248;
};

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

const onOutsideMore = (e: PointerEvent) => {
  if (!moreOpen.value) return;
  if (moreRef.value?.contains(e.target as Node)) return;
  moreOpen.value = false;
};

const onOutsideSort = (e: PointerEvent) => {
  if (!sortMenuOpen.value) return;
  if (sortMenuRef.value?.contains(e.target as Node)) return;
  sortMenuOpen.value = false;
};

const onOutsideFilter = (e: PointerEvent) => {
  if (!filterMenuOpen.value) return;
  if (filterMenuRef.value?.contains(e.target as Node)) return;
  filterMenuOpen.value = false;
};

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") {
    moreOpen.value = false;
    sortMenuOpen.value = false;
    filterMenuOpen.value = false;
    closeModal();
  }
};

watch(
  () => [vault.backendLoaded, current.value.id] as const,
  () => {
    void loadModes();
    if (vault.backendLoaded) void vault.scanAgentDirs();
  },
  { immediate: true },
);
watch(
  () => vault.backendLoaded,
  (loaded) => { if (loaded) void vault.scanAgentDirs(); },
);
onMounted(() => {
  // 首次进入 Agent 页以磁盘实际目录为准，避免使用上次探测结果。
  void (async () => {
    await vault.refreshAgentDetection();
    await vault.scanAgentDirs();
  })();
  window.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onOutsideMore);
  document.addEventListener("pointerdown", onOutsideSort);
  document.addEventListener("pointerdown", onOutsideFilter);
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  document.removeEventListener("pointerdown", onOutsideMore);
  document.removeEventListener("pointerdown", onOutsideSort);
  document.removeEventListener("pointerdown", onOutsideFilter);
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
    <div v-if="!agentBooted" class="agent-booting">
      <span class="spin"><AppIcon name="refresh" :size="15" /></span>
      正在载入 Agent…
    </div>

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
        <aside class="agent-side">
          <div class="agent-side-label">Agent</div>
          <button
            v-for="a in targets"
            :key="a.id"
            class="ag-item"
            :class="{ active: a.id === current.id, idle: !a.detected }"
            type="button"
            :data-tip="a.path"
            :aria-current="a.id === current.id"
            @click="selectAgent(a)"
              :aria-label="a.path">
            <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="24" />
            <span class="ag-meta"
              ><b>{{ a.name }}</b><span class="mono">{{ a.path }}</span></span
            >
            <span class="ag-count">{{ countOf(a.id) }}</span>
          </button>
        </aside>

        <div
          class="agent-resizer"
          data-tip="拖动调整左侧宽度，双击复位"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section id="agent-skill-layer" ref="agentMainEl" class="agent-main">
          <div class="ag-head">
            <AgentGlyph :icon="current.icon" :short="current.short" :color="current.color" :size="34" />
            <div class="ag-title">
              <div class="ag-title-line">
                <h2>{{ current.name }}</h2>
                <button class="icon-btn sm ag-edit-btn" type="button" data-tip="编辑 Agent 名称与目录" aria-label="编辑 Agent" @click="openEditAgent">
                  <AppIcon name="settings" :size="12" />
                </button>
              </div>
              <span class="mono">{{ current.path }}</span>
            </div>
            <div class="ag-actions" :class="{ 'ag-actions-compact': compactHeader }">
              <button
                class="btn sm ag-bulk-action"
                type="button"
                data-tip="把选中的 Agent 条目导入技能库"
                aria-label="入库选中"
                :disabled="!selectedDirEntries.length"
                @click="importSelectedDirEntries"
              >
                <AppIcon name="upload" :size="12" /> <span class="ag-action-label">入库选中</span>
              </button>
              <button
                class="btn sm ag-bulk-action"
                type="button"
                data-tip="删除所选链接或副本；链接只删除链接，技能库源目录不受影响"
                aria-label="删除所选"
                :disabled="!deleteSelectedCount || bulkDeleteBusy"
                @click="batchRemove"
              >
                <AppIcon name="trash" :size="12" /> <span class="ag-action-label">删除所选</span>
              </button>
              <button
                class="btn sm ag-bulk-action"
                type="button"
                data-tip="把所选技能打包导出为 .zip"
                aria-label="导出选中"
                :disabled="!selectedVaultSkills.length"
                @click="exportSelectedAgent"
              >
                <AppIcon name="download" :size="12" /> <span class="ag-action-label">导出选中</span>
              </button>
              <button
                class="btn sm ag-wide-action"
                type="button"
                data-tip="只修复链接目标已不存在的技能；技能库有同名 Skill 则重连，否则询问是否删除"
                aria-label="修复无效链接"
                @click="repairInvalidLinks"
              >
                <AppIcon name="unlink" :size="12" /> <span class="ag-action-label">修复无效链接</span>
              </button>
              <button
                class="btn sm ag-wide-action"
                type="button"
                data-tip="重新扫描该 Agent 目录并刷新技能状态"
                aria-label="刷新"
                @click="syncAgent"
              >
                <AppIcon name="refresh" :size="12" /> <span class="ag-action-label">刷新</span>
              </button>
              <div ref="moreRef" class="ag-more">
                <button
                  class="btn sm icon-only"
                  type="button"
                  :aria-expanded="moreOpen"
                  data-tip="更多 Agent 操作"
                  aria-label="更多 Agent 操作"
                  @click.stop="moreOpen = !moreOpen"
                >
                  <AppIcon name="more" :size="16" />
                </button>
                <div v-if="moreOpen" class="ag-more-menu" role="menu">
                  <button type="button" role="menuitem" @click="moreOpen = false; openEditAgent()">
                    <AppIcon name="settings" :size="12" /> 编辑 Agent
                  </button>
                  <button type="button" role="menuitem" :disabled="!deleteSelectedCount || bulkDeleteBusy" @click="moreOpen = false; batchRemove()">
                    <AppIcon name="trash" :size="12" /> 删除所选
                  </button>
                  <button type="button" role="menuitem" :disabled="!selectedVaultSkills.length" @click="moreOpen = false; exportSelectedAgent()">
                    <AppIcon name="download" :size="12" /> 导出选中
                  </button>
                  <button type="button" role="menuitem" @click="moreOpen = false; repairInvalidLinks()">
                    <AppIcon name="unlink" :size="12" /> 修复无效链接
                  </button>
                  <button type="button" role="menuitem" @click="moreOpen = false; syncAgent()">
                    <AppIcon name="refresh" :size="12" /> 刷新
                  </button>
                </div>
              </div>
              <button
                class="btn sm primary ag-add-skill"
                type="button"
                data-tip="从技能库选择技能加入当前 Agent"
                aria-label="添加技能"
                @click="openAddSkill"
              >
                <AppIcon name="plus" :size="12" /> <span class="ag-action-label">添加技能</span>
              </button>
            </div>
          </div>

          <div v-if="!directoryEntries.length && hasSkills" class="ag-bar">
            <span>{{ skills.length }} 个技能</span>
            <span class="muted">·</span>
            <span>默认 {{ current.mode === 'copy' ? '复制' : '链接' }}</span>
            <div class="grow"></div>
            <span class="ag-selected">{{ selectedCount ? `已选 ${selectedCount}` : '' }}</span>
            <button class="chip ghost-chip" type="button" data-tip="全选当前 Agent 的技能" @click="checkAll">
              全选
            </button>
            <button class="chip ghost-chip" type="button" data-tip="清空选择" @click="checkNone">全不选</button>
            <button
              class="btn sm"
              type="button"
              :disabled="!selectedCount"
              data-tip="把选中技能从该 Agent 目录同步回仓库；旧副本进回收站"
              @click="batchImport"
            >
              <AppIcon name="download" :size="12" /> 批量导入
            </button>
            <div class="seg">
              <button
                type="button"
                :class="{ active: viewMode === 'list' }"
                data-tip="列表视图"
                @click="setView('list')"
              aria-label="列表视图">
                <AppIcon name="list" :size="12" />
              </button>
              <button
                type="button"
                :class="{ active: viewMode === 'card' }"
                data-tip="卡片视图"
                @click="setView('card')"
              aria-label="卡片视图">
                <AppIcon name="grid" :size="12" />
              </button>
            </div>
          </div>

          <section v-if="directoryEntries.length" class="ag-unmanaged">
            <div class="ag-skill-toolbar lib-rows" :class="{ 'is-compact': compactToolbar }">
              <div class="lib-row ag-toolbar-row">
                <button
                  class="ag-select-all"
                  type="button"
                  role="checkbox"
                  title="全选当前筛选结果"
                  :aria-checked="allVisibleSelected ? 'true' : someVisibleSelected ? 'mixed' : 'false'"
                  @click="toggleVisibleSelection"
                >
                  <span class="checkbox" :class="{ on: allVisibleSelected, partial: someVisibleSelected }"></span>
                  <span>全选</span>
                </button>
                <div class="input-wrap lib-search ag-skill-search">
                  <AppIcon name="search" :size="14" />
                  <input v-model="entryQuery" class="input" placeholder="搜索 Skill 名称、目录或状态…" />
                </div>
                <span class="ag-skill-total">{{ visibleDirectoryEntries.length }} 个 Skill</span>
                <span class="sel-count" :class="{ zero: !selectedDirEntries.length }">已选 {{ selectedDirEntries.length }}</span>
                <div class="grow"></div>
                <div ref="filterMenuRef" class="ag-filter-wrap">
                  <button
                    class="btn sm ag-filter-btn"
                    type="button"
                    :class="{ active: entryFilterCount > 0 }"
                    :aria-expanded="filterMenuOpen"
                    data-tip="按入库状态或链接状态筛选"
                    @click.stop="filterMenuOpen = !filterMenuOpen; sortMenuOpen = false"
                  >
                    <AppIcon name="filter" :size="13" /><span class="ag-toolbar-label">筛选</span>
                    <span v-if="entryFilterCount" class="ag-filter-count">{{ entryFilterCount }}</span>
                  </button>
                  <div v-if="filterMenuOpen" class="ag-filter-menu" role="menu">
                    <div class="ag-filter-group">入库状态</div>
                    <button type="button" :class="{ active: vaultFilter === 'all' }" @click="setVaultFilter('all')">
                      <span>全部</span><AppIcon v-if="vaultFilter === 'all'" name="check" :size="11" />
                    </button>
                    <button type="button" :class="{ active: vaultFilter === 'managed' }" @click="setVaultFilter('managed')">
                      <span>已入库</span><AppIcon v-if="vaultFilter === 'managed'" name="check" :size="11" />
                    </button>
                    <button type="button" :class="{ active: vaultFilter === 'unmanaged' }" @click="setVaultFilter('unmanaged')">
                      <span>未入库</span><AppIcon v-if="vaultFilter === 'unmanaged'" name="check" :size="11" />
                    </button>
                    <div class="ag-filter-group">链接状态</div>
                    <button type="button" :class="{ active: linkFilter === 'all' }" @click="setLinkFilter('all')">
                      <span>全部</span><AppIcon v-if="linkFilter === 'all'" name="check" :size="11" />
                    </button>
                    <button type="button" :class="{ active: linkFilter === 'linked' }" @click="setLinkFilter('linked')">
                      <span>已链接</span><AppIcon v-if="linkFilter === 'linked'" name="check" :size="11" />
                    </button>
                    <button type="button" :class="{ active: linkFilter === 'unlinked' }" @click="setLinkFilter('unlinked')">
                      <span>未连接</span><AppIcon v-if="linkFilter === 'unlinked'" name="check" :size="11" />
                    </button>
                    <button type="button" :class="{ active: linkFilter === 'invalid' }" @click="setLinkFilter('invalid')">
                      <span>无效链接</span><AppIcon v-if="linkFilter === 'invalid'" name="check" :size="11" />
                    </button>
                    <button v-if="entryFilterCount" class="ag-filter-clear" type="button" @click="clearEntryFilters">清除筛选</button>
                  </div>
                </div>
                <div ref="sortMenuRef" class="ag-sort-wrap">
                  <select v-if="!compactToolbar" v-model="entrySortBy" class="input lib-sort ag-sort-select" title="排序依据" aria-label="排序依据">
                    <option v-for="option in entrySortOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
                  </select>
                  <button
                    v-else
                    class="btn sm icon-only ag-sort-btn"
                    type="button"
                    title="排序依据"
                    aria-label="排序依据"
                    :aria-expanded="sortMenuOpen"
                    @click.stop="sortMenuOpen = !sortMenuOpen; filterMenuOpen = false"
                  ><AppIcon name="sort" :size="13" /></button>
                  <div v-if="compactToolbar && sortMenuOpen" class="ag-sort-menu" role="menu">
                    <button
                      v-for="option in entrySortOptions"
                      :key="option.value"
                      type="button"
                      role="menuitem"
                      :class="{ active: entrySortBy === option.value }"
                      @click="chooseEntrySort(option.value)"
                    >{{ option.label }}</button>
                  </div>
                </div>
                <button class="btn sm sort-dir ag-sort-dir" :class="entrySortDir" type="button" title="切换正序 / 倒序" @click="toggleEntrySortDir" aria-label="切换正序 / 倒序">
                  <AppIcon name="chevronDown" :size="11" /><span class="ag-toolbar-label">{{ entrySortDir === "asc" ? "正序" : "倒序" }}</span>
                </button>
                <div class="seg ag-entry-view" role="group" aria-label="视图切换">
                  <button
                    type="button"
                    :class="{ active: viewMode === 'list' }"
                    title="列表视图"
                    @click="setView('list')"
                    aria-label="列表视图"><AppIcon name="list" :size="12" /></button>
                  <button
                    type="button"
                    :class="{ active: viewMode === 'card' }"
                    title="卡片视图"
                    @click="setView('card')"
                    aria-label="卡片视图"><AppIcon name="grid" :size="12" /></button>
                </div>
              </div>
            </div>
            <div class="ag-unmanaged-list" :class="{ 'ag-compact-list': compactListMode }">
              <EmptyState
                v-if="!visibleDirectoryEntries.length"
                class="empty-compact"
                icon="search"
                title="没有匹配的 Skill"
                desc="试试其他关键词，或调整入库/链接筛选。"
              />
              <template v-else-if="viewMode === 'list'">
              <div class="ag-unmanaged-cols">
                <span></span>
                <span>#</span>
                <span>条目</span>
                <span>信息</span>
                <span>操作</span>
              </div>
              <div
                v-for="(entry, i) in visibleDirectoryEntries"
                :key="entry.id"
                class="ag-unmanaged-row"
                :class="{ checked: isDirChecked(entry.id), disabled: entryDisabled(entry) }"
                @click="openAgentEntry(entry)"
              >
                <button
                  class="checkbox"
                  :class="{ on: isDirChecked(entry.id) }"
                  type="button"
                  :aria-pressed="isDirChecked(entry.id)"
                  data-tip="选择此扫描条目"
                  :aria-label="`选择 ${entry.name}`"
                  @click.stop="toggleDirEntry(entry.id)"
                ></button>
                <span class="ag-unmanaged-idx">{{ i + 1 }}</span>
                <div class="ag-skill">
                  <div class="skill-ico">{{ entry.name.slice(0, 1).toUpperCase() }}</div>
                  <div class="r-main">
                    <div class="r-name">{{ entry.name }}<span v-if="showEntrySlug(entry)" class="slug">{{ entry.slug }}</span><span v-if="entryDisabled(entry)" class="badge warn ag-disabled-badge">已禁用</span></div>
                    <div class="r-desc">{{ entry.detail }}</div>
                  </div>
                </div>
                <div class="ag-skill-meta">
                  <span class="badge outline">{{ entry.kind === "link" ? "链接" : "目录" }}</span>
                  <span class="badge" :class="entryVaultClass(entry)">{{ entryVaultLabel(entry) }}</span>
                  <span class="badge dot" :class="entryLinkClass(entry)">{{ entryLinkLabel(entry) }}</span>
                </div>
                <div class="ag-entry-actions" @click.stop>
                  <button
                    class="skill-switch"
                    :class="{ on: !entryDisabled(entry) }"
                    type="button"
                    role="switch"
                    :aria-checked="!entryDisabled(entry)"
                    :disabled="busyEntry(entry.id)"
                    :data-tip="entryDisabled(entry) ? '已禁用，点击启用' : '已启用，点击禁用'"
                    @click="toggleAgentEntry(entry)"
                  ><span></span></button>
                  <button
                    v-if="!entry.linked && entry.status !== 'invalid'"
                    class="icon-btn sm"
                    type="button"
                    data-tip="关联技能库"
                    aria-label="关联技能库"
                    :disabled="busyEntry(entry.id)"
                    @click="linkAgentEntry(entry)"
                  >
                    <AppIcon name="link" :size="12" />
                  </button>
                  <button
                    v-if="entry.linked"
                    class="icon-btn sm"
                    type="button"
                    data-tip="解除链接"
                    aria-label="解除链接"
                    :disabled="busyEntry(entry.id)"
                    @click="openUnlink(entry)"
                  >
                    <AppIcon name="unlink" :size="12" />
                  </button>
                  <button v-if="!entry.linked" class="btn sm" type="button" data-tip="把这个 Agent 技能导入技能库" :disabled="busyEntry(entry.id)" @click="importDirectoryEntry(entry)">
                    <AppIcon name="download" :size="12" /><span class="ag-import-label">导入</span>
                  </button>
                  <button class="icon-btn sm danger-hover" type="button" data-tip="从此 Agent 删除副本" :disabled="busyEntry(entry.id)" @click="deleteAgentEntry(entry)">
                    <AppIcon name="trash" :size="12" />
                  </button>
                </div>
              </div>
              </template>
              <div v-else class="ag-scan-cards">
                <article
                  v-for="(entry, i) in visibleDirectoryEntries"
                  :key="entry.id"
                  class="ag-scan-card"
                  :class="{ checked: isDirChecked(entry.id), disabled: entryDisabled(entry), busy: busyEntry(entry.id) }"
                  data-tip="点击查看 Skill 详情"
                  @click="openAgentEntry(entry)"
                >
                  <header class="ag-scan-card-top">
                    <span class="ag-unmanaged-idx">{{ i + 1 }}</span>
                    <div class="skill-ico">{{ entry.name.slice(0, 1).toUpperCase() }}</div>
                    <span v-if="entryDisabled(entry)" class="badge warn ag-scan-state">已禁用</span>
                    <button
                      class="checkbox"
                      :class="{ on: isDirChecked(entry.id) }"
                      type="button"
                      :aria-pressed="isDirChecked(entry.id)"
                      data-tip="选择此 Skill"
                      :aria-label="`选择 ${entry.name}`"
                      @click.stop="toggleDirEntry(entry.id)"
                    ></button>
                  </header>

                  <div class="ag-scan-title-row">
                    <div class="r-name">{{ entry.name }}</div>
                    <div class="mono ag-scan-path">{{ showEntrySlug(entry) ? `${entry.slug} · ` : "" }}{{ entry.path }}</div>
                  </div>

                  <div class="ag-scan-card-body">
                    <p class="ag-scan-detail">{{ entry.detail || "该 Skill 位于当前 Agent 技能目录中。" }}</p>
                    <div class="ag-scan-card-meta">
                      <span class="badge" :class="entryVaultClass(entry)">{{ entryVaultLabel(entry) }}</span>
                      <span class="badge dot" :class="entryLinkClass(entry)">{{ entryLinkLabel(entry) }}</span>
                      <span class="ag-scan-size">{{ entrySize(entry.sizeBytes) }}</span>
                    </div>
                  </div>

                  <footer class="ag-scan-card-foot" @click.stop>
                    <span class="ag-scan-mode">{{ entry.kind === "link" ? "链接模式" : "目录副本" }}</span>
                    <div class="ag-entry-actions">
                      <button
                        class="skill-switch"
                        :class="{ on: !entryDisabled(entry) }"
                        type="button"
                        role="switch"
                        :aria-checked="!entryDisabled(entry)"
                        :disabled="busyEntry(entry.id)"
                        :data-tip="entryDisabled(entry) ? '已禁用，点击启用' : '已启用，点击禁用'"
                        @click="toggleAgentEntry(entry)"
                      ><span></span></button>
                      <button
                        v-if="!entry.linked && entry.status !== 'invalid'"
                        class="icon-btn sm"
                        type="button"
                        data-tip="关联技能库"
                        aria-label="关联技能库"
                        :disabled="busyEntry(entry.id)"
                        @click="linkAgentEntry(entry)"
                      >
                        <AppIcon name="link" :size="12" />
                      </button>
                      <button
                        v-if="entry.linked"
                        class="icon-btn sm"
                        type="button"
                        data-tip="解除链接"
                        aria-label="解除链接"
                        :disabled="busyEntry(entry.id)"
                        @click="openUnlink(entry)"
                      >
                        <AppIcon name="unlink" :size="12" />
                      </button>
                      <button v-if="!entry.linked" class="btn sm" type="button" data-tip="导入技能库" :disabled="busyEntry(entry.id)" @click="importDirectoryEntry(entry)">
                        <AppIcon name="download" :size="12" /> 导入
                      </button>
                      <button class="icon-btn sm danger-hover" type="button" data-tip="从此 Agent 删除副本" :disabled="busyEntry(entry.id)" @click="deleteAgentEntry(entry)">
                        <AppIcon name="trash" :size="12" />
                      </button>
                    </div>
                  </footer>
                </article>
              </div>
            </div>
          </section>

          <div v-if="viewMode === 'list' && skills.length && !directoryEntries.length" class="ag-list">
            <div class="ag-table" :class="{ 'ag-table-compact': compactListMode }">
              <div class="ag-row ag-row-head">
                <span>#</span>
                <span></span>
                <span>技能</span>
                <span>方式</span>
                <span>关联</span>
                <span>最后同步</span>
                <span>操作</span>
              </div>
              <div
                v-for="(s, i) in skills"
                :key="s.id"
                class="ag-row"
                :class="{ checked: isChecked(s.id) }"
                data-tip="查看技能详情"
                @click="openDetail(s)"
              >
                <span class="ag-idx">{{ i + 1 }}</span>
                <button
                  class="checkbox"
                  :class="{ on: isChecked(s.id) }"
                  type="button"
                  data-tip="选择此技能"
                  @click.stop="toggleCheck(s)"
              aria-label="选择此技能">
                  <AppIcon name="check" :size="10" />
                </button>
                <div class="ag-skill">
                  <div class="skill-ico">{{ s.icon }}</div>
                  <div class="r-main">
                    <div class="r-name">{{ s.name }}<span class="slug">v{{ s.version }}</span></div>
                    <div class="r-desc">{{ s.slug }}</div>
                  </div>
                </div>
                <button
                  class="chip ag-mode-chip"
                  type="button"
                  data-tip="点击切换链接 / 复制"
                  @click.stop="toggleMode(s)"
              aria-label="点击切换链接 / 复制">
                  <AppIcon :name="modeOf(s.id) === 'copy' ? 'copy' : 'link'" :size="11" />
                  {{ modeLabel(s.id) }}
                </button>
                <span class="badge dot ag-status" :class="statusOf(s).cls">{{ statusOf(s).label }}</span>
                <span class="ag-time">{{ s.updated }}</span>
                <div class="ag-row-actions">
                  <button
                    class="icon-btn sm"
                    type="button"
                    data-tip="从该 Agent 目录同步回仓库；旧副本进回收站"
                    @click.stop="importSkill(s)"
              aria-label="导入到仓库（重复时提示覆盖）">
                    <AppIcon name="download" :size="13" />
                  </button>
                  <button
                    class="icon-btn sm"
                    type="button"
                    data-tip="从该 Agent 删除"
                    @click.stop="removeSkill(s)"
              aria-label="从该 Agent 删除">
                    <AppIcon name="trash" :size="13" />
                  </button>
                </div>
              </div>
              <EmptyState
                v-if="!hasSkills"
                class="empty-compact"
                icon="library"
                title="这个 Agent 还没有技能"
                desc="从仓库挑几个技能添加进来，或先点右上角「刷新」重新扫描目录。"
              >
                <button class="btn sm primary empty-action" type="button" @click="openAddSkill">
                  <AppIcon name="plus" :size="12" /> 添加技能
                </button>
              </EmptyState>
            </div>
          </div>

          <div v-else-if="skills.length && !directoryEntries.length" class="ag-cards">
            <div
              v-for="s in skills"
              :key="s.id"
              class="ag-card"
              :class="{ checked: isChecked(s.id) }"
              data-tip="查看技能详情"
              @click="openDetail(s)"
            >
              <div class="ag-card-top">
                <div class="skill-ico">{{ s.icon }}</div>
                <div class="r-main">
                  <div class="r-name">{{ s.name }}<span class="slug">v{{ s.version }}</span></div>
                  <div class="r-desc">{{ s.slug }}</div>
                </div>
                <button
                  class="checkbox"
                  :class="{ on: isChecked(s.id) }"
                  type="button"
                  data-tip="选择此技能"
                  @click.stop="toggleCheck(s)"
              aria-label="选择此技能">
                  <AppIcon name="check" :size="10" />
                </button>
              </div>
              <div class="ag-card-foot">
                <button class="chip ag-mode-chip" type="button" @click.stop="toggleMode(s)">
                  <AppIcon :name="modeOf(s.id) === 'copy' ? 'copy' : 'link'" :size="11" />
                  {{ modeLabel(s.id) }}
                </button>
                <span class="badge dot" :class="statusOf(s).cls">{{ statusOf(s).label }}</span>
                <span class="ag-time">{{ s.updated }}</span>
                <button
                  class="icon-btn sm"
                  type="button"
                  data-tip="从该 Agent 目录同步回仓库；旧副本进回收站"
                  @click.stop="importSkill(s)"
              aria-label="导入到仓库（重复时提示覆盖）">
                  <AppIcon name="download" :size="12" />
                </button>
                <button
                  class="icon-btn sm"
                  type="button"
                  data-tip="从该 Agent 删除"
                  @click.stop="removeSkill(s)"
              aria-label="从该 Agent 删除">
                  <AppIcon name="trash" :size="12" />
                </button>
              </div>
            </div>
          </div>

          <EmptyState
            v-else-if="!hasSkills"
            class="empty-compact"
            icon="library"
            title="这个 Agent 还没有技能"
            desc="从仓库挑几个技能添加进来，或先点右上角「刷新」重新扫描目录。"
          >
            <button class="btn sm primary empty-action" type="button" @click="openAddSkill">
              <AppIcon name="plus" :size="12" /> 添加技能
            </button>
          </EmptyState>

        </section>
      </div>

      <div v-if="selectedCount" class="bulkbar">
        <span>已选 {{ selectedCount }} 个技能</span>
        <button class="btn sm" type="button" @click="batchImport">
          <AppIcon name="download" :size="12" /> 批量导入
        </button>
        <button class="icon-btn sm" type="button" data-tip="清空选择" @click="checkNone" aria-label="清空选择">
          <AppIcon name="x" :size="12" />
        </button>
      </div>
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

.ag-item.idle {
  opacity: 0.55;
}

.ag-item.idle:hover {
  opacity: 0.78;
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

.ag-skill-toolbar {
  padding: 8px 12px 10px;
}

.ag-skill-toolbar::after {
  left: 12px;
  right: 12px;
}

.ag-toolbar-row {
  flex-wrap: nowrap;
  gap: 6px;
}

.ag-select-all {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
  padding: 0 2px;
  border: 0;
  background: transparent;
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
  cursor: pointer;
}

.ag-select-all:hover {
  color: var(--text);
}

.ag-select-all .checkbox {
  pointer-events: none;
}

.checkbox.partial {
  border-color: var(--accent);
  background: color-mix(in oklab, var(--accent) 28%, var(--panel));
}

.checkbox.partial::after {
  content: "";
  width: 6px;
  height: 2px;
  border-radius: 1px;
  background: var(--accent);
}

.ag-skill-search {
  flex: 1 1 180px;
  width: auto;
  min-width: 100px;
  max-width: 300px;
}

.ag-skill-total {
  flex: none;
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
}

.ag-toolbar-action {
  flex: none;
  gap: 4px;
}

.ag-toolbar-label {
  white-space: nowrap;
}

.ag-sort-wrap,
.ag-filter-wrap {
  position: relative;
  flex: none;
}

.ag-filter-btn {
  gap: 5px;
}

.ag-filter-btn.active {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}

.ag-filter-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 40;
  width: 176px;
  padding: 5px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: var(--shadow-md);
}

.ag-filter-group {
  padding: 6px 8px 3px;
  color: var(--text-4);
  font-size: 9.5px;
  letter-spacing: 0.04em;
}

.ag-filter-menu button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-2);
  font-size: 11px;
  text-align: left;
}

.ag-filter-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

.ag-filter-menu button.active {
  color: var(--accent);
  background: var(--accent-soft);
}

.ag-filter-menu .ag-filter-clear {
  margin-top: 4px;
  border-top: 1px solid var(--border-soft);
  border-radius: 0 0 5px 5px;
  color: var(--text-3);
}

.ag-filter-count {
  display: inline-grid;
  min-width: 15px;
  height: 15px;
  place-items: center;
  padding: 0 3px;
  border-radius: 99px;
  background: var(--accent);
  color: var(--accent-fg);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
}

.ag-sort-btn {
  display: none;
}

.ag-sort-dir {
  flex: none;
}

.ag-import-btn {
  flex: none;
  position: relative;
}

.ag-import-count {
  display: inline-grid;
  min-width: 15px;
  height: 15px;
  place-items: center;
  padding: 0 3px;
  border-radius: 99px;
  background: rgba(255, 255, 255, .24);
  font-size: 9px;
  line-height: 1;
}

.ag-sort-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 40;
  min-width: 116px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: var(--shadow-md);
}

.ag-sort-menu button {
  display: block;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-2);
  font-size: 11px;
  text-align: left;
}

.ag-sort-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

.ag-sort-menu button.active {
  background: color-mix(in oklab, var(--accent) 12%, transparent);
  color: var(--accent);
}

.ag-skill-toolbar.is-compact .ag-skill-total,
.ag-skill-toolbar.is-compact .sel-count,
.ag-skill-toolbar.is-compact .ag-toolbar-label {
  display: none;
}

.ag-skill-toolbar.is-compact .ag-toolbar-action {
  width: 26px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-sort-btn {
  display: inline-flex;
  width: 26px;
  padding: 0;
}

.ag-skill-toolbar.is-compact .ag-sort-dir {
  width: 26px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-import-btn {
  width: 28px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-filter-btn {
  position: relative;
  width: 28px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-filter-count {
  position: absolute;
  top: -4px;
  right: -4px;
}

.ag-skill-toolbar.is-compact .ag-import-count {
  position: absolute;
  top: -4px;
  right: -4px;
  background: var(--accent);
  color: var(--accent-fg);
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
.ag-unmanaged-list {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.ag-scan-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  align-content: start;
  gap: 10px;
  padding: 11px;
}

.ag-scan-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  border: 1px solid color-mix(in oklab, var(--border) 82%, transparent);
  border-radius: 10px;
  background:
    linear-gradient(155deg,
      color-mix(in oklab, var(--panel) 92%, #fff),
      color-mix(in oklab, var(--panel-2) 72%, transparent));
  box-shadow:
    0 6px 18px -14px rgba(16, 18, 22, .55),
    inset 0 1px 0 rgba(255, 255, 255, .8);
  cursor: pointer;
  transition:
    transform var(--dur) var(--ease),
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease);
}

.ag-scan-card::before {
  content: "";
  position: absolute;
  inset: 0 0 auto;
  height: 1px;
  background: linear-gradient(90deg, transparent, color-mix(in oklab, var(--accent) 32%, transparent), transparent);
  opacity: .55;
}

.ag-scan-card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in oklab, var(--accent) 26%, var(--border));
  box-shadow:
    0 14px 28px -18px rgba(16, 18, 22, .58),
    0 4px 10px -8px rgba(16, 18, 22, .28),
    inset 0 1px 0 rgba(255, 255, 255, .9);
}

.ag-scan-card.checked {
  border-color: color-mix(in oklab, var(--accent) 42%, var(--border));
  background:
    linear-gradient(155deg,
      color-mix(in oklab, var(--accent) 8%, var(--panel)),
      color-mix(in oklab, var(--accent) 4%, var(--panel-2)));
}

.ag-scan-card.disabled { opacity: .7; }
.ag-scan-card.busy { pointer-events: none; opacity: .55; }

.ag-scan-card-top {
  position: relative;
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  padding: 9px 34px 6px 10px;
}

.ag-scan-card-top .skill-ico { flex: none; }

.ag-scan-card-top .checkbox {
  position: absolute;
  top: 8px;
  right: 8px;
}

.ag-scan-title-row {
  margin: 0 8px 8px;
  padding: 7px 9px 7px 10px;
  overflow: hidden;
  border-left: 2px solid color-mix(in oklab, var(--accent) 62%, transparent);
  border-radius: 0 7px 7px 0;
  background: linear-gradient(90deg,
    color-mix(in oklab, var(--accent) 9%, transparent),
    transparent 82%);
}

.ag-scan-title-row .r-name {
  overflow: hidden;
  color: var(--text);
  font-size: 13px;
  font-weight: 700;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-scan-path {
  margin-top: 0;
  color: var(--text-4);
  font-size: 9px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-scan-state {
  flex: none;
  margin-left: auto;
  height: 17px;
  font-size: 9px;
}

.ag-disabled-badge {
  height: 16px;
  margin-left: 4px;
  padding: 0 5px;
  font-size: 8.5px;
  vertical-align: middle;
}

.ag-scan-card-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 0 10px 10px;
}

.ag-scan-detail {
  display: -webkit-box;
  overflow: hidden;
  margin: 0;
  color: var(--text-3);
  font-size: 10.5px;
  line-height: 1.55;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.ag-scan-card-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.ag-scan-size {
  margin-left: auto;
  color: var(--text-4);
  font-family: var(--mono);
  font-size: 9px;
}

.ag-scan-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 7px 9px;
  border-top: 1px solid color-mix(in oklab, var(--border-soft) 70%, transparent);
  background: color-mix(in oklab, var(--panel-2) 68%, transparent);
}

.ag-scan-mode { flex: none; color: var(--text-4); font-size: 9.5px; }
.ag-skill-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.ag-entry-actions { display: flex; align-items: center; gap: 4px; }
/* 启用开关固定在删除按钮左侧，其余操作保持原顺序。 */
.ag-entry-actions .skill-switch { order: 10; }
.ag-entry-actions .danger-hover { order: 20; }

.ag-compact-list .ag-unmanaged-cols {
  display: none;
}

.ag-compact-list .ag-unmanaged-row {
  grid-template-columns: 18px minmax(0, 1fr) auto;
  grid-template-areas:
    "check main actions"
    "check meta actions";
  min-width: 0;
  gap: 4px 10px;
  padding: 9px 12px;
}

.ag-compact-list .ag-unmanaged-row > .checkbox {
  grid-area: check;
  align-self: start;
  margin-top: 3px;
}

.ag-compact-list .ag-unmanaged-idx {
  display: none;
}

.ag-compact-list .ag-unmanaged-row > .ag-skill {
  grid-area: main;
  min-width: 0;
}

.ag-compact-list .ag-unmanaged-row > .ag-skill-meta {
  grid-area: meta;
}

.ag-compact-list .ag-unmanaged-row > .ag-entry-actions {
  grid-area: actions;
  align-self: center;
}

.ag-compact-list .ag-skill .r-desc {
  display: none;
}

.ag-compact-list .ag-import-label {
  display: none;
}

.ag-compact-list .ag-entry-actions .btn.sm {
  padding: 0 7px;
}

.skill-switch {
  position: relative;
  flex: none;
  width: 30px;
  height: 17px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: 99px;
  background: var(--panel-2);
  cursor: pointer;
  transition: background var(--dur) var(--ease), border-color var(--dur) var(--ease);
}

.skill-switch span {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 11px;
  height: 11px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(16, 18, 22, .25);
  transition: transform var(--dur) var(--ease);
}

.skill-switch.on {
  border-color: var(--accent);
  background: var(--accent);
}

.skill-switch.on span {
  transform: translateX(13px);
}

.skill-switch:disabled {
  opacity: .45;
  cursor: default;
}

.ag-unmanaged-row {
  display: grid;
  grid-template-columns: 18px 26px minmax(260px, 1fr) auto auto;
  align-items: center;
  gap: 10px;
  min-width: 870px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--border);
  transition: background var(--dur) var(--ease);
}
.ag-unmanaged-row:last-child { border-bottom: 0; }
.ag-unmanaged-row.checked { background: var(--row-selected); }
.ag-unmanaged-row:hover { background: color-mix(in oklab, var(--panel-2) 72%, transparent); }
.ag-unmanaged-row.disabled { opacity: .62; }
.ag-unmanaged-idx {
  font-size: 10px;
  color: var(--text-4);
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.ag-unmanaged-row .r-desc { max-width: 520px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ag-unmanaged-row .badge { white-space: nowrap; }


/* 窄窗：把次要操作收进更多菜单，Agent 选择改为横向条，技能列表占满剩余高度。 */
.ag-more {
  position: relative;
  display: none;
}

.ag-more-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 60;
  min-width: 154px;
  padding: 5px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel);
  box-shadow:
    0 16px 36px -16px rgba(16, 18, 22, .35),
    0 4px 10px -6px rgba(16, 18, 22, .2);
  display: grid;
  gap: 2px;
}

.ag-more-menu button {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  height: 28px;
  padding: 0 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-2);
  font: inherit;
  font-size: 11px;
  text-align: left;
  cursor: pointer;
}

.ag-more-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

@media (max-width: 600px) {
  .ag-skill-total {
    display: none;
  }

  .ag-skill-toolbar .lib-row-2 {
    gap: 5px;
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

  .ag-head {
    position: relative;
    z-index: 20;
  }

  .ag-more {
    display: block;
  }

  .ag-list {
    min-height: 0;
    overscroll-behavior: contain;
    scrollbar-gutter: stable;
  }
}
.ag-actions-compact .ag-action-label {
  display: none;
}

.ag-actions-compact .ag-add-skill,
.ag-actions-compact .ag-wide-action,
.ag-actions-compact .ag-bulk-action {
  min-width: 28px;
  justify-content: center;
  padding-left: 7px;
  padding-right: 7px;
}

@media (max-width: 960px) {
  .ag-actions .ag-action-label {
    display: none;
  }

  .ag-actions .ag-add-skill,
  .ag-actions .ag-wide-action,
  .ag-actions .ag-bulk-action {
    min-width: 28px;
    justify-content: center;
    padding-left: 7px;
    padding-right: 7px;
  }
}

.ag-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.ag-title-line h2 {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-edit-btn {
  flex: none;
  width: 22px;
  height: 22px;
}

.agent-booting {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-3);
  font-size: 11.5px;
}
</style>
