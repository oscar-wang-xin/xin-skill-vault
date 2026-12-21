/**
 * Agent 页「目录条目」的勾选与批量目标计算。
 *
 * 列表的搜索、排序、两种筛选与全选状态由 lib/agent-entry-list 提供；
 * 选中集合由这里持有，并把「选中条目 → 技能库 Skill」的映射算好给页面用。
 */
import { computed, ref, watch, type ComputedRef } from "vue";

import { useAgentEntryList } from "@/lib/agent-entry-list";
import type { Skill } from "@/lib/types";
import type { AgentDirEntry } from "@/services/vault";

export interface AgentDirEntriesOptions {
  /** 当前 Agent 目录扫描到的全部条目。 */
  entries: ComputedRef<AgentDirEntry[]>;
  /** 当前 Agent 的技能列表，用于把条目映射回技能库里的 Skill。 */
  skills: ComputedRef<Skill[]>;
  /** 技能库勾选状态（由 useAgentSkillScope 持有）。 */
  isChecked: (id: string) => boolean;
}

export function useAgentDirEntries({ entries, skills, isChecked }: AgentDirEntriesOptions) {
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
  } = useAgentEntryList({ entries, isChecked: isDirChecked });

  watch(
    () => entries.value.map((entry) => entry.id).join("|"),
    () => {
      const ids = new Set(entries.value.map((entry) => entry.id));
      dirChecked.value = dirChecked.value.filter((id) => ids.has(id));
    },
  );

  const selectedDirEntries = computed(() =>
    entries.value.filter((entry) => isDirChecked(entry.id)),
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

  return {
    dirChecked,
    isDirChecked,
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
    selectedDirEntries,
    selectedVaultSkills,
    deleteSelectedSkills,
    deleteSelectedCount,
    toggleDirEntry,
    selectAllDirEntries,
    clearDirSelection,
    toggleVisibleSelection,
  };
}
