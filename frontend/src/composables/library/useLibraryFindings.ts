/**
 * 技能库「发现」页签：扫描 Agent 目录、忽略记录与差异处理。
 *
 * 忽略按 id 记在 localStorage，不改写数据层里的 finding 状态；
 * 扫描结果只在页面里持有（findingsSource），所有差异动作都按条目自己的 Agent 执行。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import { confirmAction } from "@/lib/confirm";
import { findingSlug } from "@/lib/finding";
import type { FindingRow } from "@/lib/sample-data";
import type { ScanFilter } from "@/lib/library-filters";
import { serviceErrorText } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

export interface LibraryFindingsOptions {
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
}

export function useLibraryFindings({ ui, vault }: LibraryFindingsOptions) {
  const scanning = ref(false);
  const scanPending = ref(false);
  const scanState = ref({ lastScan: "", targets: 0, same: 0, duration: 0, errors: 0 });
  const compareTarget = ref<{ finding: FindingRow; agentName: string; agentPath: string } | null>(null);
  const findingsSource = ref<FindingRow[]>([]);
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

  return {
    scanning,
    scanPending,
    scanState,
    compareTarget,
    scanFilter,
    findings,
    ignoredFindings,
    ignoreOpen,
    pendingFindings,
    scanFilters,
    visibleFindings,
    openIgnoreRules,
    restoreIgnored,
    restoreAllIgnored,
    scanAgents,
    ignoreAll,
    findingAction,
  };
}
