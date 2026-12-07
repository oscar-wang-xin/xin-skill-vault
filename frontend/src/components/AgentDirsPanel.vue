<script setup lang="ts">
/**
 * 设置 · Agent：维护「常见 Agent 与技能目录」清单。
 * 这份清单就是 Agent 模块「扫描本机」的依据 —— 扫描只检查这里启用且路径存在的项。
 */
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { AGENT_COLORS, shortOf } from "@/lib/agent-scan";
import { sortAgentDirs, type AgentSortKey, type AgentStatusFilter, type SortDir } from "@/lib/agent-filter";
import { BRAND_ICONS } from "@/lib/agent-icons";
import type { AgentDir } from "@/lib/types";

const ui = useUiStore();
const vault = useVault();

const rows = computed(() => vault.agentDirs);
const enabledCount = computed(() => rows.value.filter((d) => d.enabled).length);
const undetectedCount = computed(() => rows.value.filter((d) => d.detected === false).length);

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
  { key: "system", label: "系统预置", items: filtered.value.filter((d) => d.kind !== "user") },
  { key: "user", label: "自定义", items: filtered.value.filter((d) => d.kind === "user") },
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
    draftError.value = "名称不能为空";
    return;
  }
  if (!path) {
    draftError.value = "技能目录不能为空";
    return;
  }
  if (!/^(~|\/|[A-Za-z]:[\\/]|%[A-Za-z]+%)/.test(path)) {
    draftError.value = "目录要以 ~、/、盘符或 %ENV% 开头";
    return;
  }
  const duplicated = rows.value.some((d) => d.path === path && d.id !== target.value?.id);
  if (duplicated) {
    draftError.value = "这个目录已经配置过了";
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
    ui.toast(`已添加 Agent 目录：${name}`, "ok");
  } else if (target.value) {
    vault.upsertAgentDir({
      ...target.value,
      name,
      path,
      short: draftShort.value.trim().toUpperCase() || shortOf(name),
      icon: draftIcon.value || undefined,
    });
    ui.toast(`已更新 ${name} 的目录`, "ok");
  }
  close();
};

const restoreOne = () => {
  if (!target.value) return;
  const name = target.value.name;
  vault.restoreAgentDir(target.value.id);
  ui.toast(`已恢复 ${name} 的默认设置`, "ok");
  close();
};

const confirmDelete = () => {
  if (!target.value) return;
  const name = target.value.name;
  vault.removeAgentDir(target.value.id);
  ui.toast(`已从扫描清单移除 ${name}`, "ok");
  close();
};

const restorePresets = () => {
  const count = vault.resetAgentDirs();
  ui.toast(
    count ? `已恢复 ${count} 项系统预置（自定义项保留）` : "系统预置都是默认状态",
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
          <span>筛出 <b>{{ filtered.length }}</b> / {{ rows.length }} 项</span>
        </template>
        <template v-else>
          <span><b>{{ rows.length }}</b> 项</span>
          <span class="dot">·</span>
          <span><b>{{ enabledCount }}</b> 项启用</span>
          <template v-if="undetectedCount">
            <span class="dot">·</span>
            <span><b>{{ undetectedCount }}</b> 项未检测到</span>
          </template>
        </template>
      </div>
      <div class="dir-actions">
        <button class="btn sm" type="button" data-tip="添加一个自定义的 Agent 及其技能目录" @click="openNew">
          <AppIcon name="plus" :size="13" /> 添加自定义
        </button>
        <button class="btn sm" type="button" data-tip="清掉所有修改，恢复系统预置（自定义项保留）" @click="restorePresets">
          <AppIcon name="refresh" :size="13" /> 恢复预置
        </button>
      </div>
    </div>

    <div class="dir-tools">
      <label class="dir-search">
        <AppIcon name="search" :size="13" />
        <input
          v-model="q"
          type="search"
          placeholder="搜索名称或目录"
          aria-label="搜索 Agent"
          @keydown.esc="q = ''"
        />
        <button
          v-if="q"
          class="icon-btn sm"
          type="button"
          aria-label="清空搜索"
          data-tip="清空搜索"
          @click="q = ''"
        >
          <AppIcon name="x" :size="12" />
        </button>
      </label>

      <div class="dir-seg" role="group" aria-label="按启用状态筛选">
        <button
          v-for="opt in [
            { key: 'all', label: '全部' },
            { key: 'on', label: '启用' },
            { key: 'off', label: '停用' },
          ]"
          :key="opt.key"
          class="dir-seg-btn"
          :class="{ on: status === opt.key }"
          type="button"
          :aria-pressed="status === opt.key"
          :data-tip="`只看${opt.label}的 Agent`"
          @click="status = opt.key as AgentStatusFilter"
        >{{ opt.label }}</button>
      </div>

      <div class="dir-sort">
        <span class="dir-sort-label">排序</span>
        <button
          class="dir-sort-btn"
          :class="{ on: sortKey === 'name' }"
          type="button"
          data-tip="按名称排序，点第二次反转"
          @click="setSort('name')"
        >
          名称 <span class="arrow">{{ sortKey === "name" ? (sortDir === 1 ? "↑" : "↓") : "↕" }}</span>
        </button>
        <button
          class="dir-sort-btn"
          :class="{ on: sortKey === 'enabled' }"
          type="button"
          data-tip="按启用状态排序，点第二次反转"
          @click="setSort('enabled')"
        >
          状态 <span class="arrow">{{ sortKey === "enabled" ? (sortDir === 1 ? "↑" : "↓") : "↕" }}</span>
        </button>
        <button
          v-if="isFiltering"
          class="icon-btn sm"
          type="button"
          aria-label="清除筛选"
          data-tip="清除搜索与筛选"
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
        <span v-if="group.key === 'system'" class="group-hint">程序自带，升级不会覆盖你的修改</span>
      </h3>

      <div v-for="dir in group.items" :key="dir.id" class="set-row">
        <div class="sr-text">
          <b class="dir-name">
            <AgentGlyph :icon="dir.icon" :short="dir.short || shortOf(dir.name)" :color="dir.color" :size="20" />
            {{ dir.name }}
            <span v-if="dir.kind === 'user'" class="dir-badge user">自定义</span>
            <span v-else-if="isEdited(dir)" class="dir-badge edited">已改</span>
          </b>
          <span class="mono path-mono">{{ dir.path }}</span>
        </div>
        <div class="sr-ctl">
          <span
            v-if="dir.detected === false"
            class="tag dir-tag-off"
            data-tip="本机没有找到这个目录，默认未启用"
          >未检测到</span>
          <button
            class="switch"
            :class="{ on: dir.enabled }"
            type="button"
            role="switch"
            :aria-checked="dir.enabled"
            :aria-label="`${dir.enabled ? '停用' : '启用'} ${dir.name}`"
            :data-tip="dir.enabled ? '扫描时检查这个目录' : '扫描时跳过'"
            @click="vault.toggleAgentDir(dir.id)"
          ></button>
          <button class="icon-btn sm" type="button" aria-label="编辑" data-tip="修改名称或目录" @click="openEdit(dir)">
            <AppIcon name="edit" :size="13" />
          </button>
          <button
            v-if="dir.kind === 'user'"
            class="icon-btn sm"
            type="button"
            aria-label="删除"
            data-tip="从扫描清单移除"
            @click="openDelete(dir)"
          >
            <AppIcon name="trash" :size="13" />
          </button>
          <span
            v-else
            class="icon-btn sm is-locked"
            role="img"
            aria-label="系统预置不可删除"
            data-tip="系统预置不能删除，可停用"
          >
            <AppIcon name="lock" :size="12" />
          </span>
        </div>
      </div>

      <p v-if="!group.items.length" class="dir-empty">
        {{ isFiltering ? "没有匹配的项。" : group.key === "user" ? "还没有自定义 Agent。" : "系统预置都被移除了，可点「恢复预置」找回。" }}
      </p>
    </div>

    <p class="dir-note">
      「扫描本机」只检查启用的目录；这里只决定扫描范围，不会删除已经加入左侧列表的 Agent。
    </p>

    <Teleport to="body">
      <div v-if="modal" class="overlay" @click.self="close">
        <div class="modal dir-modal" role="dialog" aria-modal="true" aria-label="Agent 目录">
          <div class="modal-head">
            <div>
              <h3>{{ modal === "delete" ? "删除自定义 Agent" : modal === "new" ? "添加自定义 Agent" : "编辑 Agent" }}</h3>
              <p v-if="modal === 'delete'">删除后不可恢复，不影响已加入列表的 Agent。</p>
              <p v-else>扫描本机会按这里的名称与目录去检查。</p>
            </div>
            <button class="icon-btn sm" type="button" aria-label="关闭" @click="close">
              <AppIcon name="x" :size="15" />
            </button>
          </div>

          <div v-if="modal === 'delete'" class="modal-body">
            <p class="dir-confirm">
              确定移除 <b>{{ target?.name }}</b>（<span class="mono">{{ target?.path }}</span>）吗？
            </p>
          </div>

          <div v-else class="modal-body">
            <div class="dir-field">
              <label for="dir-name">名称</label>
              <input id="dir-name" v-model="draftName" class="input" placeholder="例如 Cursor" />
            </div>
            <div class="dir-field">
              <label for="dir-path">技能目录</label>
              <input id="dir-path" v-model="draftPath" class="input mono" placeholder="例如 ~/.cursor/skills" />
            </div>
            <div class="dir-field">
              <label>图标</label>
              <div class="icon-grid">
                <button
                  class="icon-cell"
                  type="button"
                  :class="{ active: !draftIcon }"
                  aria-label="用缩写字母"
                  data-tip="用缩写字母"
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
                  :aria-label="`图标 ${c}`"
                  @click="draftIcon = c"
                >
                  <AgentGlyph :icon="c" :size="18" />
                </button>
              </div>
            </div>

            <div class="dir-field">
              <label for="dir-short">缩写（可选）</label>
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
              data-tip="清掉这一项的所有修改"
              @click="restoreOne"
            >恢复默认</button>
            <button class="btn" type="button" @click="close">取消</button>
            <button
              v-if="modal === 'delete'"
              class="btn primary danger"
              type="button"
              @click="confirmDelete"
            >移除</button>
            <button v-else class="btn primary" type="button" @click="save">保存</button>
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
