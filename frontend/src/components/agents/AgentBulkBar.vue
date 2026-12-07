<script setup lang="ts">
/**
 * Agent 页底部的批量条：已选数量、批量导入、清空选择。
 *
 * 样式在 base.css（`.bulkbar`），这里只管结构与事件。
 */
import AppIcon from "@/components/AppIcon.vue";

defineProps<{ count: number }>();

const emit = defineEmits<{
  importSelected: [];
  clear: [];
}>();
</script>

<template>
  <div class="bulkbar">
    <span>{{ $t("agents.selected_skills", { count }) }}</span>
    <button class="btn sm" type="button" @click="emit('importSelected')">
      <AppIcon name="download" :size="12" /> {{ $t("agents.batch_import") }}
    </button>
    <button class="icon-btn sm" type="button" :data-tip="$t('agents.clear_selections')" :aria-label="$t('agents.clear_selections')" @click="emit('clear')">
      <AppIcon name="x" :size="12" />
    </button>
  </div>
</template>