/**
 * 项目页的技能分发与勾选：把技能分发给 Agent、移除分发、批量删除。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import { beginBatchProgress, finishBatchProgress, updateBatchProgress } from "@/lib/batch-progress";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { serviceErrorText } from "@/services/vault";
import type { ProjectRec, useProjectData } from "./useProjectData";

type ProjectData = ReturnType<typeof useProjectData>;

export function useProjectSkills(data: ProjectData) {
  const ui = useUiStore();
  const vault = useVault();
  const { current, pModes, projectId, agentsWithout, agentsExcept, skills } = data;

  const distributeProjectSkills = async (ids: string[]) => {
    if (!ids.length) return;
    const result = await vault.distributeProject(
      current.value.id,
      ids,
      vault.distributeMode,
      pModes.value[current.value.id] ?? {},
    );
    // 后端不可用时返回 null：以前这里静默结束，用户以为分发成功了。
    if (!result) {
      ui.toast(
        t("projects.toast_distribute_failed", {
          count: ids.length,
          error: serviceErrorText(t("projects.backend_unavailable")),
        }),
        "warn",
      );
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length > 0) {
      ui.toast(t("projects.toast_distribute_failed", { count: errors.length, error: errors[0]?.message ?? "" }), "warn");
    }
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

  return {
    distributeProjectSkills,
    removeProjectSkills,
    checked,
    isChecked,
    selectedCount,
    dropSkill,
    openProject,
    toggleCheck,
    checkAll,
    checkNone,
    removeSkill,
    batchRemove,
    openDetail,
  };
}
