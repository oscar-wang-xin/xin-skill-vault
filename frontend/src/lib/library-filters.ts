/**
 * 技能库的筛选、搜索与排序状态。
 *
 * 从 LibraryView 里抽出来：页面只剩渲染与交互，规则集中在这里，
 * 可以直接用假数据测（此前这段逻辑混在 2600 行的视图里，没有测试）。
 */
import { computed, ref, watch, type ComputedRef, type Ref } from "vue";

import { t } from "@/i18n";

import type { Skill } from "@/lib/types";

export type LibTab = "mine" | "favorites" | "scan" | "groups";
export type RepoFilter = "all" | "distributed" | "none" | "update" | "disabled" | "favorite";
export type SortBy = "name" | "updated" | "source" | "agents";
export type SortDir = "asc" | "desc";
export type ViewMode = "list" | "grid";
export type ScanFilter = "all" | "new" | "changed" | "ignored";

/** 首屏与筛选变化后一次渲染的条数，滚动到底再追加。 */
export const PAGE_LIMIT = 200;

/** 来源排序的权重：市场在前，自建在后，未知来源排最后。 */
const SOURCE_RANK: Record<string, number> = {
  market: 0,
  scan: 1,
  github: 2,
  url: 3,
  zip: 4,
  ai: 5,
};

/** 目录名是主名称；SKILL.md 里的 name 作为后面的名称标签。 */
export const folderName = (skill: Skill) => skill.slug || skill.name;

export interface LibraryFilterOptions {
  skills: ComputedRef<Skill[]>;
  /** 当前页签：收藏页签固定只显示收藏，状态筛选只在「我的」生效。 */
  tab: Ref<LibTab>;
  hasUpdate: (skill: Skill) => boolean;
}

export function useLibraryFilters({ skills, tab, hasUpdate }: LibraryFilterOptions) {
  const filter = ref<RepoFilter>("all");
  const query = ref("");
  const tagFilter = ref("all");
  const sortBy = ref<SortBy>("updated");
  const sortDir = ref<SortDir>("desc");
  const viewMode = ref<ViewMode>("list");
  const pageLimit = ref(PAGE_LIMIT);

  // 切到收藏页签时固定筛选条件；切回来若还停在「已收藏」就恢复「全部」。
  watch(tab, (next) => {
    if (next === "favorites") {
      filter.value = "favorite";
    } else if (next === "mine" && filter.value === "favorite") {
      filter.value = "all";
    }
  });

  const nAll = computed(() => skills.value.length);
  const nDist = computed(() => skills.value.filter((item) => (item.agents || []).length > 0).length);
  const nUpdate = computed(() => skills.value.filter((item) => hasUpdate(item)).length);
  const nDisabled = computed(() => skills.value.filter((item) => !item.enabled).length);
  const nFavorite = computed(() => skills.value.filter((item) => item.favorite).length);

  const repoFilters = computed<{ id: RepoFilter; label: string; n: number }[]>(() => [
    { id: "all", label: t("library.filter_all"), n: nAll.value },
    { id: "distributed", label: t("library.filter_distributed"), n: nDist.value },
    { id: "none", label: t("library.filter_none"), n: nAll.value - nDist.value },
    { id: "update", label: t("library.filter_update"), n: nUpdate.value },
    { id: "disabled", label: t("library.filter_disabled"), n: nDisabled.value },
    { id: "favorite", label: t("library.filter_favorite"), n: nFavorite.value },
  ]);

  const tagOptions = computed(() => {
    const set = new Set<string>();
    for (const skill of skills.value) for (const tag of skill.tags) set.add(tag);
    return [...set].sort((a, b) => a.localeCompare(b, "zh-Hans-CN"));
  });

  /**
   * 搜索用的规范化文本：标题 / 目录名 / 描述 / 标签拼一次并统一转小写。
   *
   * 原来只有 name 转了大小写，slug、desc、tags 拿原始大小写去匹配已经小写的
   * needle —— 描述里写 `PDF`、标签写 `Official` 的技能永远搜不到。
   * 拼好的 haystack 随技能对象变化重算，不再每次按键对整库做 toLowerCase。
   */
  const haystacks = computed(() => {
    const map = new Map<string, string>();
    for (const skill of skills.value) {
      map.set(
        skill.id,
        [skill.name, skill.slug, skill.desc, ...(skill.tags ?? [])].join("\u0000").toLowerCase(),
      );
    }
    return map;
  });

  const visibleSkills = computed(() => {
    let list = tab.value === "favorites" ? skills.value.filter((item) => item.favorite) : skills.value.slice();
    if (tab.value === "mine") {
      if (filter.value === "distributed") list = list.filter((item) => item.agents.length > 0);
      if (filter.value === "none") list = list.filter((item) => item.agents.length === 0);
      if (filter.value === "update") list = list.filter((item) => hasUpdate(item));
      if (filter.value === "favorite") list = list.filter((item) => item.favorite);
      if (filter.value === "disabled") list = list.filter((item) => !item.enabled);
    }
    if (tagFilter.value !== "all") list = list.filter((item) => item.tags.includes(tagFilter.value));

    const needle = query.value.trim().toLowerCase();
    if (needle) {
      const hay = haystacks.value;
      list = list.filter((item) => (hay.get(item.id) ?? "").includes(needle));
    }

    const direction = sortDir.value === "desc" ? -1 : 1;
    const by = sortBy.value;
    list.sort((a, b) => {
      let delta = 0;
      if (by === "name") delta = folderName(a).localeCompare(folderName(b), "zh-Hans-CN");
      else if (by === "updated") delta = (b.updatedAt ?? 9999) - (a.updatedAt ?? 9999);
      else if (by === "source") delta = (SOURCE_RANK[a.source] ?? 9) - (SOURCE_RANK[b.source] ?? 9);
      else if (by === "agents") delta = a.agents.length - b.agents.length;
      // 同权重时按目录名排，避免刷新后顺序漂移
      if (delta === 0) delta = folderName(a).localeCompare(folderName(b), "zh-Hans-CN");
      return delta * direction;
    });

    return list;
  });

  const displayedSkills = computed(() => visibleSkills.value.slice(0, pageLimit.value));
  const remainingSkills = computed(() =>
    Math.max(0, visibleSkills.value.length - displayedSkills.value.length),
  );

  watch([filter, tagFilter, query, viewMode], () => {
    pageLimit.value = PAGE_LIMIT;
  });

  const loadMore = () => {
    pageLimit.value += PAGE_LIMIT;
  };

  /** 从别的页面带 `?q=` 进来时预填搜索，并回到「我的」。 */
  const applyQuery = (raw: string) => {
    tab.value = "mine";
    filter.value = "all";
    query.value = raw;
  };

  return {
    filter,
    query,
    tagFilter,
    sortBy,
    sortDir,
    viewMode,
    pageLimit,
    nAll,
    nDist,
    nUpdate,
    nDisabled,
    nFavorite,
    repoFilters,
    tagOptions,
    visibleSkills,
    displayedSkills,
    remainingSkills,
    loadMore,
    applyQuery,
  };
}