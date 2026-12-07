<script setup lang="ts">
/**
 * 技能库的「组合」页签：组合卡片、搜索与排序。
 *
 * 组合本身存在技能库里；这里只渲染并抛事件，增删改与分发由页面处理。
 */
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import type { Skill, SkillGroup } from "@/lib/types";

const props = defineProps<{
  groups: SkillGroup[];
  query: string;
  sortBy: "name" | "created";
  sortDir: "asc" | "desc";
  /** 用来判断组合里的技能是否还存在、是否启用。 */
  skills: Skill[];
}>();

const emit = defineEmits<{
  "update:query": [value: string];
  "update:sortBy": [value: "name" | "created"];
  toggleSort: [];
  create: [];
  open: [group: SkillGroup];
  edit: [group: SkillGroup];
  remove: [group: SkillGroup];
  addSkills: [group: SkillGroup];
  apply: [group: SkillGroup];
  distribute: [group: SkillGroup];
}>();

const clipText = (text: string, n: number) => {
  const chars = Array.from(String(text || ""));
  return chars.length > n ? `${chars.slice(0, n).join("")}…` : chars.join("");
};

const groupSkillIds = (group: SkillGroup): string[] =>
  (group.skills || []).filter((id: string) => props.skills.some((skill) => skill.id === id));

const groupSkillCount = (group: SkillGroup) => groupSkillIds(group).length;
const groupDistributableCount = (group: SkillGroup) =>
  groupSkillIds(group).filter((id) => props.skills.find((skill) => skill.id === id)?.enabled).length;

const groupCreated = (group: SkillGroup): string => {
  if (!group.created) return "—";
  const date = new Date(group.created);
  return Number.isNaN(date.getTime()) ? group.created : date.toLocaleString("zh-CN", { hour12: false });
};
</script>

<template>
  <div class="groups-pane">
    <div class="toolbar toolbar-tight">
      <div class="input-wrap group-search">
        <AppIcon name="search" :size="14" />
        <input
          :value="query"
          class="input"
          :placeholder="$t('library.search_for_combination_name_or_introduction')"
          @input="emit('update:query', ($event.target as HTMLInputElement).value)"
        />
      </div>
      <span class="muted group-count">{{ $t("library.group_count", { count: groups.length }) }}</span>
      <div class="grow"></div>
      <select
        :value="sortBy"
        class="input group-sort"
        :title="$t('library.sort_field')"
        @change="emit('update:sortBy', ($event.target as HTMLSelectElement).value as 'name' | 'created')"
      >
        <option value="name">{{ $t("library.name") }}</option>
        <option value="created">{{ $t("library.creation_time") }}</option>
      </select>
      <button
        class="btn sort-dir"
        :class="sortDir"
        type="button"
        :title="$t('library.switch_forward_reverse_order')"
        :aria-label="$t('library.switch_forward_reverse_order')"
        @click="emit('toggleSort')"
      ><AppIcon name="chevronDown" :size="12" /> {{ sortDir === "asc" ? $t("library.sort_asc") : $t("library.sort_desc") }}</button>
      <button class="btn primary" type="button" :title="$t('library.create_a_new_combination_and_select_skills')" @click="emit('create')">
        <AppIcon name="plus" :size="15" /> {{ $t("library.new_group") }}
      </button>
    </div>

    <div class="grp-grid">
      <div
        v-for="g in groups"
        :key="g.id"
        class="grp-card"
        :title="$t('library.view_group', { name: g.name })"
        @click="emit('open', g)"
      >
        <div class="grp-top">
          <div class="grp-ico" :style="{ background: `${g.color}1a`, color: g.color }">
            <AppIcon :name="g.icon || 'layers'" :size="14" />
          </div>
          <div class="grp-name">{{ g.name }}</div>
          <div class="grp-actions">
            <button class="icon-btn sm" type="button" :title="$t('library.edit_group')" @click.stop="emit('edit', g)" :aria-label="$t('library.edit_group')">
              <AppIcon name="edit" :size="12" />
            </button>
            <button class="icon-btn sm grp-del" type="button" :title="$t('library.delete_group')" @click.stop="emit('remove', g)" :aria-label="$t('library.delete_group')">
              <AppIcon name="trash" :size="12" />
            </button>
          </div>
        </div>
        <div class="grp-desc">{{ clipText(g.desc || $t("library.no_description"), 20) }}</div>
        <div v-if="g.tags?.length" class="grp-tags">
          <span v-for="tag in g.tags" :key="tag" class="badge outline">{{ tag }}</span>
        </div>
        <div class="grp-meta">
          <span>{{ $t("library.group_member_count", { count: groupSkillCount(g) }) }}</span><span class="grp-dot">·</span><AppIcon name="clock" :size="10" /> {{ $t("library.group_created", { date: groupCreated(g) }) }}
        </div>
        <div class="grp-foot">
          <button
            class="btn sm grp-add"
            type="button"
            :title="$t('library.add_skills_to_group')"
            :aria-label="$t('library.add_skills_to_group')"
            @click.stop="emit('addSkills', g)"
          ><AppIcon name="plus" :size="13" /> {{ $t("library.add") }}</button>
          <button
            v-if="g.agents?.length"
            class="btn primary grp-dist"
            type="button"
            :disabled="!groupDistributableCount(g)"
            :title="groupDistributableCount(g) ? $t('library.apply_group_default', { count: g.agents.length }) : $t('library.group_all_disabled')"
            @click.stop="emit('apply', g)"
          ><AppIcon name="distribute" :size="13" /> {{ $t("library.application") }}</button>
          <button
            v-else
            class="btn primary grp-dist"
            type="button"
            :disabled="!groupDistributableCount(g)"
            :title="groupDistributableCount(g) ? $t('library.distribute_group', { count: groupSkillCount(g) }) : $t('library.group_all_disabled')"
            @click.stop="emit('distribute', g)"
          ><AppIcon name="distribute" :size="13" /> {{ $t("library.distribute") }}</button>
          <button v-if="g.agents?.length" class="btn sm" type="button" :title="$t('library.select_another_target')" @click.stop="emit('distribute', g)">…</button>
        </div>
      </div>
      <EmptyState
        v-if="!groups.length"
        class="empty-span"
        icon="layers"
        :title="$t('library.no_matching_combinations')"
        :desc="$t('library.group_empty_search')"
      />
    </div>
  </div>
</template>

<style scoped>
.groups-pane {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.group-search {
  width: 230px;
}

.group-sort {
  width: 110px;
  height: 28px;
}

.group-count {
  font-size: 10.5px;
}
</style>