<script setup lang="ts">
/**
 * Agent 的「已分发技能」区：列表、卡片与空状态。
 *
 * 展示规则（分发方式、状态徽标、选中态）由页面计算后以函数传入；
 * 打开详情、勾选、切换方式、导入、删除、添加全部抛事件。
 */
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import { folderName } from "@/lib/library-filters";
import { skillName, updatedLabel } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";


const props = defineProps<{
  skills: Skill[];
  hasDirectoryEntries: boolean;
  viewMode: "list" | "card";
  compactListMode: boolean;
  isChecked: (id: string) => boolean;
  statusOf: (skill: Skill) => { label: string; cls: string };
  modeOf: (id: string) => string;
  modeLabel: (id: string) => string;
  /** 这条技能分发到当前 Agent 的时间；没有记录时返回空串。 */
  installedAtOf: (skill: Skill) => string;
}>();

const emit = defineEmits<{
  open: [skill: Skill];
  check: [skill: Skill];
  toggleMode: [skill: Skill];
  importSkill: [skill: Skill];
  removeSkill: [skill: Skill];
  addSkill: [];
}>();

const hasSkills = () => props.skills.length > 0 || props.hasDirectoryEntries;
</script>

<template>
  <div v-if="viewMode === 'list' && skills.length && !hasDirectoryEntries" class="ag-list">
    <div class="ag-table" :class="{ 'ag-table-compact': compactListMode }">
      <div class="ag-row ag-row-head">
        <span>#</span>
        <span></span>
        <span>{{ $t("agents.skills") }}</span>
        <span>{{ $t("agents.mode") }}</span>
        <span>{{ $t("agents.related") }}</span>
        <span>{{ $t("agents.last_sync") }}</span>
        <span>{{ $t("agents.distributed_at") }}</span>
        <span>{{ $t("agents.actions") }}</span>
      </div>
      <div
        v-for="(s, i) in skills"
        :key="s.id"
        class="ag-row"
        :class="{ checked: isChecked(s.id) }"
        :data-tip="$t('agents.view_skill_details')"
        @click="emit('open', s)"
      >
        <span class="ag-idx">{{ i + 1 }}</span>
        <button
          class="checkbox"
          :class="{ on: isChecked(s.id) }"
          type="button"
          :data-tip="$t('agents.select_this_skill_2')"
          :aria-label="$t('agents.select_this_skill_2')"
          @click.stop="emit('check', s)"
        >
          <AppIcon name="check" :size="10" />
        </button>
        <div class="ag-skill">
          <div class="skill-ico">{{ s.icon }}</div>
          <div class="r-main">
            <div class="r-name">
              <span class="r-folder">{{ folderName(s) }}</span>
              <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(s) })">{{ skillName(s) }}</span>
              <span class="slug">v{{ s.version }}</span>
            </div>
            <div class="r-desc">{{ s.desc }}</div>
          </div>
        </div>
        <button
          class="chip ag-mode-chip"
          type="button"
          :data-tip="$t('agents.click_switch_link_copy')"
          :aria-label="$t('agents.click_switch_link_copy')"
          @click.stop="emit('toggleMode', s)"
        >
          <AppIcon :name="modeOf(s.id) === 'copy' ? 'copy' : 'link'" :size="11" />
          {{ modeLabel(s.id) }}
        </button>
        <span class="badge dot ag-status" :class="statusOf(s).cls">{{ statusOf(s).label }}</span>
        <span class="ag-time">{{ updatedLabel(s) }}</span>
        <span class="ag-time">{{ installedAtOf(s) || "—" }}</span>
        <div class="ag-row-actions">
          <button
            class="icon-btn sm"
            type="button"
            :data-tip="$t('agents.synchronize_back_to_the_warehouse_from_the_agent_directory_put_t')"
            :aria-label="$t('agents.import_into_the_warehouse_prompt_to_overwrite_when_repeated')"
            @click.stop="emit('importSkill', s)"
          >
            <AppIcon name="download" :size="13" />
          </button>
          <button
            class="icon-btn sm"
            type="button"
            :data-tip="$t('agents.delete_from_this_agent')"
            :aria-label="$t('agents.delete_from_this_agent')"
            @click.stop="emit('removeSkill', s)"
          >
            <AppIcon name="trash" :size="13" />
          </button>
        </div>
      </div>
    </div>
  </div>

  <div v-else-if="viewMode === 'card' && skills.length && !hasDirectoryEntries" class="ag-cards">
    <div
      v-for="s in skills"
      :key="s.id"
      class="ag-card"
      :class="{ checked: isChecked(s.id) }"
      :data-tip="$t('agents.view_skill_details')"
      @click="emit('open', s)"
    >
      <div class="ag-card-top">
        <div class="skill-ico">{{ s.icon }}</div>
        <div class="r-main">
          <div class="r-name">
            <span class="r-folder">{{ folderName(s) }}</span>
            <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(s) })">{{ skillName(s) }}</span>
            <span class="slug">v{{ s.version }}</span>
          </div>
          <div class="r-desc">{{ s.desc }}</div>
        </div>
        <button
          class="checkbox"
          :class="{ on: isChecked(s.id) }"
          type="button"
          :data-tip="$t('agents.select_this_skill_2')"
          :aria-label="$t('agents.select_this_skill_2')"
          @click.stop="emit('check', s)"
        >
          <AppIcon name="check" :size="10" />
        </button>
      </div>
      <div class="ag-card-foot">
        <button class="chip ag-mode-chip" type="button" @click.stop="emit('toggleMode', s)">
          <AppIcon :name="modeOf(s.id) === 'copy' ? 'copy' : 'link'" :size="11" />
          {{ modeLabel(s.id) }}
        </button>
        <span class="badge dot" :class="statusOf(s).cls">{{ statusOf(s).label }}</span>
        <span class="ag-time" :data-tip="$t('agents.last_sync')">{{ updatedLabel(s) }}</span>
        <span v-if="installedAtOf(s)" class="ag-time" :data-tip="$t('agents.distributed_at')">{{ installedAtOf(s) }}</span>
        <button
          class="icon-btn sm"
          type="button"
          :data-tip="$t('agents.synchronize_back_to_the_warehouse_from_the_agent_directory_put_t')"
          :aria-label="$t('agents.import_into_the_warehouse_prompt_to_overwrite_when_repeated')"
          @click.stop="emit('importSkill', s)"
        >
          <AppIcon name="download" :size="12" />
        </button>
        <button
          class="icon-btn sm"
          type="button"
          :data-tip="$t('agents.delete_from_this_agent')"
          :aria-label="$t('agents.delete_from_this_agent')"
          @click.stop="emit('removeSkill', s)"
        >
          <AppIcon name="trash" :size="12" />
        </button>
      </div>
    </div>
  </div>

  <EmptyState
    v-else-if="!hasSkills()"
    class="empty-compact"
    icon="library"
    :title="$t('agents.this_agent_has_no_skills_yet')"
    :desc="$t('agents.empty_desc')"
  >
    <button class="btn sm primary empty-action" type="button" @click="emit('addSkill')">
      <AppIcon name="plus" :size="12" /> {{ $t("agents.add_skills") }}
    </button>
  </EmptyState>
</template>