<script setup lang="ts">
/**
 * Agent 主区头部：图标、名称、目录、编辑入口，以及批量与常用操作。
 *
 * 「更多」菜单的开合放在组件里；批量动作的可用状态由页面计算后传入。
 */
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { useDismissable } from "@/composables/useDismissable";
import type { Agent } from "@/lib/types";

const props = defineProps<{
  agent: Agent;
  compact: boolean;
  selectedDirCount: number;
  deleteCount: number;
  exportCount: number;
  bulkBusy: boolean;
  repairBusy: boolean;
}>();

/**
 * 这类 Agent 只读真实目录，链接过去的技能对它不可见；
 * 在头部点明限制，用户才知道为什么分发结果落在副本上。
 */
const DIRECTORY_ONLY_AGENTS = new Set(["cherry"]);
const immutablePathAgent = computed(() => DIRECTORY_ONLY_AGENTS.has(props.agent.id));

const emit = defineEmits<{
  edit: [];
  importSelected: [];
  removeSelected: [];
  exportSelected: [];
  repair: [];
  refresh: [];
  addSkill: [];
  openDir: [];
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
        <button class="icon-btn sm ag-edit-btn" type="button" :data-tip="$t('agents.edit_agent_name_and_directory')" :aria-label="$t('agents.edit_agent')" @click="emit('edit')">
          <AppIcon name="settings" :size="12" />
        </button>
      </div>
      <button
        class="ag-path mono"
        type="button"
        :data-tip="$t('agents.open_skill_directory')"
        :aria-label="$t('agents.open_skill_directory')"
        @click="emit('openDir')"
      >
        {{ agent.path }}
      </button>
      <!-- 只有真实目录才能被识别的 Agent 在这里点明限制，避免用户困惑为什么分发成了副本 -->
      <span v-if="immutablePathAgent" class="badge info ag-path-note">
        <AppIcon name="info" :size="11" />
        {{ $t("agents.cherry_needs_directory") }}
      </span>
    </div>
    <div class="ag-actions" :class="{ 'ag-actions-compact': compact }">
      <button
        class="btn sm ag-bulk-action"
        type="button"
        :data-tip="$t('agents.import_selected_agent_entries_into_the_vault')"
        :aria-label="$t('agents.import_selected')"
        :disabled="!selectedDirCount"
        @click="emit('importSelected')"
      >
        <AppIcon name="upload" :size="12" /> <span class="ag-action-label">{{ $t("agents.import_selected") }}</span>
      </button>
      <button
        class="btn sm ag-bulk-action"
        type="button"
        :data-tip="$t('agents.delete_selected_links_or_copies_links_remove_only_the_link_and_t')"
        :aria-label="$t('agents.delete_selected')"
        :disabled="!deleteCount || bulkBusy"
        @click="emit('removeSelected')"
      >
        <AppIcon name="trash" :size="12" /> <span class="ag-action-label">{{ $t("agents.delete_selected") }}</span>
      </button>
      <button
        class="btn sm ag-bulk-action"
        type="button"
        :data-tip="$t('agents.package_selected_skills_as_a_zip')"
        :aria-label="$t('agents.export_selected')"
        :disabled="!exportCount"
        @click="emit('exportSelected')"
      >
        <AppIcon name="download" :size="12" /> <span class="ag-action-label">{{ $t("agents.export_selected") }}</span>
      </button>
      <button
        class="btn sm ag-wide-action"
        type="button"
        :data-tip="$t('agents.check_and_repair_links_that_point_to_directories_that_no_longer_')"
        :aria-label="$t('agents.fix_invalid_link')"
        :disabled="repairBusy"
        @click="emit('repair')"
      >
        <AppIcon name="unlink" :size="12" /> <span class="ag-action-label">{{ $t("agents.fix_invalid_link") }}</span>
      </button>
      <button
        class="btn sm ag-wide-action"
        type="button"
        :data-tip="$t('agents.rescan_the_agent_directory_and_refresh_the_skill_status')"
        :aria-label="$t('agents.refresh')"
        @click="emit('refresh')"
      >
        <AppIcon name="refresh" :size="12" /> <span class="ag-action-label">{{ $t("agents.refresh") }}</span>
      </button>
      <div ref="moreRef" class="ag-more">
        <button
          class="btn sm icon-only"
          type="button"
          :aria-expanded="moreOpen"
          :data-tip="$t('agents.more_agent_actions')"
          :aria-label="$t('agents.more_agent_actions')"
          @click.stop="moreOpen = !moreOpen"
        >
          <AppIcon name="more" :size="16" />
        </button>
        <div v-if="moreOpen" class="ag-more-menu" role="menu">
          <button type="button" role="menuitem" @click="run(() => emit('edit'))">
            <AppIcon name="settings" :size="12" /> {{ $t("agents.edit_agent") }}
          </button>
          <button type="button" role="menuitem" :disabled="!deleteCount || bulkBusy" @click="run(() => emit('removeSelected'))">
            <AppIcon name="trash" :size="12" /> {{ $t("agents.delete_selected") }}
          </button>
          <button type="button" role="menuitem" :disabled="!exportCount" @click="run(() => emit('exportSelected'))">
            <AppIcon name="download" :size="12" /> {{ $t("agents.export_selected") }}
          </button>
          <button type="button" role="menuitem" :disabled="repairBusy" @click="run(() => emit('repair'))">
            <AppIcon name="unlink" :size="12" /> {{ $t("agents.fix_invalid_link") }}
          </button>
          <button type="button" role="menuitem" @click="run(() => emit('refresh'))">
            <AppIcon name="refresh" :size="12" /> {{ $t("agents.refresh") }}
          </button>
        </div>
      </div>
      <button
        class="btn sm primary ag-add-skill"
        type="button"
        :data-tip="$t('agents.choose_skills_from_the_vault_to_add_to_the_current_agent')"
        :aria-label="$t('agents.add_skills')"
        @click="emit('addSkill')"
      >
        <AppIcon name="plus" :size="12" /> <span class="ag-action-label">{{ $t("agents.add_skills") }}</span>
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