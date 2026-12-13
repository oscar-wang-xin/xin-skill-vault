/**
 * Agent 页「目录里的 Skill」列表：搜索、排序、两种状态筛选，以及全选状态。
 *
 * 选中集合仍由页面持有（批量导入、批量链接要直接改它），这里只读取。
 */
import { computed, ref, type ComputedRef } from "vue";

import { t } from "@/i18n";
import type { AgentDirEntry } from "@/services/vault";

export type EntrySort = "name" | "status" | "size" | "path";
export type VaultFilter = "all" | "managed" | "unmanaged";
export type LinkFilter = "all" | "linked" | "unlinked" | "invalid";

/**
 * 导入 Agent 技能时的 update 参数：库中已有同名 slug 才是「更新旧副本」。
 *
 * 写成固定的 true 会让库里还没有的技能直接报「技能库里没有可更新的技能」，
 * 这正是「未入库」条目选链接方式导入时失败的原因。
 */
export const importNeedsUpdate = (slug: string, vaultSlugs: Iterable<string>) => {
  for (const known of vaultSlugs) if (known === slug) return true;
  return false;
};

export const entrySortOptions = (): { value: EntrySort; label: string }[] => [
  { value: "name", label: t("agents.sort_name") },
  { value: "status", label: t("agents.sort_status") },
  { value: "size", label: t("agents.sort_size") },
  { value: "path", label: t("agents.sort_path") },
];

const nameCollator = new Intl.Collator("zh-Hans-CN", { numeric: true, sensitivity: "base" });

export const entryVaultLabel = (entry: AgentDirEntry) => (entry.managed ? t("agents.vault_managed") : t("agents.vault_unmanaged"));
export const entryVaultClass = (entry: AgentDirEntry) => (entry.managed ? "success" : "outline");

export const entryLinkLabel = (entry: AgentDirEntry) => {
  if (entry.status === "invalid") return t("agents.link_invalid");
  if (entry.status === "foreign-link") return t("agents.link_foreign");
  // 副本与技能库对不上：Agent 里那份还是旧内容。
  if (entry.status === "changed") return t("agents.version_mismatch");
  return entry.linked ? t("agents.link_linked") : t("agents.link_unlinked");
};

export const entryLinkClass = (entry: AgentDirEntry) => {
  if (entry.status === "invalid") return "danger";
  if (entry.status === "foreign-link") return "warn";
  if (entry.status === "changed") return "warn";
  return entry.linked ? "success" : "outline";
};

/** 目录条目是否处于禁用态：`.disabled` 副本或后端标记的 disabled。 */
export const entryDisabled = (entry: AgentDirEntry) => !!entry.disabled || entry.status === "disabled";

export interface EntryAgent {
  id: string;
  name: string;
  path: string;
}

/**
 * 条目所属的 Agent。优先用扫描结果里的 agentId / agentName / agentPath，
 * 避免页面切换 Agent 或重扫后，拿“当前选中项”去操作旧条目而找错目录。
 */
export const entryAgent = (entry: AgentDirEntry, fallback: EntryAgent): EntryAgent => ({
  id: entry.agentId || fallback.id,
  name: entry.agentName || fallback.name,
  path: entry.agentPath || fallback.path,
});

/** 目录名与 SKILL.md 名称不同时才显示 slug。 */
export const showEntrySlug = (entry: AgentDirEntry) =>
  Boolean(entry.slug) && entry.slug.toLowerCase() !== entry.name.toLowerCase();

export const entrySize = (bytes?: number) => {
  if (!bytes || bytes <= 0) return "—";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
};

export interface AgentEntryListOptions {
  entries: ComputedRef<AgentDirEntry[]>;
  isChecked: (id: string) => boolean;
}

export function useAgentEntryList({ entries, isChecked }: AgentEntryListOptions) {
  const entryQuery = ref("");
  const entrySortBy = ref<EntrySort>("name");
  const entrySortDir = ref<"asc" | "desc">("asc");
  const sortMenuOpen = ref(false);
  const sortMenuRef = ref<HTMLElement | null>(null);

  const vaultFilter = ref<VaultFilter>("all");
  const linkFilter = ref<LinkFilter>("all");
  const filterMenuOpen = ref(false);
  const filterMenuRef = ref<HTMLElement | null>(null);

  const chooseEntrySort = (value: EntrySort) => {
    entrySortBy.value = value;
    sortMenuOpen.value = false;
  };

  const toggleEntrySortDir = () => {
    entrySortDir.value = entrySortDir.value === "asc" ? "desc" : "asc";
  };

  const setVaultFilter = (value: VaultFilter) => {
    vaultFilter.value = value;
  };

  const setLinkFilter = (value: LinkFilter) => {
    linkFilter.value = value;
  };

  const clearEntryFilters = () => {
    vaultFilter.value = "all";
    linkFilter.value = "all";
    filterMenuOpen.value = false;
  };

  const entryFilterCount = computed(
    () => (vaultFilter.value === "all" ? 0 : 1) + (linkFilter.value === "all" ? 0 : 1),
  );

  const visibleDirectoryEntries = computed<AgentDirEntry[]>(() => {
    const query = entryQuery.value.trim().toLowerCase();
    const list = entries.value.filter((entry) => {
      if (vaultFilter.value === "managed" && !entry.managed) return false;
      if (vaultFilter.value === "unmanaged" && entry.managed) return false;
      if (linkFilter.value === "linked" && !entry.linked) return false;
      if (linkFilter.value === "unlinked" && (entry.linked || entry.status === "invalid")) return false;
      if (linkFilter.value === "invalid" && entry.status !== "invalid") return false;
      if (!query) return true;
      return [entry.name, entry.slug, entry.path, entry.detail, entryVaultLabel(entry), entryLinkLabel(entry)]
        .filter(Boolean)
        .join(" ")
        .toLowerCase()
        .includes(query);
    });

    const direction = entrySortDir.value === "asc" ? 1 : -1;
    return [...list].sort((a, b) => {
      let diff: number;
      if (entrySortBy.value === "status") {
        diff = `${entryVaultLabel(a)} ${entryLinkLabel(a)}`.localeCompare(
          `${entryVaultLabel(b)} ${entryLinkLabel(b)}`,
          "zh-Hans-CN",
        );
      } else if (entrySortBy.value === "size") {
        diff = (a.sizeBytes ?? 0) - (b.sizeBytes ?? 0);
      } else if (entrySortBy.value === "path") {
        diff = a.path.localeCompare(b.path, "zh-Hans-CN", { numeric: true });
      } else {
        diff = nameCollator.compare(a.name, b.name) || a.slug.localeCompare(b.slug);
      }
      return diff * direction;
    });
  });

  const allVisibleSelected = computed(
    () => visibleDirectoryEntries.value.length > 0 && visibleDirectoryEntries.value.every((entry) => isChecked(entry.id)),
  );
  const someVisibleSelected = computed(
    () => !allVisibleSelected.value && visibleDirectoryEntries.value.some((entry) => isChecked(entry.id)),
  );

  return {
    entryQuery,
    entrySortBy,
    entrySortDir,
    sortMenuOpen,
    sortMenuRef,
    chooseEntrySort,
    toggleEntrySortDir,
    vaultFilter,
    linkFilter,
    filterMenuOpen,
    filterMenuRef,
    entryFilterCount,
    setVaultFilter,
    setLinkFilter,
    clearEntryFilters,
    visibleDirectoryEntries,
    allVisibleSelected,
    someVisibleSelected,
  };
}