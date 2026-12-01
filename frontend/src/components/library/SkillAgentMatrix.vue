<script setup lang="ts">
import { computed } from "vue";

import type { Agent, Skill } from "@/lib/types";

const props = defineProps<{
  skill: Skill;
  agents: Agent[];
  limit?: number;
}>();

const emit = defineEmits<{
  (e: "toggle", agentId: string): void;
  (e: "open"): void;
}>();

const matrix = computed(() => {
  const list = [...props.agents];
  const known = new Set(list.map((agent) => agent.id));
  for (const id of props.skill.agents) {
    if (known.has(id)) continue;
    const agent = props.agents.find((item) => item.id === id);
    if (agent) list.push(agent);
  }
  return list.slice(0, props.limit ?? 6).map((agent) => ({
    id: agent.id,
    short: agent.short || agent.name.slice(0, 2),
    name: agent.name,
    assigned: props.skill.agents.includes(agent.id),
    style: {
      background: agent.color || "#94a3b8",
      width: "17px",
      height: "17px",
      fontSize: "7.6px",
    },
  }));
});
</script>

<template>
  <div class="r-agents agent-matrix">
    <button
      v-for="item in matrix"
      :key="item.id"
      class="agent-dot"
      :class="{ off: !item.assigned }"
      :style="item.style"
      :disabled="!skill.enabled && !item.assigned"
      :title="item.assigned ? `${item.name} · 点击移除` : skill.enabled ? `${item.name} · 点击分发` : '技能已禁用，先启用再分发'"
      type="button"
      @click.stop="emit('toggle', item.id)"
    >{{ item.short }}</button>
    <span v-if="!matrix.length" class="muted grid-note">未探测到 Agent</span>
    <button
      v-if="props.agents.length > (props.limit ?? 6)"
      class="agent-add"
      type="button"
      :disabled="!skill.enabled"
      :data-tip="skill.enabled ? `查看全部 ${props.agents.length} 个 Agent` : '技能已禁用，先启用再分发'"
      :aria-label="skill.enabled ? `查看全部 ${props.agents.length} 个 Agent` : '技能已禁用，先启用再分发'"
      @click.stop="skill.enabled && emit('open')"
    >+{{ props.agents.length - (props.limit ?? 6) }}</button>
    <button
      v-else-if="matrix.length"
      class="agent-add"
      type="button"
      :disabled="!skill.enabled"
      :data-tip="skill.enabled ? '选择分发目标' : '技能已禁用，先启用再分发'"
      :aria-label="skill.enabled ? '选择分发目标' : '技能已禁用，先启用再分发'"
      @click.stop="skill.enabled && emit('open')"
    >+</button>
  </div>
</template>

<style scoped>
.agent-matrix { gap: 3px; }
.agent-dot.off { opacity: .28; filter: grayscale(.75); }
.grid-note { font-size: 10.5px; }
</style>
