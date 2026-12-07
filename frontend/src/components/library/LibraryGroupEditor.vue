<script setup lang="ts">
import { computed, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";

export interface GroupDraft {
  id: string;
  name: string;
  desc: string;
  tags: string[];
  color: string;
  icon: string;
  skills: string[];
  agents: string[];
}

const props = defineProps<{
  group: GroupDraft | null;
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "save", draft: GroupDraft): void;
}>();

const local = ref<GroupDraft | null>(null);
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => !!local.value), modalEl);
const tagsText = ref("");

watch(
  () => props.group,
  (value) => {
    local.value = value
      ? { ...value, tags: [...value.tags], skills: [...value.skills], agents: [...value.agents] }
      : null;
    tagsText.value = value ? value.tags.join(", ") : "";
  },
  { immediate: true },
);

const setTags = (event: Event) => {
  tagsText.value = (event.target as HTMLInputElement).value;
  if (!local.value) return;
  local.value.tags = tagsText.value
    .split(/[,，]/)
    .map((tag) => tag.trim())
    .filter(Boolean);
};

const icons = ["layers", "palette", "file", "note", "terminal", "sparkles", "flask", "folder", "search", "shield"];
</script>

<template>
  <div v-if="local" class="overlay" @click.self="emit('close')">
    <div ref="modalEl" tabindex="-1" class="modal" role="dialog" aria-modal="true">
      <div class="modal-head">
        <div>
          <h3>{{ local.id ? $t("library.group_edit") : $t("library.group_new") }}</h3>
          <p>{{ $t("library.give_the_combination_a_clear_position_first_and_add_the_skills_f") }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('library.close')" @click="emit('close')" :aria-label="$t('library.close')">
          <AppIcon name="x" :size="16" />
        </button>
      </div>
      <div class="modal-body modal-body-tight">
        <div class="form-row">
          <label>{{ $t("library.name") }}</label>
          <input v-model="local.name" class="input" :placeholder="$t('library.for_example_front_end_design')" />
        </div>
        <div class="form-row">
          <label>{{ $t("library.tag") }}</label>
          <input
            :value="tagsText"
            class="input"
            :placeholder="$t('library.separate_with_commas_for_example_design_front_end')"
            @input="setTags"
          />
        </div>
        <div class="form-row">
          <label>{{ $t("library.introduction") }}</label>
          <input v-model="local.desc" class="input" :placeholder="$t('library.what_problem_does_this_set_of_skills_solve')" />
        </div>
        <div class="form-row">
          <label>{{ $t("library.icon") }}</label>
          <div class="group-icon-row">
            <button
              v-for="icon in icons"
              :key="icon"
              class="group-icon-pick"
              :class="{ active: local.icon === icon }"
              type="button"
              :title="icon"
              :aria-label="$t('library.pick_icon_aria', { icon })"
              @click="local.icon = icon"
            >
              <AppIcon :name="icon" :size="15" />
            </button>
            <input v-model="local.color" class="input group-color" type="color" :aria-label="$t('library.combination_colors')" />
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <div class="grow"></div>
        <button class="btn" type="button" @click="emit('close')">{{ $t("library.cancel") }}</button>
        <button class="btn primary" type="button" @click="emit('save', local)">{{ $t("library.save") }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.group-icon-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}
.group-icon-pick {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border: 1px solid var(--border);
  border-radius: 7px;
  background: var(--panel);
  color: var(--text-3);
}
.group-icon-pick:hover,
.group-icon-pick.active {
  border-color: var(--accent);
  color: var(--accent);
  background: var(--accent-soft, var(--panel-2));
}
.group-color {
  width: 34px;
  height: 28px;
  padding: 2px;
  margin-left: 4px;
}
</style>
