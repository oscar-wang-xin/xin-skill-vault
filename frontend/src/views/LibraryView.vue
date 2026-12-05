<script setup lang="ts">
/**
 * 技能库：仓库、发现与组合三个页签，支持搜索、筛选、批量操作与导出。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import {
  beginBatchProgress,
  finishBatchProgress,
  updateBatchProgress,
  withBatchProgress,
} from "@/lib/batch-progress";

import { findingSlug } from "@/lib/finding";
import type { FindingRow } from "@/lib/sample-data";
import type { Skill, SkillGroup } from "@/lib/types";
import { tagOf } from "@/lib/tags";
import { translateText } from "@/lib/i18n";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import EmptyState from "@/components/EmptyState.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import CompareModal from "@/components/CompareModal.vue";
import LibraryIgnoreModal from "@/components/library/LibraryIgnoreModal.vue";
import LibraryGroupEditor, { type GroupDraft } from "@/components/library/LibraryGroupEditor.vue";
import GroupDetailModal from "@/components/library/GroupDetailModal.vue";
import GroupSkillPicker from "@/components/library/GroupSkillPicker.vue";
import URLInstallModal, { type URLInstallStatus } from "@/components/library/URLInstallModal.vue";
import SkillAgentMatrix from "@/components/library/SkillAgentMatrix.vue";
import LibraryBulkBar from "@/components/library/LibraryBulkBar.vue";
import { VAULT_ROOT } from "@/lib/paths";
import { openPath, pickArchive, serviceErrorText } from "@/services/vault";

const ui = useUiStore();
const vault = useVault();
const route = useRoute();
vault.seedSampleData();

type LibTab = "mine" | "favorites" | "scan" | "groups";
type RepoFilter = "all" | "distributed" | "none" | "update" | "disabled" | "favorite";
type SortBy = "name" | "updated" | "source" | "agents";
type SortDir = "asc" | "desc";
type ViewMode = "list" | "grid";
type ScanFilter = "all" | "new" | "changed" | "ignored";

/** 唯一数据源：市场安装、分发结果都写在这里 */
const skills = vault.skills;
const findingsSource = ref<FindingRow[]>([]);
const groups = computed(() => vault.groups);
const scanning = ref(false);
const scanPending = ref(false);
const scanState = ref({ lastScan: "", targets: 0, same: 0, duration: 0, errors: 0 });
const compareTarget = ref<{ finding: FindingRow; agentName: string; agentPath: string } | null>(null);
const agents = computed(() => vault.agents);

/** 有更新只看真实 latest 字段，不用示例 ID。 */
const hasUpdate = (s: Skill) => Boolean(s.latest && s.version && s.latest !== s.version);

const SOURCE_LABEL: Record<string, string> = {
  market: "市场",
  scan: "本地扫描",
  github: "GitHub",
  url: "链接",
  zip: "压缩包",
  ai: "自建",
  new: "导入",
  dir: "目录",
};

const BOOT_AT = new Date();

/* ---------------- 通用 ---------------- */
const agentOf = (id: string) => agents.value.find((a) => a.id === id);
const agentName = (id: string) => agentOf(id)?.name ?? id;
const agentPath = (id: string) => agentOf(id)?.path ?? "";

/** 扫描结果可能是绝对路径，也可能只是相对 Agent 目录的路径。 */
const findingPath = (finding: FindingRow) => {
  const raw = (finding.path || "").trim();
  if (!raw) return agentPath(finding.agent);
  if (/^[a-zA-Z]:[\\/]/.test(raw) || raw.startsWith("\\\\") || raw.startsWith("/") || raw.startsWith("~")) {
    return raw;
  }
  const relative = raw.replace(/^skills[\\/]/i, "");
  const base = agentPath(finding.agent).replace(/[\\/]+$/, "");
  return base ? `${base}/${relative}` : relative;
};

/** 只渲染真实存在的 Agent；图标、emoji、字母缩写由 AgentGlyph 统一回退。 */
const dots = (ids: string[] = [], size = 18) =>
  ids
    .filter((id) => agentOf(id))
    .map((id) => {
      const a = agentOf(id);
      return {
        id,
        icon: a?.icon ?? "",
        short: a?.short ?? "",
        name: a?.name ?? id,
        color: a?.color ?? "#94a3b8",
        size,
      };
    });

const toggleAgent = async (s: Skill, agentId: string) => {
  if (!s.enabled) {
    ui.toast("技能已停用，先启用再分发", "warn");
    return;
  }
  if (s.agents.includes(agentId)) {
    await removeAgent(s, agentId);
    return;
  }
  const result = await vault.distributeToAgents([s.id], [agentId], vault.distributeMode);
  if (!result) {
    ui.toast(`分发失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  if (result.errors?.length) {
    ui.toast(`分发失败：${result.errors[0]?.message ?? "未知错误"}`, "warn");
    return;
  }
  ui.toast(`已分发到 ${agentName(agentId)}`, "ok");
};

const removeAgent = async (s: Skill, agentId: string) => {
  const result = await vault.removeFromAgent([s.id], agentId);
  if (!result) {
    ui.toast(`移除失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(`移除失败：${errors[0]?.message ?? "未知错误"}`, "warn");
    return;
  }
  ui.toast(`已从 ${agentOf(agentId)?.name ?? agentId} 移除 ${s.name}`, "ok");
};

const sourceLabel = (src: string) => SOURCE_LABEL[src] || src;
const sourceCls = (src: string) => (src === "market" || src === "ai" ? "accent" : "outline");

/** 目录名是主名称；SKILL.md 里的 name 作为后面的名称标签。 */
const folderName = (s: Skill) => s.slug || s.name;
const skillName = (s: Skill) => s.name || s.slug;
const showSkillNameTag = (s: Skill) => !!s.name && s.name !== folderName(s);

/** statusChips() */
const statusBadges = (s: Skill) => {
  const out: { cls: string; label: string; update?: boolean }[] = [];
  if (!s.enabled) out.push({ cls: "", label: "禁用" });
  if (hasUpdate(s)) out.push({ cls: "warn", label: "有更新", update: true });
  if (!out.length) out.push({ cls: "success dot", label: "启用" });
  return out;
};

/** absDate()：列表与卡片统一显示绝对日期，不显示时分秒 */
const absDate = (s: Skill) => {
  const d = new Date(BOOT_AT.getTime() - (s.updatedAt || 0) * 3600000);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
};

/* ---------------- 页签 ---------------- */
const skillTab = ref<LibTab>("mine");
/** 收藏页签和技能库共用同一份列表，只固定筛选条件。 */
const isVaultTab = computed(() => skillTab.value === "mine" || skillTab.value === "favorites");

watch(skillTab, (tab) => {
  if (tab !== "scan") compareTarget.value = null;
  if (tab === "favorites") {
    filter.value = "favorite";
    libChecked.value.clear();
  } else if (tab === "mine" && filter.value === "favorite") {
    filter.value = "all";
  }
});

/* ---------------- 仓库 ---------------- */
const filter = ref<RepoFilter>("all");
const query = ref("");
const tagFilter = ref("all");
const sortBy = ref<SortBy>("updated");
const sortDir = ref<SortDir>("desc");
const viewMode = ref<ViewMode>("list");
const libChecked = ref<Set<string>>(new Set());
const refreshing = ref(false);
const marketUpdates = ref<MarketUpdate[]>([]);
const updatingSkillId = ref("");
const checkingUpdates = ref(false);
let updateCheckSeq = 0;

const urlInstallOpen = ref(false);
const urlInput = ref("");
const urlInstalling = ref(false);
const urlStatus = ref<URLInstallStatus | null>(null);
const urlInstallTitle = computed(() =>
  urlInstalling.value
    ? "正在安装 Skill…"
    : urlStatus.value?.kind === "error"
      ? "上次安装失败，点击查看原因"
      : "从 Skill 网址安装",
);

const updateFor = (skill: Skill) =>
  marketUpdates.value.find((item) => item.skill.id === skill.id || item.skill.slug === skill.slug);

/** 从市场安装成功后的链接进入时，用 slug 预填搜索。 */
const applyRouteQuery = () => {
  const raw = route.query.q;
  const q = Array.isArray(raw) ? raw[0] : raw;
  if (typeof q !== "string" || !q.trim()) return;
  skillTab.value = "mine";
  filter.value = "all";
  query.value = q.trim();
};

const nAll = computed(() => skills.length);
const nDist = computed(() => skills.filter((x) => (x.agents || []).length > 0).length);
const nUpdate = computed(() => skills.filter((x) => hasUpdate(x)).length);
const nDisabled = computed(() => skills.filter((x) => !x.enabled).length);
const nFavorite = computed(() => skills.filter((x) => x.favorite).length);

const detectedAgents = computed(() => agents.value.filter((a) => a.detected).length);

const repoFilters = computed<{ id: RepoFilter; label: string; n: number }[]>(() => [
  { id: "all", label: "全部", n: nAll.value },
  { id: "distributed", label: "已分发", n: nDist.value },
  { id: "none", label: "未分发", n: nAll.value - nDist.value },
  { id: "update", label: "有更新", n: nUpdate.value },
  { id: "disabled", label: "已禁用", n: nDisabled.value },
  { id: "favorite", label: "已收藏", n: nFavorite.value },
]);

const tagOptions = computed(() => {
  const set = new Set<string>();
  for (const skill of skills) for (const tag of skill.tags) set.add(tag);
  return [...set].sort((a, b) => a.localeCompare(b, "zh-Hans-CN"));
});

/** filteredSkills()：收藏页签是收藏列表的子集，状态筛选只在技能库页签生效。 */
const visibleSkills = computed(() => {
  let list = skillTab.value === "favorites" ? skills.filter((s) => s.favorite) : skills.slice();
  if (skillTab.value === "mine") {
    if (filter.value === "distributed") list = list.filter((s) => s.agents.length > 0);
    if (filter.value === "none") list = list.filter((s) => s.agents.length === 0);
    if (filter.value === "update") list = list.filter((s) => hasUpdate(s));
    if (filter.value === "favorite") list = list.filter((s) => s.favorite);
    if (filter.value === "disabled") list = list.filter((s) => !s.enabled);
  }
  if (tagFilter.value !== "all") list = list.filter((s) => s.tags.includes(tagFilter.value));

  const q = query.value.trim().toLowerCase();
  if (q) {
    list = list.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.slug.includes(q) ||
        s.desc.includes(q) ||
        s.tags.some((t: string) => t.includes(q)),
    );
  }

  const dir = sortDir.value === "desc" ? -1 : 1;
  const by = sortBy.value;
  const rank: Record<string, number> = { market: 0, scan: 1, github: 2, url: 3, zip: 4, ai: 5 };

  list.sort((a, b) => {
    let r = 0;
    if (by === "name") r = folderName(a).localeCompare(folderName(b), "zh-Hans-CN");
    else if (by === "updated") r = (b.updatedAt ?? 9999) - (a.updatedAt ?? 9999);
    else if (by === "source") r = (rank[a.source] ?? 9) - (rank[b.source] ?? 9);
    else if (by === "agents") r = a.agents.length - b.agents.length;
    if (r === 0) r = folderName(a).localeCompare(folderName(b), "zh-Hans-CN");
    return r * dir;
  });

  return list;
});

const pageLimit = ref(200);
const displayedSkills = computed(() => visibleSkills.value.slice(0, pageLimit.value));
const remainingSkills = computed(() => Math.max(0, visibleSkills.value.length - displayedSkills.value.length));
watch([filter, tagFilter, query, viewMode], () => { pageLimit.value = 200; });

const isChecked = (id: string) => libChecked.value.has(id);
const checkedCount = computed(() => checkedSkills.value.length);
const checkedSkills = computed(() => skills.filter((s) => libChecked.value.has(s.id)));
const distributableChecked = computed(() => checkedSkills.value.filter((s) => s.enabled));
const distributableCheckedCount = computed(() => distributableChecked.value.length);
const activeSkillId = computed<string>(() => ui.drawerSkill?.id ?? "");

watch(
  () => skills.map((s) => s.id).join("|"),
  () => {
    const ids = new Set(skills.map((s) => s.id));
    const next = new Set([...libChecked.value].filter((id) => ids.has(id)));
    if (next.size !== libChecked.value.size) libChecked.value = next;
  },
);

const toggleCheck = (id: string) => {
  if (libChecked.value.has(id)) libChecked.value.delete(id);
  else libChecked.value.add(id);
};
/** lib-all：把当前筛选结果并入已选 */
const selectAll = () => {
  visibleSkills.value.forEach((s) => libChecked.value.add(s.id));
};
const selectNone = () => libChecked.value.clear();

const toggleSortDir = () => {
  sortDir.value = sortDir.value === "asc" ? "desc" : "asc";
};

const openRepo = async () => {
  const opened = await openPath("skills");
  ui.toast(opened ? "已在资源管理器中打开技能目录" : "无法打开技能目录", opened ? "ok" : "warn");
};
const distributeSelected = () => {
  if (!distributableCheckedCount.value) {
    ui.toast("选中的技能都已被禁用，先启用再分发", "warn");
    return;
  }
  if (distributableCheckedCount.value < checkedCount.value) {
    ui.toast("已跳过禁用技能", "info");
  }
  ui.openDistribute(distributableChecked.value);
};

/** 把选中的技能打包成 zip：每个技能一个 <slug>/SKILL.md，外加 bundle.json */
/** 工具栏分三档：只折叠该折的，能用一行就一行 */
type Tier = 0 | 1 | 2;
const tier = ref<Tier>(0);
const filterOpen = ref(false);
const searchOpen = ref(false);
const rowsEl = ref<HTMLElement | null>(null);
const searchEl = ref<HTMLInputElement | null>(null);
let ro: ResizeObserver | null = null;

/**
 * 0 = 两行全展开（>= 1180）
 * 1 = 一行：搜索 + 筛选菜单 + 全部分发动作（>= 720）
 * 2 = 一行：搜索图标 + 筛选菜单 + 已选 + 分发 + 更多菜单（< 720）
 */
const rowsW = ref(0);
/** 档 2 里还放得下两个 28px 图标时，把导入/刷新也露出来 */
const compactRoom = computed(() => rowsW.value >= 300);

/** 技能页面宽度低于 800px 时强制卡片视图，避免列表列被挤扁。 */
const autoGrid = computed(() => rowsW.value > 0 && rowsW.value < 800);
const effectiveViewMode = computed<ViewMode>(() => (autoGrid.value ? "grid" : viewMode.value));

const syncTier = (width: number) => {
  rowsW.value = width;
  const next: Tier = width >= 1180 ? 0 : width >= 720 ? 1 : 2;
  if (next === tier.value) return;
  tier.value = next;
  filterOpen.value = false;
  searchOpen.value = false;
};

/** 当前筛选的显示名，窄窗按钮上直接用 */
const filterLabel = computed(() => repoFilters.value.find((f) => f.id === filter.value)?.label ?? "全部");

const toggleFilter = () => {
  filterOpen.value = !filterOpen.value;
};
const pickFilter = (id: string) => {
  filter.value = id as never;
  filterOpen.value = false;
};
const openRow = (e: Event, skill: Skill) => {
  // 先让行自己拿到焦点：抽屉关闭时焦点陷阱才知道该还给谁
  (e.currentTarget as HTMLElement | null)?.focus();
  ui.openSkill(skill, displayedSkills.value);
};

const openSearch = async () => {
  searchOpen.value = true;
  await nextTick();
  searchEl.value?.focus();
};

/** 收起搜索时把条件一起清掉：否则列表会莫名其妙变空，而输入框已经不见了 */
const closeSearch = () => {
  searchOpen.value = false;
  query.value = "";
};

/** `/` 或 Ctrl/⌘+F 直接聚焦搜索 */
const onSearchKey = (e: KeyboardEvent) => {
  const el = e.target as HTMLElement | null;
  const typing =
    !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
  const slash = e.key === "/" && !typing && !e.ctrlKey && !e.metaKey && !e.altKey;
  const find = (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "f";
  if (!slash && !find) return;
  if (!isVaultTab.value) return;
  e.preventDefault();
  if (tier.value === 2) openSearch();
  else {
    // 宽档有常驻输入框，直接聚焦
    const input = rowsEl.value?.querySelector<HTMLInputElement>(".lib-search input");
    input?.focus();
  }
};

/** 点菜单外部关闭 */
const onDocClick = (e: MouseEvent) => {
  const el = e.target as HTMLElement;
  if (el.closest(".pop-wrap")) return;
  filterOpen.value = false;
};

onMounted(() => {
  applyRouteQuery();
  if (!vault.backendLoaded) void vault.refreshFromBackend();
  document.addEventListener("click", onDocClick);
  window.addEventListener("keydown", onSearchKey);
});

watch(rowsEl, (el) => {
  ro?.disconnect();
  ro = null;
  if (!el) return;
  syncTier(el.clientWidth);
  // 与初始值保持同一测量基准：contentRect 已扣掉内边距，会偏小 40px。
  ro = new ResizeObserver(() => {
    const w = el.clientWidth;
    if (w > 0) syncTier(w);
  });
  ro.observe(el);
});

watch(() => route.query.q, applyRouteQuery);

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onSearchKey);
  ro?.disconnect();
  document.removeEventListener("click", onDocClick);
});

const exportSelected = async () => {
  if (!checkedCount.value) {
    ui.toast("先选择要导出的技能", "warn");
    return;
  }
  const result = await withBatchProgress(
    "导出选中技能",
    () => vault.exportSkills({ skillIds: checkedSkills.value.map((s) => s.id) }),
    0,
    "正在打包技能…",
  );
  if (!result) {
    ui.toast("浏览器预览无法导出技能，请在桌面端使用", "info");
    return;
  }
  if (result.canceled) return;
  ui.toast(`已导出 ${checkedSkills.value.length} 个技能：${result.path}`, "ok");
};

const openURLInstall = () => {
  urlInstallOpen.value = true;
};

const installFromURL = async () => {
  const url = urlInput.value.trim();
  if (!url || urlInstalling.value) return;
  if (!/^https?:\/\//i.test(url)) {
    urlStatus.value = { kind: "error", text: "请输入以 http:// 或 https:// 开头的 Skill 网址" };
    return;
  }
  urlInstalling.value = true;
  urlStatus.value = null;
  try {
    const result = await vault.installMarket({
      url,
      slug: "",
      name: "",
      version: "",
      sourceUrl: url,
      update: false,
    });
    if (!result) {
      urlStatus.value = {
        kind: "error",
        text: serviceErrorText("安装失败，请检查网址、网络或日志"),
      };
      return;
    }
    urlStatus.value = {
      kind: "success",
      text: `已安装 ${result.name || result.slug}，已加入技能库；可清除或修改网址后继续安装。`,
    };
  } finally {
    urlInstalling.value = false;
  }
};

watch(urlInput, () => {
  if (urlStatus.value?.kind === "error") urlStatus.value = null;
});

const importSkills = async () => {
  const path = await pickArchive();
  if (path === null) {
    ui.toast("浏览器预览无法打开本地文件选择器", "info");
    return;
  }
  if (!path) return;
  const result = await vault.importArchive(path);
  if (!result) {
    ui.toast(`导入失败：${serviceErrorText("压缩包无效、技能已存在或后端不可用")}`, "warn");
    return;
  }
  ui.toast(`已加入技能库：${result.slug} · ${result.files} 个文件`, "ok");
};
const refresh = async () => {
  if (refreshing.value) return;
  refreshing.value = true;
  try {
    await vault.refreshFromBackend(true);
    await checkSkillUpdates(true);
    ui.toast(
      `已扫描本机：${detectedAgents.value} 个 Agent · ${nAll.value} 个技能 · ${nUpdate.value ? `${nUpdate.value} 个有更新` : "已经最新版"}`,
    );
  } finally {
    refreshing.value = false;
  }
};

/** 首次打开和手动刷新时，检查技能库中可在市场找到的新版本。 */
const checkSkillUpdates = async (refreshMarket = false) => {
  if (!skills.length) return;
  const seq = ++updateCheckSeq;
  checkingUpdates.value = true;
  try {
    const updates = await loadMarketUpdates(skills, refreshMarket);
    if (seq !== updateCheckSeq) return;
    marketUpdates.value = updates;
    const bySlug = new Map(updates.map((entry) => [entry.skill.slug, entry.item.version]));
    for (const skill of skills) {
      const latest = bySlug.get(skill.slug);
      if (latest) skill.latest = latest;
      else if (skill.latest) delete skill.latest;
    }
  } finally {
    if (seq === updateCheckSeq) checkingUpdates.value = false;
  }
};

const applySkillUpdate = async (skill: Skill) => {
  if (updatingSkillId.value) return;
  const entry = updateFor(skill);
  if (!entry) return;
  updatingSkillId.value = skill.id;
  try {
    const ok = await vault.updateMarketItem(entry.item);
    if (!ok) {
      ui.toast(`更新失败：${skill.name}`, "warn");
      return;
    }
    marketUpdates.value = marketUpdates.value.filter((item) => item.skill.slug !== skill.slug);
    const current = skills.find((item) => item.slug === skill.slug);
    if (current) delete current.latest;
    ui.toast(`已更新 ${skill.name}`, "ok");
  } finally {
    updatingSkillId.value = "";
  }
};

watch(
  () => vault.backendLoaded,
  (ready) => {
    if (ready) void checkSkillUpdates();
  },
  { immediate: true },
);

/** 收藏切换：卡片、列表和收藏页签共用。 */
const toggleFavorite = async (s: Skill) => {
  const next = !s.favorite;
  const ok = await vault.setSkillFavorite(s.id, next);
  if (!ok) {
    ui.toast(`操作失败：${serviceErrorText("无法保存收藏状态")}`, "warn");
    return;
  }
  ui.toast(next ? `已收藏 ${s.name}` : `已取消收藏 ${s.name}`, next ? "ok" : "info");
};

const toggleSkill = async (s: Skill) => {
  if (s.enabled) {
    const ok = await confirmAction(
      `停用「${s.name}」会把技能目录移到 .disabled/，并解除它在 Agent / 项目中的分发。继续？`,
      { title: "停用技能", confirmText: "停用", tone: "danger" },
    );
    if (!ok) return;
  }
  const next = !s.enabled;
  const saved = await vault.saveSkillEnabled(s.id, next);
  if (!saved) {
    ui.toast(`操作失败：${serviceErrorText("无法保存技能状态")}`, "warn");
    return;
  }
  ui.toast(next ? `已启用 ${s.name}` : `已停用 ${s.name}，目录已移到 .disabled/`, next ? "ok" : "info");
};

const deleteSkillFromVault = async (s: Skill) => {
  if (!(await confirmAction(`删除「${s.name}」？技能会移到回收站，并解除所有分发。`, {
    title: "删除技能",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  const result = await vault.deleteSkill(s.id);
  if (!result) {
    ui.toast(`删除失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(`删除失败：${errors[0]?.message ?? "技能仍被占用"}`, "warn");
    return;
  }
  ui.toast(`已删除 ${s.name}（可在回收站恢复）`, "ok");
};

const bulkSetEnabled = async (enabled: boolean) => {
  if (!checkedCount.value) return;
  if (!enabled && !(await confirmAction(`停用选中的 ${checkedCount.value} 个技能？目录会移到 .disabled/，并解除分发。`, {
    title: "批量停用技能",
    confirmText: "停用",
    tone: "danger",
  }))) return;
  const result = await withBatchProgress(
    enabled ? "批量启用技能" : "批量停用技能",
    () => vault.setSkillsEnabled(checkedSkills.value.map((s) => s.id), enabled),
    0,
    "正在更新技能状态…",
  );
  if (!result) {
    ui.toast(`批量操作失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(`已处理 ${result.removed ?? 0} 个，${errors.length} 个失败：${errors[0]?.message ?? "未知错误"}`, "warn");
  } else {
    ui.toast(`已${enabled ? "启用" : "停用"} ${result.removed ?? 0} 个技能`, "ok");
  }
  selectNone();
};

const bulkDelete = async () => {
  if (!checkedCount.value) return;
  if (!(await confirmAction(`删除选中的 ${checkedCount.value} 个技能？技能会移到回收站，并解除所有分发。`, {
    title: "批量删除技能",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  const result = await withBatchProgress(
    "批量删除技能",
    () => vault.deleteSkills(checkedSkills.value.map((s) => s.id)),
    0,
    "正在移动到回收站…",
  );
  if (!result) {
    ui.toast(`批量删除失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(`已删除 ${result.removed ?? 0} 个，${errors.length} 个失败：${errors[0]?.message ?? "未知错误"}`, "warn");
  } else {
    ui.toast(`已删除 ${result.removed ?? 0} 个技能`, "ok");
  }
  selectNone();
};

const bulkTag = async () => {
  if (!checkedCount.value) return;
  const raw = await promptAction({
    title: "批量设置标签",
    message: `给已选 ${checkedCount.value} 个技能设置标签`,
    label: "标签",
    placeholder: "多个标签用逗号分隔",
    maxLength: 200,
  });
  if (raw === null) return;
  const tags = raw.split(/[,，]/).map((t) => t.trim()).filter(Boolean);
  const targets = [...checkedSkills.value];
  let ok = 0;
  beginBatchProgress("批量设置标签", targets.length, "准备更新…");
  try {
    for (const [index, skill] of targets.entries()) {
      updateBatchProgress(index, `正在更新 ${skill.name}`);
      if (await vault.saveSkillTags(skill.id, tags, false)) ok += 1;
      updateBatchProgress(index + 1);
    }
  } finally {
    finishBatchProgress();
  }
  await vault.refreshAudit();
  ui.toast(`已更新 ${ok}/${targets.length} 个技能的标签`, ok === targets.length ? "ok" : "warn");
};

/* ---------------- 发现 ---------------- */
const scanFilter = ref<ScanFilter>("all");
/** 忽略的记录按 id 记忆，不改写数据层里的 finding 状态 */
const IGNORED_FINDINGS_KEY = "xsv2-ignored-findings";
const readIgnoredFindings = (): string[] => {
  try {
    const raw = localStorage.getItem(IGNORED_FINDINGS_KEY);
    const list = raw ? (JSON.parse(raw) as unknown) : [];
    return Array.isArray(list) ? list.filter((id): id is string => typeof id === "string") : [];
  } catch {
    return [];
  }
};
const persistIgnoredFindings = () => {
  try {
    localStorage.setItem(IGNORED_FINDINGS_KEY, JSON.stringify(ignoredIds.value));
  } catch {
    /* 本地存储不可用不影响当前会话 */
  }
};
const ignoredIds = ref<string[]>(readIgnoredFindings());
const ignoreOpen = ref(false);

const findings = computed<FindingRow[]>(() =>
  findingsSource.value.map((f) => (ignoredIds.value.includes(f.id) ? { ...f, status: "ignored" } : f)),
);

const ignoredFindings = computed(() => findings.value.filter((f) => f.status === "ignored"));

const openIgnoreRules = () => { ignoreOpen.value = true; };
const restoreIgnored = (f: FindingRow) => {
  ignoredIds.value = ignoredIds.value.filter((id) => id !== f.id);
  persistIgnoredFindings();
  ui.toast(`已恢复：${f.name}`);
};
const restoreAllIgnored = () => {
  const n = ignoredIds.value.length;
  ignoredIds.value = [];
  persistIgnoredFindings();
  ui.toast(`已恢复 ${n} 条忽略记录`);
};

const isNewFinding = (f: FindingRow) => f.status === "new" || f.status === "unmanaged";
const isChangedFinding = (f: FindingRow) => ["changed", "missing", "source-moved"].includes(f.status);

const pendingFindings = computed(() => findings.value.filter((f) => f.status !== "ignored"));

const scanFilters = computed<{ id: ScanFilter; label: string; n: number }[]>(() => [
  { id: "all", label: "全部", n: findings.value.length },
  { id: "new", label: "未入库", n: findings.value.filter(isNewFinding).length },
  { id: "changed", label: "有变更", n: findings.value.filter(isChangedFinding).length },
  { id: "ignored", label: "忽略", n: findings.value.filter((f) => f.status === "ignored").length },
]);

const scanOrder: Record<string, number> = {
  new: 0,
  changed: 1,
  missing: 2,
  "source-moved": 3,
  unmanaged: 4,
  ignored: 9,
};

const visibleFindings = computed(() => {
  const f = scanFilter.value;
  return findings.value
    .filter((x) =>
      f === "all"
        ? true
        : f === "ignored"
          ? x.status === "ignored"
          : f === "new"
            ? isNewFinding(x)
            : isChangedFinding(x),
    )
    .slice()
    .sort((a, b) => (scanOrder[a.status] ?? 5) - (scanOrder[b.status] ?? 5));
});

const statusIconName = (status: string) =>
  ({
    new: "plus",
    changed: "refresh",
    missing: "alert",
    unmanaged: "inbox",
    orphan: "layers",
    "source-moved": "git",
  })[status] || "file";

const FIND_STATUS: Record<string, { cls: string; label: string }> = {
  new: { cls: "accent", label: "新增" },
  changed: { cls: "warn", label: "有变更" },
  missing: { cls: "danger", label: "目标缺失" },
  unmanaged: { cls: "outline", label: "未入库" },
  orphan: { cls: "info", label: "未分发" },
  "source-moved": { cls: "warn", label: "源地址变更" },
};
const findingStatus = (status: string) => FIND_STATUS[status] || { cls: "", label: status };

const formatFindingSize = (bytes?: number) => {
  const n = bytes || 0;
  if (n < 1024) return `${n} B`;
  if (n < 1024 ** 2) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 ** 2).toFixed(1)} MB`;
};

const scanAgents = async () => {
  if (scanning.value) {
    scanPending.value = true;
    return;
  }
  scanning.value = true;
  const started = performance.now();
  try {
    const result = await vault.scanAgentDirs();
    if (!result) {
      ui.toast("浏览器预览无法扫描本机目录", "info");
      return;
    }
    const rawFindings = result.findings ?? [];
    const errors = result.errors ?? [];
    findingsSource.value = rawFindings.map((f) => ({
      id: f.id,
      agent: f.agentId,
      name: f.name,
      slug: f.slug,
      path: f.path,
      status: f.status as FindingRow["status"],
      hash: f.hash || "",
      size: formatFindingSize(f.sizeBytes),
      time: "刚刚",
      diff: f.status === "changed" ? "内容不同" : undefined,
    }));
    const targets = vault.agentDirs.filter((d) => d.enabled && d.detected && d.path).length;
    scanState.value = {
      lastScan: "刚刚",
      targets,
      same: result.same,
      duration: (performance.now() - started) / 1000,
      errors: errors.length,
    };
    const suffix = errors.length ? ` · ${errors.length} 个目录读取失败` : "";
    ui.toast(`扫描完成：${rawFindings.length} 项差异 · ${result.same} 项一致${suffix}`, errors.length ? "warn" : "ok");
  } finally {
    scanning.value = false;
    if (scanPending.value) {
      scanPending.value = false;
      void scanAgents();
    }
  }
};

const ignoreAll = () => {
  let n = 0;
  findings.value.forEach((f) => {
    if (f.status !== "ignored" && !ignoredIds.value.includes(f.id)) {
      ignoredIds.value.push(f.id);
      n += 1;
    }
  });
  persistIgnoredFindings();
  ui.toast(`已忽略 ${n} 项`);
};

const findingAction = async (op: string, f: FindingRow) => {
  if (op === "diff") {
    const agentDir = vault.agentDirs.find((dir) => dir.id === f.agent);
    if (!agentDir) {
      ui.toast("找不到对应的 Agent 目录", "warn");
      return;
    }
    compareTarget.value = { finding: f, agentName: agentDir.name, agentPath: agentDir.path };
    return;
  }
  if (op === "ignore") {
    if (!ignoredIds.value.includes(f.id)) {
      ignoredIds.value.push(f.id);
      persistIgnoredFindings();
    }
    ui.toast(`已忽略（按 Agent + 技能记忆）：${f.name}`);
    return;
  }
  if (op === "restore") {
    ignoredIds.value = ignoredIds.value.filter((id) => id !== f.id);
    persistIgnoredFindings();
    ui.toast(`已恢复：${f.name}`);
    return;
  }

  const agentDir = vault.agentDirs.find((dir) => dir.id === f.agent);
  if (!agentDir) {
    ui.toast("找不到对应的 Agent 目录", "warn");
    return;
  }

  if (op === "relocate" || op === "relocate-manual") {
    const skill = vault.skills.find((item) => item.slug === findingSlug(f));
    if (!skill) {
      ui.toast("技能库里找不到对应技能，无法重新定位", "warn");
      return;
    }
    const result = await vault.distributeToAgents([skill.id], [f.agent], "link");
    if (!result) {
      ui.toast("重新定位失败，请查看错误中心", "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(`重新定位失败：${errors[0]?.message ?? "未知错误"}`, "warn");
      return;
    }
    ui.toast(`已重新定位并分发：${f.name}`, "ok");
    await scanAgents();
    return;
  }

  if (op === "adopt") {
    const result = await vault.adoptAgentSkill({
      agentId: f.agent,
      agentPath: agentDir.path,
      slug: findingSlug(f),
      update: false,
    });
    if (!result) {
      ui.toast(`接管失败：${serviceErrorText("请查看错误中心")}`, "warn");
      return;
    }
    ui.toast(`已接管并记录分发：${f.name}`, "ok");
    await scanAgents();
    return;
  }

  if (op === "import" || op === "update") {
    const update = op === "update";
    if (update && !(await confirmAction(`用 Agent 目录中的「${f.name}」覆盖技能库副本？旧副本会进入回收站。`, {
      title: "覆盖技能库副本",
      confirmText: "覆盖",
    }))) return;
    const result = await vault.importAgentSkill({
      agentId: f.agent,
      agentPath: agentDir.path,
      slug: findingSlug(f),
      update,
      recordDistribution: true,
    });
    if (!result) {
      ui.toast(update ? "更新失败，请查看日志" : "导入失败，请查看日志", "warn");
      return;
    }
    ui.toast(update ? `已用 Agent 里的版本更新技能库：${f.name}` : `已加入技能库：${f.name}`, "ok");
    await scanAgents();
    return;
  }

  const skill = vault.skills.find((item) => item.slug === findingSlug(f));
  if (!skill) {
    ui.toast("技能库里找不到对应技能", "warn");
    return;
  }
  if (op === "redistribute") {
    const result = await vault.distributeToAgents([skill.id], [f.agent], "copy");
    if (!result) {
      ui.toast("重新分发失败，请查看日志", "warn");
      return;
    }
    ui.toast(`已重新分发：${f.name}`, "ok");
    await scanAgents();
    return;
  }
  if (op === "remove") {
    const result = await vault.removeFromAgent([skill.id], f.agent);
    if (!result) {
      ui.toast("取消分配失败，请查看日志", "warn");
      return;
    }
    ui.toast(`已取消分配：${f.name}`, "ok");
    await scanAgents();
    return;
  }
  return;
};

/* ---------------- 组合 ---------------- */
const groupQuery = ref("");
const groupSortBy = ref<"name" | "created">("name");
const groupSortDir = ref<SortDir>("asc");

/** clipText() */
const clipText = (text: string, n: number) => {
  const chars = Array.from(String(text || ""));
  return chars.length > n ? `${chars.slice(0, n).join("")}…` : chars.join("");
};

const visibleGroups = computed(() => {
  const q = groupQuery.value.trim().toLowerCase();
  const list = groups.value.filter(
    (g) => !q || g.name.toLowerCase().includes(q) || (g.desc || "").toLowerCase().includes(q),
  );
  const dir = groupSortDir.value === "asc" ? 1 : -1;
  return list.slice().sort((a, b) => {
    let r =
      groupSortBy.value === "created"
        ? String(a.created || "").localeCompare(String(b.created || ""))
        : a.name.localeCompare(b.name, "zh-Hans-CN");
    if (r === 0) r = a.name.localeCompare(b.name, "zh-Hans-CN");
    return r * dir;
  });
});

const groupSkillIds = (g: SkillGroup): string[] =>
  (g.skills || []).filter((id: string) => skills.some((s) => s.id === id));
const groupSkillCount = (g: SkillGroup) => groupSkillIds(g).length;
const groupDistributableCount = (g: SkillGroup) =>
  groupSkillIds(g).filter((id) => skills.find((s) => s.id === id)?.enabled).length;
const groupCreated = (g: SkillGroup): string => {
  if (!g.created) return "—";
  const date = new Date(g.created);
  return Number.isNaN(date.getTime()) ? g.created : date.toLocaleString("zh-CN", { hour12: false });
};

const toggleGroupSortDir = () => {
  groupSortDir.value = groupSortDir.value === "asc" ? "desc" : "asc";
};
const groupEditor = ref<GroupDraft | null>(null);
const groupDetail = ref<SkillGroup | null>(null);
const groupPicker = ref<SkillGroup | null>(null);
const groupPickerBusy = ref(false);

const newGroup = () => {
  groupEditor.value = {
    id: "",
    name: "",
    desc: "",
    tags: [],
    color: "#64748B",
    icon: "layers",
    skills: [],
    agents: [],
  };
};

const editGroup = (g: SkillGroup) => {
  groupEditor.value = {
    id: g.id,
    name: g.name,
    desc: g.desc || "",
    tags: [...(g.tags || [])],
    color: g.color || "#64748B",
    icon: g.icon || "layers",
    skills: [...(g.skills || [])],
    agents: [...(g.agents || [])],
  };
};

const saveGroup = async (draft: GroupDraft) => {
  if (!draft.name.trim()) {
    ui.toast("组合名称不能为空", "warn");
    return;
  }
  const ok = await vault.saveGroup({
    id: draft.id,
    name: draft.name.trim(),
    desc: draft.desc.trim(),
    tags: draft.tags,
    color: draft.color,
    icon: draft.icon,
    skills: draft.skills,
    agents: draft.agents,
  });
  if (!ok) {
    ui.toast("保存组合失败：名称重复或后端不可用", "warn");
    return;
  }
  groupEditor.value = null;
  if (groupDetail.value) {
    groupDetail.value = vault.groups.find((item) => item.id === groupDetail.value?.id) ?? groupDetail.value;
  }
  ui.toast("组合已保存", "ok");
};

const openGroup = (g: SkillGroup) => {
  if (!groupSkillIds(g).length) {
    groupPicker.value = g;
    return;
  }
  groupDetail.value = g;
};

const openGroupPicker = () => {
  if (groupDetail.value) groupPicker.value = groupDetail.value;
};

const openGroupSkillPicker = (group: SkillGroup) => {
  groupPicker.value = group;
};

const openGroupSkill = (skill: Skill) => {
  const group = groupDetail.value;
  ui.openSkill(skill, group ? groupSkillIds(group).map((id) => skills.find((item) => item.id === id)).filter((item): item is Skill => !!item) : []);
  groupDetail.value = null;
};

const persistGroupSkills = async (group: SkillGroup, skillIds: string[]): Promise<boolean> => {
  const ok = await vault.saveGroup({
    id: group.id,
    name: group.name,
    desc: group.desc || "",
    tags: group.tags ?? [],
    color: group.color,
    icon: group.icon,
    skills: skillIds,
    agents: group.agents ?? [],
  });
  if (!ok) {
    ui.toast("保存组合技能失败", "warn");
    return false;
  }
  if (groupDetail.value?.id === group.id) {
    groupDetail.value = vault.groups.find((item) => item.id === group.id) ?? groupDetail.value;
  }
  return true;
};

const saveGroupSkills = async (skillIds: string[]) => {
  const group = groupPicker.value;
  if (!group || groupPickerBusy.value) return;
  groupPickerBusy.value = true;
  try {
    if (await persistGroupSkills(group, skillIds)) {
      groupPicker.value = null;
      const updated = vault.groups.find((item) => item.id === group.id);
      if (updated) groupDetail.value = updated;
      ui.toast(`已更新「${group.name}」的技能`, "ok");
    }
  } finally {
    groupPickerBusy.value = false;
  }
};

const removeGroupSkill = async (skillId: string) => {
  const group = groupDetail.value;
  if (!group) return;
  const next = (group.skills || []).filter((id) => id !== skillId);
  await persistGroupSkills(group, next);
};

const deleteGroup = async (g: SkillGroup) => {
  if (!(await confirmAction(`删除组合「${g.name}」？技能本身不会被删除。`, {
    title: "删除组合",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  const ok = await vault.removeGroup(g.id);
  ui.toast(ok ? `已删除组合「${g.name}」` : "删除组合失败", ok ? "ok" : "warn");
};
const distributeGroup = (g: SkillGroup) => {
  const ids = groupSkillIds(g);
  if (!ids.length) {
    ui.toast("这个组合还没有技能，先双击编辑添加", "warn");
    return;
  }
  const list = ids.map((id) => skills.find((s) => s.id === id)).filter((s): s is Skill => !!s && s.enabled);
  if (!list.length) {
    ui.toast("组合里的技能都已被禁用，先启用再分发", "warn");
    return;
  }
  ui.openDistribute(list);
};

const applyGroupToAgents = async (g: SkillGroup) => {
  const ids = groupSkillIds(g);
  if (!ids.length) {
    ui.toast("这个组合还没有技能", "warn");
    return;
  }
  const agentIds = (g.agents || []).filter((id) => vault.agents.some((a) => a.id === id));
  if (!agentIds.length) {
    ui.toast("这个组合没有配置默认 Agent，先编辑组合", "warn");
    return;
  }
  const enabledIds = ids.filter((id) => skills.find((s) => s.id === id)?.enabled);
  if (!enabledIds.length) {
    ui.toast("组合里的技能都已被禁用，先启用再分发", "warn");
    return;
  }
  const result = await withBatchProgress(
    "应用组合到 Agent",
    () => vault.distributeToAgents(enabledIds, agentIds, vault.distributeMode),
    enabledIds.length,
    "正在分发组合技能…",
  );
  if (!result) {
    ui.toast(`应用失败：${serviceErrorText("后端不可用")}`, "warn");
    return;
  }
  if (result.errors?.length) {
    ui.toast(`应用有 ${result.errors.length} 个失败：${result.errors[0]?.message ?? "未知错误"}`, "warn");
    return;
  }
  ui.toast(`已把「${g.name}」应用到 ${agentIds.length} 个 Agent`, "ok");
};

const libTabs = computed(() => [
  { id: "mine" as LibTab, label: "技能库", n: skills.length },
  { id: "favorites" as LibTab, label: "收藏", n: nFavorite.value },
  { id: "scan" as LibTab, label: "发现", n: pendingFindings.value.length },
  { id: "groups" as LibTab, label: "组合", n: groups.value.length },
]);
</script>

<template>
  <div class="view">
    <div class="lib-head">
      <div class="lib-tabs">
        <button
          v-for="t in libTabs"
          :key="t.id"
          class="lib-tab"
          :class="{ active: skillTab === t.id }"
          type="button"
          :data-tip="`${t.label}：${t.n} 项`"
          @click="skillTab = t.id"
              :aria-label="`${t.label}：${t.n} 项`">{{ t.label }}<i>{{ t.n }}</i></button>
      </div>
      <button
        class="repo-path"
        type="button"
        title="在资源管理器中打开本地仓库"
        @click="openRepo"
      ><AppIcon name="folder" :size="11" /><span class="mono">{{ VAULT_ROOT }}</span></button>
    </div>

    <!-- ---------------- Skill 仓库 ---------------- -->
    <template v-if="isVaultTab">
      <div ref="rowsEl" class="lib-rows" :class="{ compact: tier !== 0 }">
        <!-- 窄窗：一个按钮收纳全部工具，单行不折行 -->
        <!-- 窄容器：分档折叠，优先保留动作按钮 -->
        <div v-if="tier !== 0" class="lib-compact">
          <template v-if="searchOpen || tier === 1">
            <div class="input-wrap lib-search" :class="tier === 2 ? 'lib-search-wide' : 'lib-search-sm'">
              <AppIcon name="search" :size="14" />
              <input
                ref="searchEl"
                v-model="query"
                class="input"
                :placeholder="tier === 2 ? '搜索技能名称、描述或标签…' : '搜索技能…'"
                data-tip="搜索 · 按 / 或 Ctrl+F"
                @keydown.esc.prevent="closeSearch"
              />
            </div>
            <button
              v-if="searchOpen && tier === 2"
              class="btn sm icon-only"
              type="button"
              title="收起搜索并清空条件"
              @click="closeSearch"
              aria-label="收起搜索并清空条件"><AppIcon name="x" :size="12" /></button>
          </template>

          <button
            v-else
            class="btn icon-only"
            type="button"
            title="搜索（按 / 或 Ctrl+F）"
            @click.stop="openSearch"
              aria-label="搜索（按 / 或 Ctrl+F）"><AppIcon name="search" :size="14" /></button>

          <div class="pop-wrap">
              <button
                class="btn"
                :class="[{ active: filterOpen }, tier === 2 ? 'icon-only' : '']"
                type="button"
                :title="`筛选与排序：当前 ${filterLabel}`"
                @click.stop="toggleFilter"
              :aria-label="`筛选与排序：当前 ${filterLabel}`">
                <AppIcon name="filter" :size="13" />
                <span v-if="tier === 1" class="nowrap">{{ filterLabel }}</span>
                <AppIcon v-if="tier === 1" name="chevronDown" :size="10" />
              </button>

              <div v-if="filterOpen" class="lib-pop" @click.stop>
                <div class="lib-pop-group">
                  <div class="lib-pop-label">筛选</div>
                  <div v-if="skillTab === 'mine'" class="lib-filters">
                    <button
                      v-for="f in repoFilters"
                      :key="f.id"
                      class="chip"
                      :class="{ active: filter === f.id }"
                      type="button"
                      @click="pickFilter(f.id)"
                    >{{ f.label }}<span class="chip-count">{{ f.n }}</span></button>
                  </div>
                  <div v-else class="lib-pop-row lib-fav-scope">
                    <AppIcon name="star" :size="11" /> 只显示已收藏的技能 · {{ nFavorite }}
                  </div>
                  <div class="lib-pop-row lib-tag-filter">
                    <span class="muted">标签</span>
                    <select v-model="tagFilter" class="input lib-tag-select" aria-label="按标签筛选">
                      <option value="all">全部标签</option>
                      <option v-for="t in tagOptions" :key="t" :value="t">{{ t }}</option>
                    </select>
                  </div>
                </div>

                <div class="lib-pop-group">
                  <div class="lib-pop-label">视图与排序</div>
                  <div class="lib-pop-row">
                    <select v-model="sortBy" class="input lib-sort">
                      <option value="name">名称</option>
                      <option value="updated">更新时间</option>
                      <option value="source">来源</option>
                      <option value="agents">分发数</option>
                    </select>
                    <button class="btn sm sort-dir" :class="sortDir" type="button" @click="toggleSortDir">
                      <AppIcon name="chevronDown" :size="11" /> {{ sortDir === "asc" ? "正序" : "倒序" }}
                    </button>
                  </div>
                  <div class="lib-pop-row">
                    <button class="chip ghost-chip" type="button" @click="selectAll">全选</button>
                    <button class="chip ghost-chip" type="button" :disabled="!checkedCount" @click="selectNone">全不选</button>
                    <span class="sel-count" :class="{ zero: !checkedCount }">已选 {{ checkedCount }}</span>
                  </div>
                </div>
              </div>
            </div>

            <div class="grow"></div>

            <span v-if="checkedCount" class="sel-count">已选 {{ checkedCount }}</span>

            <div class="seg lib-view-switch" role="group" aria-label="视图切换">
              <button
                type="button"
                :title="autoGrid ? '页面较窄，自动使用卡片视图' : '列表视图：信息更紧凑'"
                :class="{ active: effectiveViewMode === 'list' }"
                :disabled="autoGrid"
                @click="viewMode = 'list'"
                aria-label="列表视图：信息更紧凑"><AppIcon name="list" :size="12" /></button>
              <button
                type="button"
                title="卡片视图"
                :class="{ active: effectiveViewMode === 'grid' }"
                @click="viewMode = 'grid'"
                aria-label="卡片视图"><AppIcon name="grid" :size="12" /></button>
            </div>

            <button
              class="btn primary"
              type="button"
              :disabled="!distributableCheckedCount"
              :title="distributableCheckedCount ? '分发已选技能' : '选中的技能都已被禁用'"
              @click="distributeSelected"
            ><AppIcon name="distribute" :size="14" /> 分发{{ distributableCheckedCount ? ` ${distributableCheckedCount}` : "" }}</button>

            <template v-if="tier === 1">
              <button
                class="btn url-install-btn"
                type="button"
                :title="urlInstallTitle"
                @click="openURLInstall"
              >
                <AppIcon name="link" :size="14" />
                {{ urlInstalling ? "安装中…" : "网址安装" }}
                <span v-if="urlStatus?.kind === 'error' && !urlInstalling" class="url-error-dot" />
              </button>
              <button class="btn" type="button" title="从市场、网址、压缩包或本地目录导入" @click="importSkills">
                <AppIcon name="upload" :size="14" /> 导入
              </button>
              <button class="btn" type="button" :disabled="refreshing" :title="checkingUpdates ? '正在检查市场更新…' : '重新扫描本机 Agent 并检查更新'" @click="refresh" aria-label="重新扫描本机 Agent">
                <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
                {{ refreshing ? "刷新中…" : "刷新" }}
              </button>
              <button class="btn" type="button" :disabled="!checkedCount" title="打包已选技能为 .zip" @click="exportSelected">
                <AppIcon name="download" :size="14" /> 导出{{ checkedCount ? ` ${checkedCount}` : "" }}
              </button>
            </template>

            <template v-else>
              <template v-if="compactRoom">
                <button
                  class="btn icon-only url-install-btn"
                  type="button"
                  :title="urlInstallTitle"
                  :aria-label="urlInstallTitle"
                  @click="openURLInstall"
                >
                  <span v-if="urlInstalling" class="spin"><AppIcon name="refresh" :size="14" /></span>
                  <AppIcon v-else name="link" :size="14" />
                  <span v-if="urlStatus?.kind === 'error' && !urlInstalling" class="url-error-dot" />
                </button>
                <button class="btn icon-only" type="button" title="从市场、网址、压缩包或本地目录导入" @click="importSkills" aria-label="从市场、网址、压缩包或本地目录导入">
                  <AppIcon name="upload" :size="14" />
                </button>
                <button class="btn icon-only" type="button" :disabled="refreshing" :title="checkingUpdates ? '正在检查市场更新…' : '重新扫描本机 Agent 并检查更新'" @click="refresh" aria-label="重新扫描本机 Agent">
                  <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
                </button>
              </template>

              <button
                class="btn icon-only"
                type="button"
                :disabled="!checkedCount"
                title="打包已选技能为 .zip"
                @click="exportSelected"
              aria-label="打包已选技能为 .zip"><AppIcon name="download" :size="14" /></button>
            </template>
        </div>

        <template v-if="tier === 0">
        <!-- 第一行：搜索 + 动作 -->
        <div class="lib-row lib-row-1">
          <div class="input-wrap lib-search">
            <AppIcon name="search" :size="14" />
            <input v-model="query" class="input" placeholder="搜索技能名称、描述或标签…" />
          </div>
          <div class="grow"></div>
          <div class="seg lib-view-switch" role="group" aria-label="视图切换">
            <button
              type="button"
              :title="autoGrid ? '页面较窄，自动使用卡片视图' : '列表视图：信息更紧凑'"
              :class="{ active: effectiveViewMode === 'list' }"
              :disabled="autoGrid"
              @click="viewMode = 'list'"
              aria-label="列表视图：信息更紧凑"><AppIcon name="list" :size="12" /></button>
            <button
              type="button"
              title="卡片视图"
              :class="{ active: effectiveViewMode === 'grid' }"
              @click="viewMode = 'grid'"
              aria-label="卡片视图"><AppIcon name="grid" :size="12" /></button>
          </div>
          <button
            class="btn primary lg"
            type="button"
            :title="distributableCheckedCount ? '分发已选技能到 Agent、项目或目录' : '选中的技能都已被禁用'"
            :disabled="!distributableCheckedCount"
            @click="distributeSelected"
          ><AppIcon name="distribute" :size="15" /> 分发{{ distributableCheckedCount ? ` ${distributableCheckedCount}` : "" }}</button>
          <button
            class="btn url-install-btn"
            type="button"
            :title="urlInstallTitle"
            @click="openURLInstall"
          >
            <AppIcon name="link" :size="14" />
            {{ urlInstalling ? "安装中…" : "网址安装" }}
            <span v-if="urlStatus?.kind === 'error' && !urlInstalling" class="url-error-dot" />
          </button>
          <button
            class="btn"
            type="button"
            title="从市场、网址、压缩包或本地目录导入"
            @click="importSkills"
          ><AppIcon name="upload" :size="14" /> 导入</button>
          <button
            class="btn"
            type="button"
            title="重新扫描本机 Agent，并检查市场更新"
            :disabled="refreshing"
            @click="refresh"
              aria-label="重新扫描本机 Agent，并检查市场更新">
            <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
            {{ refreshing ? "刷新中…" : "刷新" }}
          </button>
          <button
            class="btn"
            type="button"
            title="打包已选技能为 .zip"
            :disabled="!checkedCount"
            @click="exportSelected"
          ><AppIcon name="download" :size="14" /> 导出{{ checkedCount ? ` ${checkedCount}` : "" }}</button>
        </div>
        </template>

        <!-- 第二行：筛选 + 视图/排序/选择 -->
        <div class="lib-row lib-row-2">
          <div v-if="skillTab === 'mine'" class="lib-filters">
            <button
              v-for="f in repoFilters"
              :key="f.id"
              class="chip"
              :class="{ active: filter === f.id }"
              type="button"
              :title="`只看${f.label}的技能（${f.n} 个）`"
              @click="filter = f.id"
              :aria-label="`只看${f.label}的技能（${f.n} 个）`">{{ f.label }}<span class="chip-count">{{ f.n }}</span></button>
          </div>
          <span v-else class="lib-fav-scope">
            <AppIcon name="star" :size="12" /> 只显示已收藏的技能 · {{ nFavorite }}
          </span>
          <select
            v-if="tier !== 0 && skillTab === 'mine'"
            v-model="filter"
            class="input lib-filter-select"
            title="筛选技能"
            aria-label="筛选技能"
          >
            <option v-for="f in repoFilters" :key="f.id" :value="f.id">{{ translateText(f.label) }} · {{ f.n }}</option>
          </select>
          <div class="grow"></div>
          <div class="lib-right">
            <select v-model="sortBy" class="input lib-sort" title="排序字段">
              <option value="name">名称</option>
              <option value="updated">更新时间</option>
              <option value="source">来源</option>
              <option value="agents">分发数</option>
            </select>
            <button
              class="btn sm sort-dir"
              :class="sortDir"
              type="button"
              title="切换正序 / 倒序"
              @click="toggleSortDir"
              aria-label="切换正序 / 倒序"><AppIcon name="chevronDown" :size="11" /> {{ sortDir === "asc" ? "正序" : "倒序" }}</button>
            <span class="lib-divider"></span>
            <button
              class="chip ghost-chip"
              type="button"
              title="全选当前筛选结果"
              @click="selectAll"
            >全选</button>
            <button
              class="chip ghost-chip"
              type="button"
              title="清空选择"
              :disabled="!checkedCount"
              @click="selectNone"
            >全不选</button>
            <span class="sel-count" :class="{ zero: !checkedCount }">已选 {{ checkedCount }}</span>
          </div>
        </div>
      </div>

      <div class="lib-body">
        <div class="lib-list">
          <!-- 后端还没读完时先提示正在加载，避免一闪而过的「没有匹配」 -->
          <div v-if="!vault.backendLoaded" class="lib-loading">
            <span class="spin"><AppIcon name="refresh" :size="16" /></span>
            <span>正在读取技能库…</span>
          </div>

          <EmptyState
            v-else-if="!visibleSkills.length"
            icon="search"
            title="没有匹配的技能"
            desc="试试其他关键词，或清空筛选条件。"
          />

          <div v-else-if="effectiveViewMode === 'grid'" class="lib-grid">
            <div
              v-for="(s, i) in displayedSkills"
              :key="s.id"
              class="lg-wrap"
              :class="{ checked: isChecked(s.id) }"
              :style="{ '--i': Math.min(i, 12) }"
            >
              <div
                class="lg-card"
                :class="{ active: activeSkillId === s.id, disabled: !s.enabled }"
                role="button"
                tabindex="0"
                :aria-label="`查看技能详情：${s.name}${s.enabled ? '' : '（已禁用）'}`"
                :title="`查看技能详情${s.enabled ? '' : '（已禁用）'}`"
                @click="ui.openSkill(s, displayedSkills)"
                @keydown.enter.prevent="ui.openSkill(s, displayedSkills)"
                @keydown.space.prevent="ui.openSkill(s, displayedSkills)"
              >
                <div class="lg-top">
                  <div class="skill-ico lg-ico">{{ s.icon }}</div>
                  <div class="lg-title">
                    <div class="lg-name">
                      <span class="lg-folder">{{ folderName(s) }}</span>
                      <button
                        class="favorite-btn favorite-inline"
                        :class="{ on: s.favorite }"
                        type="button"
                        :aria-pressed="!!s.favorite"
                        :aria-label="s.favorite ? `取消收藏 ${s.name}` : `收藏 ${s.name}`"
                        :title="s.favorite ? '取消收藏' : '收藏'"
                        @click.stop="toggleFavorite(s)"
                        @keydown.stop
                      ><AppIcon name="star" :size="12" /></button>
                      <span v-if="showSkillNameTag(s)" class="lg-skillname" :title="`SKILL.md 名称：${skillName(s)}`">{{ skillName(s) }}</span>
                    </div>
                  </div>
                  <button
                    v-if="hasUpdate(s) && updateFor(s)"
                    class="badge update-badge"
                    type="button"
                    :disabled="updatingSkillId === s.id"
                    :title="`更新 ${s.name}`"
                    :aria-label="`更新 ${s.name}`"
                    @click.stop="applySkillUpdate(s)"
                    @keydown.stop
                  >{{ updatingSkillId === s.id ? "更新中…" : "有更新" }}</button>
                  <span v-if="!s.enabled" class="badge">禁用</span>
                </div>
                <div class="lg-desc">{{ s.desc }}</div>
                <div class="rowflex lg-tags">
                  <span class="badge src-badge" :class="sourceCls(s.source)">
                    <AppIcon v-if="s.source === 'ai'" name="sparkles" :size="9" />{{ sourceLabel(s.source) }}
                  </span>
                  <span
                    v-for="t in s.tags.slice(0, 2)"
                    :key="t"
                    class="tag"
                    :style="{ '--tag-c': tagOf(t).color }"
                    :title="`标签：${t}`"
                  >{{ t }}</span>
                  <span class="badge outline">v{{ s.version }}</span>
                </div>
                <div class="lg-foot">
                  <SkillAgentMatrix
                    :skill="s"
                    :agents="agents"
                    @toggle="toggleAgent(s, $event)"
                    @open="ui.openDistribute([s])"
                  />
                  <span class="lg-time" :title="`最后更新：${absDate(s)}`">{{ absDate(s) }}</span>
                </div>
              </div>
              <button
                class="lg-check"
                :class="{ on: isChecked(s.id) }"
                type="button"
                title="选择此技能"
                @click.stop="toggleCheck(s.id)"
              aria-label="选择此技能"><AppIcon name="check" :size="10" /></button>
              <div class="lg-actions" @click.stop>
                <button
                  class="skill-switch"
                  :class="{ on: s.enabled }"
                  type="button"
                  role="switch"
                  :aria-checked="s.enabled"
                  :data-tip="s.enabled ? '已启用，点击停用' : '已停用，点击启用'"
                  :aria-label="s.enabled ? '停用技能' : '启用技能'"
                  @click.stop="toggleSkill(s)"
                ><span></span></button>
                <button
                  class="btn sm lg-action"
                  type="button"
                  :disabled="!s.enabled"
                  :data-tip="s.enabled ? '分发技能' : '技能已禁用，先启用再分发'"
                  :aria-label="s.enabled ? '分发技能' : '技能已禁用，先启用再分发'"
                  @click.stop="s.enabled && ui.openDistribute([s])"
                ><AppIcon name="distribute" :size="11" /><span class="lg-action-label">分发</span></button>
                <button
                  class="btn sm danger-hover lg-action"
                  type="button"
                  data-tip="删除技能"
                  aria-label="删除技能"
                  @click.stop="deleteSkillFromVault(s)"
                ><AppIcon name="trash" :size="11" /><span class="lg-action-label">删除</span></button>
              </div>
            </div>
            <button v-if="remainingSkills" class="btn sm load-more" type="button" @click="pageLimit += 200">
              显示更多（剩余 {{ remainingSkills }} 个）
            </button>
          </div>

          <div v-else class="rows">
            <div class="table-head">
              <span class="c-idx">#</span><span></span><span></span><span>技能</span><span class="c-status">状态</span><span class="c-source">来源</span><span class="c-agents">分发</span><span class="c-time th-time">更新</span><span class="th-actions">操作</span>
            </div>
            <div
              v-for="(s, i) in displayedSkills"
              :key="s.id"
              class="row"
              :class="{
                selected: activeSkillId === s.id,
                checked: isChecked(s.id),
                disabled: !s.enabled,
              }"
              role="button"
              tabindex="0"
              :aria-label="`查看技能详情：${s.name}${s.enabled ? '' : '（已禁用）'}`"
              @click="openRow($event, s)"
              @keydown.enter.prevent="openRow($event, s)"
              @keydown.space.prevent="openRow($event, s)"
            >
              <div class="r-idx">{{ i + 1 }}</div>
              <button
                class="checkbox r-check"
                :class="{ on: isChecked(s.id) }"
                type="button"
                :aria-pressed="isChecked(s.id)"
                aria-label="选择"
                title="选择此技能"
                @click.stop="toggleCheck(s.id)"
              ><AppIcon name="check" :size="10" /></button>
              <div class="skill-ico">{{ s.icon }}</div>
              <div class="r-main">
                <div class="r-name">
                  <span class="r-folder">{{ folderName(s) }}</span>
                  <button
                    class="favorite-btn favorite-inline"
                    :class="{ on: s.favorite }"
                    type="button"
                    :aria-pressed="!!s.favorite"
                    :aria-label="s.favorite ? `取消收藏 ${s.name}` : `收藏 ${s.name}`"
                    :title="s.favorite ? '取消收藏' : '收藏'"
                    @click.stop="toggleFavorite(s)"
                    @keydown.stop
                  ><AppIcon name="star" :size="12" /></button>
                  <span v-if="showSkillNameTag(s)" class="r-skillname" :title="`SKILL.md 名称：${skillName(s)}`">{{ skillName(s) }}</span>
                </div>
                <div class="r-desc">{{ s.desc }}</div>
              </div>
              <div class="r-status c-status">
                <template v-for="b in statusBadges(s)" :key="b.label">
                  <button
                    v-if="b.update && updateFor(s)"
                    class="badge update-badge"
                    :class="b.cls"
                    type="button"
                    :disabled="updatingSkillId === s.id"
                    :title="`更新 ${s.name}`"
                    :aria-label="`更新 ${s.name}`"
                    @click.stop="applySkillUpdate(s)"
                    @keydown.stop
                  >{{ updatingSkillId === s.id ? "更新中…" : b.label }}</button>
                  <span v-else class="badge" :class="b.cls">{{ b.label }}</span>
                </template>
              </div>
              <div class="r-source c-source">
                <span class="badge src-badge" :class="sourceCls(s.source)">
                  <AppIcon v-if="s.source === 'ai'" name="sparkles" :size="9" />{{ sourceLabel(s.source) }}
                </span>
              </div>
              <div class="r-agents c-agents">
                <AgentGlyph
                  v-for="d in dots(s.agents.slice(0, 3))"
                  :key="d.id"
                  class="agent-dot"
                  :icon="d.icon"
                  :short="d.short"
                  :color="d.color"
                  :size="d.size"
                  :title="d.name"
                />
                <span v-if="s.agents.length > 3" class="agent-more">+{{ s.agents.length - 3 }}</span>
                <button class="agent-add" type="button" :disabled="!s.enabled" :data-tip="s.enabled ? '分发到其他 Agent' : '技能已禁用，先启用再分发'" :aria-label="s.enabled ? '分发到其他 Agent' : '技能已禁用，先启用再分发'" @click.stop="s.enabled && ui.openDistribute([s])">+</button>
                <span v-if="!s.enabled" class="muted cell-note">已禁用</span>
                <span v-else-if="s.agents.length === 0" class="muted cell-note">未分发</span>
              </div>
              <div class="r-time c-time">{{ absDate(s) }}</div>
              <div class="r-actions c-actions">
                <button
                  class="skill-switch"
                  :class="{ on: s.enabled }"
                  type="button"
                  role="switch"
                  :aria-checked="s.enabled"
                  :data-tip="s.enabled ? '已启用，点击停用并解除分发' : '已停用，点击移回技能库'"
                  :aria-label="s.enabled ? '停用技能' : '启用技能'"
                  @click.stop="toggleSkill(s)"
                ><span></span></button>
                <button
                  class="icon-btn sm danger-hover"
                  type="button"
                  data-tip="删除技能（移到回收站，解除分发）"
                  aria-label="删除技能"
                  @click.stop="deleteSkillFromVault(s)"
                >
                  <AppIcon name="trash" :size="12" />
                </button>
              </div>
            </div>
            <button v-if="remainingSkills" class="btn sm load-more rows-more" type="button" @click="pageLimit += 200">
              显示更多（剩余 {{ remainingSkills }} 个）
            </button>
          </div>
        </div>
      </div>
    </template>

    <!-- ---------------- 发现 ---------------- -->
    <div v-else-if="skillTab === 'scan'" id="library-list-layer" class="discover-pane">
      <div class="discover-tip">
        <span class="discover-tip-ico"><AppIcon name="compass" :size="15" /></span>
        <div>
          <strong>发现</strong>
          <span>对比 Agent 目录和技能库，找出未入库、内容变更、失效链接和移动过的技能；确认后可接管、更新或忽略。</span>
        </div>
      </div>
      <div class="toolbar toolbar-tight">
        <span class="muted scan-meta">
          {{ scanState.lastScan ? `上次扫描 ${scanState.lastScan} · ${scanState.targets} 个目标 · ${scanState.same} 项一致 · 耗时 ${scanState.duration.toFixed(1)}s` : "尚未扫描" }} ·
          {{ pendingFindings.length }} 项待处理
        </span>
        <div class="grow"></div>
        <button class="btn ghost" type="button" title="管理按内容指纹记住的忽略规则" @click="openIgnoreRules">管理规则</button>
        <button class="btn" type="button" title="把当前所有待处理项标记为忽略" @click="ignoreAll">全部忽略</button>
        <button class="btn primary" type="button" :disabled="scanning" data-tip="扫描已启用并探测到的 Agent 技能目录" @click="scanAgents">
          <AppIcon name="refresh" :size="14" /> {{ scanning ? "扫描中…" : "扫描本机" }}
        </button>
      </div>

      <div class="toolbar toolbar-flush">
        <button
          v-for="f in scanFilters"
          :key="f.id"
          class="chip"
          :class="{ active: scanFilter === f.id }"
          type="button"
          :title="`只看${f.label}的技能`"
          :aria-label="`只看${f.label}的技能`"
          @click="scanFilter = f.id"
        >{{ f.label }}<span class="chip-count">{{ f.n }}</span></button>
        <div class="grow"></div>
        <span class="muted scan-count">{{ visibleFindings.length }} 个结果</span>
      </div>

      <div class="find-flat">
        <div v-for="f in visibleFindings" :key="f.id" class="find-row">
          <div class="f-ico"><AppIcon :name="statusIconName(f.status)" :size="14" /></div>
          <div class="f-main">
            <div class="f-name">
              {{ f.name }}
              <span class="badge dot" :class="findingStatus(f.status).cls">{{ findingStatus(f.status).label }}</span>
              <span v-if="f.diff" class="badge diff-badge">{{ f.diff }}</span>
            </div>
            <div class="f-sub" :title="`${agentName(f.agent)} · ${findingPath(f)} · ${f.size}`">
              {{ agentName(f.agent) }} ·
              <template v-if="f.status === 'source-moved'">旧：{{ f.from }} → 新：{{ f.to }}</template>
              <template v-else>{{ findingPath(f) }} · {{ f.size }}</template>
            </div>
          </div>
          <span class="f-hash">{{ f.hash }}</span>
          <div class="f-actions">
            <template v-if="f.status === 'ignored'">
              <button class="btn sm" type="button" @click="findingAction('restore', f)">恢复</button>
            </template>
            <template v-else-if="f.status === 'source-moved'">
              <button class="btn sm primary" type="button" @click="findingAction('relocate', f)">更新分配</button>
              <button class="btn sm" type="button" @click="findingAction('relocate-manual', f)">重新定位…</button>
              <button class="btn ghost sm" type="button" @click="findingAction('ignore', f)">忽略</button>
            </template>
            <template v-else-if="f.status === 'missing'">
              <button class="btn sm" type="button" @click="findingAction('redistribute', f)">重新分发</button>
              <button class="btn ghost sm" type="button" @click="findingAction('remove', f)">取消分配</button>
            </template>
            <template v-else-if="f.status === 'changed'">
              <button class="btn sm" type="button" @click="findingAction('diff', f)"><AppIcon name="eye" :size="12" /> 对比</button>
              <button class="btn sm primary" type="button" @click="findingAction('update', f)">更新</button>
              <button class="btn ghost sm" type="button" @click="findingAction('ignore', f)">忽略</button>
            </template>
            <template v-else-if="f.status === 'unmanaged'">
              <button class="btn sm primary" type="button" title="导入技能库并记录当前 Agent 分发" @click="findingAction('adopt', f)">接管</button>
              <button class="btn sm" type="button" @click="findingAction('import', f)">仅导入</button>
              <button class="btn ghost sm" type="button" @click="findingAction('ignore', f)">忽略</button>
            </template>
            <template v-else>
              <button class="btn sm primary" type="button" @click="findingAction('import', f)">导入</button>
              <button class="btn ghost sm" type="button" @click="findingAction('ignore', f)">忽略</button>
            </template>
          </div>
        </div>
        <EmptyState
          v-if="!visibleFindings.length"
          class="empty-compact"
          :icon="pendingFindings.length ? '' : 'compass'"
          :title="pendingFindings.length ? '' : '没有待处理项'"
          :desc="pendingFindings.length ? '没有匹配的记录' : '扫描本机后，未入库、内容变更和失效链接会出现在这里。'"
        />
      </div>
    </div>

    <!-- ---------------- 组合 ---------------- -->
    <div v-else class="groups-pane">
      <div class="toolbar toolbar-tight">
        <div class="input-wrap group-search">
          <AppIcon name="search" :size="14" />
          <input v-model="groupQuery" class="input" placeholder="搜索组合名称或简介…" />
        </div>
        <span class="muted group-count">{{ visibleGroups.length }} 个组合</span>
        <div class="grow"></div>
        <select v-model="groupSortBy" class="input group-sort" title="排序字段">
          <option value="name">名称</option>
          <option value="created">创建时间</option>
        </select>
        <button
          class="btn sort-dir"
          :class="groupSortDir"
          type="button"
          title="切换正序 / 倒序"
          @click="toggleGroupSortDir"
              aria-label="切换正序 / 倒序"><AppIcon name="chevronDown" :size="12" /> {{ groupSortDir === "asc" ? "正序" : "倒序" }}</button>
        <button class="btn primary" type="button" title="新建组合并选择技能" @click="newGroup">
          <AppIcon name="plus" :size="15" /> 新建组合
        </button>
      </div>

      <div class="grp-grid">
        <div
          v-for="g in visibleGroups"
          :key="g.id"
          class="grp-card"
          :title="`查看组合：${g.name}`"
          @click="openGroup(g)"
        >
          <div class="grp-top">
            <div class="grp-ico" :style="{ background: `${g.color}1a`, color: g.color }">
              <AppIcon :name="g.icon || 'layers'" :size="14" />
            </div>
            <div class="grp-name">{{ g.name }}</div>
            <div class="grp-actions">
              <button class="icon-btn sm" type="button" title="编辑组合" @click.stop="editGroup(g)" aria-label="编辑组合">
                <AppIcon name="edit" :size="12" />
              </button>
              <button class="icon-btn sm grp-del" type="button" title="删除组合" @click.stop="deleteGroup(g)" aria-label="删除组合">
                <AppIcon name="trash" :size="12" />
              </button>
            </div>
          </div>
          <div class="grp-desc">{{ clipText(g.desc || "暂无简介", 20) }}</div>
          <div v-if="g.tags?.length" class="grp-tags">
            <span v-for="tag in g.tags" :key="tag" class="badge outline">{{ tag }}</span>
          </div>
          <div class="grp-meta">
            <span>{{ groupSkillCount(g) }} 个技能</span><span class="grp-dot">·</span><AppIcon name="clock" :size="10" /> 创建于 {{ groupCreated(g) }}
          </div>
          <div class="grp-foot">
            <button
              class="btn sm grp-add"
              type="button"
              title="添加技能到组合"
              aria-label="添加技能到组合"
              @click.stop="openGroupSkillPicker(g)"
            ><AppIcon name="plus" :size="13" /> 添加</button>
            <button
              v-if="g.agents?.length"
              class="btn primary grp-dist"
              type="button"
              :disabled="!groupDistributableCount(g)"
              :title="groupDistributableCount(g) ? `把组合应用到 ${g.agents.length} 个默认 Agent` : '组合里的技能都已被禁用'"
              @click.stop="applyGroupToAgents(g)"
            ><AppIcon name="distribute" :size="13" /> 应用</button>
            <button
              v-else
              class="btn primary grp-dist"
              type="button"
              :disabled="!groupDistributableCount(g)"
              :title="groupDistributableCount(g) ? `把组合内 ${groupSkillCount(g)} 个技能分发到 Agent / 项目 / 目录` : '组合里的技能都已被禁用'"
              @click.stop="distributeGroup(g)"
            ><AppIcon name="distribute" :size="13" /> 分发</button>
            <button v-if="g.agents?.length" class="btn sm" type="button" title="选择其他目标" @click.stop="distributeGroup(g)">…</button>
          </div>
        </div>
        <EmptyState
          v-if="!visibleGroups.length"
          class="empty-span"
          icon="layers"
          title="没有匹配的组合"
          desc="换个关键词，或新建一个组合。"
        />
      </div>
    </div>

    <LibraryBulkBar
      v-if="isVaultTab && checkedCount"
      :count="checkedCount"
      :distributable-count="distributableCheckedCount"
      @distribute="distributeSelected"
      @enable="bulkSetEnabled(true)"
      @disable="bulkSetEnabled(false)"
      @delete="bulkDelete"
      @export="exportSelected"
      @tag="bulkTag"
      @clear="selectNone"
    />

    <LibraryGroupEditor
      :group="groupEditor"
      @close="groupEditor = null"
      @save="saveGroup"
    />

    <GroupDetailModal
      v-if="groupDetail"
      :group="groupDetail"
      :skills="skills"
      @close="groupDetail = null"
      @add="openGroupPicker"
      @open-skill="openGroupSkill"
      @remove="removeGroupSkill"
    />

    <GroupSkillPicker
      v-if="groupPicker"
      :group="groupPicker"
      :skills="skills"
      @close="groupPicker = null"
      @save="saveGroupSkills"
    />

    <URLInstallModal
      v-model:url="urlInput"
      :open="urlInstallOpen"
      :installing="urlInstalling"
      :status="urlStatus"
      @close="urlInstallOpen = false"
      @install="installFromURL"
    />

    <LibraryIgnoreModal
      :open="ignoreOpen"
      :items="ignoredFindings"
      @close="ignoreOpen = false"
      @restore="restoreIgnored"
      @restore-all="restoreAllIgnored"
    />

    <SkillDrawer />
  </div>

    <CompareModal
      v-if="compareTarget"
      :finding="compareTarget.finding"
      :agent-name="compareTarget.agentName"
      :agent-path="compareTarget.agentPath"
      @close="compareTarget = null"
      @resolved="scanAgents"
    />
</template>

<style scoped>
/* 首屏读取中的占位：与空状态同样居中，避免布局跳动 */
.lib-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 48px 16px;
  font-size: 12px;
  color: var(--text-4);
}

/* 网址安装按钮：后台安装中和失败状态都在工具栏上可见 */
.url-install-btn {
  position: relative;
}
.url-error-dot {
  display: inline-block;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex: none;
  background: var(--danger);
}

/* .bulkbar 是绝对定位，需要一个已定位的容器 */
.view {
  position: relative;
}

/* AppIcon 的根是 span.ico，覆盖基础样式里 .input-wrap > svg 的定位规则 */
.input-wrap > .ico {
  position: absolute;
  left: 9px;
  color: var(--text-3);
  pointer-events: none;
}

/* ── 网格卡片：图标放大一档，标题块占满剩余宽度 ─────── */
.lg-ico {
  width: 30px;
  height: 30px;
  font-size: 15px;
}

.lg-title {
  min-width: 0;
  flex: 1;
  text-align: left;
}

.lg-tags {
  flex-wrap: wrap;
  gap: 4px;
}

/* ── 列表：单元格里的灰色小字与表头对齐方式 ─────────── */
.grid-note,
.cell-note {
  font-size: 10.5px;
}

.th-time {
  text-align: right;
}

/* ── 发现页工具条：紧贴页签，第二行不留上边距 ───────── */
.toolbar-tight {
  padding-top: 2px;
}

.toolbar-flush {
  padding-top: 0;
}

.scan-meta,
.scan-count,
.group-count {
  font-size: 10.5px;
}

.diff-badge {
  font-family: var(--mono);
}

/* 行内「有更新」是可以直接触发升级的按钮，不是纯状态标签 */
.update-badge {
  border: 0;
  cursor: pointer;
  font: inherit;
}
.update-badge:hover { filter: brightness(.96); }
.update-badge:disabled { cursor: default; opacity: .65; }

/* ── 发现：说明条与可滚动结果列表 ─────────────────── */
.discover-pane {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
}

.discover-tip {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin: 0 20px;
  padding: 9px 12px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--panel-2);
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.discover-tip-ico {
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  margin-top: 1px;
}

.discover-tip strong {
  margin-right: 7px;
  color: var(--text);
  font-weight: 600;
}

.discover-pane .find-flat {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.discover-pane .find-flat > .empty-compact {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  height: 100%;
}

/* ── 组合页工具条：搜索框与排序下拉的宽度 ───────────── */
.group-search {
  width: 230px;
}

.group-sort {
  width: 110px;
  height: 28px;
}

/* 空状态：发现页只有一行说明时收紧内边距；组合页横向铺满网格 */
.empty-compact {
  padding: 40px;
}

.empty-span {
  grid-column: 1 / -1;
}

/* 发现 / 组合页签自身滚动（这两个页签不依赖外层容器） */
.group-pick-list {
  max-height: 260px;
  overflow: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 5px;
  display: grid;
  gap: 2px;
}
.group-pick {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 5px;
  font-size: 12px;
  cursor: pointer;
}
.group-pick:hover { background: var(--panel-2); }
.group-pick small { margin-left: auto; color: var(--text-4); font-size: 10px; }
.groups-pane {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.lg-actions {
  position: absolute;
  left: 8px;
  right: 8px;
  bottom: 8px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  min-height: 31px;
  padding: 4px 6px;
  border: 1px solid color-mix(in oklab, var(--border) 72%, #fff);
  border-radius: 9px;
  background: color-mix(in oklab, var(--panel) 90%, transparent);
  backdrop-filter: blur(14px) saturate(1.4);
  box-shadow:
    0 6px 18px -10px rgba(16, 18, 22, .45),
    inset 0 1px 0 rgba(255, 255, 255, .7);
  z-index: 4;
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transform: translateY(5px);
  transition:
    opacity var(--dur) var(--ease),
    transform var(--dur) var(--ease),
    visibility var(--dur) var(--ease);
}
.lg-wrap:hover .lg-actions,
.lg-wrap:focus-within .lg-actions {
  opacity: 1;
  visibility: visible;
  pointer-events: auto;
  transform: translateY(0);
}

.lg-actions .lg-action {
  height: 26px;
  padding: 0 7px;
  gap: 4px;
  flex: none;
  white-space: nowrap;
}

/* 卡片自身宽度不足 300px 时，分发/删除只保留图标。 */
@container (max-width: 300px) {
  .lg-actions .lg-action-label {
    display: none;
  }
  .lg-actions .lg-action {
    width: 26px;
    padding: 0;
    justify-content: center;
  }
}
.r-actions { display: flex; gap: 2px; align-items: center; justify-content: flex-end; }
.agent-dot { border: 0; cursor: pointer; padding: 0; }
.load-more { grid-column: 1 / -1; margin: 12px auto 20px; }
.rows-more { display: flex; margin: 12px auto 20px; }
.skill-switch {
  width: 30px;
  height: 17px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: 99px;
  background: var(--panel-2);
  position: relative;
  cursor: pointer;
  flex: none;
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
.skill-switch.on { background: var(--accent); border-color: var(--accent); }
.skill-switch.on span { transform: translateX(13px); }
.agent-add { border: 0; background: transparent; color: var(--text-3); cursor: pointer; padding: 0 2px; font-size: 12px; }
.agent-add:hover { color: var(--accent); }
.th-actions { text-align: right; }
.danger-hover:hover { color: var(--danger) !important; }

/* ── tab 行：页签在左、仓库信息在右，共用一条底边 ───── */
.lib-head {
  display: flex;
  align-items: flex-end;
  gap: 12px;
  padding: 8px 20px 0;
  border-bottom: 1px solid var(--border);
  margin-bottom: 6px;
  flex: none;
}

.lib-head .lib-tabs {
  flex: 1;
  padding: 0;
  border-bottom: 0;
  margin-bottom: 0;
}

.lib-head .repo-path {
  margin-bottom: 7px;
  flex: none;
}

/* ── 第一行：搜索占左，动作靠右，按钮大一号 ─────────── */
.lib-row-1 .lib-search {
  width: 340px;
}

/* ── 第二行：视图/排序/选择压小，右侧成组 ───────────── */
.lib-sort {
  width: 104px;
  height: 26px;
  font-size: 11.5px;
}

.lib-filter-select {
  display: none;
  width: 108px;
  height: 26px;
  flex: none;
  font-size: 11.5px;
}

.lib-right {
  margin-left: auto;
}

.lib-right .seg button {
  width: 26px;
  height: 26px;
}

/* 列表/卡片切换：紧挨主分发按钮，图标居中 */
.lib-view-switch {
  flex: none;
  align-items: center;
}
.lib-view-switch button {
  width: 27px;
  height: 26px;
  padding: 0;
  display: grid;
  place-items: center;
}

.lib-divider {
  width: 1px;
  height: 16px;
  margin: 0 2px;
  background: var(--border);
}

/* ── 窄窗口：工具条收进一个菜单 ─────────────────────── */
.lib-rows.compact {
  padding-bottom: 8px;
}

/* 窄窗保留筛选、排序、全选这一行；空间不足时横向滚动，不换行。 */
.lib-rows.compact .lib-row-2 {
  overflow-x: auto;
  overflow-y: hidden;
  padding-bottom: 2px;
  scrollbar-width: thin;
}

.lib-rows.compact .lib-row-2 .lib-filters,
.lib-rows.compact .lib-row-2 .lib-right {
  flex: none;
}

.lib-rows.compact .lib-row-2 .grow {
  display: none;
}

/* 紧凑工具栏顶部已经有已选计数，第二行不再重复占宽。 */
.lib-rows.compact .lib-row-2 .sel-count {
  display: none;
}

/* 窄窗把筛选标签折叠成下拉选择，工具栏只保留两行。 */
@media (max-width: 780px) {
  .lib-rows.compact .lib-row-2 {
    overflow: visible;
    flex-wrap: nowrap;
  }

  .lib-filter-select {
    display: block;
  }

  .lib-rows.compact .lib-row-2 .lib-filters {
    display: none;
  }

  .lib-rows.compact .lib-row-2 .lib-right {
    width: auto;
    flex: 1 1 auto;
    justify-content: flex-end;
    flex-wrap: wrap;
    row-gap: 4px;
  }
}

.lib-compact {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.compact-trigger {
  gap: 6px;
  max-width: 60%;
}

.compact-trigger span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.compact-trigger.active {
  border-color: var(--accent);
  background: var(--accent-soft);
}

.compact-badge {
  font-size: 10px;
  padding: 0 5px;
  border-radius: 99px;
  background: var(--accent);
  color: var(--accent-fg);
}

/* 菜单本体：贴着按钮下方，宽度不小于按钮，最宽 320 */
.lib-pop {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  z-index: 40;
  width: 320px;
  max-width: calc(100vw - 40px);
  padding: 10px;
  display: grid;
  gap: 10px;
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius);
  box-shadow: var(--shadow-md);
}

.lib-pop-group {
  display: grid;
  gap: 6px;
}

.lib-pop-label {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-4);
}

.lib-tag-filter { gap: 8px; }
.lib-tag-select { max-width: 160px; }

.lib-pop-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.lib-pop .input-wrap {
  width: 100%;
}

.lib-pop .lib-filters {
  flex-wrap: wrap;
  row-gap: 5px;
}

/* ── 分档折叠：搜索 / 筛选菜单 / 操作组 ─────────────── */
.pop-wrap {
  position: relative;
  flex: none;
}

.icon-only {
  width: 28px;
  padding: 0;
  flex: none;
}

.btn.active {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--text);
}

.lib-search-sm {
  width: 190px;
  flex: none;
}

.lib-search-wide {
  flex: 1;
  min-width: 0;
}

.nowrap {
  white-space: nowrap;
}

/* 窄窗里的一行不允许换行 */
.lib-compact {
  flex-wrap: nowrap;
}

/* 窄窗那一行不是 .lib-row，基础样式的 .lib-row .grow 不生效，要单独给 */
.lib-compact .grow {
  flex: 1;
  min-width: 0;
}

/* 弹层宽度收到可视范围内，避免贴边溢出 */
.lib-pop {
  max-width: min(320px, calc(100vw - 24px));
}
</style>

<style scoped>
.favorite-btn {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  color: var(--text-4);
  background: transparent;
  cursor: pointer;
  transition: color 120ms var(--ease), background 120ms var(--ease);
}

.favorite-btn:hover {
  color: var(--warning);
  background: var(--warning-soft);
}

.favorite-btn.on {
  color: var(--warning);
}

.favorite-btn.on :deep(svg) {
  fill: currentColor;
}

/* 标题后的星标：始终可见，悬停时用暖色提示可点击 */
.favorite-inline {
  flex: 0 0 auto;
  width: 18px;
  height: 18px;
  border-radius: 4px;
  color: var(--text-4);
}

.favorite-inline:hover,
.favorite-inline:focus-visible {
  color: var(--warning);
  background: transparent;
}

.favorite-inline.on {
  color: var(--warning);
}

.lib-fav-scope {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  color: var(--text-3);
}
</style>
