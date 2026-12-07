<script setup lang="ts">
/**
 * Agent 页左侧的目标列表：图标、名称、目录与已分发数量。
 *
 * 只负责渲染与选中事件；宽度拖拽手柄在页面里，因为它要动布局变量。
 */
import AgentGlyph from "@/components/AgentGlyph.vue";
import type { Agent } from "@/lib/types";

defineProps<{
  agents: Agent[];
  currentId: string;
  /** 每个 Agent 已分发的技能数。 */
  countOf: (id: string) => number;
}>();

const emit = defineEmits<{ select: [agent: Agent] }>();
</script>

<template>
  <aside class="agent-side">
    <div class="agent-side-label">Agent</div>
    <button
      v-for="a in agents"
      :key="a.id"
      class="ag-item"
      :class="{ active: a.id === currentId, idle: !a.detected }"
      type="button"
      :data-tip="a.path"
      :aria-current="a.id === currentId"
      :aria-label="a.path"
      @click="emit('select', a)"
    >
      <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="24" />
      <span class="ag-meta"
        ><b>{{ a.name }}</b><span class="mono">{{ a.path }}</span></span
      >
      <span class="ag-count">{{ countOf(a.id) }}</span>
    </button>
  </aside>
</template>

<style scoped>
.ag-item.idle {
  opacity: 0.55;
}

.ag-item.idle:hover {
  opacity: 0.78;
}
</style>