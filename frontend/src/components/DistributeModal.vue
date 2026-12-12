<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 分发弹层：Agent / 项目 / 目录 三个目标来源，链接或复制。
 * 选择 Agent / 项目 / 目录，确认后以链接或复制方式写回仓库。
 */
import { computed, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";
import { withBatchProgress } from "@/lib/batch-progress";
import {
  loadScenes,
  removeScene,
  resolveScene,
  saveScene,
  touchScene,
  type DistributeScene,
} from "@/lib/distribute-scenes";

import { useFocusTrap } from "@/composables/useFocusTrap";

import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { pickDirectory, serviceErrorText } from "@/services/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

const previewMode = import.meta.env.DEV;
const ui = useUiStore();
const vault = useVault();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(
  computed(() => ui.distributeOpen),
  modalEl,
);

type Tab = "agent" | "project" | "dir";
const tab = ref<Tab>("agent");
const mode = ref<"link" | "copy">("link");
const picked = ref<string[]>([]);
const dirPath = ref("");


const skills = computed<Skill[]>(() => ui.distributeSkills || []);
const agents = computed(() =>
  vault.agentDirs
    .filter((a) => a.detected && a.enabled)
    .map((a) => ({
      id: a.id,
      name: a.name,
      icon: a.icon || "",
      short: a.short || a.name.slice(0, 2),
      color: a.color || "#475569",
      path: a.path,
    })),
);
const projects = computed(() => vault.projects);

watch(
  () => ui.distributeOpen,
  (open) => {
    if (open) {
      tab.value = "agent";
      mode.value = vault.distributeMode;
      picked.value = [];
      dirPath.value = "";
      refreshScenes();
    }
  },
);

const scenes = ref<DistributeScene[]>([]);

/** 场景只描述「技能 × Agent」，所以保存入口只在 Agent 页签可用。 */
const canSaveScene = computed(() => tab.value === "agent" && skills.value.length > 0 && picked.value.length > 0);

// 用技能库里全量的技能判断场景是否还有效。
// skills.value 只是「本次要分的技能」（从详情页进来时常常只有一个），
// 用它判断会把场景里其余技能全当成已删除。
const sceneState = (scene: DistributeScene) => resolveScene(scene, vault.skills, agents.value);

const refreshScenes = () => {
  scenes.value = loadScenes();
};

const saveCurrentScene = async () => {
  if (!canSaveScene.value) return;
  const name = await promptAction({
    title: t("ui.save_scene"),
    message: t("ui.save_scene_hint", { skills: skills.value.length, agents: picked.value.length }),
    label: t("ui.scene_name"),
    value: "",
    placeholder: t("ui.scene_name_placeholder"),
    maxLength: 40,
  });
  if (name === null) return; // 取消
  const scene = saveScene({ name, skillIds: skills.value.map((item) => item.id), agentIds: picked.value, mode: mode.value });
  if (!scene) {
    ui.toast(t("ui.scene_needs_both"), "warn");
    return;
  }
  refreshScenes();
  ui.toast(t("ui.scene_saved"), "ok");
};

/** 一键重放：按场景里的技能 × Agent 直接分发，不需要先套用再选。 */
const runScene = async (scene: DistributeScene) => {
  const resolved = sceneState(scene);
  if (!resolved.usable) {
    ui.toast(t("ui.scene_unusable"), "warn");
    return;
  }
  const extra =
    resolved.missingSkills || resolved.missingAgents
      ? t("ui.scene_run_skipped", { skills: resolved.missingSkills, agents: resolved.missingAgents })
      : "";
  const ok = await confirmAction(
    t("ui.scene_run_confirm", {
      skills: resolved.skillIds.length,
      agents: resolved.agentIds.length,
      mode: scene.mode === "link" ? t("ui.links") : t("ui.copy"),
    }) + extra,
    { title: t("ui.run_scene"), confirmText: t("ui.run_scene") },
  );
  if (!ok) return;

  const result = await withBatchProgress(
    t("ui.distribute_skills_to_agents"),
    () => vault.distributeToAgents(resolved.skillIds, resolved.agentIds, scene.mode, false),
    resolved.skillIds.length * resolved.agentIds.length,
    t("ui.writing_to_agent_directories"),
  );
  if (!result) {
    ui.toast(t("ui.distribute_failed", { error: serviceErrorText(t("ui.unable_to_write_to_the_agent_directory")) }), "warn");
    return;
  }
  const errors = result.errors ?? [];
  touchScene(scene.id, result.distributed, errors.length);
  refreshScenes();
  if (errors.length) {
    ui.toast(t("ui.distribute_partial", { ok: result.distributed, failed: errors.length, error: errors[0]?.message ?? t("ui.unknown_error") }), "warn");
    return;
  }
  ui.toast(t("ui.scene_done", { count: result.distributed, agents: resolved.agentIds.length }), "ok");
  ui.closeDistribute();
};

const dropScene = async (scene: DistributeScene) => {
  const ok = await confirmAction(t("ui.scene_delete_confirm", { name: scene.name }), {
    title: t("ui.scene_delete"),
    tone: "danger",
    confirmText: t("ui.scene_delete"),
  });
  if (!ok) return;
  removeScene(scene.id);
  refreshScenes();
};

const toggle = (id: string) => {
  picked.value = picked.value.includes(id) ? picked.value.filter((x) => x !== id) : [...picked.value, id];
};

const modeLabel = computed(() => (mode.value === "link" ? t("ui.links") : t("ui.copy")));

/** 当前 Agent 页签是否全选；只统计已启用且探测到的 Agent。 */
const allAgentsPicked = computed(
  () => agents.value.length > 0 && agents.value.every((a) => picked.value.includes(a.id)),
);

const toggleAllAgents = () => {
  const ids = agents.value.map((a) => a.id);
  if (allAgentsPicked.value) {
    picked.value = picked.value.filter((id) => !ids.includes(id));
    return;
  }
  picked.value = [...new Set([...picked.value, ...ids])];
};

/** 只分发已经入库的技能：市场里没安装的不能直接分发 */
const inVaultSkills = computed(() =>
  skills.value.filter((s) => s.enabled && vault.skills.some((v) => v.id === s.id || v.slug === s.slug)),
);

/** 某个 Agent 目录里已经有多少个本次要分发的技能 */
const distributedCount = (agentId: string) =>
  skills.value.filter((s) => (s.agents || []).includes(agentId)).length;

/**
 * 本次要分发的技能里，依赖不在库中的那些。
 *
 * 只提示、不阻断：依赖也可能是这个 Agent 自己已经装好的技能。
 */
const missingDeps = computed(() => {
  const bySlug = new Map<string, string[]>();
  for (const skill of inVaultSkills.value) {
    for (const dep of skill.missingRequires ?? []) {
      const names = bySlug.get(dep) ?? [];
      names.push(skill.name);
      bySlug.set(dep, names);
    }
  }
  return [...bySlug.entries()].map(([slug, names]) => ({ slug, names }));
});

const pickDir = async () => {
  const selected = await pickDirectory();
  if (selected === null) {
    ui.toast(previewMode ? t("ui.the_browser_preview_cannot_open_the_system_directory_selector") : t("ui.open_dir_failed", { error: serviceErrorText(t("ui.check_directory_permissions")) }), previewMode ? "info" : "warn");
    return;
  }
  if (selected) dirPath.value = selected;
};

const confirm = async () => {
  if (tab.value === "dir") {
    if (!dirPath.value.trim()) {
      ui.toast(t("ui.first_select_the_directory_to_be_distributed_to"), "warn");
      return;
    }
    if (!inVaultSkills.value.length) {
      ui.toast(t("ui.there_are_no_distributable_skills_please_add_them_to_the_library"), "warn");
      return;
    }
    const result = await withBatchProgress(
      t("ui.distribute_skills_to_directory"),
      () =>
        vault.distributeToDir(
          inVaultSkills.value.map((s) => s.id),
          dirPath.value,
          mode.value,
        ),
      inVaultSkills.value.length,
      t("ui.writing_to_target_directory"),
    );
    if (!result) {
      ui.toast(t("ui.dir_distribute_failed", { error: serviceErrorText(t("ui.the_backend_is_unavailable_or_the_directory_is_illegal")) }), "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("ui.dir_distribute_partial", { ok: result.distributed, failed: errors.length, error: errors[0]?.message ?? t("ui.unknown_error") }), "warn");
    } else {
      ui.toast(t("ui.dir_distributed", { count: result.distributed, mode: modeLabel.value, path: dirPath.value }), "ok");
    }
    ui.closeDistribute();
    return;
  }
  if (!picked.value.length) {
    ui.toast(t("ui.please_select_at_least_one_target_first"), "warn");
    return;
  }
  if (!inVaultSkills.value.length) {
    ui.toast(t("ui.there_are_no_distributable_skills_please_add_them_to_the_library"), "warn");
    return;
  }

  const ids = inVaultSkills.value.map((s) => s.id);
  if (tab.value === "agent") {
    const existingPairs = inVaultSkills.value.reduce(
      (count, skill) => count + picked.value.filter((agentId) => (skill.agents || []).includes(agentId)).length,
      0,
    );
    let overwrite = false;
    if (existingPairs > 0) {
      const ok = await confirmAction(
        t("ui.overwrite_prefix", { count: existingPairs }) +
          t("ui.overwriting_updating_will_rewrite_the_target_with_the_current_co"),
        { title: t("ui.overwrite_distributed_skills"), confirmText: t("ui.overwrite_update") },
      );
      if (!ok) return;
      overwrite = true;
    }
    const result = await withBatchProgress(
      t("ui.distribute_skills_to_agents"),
      () => vault.distributeToAgents(ids, picked.value, mode.value, overwrite),
      ids.length * picked.value.length,
      t("ui.writing_to_agent_directories"),
    );
    if (!result) {
      if (!previewMode) {
        ui.toast(t("ui.distribute_failed", { error: serviceErrorText(t("ui.unable_to_write_to_the_agent_directory")) }), "warn");
        return;
      }
      // 浏览器预览没有文件系统，只更新界面状态。
      vault.distribute(ids, picked.value, "agent");
      ui.toast(t("ui.recorded_preview", { count: ids.length }), "info");
      ui.closeDistribute();
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("ui.distribute_partial", { ok: result.distributed, failed: errors.length, error: errors[0]?.message ?? t("ui.unknown_error") }), "warn");
    } else {
      ui.toast(
        t("ui.distributed_agents", { count: result.distributed, mode: modeLabel.value, agents: picked.value.length, skipped: result.skipped ? t("ui.skipped_suffix", { count: result.skipped }) : "", fallback: result.fallback ? t("ui.fallback_suffix", { count: result.fallback }) : "" }),
        "ok",
      );
    }
    ui.closeDistribute();
    return;
  }

  if (tab.value === "project") {
    const result = await withBatchProgress(
      t("ui.distribute_skills_to_projects"),
      () => vault.distributeToProjects(picked.value, ids, mode.value),
      ids.length * picked.value.length,
      t("ui.writing_to_project_directories"),
    );
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(t("ui.project_partial", { ok: result.distributed, failed: errors.length, error: errors[0]?.message ?? t("ui.unknown_error") }), "warn");
    } else {
      ui.toast(t("ui.project_written", { count: ids.length, projects: picked.value.length }), "ok");
    }
    ui.closeDistribute();
    return;
  }
};
</script>

<template>
  <div v-if="ui.distributeOpen" class="overlay" @click.self="ui.closeDistribute()">
    <div ref="modalEl" class="modal" role="dialog" aria-modal="true" :aria-label="$t('ui.distribution_skills')" tabindex="-1">
      <div class="modal-head">
        <div>
          <h3>{{ $t("ui.distribute_to") }}</h3>
          <p class="muted dm-sub">
            {{ $t("ui.selected_summary", { count: skills.length }) }}
          </p>
        </div>
        <button class="icon-btn sm" type="button" :aria-label="$t('ui.close_distribution')" @click="ui.closeDistribute()"><AppIcon name="x" :size="15" /></button>
      </div>

      <div class="modal-body">
        <div class="seg dm-tabs">
          <button :class="{ active: tab === 'agent' }" type="button" @click="tab = 'agent'; picked = []">Agent</button>
          <button :class="{ active: tab === 'project' }" type="button" @click="tab = 'project'; picked = []">{{ $t("ui.projects") }}</button>
          <button :class="{ active: tab === 'dir' }" type="button" :data-tip="$t('ui.distribute_to_any_local_directory')" @click="tab = 'dir'; picked = []">{{ $t("ui.directory") }}</button>
        </div>

        <div v-if="tab === 'agent'" class="target-list">
          <div class="target-head">
            <span class="muted">{{ $t("ui.picked_agents", { picked: picked.length, total: agents.length }) }}</span>
            <button
              v-if="agents.length"
              class="btn sm target-all"
              type="button"
              :data-tip="allAgentsPicked ? $t('ui.unselect_all_tip') : $t('ui.select_all_tip')"
              @click="toggleAllAgents"
            >
              {{ allAgentsPicked ? $t("ui.unselect_all") : $t("ui.select_all") }}
            </button>
          </div>
          <button
            v-for="a in agents"
            :key="a.id"
            class="target-row"
            :class="{ on: picked.includes(a.id) }"
            type="button"
            @click="toggle(a.id)"
          >
            <span class="checkbox" :class="{ on: picked.includes(a.id) }"><AppIcon v-if="picked.includes(a.id)" name="check" :size="10" /></span>
            <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="20" />
            <span class="tr-main">
              <b>{{ a.name }}</b>
              <span class="mono">{{ a.path }}</span>
            </span>
            <span class="muted dm-count">{{ $t("ui.distributed_count", { done: distributedCount(a.id), total: skills.length }) }}</span>
          </button>
        </div>

        <div v-else-if="tab === 'project'" class="target-list">
          <button
            v-for="p in projects"
            :key="p.id"
            class="target-row"
            :class="{ on: picked.includes(p.id) }"
            type="button"
            @click="toggle(p.id)"
          >
            <span class="checkbox" :class="{ on: picked.includes(p.id) }"><AppIcon v-if="picked.includes(p.id)" name="check" :size="10" /></span>
            <span class="tr-main">
              <b>{{ p.name }}</b>
              <span class="mono">{{ p.path }}</span>
            </span>
          </button>
        </div>

        <div v-else class="dir-pane">
          <p class="muted dm-dir-note">{{ $t("ui.select_a_directory_and_the_skill_will_be_written_in_the_current_") }}</p>
          <div class="dir-pick-row">
            <input v-model="dirPath" class="input mono" :placeholder="$t('ui.select_a_directory_or_enter_the_path_manually')" />
            <button class="btn sm" type="button" :data-tip="$t('ui.open_the_system_directory_selector')" @click="pickDir">
              <AppIcon name="folder" :size="13" /> {{ $t("ui.select") }}
            </button>
          </div>
        </div>

        <div v-if="tab === 'agent' && scenes.length" class="scene-row">
          <span class="scene-label">{{ $t("ui.scenes") }}</span>
          <div class="scene-list">
            <span v-for="scene in scenes" :key="scene.id" class="scene-chip" :class="{ stale: !sceneState(scene).usable }">
              <button
                class="scene-run"
                type="button"
                :data-tip="sceneState(scene).usable ? $t('ui.run_scene_tip') : $t('ui.scene_unusable')"
                @click="runScene(scene)"
              >
                <b>{{ scene.name }}</b>
                <span class="scene-meta">
                  {{ $t("ui.scene_meta", { skills: scene.skillIds.length, agents: scene.agentIds.length }) }}
                  <template v-if="scene.lastRun"> · {{ $t("ui.scene_last_run", { count: scene.lastRun.ok }) }}</template>
                </span>
              </button>
              <button class="scene-x" type="button" :aria-label="$t('ui.scene_delete')" @click="dropScene(scene)">
                <AppIcon name="x" :size="10" />
              </button>
            </span>
          </div>
        </div>

        <div class="mode-row">
          <button
            class="mode-card"
            :class="{ on: mode === 'link' }"
            type="button"
            :data-tip="$t('ui.links_do_not_copy_files_junction_cannot_cross_drive_letters_plea')"
            @click="mode = 'link'"
          >
            <AppIcon name="link" :size="15" />
            <b>{{ $t("ui.link_recommended") }}</b>
            <span>{{ $t("ui.link_note", { mode: vault.linkMode === "symlink" ? "Symlink" : "Junction" }) }}</span>
          </button>
          <button
            class="mode-card"
            :class="{ on: mode === 'copy' }"
            type="button"
            :data-tip="$t('ui.copying_will_not_cross_drive_letters_or_permission_restrictions_')"
            @click="mode = 'copy'"
          >
            <AppIcon name="copy" :size="15" />
            <b>{{ $t("ui.copy") }}</b>
            <span>{{ $t("ui.independent_copy_target_and_warehouse_are_decoupled") }}</span>
          </button>
        </div>

        <p class="dm-link-note" :data-tip="$t('ui.junction_can_only_be_created_within_the_same_drive_letter_to_cro')">
          {{ $t("ui.junctions_cannot_cross_drives_switch_to_symlink_in_settings_syst") }}
        </p>

        <div v-if="missingDeps.length" class="dm-deps">
          <AppIcon name="alert" :size="13" />
          <div class="dm-deps-copy">
            <b>{{ $t("ui.dependencies_missing") }}</b>
            <span v-for="dep in missingDeps" :key="dep.slug">
              {{ dep.slug }}<template v-if="dep.names.length"> · {{ dep.names.join("、") }}</template>
            </span>
            <i>{{ $t("ui.dependencies_missing_hint") }}</i>
          </div>
        </div>
      </div>

      <div class="modal-foot">
        <span class="muted dm-picked">{{ $t("ui.picked_targets", { count: picked.length, mode: modeLabel }) }}</span>
        <div class="rowflex">
          <button class="btn" type="button" @click="ui.closeDistribute()">{{ $t("ui.cancel") }}</button>
          <button
            v-if="tab === 'agent'"
            class="btn"
            type="button"
            :disabled="!canSaveScene"
            :data-tip="$t('ui.save_scene_tip')"
            @click="saveCurrentScene"
          >
            <AppIcon name="pin" :size="13" /> {{ $t("ui.save_scene") }}
          </button>
          <button
            class="btn primary"
            type="button"
            :disabled="!inVaultSkills.length"
            :title="inVaultSkills.length ? $t('ui.confirm_distribute') : $t('ui.no_distributable')"
            @click="confirm"
          >
            <AppIcon name="distribute" :size="14" /> {{ $t("ui.confirm_distribute_count", { count: inVaultSkills.length }) }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 场景条：一行 chip，占满可换行，不挤占目标列表高度。 */
.scene-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 10px;
}

.scene-label {
  flex: none;
  padding-top: 4px;
  font-size: 10.5px;
  color: var(--text-4);
}

.scene-list {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  min-width: 0;
}

.scene-chip {
  display: inline-flex;
  align-items: stretch;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--panel-2);
  overflow: hidden;
}

.scene-chip:hover {
  border-color: var(--accent);
}

.scene-chip.stale {
  opacity: 0.55;
}

.scene-run {
  display: flex;
  flex-direction: column;
  gap: 1px;
  padding: 4px 9px;
  text-align: left;
}

.scene-run b {
  font-size: 11px;
  font-weight: 600;
  color: var(--text);
  max-width: 180px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.scene-chip:hover .scene-run b {
  color: var(--accent);
}

.scene-meta {
  font-size: 9.5px;
  color: var(--text-4);
  white-space: nowrap;
}

.scene-x {
  display: grid;
  place-items: center;
  padding: 0 6px;
  color: var(--text-4);
  border-left: 1px solid var(--border-soft);
}

.scene-x:hover {
  color: var(--danger);
  background: var(--panel-3);
}

/* ── 头部副标题与页签 ────────────────────────────────── */
.dm-sub {
  font-size: 11.5px;
  margin-top: 3px;
}

.target-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  padding: 0 2px;
}

.target-all {
  flex: none;
}

.dm-link-note {
  margin-top: 8px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.5;
}

/* 依赖缺失提示：只提醒，不拦分发。 */
.dm-deps {
  display: flex;
  gap: 7px;
  margin-top: 9px;
  padding: 8px 10px;
  border: 1px solid color-mix(in oklab, var(--warning) 40%, var(--border));
  border-radius: 8px;
  background: var(--warning-soft);
  color: var(--text-2);
  font-size: 11.5px;
  line-height: 1.55;
}

.dm-deps svg {
  color: var(--warning);
  margin-top: 1px;
}

.dm-deps-copy {
  display: grid;
  gap: 1px;
  min-width: 0;
}

.dm-deps-copy b {
  color: var(--text);
  font-weight: 600;
}

.dm-deps-copy span {
  font-family: var(--mono);
  font-size: 11px;
  color: var(--text-2);
  overflow-wrap: anywhere;
}

.dm-deps-copy i {
  font-style: normal;
  color: var(--text-3);
}

.dm-tabs {
  margin-bottom: 12px;
}

/* ── 目标行 / 目录提示 / 底栏计数 ────────────────────── */
.dm-count {
  font-size: 10.5px;
}

.dm-dir-note {
  font-size: 11px;
  margin-top: 8px;
}

.dm-picked {
  font-size: 11px;
}

.target-list {
  display: grid;
  gap: 6px;
  max-height: 300px;
  overflow: auto;
}
.target-row {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
  text-align: left;
}
.target-row.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.tr-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.tr-main b {
  font-size: 12px;
  font-weight: 560;
}
.tr-main .mono {
  font-size: 10.5px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mode-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin-top: 12px;
}
.mode-card {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: flex-start;
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
  text-align: left;
}
.mode-card.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.mode-card b {
  font-size: 12px;
}
.mode-card span {
  font-size: 10.5px;
  color: var(--text-3);
}
.dir-pane {
  padding: 14px;
  border: 1px dashed var(--border);
  border-radius: var(--radius);
}
.dir-pick-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.dir-pick-row .input {
  flex: 1;
  min-width: 0;
}
</style>
