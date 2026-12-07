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
          placeholder="搜索组合名称或简介…"
          @input="emit('update:query', ($event.target as HTMLInputElement).value)"
        />
      </div>
      <span class="muted group-count">{{ groups.length }} 个组合</span>
      <div class="grow"></div>
      <select
        :value="sortBy"
        class="input group-sort"
        title="排序字段"
        @change="emit('update:sortBy', ($event.target as HTMLSelectElement).value as 'name' | 'created')"
      >
        <option value="name">名称</option>
        <option value="created">创建时间</option>
      </select>
      <button
        class="btn sort-dir"
        :class="sortDir"
        type="button"
        title="切换正序 / 倒序"
        aria-label="切换正序 / 倒序"
        @click="emit('toggleSort')"
      ><AppIcon name="chevronDown" :size="12" /> {{ sortDir === "asc" ? "正序" : "倒序" }}</button>
      <button class="btn primary" type="button" title="新建组合并选择技能" @click="emit('create')">
        <AppIcon name="plus" :size="15" /> 新建组合
      </button>
    </div>

    <div class="grp-grid">
      <div
        v-for="g in groups"
        :key="g.id"
        class="grp-card"
        :title="`查看组合：${g.name}`"
        @click="emit('open', g)"
      >
        <div class="grp-top">
          <div class="grp-ico" :style="{ background: `${g.color}1a`, color: g.color }">
            <AppIcon :name="g.icon || 'layers'" :size="14" />
          </div>
          <div class="grp-name">{{ g.name }}</div>
          <div class="grp-actions">
            <button class="icon-btn sm" type="button" title="编辑组合" @click.stop="emit('edit', g)" aria-label="编辑组合">
              <AppIcon name="edit" :size="12" />
            </button>
            <button class="icon-btn sm grp-del" type="button" title="删除组合" @click.stop="emit('remove', g)" aria-label="删除组合">
              <AppIcon name="trash" :size="12" />
            </button>
          </div>
        </div>
        <div class="grp-desc">{{ clipText(g.desc || "暂无简介", 20) }}</div>
        <div v-if="g.tags?.length" class="grp-tags">
          <span v-for="tag in g.tags" :key="tag" class="badge outline">{{ tag }}</span>
        </div>
        <div class="grp-meta">
          <span>{{ groupSkillCount(g) }} 个技能</span><span class="grp-dot">·</span><AppIcon name="clock" :size="10" /> 创建于 {{ groupCreated(g) }}
        </div>
        <div class="grp-foot">
          <button
            class="btn sm grp-add"
            type="button"
            title="添加技能到组合"
            aria-label="添加技能到组合"
            @click.stop="emit('addSkills', g)"
          ><AppIcon name="plus" :size="13" /> 添加</button>
          <button
            v-if="g.agents?.length"
            class="btn primary grp-dist"
            type="button"
            :disabled="!groupDistributableCount(g)"
            :title="groupDistributableCount(g) ? `把组合应用到 ${g.agents.length} 个默认 Agent` : '组合里的技能都已被禁用'"
            @click.stop="emit('apply', g)"
          ><AppIcon name="distribute" :size="13" /> 应用</button>
          <button
            v-else
            class="btn primary grp-dist"
            type="button"
            :disabled="!groupDistributableCount(g)"
            :title="groupDistributableCount(g) ? `把组合内 ${groupSkillCount(g)} 个技能分发到 Agent / 项目 / 目录` : '组合里的技能都已被禁用'"
            @click.stop="emit('distribute', g)"
          ><AppIcon name="distribute" :size="13" /> 分发</button>
          <button v-if="g.agents?.length" class="btn sm" type="button" title="选择其他目标" @click.stop="emit('distribute', g)">…</button>
        </div>
      </div>
      <EmptyState
        v-if="!groups.length"
        class="empty-span"
        icon="layers"
        title="没有匹配的组合"
        desc="换个关键词，或新建一个组合。"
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