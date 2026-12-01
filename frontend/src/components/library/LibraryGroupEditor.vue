<script setup lang="ts">
import { ref, watch } from "vue";

import type { Agent, Skill } from "@/lib/types";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

export interface GroupDraft {
  id: string;
  name: string;
  desc: string;
  color: string;
  icon: string;
  skills: string[];
  agents: string[];
}

const props = defineProps<{
  group: GroupDraft | null;
  skills: Skill[];
  agents: Agent[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "save", draft: GroupDraft): void;
}>();

const local = ref<GroupDraft | null>(null);

watch(
  () => props.group,
  (value) => {
    local.value = value
      ? { ...value, skills: [...value.skills], agents: [...value.agents] }
      : null;
  },
  { immediate: true },
);

const toggle = (id: string) => {
  if (!local.value) return;
  const list = local.value.skills;
  const index = list.indexOf(id);
  if (index >= 0) list.splice(index, 1);
  else list.push(id);
};

const toggleAgent = (id: string) => {
  if (!local.value) return;
  const index = local.value.agents.indexOf(id);
  if (index >= 0) local.value.agents.splice(index, 1);
  else local.value.agents.push(id);
};
</script>

<template>
  <div v-if="local" class="overlay" @click.self="emit('close')">
    <div class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <div>
          <h3>{{ local.id ? "编辑组合" : "新建组合" }}</h3>
          <p>组合只做整理与分发，不会复制或删除技能。</p>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" @click="emit('close')" aria-label="关闭">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div class="form-row">
          <label>名称</label>
          <input v-model="local.name" class="input" placeholder="例如：前端设计" />
        </div>
        <div class="form-row">
          <label>简介</label>
          <input v-model="local.desc" class="input" placeholder="这组技能解决什么问题" />
        </div>
        <div class="form-row">
          <label>默认 Agent（{{ local.agents.length }}）</label>
          <div class="group-pick-list">
            <label v-for="a in agents" :key="a.id" class="group-pick">
              <input type="checkbox" :checked="local.agents.includes(a.id)" @change="toggleAgent(a.id)" />
              <AgentGlyph :icon="a.icon" :short="a.short || a.name.slice(0, 2)" :color="a.color || '#94a3b8'" :size="16" />
              <span>{{ a.name }}</span>
              <small>{{ a.id }}</small>
            </label>
          </div>
        </div>
        <div class="form-row">
          <label>包含技能（{{ local.skills.length }}）</label>
          <div class="group-pick-list">
            <label v-for="s in skills" :key="s.id" class="group-pick">
              <input type="checkbox" :checked="local.skills.includes(s.id)" @change="toggle(s.id)" />
              <span>{{ s.name }}</span>
              <small>{{ s.slug }}</small>
            </label>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <div class="grow"></div>
        <button class="btn" type="button" @click="emit('close')">取消</button>
        <button class="btn primary" type="button" @click="emit('save', local)">保存</button>
      </div>
    </div>
  </div>
</template>
