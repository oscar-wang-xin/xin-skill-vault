<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 设置 · Agent：维护「常见 Agent 与技能目录」清单。
 * 这份清单就是 Agent 模块「扫描本机」的依据 —— 扫描只检查这里启用且路径存在的项。
 */
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { AGENT_COLORS, shortOf } from "@/lib/agent-scan";
import { sortAgentDirs, type AgentSortKey, type AgentStatusFilter, type SortDir } from "@/lib/agent-filter";
import { BRAND_ICONS } from "@/lib/agent-icons";
import type { AgentDir } from "@/lib/types";

const ui = useUiStore();
const vault = useVault();

const rows = computed(() => vault.agentDirs);
const enabledCount = computed(() => rows.value.filter((d) => d.enabled).length);
const undetectedCount = computed(() => rows.value.filter((d) => d.detected === false && !d.residual).length);

const q = ref("");
const status = ref<AgentStatusFilter>("all");
// 默认：先按启用状态（启用在前），同状态按名称 A→Z
const sortKey = ref<AgentSortKey>("enabled");
const sortDir = ref<SortDir>(-1);

const filtered = computed(() =>
  sortAgentDirs(rows.value, {
    q: q.value,
    status: status.value,
    sortKey: sortKey.value,
    sortDir: sortDir.value,
  }),
);

/** 筛选/排序之后仍然按「系统预置 / 自定义」分组 */
const groups = computed(() => [
  { key: "system", label: t("settings.system_presets"), items: filtered.value.filter((d) => d.kind !== "user") },
  { key: "user", label: t("settings.customization"), items: filtered.value.filter((d) => d.kind === "user") },
]);

const isFiltering = computed(() => !!q.value.trim() || status.value !== "all");

const setSort = (key: AgentSortKey) => {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 1 ? -1 : 1;
    return;
  }
  sortKey.value = key;
  // 状态默认「启用在前」，名称默认 A→Z
  sortDir.value = key === "enabled" ? -1 : 1;
};

const clearQuery = () => {
  q.value = "";
  status.value = "all";
};

const isEdited = (dir: AgentDir) => vault.agentDirEdited.includes(dir.id);

/** 图标候选：品牌图标 + 常用 emoji；空串表示用缩写字母 */
const ICON_EMOJIS = ["🤖", "🦘", "➡️", "🧩", "🪿", "🤲", "🌊", "💥", "🪁", "➕", "🔎", "🔮", "🧠", "🕳️", "🍐", "🧭", "📑", "🧪", "🌿", "🛠️", "🤝", "🍒", "🌐"];
const iconChoices = [...Object.keys(BRAND_ICONS), ...ICON_EMOJIS];

type Mode = "new" | "edit" | "delete";
const modal = ref<Mode | null>(null);

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => !!modal.value), modalEl);
const target = ref<AgentDir | null>(null);
const draftName = ref("");
const draftPath = ref("");
const draftShort = ref("");
const draftIcon = ref("");
const draftError = ref("");

const openNew = () => {
  modal.value = "new";
  target.value = null;
  draftName.value = "";
  draftPath.value = "";
  draftShort.value = "";
  draftIcon.value = "";
  draftError.value = "";
};

const openEdit = (dir: AgentDir) => {
  modal.value = "edit";
  target.value = dir;
  draftName.value = dir.name;
  draftPath.value = dir.path;
  draftShort.value = dir.short || "";
  draftIcon.value = dir.icon || "";
  draftError.value = "";
};

const openDelete = (dir: AgentDir) => {
  modal.value = "delete";
  target.value = dir;
};

const close = () => {
  modal.value = null;
  target.value = null;
  draftError.value = "";
};

const save = () => {
  const name = draftName.value.trim();
  const path = draftPath.value.trim();
  if (!name) {
    draftError.value = t("settings.name_cannot_be_empty");
    return;
  }
  if (!path) {
    draftError.value = t("settings.skill_directory_cannot_be_empty");
    return;
  }
  if (!/^(~|\/|[A-Za-z]:[\\/]|%[A-Za-z]+%)/.test(path)) {
    draftError.value = t("settings.the_directory_must_start_with_drive_letter_or_env");
    return;
  }
  const duplicated = rows.value.some((d) => d.path === path && d.id !== target.value?.id);
  if (duplicated) {
    draftError.value = t("settings.this_directory_has_been_configured");
    return;
  }

  if (modal.value === "new") {
    vault.upsertAgentDir({
      id: `dir_${Date.now().toString(36)}`,
      name,
      path,
      short: draftShort.value.trim().toUpperCase() || shortOf(name),
      icon: draftIcon.value || undefined,
      color: AGENT_COLORS[rows.value.length % AGENT_COLORS.length],
      enabled: true,
    });
    ui.toast(t("settings.agent_dirs.added", { name }), "ok");
  } else if (target.value) {
    // 不带 detected / residual：改过路径后旧的探测结果不再成立，
    // 让下一次扫描重新判断，否则新路径永远显示旧状态。
    const { detected: _detected, residual: _residual, ...rest } = target.value;
    void _detected;
    void _residual;
    vault.upsertAgentDir({
      ...rest,
      name,
      path,
      short: draftShort.value.trim().toUpperCase() || shortOf(name),
      icon: draftIcon.value || undefined,
    });
    ui.toast(t("settings.agent_dirs.updated", { name }), "ok");
  }
  close();
};

const restoreOne = () => {
  if (!target.value) return;
  const name = target.value.name;
  vault.restoreAgentDir(target.value.id);
  ui.toast(t("settings.agent_dirs.restored", { name }), "ok");
  close();
};

const confirmDelete = () => {
  if (!target.value) return;
  const name = target.value.name;
  vault.removeAgentDir(target.value.id);
  ui.toast(t("settings.agent_dirs.removed", { name }), "ok");
  close();
};

const restorePresets = () => {
  const count = vault.resetAgentDirs();
  ui.toast(
    count ? t("settings.agent_dirs.restored_presets", { count }) : t("settings.system_presets_are_in_the_default_state"),
    count ? "ok" : "info",
  );
};
</script>

<template>
  <div class="agent-dirs">
    <div class="dir-head">
      <div class="dir-head-top">
      <div class="dir-stats">
        <template v-if="isFiltering">
          <span>{{ $t("settings.filter") }} <b>{{ filtered.length }}</b> / {{ rows.length }} {{ $t("settings.items") }}</span>
        </template>
        <template v-else>
          <span><b>{{ rows.length }}</b> {{ $t("settings.items") }}</span>
          <span class="dot">·</span>
          <span><b>{{ enabledCount }}</b> {{ $t("settings.item_enable") }}</span>
          <template v-if="undetectedCount">
            <span class="dot">·</span>
            <span><b>{{ undetectedCount }}</b> {{ $t("settings.item_not_detected") }}</span>
          </template>
        </template>
      </div>
      <div class="dir-actions">
        <button class="btn sm" type="button" :data-tip="$t('settings.add_a_customized_agent_and_its_skill_directory')" @click="openNew">
          <AppIcon name="plus" :size="13" /> {{ $t("settings.add_customization") }}
        </button>
        <button class="btn sm" type="button" :data-tip="$t('settings.clear_all_modifications_and_restore_system_presets_customized_it')" @click="restorePresets">
          <AppIcon name="refresh" :size="13" /> {{ $t("settings.restore_presets") }}
        </button>
      </div>
    </div>

    <div class="dir-tools">
      <label class="dir-search">
        <AppIcon name="search" :size="13" />
        <input
          v-model="q"
          type="search"
          :placeholder="$t('settings.search_name_or_directory')"
          :aria-label="$t('settings.search_agent')"
          @keydown.esc="q = ''"
        />
        <button
          v-if="q"
          class="icon-btn sm"
          type="button"
          :aria-label="$t('settings.clear_search')"
          :data-tip="$t('settings.clear_search')"
          @click="q = ''"
        >
          <AppIcon name="x" :size="12" />
        </button>
      </label>

      <div class="dir-seg" role="group" :aria-label="$t('settings.filter_by_enabled_status')">
        <button
          v-for="opt in [
            { key: 'all', labelKey: 'settings.all' },
            { key: 'on', labelKey: 'settings.enable' },
            { key: 'off', labelKey: 'settings.disable' },
          ]"
          :key="opt.key"
          class="dir-seg-btn"
          :class="{ on: status === opt.key }"
          type="button"
          :aria-pressed="status === opt.key"
          :data-tip="$t('settings.agent_dirs.filter_tip', { label: $t(opt.labelKey) })"
          @click="status = opt.key as AgentStatusFilter"
        >{{ $t(opt.labelKey) }}</button>
      </div>

      <div class="dir-sort">
        <span class="dir-sort-label">{{ $t("settings.sort") }}</span>
        <button
          class="dir-sort-btn"
          :class="{ on: sortKey === 'name' }"
          type="button"
          :data-tip="$t('settings.sort_by_name_click_reverse_for_the_second_time')"
          @click="setSort('name')"
        >
          {{ $t("settings.name") }} <span class="arrow">{{ sortKey === "name" ? (sortDir === 1 ? "↑" : "↓") : "↕" }}</span>
        </button>
        <button
          class="dir-sort-btn"
          :class="{ on: sortKey === 'enabled' }"
          type="button"
          :data-tip="$t('settings.sort_by_enabled_status_click_reverse_for_the_second_time')"
          @click="setSort('enabled')"
        >
          {{ $t("settings.status") }} <span class="arrow">{{ sortKey === "enabled" ? (sortDir === 1 ? "↑" : "↓") : "↕" }}</span>
        </button>
        <button
          v-if="isFiltering"
          class="icon-btn sm"
          type="button"
          :aria-label="$t('settings.clear_filters')"
          :data-tip="$t('settings.clear_search_and_filter')"
          @click="clearQuery"
        >
          <AppIcon name="refresh" :size="12" />
        </button>
      </div>
    </div>
    </div>

    <div v-for="group in groups" :key="group.key" class="set-group">
      <h3>
        {{ group.label }}（{{ group.items.length }}）
        <span v-if="group.key === 'system'" class="group-hint">{{ $t("settings.the_program_comes_with_it_the_upgrade_will_not_overwrite_your_mo") }}</span>
      </h3>

      <div v-for="dir in group.items" :key="dir.id" class="set-row">
        <div class="sr-text">
          <b class="dir-name">
            <AgentGlyph :icon="dir.icon" :short="dir.short || shortOf(dir.name)" :color="dir.color" :size="20" />
            {{ dir.name }}
            <span v-if="dir.kind === 'user'" class="dir-badge user">{{ $t("settings.customization") }}</span>
            <span v-else-if="isEdited(dir)" class="dir-badge edited">{{ $t("settings.changed") }}</span>
          </b>
          <span class="mono path-mono">{{ dir.path }}</span>
        </div>
        <div class="sr-ctl">
          <span
            v-if="dir.residual"
            class="tag dir-tag-off"
            tabindex="0"
            :aria-label="$t('settings.residual_dir_tip')"
            :data-tip="$t('settings.residual_dir_tip')"
          >{{ $t("settings.residual_dir") }}</span>
          <span
            v-else-if="dir.detected === false"
            class="tag dir-tag-off"
            :data-tip="$t('settings.this_directory_is_not_found_on_this_machine_and_is_not_enabled_b')"
          >{{ $t("settings.not_detected") }}</span>
          <button
            class="switch"
            :class="{ on: dir.enabled }"
            type="button"
            role="switch"
            :aria-checked="dir.enabled"
            :aria-label="$t('settings.agent_dirs.toggle_aria', { action: dir.enabled ? $t('settings.disable') : $t('settings.enable'), name: dir.name })"
            :data-tip="dir.residual && dir.enabled ? $t('settings.residual_dir_tip') : $t(dir.enabled ? 'settings.agent_dirs.scan_check' : 'settings.agent_dirs.scan_skip')"
            @click="vault.toggleAgentDir(dir.id)"
          ></button>
          <button class="icon-btn sm" type="button" :aria-label="$t('settings.edit')" :data-tip="$t('settings.modify_name_or_directory')" @click="openEdit(dir)">
            <AppIcon name="edit" :size="13" />
          </button>
          <button
            v-if="dir.kind === 'user'"
            class="icon-btn sm"
            type="button"
            :aria-label="$t('settings.delete')"
            :data-tip="$t('settings.remove_from_scan_list')"
            @click="openDelete(dir)"
          >
            <AppIcon name="trash" :size="13" />
          </button>
          <span
            v-else
            class="icon-btn sm is-locked"
            role="img"
            :aria-label="$t('settings.system_presets_cannot_be_deleted')"
            :data-tip="$t('settings.system_presets_cannot_be_deleted_and_can_be_disabled')"
          >
            <AppIcon name="lock" :size="12" />
          </span>
        </div>
      </div>

      <p v-if="!group.items.length" class="dir-empty">
        {{ isFiltering ? $t("settings.agent_dirs.no_match") : group.key === "user" ? $t("settings.agent_dirs.no_custom") : $t("settings.agent_dirs.presets_removed") }}
      </p>
    </div>

    <p class="dir-note">
      {{ $t("settings.scan_this_machine_only_checks_enabled_directories_this_only_cont") }}
    </p>

    <Teleport to="body">
      <div v-if="modal" class="overlay" @click.self="close">
        <div ref="modalEl" tabindex="-1" class="modal dir-modal" role="dialog" aria-modal="true" :aria-label="$t('settings.agent_directory')">
          <div class="modal-head">
            <div>
              <h3>{{ modal === "delete" ? $t("settings.agent_dirs.delete_title") : modal === "new" ? $t("settings.agent_dirs.add_title") : $t("settings.agent_dirs.edit_title") }}</h3>
              <p v-if="modal === 'delete'">{{ $t("settings.it_cannot_be_recovered_after_deletion_and_does_not_affect_the_ag") }}</p>
              <p v-else>{{ $t("settings.the_scan_machine_will_check_according_to_the_name_and_directory_") }}</p>
            </div>
            <button class="icon-btn sm" type="button" :aria-label="$t('settings.close')" @click="close">
              <AppIcon name="x" :size="15" />
            </button>
          </div>

          <div v-if="modal === 'delete'" class="modal-body">
            <p class="dir-confirm">
              {{ $t("settings.confirm_removal") }} <b>{{ target?.name }}</b>（<span class="mono">{{ target?.path }}</span>{{ $t("settings.copy") }}
            </p>
          </div>

          <div v-else class="modal-body">
            <div class="dir-field">
              <label for="dir-name">{{ $t("settings.name") }}</label>
              <input id="dir-name" v-model="draftName" class="input" :placeholder="$t('settings.for_example_cursor')" />
            </div>
            <div class="dir-field">
              <label for="dir-path">{{ $t("settings.skill_catalog") }}</label>
              <input id="dir-path" v-model="draftPath" class="input mono" :placeholder="$t('settings.for_example_cursor_skills')" />
            </div>
            <div class="dir-field">
              <label>{{ $t("settings.icon") }}</label>
              <div class="icon-grid">
                <button
                  class="icon-cell"
                  type="button"
                  :class="{ active: !draftIcon }"
                  :aria-label="$t('settings.use_abbreviations')"
                  :data-tip="$t('settings.use_abbreviations')"
                  @click="draftIcon = ''"
                >
                  <span class="icon-letter">{{ draftShort || shortOf(draftName || "AG") }}</span>
                </button>
                <button
                  v-for="c in iconChoices"
                  :key="c"
                  class="icon-cell"
                  type="button"
                  :class="{ active: draftIcon === c }"
                  :aria-label="$t('settings.agent_dirs.icon_aria', { color: c })"
                  @click="draftIcon = c"
                >
                  <AgentGlyph :icon="c" :size="18" />
                </button>
              </div>
            </div>

            <div class="dir-field">
              <label for="dir-short">{{ $t("settings.abbreviation_optional") }}</label>
              <input id="dir-short" v-model="draftShort" class="input short-input" maxlength="2" placeholder="CU" />
            </div>
            <p v-if="draftError" class="dir-error">{{ draftError }}</p>
          </div>

          <div class="modal-foot">
            <div class="grow"></div>
            <button
              v-if="modal === 'edit' && target && target.kind !== 'user' && isEdited(target)"
              class="btn"
              type="button"
              :data-tip="$t('settings.clear_all_modifications_to_this_item')"
              @click="restoreOne"
            >{{ $t("settings.restore_defaults") }}</button>
            <button class="btn" type="button" @click="close">{{ $t("settings.cancel") }}</button>
            <button
              v-if="modal === 'delete'"
              class="btn primary danger"
              type="button"
              @click="confirmDelete"
            >{{ $t("settings.remove") }}</button>
            <button v-else class="btn primary" type="button" @click="save">{{ $t("settings.save") }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
/* 搜索 / 状态筛选 / 排序 */
.dir-tools {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.dir-search {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1 1 180px;
  min-width: 150px;
  height: 28px;
  padding: 0 6px 0 8px;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel);
  color: var(--text-3);
}

.dir-search input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: 0;
  outline: 0;
  background: transparent;
  font-size: 11.5px;
  color: var(--text);
}

.dir-search input::-webkit-search-cancel-button {
  display: none;
}

.dir-seg {
  display: flex;
  padding: 2px;
  border-radius: 7px;
  background: var(--panel-3);
  flex: none;
}

.dir-seg-btn {
  height: 24px;
  padding: 0 9px;
  border-radius: 5px;
  font-size: 11px;
  color: var(--text-3);
  white-space: nowrap;
}

.dir-seg-btn.on {
  background: var(--panel);
  color: var(--text);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}

.dir-sort {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}

.dir-sort-label {
  font-size: 10.5px;
  color: var(--text-4);
  margin-right: 2px;
}

.dir-sort-btn {
  display: flex;
  align-items: center;
  gap: 3px;
  height: 24px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 6px;
  font-size: 11px;
  color: var(--text-3);
  white-space: nowrap;
}

.dir-sort-btn.on {
  color: var(--text);
  border-color: var(--border-strong);
  background: var(--panel);
}

.dir-sort-btn .arrow {
  font-size: 10px;
  color: var(--text-4);
}

.dir-sort-btn.on .arrow {
  color: var(--accent);
}



/* 顶部固定条：数量 / 启用数 + 两个动作按钮，滚动 60 行时仍可见 */
.dir-head {
  position: sticky;
  top: -18px;
  z-index: 6;
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: -18px -22px 12px;
  padding: 12px 22px 10px;
  background: color-mix(in oklab, var(--bg) 94%, transparent);
  backdrop-filter: blur(8px);
  border-bottom: 1px solid var(--border-soft);
}

.dir-head-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: nowrap;
}

.dir-stats {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  color: var(--text-3);
  white-space: nowrap;
}

.dir-stats b {
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
}

.dir-stats .dot {
  color: var(--text-4);
}

.dir-head .dir-actions {
  flex: none;
}



/* 紧凑行：名称与目录同一行，目录过长省略；动作不折到下一行 */
.agent-dirs .set-row {
  padding: 7px 0;
  gap: 10px;
  flex-wrap: nowrap;
}

.agent-dirs .set-row .sr-text {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.agent-dirs .set-row .sr-text b {
  display: flex;
  flex: none;
}

.agent-dirs .path-mono {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.agent-dirs .set-row .sr-ctl {
  width: auto;
  flex: none;
  gap: 4px;
}

.dir-name {
  display: flex;
  align-items: center;
  gap: 7px;
}

.icon-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  max-height: 116px;
  overflow-y: auto;
  padding: 2px;
}

.icon-cell {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border-radius: 6px;
  border: 1px solid var(--border);
  background: var(--panel);
}

.icon-cell:hover {
  border-color: var(--border-strong);
}

.icon-cell.active {
  border-color: var(--accent);
  box-shadow: 0 0 0 2px var(--ring);
}

.icon-letter {
  font-size: 9.5px;
  font-weight: 600;
  color: var(--text-2);
}

.dir-actions {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}

.dir-note {
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
  margin-top: 4px;
}

.dir-modal {
  width: min(460px, calc(100vw - 32px));
}

.dir-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin-bottom: 10px;
}

.dir-field label {
  font-size: 11px;
  color: var(--text-3);
}

.short-input {
  width: 84px;
}

.dir-error {
  font-size: 11px;
  color: var(--danger);
}

.dir-confirm {
  font-size: 12.5px;
  line-height: 1.7;
}

/* 名称后的徽标：自定义 / 已改
   选择器要压过全局 .set-row .sr-text span（那边是 11px / text-3） */
.agent-dirs .set-row .dir-name .dir-badge {
  font-size: 9px;
  font-weight: 500;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--panel-3);
  color: var(--text-3);
}

.agent-dirs .set-row .dir-name .dir-badge.user {
  background: color-mix(in oklab, var(--accent) 14%, transparent);
  color: var(--accent);
}

.agent-dirs .set-row .dir-name .dir-badge.edited {
  background: color-mix(in oklab, var(--warning) 16%, transparent);
  color: var(--warning);
}

/* 未检测到：标准标签样式（圆点 + 药丸底） */
.dir-tag-off {
  flex: none;
  height: 18px;
  padding: 0 7px;
  border-radius: 6px;
  font-size: 10px;
  font-weight: 500;
  color: var(--warning);
  background: var(--warning-soft);
  --tag-c: var(--warning);
}

/* 系统预置的锁图标 */
.icon-btn.is-locked {
  cursor: not-allowed;
  opacity: 0.45;
  display: inline-grid;
  place-items: center;
}

.dir-empty {
  font-size: 11px;
  color: var(--text-3);
  padding: 6px 0;
}
</style>
