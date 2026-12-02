<script setup lang="ts">
import { computed } from "vue";

import type { Skill, SkillGroup } from "@/lib/types";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";

const props = defineProps<{
  group: SkillGroup;
  skills: Skill[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "edit"): void;
  (e: "add"): void;
  (e: "open-skill", skill: Skill): void;
  (e: "remove", skillId: string): void;
}>();

const members = computed(() =>
  (props.group.skills || [])
    .map((id) => props.skills.find((skill) => skill.id === id))
    .filter((skill): skill is Skill => !!skill),
);
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <section class="modal group-detail" role="dialog" aria-modal="true" aria-labelledby="group-detail-title">
      <header class="modal-head">
        <div class="group-detail-heading">
          <span class="group-detail-ico" :style="{ background: `${group.color}1a`, color: group.color }">
            <AppIcon :name="group.icon || 'layers'" :size="18" />
          </span>
          <div>
            <h3 id="group-detail-title">{{ group.name }}</h3>
            <p>{{ group.desc || "暂无简介" }}</p>
          </div>
        </div>
        <button class="icon-btn" type="button" data-tip="关闭" aria-label="关闭" @click="emit('close')">
          <AppIcon name="x" :size="16" />
        </button>
      </header>

      <div v-if="group.tags?.length" class="group-detail-tags">
        <span v-for="tag in group.tags" :key="tag" class="badge outline">{{ tag }}</span>
      </div>

      <div class="group-detail-toolbar">
        <span class="muted">{{ members.length }} 个技能</span>
        <div class="grow"></div>
        <button class="btn sm" type="button" @click="emit('edit')"><AppIcon name="edit" :size="12" /> 编辑组合</button>
        <button class="btn primary sm" type="button" @click="emit('add')"><AppIcon name="plus" :size="13" /> 添加技能</button>
      </div>

      <div class="group-detail-list">
        <div
          v-for="skill in members"
          :key="skill.id"
          class="group-skill-row"
          role="button"
          tabindex="0"
          :aria-label="`打开技能详情：${skill.name}`"
          @click="emit('open-skill', skill)"
          @keydown.enter.prevent="emit('open-skill', skill)"
          @keydown.space.prevent="emit('open-skill', skill)"
        >
          <span class="group-skill-ico">{{ skill.icon || "📦" }}</span>
          <span class="group-skill-main">
            <strong>{{ skill.name }}</strong>
            <small>{{ skill.desc || skill.slug }}</small>
          </span>
          <span class="badge outline">{{ skill.version }}</span>
          <button
            class="icon-btn sm group-skill-remove"
            type="button"
            title="移出组合"
            :aria-label="`把 ${skill.name} 移出组合`"
            @click.stop="emit('remove', skill.id)"
            @keydown.stop
          >
            <AppIcon name="x" :size="12" />
          </button>
        </div>
        <EmptyState
          v-if="!members.length"
          icon="layers"
          title="组合还是空的"
          desc="添加技能后，这里会显示组合内的技能列表。"
        >
          <button class="btn primary sm" type="button" @click="emit('add')">添加技能</button>
        </EmptyState>
      </div>
    </section>
  </div>
</template>

<style scoped>
.group-detail {
  width: min(680px, calc(100vw - 32px));
  max-height: min(720px, calc(100vh - 80px));
  display: flex;
  flex-direction: column;
}
.group-detail-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.group-detail-heading > div { min-width: 0; }
.group-detail-heading h3 { margin: 0; }
.group-detail-heading p {
  margin: 3px 0 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.group-detail-ico {
  width: 34px;
  height: 34px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 9px;
}
.group-detail-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  padding: 0 18px 4px;
}
.group-detail-toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 8px 18px;
  flex: none;
}
.group-detail-toolbar .grow { flex: 1; }
.group-detail-list {
  min-height: 180px;
  overflow: auto;
  padding: 0 12px 14px;
}
.group-skill-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 8px;
  border: 0;
  border-bottom: 1px solid var(--border-soft);
  background: transparent;
  color: var(--text);
  text-align: left;
}
.group-skill-row:hover { background: var(--panel-2); }
.group-skill-row:last-of-type { border-bottom: 0; }
.group-skill-ico {
  width: 28px;
  height: 28px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 7px;
  background: var(--panel-3);
}
.group-skill-main {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.group-skill-main strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
}
.group-skill-main small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-3);
  font-size: 10.5px;
}
.group-skill-remove { flex: none; }
</style>
