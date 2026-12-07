<script setup lang="ts">
/**
 * 技能库的列表行。
 *
 * 只负责渲染与抛事件：选中、收藏、更新、启停、删除都在页面里处理。
 * 目录名是主名称，SKILL.md 里的 name 作为后面的标签。
 */
import { computed } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import { folderName } from "@/lib/library-filters";
import { absDate, skillName, sourceCls, sourceLabel, statusBadges } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";

export interface AgentDot {
  id: string;
  icon: string;
  short: string;
  color: string;
  size: number;
  name: string;
}

const props = defineProps<{
  skill: Skill;
  index: number;
  checked: boolean;
  active: boolean;
  updating: boolean;
  /** 市场里有比本地更新的版本；徽标文案由 statusBadges 决定。 */
  updateAvailable: boolean;
  dots: AgentDot[];
}>();

const emit = defineEmits<{
  open: [event: Event];
  check: [];
  favorite: [];
  update: [];
  toggle: [];
  remove: [];
  distribute: [];
}>();

const showNameTag = computed(() => !!props.skill.name && props.skill.name !== folderName(props.skill));
const badges = computed(() => statusBadges(props.skill, props.updateAvailable));
</script>

<template>
  <div
    class="row"
    :class="{ selected: active, checked, disabled: !skill.enabled }"
    role="button"
    tabindex="0"
    :aria-label="$t('library.view_skill_title', { disabled: skill.enabled ? '' : $t('library.disabled_suffix') }) + skill.name"
    @click="emit('open', $event)"
    @keydown.enter.prevent="emit('open', $event)"
    @keydown.space.prevent="emit('open', $event)"
  >
    <div class="r-idx">{{ index + 1 }}</div>
    <button
      class="checkbox r-check"
      :class="{ on: checked }"
      type="button"
      :aria-pressed="checked"
      :aria-label="$t('library.select')"
      :title="$t('library.select_this_skill')"
      @click.stop="emit('check')"
    ><AppIcon name="check" :size="10" /></button>
    <div class="skill-ico">{{ skill.icon }}</div>
    <div class="r-main">
      <div class="r-name">
        <span class="r-folder">{{ folderName(skill) }}</span>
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
        <span v-if="showNameTag" class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(skill) })">{{ skillName(skill) }}</span>
      </div>
      <div class="r-desc">{{ skill.desc }}</div>
    </div>
    <div class="r-status c-status">
      <template v-for="badge in badges" :key="badge.label">
        <button
          v-if="badge.update"
          class="badge update-badge"
          :class="badge.cls"
          type="button"
          :disabled="updating"
          :title="$t('library.update_named', { name: skill.name })"
          :aria-label="$t('library.update_named', { name: skill.name })"
          @click.stop="emit('update')"
          @keydown.stop
        >{{ updating ? $t("library.updating") : badge.label }}</button>
        <span v-else class="badge" :class="badge.cls">{{ badge.label }}</span>
      </template>
    </div>
    <div class="r-source c-source">
      <span class="badge src-badge" :class="sourceCls(skill.source)">
        <AppIcon v-if="skill.source === 'ai'" name="sparkles" :size="9" />{{ sourceLabel(skill.source) }}
      </span>
    </div>
    <div class="r-agents c-agents">
      <AgentGlyph
        v-for="dot in dots"
        :key="dot.id"
        class="agent-dot"
        :icon="dot.icon"
        :short="dot.short"
        :color="dot.color"
        :size="dot.size"
        :title="dot.name"
      />
      <span v-if="skill.agents.length > 3" class="agent-more">+{{ skill.agents.length - 3 }}</span>
      <button
        class="agent-add"
        type="button"
        :disabled="!skill.enabled"
        :data-tip="skill.enabled ? $t('library.distribute_other') : $t('library.skill_disabled_hint')"
        :aria-label="skill.enabled ? $t('library.distribute_other') : $t('library.skill_disabled_hint')"
        @click.stop="skill.enabled && emit('distribute')"
      >+</button>
      <span v-if="!skill.enabled" class="muted cell-note">{{ $t("library.disabled") }}</span>
      <span v-else-if="skill.agents.length === 0" class="muted cell-note">{{ $t("library.not_distributed") }}</span>
    </div>
    <div class="r-time c-time">{{ absDate(skill) }}</div>
    <div class="r-actions c-actions">
      <button
        class="skill-switch"
        :class="{ on: skill.enabled }"
        type="button"
        role="switch"
        :aria-checked="skill.enabled"
        :data-tip="skill.enabled ? $t('library.disable_remove_hint') : $t('library.enable_back_hint')"
        :aria-label="skill.enabled ? $t('library.disable_skill') : $t('library.enable_skill')"
        @click.stop="emit('toggle')"
      ><span></span></button>
      <button
        class="icon-btn sm danger-hover"
        type="button"
        :data-tip="$t('library.delete_skills_move_to_recycle_bin_undistribute')"
        :aria-label="$t('library.delete_skill')"
        @click.stop="emit('remove')"
      >
        <AppIcon name="trash" :size="12" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.r-actions {
  display: flex;
  gap: 2px;
  align-items: center;
  justify-content: flex-end;
}

.agent-dot {
  border: 0;
  cursor: pointer;
  padding: 0;
}

.agent-add {
  border: 0;
  background: transparent;
  color: var(--text-3);
  cursor: pointer;
  padding: 0 2px;
  font-size: 12px;
}

.agent-add:hover {
  color: var(--accent);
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