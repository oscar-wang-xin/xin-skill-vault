<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 技能库：仓库、发现与组合三个页签，支持搜索、筛选、批量操作与导出。
 *
 * 逻辑分层：筛选排序与工具栏在 lib/（library-filters、library-toolbar），
 * Agent 索引、勾选、发现、组合与仓库动作在 composables/library/ 下，页面只负责拼装与渲染。
 */
import { computed, onMounted, ref, watch } from "vue";
import { useRoute } from "vue-router";

import type { AgentDot } from "@/components/library/SkillRow.vue";
import { useLibraryActions } from "@/composables/library/useLibraryActions";
import { useLibraryAgents } from "@/composables/library/useLibraryAgents";
import { useLibraryFindings } from "@/composables/library/useLibraryFindings";
import { useLibraryGroups } from "@/composables/library/useLibraryGroups";
import { useLibrarySelection } from "@/composables/library/useLibrarySelection";
import { useMarketUpdates } from "@/composables/useMarketUpdates";
import { isPendingKey, isRunningKey } from "@/lib/skill-update-queue";
import {
  useLibraryFilters,
  type LibTab,
} from "@/lib/library-filters";
import { useLibraryToolbar } from "@/lib/library-toolbar";
import { VAULT_ROOT } from "@/lib/paths";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import CompareModal from "@/components/CompareModal.vue";
import SkillsHealthModal from "@/components/SkillsHealthModal.vue";
import LibraryIgnoreModal from "@/components/library/LibraryIgnoreModal.vue";
import LibraryGroupEditor from "@/components/library/LibraryGroupEditor.vue";
import GroupDetailModal from "@/components/library/GroupDetailModal.vue";
import GroupSkillPicker from "@/components/library/GroupSkillPicker.vue";
import URLInstallModal from "@/components/library/URLInstallModal.vue";
import SkillRow from "@/components/library/SkillRow.vue";
import SkillCard from "@/components/library/SkillCard.vue";
import LibraryFilterChips from "@/components/library/LibraryFilterChips.vue";
import LibraryScanPanel from "@/components/library/LibraryScanPanel.vue";
import LibraryGroupsPanel from "@/components/library/LibraryGroupsPanel.vue";
import LibraryBulkBar from "@/components/library/LibraryBulkBar.vue";

const ui = useUiStore();
const vault = useVault();
const route = useRoute();
vault.seedSampleData();

/** 唯一数据源：市场安装、分发结果都写在这里 */
const skills = vault.skills;
const agents = computed(() => vault.agents);

/* ---------------- 通用 ---------------- */
const { dotsOf, toggleAgent, detectedAgents } = useLibraryAgents({ agents, ui, vault });

/* ---------------- 可更新（上游提交比对） ---------------- */
// 市场可更新状态：检查与单个更新都交给 composable，页面只管布局。
// hasUpdate 按上游提交 SHA 比对（lib/market-updates），不看版本号。
const {
  updatingSkillId,
  checkingUpdates,
  hasUpdate,
  checkSkillUpdates,
  applySkillUpdate,
  batchUpdating,
  applyAllSkillUpdates,
} = useMarketUpdates({
    skills: computed(() => skills),
    toast: (text, tone) => ui.toast(text, tone),
    updateItem: (item) => vault.updateMarketItem(item),
  });

/* ---------------- 页签 ---------------- */
const skillTab = ref<LibTab>("mine");
/** 收藏页签和技能库共用同一份列表，只固定筛选条件。 */
const isVaultTab = computed(() => skillTab.value === "mine" || skillTab.value === "favorites");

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

/**
 * 列表行的 Agent 圆点按行缓存（同 PromptsView cardRows / AgentsView entryIndex）。
 *
 * 圆点对象在模板里现算的话，勾选、hover、进度更新都会重跑整表并造出一批新对象，
 * SkillRow 的 props 每次都变（哪怕内容一样），白白重渲染。
 */
const rowDots = computed(() => {
  const map = new Map<string, AgentDot[]>();
  for (const s of displayedSkills.value) map.set(s.id, dotsOf(s.agents.slice(0, 3)));
  return map;
});
const dotsFor = (s: Skill): AgentDot[] => rowDots.value.get(s.id) ?? [];

const toggleSortDir = () => {
  sortDir.value = sortDir.value === "asc" ? "desc" : "asc";
};

/** 勾选集合与批量动作（启停 / 删除 / 打标签）。 */
const {
  libChecked,
  isChecked,
  checkedSkills,
  checkedCount,
  distributableCheckedCount,
  toggleCheck,
  selectAll,
  selectNone,
  distributeSelected,
  bulkSetEnabled,
  bulkDelete,
  bulkTag,
} = useLibrarySelection({ skills, visibleSkills, ui, vault });

/** 单条动作与仓库级动作：启停 / 收藏 / 删除 / 导入导出 / 刷新 / URL 安装。 */
const {
  refreshing,
  healthOpen,
  urlInstallOpen,
  urlInput,
  urlInstalling,
  urlStatus,
  urlInstallTitle,
  openURLInstall,
  installFromURL,
  importSkills,
  refresh,
  openRepo,
  exportSelected,
  toggleFavorite,
  toggleSkill,
  deleteSkillFromVault,
} = useLibraryActions({
  ui,
  vault,
  checkedSkills,
  checkedCount,
  detectedAgents,
  nAll,
  nUpdate,
  checkSkillUpdates,
});

/* ---------------- 发现 ---------------- */
const {
  scanning,
  scanState,
  compareTarget,
  scanFilter,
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
} = useLibraryFindings({ ui, vault });

/* ---------------- 组合 ---------------- */
const {
  groups,
  groupQuery,
  groupSortBy,
  groupSortDir,
  visibleGroups,
  toggleGroupSortDir,
  groupEditor,
  groupDetail,
  groupPicker,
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
} = useLibraryGroups({ skills, ui, vault });

const activeSkillId = computed<string>(() => ui.drawerSkill?.id ?? "");

watch(skillTab, (tab) => {
  if (tab !== "scan") compareTarget.value = null;
  if (tab === "favorites") libChecked.value.clear();
});

/** 从市场安装成功后的链接进入时，用 slug 预填搜索。 */
const applyRouteQuery = () => {
  const raw = route.query.q;
  const q = Array.isArray(raw) ? raw[0] : raw;
  if (typeof q !== "string" || !q.trim()) return;
  applyQuery(q.trim());
};

const openRow = (e: Event, skill: Skill) => {
  // 先让行自己拿到焦点：抽屉关闭时焦点陷阱才知道该还给谁
  (e.currentTarget as HTMLElement | null)?.focus();
  // 抽屉的「上一个 / 下一个」用完整筛选结果，而不是当前渲染的一页，
  // 否则第 200 条之后按「下一个」会停住，与列表范围不一致。
  ui.openSkill(skill, visibleSkills.value);
};

onMounted(() => {
  applyRouteQuery();
  if (!vault.backendLoaded) void vault.refreshFromBackend();
});

watch(() => route.query.q, applyRouteQuery);

watch(
  () => vault.backendLoaded,
  (ready) => {
    if (ready) void checkSkillUpdates();
  },
  { immediate: true },
);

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
              <button
                class="btn"
                type="button"
                :disabled="!nUpdate || batchUpdating"
                :title="batchUpdating ? $t('library.update_all_running') : nUpdate ? $t('library.update_all_tip', { count: nUpdate }) : $t('library.no_updatable_skills')"
                :aria-label="$t('library.update_all_aria', { count: nUpdate })"
                @click="applyAllSkillUpdates"
              >
                <span :class="batchUpdating ? 'spin' : ''"><AppIcon name="update" :size="14" /></span>
                {{ batchUpdating ? $t("library.updating") : $t("library.update") }}
              </button>
              <button class="btn" type="button" :disabled="refreshing" :title="checkingUpdates ? $t('library.checking_updates') : $t('library.rescan_hint')" @click="refresh" :aria-label="$t('library.rescan_the_local_agent')">
                <span :class="refreshing ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
                {{ refreshing ? $t("library.refreshing") : $t("library.refresh") }}
              </button>
              <button class="btn" type="button" :title="$t('health.open_hint')" @click="healthOpen = true">
                <AppIcon name="shield" :size="14" /> {{ $t("health.short") }}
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
                <button class="btn icon-only" type="button" :title="$t('health.open_hint')" :aria-label="$t('health.short')" @click="healthOpen = true">
                  <AppIcon name="shield" :size="14" />
                </button>
                <button class="btn icon-only" type="button" :title="$t('library.import_from_the_market_url_compressed_package_or_local_directory')" @click="importSkills" :aria-label="$t('library.import_from_the_market_url_compressed_package_or_local_directory')">
                  <AppIcon name="upload" :size="14" />
                </button>
                <button
                  class="btn icon-only"
                  type="button"
                  :disabled="!nUpdate || batchUpdating"
                  :title="batchUpdating ? $t('library.update_all_running') : nUpdate ? $t('library.update_all_tip', { count: nUpdate }) : $t('library.no_updatable_skills')"
                  :aria-label="$t('library.update_all_aria', { count: nUpdate })"
                  @click="applyAllSkillUpdates"
                >
                  <span :class="batchUpdating ? 'spin' : ''"><AppIcon name="update" :size="14" /></span>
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
            :disabled="!nUpdate || batchUpdating"
            :title="batchUpdating ? $t('library.update_all_running') : nUpdate ? $t('library.update_all_tip', { count: nUpdate }) : $t('library.no_updatable_skills')"
            :aria-label="$t('library.update_all_aria', { count: nUpdate })"
            @click="applyAllSkillUpdates"
          >
            <span :class="batchUpdating ? 'spin' : ''"><AppIcon name="update" :size="14" /></span>
            {{ batchUpdating ? $t("library.updating") : $t("library.update") }}
          </button>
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
              :updating="updatingSkillId === s.id || isRunningKey(s.slug || s.id)"
              :queued="isPendingKey(s.slug || s.id)"
              :update-available="hasUpdate(s)"
              :agents="agents"
              @open="ui.openSkill(s, visibleSkills)"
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
              :updating="updatingSkillId === s.id || isRunningKey(s.slug || s.id)"
              :queued="isPendingKey(s.slug || s.id)"
              :update-available="hasUpdate(s)"
              :dots="dotsFor(s)"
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

    <SkillsHealthModal :open="healthOpen" @close="healthOpen = false" />

    <CompareModal
      v-if="compareTarget"
      :finding="compareTarget.finding"
      :agent-name="compareTarget.agentName"
      :agent-path="compareTarget.agentPath"
      @close="compareTarget = null"
      @resolved="scanAgents"
    />
</template>

<style scoped src="./LibraryView.css"></style>

