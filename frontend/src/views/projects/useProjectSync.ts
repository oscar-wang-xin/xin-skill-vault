/**
 * 项目页的同步：单技能的副本对比（拉取 / 推送），以及全量巡检与批量同步报告。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { serviceErrorText } from "@/services/vault";
import type { ProjectSkillDiffDTO } from "@/services/vault";
import type { SyncReportRow } from "@/components/projects/ProjectSyncReportModal.vue";
import type { useProjectData } from "./useProjectData";
import type { useProjectModals } from "./useProjectModals";
import type { useProjectSkills } from "./useProjectSkills";

type ProjectData = ReturnType<typeof useProjectData>;
type ProjectSkills = ReturnType<typeof useProjectSkills>;
type ProjectModals = ReturnType<typeof useProjectModals>;

export function useProjectSync(data: ProjectData, projectSkills: ProjectSkills, modals: ProjectModals) {
  const ui = useUiStore();
  const vault = useVault();
  const { current, skills, agentsForSkill, agentName, agentIcon, agentShort, agentColor } = data;
  const { modal, closeModal } = modals;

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
          // 循环内不逐条重拉整库/项目关系，结束后统一刷一次（否则 N 条 = 2N 次全量刷新）。
          const result = await vault.importProjectSkill({ projectId: current.value.id, agentId: item.agentId, slug: item.slug, update: true }, false);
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
          const result = await vault.distributeProject(current.value.id, [item.skillId], vault.distributeMode, {}, false);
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
      if (ok) await vault.refreshViewData("all");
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

  return {
    syncSkill,
    syncAgent,
    syncDiff,
    syncBusy,
    syncAgents,
    loadSyncDiff,
    checkingCopies,
    syncReport,
    syncReportOpen,
    checkProjectCopies,
    syncAllProjectCopies,
    retryProjectSync,
    openProjectSync,
    closeSync,
    applySync,
  };
}
