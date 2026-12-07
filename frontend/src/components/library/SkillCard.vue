<script setup lang="ts">
/**
 * 技能库的卡片。悬停后在卡片底部浮出操作条，
 * 卡片自身宽度不足 300px 时，分发/删除只留图标。
 */
import { computed } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import SkillAgentMatrix from "@/components/library/SkillAgentMatrix.vue";
import { folderName } from "@/lib/library-filters";
import { absDate, skillName, sourceCls, sourceLabel } from "@/lib/skill-view";
import { tagOf } from "@/lib/tags";
import type { Agent, Skill } from "@/lib/types";

const props = defineProps<{
  skill: Skill;
  index: number;
  checked: boolean;
  active: boolean;
  updating: boolean;
  updateAvailable: boolean;
  agents: Agent[];
}>();

const emit = defineEmits<{
  open: [];
  check: [];
  favorite: [];
  update: [];
  toggle: [];
  remove: [];
  distribute: [];
  toggleAgent: [agentId: string];
}>();

const showNameTag = computed(() => !!props.skill.name && props.skill.name !== folderName(props.skill));
</script>

<template>
  <div class="lg-wrap" :class="{ checked }" :style="{ '--i': Math.min(index, 12) }">
    <div
      class="lg-card"
      :class="{ active, disabled: !skill.enabled }"
      role="button"
      tabindex="0"
      :aria-label="`查看技能详情：${skill.name}${skill.enabled ? '' : '（已禁用）'}`"
      :title="`查看技能详情${skill.enabled ? '' : '（已禁用）'}`"
      @click="emit('open')"
      @keydown.enter.prevent="emit('open')"
      @keydown.space.prevent="emit('open')"
    >
      <div class="lg-top">
        <div class="skill-ico lg-ico">{{ skill.icon }}</div>
        <div class="lg-title">
          <div class="lg-name">
            <span class="lg-folder">{{ folderName(skill) }}</span>
            <button
              class="favorite-btn favorite-inline"
              :class="{ on: skill.favorite }"
              type="button"
              :aria-pressed="!!skill.favorite"
              :aria-label="skill.favorite ? `取消收藏 ${skill.name}` : `收藏 ${skill.name}`"
              :title="skill.favorite ? '取消收藏' : '收藏'"
              @click.stop="emit('favorite')"
              @keydown.stop
            ><AppIcon name="star" :size="12" /></button>
            <span v-if="showNameTag" class="lg-skillname" :title="`SKILL.md 名称：${skillName(skill)}`">{{ skillName(skill) }}</span>
          </div>
        </div>
        <button
          v-if="updateAvailable"
          class="badge update-badge"
          type="button"
          :disabled="updating"
          :title="`更新 ${skill.name}`"
          :aria-label="`更新 ${skill.name}`"
          @click.stop="emit('update')"
          @keydown.stop
        >{{ updating ? "更新中…" : "有更新" }}</button>
        <span v-if="!skill.enabled" class="badge">禁用</span>
      </div>
      <div class="lg-desc">{{ skill.desc }}</div>
      <div class="rowflex lg-tags">
        <span class="badge src-badge" :class="sourceCls(skill.source)">
          <AppIcon v-if="skill.source === 'ai'" name="sparkles" :size="9" />{{ sourceLabel(skill.source) }}
        </span>
        <span
          v-for="tag in skill.tags.slice(0, 2)"
          :key="tag"
          class="tag"
          :style="{ '--tag-c': tagOf(tag).color }"
          :title="`标签：${tag}`"
        >{{ tag }}</span>
        <span class="badge outline">v{{ skill.version }}</span>
      </div>
      <div class="lg-foot">
        <SkillAgentMatrix
          :skill="skill"
          :agents="agents"
          @toggle="emit('toggleAgent', $event)"
          @open="emit('distribute')"
        />
        <span class="lg-time" :title="`最后更新：${absDate(skill)}`">{{ absDate(skill) }}</span>
      </div>
    </div>
    <button
      class="lg-check"
      :class="{ on: checked }"
      type="button"
      title="选择此技能"
      aria-label="选择此技能"
      @click.stop="emit('check')"
    ><AppIcon name="check" :size="10" /></button>
    <div class="lg-actions" @click.stop>
      <button
        class="skill-switch"
        :class="{ on: skill.enabled }"
        type="button"
        role="switch"
        :aria-checked="skill.enabled"
        :data-tip="skill.enabled ? '已启用，点击停用' : '已停用，点击启用'"
        :aria-label="skill.enabled ? '停用技能' : '启用技能'"
        @click.stop="emit('toggle')"
      ><span></span></button>
      <button
        class="btn sm lg-action"
        type="button"
        :disabled="!skill.enabled"
        :data-tip="skill.enabled ? '分发技能' : '技能已禁用，先启用再分发'"
        :aria-label="skill.enabled ? '分发技能' : '技能已禁用，先启用再分发'"
        @click.stop="skill.enabled && emit('distribute')"
      ><AppIcon name="distribute" :size="11" /><span class="lg-action-label">分发</span></button>
      <button
        class="btn sm danger-hover lg-action"
        type="button"
        data-tip="删除技能"
        aria-label="删除技能"
        @click.stop="emit('remove')"
      ><AppIcon name="trash" :size="11" /><span class="lg-action-label">删除</span></button>
    </div>
  </div>
</template>

<style scoped>
.lg-ico {
  width: 30px;
  height: 30px;
  font-size: 15px;
}

.lg-title {
  min-width: 0;
  flex: 1;
  text-align: left;
}

.lg-tags {
  flex-wrap: wrap;
  gap: 4px;
}

.lg-actions {
  position: absolute;
  left: 8px;
  right: 8px;
  bottom: 8px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  min-height: 31px;
  padding: 4px 6px;
  border: 1px solid color-mix(in oklab, var(--border) 72%, #fff);
  border-radius: 9px;
  background: color-mix(in oklab, var(--panel) 90%, transparent);
  backdrop-filter: blur(14px) saturate(1.4);
  box-shadow:
    0 6px 18px -10px rgba(16, 18, 22, 0.45),
    inset 0 1px 0 rgba(255, 255, 255, 0.7);
  z-index: 4;
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transform: translateY(5px);
  transition:
    opacity var(--dur) var(--ease),
    transform var(--dur) var(--ease),
    visibility var(--dur) var(--ease);
}

.lg-wrap:hover .lg-actions,
.lg-wrap:focus-within .lg-actions {
  opacity: 1;
  visibility: visible;
  pointer-events: auto;
  transform: translateY(0);
}

.lg-actions .lg-action {
  height: 26px;
  padding: 0 7px;
  gap: 4px;
  flex: none;
  white-space: nowrap;
}

/* 卡片自身宽度不足 300px 时，分发/删除只保留图标。 */
@container (max-width: 300px) {
  .lg-actions .lg-action-label {
    display: none;
  }

  .lg-actions .lg-action {
    width: 26px;
    padding: 0;
    justify-content: center;
  }
}

.skill-switch {
  width: 30px;
  height: 17px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: 99px;
  background: var(--panel-2);
  position: relative;
  cursor: pointer;
  flex: none;
  transition: background var(--dur) var(--ease), border-color var(--dur) var(--ease);
}

.skill-switch span {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 11px;
  height: 11px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(16, 18, 22, 0.25);
  transition: transform var(--dur) var(--ease);
}

.skill-switch.on {
  background: var(--accent);
  border-color: var(--accent);
}

.skill-switch.on span {
  transform: translateX(13px);
}
</style>