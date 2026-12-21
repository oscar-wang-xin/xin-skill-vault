<script setup lang="ts">
/**
 * 项目页：左侧项目索引，右侧项目详情（目录、接入的 Agent、技能表）。
 * 页面结构：
 * .view-head / .project-body / .project-layout / .project-side / .project-main
 * / .pj-head / .pj-bar / .pj-list / .pj-table / .pj-row / .pj-foot-note / .pa-chip
 * 新建、重命名、移除、配置 Agent、增删技能都写回后端（浏览器预览保留本地回退）。
 *
 * 脚本按功能块拆到 ./projects/ 下的 composables（数据 / 技能分发 / 弹层 / 同步 / 左栏宽度），
 * 这里只负责组装：键盘事件与模板用到的变量解构。
 */
import { onBeforeUnmount, onMounted } from "vue";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";
import EmptyState from "@/components/EmptyState.vue";
import ViewHead from "@/components/ViewHead.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import SkillDrawer from "@/components/SkillDrawer.vue";
import { folderName } from "@/lib/library-filters";
import { skillName } from "@/lib/skill-view";
import ProjectSkillSyncModal from "@/components/projects/ProjectSkillSyncModal.vue";
import ProjectSyncReportModal from "@/components/projects/ProjectSyncReportModal.vue";
import { useProjectData } from "./projects/useProjectData";
import { useProjectSkills } from "./projects/useProjectSkills";
import { useProjectModals } from "./projects/useProjectModals";
import { useProjectSync } from "./projects/useProjectSync";
import { useProjectPaneResize } from "./projects/useProjectPaneResize";

/* ---------- 功能块 ---------- */

const projectData = useProjectData();
const projectSkills = useProjectSkills(projectData);
const projectModals = useProjectModals(projectData, projectSkills);
const projectSync = useProjectSync(projectData, projectSkills, projectModals);
const pane = useProjectPaneResize();

/* 数据 */
const {
  agentList,
  findAgent,
  agentName,
  agentShort,
  agentIcon,
  agentColor,
  projects,
  booting,
  pSkills,
  current,
  skillIdsOf,
  skills,
  agentsForSkill,
  modeLabel,
} = projectData;
/* 技能分发与勾选 */
const {
  isChecked,
  selectedCount,
  openProject,
  toggleCheck,
  checkAll,
  checkNone,
  removeSkill,
  batchRemove,
  openDetail,
} = projectSkills;
/* 弹层 */
const {
  modal,
  draftName,
  draftPath,
  renameDraft,
  pickedAgents,
  pickedSkills,
  skillQuery,
  closeModal,
  openCreate,
  browseDir,
  submitCreate,
  openRename,
  submitRename,
  openDelete,
  confirmDelete,
  openProjectAgents,
  submitProjectAgents,
  addableSkills,
  openAddSkill,
  submitAddSkill,
  openSkillAgents,
  submitSkillAgents,
} = projectModals;
/* 同步 */
const {
  syncSkill,
  syncAgent,
  syncDiff,
  syncBusy,
  syncAgents,
  loadSyncDiff,
  checkingCopies,
  syncReport,
  syncReportOpen,
  checkProjectCopies,
  syncAllProjectCopies,
  retryProjectSync,
  openProjectSync,
  closeSync,
  applySync,
} = projectSync;
/* 左栏宽度 */
const { sideW, startResize, stopResize, resetSide } = pane;

/* ---------- 键盘 ---------- */

const onKey = (e: KeyboardEvent) => {
  if (e.key === "Escape") closeModal();
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKey);
  stopResize();
});
</script>

<template>
  <div class="view">
    <ViewHead>
      {{ $t("projects.count", { count: projects.length }) }}
      <template #actions>
        <button class="btn primary" type="button" :data-tip="$t('projects.tip_new')" @click="openCreate">
          <AppIcon name="plus" :size="15" /> {{ $t("projects.new") }}
        </button>
      </template>
    </ViewHead>

    <!-- 项目列表来自后端，读完之前先占位，避免闪一下「还没有项目」 -->
    <ViewSkeleton
      v-if="booting"
      variant="panes"
      :count="5"
      class="project-boot"
      :label="$t('projects.loading')"
    />

    <!-- 还没有项目 -->
    <EmptyState
      v-else-if="!projects.length"
      class="empty-tall"
      icon="groups"
      :title="$t('projects.empty_title')"
      :desc="$t('projects.empty_desc')"
    >
      <button class="btn sm primary empty-action" type="button" @click="openCreate">
        <AppIcon name="plus" :size="12" /> {{ $t("projects.new") }}
      </button>
    </EmptyState>

    <div v-else class="project-body">
      <div class="project-layout" :style="{ '--project-side-w': `${sideW}px` }">
        <aside class="project-side">
          <div class="project-side-label">{{ $t("projects.side") }}</div>
          <button
            v-for="p in projects"
            :key="p.id"
            class="pj-item"
            :class="{ active: p.id === current.id }"
            type="button"
            :data-tip="p.path"
            :aria-current="p.id === current.id"
            @click="openProject(p)"
              :aria-label="p.path">
            <span class="pjc-ico pjc-ico-sm"><AppIcon name="groups" :size="14" /></span>
            <span class="pj-meta"
              ><b>{{ p.name }}</b><span class="mono">{{ p.path }}</span></span
            >
            <span class="pj-count">{{ skillIdsOf(p.id).length }}</span>
          </button>
        </aside>

        <div
          class="project-resizer"
          :data-tip="$t('projects.resize')"
          @pointerdown.prevent="startResize"
          @dblclick="resetSide"
        ></div>

        <section class="project-main">
          <div class="pj-head">
            <span class="pjc-ico lg"><AppIcon name="groups" :size="16" /></span>
            <div class="pj-title">
              <h2>
                {{ current.name }}
                <button class="icon-btn sm" type="button" :data-tip="$t('projects.rename')" @click="openRename" :aria-label="$t('projects.rename')">
                  <AppIcon name="note" :size="13" />
                </button>
              </h2>
              <span class="mono">{{ current.path }}</span>
            </div>
            <div class="pj-actions">
              <button
                class="btn sm"
                type="button"
                :disabled="checkingCopies || !skills.length"
                :data-tip="$t('projects.tip_check')"
                @click="checkProjectCopies"
              >
                <AppIcon name="refresh" :size="12" /> {{ checkingCopies ? $t("projects.checking") : $t("projects.check_diff") }}
              </button>
              <button
                class="btn sm"
                type="button"
                :disabled="checkingCopies || !skills.length"
                :data-tip="$t('projects.tip_sync_all')"
                @click="syncAllProjectCopies"
              >
                <AppIcon name="distribute" :size="12" /> {{ $t("projects.sync_all") }}
              </button>
              <button
                class="btn sm"
                type="button"
                :data-tip="$t('projects.tip_agents')"
                @click="openProjectAgents"
              >
                <AppIcon name="plug" :size="12" /> {{ $t("projects.config_agents") }}
              </button>
              <button class="btn sm" type="button" :data-tip="$t('projects.tip_remove')" @click="openDelete">
                <AppIcon name="trash" :size="12" /> {{ $t("projects.remove") }}
              </button>
              <button
                class="btn primary add-skill-cta"
                type="button"
                :disabled="!current.agents.length"
                :data-tip="current.agents.length ? $t('projects.tip_add_skill') : $t('projects.tip_add_skill_disabled')"
                @click="openAddSkill"
              >
                <AppIcon name="plus" :size="14" /> {{ $t("projects.add_skill") }}
              </button>
            </div>
          </div>

          <div class="pj-bar">
            <span>{{ $t("projects.skill_count", { count: skills.length }) }}</span>
            <span class="muted">·</span>
            <span>{{ $t("projects.created", { date: current.created || '—' }) }}</span>
            <div class="grow"></div>
            <span class="pj-selected">{{ selectedCount ? $t("projects.selected", { count: selectedCount }) : "" }}</span>
            <button class="chip ghost-chip" type="button" :data-tip="$t('projects.tip_select_all')" @click="checkAll">
              {{ $t("projects.select_all") }}
            </button>
            <button class="chip ghost-chip" type="button" :data-tip="$t('projects.tip_select_none')" @click="checkNone">{{ $t("projects.select_none") }}</button>
            <button
              class="btn sm"
              type="button"
              :disabled="!selectedCount"
              :data-tip="$t('projects.tip_batch_remove')"
              @click="batchRemove"
            >
              <AppIcon name="trash" :size="12" /> {{ $t("projects.batch_remove") }}
            </button>
            <template v-if="current.agents.length">
              <span v-for="aid in current.agents" :key="aid" class="pa-chip">
                <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" :title="agentName(aid)" />
                {{ agentName(aid) }}<i>{{ (pSkills[current.id]?.[aid] || []).length }}</i>
              </span>
            </template>
            <span v-else class="muted pj-empty-note">{{ $t("projects.no_agents") }}</span>
          </div>

          <div v-if="skills.length" class="pj-list">
            <div class="pj-table">
              <div class="pj-row pj-row-head">
                <span>#</span>
                <span></span>
                <span>{{ $t("projects.col_skill") }}</span>
                <span>{{ $t("projects.col_mode") }}</span>
                <span>Agent</span>
                <span>{{ $t("projects.col_actions") }}</span>
              </div>
              <div
                v-for="(s, i) in skills"
                :key="s.id"
                class="pj-row"
                :class="{ checked: isChecked(s.id) }"
                :data-tip="$t('projects.tip_view')"
                @click="openDetail(s)"
              >
                <span class="pj-idx">{{ i + 1 }}</span>
                <button
                  class="checkbox"
                  :class="{ on: isChecked(s.id) }"
                  type="button"
                  :data-tip="$t('projects.tip_pick')"
                  @click.stop="toggleCheck(s)"
              :aria-label="$t('projects.tip_pick')">
                  <AppIcon name="check" :size="10" />
                </button>
                <div class="pj-skill">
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
                <span class="badge" :class="modeLabel(s.id) === $t('projects.mode_copy') ? 'info' : 'success'">{{ modeLabel(s.id) }}</span>
                <span class="pj-agents">
                  <AgentGlyph
                    v-for="aid in agentsForSkill(current.id, s.id)"
                    :key="aid"
                    :icon="agentIcon(aid)"
                    :short="agentShort(aid)"
                    :color="agentColor(aid)"
                    :size="16"
                    :title="agentName(aid)"
                  />
                  <i>{{ agentsForSkill(current.id, s.id).length }}/{{ current.agents.length }}</i>
                </span>
                <div class="pj-row-actions">
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('projects.tip_compare')"
                    :aria-label="$t('projects.tip_compare')"
                    @click.stop="openProjectSync(s)"
                  >
                    <AppIcon name="download" :size="12" />
                  </button>
                  <button
                    class="icon-btn sm"
                    type="button"
                    :data-tip="$t('projects.tip_supported')"
                    @click.stop="openSkillAgents(s)"
              :aria-label="$t('projects.tip_supported')">
                    <AppIcon name="plug" :size="12" />
                  </button>
                  <button class="icon-btn sm" type="button" :data-tip="$t('projects.tip_remove_skill')" @click.stop="removeSkill(s)" :aria-label="$t('projects.tip_remove_skill')">
                    <AppIcon name="x" :size="12" />
                  </button>
                </div>
              </div>
            </div>
          </div>

          <EmptyState
            v-else
            class="empty-mid"
            icon="library"
            :title="$t('projects.empty_skills_title')"
            :desc="current.agents.length
              ? $t('projects.empty_skills_with_agents')
              : $t('projects.empty_skills_no_agents')"
          >
            <button
              class="btn sm primary empty-action"
              type="button"
              @click="current.agents.length ? openAddSkill() : openProjectAgents()"
            >
              <AppIcon :name="current.agents.length ? 'plus' : 'plug'" :size="12" />
              {{ current.agents.length ? $t("projects.add_skill") : $t("projects.config_agents") }}
            </button>
          </EmptyState>

          <div class="pj-foot-note">
            <AppIcon name="checkCircle" :size="12" />
            {{ $t("projects.footer") }}
          </div>
        </section>
      </div>

      <div v-if="selectedCount" class="bulkbar">
        <span>{{ $t("projects.picked_skills", { count: selectedCount }) }}</span>
        <button class="btn sm" type="button" @click="batchRemove">
          <AppIcon name="trash" :size="12" /> {{ $t("projects.batch_remove") }}
        </button>
        <button class="icon-btn sm" type="button" :data-tip="$t('projects.tip_select_none')" @click="checkNone" :aria-label="$t('projects.tip_select_none')">
          <AppIcon name="x" :size="12" />
        </button>
      </div>
    </div>

    <!-- 新建项目 -->
    <div v-if="modal === 'new-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.create_title") }}</h3>
            <p>{{ $t("projects.create_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_name") }}</label>
            <input v-model="draftName" class="input" :placeholder="$t('projects.name_placeholder')" />
          </div>
          <div class="form-row">
            <label>{{ $t("projects.label_dir") }}</label>
            <div class="dir-input">
              <input v-model="draftPath" class="input mono" placeholder="D:\Workspace\acme" />
              <button class="btn" type="button" @click="browseDir">{{ $t("projects.browse") }}</button>
            </div>
            <div class="hint">{{ $t("projects.dir_hint") }}</div>
          </div>
          <div class="form-row">
            <label>{{ $t("projects.label_agents") }}</label>
            <div class="pick-list">
              <label
                v-for="a in agentList"
                :key="a.id"
                class="pick-row slim"
                :style="a.detected ? undefined : { opacity: 0.55 }"
              >
                <input v-model="pickedAgents" type="checkbox" :value="a.id" />
                <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="16" />
                <span class="pr-name">{{ a.name }}</span>
                <span class="pa-path mono">{{ a.path }}</span>
              </label>
            </div>
            <div class="hint">{{ $t("projects.agents_hint") }}</div>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitCreate">{{ $t("projects.create") }}</button>
        </div>
      </div>
    </div>

    <!-- 重命名项目 -->
    <div v-if="modal === 'rename-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.rename_title") }}</h3>
            <p>{{ current.path }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_name") }}</label>
            <input v-model="renameDraft" class="input" :placeholder="$t('projects.rename_placeholder')" />
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitRename">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <!-- 移除项目 -->
    <div v-if="modal === 'delete-project'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.remove_title") }}</h3>
            <p>{{ $t("projects.remove_sub") }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="muted del-copy">
            {{ $t("projects.remove_confirm", { name: current.name }) }}<br />
            <span class="mono del-path">{{ current.path }}</span>
          </div>
        </div>
        <div class="modal-foot">
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="confirmDelete">{{ $t("projects.remove") }}</button>
        </div>
      </div>
    </div>

    <!-- 配置 Agent -->
    <div v-if="modal === 'proj-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.config_agents") }}</h3>
            <p>{{ $t("projects.config_agents_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_agent_dir") }}</label>
            <div class="pick-list">
              <label
                v-for="a in agentList"
                :key="a.id"
                class="pick-row slim"
                :style="a.detected ? undefined : { opacity: 0.55 }"
              >
                <input v-model="pickedAgents" type="checkbox" :value="a.id" />
                <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="16" />
                <span class="pr-name">{{ a.name }}</span>
                <span class="pa-path mono">{{ a.path }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked", { count: pickedAgents.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitProjectAgents">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <!-- 添加技能 -->
    <div v-if="modal === 'add-skill'" class="overlay" @click.self="closeModal">
      <div class="modal modal-wide" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.add_skill") }}</h3>
            <p>{{ $t("projects.add_skill_sub", { name: current.name }) }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-snug">
          <div class="form-row">
            <label>{{ $t("projects.search_skills") }}</label>
            <input v-model="skillQuery" class="input" :placeholder="$t('projects.search_placeholder')" />
          </div>
          <div class="pick-two">
            <div class="pick-col">
              <div class="pick-head"><span>{{ $t("projects.repo_skills") }}</span><span>{{ addableSkills.length }}</span></div>
              <div class="pick-list">
                <label v-for="s in addableSkills" :key="s.id" class="pick-row slim">
                  <input v-model="pickedSkills" type="checkbox" :value="s.id" />
                  <span class="skill-ico">{{ s.icon }}</span>
                  <span class="pr-name">{{ folderName(s) }}</span>
                  <span class="r-skillname" :title="$t('library.skill_md_name', { name: skillName(s) })">{{ skillName(s) }}</span>
                  <span class="mono pick-meta">v{{ s.version }}</span>
                </label>
                <div v-if="!addableSkills.length" class="muted pick-empty">
                  {{ $t("projects.no_addable") }}
                </div>
              </div>
            </div>
            <div class="pick-col">
              <div class="pick-head"><span>{{ $t("projects.supported_agents") }}</span><span>{{ pickedAgents.length }}</span></div>
              <div class="pick-list">
                <label v-for="aid in current.agents" :key="aid" class="pick-row slim">
                  <input v-model="pickedAgents" type="checkbox" :value="aid" />
                  <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" />
                  <span class="pr-name">{{ agentName(aid) }}</span>
                </label>
              </div>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked_skills", { count: pickedSkills.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitAddSkill">{{ $t("projects.add") }}</button>
        </div>
      </div>
    </div>

    <!-- 单个技能的 Agent 归属 -->
    <div v-if="modal === 'skill-agents'" class="overlay" @click.self="closeModal">
      <div class="modal" role="dialog" aria-modal="true">
        <div class="modal-head">
          <div>
            <h3>{{ $t("projects.skill_agents_title") }}</h3>
            <p>{{ current.name }}</p>
          </div>
          <button class="icon-btn" type="button" :data-tip="$t('dialog.close')" @click="closeModal" :aria-label="$t('dialog.close')">
            <AppIcon name="x" :size="16" />
          </button>
        </div>
        <div class="modal-body modal-body-tight">
          <div class="form-row">
            <label>{{ $t("projects.label_agent_dir") }}</label>
            <div class="pick-list">
              <label v-for="aid in current.agents" :key="aid" class="pick-row slim">
                <input v-model="pickedAgents" type="checkbox" :value="aid" />
                <AgentGlyph :icon="agentIcon(aid)" :short="agentShort(aid)" :color="agentColor(aid)" :size="16" />
                <span class="pr-name">{{ agentName(aid) }}</span>
                <span class="mono pick-meta">{{ findAgent(aid)?.path }}</span>
              </label>
            </div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted pick-count">{{ $t("projects.picked", { count: pickedAgents.length }) }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="closeModal">{{ $t("dialog.cancel") }}</button>
          <button class="btn primary" type="button" @click="submitSkillAgents">{{ $t("dialog.save") }}</button>
        </div>
      </div>
    </div>

    <ProjectSyncReportModal
      :open="syncReportOpen"
      :rows="syncReport"
      @close="syncReportOpen = false"
      @retry="retryProjectSync"
    />

    <ProjectSkillSyncModal
      :open="modal === 'sync-skill'"
      :skill="syncSkill"
      :agents="syncAgents"
      :agent-id="syncAgent"
      :diff="syncDiff"
      :busy="syncBusy"
      @close="closeSync"
      @change-agent="(id) => { syncAgent = id; loadSyncDiff(); }"
      @pull="applySync('pull')"
      @push="applySync('push')"
    />

    <SkillDrawer />
  </div>
</template>

<style scoped src="./ProjectsView.css"></style>
