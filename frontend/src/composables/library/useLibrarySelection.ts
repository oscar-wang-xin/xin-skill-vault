/**
 * 技能库的勾选集合与批量动作入口。
 *
 * 勾选状态用 Set 存（按 id 查是 O(1)），技能列表变化时自动剔除已删除的 id；
 * 批量启停 / 删除 / 打标签交给 lib 里的 useLibraryBulk，这里只接上选择与提示。
 */
import { computed, ref, watch, type ComputedRef } from "vue";

import { t } from "@/i18n";
import {
  bulkDelete as bulkDeleteAction,
  bulkSetEnabled as bulkSetEnabledAction,
  bulkTag as bulkTagAction,
  type LibraryBulkContext,
} from "@/composables/useLibraryBulk";
import type { Skill } from "@/lib/types";
import type { useUiStore } from "@/stores/ui";
import type { useVault } from "@/stores/vault";

export interface LibrarySelectionOptions {
  /** 技能库列表（store 里的响应式数组）。 */
  skills: Skill[];
  /** 当前筛选结果，供「全选本页」并入已选。 */
  visibleSkills: ComputedRef<Skill[]>;
  ui: ReturnType<typeof useUiStore>;
  vault: ReturnType<typeof useVault>;
}

export function useLibrarySelection({ skills, visibleSkills, ui, vault }: LibrarySelectionOptions) {
  const libChecked = ref<Set<string>>(new Set());

  const checkedSkills = computed(() => skills.filter((s) => libChecked.value.has(s.id)));
  const checkedCount = computed(() => checkedSkills.value.length);
  const distributableChecked = computed(() => checkedSkills.value.filter((s) => s.enabled));
  const distributableCheckedCount = computed(() => distributableChecked.value.length);

  const isChecked = (id: string) => libChecked.value.has(id);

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

  const bulkContext: LibraryBulkContext = {
    get checkedSkills() {
      return checkedSkills.value;
    },
    get checkedCount() {
      return checkedCount.value;
    },
    selectNone,
    toast: (message, tone) => ui.toast(message, tone),
    vault,
  };

  const bulkSetEnabled = (enabled: boolean) => bulkSetEnabledAction(bulkContext, enabled);
  const bulkDelete = () => bulkDeleteAction(bulkContext);
  const bulkTag = () => bulkTagAction(bulkContext);

  return {
    libChecked,
    isChecked,
    checkedSkills,
    checkedCount,
    distributableChecked,
    distributableCheckedCount,
    toggleCheck,
    selectAll,
    selectNone,
    distributeSelected,
    bulkSetEnabled,
    bulkDelete,
    bulkTag,
  };
}
