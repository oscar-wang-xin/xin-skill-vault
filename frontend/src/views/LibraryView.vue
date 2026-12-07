<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 技能库：仓库、发现与组合三个页签，支持搜索、筛选、批量操作与导出。
 */
import { computed, onMounted, ref, watch } from "vue";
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
import { isSecureRemoteURL } from "@/lib/url";
import type { FindingRow } from "@/lib/sample-data";
import type { Skill, SkillGroup } from "@/lib/types";
import {
  useLibraryFilters,
  type LibTab,
  type SortDir,
  type ScanFilter,
} from "@/lib/library-filters";
import { useLibraryToolbar } from "@/lib/library-toolbar";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import CompareModal from "@/components/CompareModal.vue";
import LibraryIgnoreModal from "@/components/library/LibraryIgnoreModal.vue";
import LibraryGroupEditor, { type GroupDraft } from "@/components/library/LibraryGroupEditor.vue";
import GroupDetailModal from "@/components/library/GroupDetailModal.vue";
import GroupSkillPicker from "@/components/library/GroupSkillPicker.vue";
import URLInstallModal, { type URLInstallStatus } from "@/components/library/URLInstallModal.vue";
import SkillRow from "@/components/library/SkillRow.vue";
import SkillCard from "@/components/library/SkillCard.vue";
import LibraryFilterChips from "@/components/library/LibraryFilterChips.vue";
import LibraryScanPanel from "@/components/library/LibraryScanPanel.vue";
import LibraryGroupsPanel from "@/components/library/LibraryGroupsPanel.vue";
import LibraryBulkBar from "@/components/library/LibraryBulkBar.vue";
import { VAULT_ROOT } from "@/lib/paths";
import { openPath, pickArchive, serviceErrorText } from "@/services/vault";

const ui = useUiStore();
const vault = useVault();
const route = useRoute();
vault.seedSampleData();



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

/* ---------------- 通用 ---------------- */
const agentOf = (id: string) => agents.value.find((a) => a.id === id);
const agentName = (id: string) => agentOf(id)?.name ?? id;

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



/* ---------------- 页签 ---------------- */
const skillTab = ref<LibTab>("mine");
/** 收藏页签和技能库共用同一份列表，只固定筛选条件。 */
const isVaultTab = computed(() => skillTab.value === "mine" || skillTab.value === "favorites");

watch(skillTab, (tab) => {
  if (tab !== "scan") compareTarget.value = null;
  if (tab === "favorites") libChecked.value.clear();
});

/* ---------------- 仓库 ---------------- */
/** 筛选、搜索、排序与分页规则都收在 lib/library-filters，页面只负责渲染。 */
const {
  filter,
  query,
  tagFilter,
  sortBy,
  sortDir,
  viewMode,
  nAll,
  nUpdate,
  nFavorite,
  repoFilters,
  tagOptions,
  visibleSkills,
  displayedSkills,
  remainingSkills,
  loadMore,
  applyQuery,
} = useLibraryFilters({ skills: computed(() => skills), tab: skillTab, hasUpdate });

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
    ? t("library.installing_skill")
    : urlStatus.value?.kind === "error"
      ? t("library.the_last_installation_failed_click_to_view_the_reason")
      : t("library.install_from_the_skill_website"),
);

const updateFor = (skill: Skill) =>
  marketUpdates.value.find((item) => item.skill.id === skill.id || item.skill.slug === skill.slug);

/** 从市场安装成功后的链接进入时，用 slug 预填搜索。 */
const applyRouteQuery = () => {
  const raw = route.query.q;
  const q = Array.isArray(raw) ? raw[0] : raw;
  if (typeof q !== "string" || !q.trim()) return;
  applyQuery(q.trim());
};

const detectedAgents = computed(() => agents.value.filter((a) => a.detected).length);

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
  ui.toast(opened ? t("library.the_skills_directory_has_been_opened_in_the_resource_manager") : t("library.unable_to_open_skill_directory"), opened ? "ok" : "warn");
};
const distributeSelected = () => {
  if (!distributableCheckedCount.value) {
    ui.toast(t("library.the_selected_skills_are_disabled_enable_them_before_distributing"), "warn");
    return;
  }
  if (distributableCheckedCount.value < checkedCount.value) {
    ui.toast(t("library.disabled_skills_have_been_skipped"), "info");
  }
  ui.openDistribute(distributableChecked.value);
};

/** 把选中的技能打包成 zip：每个技能一个 <slug>/SKILL.md，外加 bundle.json */
/** 工具栏的三档折叠、筛选弹层与搜索快捷键都由这个组合式函数负责。 */
const {
  tier,
  filterOpen,
  searchOpen,
  rowsEl,
  searchEl,
  compactRoom,
  autoGrid,
  effectiveViewMode,
  filterLabel,
  toggleFilter,
  pickFilter,
  openSearch,
  closeSearch,
} = useLibraryToolbar({
  filter,
  query,
  viewMode,
  repoFilters,
  isVaultTab,
});
const openRow = (e: Event, skill: Skill) => {
  // 先让行自己拿到焦点：抽屉关闭时焦点陷阱才知道该还给谁
  (e.currentTarget as HTMLElement | null)?.focus();
  ui.openSkill(skill, displayedSkills.value);
};

onMounted(() => {
  applyRouteQuery();
  if (!vault.backendLoaded) void vault.refreshFromBackend();
});

watch(() => route.query.q, applyRouteQuery);

const exportSelected = async () => {
  if (!checkedCount.value) {
    ui.toast(t("library.select_the_skills_to_be_exported_first"), "warn");
    return;
  }
  const result = await withBatchProgress(
    t("library.export_selected_skills"),
    () => vault.exportSkills({ skillIds: checkedSkills.value.map((s) => s.id) }),
    0,
    t("library.packaging_skills"),
  );
  if (!result) {
    ui.toast(t("library.browser_preview_cannot_export_skills_please_use_the_desktop_vers"), "info");
    return;
  }
  if (result.canceled) return;
  ui.toast(t("library.exported", { count: checkedSkills.value.length, path: result.path ?? "" }), "ok");
};

const openURLInstall = () => {
  urlInstallOpen.value = true;
};

const installFromURL = async () => {
  const url = urlInput.value.trim();
  if (!url || urlInstalling.value) return;
  if (!isSecureRemoteURL(url)) {
    urlStatus.value = { kind: "error", text: t("library.please_enter_the_skill_url_starting_with_https") };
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
        text: serviceErrorText(t("library.installation_failed_please_check_the_url_network_or_logs")),
      };
      return;
    }
    urlStatus.value = {
      kind: "success",
      text: t("library.installed_notice", { name: result.name || result.slug }),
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
    ui.toast(t("library.the_browser_preview_cannot_open_the_local_file_selector"), "info");
    return;
  }
  if (!path) return;
  const result = await vault.importArchive(path);
  if (!result) {
    ui.toast(t("library.import_failed", { error: serviceErrorText(t("library.the_compressed_package_is_invalid_the_skill_already_exists_or_th")) }), "warn");
    return;
  }
  ui.toast(t("library.added_to_vault", { slug: result.slug, files: result.files }), "ok");
};
const refresh = async () => {
  if (refreshing.value) return;
  refreshing.value = true;
  try {
    await vault.refreshFromBackend(true);
    await checkSkillUpdates(true);
    ui.toast(
      t("library.scan_done_toast", { agents: detectedAgents.value, skills: nAll.value, updates: nUpdate.value ? t("library.updates_count", { count: nUpdate.value }) : t("library.already_up_to_date") }),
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
      ui.toast(t("library.update_failed_named", { name: skill.name }), "warn");
      return;
    }
    marketUpdates.value = marketUpdates.value.filter((item) => item.skill.slug !== skill.slug);
    const current = skills.find((item) => item.slug === skill.slug);
    if (current) delete current.latest;
    ui.toast(t("library.updated_named", { name: skill.name }), "ok");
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
    ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.could_not_save_the_favorite_state")) }), "warn");
    return;
  }
  ui.toast(next ? t("library.favorited", { name: s.name }) : t("library.unfavorited", { name: s.name }), next ? "ok" : "info");
};

const toggleSkill = async (s: Skill) => {
  if (s.enabled) {
    const ok = await confirmAction(
      t("library.disable_confirm", { name: s.name }),
      { title: t("library.deactivate_skills"), confirmText: t("library.deactivate"), tone: "danger" },
    );
    if (!ok) return;
  }
  const next = !s.enabled;
  const saved = await vault.saveSkillEnabled(s.id, next);
  if (!saved) {
    ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.unable_to_save_skill_status")) }), "warn");
    return;
  }
  ui.toast(next ? t("library.enabled_named", { name: s.name }) : t("library.disabled_named", { name: s.name }), next ? "ok" : "info");
};

const deleteSkillFromVault = async (s: Skill) => {
  if (!(await confirmAction(t("library.delete_confirm", { name: s.name }), {
    title: t("library.delete_skill"),
    confirmText: t("library.delete"),
    tone: "danger",
  }))) return;
  const result = await vault.deleteSkill(s.id);
  if (!result) {
    ui.toast(t("library.action_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(t("library.action_failed", { error: errors[0]?.message ?? t("library.skills_are_still_occupied") }), "warn");
    return;
  }
  ui.toast(t("library.deleted_named", { name: s.name }), "ok");
};

const bulkSetEnabled = async (enabled: boolean) => {
  if (!checkedCount.value) return;
  if (!enabled && !(await confirmAction(t("library.batch_disable_confirm", { count: checkedCount.value }), {
    title: t("library.disable_skills_in_batches"),
    confirmText: t("library.deactivate"),
    tone: "danger",
  }))) return;
  const result = await withBatchProgress(
    enabled ? t("library.enable_skills_in_batches") : t("library.disable_skills_in_batches"),
    () => vault.setSkillsEnabled(checkedSkills.value.map((s) => s.id), enabled),
    0,
    t("library.updating_skill_status"),
  );
  if (!result) {
    ui.toast(t("library.batch_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(t("library.batch_done", { count: result.removed ?? 0, failed: errors.length, error: errors[0]?.message ?? t("library.unknown_error") }), "warn");
  } else {
    ui.toast(enabled ? t("library.batch_enabled_count", { count: result.removed ?? 0 }) : t("library.batch_disabled_count", { count: result.removed ?? 0 }), "ok");
  }
  selectNone();
};

const bulkDelete = async () => {
  if (!checkedCount.value) return;
  if (!(await confirmAction(t("library.batch_delete_confirm", { count: checkedCount.value }), {
    title: t("library.delete_skills_in_batches"),
    confirmText: t("library.delete"),
    tone: "danger",
  }))) return;
  const result = await withBatchProgress(
    t("library.delete_skills_in_batches"),
    () => vault.deleteSkills(checkedSkills.value.map((s) => s.id)),
    0,
    t("library.moving_to_trash"),
  );
  if (!result) {
    ui.toast(t("library.batch_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  if (errors.length) {
    ui.toast(t("library.batch_done", { count: result.removed ?? 0, failed: errors.length, error: errors[0]?.message ?? t("library.unknown_error") }), "warn");
  } else {
    ui.toast(t("library.batch_deleted", { count: result.removed ?? 0 }), "ok");
  }
  selectNone();
};

const bulkTag = async () => {
  if (!checkedCount.value) return;
  const raw = await promptAction({
    title: t("library.set_tags_in_batches"),
    message: t("library.set_tags_message", { count: checkedCount.value }),
    label: t("library.tag"),
    placeholder: t("library.multiple_tags_are_separated_by_commas"),
    maxLength: 200,
  });
  if (raw === null) return;
  const tags = raw.split(/[,，]/).map((t) => t.trim()).filter(Boolean);
  const targets = [...checkedSkills.value];
  let ok = 0;
  beginBatchProgress(t("library.set_tags_in_batches"), targets.length, t("library.preparing_update"));
  try {
    for (const [index, skill] of targets.entries()) {
      updateBatchProgress(index, t("library.updating_skill", { name: skill.name }));
      if (await vault.saveSkillTags(skill.id, tags, false)) ok += 1;
      updateBatchProgress(index + 1);
    }
  } finally {
    finishBatchProgress();
  }
  await vault.refreshAudit();
  ui.toast(t("library.tags_updated", { ok, total: targets.length }), ok === targets.length ? "ok" : "warn");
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
  ui.toast(t("library.restored_named", { name: f.name }));
};
const restoreAllIgnored = () => {
  const n = ignoredIds.value.length;
  ignoredIds.value = [];
  persistIgnoredFindings();
  ui.toast(t("library.restored_ignored", { count: n }));
};

const isNewFinding = (f: FindingRow) => f.status === "new" || f.status === "unmanaged";
const isChangedFinding = (f: FindingRow) => ["changed", "missing", "source-moved"].includes(f.status);

const pendingFindings = computed(() => findings.value.filter((f) => f.status !== "ignored"));

const scanFilters = computed<{ id: ScanFilter; label: string; n: number }[]>(() => [
  { id: "all", label: t("library.filter_all"), n: findings.value.length },
  { id: "new", label: t("library.filter_new"), n: findings.value.filter(isNewFinding).length },
  { id: "changed", label: t("library.filter_changed"), n: findings.value.filter(isChangedFinding).length },
  { id: "ignored", label: t("library.filter_ignored"), n: findings.value.filter((f) => f.status === "ignored").length },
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
      ui.toast(t("library.browser_preview_cannot_scan_the_local_directory"), "info");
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
      time: t("library.just"),
      diff: f.status === "changed" ? t("library.different_content") : undefined,
    }));
    const targets = vault.agentDirs.filter((d) => d.enabled && d.detected && d.path).length;
    scanState.value = {
      lastScan: t("library.just"),
      targets,
      same: result.same,
      duration: (performance.now() - started) / 1000,
      errors: errors.length,
    };
    const suffix = errors.length ? ` · ${t("library.scan_dir_errors", { count: errors.length })}` : "";
    ui.toast(t("library.scan_finished", { diffs: rawFindings.length, same: result.same, extra: suffix }), errors.length ? "warn" : "ok");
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
  ui.toast(t("library.ignored_count", { count: n }));
};

const findingAction = async (op: string, f: FindingRow) => {
  if (op === "diff") {
    const agentDir = vault.agentDirs.find((dir) => dir.id === f.agent);
    if (!agentDir) {
      ui.toast(t("library.the_corresponding_agent_directory_cannot_be_found"), "warn");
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
    ui.toast(t("library.ignored_memory", { name: f.name }));
    return;
  }
  if (op === "restore") {
    ignoredIds.value = ignoredIds.value.filter((id) => id !== f.id);
    persistIgnoredFindings();
    ui.toast(t("library.restored_named", { name: f.name }));
    return;
  }

  const agentDir = vault.agentDirs.find((dir) => dir.id === f.agent);
  if (!agentDir) {
    ui.toast(t("library.the_corresponding_agent_directory_cannot_be_found"), "warn");
    return;
  }

  if (op === "relocate" || op === "relocate-manual") {
    const skill = vault.skills.find((item) => item.slug === findingSlug(f));
    if (!skill) {
      ui.toast(t("library.the_corresponding_skill_cannot_be_found_in_the_skill_library_and"), "warn");
      return;
    }
    const result = await vault.distributeToAgents([skill.id], [f.agent], "link");
    if (!result) {
      ui.toast(t("library.relocation_failed_please_see_error_center"), "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("library.relocate_failed", { error: errors[0]?.message ?? t("library.unknown_error") }), "warn");
      return;
    }
    ui.toast(t("library.relocated", { name: f.name }), "ok");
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
      ui.toast(t("library.takeover_failed", { error: serviceErrorText(t("library.check_the_error_center")) }), "warn");
      return;
    }
    ui.toast(t("library.took_over", { name: f.name }), "ok");
    await scanAgents();
    return;
  }

  if (op === "import" || op === "update") {
    const update = op === "update";
    if (update && !(await confirmAction(t("library.takeover_confirm", { name: f.name }), {
      title: t("library.overwrite_skill_library_copy"),
      confirmText: t("library.override"),
    }))) return;
    const result = await vault.importAgentSkill({
      agentId: f.agent,
      agentPath: agentDir.path,
      slug: findingSlug(f),
      update,
      recordDistribution: true,
    });
    if (!result) {
      ui.toast(update ? t("library.update_failed_please_check_the_log") : t("library.import_failed_please_check_the_log"), "warn");
      return;
    }
    ui.toast(update ? t("library.updated_from_agent", { name: f.name }) : t("library.added_named", { name: f.name }), "ok");
    await scanAgents();
    return;
  }

  const skill = vault.skills.find((item) => item.slug === findingSlug(f));
  if (!skill) {
    ui.toast(t("library.the_corresponding_skill_cannot_be_found_in_the_skill_library"), "warn");
    return;
  }
  if (op === "redistribute") {
    const result = await vault.distributeToAgents([skill.id], [f.agent], "copy");
    if (!result) {
      ui.toast(t("library.redistribution_failed_please_check_the_log"), "warn");
      return;
    }
    ui.toast(t("library.redistributed", { name: f.name }), "ok");
    await scanAgents();
    return;
  }
  if (op === "remove") {
    const result = await vault.removeFromAgent([skill.id], f.agent);
    if (!result) {
      ui.toast(t("library.unallocation_failed_please_check_the_log"), "warn");
      return;
    }
    ui.toast(t("library.unassigned", { name: f.name }), "ok");
    await scanAgents();
    return;
  }
  return;
};

/* ---------------- 组合 ---------------- */
const groupQuery = ref("");
const groupSortBy = ref<"name" | "created">("name");
const groupSortDir = ref<SortDir>("asc");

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



/** 组合里仍然存在的技能 id；已删除的技能自动忽略。 */
const groupSkillIds = (group: SkillGroup): string[] =>
  (group.skills || []).filter((id: string) => skills.some((skill) => skill.id === id));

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
    ui.toast(t("library.combination_name_cannot_be_empty"), "warn");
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
    ui.toast(t("library.failed_to_save_the_combination_duplicate_name_or_backend_is_unav"), "warn");
    return;
  }
  groupEditor.value = null;
  if (groupDetail.value) {
    groupDetail.value = vault.groups.find((item) => item.id === groupDetail.value?.id) ?? groupDetail.value;
  }
  ui.toast(t("library.portfolio_saved"), "ok");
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
    ui.toast(t("library.failed_to_save_combined_skills"), "warn");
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
      ui.toast(t("library.group_skills_updated", { name: group.name }), "ok");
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
  if (!(await confirmAction(t("library.group_delete_confirm", { name: g.name }), {
    title: t("library.delete_group"),
    confirmText: t("library.delete"),
    tone: "danger",
  }))) return;
  const ok = await vault.removeGroup(g.id);
  ui.toast(ok ? t("library.group_deleted", { name: g.name }) : t("library.deletion_combination_failed"), ok ? "ok" : "warn");
};
const distributeGroup = (g: SkillGroup) => {
  const ids = groupSkillIds(g);
  if (!ids.length) {
    ui.toast(t("library.this_group_has_no_skills_yet_double_click_to_edit_and_add_some"), "warn");
    return;
  }
  const list = ids.map((id) => skills.find((s) => s.id === id)).filter((s): s is Skill => !!s && s.enabled);
  if (!list.length) {
    ui.toast(t("library.the_skills_in_the_combination_have_been_disabled_enable_them_fir"), "warn");
    return;
  }
  ui.openDistribute(list);
};

const applyGroupToAgents = async (g: SkillGroup) => {
  const ids = groupSkillIds(g);
  if (!ids.length) {
    ui.toast(t("library.this_combination_does_not_have_skills_yet"), "warn");
    return;
  }
  const agentIds = (g.agents || []).filter((id) => vault.agents.some((a) => a.id === id));
  if (!agentIds.length) {
    ui.toast(t("library.this_combination_does_not_have_a_default_agent_configured_edit_t"), "warn");
    return;
  }
  const enabledIds = ids.filter((id) => skills.find((s) => s.id === id)?.enabled);
  if (!enabledIds.length) {
    ui.toast(t("library.the_skills_in_the_combination_have_been_disabled_enable_them_fir"), "warn");
    return;
  }
  const result = await withBatchProgress(
    t("library.apply_group_to_agent"),
    () => vault.distributeToAgents(enabledIds, agentIds, vault.distributeMode),
    enabledIds.length,
    t("library.distributing_group_skills"),
  );
  if (!result) {
    ui.toast(t("library.apply_failed", { error: serviceErrorText(t("library.backend_is_unavailable")) }), "warn");
    return;
  }
  if (result.errors?.length) {
    ui.toast(t("library.apply_partial", { count: result.errors.length, error: result.errors[0]?.message ?? t("library.unknown_error") }), "warn");
    return;
  }
  ui.toast(t("library.applied_group", { name: g.name, count: agentIds.length }), "ok");
};

const libTabs = computed(() => [
  { id: "mine" as LibTab, label: t("library.tab_vault"), n: skills.length },
  { id: "favorites" as LibTab, label: t("library.tab_favorites"), n: nFavorite.value },
  { id: "scan" as LibTab, label: t("library.tab_scan"), n: pendingFindings.value.length },
  { id: "groups" as LibTab, label: t("library.tab_groups"), n: groups.value.length },
]);
</script>

<template>
  <div class="view">
    <div class="lib-head">
      <div class="lib-tabs">
        <button
          v-for="tab in libTabs"
          :key="tab.id"
          class="lib-tab"
          :class="{ active: skillTab === tab.id }"
          type="button"
          :data-tip="$t('library.tab_tip', { label: tab.label, count: tab.n })"
          @click="skillTab = tab.id"
              :aria-label="$t('library.tab_tip', { label: tab.label, count: tab.n })">{{ tab.label }}<i>{{ tab.n }}</i></button>
      </div>
      <button
        class="repo-path"
        type="button"
        :title="$t('library.open_the_local_warehouse_in_the_resource_manager')"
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
                :placeholder="tier === 2 ? $t('library.search_long') : $t('library.search_short')"
                :data-tip="$t('library.search_press_or_ctrl_f')"
                @keydown.esc.prevent="closeSearch"
              />
            </div>
            <button
              v-if="searchOpen && tier === 2"
              class="btn sm icon-only"
              type="button"
              :title="$t('library.collapse_search_and_clear_conditions')"
              @click="closeSearch"
              :aria-label="$t('library.collapse_search_and_clear_conditions')"><AppIcon name="x" :size="12" /></button>
          </template>

          <button
            v-else
            class="btn icon-only"
            type="button"
            :title="$t('library.search_press_or_ctrl_f_2')"
            @click.stop="openSearch"
              :aria-label="$t('library.search_press_or_ctrl_f_2')"><AppIcon name="search" :size="14" /></button>

          <div class="pop-wrap">
              <button
                class="btn"
                :class="[{ active: filterOpen }, tier === 2 ? 'icon-only' : '']"
                type="button"
                :title="$t('library.filter_sort_title', { label: filterLabel })"
                @click.stop="toggleFilter"
              :aria-label="$t('library.filter_sort_title', { label: filterLabel })">
                <AppIcon name="filter" :size="13" />
                <span v-if="tier === 1" class="nowrap">{{ filterLabel }}</span>
                <AppIcon v-if="tier === 1" name="chevronDown" :size="10" />
              </button>

              <div v-if="filterOpen" class="lib-pop" @click.stop>
                <div class="lib-pop-group">
                  <div class="lib-pop-label">{{ $t("library.filter") }}</div>
                  <LibraryFilterChips
                    v-if="skillTab === 'mine'"
                    :items="repoFilters"
                    :active="filter"
                    @select="pickFilter"
                  />
                  <div v-else class="lib-pop-row lib-fav-scope">
                    <AppIcon name="star" :size="11" /> {{ $t("library.favorites_only", { count: nFavorite }) }}
                  </div>
                  <div class="lib-pop-row lib-tag-filter">
                    <span class="muted">{{ $t("library.tag") }}</span>
                    <select v-model="tagFilter" class="input lib-tag-select" :aria-label="$t('library.filter_by_label')">
                      <option value="all">{{ $t("library.all_tags") }}</option>
                      <option v-for="tag in tagOptions" :key="tag" :value="tag">{{ tag }}</option>
                    </select>
                  </div>
                </div>

                <div class="lib-pop-group">
                  <div class="lib-pop-label">{{ $t("library.view_and_sort") }}</div>
                  <div class="lib-pop-row">
                    <select v-model="sortBy" class="input lib-sort">
                      <option value="name">{{ $t("library.name") }}</option>
                      <option value="updated">{{ $t("library.update_time") }}</option>
                      <option value="source">{{ $t("library.source") }}</option>
                      <option value="agents">{{ $t("library.number_of_distributions") }}</option>
                    </select>
                    <button class="btn sm sort-dir" :class="sortDir" type="button" @click="toggleSortDir">
                      <AppIcon name="chevronDown" :size="11" /> {{ sortDir === "asc" ? $t("library.sort_asc") : $t("library.sort_desc") }}
                    </button>
                  </div>
                  <div class="lib-pop-row">
                    <button class="chip ghost-chip" type="button" @click="selectAll">{{ $t("library.select_all") }}</button>
                    <button class="chip ghost-chip" type="button" :disabled="!checkedCount" @click="selectNone">{{ $t("library.unselect_all") }}</button>
                    <span class="sel-count" :class="{ zero: !checkedCount }">{{ $t("library.selected_count", { count: checkedCount }) }}</span>
                  </div>
                </div>
              </div>
            </div>

            <div class="grow"></div>

            <span v-if="checkedCount" class="sel-count">{{ $t("library.selected_count", { count: checkedCount }) }}</span>

            <div class="seg lib-view-switch" role="group" :aria-label="$t('library.view_switching')">
              <button
                type="button"
                :title="autoGrid ? $t('library.auto_grid_hint') : $t('library.list_view_hint')"
                :class="{ active: effectiveViewMode === 'list' }"
                :disabled="autoGrid"
                @click="viewMode = 'list'"
                :aria-label="$t('library.list_view_information_is_more_compact')"><AppIcon name="list" :size="12" /></button>
              <button
                type="button"
                :title="$t('library.card_view')"
                :class="{ active: effectiveViewMode === 'grid' }"
                @click="viewMode = 'grid'"
                :aria-label="$t('library.card_view')"><AppIcon name="grid" :size="12" /></button>
            </div>

            <button
              class="btn primary"
              type="button"
              :disabled="!distributableCheckedCount"
              :title="distributableCheckedCount ? $t('library.distribute_hint') : $t('library.distribute_disabled_hint')"
              @click="distributeSelected"
            ><AppIcon name="distribute" :size="14" /> {{ $t("library.distribute_skill") }}{{ distributableCheckedCount ? ` ${distributableCheckedCount}` : "" }}</button>

            <template v-if="tier === 1">
              <button
                class="btn url-install-btn"
                type="button"
                :title="urlInstallTitle"
                @click="openURLInstall"
              >
                <AppIcon name="link" :size="14" />
                {{ urlInstalling ? $t("library.installing") : $t("library.url_install") }}
                <span v-if="urlStatus?.kind === 'error' && !urlInstalling" class="url-error-dot" />
              </button>
              <button class="btn" type="button" :title="$t('library.import_from_the_market_url_compressed_package_or_local_directory')" @click="importSkills">
                <AppIcon name="upload" :size="14" /> {{ $t("library.import") }}
              </button>
              <button class="btn" type="button" :disabled="refreshing" :title="checkingUpdates ? $t('library.checking_updates') : $t('library.rescan_hint')" @click="refresh" :aria-label="$t('library.rescan_the_local_agent')">
                <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
                {{ refreshing ? $t("library.refreshing") : $t("library.refresh") }}
              </button>
              <button class="btn" type="button" :disabled="!checkedCount" :title="$t('library.package_the_selected_skills_into_zip')" @click="exportSelected">
                <AppIcon name="download" :size="14" /> {{ $t("library.export") }}{{ checkedCount ? ` ${checkedCount}` : "" }}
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
                <button class="btn icon-only" type="button" :title="$t('library.import_from_the_market_url_compressed_package_or_local_directory')" @click="importSkills" :aria-label="$t('library.import_from_the_market_url_compressed_package_or_local_directory')">
                  <AppIcon name="upload" :size="14" />
                </button>
                <button class="btn icon-only" type="button" :disabled="refreshing" :title="checkingUpdates ? $t('library.checking_updates') : $t('library.rescan_hint')" @click="refresh" :aria-label="$t('library.rescan_the_local_agent')">
                  <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
                </button>
              </template>

              <button
                class="btn icon-only"
                type="button"
                :disabled="!checkedCount"
                :title="$t('library.package_the_selected_skills_into_zip')"
                @click="exportSelected"
              :aria-label="$t('library.package_the_selected_skills_into_zip')"><AppIcon name="download" :size="14" /></button>
            </template>
        </div>

        <template v-if="tier === 0">
        <!-- 第一行：搜索 + 动作 -->
        <div class="lib-row lib-row-1">
          <div class="input-wrap lib-search">
            <AppIcon name="search" :size="14" />
            <input v-model="query" class="input" :placeholder="$t('library.search_skill_name_description_or_label')" />
          </div>
          <div class="grow"></div>
          <div class="seg lib-view-switch" role="group" :aria-label="$t('library.view_switching')">
            <button
              type="button"
              :title="autoGrid ? $t('library.auto_grid_hint') : $t('library.list_view_hint')"
              :class="{ active: effectiveViewMode === 'list' }"
              :disabled="autoGrid"
              @click="viewMode = 'list'"
              :aria-label="$t('library.list_view_information_is_more_compact')"><AppIcon name="list" :size="12" /></button>
            <button
              type="button"
              :title="$t('library.card_view')"
              :class="{ active: effectiveViewMode === 'grid' }"
              @click="viewMode = 'grid'"
              :aria-label="$t('library.card_view')"><AppIcon name="grid" :size="12" /></button>
          </div>
          <button
            class="btn primary lg"
            type="button"
            :title="distributableCheckedCount ? $t('library.distribute_hint') : $t('library.distribute_disabled_hint')"
            :disabled="!distributableCheckedCount"
            @click="distributeSelected"
          ><AppIcon name="distribute" :size="15" /> {{ $t("library.distribute_skill") }}{{ distributableCheckedCount ? ` ${distributableCheckedCount}` : "" }}</button>
          <button
            class="btn url-install-btn"
            type="button"
            :title="urlInstallTitle"
            @click="openURLInstall"
          >
            <AppIcon name="link" :size="14" />
            {{ urlInstalling ? $t("library.installing") : $t("library.url_install") }}
            <span v-if="urlStatus?.kind === 'error' && !urlInstalling" class="url-error-dot" />
          </button>
          <button
            class="btn"
            type="button"
            :title="$t('library.import_from_the_market_url_compressed_package_or_local_directory')"
            @click="importSkills"
          ><AppIcon name="upload" :size="14" /> {{ $t("library.import") }}</button>
          <button
            class="btn"
            type="button"
            :title="$t('library.rescan_the_local_agent_and_check_for_market_updates')"
            :disabled="refreshing"
            @click="refresh"
              :aria-label="$t('library.rescan_the_local_agent_and_check_for_market_updates')">
            <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
            {{ refreshing ? $t("library.refreshing") : $t("library.refresh") }}
          </button>
          <button
            class="btn"
            type="button"
            :title="$t('library.package_the_selected_skills_into_zip')"
            :disabled="!checkedCount"
            @click="exportSelected"
          ><AppIcon name="download" :size="14" /> {{ $t("library.export") }}{{ checkedCount ? ` ${checkedCount}` : "" }}</button>
        </div>
        </template>

        <!-- 第二行：筛选 + 视图/排序/选择 -->
        <div class="lib-row lib-row-2">
          <LibraryFilterChips
            v-if="skillTab === 'mine'"
            :items="repoFilters"
            :active="filter"
            @select="filter = $event"
          />
          <span v-else class="lib-fav-scope">
            <AppIcon name="star" :size="12" /> {{ $t("library.favorites_only", { count: nFavorite }) }}
          </span>
          <select
            v-if="tier !== 0 && skillTab === 'mine'"
            v-model="filter"
            class="input lib-filter-select"
            :title="$t('library.filter_skills')"
            :aria-label="$t('library.filter_skills')"
          >
            <option v-for="f in repoFilters" :key="f.id" :value="f.id">{{ f.label }} · {{ f.n }}</option>
          </select>
          <div class="grow"></div>
          <div class="lib-right">
            <select v-model="sortBy" class="input lib-sort" :title="$t('library.sort_field')">
              <option value="name">{{ $t("library.name") }}</option>
              <option value="updated">{{ $t("library.update_time") }}</option>
              <option value="source">{{ $t("library.source") }}</option>
              <option value="agents">{{ $t("library.number_of_distributions") }}</option>
            </select>
            <button
              class="btn sm sort-dir"
              :class="sortDir"
              type="button"
              :title="$t('library.switch_forward_reverse_order')"
              @click="toggleSortDir"
              :aria-label="$t('library.switch_forward_reverse_order')"><AppIcon name="chevronDown" :size="11" /> {{ sortDir === "asc" ? $t("library.sort_asc") : $t("library.sort_desc") }}</button>
            <span class="lib-divider"></span>
            <button
              class="chip ghost-chip"
              type="button"
              :title="$t('library.select_all_current_filter_results')"
              @click="selectAll"
            >{{ $t("library.select_all") }}</button>
            <button
              class="chip ghost-chip"
              type="button"
              :title="$t('library.clear_selections')"
              :disabled="!checkedCount"
              @click="selectNone"
            >{{ $t("library.unselect_all") }}</button>
            <span class="sel-count" :class="{ zero: !checkedCount }">{{ $t("library.selected_count", { count: checkedCount }) }}</span>
          </div>
        </div>
      </div>

      <div class="lib-body">
        <div class="lib-list">
          <!-- 后端还没读完时先提示正在加载，避免一闪而过的「没有匹配」 -->
          <div v-if="!vault.backendLoaded" class="lib-loading">
            <span class="spin"><AppIcon name="refresh" :size="16" /></span>
            <span>{{ $t("library.reading_the_skill_vault") }}</span>
          </div>

          <EmptyState
            v-else-if="!visibleSkills.length"
            icon="search"
            :title="$t('library.no_matching_skills')"
            :desc="$t('library.empty_search_desc')"
          />

          <div v-else-if="effectiveViewMode === 'grid'" class="lib-grid">
            <SkillCard
              v-for="(s, i) in displayedSkills"
              :key="s.id"
              :skill="s"
              :index="i"
              :checked="isChecked(s.id)"
              :active="activeSkillId === s.id"
              :updating="updatingSkillId === s.id"
              :update-available="hasUpdate(s)"
              :agents="agents"
              @open="ui.openSkill(s, displayedSkills)"
              @check="toggleCheck(s.id)"
              @favorite="toggleFavorite(s)"
              @update="applySkillUpdate(s)"
              @toggle="toggleSkill(s)"
              @remove="deleteSkillFromVault(s)"
              @distribute="ui.openDistribute([s])"
              @toggle-agent="toggleAgent(s, $event)"
            />
            <button v-if="remainingSkills" class="btn sm load-more" type="button" @click="loadMore">
              {{ $t("library.show_more", { count: remainingSkills }) }}
            </button>
          </div>

          <div v-else class="rows">
            <div class="table-head">
              <span class="c-idx">#</span><span></span><span></span><span>{{ $t("library.skills") }}</span><span class="c-status">{{ $t("library.status") }}</span><span class="c-source">{{ $t("library.source") }}</span><span class="c-agents">{{ $t("library.distribute") }}</span><span class="c-time th-time">{{ $t("library.update") }}</span><span class="th-actions">{{ $t("library.actions") }}</span>
            </div>
            <SkillRow
              v-for="(s, i) in displayedSkills"
              :key="s.id"
              :skill="s"
              :index="i"
              :checked="isChecked(s.id)"
              :active="activeSkillId === s.id"
              :updating="updatingSkillId === s.id"
              :update-available="hasUpdate(s)"
              :dots="dots(s.agents.slice(0, 3))"
              @open="openRow($event, s)"
              @check="toggleCheck(s.id)"
              @favorite="toggleFavorite(s)"
              @update="applySkillUpdate(s)"
              @toggle="toggleSkill(s)"
              @remove="deleteSkillFromVault(s)"
              @distribute="ui.openDistribute([s])"
            />
            <button v-if="remainingSkills" class="btn sm load-more rows-more" type="button" @click="loadMore">
              {{ $t("library.show_more", { count: remainingSkills }) }}
            </button>
          </div>
        </div>
      </div>
    </template>

    <!-- ---------------- 发现 ---------------- -->
    <LibraryScanPanel
      v-else-if="skillTab === 'scan'"
      :state="scanState"
      :scanning="scanning"
      :pending="pendingFindings.length"
      :filters="scanFilters"
      :active-filter="scanFilter"
      :findings="visibleFindings"
      :agents="agents"
      @filter="scanFilter = $event"
      @scan="scanAgents"
      @ignore-all="ignoreAll"
      @open-rules="openIgnoreRules"
      @action="findingAction"
    />
    <!-- ---------------- 组合 ---------------- -->
    <LibraryGroupsPanel
      v-else
      :groups="visibleGroups"
      :query="groupQuery"
      :sort-by="groupSortBy"
      :sort-dir="groupSortDir"
      :skills="skills"
      @update:query="groupQuery = $event"
      @update:sort-by="groupSortBy = $event"
      @toggle-sort="toggleGroupSortDir"
      @create="newGroup"
      @open="openGroup"
      @edit="editGroup"
      @remove="deleteGroup"
      @add-skills="openGroupSkillPicker"
      @apply="applyGroupToAgents"
      @distribute="distributeGroup"
    />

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



/* ── 列表：单元格里的灰色小字与表头对齐方式 ─────────── */
.grid-note,
.cell-note {
  font-size: 10.5px;
}

.th-time {
  text-align: right;
}

/* ── 组合详情弹窗的技能列表 ─────────────────────────── */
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


.load-more { grid-column: 1 / -1; margin: 12px auto 20px; }
.rows-more { display: flex; margin: 12px auto 20px; }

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
