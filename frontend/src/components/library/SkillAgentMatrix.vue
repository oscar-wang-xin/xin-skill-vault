<script setup lang="ts">
import { computed } from "vue";

import type { Agent, Skill } from "@/lib/types";
import AgentGlyph from "@/components/AgentGlyph.vue";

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
    icon: agent.icon || "",
    short: agent.short || agent.name.slice(0, 2),
    color: agent.color || "#94a3b8",
    name: agent.name,
    assigned: props.skill.agents.includes(agent.id),
  }));
});
</script>

<template>
  <div class="r-agents agent-matrix">
    <button
      v-for="item in matrix"
      :key="item.id"
      class="agent-slot"
      :class="{ off: !item.assigned }"
      :disabled="!skill.enabled && !item.assigned"
      :title="item.assigned ? $t('library.agent_click_remove', { name: item.name }) : skill.enabled ? $t('library.agent_click_add', { name: item.name }) : $t('library.skill_disabled_hint')"
      :aria-label="item.assigned ? $t('library.agent_click_remove', { name: item.name }) : skill.enabled ? $t('library.agent_click_add', { name: item.name }) : $t('library.skill_disabled_hint')"
      type="button"
      @click.stop="emit('toggle', item.id)"
    ><AgentGlyph :icon="item.icon" :short="item.short" :color="item.color" :size="17" /></button>
    <span v-if="!matrix.length" class="muted grid-note">{{ $t("library.agent_not_detected") }}</span>
    <button
      v-if="props.agents.length > (props.limit ?? 6)"
      class="agent-add"
      type="button"
      :disabled="!skill.enabled"
      :data-tip="skill.enabled ? $t('library.view_all_agents', { count: props.agents.length }) : $t('library.skill_disabled_hint')"
      :aria-label="skill.enabled ? $t('library.view_all_agents', { count: props.agents.length }) : $t('library.skill_disabled_hint')"
      @click.stop="skill.enabled && emit('open')"
    >+{{ props.agents.length - (props.limit ?? 6) }}</button>
    <button
      v-else-if="matrix.length"
      class="agent-add"
      type="button"
      :disabled="!skill.enabled"
      :data-tip="skill.enabled ? $t('library.choose_target') : $t('library.skill_disabled_hint')"
      :aria-label="skill.enabled ? $t('library.choose_target') : $t('library.skill_disabled_hint')"
      @click.stop="skill.enabled && emit('open')"
    >+</button>
  </div>
</template>

<style scoped>
.agent-matrix { gap: 3px; }
.agent-slot {
  display: grid;
  place-items: center;
  flex: none;
  padding: 0;
  border: 0;
  background: none;
  line-height: 0;
  cursor: pointer;
}

.agent-slot.off { opacity: .28; filter: grayscale(.75); }
.grid-note { font-size: 10.5px; }
</style>
