<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentHead from "@/components/agents/AgentHead.vue";
import AgentBatchBar from "@/components/agents/AgentBatchBar.vue";
import AgentSkillList from "@/components/agents/AgentSkillList.vue";
import AgentBulkBar from "@/components/agents/AgentBulkBar.vue";
import AgentRail from "@/components/agents/AgentRail.vue";
import AgentDirToolbar from "@/components/agents/AgentDirToolbar.vue";
import AgentDirSkillList from "@/components/agents/AgentDirSkillList.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import type { Skill } from "@/lib/types";
import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import { useAgentEntryActions } from "@/composables/useAgentEntryActions";
import { useAgentDialogs } from "@/composables/agents/useAgentDialogs";
import { useAgentDirEntries } from "@/composables/agents/useAgentDirEntries";
import { useAgentOperations } from "@/composables/agents/useAgentOperations";
import { useAgentSkillScope } from "@/composables/agents/useAgentSkillScope";
import { useResizableWidth } from "@/composables/useResizableWidth";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";

/**
 * Agent 页：左侧是 Agent 目录，右侧是这个目录里安装的技能。
 * 页面结构：
 * .view-head / .agent-body / .agent-layout / .agent-side / .agent-main
 * / .ag-head / .ag-bar / .ag-list / .ag-table / .ag-row / .ag-cards
 * 切换、勾选、模式、移除、导入都只改组件本地状态（当前只在界面内生效）。
 *
 * 逻辑分层：当前 Agent 的技能与行状态在 useAgentSkillScope，目录条目勾选在
 * useAgentDirEntries，弹层在 useAgentDialogs，写操作在 useAgentOperations。
 */

const ui = useUiStore();
const previewMode = import.meta.env.DEV;
const vault = useVault();
vault.seedSampleData();

/* ---------- 技能：本地增删 + 每 Agent 模式覆盖 ---------- */

const {
  removed,
  extra,
  modes,
  checked,
  viewMode,
  rowKey,
  skillsOf,
  countOf,
  targets,
  agentId,
  agentBooted,
  rememberAgent,
  current,
  detectedCount,
  skills,
  directoryEntries,
  hasSkills,
  openAgentEntry,
  isChecked,
  selectedCount,
  toggleCheck,
  checkAll,
  checkNone,
  setView,
  modeOf,
  modeLabel,
  installedAtOf,
  statusOf,
} = useAgentSkillScope({ ui, vault });

/* ---------- 目录条目：勾选与筛选 ---------- */
const {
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
  toggleVisibleSelection,
} = useAgentDirEntries({ entries: directoryEntries, skills, isChecked });

/* ---------- 目录条目的单条动作 ---------- */
const {
  busyEntry,
  toggleAgentEntry,
  deleteAgentEntry,
  linkAgentEntry,
  unlinkEntry,
  unlinkMode,
  unlinkBusy,
  openUnlink,
  closeUnlink,
  confirmUnlink,
} = useAgentEntryActions({
  current: () => current.value,
  toast: (message, tone) => ui.toast(message, tone),
  drawerShows: (agentId, slug) => ui.drawerAgent?.id === agentId && ui.drawerSkill?.slug === slug,
  closeDrawer: () => ui.closeSkill(),
  vault,
});

/* ---------- 弹层：新增 / 编辑 Agent、添加技能、扫描发现 ---------- */
const {
  modal,
  draftName,
  draftPath,
  picked,
  skillQuery,
  addMode,
  addSkillBusy,
  closeModal,
  openNewAgent,
  openEditAgent,
  openCurrentAgentDir,
  openAddSkill,
  submitAgent,
  scanning,
  scanErrorPaths,
  showScanErrors,
  dismissScanErrors,
  discovered,
  scanHost,
  addDiscovered,
  addAllDiscovered,
  addableSkills,
  allAddableSelected,
  someAddableSelected,
  toggleAllAddable,
  submitAddSkill,
} = useAgentDialogs({
  ui,
  vault,
  previewMode,
  current,
  agentId,
  rememberAgent,
  checked,
  extra,
  removed,
  skillsOf,
});

/* ---------- 写操作：切换、模式、导入导出、批量删除、同步与修复 ---------- */
const {
  selectAgent,
  loadModes,
  toggleMode,
  pendingImport,
  importChoice,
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
} = useAgentOperations({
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
});

const openDetail = (s: Skill) => ui.openSkill(s);

/* ---------- 左栏宽度拖拽 ---------- */

const {
  width: sideW,
  start: startResize,
  stop: stopResize,
  reset: resetSide,
} = useResizableWidth({ initial: 248, min: 190, max: 420 });

/* ---------- 主区宽度：决定紧凑布局 ---------- */

const agentMainEl = ref<HTMLElement | null>(null);
const skillListW = ref(0);
let skillRo: ResizeObserver | null = null;
/**
 * 未测量到宽度时按「窄」处理：宁可先给紧凑布局，也不要因为
 * window.innerWidth 偏大而闪一下宽版再跳回紧凑版。
 */
const compactListMode = computed(() => skillListW.value < 900);
const compactToolbar = computed(() => skillListW.value < 960);
const compactHeader = computed(() => skillListW.value < 900);

watch(agentMainEl, (el) => {
  skillRo?.disconnect();
  skillRo = null;
  if (!el) return;
  skillListW.value = el.clientWidth;
  // 与初始值保持同一测量基准：contentRect 已扣掉内边距，会偏小。
  skillRo = new ResizeObserver(() => {
    const width = el.clientWidth;
    if (width > 0) skillListW.value = width;
  });
  skillRo.observe(el);
});

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") closeModal();
};

// 后端就绪或切换 Agent 时重新扫描。backendLoaded 与 current.id 合在一个 watch 里，
// 首次挂载由 onMounted 负责，这里不再 immediate，避免重复扫一遍目录。
watch(
  () => [vault.backendLoaded, current.value.id] as const,
  () => {
    void loadModes();
    if (vault.backendLoaded) void vault.scanAgentDirs();
  },
);
onMounted(() => {
  // 首次进入 Agent 页以磁盘实际目录为准，避免使用上次探测结果。
  void (async () => {
    await vault.refreshAgentDetection();
    await vault.scanAgentDirs();
  })();
  window.addEventListener("keydown", onKey);
});
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  skillRo?.disconnect();
  stopResize();
});
</script>

<template>
  <div class="view">
    <ViewHead>
      {{ $t("agents.page_summary", { agents: detectedCount, skills: vault.skills.length }) }}
      <template #actions>
        <button
          class="btn"
          type="button"
          :disabled="scanning"
          :data-tip="$t('agents.check_the_common_agent_skill_directory_of_this_machine_and_find_')"
          @click="scanHost"
        >
          <span :class="scanning ? 'spin' : ''"><AppIcon name="refresh" :size="15" /></span>
          {{ scanning ? $t("agents.scanning") : $t("agents.scan_machine") }}
        </button>
        <button class="btn" type="button" :data-tip="$t('agents.register_a_new_agent_and_its_skill_directory')" @click="openNewAgent">
          <AppIcon name="plug" :size="15" /> {{ $t("agents.add_agent") }}
        </button>
      </template>
    </ViewHead>

    <!-- 首次进入先确定 Agent，避免先闪一个错误的技能列表 -->
    <ViewSkeleton
      v-if="!agentBooted"
      variant="panes"
      :count="5"
      class="agent-boot"
      :label="$t('agents.loading')"
    />

    <!-- 一个 Agent 都没有 -->
    <EmptyState
      v-else-if="!targets.length"
      class="empty-tall"
      icon="plug"
      :title="$t('agents.agent_has_not_been_detected')"
      :desc="$t('agents.empty_desc')"
    >
      <button class="btn sm primary empty-action" type="button" @click="openNewAgent">
        <AppIcon name="plus" :size="12" /> {{ $t("agents.add_agent") }}
      </button>
    </EmptyState>

    <div v-if="discovered.length" class="ag-discovered">
      <div class="ag-discovered-head">
        <div>
          <strong>{{ $t("agents.discovered_title") }}</strong>
          <p>{{ $t("agents.discovered_sub") }}</p>
        </div>
        <div class="ag-discovered-actions">
          <button class="btn sm" type="button" @click="discovered = []">{{ $t("agents.discovered_ignore") }}</button>
          <button class="btn sm primary" type="button" @click="addAllDiscovered">{{ $t("agents.discovered_add_all") }}</button>
        </div>
      </div>
      <ul class="ag-discovered-list">
        <li v-for="dir in discovered" :key="dir.path">
          <div class="ag-discovered-main">
            <span class="ag-discovered-name">{{ dir.name }}</span>
            <span class="badge">{{ $t("agents.discovered_count", { count: dir.count }) }}</span>
            <span class="ag-discovered-path mono">{{ dir.path }}</span>
          </div>
          <button class="btn sm" type="button" @click="addDiscovered(dir)">{{ $t("agents.discovered_add") }}</button>
        </li>
      </ul>
    </div>

    <div v-else class="agent-body">
      <div class="agent-layout" :style="{ '--agent-side-w': `${sideW}px` }">
        <AgentRail
          :agents="targets"
          :current-id="current.id"
          :count-of="countOf"
          @select="selectAgent"
        />

        <div
          class="agent-resizer"
          :data-tip="$t('agents.drag_to_adjust_the_left_width_double_click_to_reset')"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section id="agent-skill-layer" ref="agentMainEl" class="agent-main">
          <div v-if="showScanErrors" class="ag-scan-warn" role="status">
            <AppIcon name="alert" :size="14" />
            <span class="ag-scan-warn-text">
              {{ $t("agents.scan_errors", { count: vault.agentScanErrors.length }) }}
              <span class="ag-scan-warn-hint">{{ $t("agents.scan_errors_hint") }}</span>
            </span>
            <span class="ag-scan-warn-paths">{{ scanErrorPaths }}</span>
            <button
              class="ag-scan-warn-close"
              type="button"
              :aria-label="$t('agents.scan_errors_close')"
              :data-tip="$t('agents.scan_errors_close')"
              @click="dismissScanErrors"
            >
              <AppIcon name="x" :size="13" />
            </button>
          </div>

          <AgentHead
            :agent="current"
            :compact="compactHeader"
            :selected-dir-count="selectedDirEntries.length"
            :delete-count="deleteSelectedCount"
            :export-count="selectedVaultSkills.length"
            :bulk-busy="bulkDeleteBusy"
            :repair-busy="repairBusy"
            @edit="openEditAgent"
            @import-selected="importSelectedDirEntries"
            @remove-selected="batchRemove"
            @export-selected="exportSelectedAgent"
            @repair="repairInvalidLinks"
            @refresh="syncAgent"
            @add-skill="openAddSkill"
            @open-dir="openCurrentAgentDir"
          />

          <AgentBatchBar
            v-if="!directoryEntries.length && hasSkills"
            :skill-count="skills.length"
            :mode="current.mode"
            :selected-count="selectedCount"
            :view-mode="viewMode"
            @check-all="checkAll"
            @check-none="checkNone"
            @batch-import="batchImport"
            @set-view="setView"
          />

          <section v-if="directoryEntries.length" class="ag-unmanaged">
            <AgentDirToolbar
              :query="entryQuery"
              :sort-by="entrySortBy"
              :sort-dir="entrySortDir"
              :vault-filter="vaultFilter"
              :link-filter="linkFilter"
              :filter-count="entryFilterCount"
              :total="visibleDirectoryEntries.length"
              :selected-count="selectedDirEntries.length"
              :all-selected="allVisibleSelected"
              :some-selected="someVisibleSelected"
              :compact="compactToolbar"
              :view-mode="viewMode"
              @update:query="entryQuery = $event"
              @update:sort-by="entrySortBy = $event"
              @update:vault-filter="vaultFilter = $event"
              @update:link-filter="linkFilter = $event"
              @clear-filters="clearEntryFilters"
              @toggle-sort-dir="toggleEntrySortDir"
              @toggle-all="toggleVisibleSelection"
              @set-view="setView"
            />
            <AgentDirSkillList
              :entries="visibleDirectoryEntries"
              :view-mode="viewMode"
              :compact-list-mode="compactListMode"
              :is-checked="isDirChecked"
              :is-busy="busyEntry"
              @open="openAgentEntry"
              @check="toggleDirEntry"
              @toggle="toggleAgentEntry"
              @link="linkAgentEntry"
              @unlink="openUnlink"
              @import-entry="importDirectoryEntry"
              @sync-entry="syncDirectoryEntry"
              @remove="deleteAgentEntry"
            />
          </section>

          <AgentSkillList
            :skills="skills"
            :has-directory-entries="directoryEntries.length > 0"
            :view-mode="viewMode"
            :compact-list-mode="compactListMode"
            :is-checked="isChecked"
            :status-of="statusOf"
            :mode-of="modeOf"
            :mode-label="modeLabel"
            :installed-at-of="installedAtOf"
            @open="openDetail"
            @check="toggleCheck"
            @toggle-mode="toggleMode"
            @import-skill="importSkill"
            @remove-skill="removeSkill"
            @add-skill="openAddSkill"
          />

        </section>
      </div>

      <AgentBulkBar
        v-if="selectedCount"
        :count="selectedCount"
        @import-selected="batchImport"
        @clear="checkNone"
      />
    </div>

    <!-- 批量删除进度：模态遮罩，完成前不允许操作页面 -->
    <Teleport to="body">
      <div v-if="deleteProgress" class="overlay delete-progress-overlay" role="presentation">
        <section
          class="modal delete-progress-modal"
          role="alertdialog"
          aria-modal="true"
          aria-labelledby="delete-progress-title"
          aria-busy="true"
        >
          <div class="delete-progress-head">
            <span class="delete-progress-icon"><AppIcon name="trash" :size="18" /></span>
            <div>
              <h3 id="delete-progress-title">{{ $t("agents.deleting_selected_skills") }}</h3>
              <p>{{ deleteProgress.label }}</p>
            </div>
          </div>
          <div class="delete-progress-track" role="progressbar" :aria-valuenow="deleteProgress.done" :aria-valuemin="0" :aria-valuemax="deleteProgress.total">
            <div
              class="delete-progress-fill"
              :style="{ width: `${Math.round((deleteProgress.done / Math.max(1, deleteProgress.total)) * 100)}%` }"
            ></div>
          </div>
          <div class="delete-progress-meta">
            <span>{{ deleteProgress.done }} / {{ deleteProgress.total }}</span>
            <span>{{ $t("agents.do_not_close_the_window_or_repeat_the_action_while_deleting") }}</span>
          </div>
        </section>
      </div>
    </Teleport>

    <!-- 新建 / 编辑 Agent -->
    <div v-if="modal === 'new-agent' || modal === 'edit-agent'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ modal === 'edit-agent' ? $t("agents.edit_agent") : $t("agents.add_agent") }}</h3>
            <p>{{ modal === 'edit-agent' ? $t("agents.edit_sub") : $t("agents.add_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("agents.agent_name") }}</label>
            <input v-model="draftName" class="input" :placeholder="$t('agents.for_example_claude_code')" />
          </div>
          <div class="form-row">
            <label>{{ $t("agents.skill_catalog") }}</label>
            <input v-model="draftPath" class="input mono" placeholder="~/.claude/skills" />
            <div class="hint">{{ $t("agents.each_subfolder_in_the_directory_counts_as_one_skill_if_the_read_") }}</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitAgent">
            {{ modal === 'edit-agent' ? $t("agents.save") : $t("agents.add") }}
          </button>
        </div>
      </div>
    </div>

    <!-- 添加技能 -->
    <Teleport to="body" defer>
    <div v-if="modal === 'add-skill'" class="overlay" @click.self="closeModal">
      <div class="modal modal-mid" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.add_skills") }}</h3>
            <p>{{ $t("agents.import_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-snug">
          <div class="form-row">
            <label>{{ $t("agents.search_skills") }}</label>
            <input v-model="skillQuery" class="input" :placeholder="$t('agents.filter_by_name_slug_or_group')" />
          </div>
          <div class="form-row">
            <div class="pick-head">
              <label>{{ $t("agents.warehouse_skills") }} <span class="muted pick-hint">{{ $t("agents.addable_count", { count: addableSkills.length }) }}</span></label>
              <button
                class="chip ghost-chip pick-all"
                type="button"
                :disabled="!addableSkills.length"
                @click="toggleAllAddable"
              >
                <span class="checkbox" :class="{ on: allAddableSelected, partial: someAddableSelected }"></span>
                {{ $t("agents.select_all") }}
              </button>
            </div>
            <div class="pick-list">
              <label v-for="s in addableSkills" :key="s.id" class="pick-row slim skill-pick-row">
                <input v-model="picked" type="checkbox" :value="s.id" />
                <span class="skill-ico">{{ s.icon }}</span>
                <span class="skill-pick-main">
                  <span class="skill-pick-title">
                    <!-- 与技能库一致：目录名作主标题，后面始终跟 SKILL.md 名称标签 -->
                    <span class="pr-name">{{ folderName(s) }}</span>
                    <span
                      class="r-skillname"
                      :title="$t('library.skill_md_name', { name: skillName(s) })"
                    >{{ skillName(s) }}</span>
                    <span class="mono skill-pick-version">v{{ s.version || "—" }}</span>
                  </span>
                  <span class="skill-pick-desc">{{ s.desc || $t("agents.no_description") }}</span>
                </span>
              </label>
              <div v-if="!addableSkills.length" class="muted pick-empty">
                {{ $t("agents.there_are_no_skills_that_can_be_added_and_all_the_skills_in_the_") }}
              </div>
            </div>
          </div>
        </div>
        <div class="add-mode-bar">
          <span class="add-mode-label">{{ $t("agents.add_method") }}</span>
          <div class="seg add-mode-seg">
            <button type="button" :class="{ active: addMode === 'link' }" @click="addMode = 'link'">{{ $t("agents.links") }}</button>
            <button type="button" :class="{ active: addMode === 'copy' }" @click="addMode = 'copy'">{{ $t("agents.copy") }}</button>
          </div>
          <span class="muted add-mode-hint">{{ addMode === "link" ? $t("agents.link_mode_hint") : $t("agents.copy_mode_hint") }}</span>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("agents.picked_count", { count: picked.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" :disabled="addSkillBusy" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <button class="btn primary" type="button" :disabled="addSkillBusy" @click="submitAddSkill">{{ addSkillBusy ? $t("agents.adding") : $t("agents.add") }}</button>
        </div>
      </div>
    </div>
    </Teleport>

    <!-- Agent 技能导入方式 -->
    <div v-if="modal === 'import-mode'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.import_agent_skills") }}</h3>
            <p>{{ $t("agents.import_skills_sub", { name: current.name, count: pendingImport.length }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" @click="closeModal" :aria-label="$t('agents.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="import-mode-list">
            <label class="import-mode-option" :class="{ active: importChoice === 'keep' }">
              <input v-model="importChoice" type="radio" value="keep" />
              <span>
                <b>{{ $t("agents.keep_the_original_skill") }}</b>
                <small>{{ $t("agents.copy_into_the_skill_library_the_original_folder_in_the_agent_rem") }}</small>
              </span>
            </label>
            <label class="import-mode-option" :class="{ active: importChoice === 'link' }">
              <input v-model="importChoice" type="radio" value="link" />
              <span>
                <b>{{ $t("agents.replace_with_skill_library_link") }}</b>
                <small>{{ $t("agents.after_copying_into_the_skill_library_the_original_folder_is_repl") }}</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" @click="closeModal">{{ $t("agents.cancel") }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="confirmImport">{{ $t("agents.start_import") }}</button>
        </div>
      </div>
    </div>

    <div v-if="unlinkEntry" class="overlay" @click.self="closeUnlink">
      <div class="modal unlink-modal" role="dialog" aria-modal="true" :aria-label="$t('agents.unlink_from_vault')">
        <div class="modal-head">
          <div>
            <h3>{{ $t("agents.unlink_from_vault") }}</h3>
            <p>{{ $t("agents.unlink_sub", { name: unlinkEntry.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('agents.close')" :aria-label="$t('agents.close')" @click="closeUnlink">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body">
          <div class="unlink-options">
            <label class="unlink-option" :class="{ active: unlinkMode === 'copy' }">
              <input v-model="unlinkMode" type="radio" value="copy" />
              <span>
                <b>{{ $t("agents.copy_to_this_directory") }}</b>
                <small>{{ $t("agents.copy_the_skill_library_content_to_the_agent_s_local_copy_and_the") }}</small>
              </span>
            </label>
            <label class="unlink-option danger" :class="{ active: unlinkMode === 'delete' }">
              <input v-model="unlinkMode" type="radio" value="delete" />
              <span>
                <b>{{ $t("agents.delete_the_link_directly") }}</b>
                <small>{{ $t("agents.only_the_link_in_this_agent_directory_is_deleted_and_the_skill_l") }}</small>
              </span>
            </label>
          </div>
        </div>
        <div class="modal-foot">
          <button class="btn" type="button" :disabled="unlinkBusy" @click="closeUnlink">{{ $t("agents.cancel") }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" :disabled="unlinkBusy" @click="confirmUnlink">
            {{ unlinkBusy ? $t("agents.processing") : $t("agents.confirm_unlink") }}
          </button>
        </div>
      </div>
    </div>

    <SkillDrawer />
  </div>
</template>

<style scoped src="./AgentsView.css"></style>
