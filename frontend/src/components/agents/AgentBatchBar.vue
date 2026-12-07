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
    <span>{{ skillCount }} 个技能</span>
    <span class="muted">·</span>
    <span>默认 {{ mode === "copy" ? "复制" : "链接" }}</span>
    <div class="grow"></div>
    <span class="ag-selected">{{ selectedCount ? `已选 ${selectedCount}` : "" }}</span>
    <button class="chip ghost-chip" type="button" data-tip="全选当前 Agent 的技能" @click="emit('checkAll')">
      全选
    </button>
    <button class="chip ghost-chip" type="button" data-tip="清空选择" @click="emit('checkNone')">全不选</button>
    <button
      class="btn sm"
      type="button"
      :disabled="!selectedCount"
      data-tip="把选中技能从该 Agent 目录同步回仓库；旧副本进回收站"
      @click="emit('batchImport')"
    >
      <AppIcon name="download" :size="12" /> 批量导入
    </button>
    <div class="seg">
      <button
        type="button"
        :class="{ active: viewMode === 'list' }"
        data-tip="列表视图"
        aria-label="列表视图"
        @click="emit('setView', 'list')"
      >
        <AppIcon name="list" :size="12" />
      </button>
      <button
        type="button"
        :class="{ active: viewMode === 'card' }"
        data-tip="卡片视图"
        aria-label="卡片视图"
        @click="emit('setView', 'card')"
      >
        <AppIcon name="grid" :size="12" />
      </button>
    </div>
  </div>
</template>