<script setup lang="ts">
import { computed, ref } from "vue";

import { useFocusTrap } from "@/composables/useFocusTrap";
import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import type { Skill, SkillGroup } from "@/lib/types";
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";


const props = defineProps<{
  group: SkillGroup;
  skills: Skill[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "add"): void;
  (e: "open-skill", skill: Skill): void;
  (e: "remove", skillId: string): void;
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => true), modalEl);

const members = computed(() =>
  (props.group.skills || [])
    .map((id) => props.skills.find((skill) => skill.id === id))
    .filter((skill): skill is Skill => !!skill),
);
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <section ref="modalEl" tabindex="-1" class="modal group-detail" role="dialog" aria-modal="true" aria-labelledby="group-detail-title">
      <header class="modal-head">
        <div class="group-detail-heading">
          <span class="group-detail-ico" :style="{ background: `${group.color}1a`, color: group.color }">
            <AppIcon :name="group.icon || 'layers'" :size="18" />
          </span>
          <div>
            <h3 id="group-detail-title">{{ group.name }}</h3>
            <p>{{ group.desc || $t("library.no_description") }}</p>
          </div>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('library.close')" :aria-label="$t('library.close')" @click="emit('close')">
          <AppIcon name="x" :size="16" />
        </button>
      </header>

      <div v-if="group.tags?.length" class="group-detail-tags">
        <span v-for="tag in group.tags" :key="tag" class="badge outline">{{ tag }}</span>
      </div>

      <div class="group-detail-toolbar">
        <span class="muted">{{ $t("library.group_member_count", { count: members.length }) }}</span>
        <div class="grow"></div>
        <button class="btn primary sm" type="button" @click="emit('add')"><AppIcon name="plus" :size="13" /> {{ $t("library.add_skills") }}</button>
      </div>

      <div class="group-detail-list">
        <div
          v-for="skill in members"
          :key="skill.id"
          class="group-skill-row"
          role="button"
          tabindex="0"
          :aria-label="$t('library.open_skill_aria', { name: skill.name })"
          @click="emit('open-skill', skill)"
          @keydown.enter.prevent="emit('open-skill', skill)"
          @keydown.space.prevent="emit('open-skill', skill)"
        >
          <span class="group-skill-ico">{{ skill.icon || "📦" }}</span>
          <span class="group-skill-main">
            <span class="group-skill-title">
              <strong>{{ folderName(skill) }}</strong>
              <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(skill) })">{{ skillName(skill) }}</span>
            </span>
            <small>{{ skill.desc || skill.slug }}</small>
          </span>
          <span class="badge outline">{{ skill.version }}</span>
          <button
            class="icon-btn sm group-skill-remove"
            type="button"
            :title="$t('library.remove_from_group')"
            :aria-label="$t('library.remove_from_group_aria', { name: skill.name })"
            @click.stop="emit('remove', skill.id)"
            @keydown.stop
          >
            <AppIcon name="x" :size="12" />
          </button>
        </div>
        <EmptyState
          v-if="!members.length"
          icon="layers"
          :title="$t('library.the_combination_is_still_empty')"
          :desc="$t('library.group_empty_desc')"
        >
          <button class="btn primary sm" type="button" @click="emit('add')">{{ $t("library.add_skills") }}</button>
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
/* 与技能库行一致：目录名 + SKILL.md 名称标签同排 */
.group-skill-title {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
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
