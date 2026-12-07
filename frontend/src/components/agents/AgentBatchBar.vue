<script setup lang="ts">
/**
 * Agent 已分发技能上方的批量条：计数、默认分发方式、选中数、全选/全不选、批量导入、视图切换。
 *
 * 样式全部在 base.css（`.ag-bar` / `.ag-selected` / `.ghost-chip`），这里只管结构与事件。
 */
import AppIcon from "@/components/AppIcon.vue";

defineProps<{
  skillCount: number;
  mode?: string;
  selectedCount: number;
  viewMode: "list" | "card";
}>();

const emit = defineEmits<{
  checkAll: [];
  checkNone: [];
  batchImport: [];
  setView: [mode: "list" | "card"];
}>();
</script>

<template>
  <div class="ag-bar">
    <span>{{ $t("agents.skill_count", { count: skillCount }) }}</span>
    <span class="muted">·</span>
    <span>{{ $t("agents.default_mode", { mode: mode === "copy" ? $t("agents.copy") : $t("agents.link") }) }}</span>
    <div class="grow"></div>
    <span class="ag-selected">{{ selectedCount ? $t("agents.selected", { count: selectedCount }) : "" }}</span>
    <button class="chip ghost-chip" type="button" :data-tip="$t('agents.select_all_the_skills_of_the_current_agent')" @click="emit('checkAll')">
      {{ $t("agents.select_all") }}
    </button>
    <button class="chip ghost-chip" type="button" :data-tip="$t('agents.clear_selections')" @click="emit('checkNone')">{{ $t("agents.unselect_all") }}</button>
    <button
      class="btn sm"
      type="button"
      :disabled="!selectedCount"
      :data-tip="$t('agents.synchronize_the_selected_skills_from_the_agent_directory_back_to')"
      @click="emit('batchImport')"
    >
      <AppIcon name="download" :size="12" /> {{ $t("agents.batch_import") }}
    </button>
    <div class="seg">
      <button
        type="button"
        :class="{ active: viewMode === 'list' }"
        :data-tip="$t('agents.list_view')"
        :aria-label="$t('agents.list_view')"
        @click="emit('setView', 'list')"
      >
        <AppIcon name="list" :size="12" />
      </button>
      <button
        type="button"
        :class="{ active: viewMode === 'card' }"
        :data-tip="$t('agents.card_view')"
        :aria-label="$t('agents.card_view')"
        @click="emit('setView', 'card')"
      >
        <AppIcon name="grid" :size="12" />
      </button>
    </div>
  </div>
</template>