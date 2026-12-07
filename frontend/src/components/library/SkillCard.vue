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
      :aria-label="$t('library.view_skill_title', { disabled: skill.enabled ? '' : $t('library.disabled_suffix') }) + skill.name"
      :title="$t('library.view_skill_title', { disabled: skill.enabled ? '' : $t('library.disabled_suffix') })"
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
              :aria-label="skill.favorite ? $t('library.unfavorite_named', { name: skill.name }) : $t('library.favorite_named', { name: skill.name })"
              :title="skill.favorite ? $t('library.unfavorite') : $t('library.favorite')"
              @click.stop="emit('favorite')"
              @keydown.stop
            ><AppIcon name="star" :size="12" /></button>
            <span v-if="showNameTag" class="lg-skillname" :title="$t('library.skill_md_name', { name: skillName(skill) })">{{ skillName(skill) }}</span>
          </div>
        </div>
        <button
          v-if="updateAvailable"
          class="badge update-badge"
          type="button"
          :disabled="updating"
          :title="$t('library.update_named', { name: skill.name })"
          :aria-label="$t('library.update_named', { name: skill.name })"
          @click.stop="emit('update')"
          @keydown.stop
        >{{ updating ? $t("library.updating") : $t("library.has_update") }}</button>
        <span v-if="!skill.enabled" class="badge">{{ $t("library.disable") }}</span>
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
          :title="$t('library.tags_tip', { tag })"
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
        <span class="lg-time" :title="$t('library.last_updated', { date: absDate(skill) })">{{ absDate(skill) }}</span>
      </div>
    </div>
    <button
      class="lg-check"
      :class="{ on: checked }"
      type="button"
      :title="$t('library.select_this_skill')"
      :aria-label="$t('library.select_this_skill')"
      @click.stop="emit('check')"
    ><AppIcon name="check" :size="10" /></button>
    <div class="lg-actions" @click.stop>
      <button
        class="skill-switch"
        :class="{ on: skill.enabled }"
        type="button"
        role="switch"
        :aria-checked="skill.enabled"
        :data-tip="skill.enabled ? $t('library.enabled_disable_hint') : $t('library.disabled_enable_hint')"
        :aria-label="skill.enabled ? $t('library.disable_skill') : $t('library.enable_skill')"
        @click.stop="emit('toggle')"
      ><span></span></button>
      <button
        class="btn sm lg-action"
        type="button"
        :disabled="!skill.enabled"
        :data-tip="skill.enabled ? $t('library.distribute_skill') : $t('library.skill_disabled_hint')"
        :aria-label="skill.enabled ? $t('library.distribute_skill') : $t('library.skill_disabled_hint')"
        @click.stop="skill.enabled && emit('distribute')"
      ><AppIcon name="distribute" :size="11" /><span class="lg-action-label">{{ $t("library.distribute") }}</span></button>
      <button
        class="btn sm danger-hover lg-action"
        type="button"
        :data-tip="$t('library.delete_skill')"
        :aria-label="$t('library.delete_skill')"
        @click.stop="emit('remove')"
      ><AppIcon name="trash" :size="11" /><span class="lg-action-label">{{ $t("library.delete") }}</span></button>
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