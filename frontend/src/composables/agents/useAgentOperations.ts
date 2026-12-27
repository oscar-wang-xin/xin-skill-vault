/**
 * Agent 页的写操作：切换 Agent、改分发模式、导入导出、批量删除、同步与修复失效链接。
 *
 * 每个动作都要确认 + 进度 + 结果提示，流程一致；选中集合、技能列表与弹层状态
 * 由页面持有的 composable 提供，这里只读它们并在需要时清空勾选。
 */
import { ref, type ComputedRef, type Ref } from "vue";

import { t } from "@/i18n";
import type { AgentModalKind } from "@/composables/agents/useAgentDialogs";
import { entryAgent, entryDisabled, importNeedsUpdate } from "@/lib/agent-entry-list";
import {
  beginBatchProgress,
  finishBatchProgress,
  updateBatchProgress,
  withBatchProgress,
} from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import type { Agent, Skill } from "@/lib/types";
import {
  listDistributionModes,
  serviceErrorText,
  setDistributionMode,
  type AgentDirEntry,
} from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

type ImportTarget = Pick<Skill, "slug" | "name">;

export interface AgentOperationsOptions {
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
  previewMode: boolean;
  current: Ref<Agent>;
  agentId: Ref<string>;
  rememberAgent: (id: string) => void;
  checked: Ref<string[]>;
  dirChecked: Ref<string[]>;
  /** 本地删除记录（`${skillId}:${agentId}`）。 */
  removed: Ref<string[]>;
  /** 链接 / 复制的本地覆盖。 */
  modes: Ref<Record<string, string>>;
  rowKey: (agent: string, skill: string) => string;
  modeOf: (id: string) => string;
  skills: ComputedRef<Skill[]>;
  directoryEntries: ComputedRef<AgentDirEntry[]>;
  selectedDirEntries: ComputedRef<AgentDirEntry[]>;
  selectedVaultSkills: ComputedRef<Skill[]>;
  deleteSelectedSkills: ComputedRef<Skill[]>;
  selectedCount: ComputedRef<number>;
  modal: Ref<AgentModalKind>;
  closeModal: () => void;
  /** 解除链接弹窗绑定的条目；切换 Agent 后要清掉，避免误操作旧条目。 */
  unlinkEntry: Ref<AgentDirEntry | null>;
}

export function useAgentOperations({
  ui,
  vault,
  previewMode,
  current,
  agentId,
  rememberAgent,
  checked,
  dirChecked,
  removed,
  modes,
  rowKey,
  modeOf,
  skills,
  directoryEntries,
  selectedDirEntries,
  selectedVaultSkills,
  deleteSelectedSkills,
  selectedCount,
  modal,
  closeModal,
  unlinkEntry,
}: AgentOperationsOptions) {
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

  const pendingImport = ref<ImportTarget[]>([]);
  const pendingClearSelection = ref(false);
  const importChoice = ref<"keep" | "link">("keep");

  const modeText = (mode: "keep" | "link") =>
    mode === "link" ? t("agents.replace_with_skill_library_link") : t("agents.keep_the_original_skill");

  const runImport = async (list: ImportTarget[], mode: "keep" | "link") => {
    let ok = 0;
    let failed = 0;
    // 循环里逐条重拉整库 + 广播事件会让 50 条导入变成上百次 IPC；
    // 统一传 refresh=false，结束后只刷一次。
    const vaultSlugs = new Set(vault.skills.map((s) => s.slug));
    beginBatchProgress(t("agents.import_selected_skills"), list.length, t("agents.preparing_import"));
    try {
      for (const [index, skill] of list.entries()) {
        updateBatchProgress(index, t("agents.importing", { name: skill.name }));
        // 库里有同名技能才是「更新旧副本」，否则是首次入库；写死 true 会让新技能直接失败。
        const result = await vault.importAgentSkill({
          agentId: current.value.id,
          agentPath: current.value.path,
          slug: skill.slug,
          update: importNeedsUpdate(skill.slug, vaultSlugs),
          mode,
          recordDistribution: true,
        }, false);
        if (result) {
          ok += 1;
          vaultSlugs.add(skill.slug);
        } else failed += 1;
        updateBatchProgress(index + 1);
      }
      if (previewMode && !vault.backendLoaded && !ok) {
        ui.toast(t("agents.recorded_preview", { count: list.length }), "info");
        return;
      }
      updateBatchProgress(list.length, t("agents.refreshing_agent_list"));
      await loadModes();
      await vault.scanAgentDirs();
      // 目录扫描已经换掉了 skills；这里补一次非强制刷新，把审计/项目/分组/角标对齐。
      if (ok) await vault.refreshViewData("all");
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
    requestImport(skills.value.filter((s) => checked.value.includes(s.id)), true);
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

  const bulkDeleteBusy = ref(false);
  const deleteProgress = ref<{ total: number; done: number; label: string } | null>(null);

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

  const importSelectedDirEntries = () => {
    const list = selectedDirEntries.value;
    if (!list.length) return;
    dirChecked.value = [];
    requestImport(list.map((entry) => ({ slug: entry.slug, name: entry.name })));
  };

  const syncAgent = async () => {
    await vault.refreshAgentDetection();
    await vault.scanAgentDirs();
    ui.toast(t("agents.rescanned", { agent: current.value.name, path: current.value.path }), "ok");
  };

  const repairBusy = ref(false);

  const repairInvalidLinks = async () => {
    if (repairBusy.value) return;
    const invalid = directoryEntries.value.filter((entry) => entry.status === "invalid");
    if (!invalid.length) {
      ui.toast(t("agents.no_invalid_link_found"), "ok");
      return;
    }

    // 列表可能残留跨 Agent 的条目；同一 Agent 的同一条失效链接只处理一次，
    // 避免重复修复或同一条删除弹出多次确认。
    const seen = new Set<string>();
    const targets = invalid.filter((entry) => {
      const agent = entryAgent(entry, current.value);
      const key = `${agent.id}|${agent.path}|${entry.slug}|${entryDisabled(entry) ? "disabled" : "enabled"}`;
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });

    repairBusy.value = true;
    let repaired = 0;
    let deleted = 0;
    let skipped = 0;
    let failed = 0;
    try {
      for (const entry of targets) {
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
          }, false);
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
        const removedEntry = await vault.deleteAgentSkill({
          agentId: agent.id,
          agentName: agent.name,
          agentPath: agent.path,
          slug: entry.slug,
          disabled: entryDisabled(entry),
        }, false);
        if (removedEntry) deleted++;
        else failed++;
      }
    } finally {
      try {
        // 批量处理完成后统一强制刷新一次，避免逐条刷新让列表反复重绘或复用过期扫描。
        if (repaired || deleted) {
          await vault.scanAgentDirs(true);
        }
      } finally {
        // 即便刷新抛错也要解锁，避免按钮永久禁用。
        repairBusy.value = false;
      }
    }

    const parts: string[] = [];
    if (repaired) parts.push(t("agents.repaired_part", { count: repaired }));
    if (deleted) parts.push(t("agents.deleted_part", { count: deleted }));
    if (skipped) parts.push(t("agents.kept_part", { count: skipped }));
    if (failed) parts.push(t("agents.failed_part", { count: failed }));
    ui.toast(parts.length ? t("agents.invalid_links", { parts: parts.join(", ") }) : t("agents.no_invalid_link_modified"), failed ? "warn" : "ok");
  };

  return {
    selectAgent,
    loadModes,
    toggleMode,
    pendingImport,
    pendingClearSelection,
    importChoice,
    runImport,
    requestImport,
    confirmImport,
    importSkill,
    importDirectoryEntry,
    syncDirectoryEntry,
    removeSkill,
    batchImport,
    exportSelectedAgent,
    bulkDeleteBusy,
    deleteProgress,
    batchRemove,
    importSelectedDirEntries,
    syncAgent,
    repairInvalidLinks,
    repairBusy,
  };
}
