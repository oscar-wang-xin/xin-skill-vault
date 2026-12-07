<script setup lang="ts">
/**
 * Agent 页「目录里的 Skill」工具栏：全选、搜索、计数、入库/链接筛选、排序与视图切换。
 *
 * 两个下拉菜单的开合放在组件里；筛选与排序的值由页面持有。
 */
import { onBeforeUnmount, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useDismissable } from "@/composables/useDismissable";
import {
  ENTRY_SORT_OPTIONS,
  type EntrySort,
  type LinkFilter,
  type VaultFilter,
} from "@/lib/agent-entry-list";

defineProps<{
  query: string;
  sortBy: EntrySort;
  sortDir: "asc" | "desc";
  vaultFilter: VaultFilter;
  linkFilter: LinkFilter;
  filterCount: number;
  total: number;
  selectedCount: number;
  allSelected: boolean;
  someSelected: boolean;
  compact: boolean;
  viewMode: "list" | "card";
}>();

const emit = defineEmits<{
  "update:query": [value: string];
  "update:sortBy": [value: EntrySort];
  "update:vaultFilter": [value: VaultFilter];
  "update:linkFilter": [value: LinkFilter];
  clearFilters: [];
  toggleSortDir: [];
  toggleAll: [];
  setView: [mode: "list" | "card"];
}>();

const filterMenuOpen = ref(false);
const filterMenuRef = ref<HTMLElement | null>(null);
const sortMenuOpen = ref(false);
const sortMenuRef = ref<HTMLElement | null>(null);

useDismissable(
  { open: sortMenuOpen, container: sortMenuRef },
  { open: filterMenuOpen, container: filterMenuRef },
);

/** Esc 收起两个菜单；页面其余浮层由页面自己的键盘处理负责。 */
const onKey = (event: KeyboardEvent) => {
  if (event.key !== "Escape") return;
  filterMenuOpen.value = false;
  sortMenuOpen.value = false;
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));

const pickSort = (value: EntrySort) => {
  emit("update:sortBy", value);
  sortMenuOpen.value = false;
};

const pickVault = (value: VaultFilter) => {
  emit("update:vaultFilter", value);
};

const pickLink = (value: LinkFilter) => {
  emit("update:linkFilter", value);
};
</script>

<template>
  <div class="ag-skill-toolbar lib-rows" :class="{ 'is-compact': compact }">
    <div class="lib-row ag-toolbar-row">
      <button
        class="ag-select-all"
        type="button"
        role="checkbox"
        title="全选当前筛选结果"
        :aria-checked="allSelected ? 'true' : someSelected ? 'mixed' : 'false'"
        @click="emit('toggleAll')"
      >
        <span class="checkbox" :class="{ on: allSelected, partial: someSelected }"></span>
        <span>全选</span>
      </button>
      <div class="input-wrap lib-search ag-skill-search">
        <AppIcon name="search" :size="14" />
        <input
          :value="query"
          class="input"
          placeholder="搜索 Skill 名称、目录或状态…"
          @input="emit('update:query', ($event.target as HTMLInputElement).value)"
        />
      </div>
      <span class="ag-skill-total">{{ total }} 个 Skill</span>
      <span class="sel-count" :class="{ zero: !selectedCount }">已选 {{ selectedCount }}</span>
      <div class="grow"></div>
      <div ref="filterMenuRef" class="ag-filter-wrap">
        <button
          class="btn sm ag-filter-btn"
          type="button"
          :class="{ active: filterCount > 0 }"
          :aria-expanded="filterMenuOpen"
          data-tip="按入库状态或链接状态筛选"
          @click.stop="filterMenuOpen = !filterMenuOpen; sortMenuOpen = false"
        >
          <AppIcon name="filter" :size="13" /><span class="ag-toolbar-label">筛选</span>
          <span v-if="filterCount" class="ag-filter-count">{{ filterCount }}</span>
        </button>
        <div v-if="filterMenuOpen" class="ag-filter-menu" role="menu">
          <div class="ag-filter-group">入库状态</div>
          <button type="button" :class="{ active: vaultFilter === 'all' }" @click="pickVault('all')">
            <span>全部</span><AppIcon v-if="vaultFilter === 'all'" name="check" :size="11" />
          </button>
          <button type="button" :class="{ active: vaultFilter === 'managed' }" @click="pickVault('managed')">
            <span>已入库</span><AppIcon v-if="vaultFilter === 'managed'" name="check" :size="11" />
          </button>
          <button type="button" :class="{ active: vaultFilter === 'unmanaged' }" @click="pickVault('unmanaged')">
            <span>未入库</span><AppIcon v-if="vaultFilter === 'unmanaged'" name="check" :size="11" />
          </button>
          <div class="ag-filter-group">链接状态</div>
          <button type="button" :class="{ active: linkFilter === 'all' }" @click="pickLink('all')">
            <span>全部</span><AppIcon v-if="linkFilter === 'all'" name="check" :size="11" />
          </button>
          <button type="button" :class="{ active: linkFilter === 'linked' }" @click="pickLink('linked')">
            <span>已链接</span><AppIcon v-if="linkFilter === 'linked'" name="check" :size="11" />
          </button>
          <button type="button" :class="{ active: linkFilter === 'unlinked' }" @click="pickLink('unlinked')">
            <span>未连接</span><AppIcon v-if="linkFilter === 'unlinked'" name="check" :size="11" />
          </button>
          <button type="button" :class="{ active: linkFilter === 'invalid' }" @click="pickLink('invalid')">
            <span>无效链接</span><AppIcon v-if="linkFilter === 'invalid'" name="check" :size="11" />
          </button>
          <button v-if="filterCount" class="ag-filter-clear" type="button" @click="emit('clearFilters')">清除筛选</button>
        </div>
      </div>
      <div ref="sortMenuRef" class="ag-sort-wrap">
        <select
          v-if="!compact"
          :value="sortBy"
          class="input lib-sort ag-sort-select"
          title="排序依据"
          aria-label="排序依据"
          @change="emit('update:sortBy', ($event.target as HTMLSelectElement).value as EntrySort)"
        >
          <option v-for="option in ENTRY_SORT_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
        <button
          v-else
          class="btn sm icon-only ag-sort-btn"
          type="button"
          title="排序依据"
          aria-label="排序依据"
          :aria-expanded="sortMenuOpen"
          @click.stop="sortMenuOpen = !sortMenuOpen; filterMenuOpen = false"
        ><AppIcon name="sort" :size="13" /></button>
        <div v-if="compact && sortMenuOpen" class="ag-sort-menu" role="menu">
          <button
            v-for="option in ENTRY_SORT_OPTIONS"
            :key="option.value"
            type="button"
            role="menuitem"
            :class="{ active: sortBy === option.value }"
            @click="pickSort(option.value)"
          >{{ option.label }}</button>
        </div>
      </div>
      <button
        class="btn sm sort-dir ag-sort-dir"
        :class="sortDir"
        type="button"
        title="切换正序 / 倒序"
        aria-label="切换正序 / 倒序"
        @click="emit('toggleSortDir')"
      >
        <AppIcon name="chevronDown" :size="11" /><span class="ag-toolbar-label">{{ sortDir === "asc" ? "正序" : "倒序" }}</span>
      </button>
      <div class="seg ag-entry-view" role="group" aria-label="视图切换">
        <button
          type="button"
          :class="{ active: viewMode === 'list' }"
          title="列表视图"
          aria-label="列表视图"
          @click="emit('setView', 'list')"
        ><AppIcon name="list" :size="12" /></button>
        <button
          type="button"
          :class="{ active: viewMode === 'card' }"
          title="卡片视图"
          aria-label="卡片视图"
          @click="emit('setView', 'card')"
        ><AppIcon name="grid" :size="12" /></button>
      </div>
    </div>
  </div>
</template>
<style scoped>
.ag-skill-toolbar {
  padding: 8px 12px 10px;
}

.ag-skill-toolbar::after {
  left: 12px;
  right: 12px;
}

.ag-toolbar-row {
  flex-wrap: nowrap;
  gap: 6px;
}

.ag-select-all {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
  padding: 0 2px;
  border: 0;
  background: transparent;
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
  cursor: pointer;
}

.ag-select-all:hover {
  color: var(--text);
}

.ag-select-all .checkbox {
  pointer-events: none;
}

.checkbox.partial {
  border-color: var(--accent);
  background: color-mix(in oklab, var(--accent) 28%, var(--panel));
}

.checkbox.partial::after {
  content: "";
  width: 6px;
  height: 2px;
  border-radius: 1px;
  background: var(--accent);
}

.ag-skill-search {
  flex: 1 1 180px;
  width: auto;
  min-width: 100px;
  max-width: 300px;
}

.ag-skill-total {
  flex: none;
  color: var(--text-3);
  font-size: 10.5px;
  white-space: nowrap;
}

.ag-toolbar-action {
  flex: none;
  gap: 4px;
}

.ag-toolbar-label {
  white-space: nowrap;
}

.ag-sort-wrap,
.ag-filter-wrap {
  position: relative;
  flex: none;
}

.ag-filter-btn {
  gap: 5px;
}

.ag-filter-btn.active {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft);
}

.ag-filter-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 40;
  width: 176px;
  padding: 5px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: var(--shadow-md);
}

.ag-filter-group {
  padding: 6px 8px 3px;
  color: var(--text-4);
  font-size: 9.5px;
  letter-spacing: 0.04em;
}

.ag-filter-menu button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-2);
  font-size: 11px;
  text-align: left;
}

.ag-filter-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

.ag-filter-menu button.active {
  color: var(--accent);
  background: var(--accent-soft);
}

.ag-filter-menu .ag-filter-clear {
  margin-top: 4px;
  border-top: 1px solid var(--border-soft);
  border-radius: 0 0 5px 5px;
  color: var(--text-3);
}

.ag-filter-count {
  display: inline-grid;
  min-width: 15px;
  height: 15px;
  place-items: center;
  padding: 0 3px;
  border-radius: 99px;
  background: var(--accent);
  color: var(--accent-fg);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
}

.ag-sort-btn {
  display: none;
}

.ag-sort-dir {
  flex: none;
}

.ag-import-btn {
  flex: none;
  position: relative;
}

.ag-import-count {
  display: inline-grid;
  min-width: 15px;
  height: 15px;
  place-items: center;
  padding: 0 3px;
  border-radius: 99px;
  background: rgba(255, 255, 255, .24);
  font-size: 9px;
  line-height: 1;
}

.ag-sort-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 40;
  min-width: 116px;
  padding: 4px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  box-shadow: var(--shadow-md);
}

.ag-sort-menu button {
  display: block;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-2);
  font-size: 11px;
  text-align: left;
}

.ag-sort-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

.ag-sort-menu button.active {
  background: color-mix(in oklab, var(--accent) 12%, transparent);
  color: var(--accent);
}

.ag-skill-toolbar.is-compact .ag-skill-total,
.ag-skill-toolbar.is-compact .sel-count,
.ag-skill-toolbar.is-compact .ag-toolbar-label {
  display: none;
}

.ag-skill-toolbar.is-compact .ag-toolbar-action {
  width: 26px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-sort-btn {
  display: inline-flex;
  width: 26px;
  padding: 0;
}

.ag-skill-toolbar.is-compact .ag-sort-dir {
  width: 26px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-import-btn {
  width: 28px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-filter-btn {
  position: relative;
  width: 28px;
  padding: 0;
  gap: 0;
}

.ag-skill-toolbar.is-compact .ag-filter-count {
  position: absolute;
  top: -4px;
  right: -4px;
}

.ag-skill-toolbar.is-compact .ag-import-count {
  position: absolute;
  top: -4px;
  right: -4px;
  background: var(--accent);
  color: var(--accent-fg);
}
@media (max-width: 600px) {
  .ag-skill-total {
    display: none;
  }

  .ag-skill-toolbar .lib-row-2 {
    gap: 5px;
  }
}
</style>
