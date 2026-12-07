<script setup lang="ts">
import { computed, ref, watch } from "vue";

import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import type { Skill, SkillGroup } from "@/lib/types";
import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import EmptyState from "@/components/EmptyState.vue";


const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => true), modalEl);

const props = defineProps<{
  group: SkillGroup;
  skills: Skill[];
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "save", skillIds: string[]): void;
}>();

const query = ref("");
const selected = ref<Set<string>>(new Set());

watch(
  () => props.group,
  (group) => {
    selected.value = new Set(group.skills || []);
    query.value = "";
  },
  { immediate: true },
);

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  return props.skills.filter(
    (skill) =>
      !q ||
      skill.name.toLowerCase().includes(q) ||
      skill.slug.toLowerCase().includes(q) ||
      (skill.desc || "").toLowerCase().includes(q),
  );
});

const toggle = (id: string) => {
  if (selected.value.has(id)) selected.value.delete(id);
  else selected.value.add(id);
};

const selectAll = () => {
  for (const skill of filtered.value) selected.value.add(skill.id);
};

const clear = () => selected.value.clear();
</script>

<template>
  <div class="overlay" @click.self="emit('close')">
    <section ref="modalEl" tabindex="-1" class="modal group-picker" role="dialog" aria-modal="true" aria-labelledby="group-picker-title">
      <header class="modal-head">
        <div>
          <h3 id="group-picker-title">{{ $t("library.group_picker_title", { name: group.name }) }}</h3>
          <p>{{ $t("library.multiple_selections_from_the_skill_library_confirm_and_add_to_th") }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('library.close')" :aria-label="$t('library.close')" @click="emit('close')">
          <AppIcon name="x" :size="16" />
        </button>
      </header>

      <div class="group-picker-tools">
        <div class="input-wrap">
          <AppIcon name="search" :size="14" />
          <input v-model="query" class="input" :placeholder="$t('library.search_skill_name_description_or_slug')" />
        </div>
        <button class="btn sm" type="button" @click="selectAll">{{ $t("library.select_all_current_results") }}</button>
        <button class="btn sm" type="button" :disabled="!selected.size" @click="clear">{{ $t("library.clear") }}</button>
        <span class="muted">{{ $t("library.selected_count", { count: selected.size }) }}</span>
      </div>

      <div class="group-picker-list">
        <button
          v-for="skill in filtered"
          :key="skill.id"
          class="group-picker-row"
          :class="{ selected: selected.has(skill.id) }"
          type="button"
          @click="toggle(skill.id)"
        >
          <span class="group-picker-check"><AppIcon v-if="selected.has(skill.id)" name="check" :size="11" /></span>
          <span class="group-picker-ico">{{ skill.icon || "📦" }}</span>
          <span class="group-picker-main">
            <span class="group-picker-title">
              <strong>{{ folderName(skill) }}</strong>
              <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(skill) })">{{ skillName(skill) }}</span>
            </span>
            <small>{{ skill.desc || skill.slug }}</small>
          </span>
          <span class="badge outline">{{ skill.version }}</span>
        </button>
        <EmptyState
          v-if="!filtered.length"
          icon="search"
          :title="$t('library.no_matching_skills')"
          :desc="$t('library.search_try_other')"
        />
      </div>

      <footer class="modal-foot">
        <span class="muted">{{ $t("library.results_selected", { count: filtered.length, selected: selected.size }) }}</span>
        <div class="grow"></div>
        <button class="btn" type="button" @click="emit('close')">{{ $t("library.cancel") }}</button>
        <button
          class="btn primary"
          type="button"
          :disabled="!selected.size"
          @click="emit('save', [...selected])"
        >{{ $t("library.add_to_group") }}</button>
      </footer>
    </section>
  </div>
</template>

<style scoped>
.group-picker {
  width: min(620px, calc(100vw - 32px));
  max-height: min(760px, calc(100vh - 80px));
  display: flex;
  flex-direction: column;
}
.group-picker-tools {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 18px 10px;
  flex-wrap: wrap;
}
.group-picker-tools .input-wrap {
  flex: 1;
  min-width: 180px;
}
.group-picker-list {
  min-height: 220px;
  max-height: 440px;
  overflow: auto;
  padding: 0 12px;
}
.group-picker-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 9px 8px;
  border: 0;
  border-bottom: 1px solid var(--border-soft);
  background: transparent;
  color: var(--text);
  text-align: left;
}
.group-picker-row:hover { background: var(--panel-2); }
.group-picker-row.selected { background: var(--panel-2); }
.group-picker-check {
  width: 17px;
  height: 17px;
  flex: none;
  display: grid;
  place-items: center;
  border: 1px solid var(--border-strong);
  border-radius: 4px;
  color: var(--accent);
}
.group-picker-row.selected .group-picker-check {
  border-color: var(--accent);
  background: var(--accent);
  color: #fff;
}
.group-picker-ico {
  width: 26px;
  height: 26px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 6px;
  background: var(--panel-3);
}
.group-picker-main {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
/* 与技能库行一致：目录名 + SKILL.md 名称标签同排 */
.group-picker-title {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}
.group-picker-main strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
}
.group-picker-main small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-3);
  font-size: 10.5px;
}
</style>
