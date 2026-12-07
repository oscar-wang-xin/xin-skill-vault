<script setup lang="ts">
/**
 * Agent 主区头部：图标、名称、目录、编辑入口，以及批量与常用操作。
 *
 * 「更多」菜单的开合放在组件里；批量动作的可用状态由页面计算后传入。
 */
import { onBeforeUnmount, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { useDismissable } from "@/composables/useDismissable";
import type { Agent } from "@/lib/types";

defineProps<{
  agent: Agent;
  compact: boolean;
  selectedDirCount: number;
  deleteCount: number;
  exportCount: number;
  bulkBusy: boolean;
}>();

const emit = defineEmits<{
  edit: [];
  importSelected: [];
  removeSelected: [];
  exportSelected: [];
  repair: [];
  refresh: [];
  addSkill: [];
}>();

const moreOpen = ref(false);
const moreRef = ref<HTMLElement | null>(null);

useDismissable({ open: moreOpen, container: moreRef });

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape") moreOpen.value = false;
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));

/** 菜单项动作：先收起菜单，再交给页面。 */
const run = (action: () => void) => {
  moreOpen.value = false;
  action();
};
</script>

<template>
  <div class="ag-head">
    <AgentGlyph :icon="agent.icon" :short="agent.short" :color="agent.color" :size="34" />
    <div class="ag-title">
      <div class="ag-title-line">
        <h2>{{ agent.name }}</h2>
        <button class="icon-btn sm ag-edit-btn" type="button" data-tip="编辑 Agent 名称与目录" aria-label="编辑 Agent" @click="emit('edit')">
          <AppIcon name="settings" :size="12" />
        </button>
      </div>
      <span class="mono">{{ agent.path }}</span>
    </div>
    <div class="ag-actions" :class="{ 'ag-actions-compact': compact }">
      <button
        class="btn sm ag-bulk-action"
        type="button"
        data-tip="把选中的 Agent 条目导入技能库"
        aria-label="入库选中"
        :disabled="!selectedDirCount"
        @click="emit('importSelected')"
      >
        <AppIcon name="upload" :size="12" /> <span class="ag-action-label">入库选中</span>
      </button>
      <button
        class="btn sm ag-bulk-action"
        type="button"
        data-tip="删除所选链接或副本；链接只删除链接，技能库源目录不受影响"
        aria-label="删除所选"
        :disabled="!deleteCount || bulkBusy"
        @click="emit('removeSelected')"
      >
        <AppIcon name="trash" :size="12" /> <span class="ag-action-label">删除所选</span>
      </button>
      <button
        class="btn sm ag-bulk-action"
        type="button"
        data-tip="把所选技能打包导出为 .zip"
        aria-label="导出选中"
        :disabled="!exportCount"
        @click="emit('exportSelected')"
      >
        <AppIcon name="download" :size="12" /> <span class="ag-action-label">导出选中</span>
      </button>
      <button
        class="btn sm ag-wide-action"
        type="button"
        data-tip="检查并修复指向已不存在目录的链接"
        aria-label="修复无效链接"
        @click="emit('repair')"
      >
        <AppIcon name="unlink" :size="12" /> <span class="ag-action-label">修复无效链接</span>
      </button>
      <button
        class="btn sm ag-wide-action"
        type="button"
        data-tip="重新扫描该 Agent 目录并刷新技能状态"
        aria-label="刷新"
        @click="emit('refresh')"
      >
        <AppIcon name="refresh" :size="12" /> <span class="ag-action-label">刷新</span>
      </button>
      <div ref="moreRef" class="ag-more">
        <button
          class="btn sm icon-only"
          type="button"
          :aria-expanded="moreOpen"
          data-tip="更多 Agent 操作"
          aria-label="更多 Agent 操作"
          @click.stop="moreOpen = !moreOpen"
        >
          <AppIcon name="more" :size="16" />
        </button>
        <div v-if="moreOpen" class="ag-more-menu" role="menu">
          <button type="button" role="menuitem" @click="run(() => emit('edit'))">
            <AppIcon name="settings" :size="12" /> 编辑 Agent
          </button>
          <button type="button" role="menuitem" :disabled="!deleteCount || bulkBusy" @click="run(() => emit('removeSelected'))">
            <AppIcon name="trash" :size="12" /> 删除所选
          </button>
          <button type="button" role="menuitem" :disabled="!exportCount" @click="run(() => emit('exportSelected'))">
            <AppIcon name="download" :size="12" /> 导出选中
          </button>
          <button type="button" role="menuitem" @click="run(() => emit('repair'))">
            <AppIcon name="unlink" :size="12" /> 修复无效链接
          </button>
          <button type="button" role="menuitem" @click="run(() => emit('refresh'))">
            <AppIcon name="refresh" :size="12" /> 刷新
          </button>
        </div>
      </div>
      <button
        class="btn sm primary ag-add-skill"
        type="button"
        data-tip="从技能库选择技能加入当前 Agent"
        aria-label="添加技能"
        @click="emit('addSkill')"
      >
        <AppIcon name="plus" :size="12" /> <span class="ag-action-label">添加技能</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.ag-more {
  position: relative;
  display: none;
}

.ag-more-menu {
  position: absolute;
  top: calc(100% + 6px);
  right: 0;
  z-index: 60;
  min-width: 154px;
  padding: 5px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--panel);
  box-shadow:
    0 16px 36px -16px rgba(16, 18, 22, .35),
    0 4px 10px -6px rgba(16, 18, 22, .2);
  display: grid;
  gap: 2px;
}

.ag-more-menu button {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  height: 28px;
  padding: 0 8px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-2);
  font: inherit;
  font-size: 11px;
  text-align: left;
  cursor: pointer;
}

.ag-more-menu button:hover {
  background: var(--panel-2);
  color: var(--text);
}

.ag-actions-compact .ag-action-label {
  display: none;
}

.ag-actions-compact .ag-add-skill,
.ag-actions-compact .ag-wide-action,
.ag-actions-compact .ag-bulk-action {
  min-width: 28px;
  justify-content: center;
  padding-left: 7px;
  padding-right: 7px;
}

@media (max-width: 960px) {
  .ag-actions .ag-action-label {
    display: none;
  }

  .ag-actions .ag-add-skill,
  .ag-actions .ag-wide-action,
  .ag-actions .ag-bulk-action {
    min-width: 28px;
    justify-content: center;
    padding-left: 7px;
    padding-right: 7px;
  }
}

.ag-title-line {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.ag-title-line h2 {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-edit-btn {
  flex: none;
  width: 22px;
  height: 22px;
}

@media (max-width: 780px) {
  .ag-head {
    position: relative;
    z-index: 20;
  }

  .ag-more {
    display: block;
  }
}
</style>