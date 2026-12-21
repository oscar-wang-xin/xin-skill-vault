/**
 * 技能库「组合」页签：分组列表的搜索排序、编辑弹层与整组动作。
 *
 * 组合里的技能 id 只保留仍然存在于技能库的部分（已删除的技能自动忽略），
 * 分组数据本身仍在 store 里，这里只读写。
 */
import { computed, ref } from "vue";

import { t } from "@/i18n";
import type { GroupDraft } from "@/components/library/LibraryGroupEditor.vue";
import { withBatchProgress } from "@/lib/batch-progress";
import { confirmAction } from "@/lib/confirm";
import type { SortDir } from "@/lib/library-filters";
import type { Skill, SkillGroup } from "@/lib/types";
import { serviceErrorText } from "@/services/vault";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

export interface LibraryGroupsOptions {
  /** 技能库列表（store 里的响应式数组）。 */
  skills: Skill[];
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
}

export function useLibraryGroups({ skills, ui, vault }: LibraryGroupsOptions) {
  /** 唯一数据源：分组由 store 持有，页面只读。 */
  const groups = computed(() => vault.groups);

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

  return {
    groups,
    groupQuery,
    groupSortBy,
    groupSortDir,
    visibleGroups,
    groupSkillIds,
    toggleGroupSortDir,
    groupEditor,
    groupDetail,
    groupPicker,
    groupPickerBusy,
    newGroup,
    editGroup,
    saveGroup,
    openGroup,
    openGroupPicker,
    openGroupSkillPicker,
    openGroupSkill,
    saveGroupSkills,
    removeGroupSkill,
    deleteGroup,
    distributeGroup,
    applyGroupToAgents,
  };
}
