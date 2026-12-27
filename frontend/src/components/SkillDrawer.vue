<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 技能详情抽屉：概览 / 分发状态 / SKILL.md / 版本 / 备注五段式。
 */
import { computed, ref, watch } from "vue";
import { useRouter } from "vue-router";
import DOMPurify from "dompurify";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";

import { useFocusTrap } from "@/composables/useFocusTrap";
import { useTablistKeys } from "@/composables/useTablistKeys";

import { skillName, sourceLabel, updatedLabel } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";
import { loadMarketUpdates, updateCommitLabel, type MarketUpdate } from "@/lib/market-updates";
import { enqueueSkillUpdate, isPendingKey } from "@/lib/skill-update-queue";
import { renderMarkdown } from "@/lib/markdown";
import { openExternalWithToast } from "@/lib/external-link";
import { getSkillVersionContent, logClientEvent, serviceErrorText, type SkillVersion } from "@/services/vault";
import { TAG_PALETTE } from "@/lib/tags";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

const ui = useUiStore();
const vault = useVault();
const { onTablistKeydown } = useTablistKeys();
const router = useRouter();
const skill = computed<Skill | null>(() => ui.drawerSkill);

/**
 * 点依赖徽标：在库里就换抽屉内容，不在库里就按名称搜技能库。
 *
 * 抽屉对 `ui.drawerSkill` 有 watch，会自己重置并重新加载，无需额外处理。
 */
const openDependency = (slug: string) => {
  const target = vault.skills.find((item) => item.slug === slug);
  if (target) {
    ui.openSkill(target);
    return;
  }
  void router.push({ path: "/library", query: { q: slug } });
};
const agentContext = computed(() => ui.drawerAgent);
/** Agent 详情中只有指向技能库的链接才展示技能库标签和备注。 */
const showVaultMeta = computed(() => !agentContext.value || !!skill.value?.vaultLinked);

const folderName = (s: Skill) => s.slug || s.name;

/** 优先使用打开抽屉时的可见列表顺序；没有队列时退回整个技能库。 */
const siblings = computed<Skill[]>(() => {
  const current = skill.value;
  if (!current) return [];
  const queue = ui.drawerQueue;
  return queue.some((item) => item.id === current.id) ? queue : vault.skills;
});
const currentIndex = computed(() => {
  const current = skill.value;
  return current ? siblings.value.findIndex((item) => item.id === current.id) : -1;
});
const prevSkill = computed(() => (currentIndex.value > 0 ? siblings.value[currentIndex.value - 1] : null));
const nextSkill = computed(() => {
  const index = currentIndex.value;
  return index >= 0 && index < siblings.value.length - 1 ? siblings.value[index + 1] : null;
});
const keepTabOnSibling = ref(false);
const goSibling = (offset: -1 | 1) => {
  const target = offset < 0 ? prevSkill.value : nextSkill.value;
  if (!target) return;
  keepTabOnSibling.value = true;
  ui.openSkill(target, siblings.value, agentContext.value);
};

/** 只有已进入技能库的技能才允许分发；市场里没安装的只能先入库 */
const inVault = computed(() => {
  const s = skill.value;
  return !!s && vault.skills.some((v) => v.id === s.id || v.slug === s.slug);
});

/* 焦点陷阱：打开时进入抽屉，关闭时还给触发它的控件 */
const panel = ref<HTMLElement | null>(null);
useFocusTrap(
  computed(() => !!ui.drawerSkill),
  panel,
);

type Tab = "overview" | "distribution" | "md" | "versions" | "notes";
const tab = ref<Tab>("overview");
const editing = ref(false);
const draft = ref("");
const note = ref("");
const savedNote = ref("");
const noteLoaded = ref(false);
const savingNote = ref(false);
const hasNote = computed(() => (noteLoaded.value ? savedNote.value.trim().length > 0 : !!skill.value?.note));
const safeNote = computed(() => DOMPurify.sanitize(note.value));
const noteMode = ref<"preview" | "edit">("preview");
const sourceURL = computed(() => skill.value?.sourceUrl?.trim() || "");
const checkingSkillUpdate = ref(false);
const updatingSkill = ref(false);
const skillUpdate = ref<MarketUpdate | null>(null);
const content = ref("");
const contentLoading = ref(false);
const contentError = ref("");
const versionsSource = ref<SkillVersion[]>([]);
let loadSeq = 0;

const loadContent = async (seq: number) => {
  const s = skill.value;
  if (!s) return;
  contentLoading.value = true;
  contentError.value = "";
  noteLoaded.value = false;
  note.value = "";
  savedNote.value = "";
  const [result, saved] = await Promise.all([vault.getSkillContent(s.id), vault.getSkillNote(s.id)]);
  if (seq !== loadSeq || skill.value?.id !== s.id) return;
  note.value = saved?.body ?? "";
  savedNote.value = note.value;
  noteLoaded.value = true;
  if (result) {
    content.value = result.content;
    if (result.version) s.version = result.version;
  } else {
    content.value = "";
    contentError.value = t("drawer.unable_to_read_the_real_skill_md_please_confirm_that_the_skill_s");
  }
  contentLoading.value = false;
};

const loadVersions = async (seq: number) => {
  const s = skill.value;
  if (!s) return;
  const list = await vault.listSkillVersions(s.id);
  if (seq !== loadSeq || skill.value?.id !== s.id) return;
  versionsSource.value = list ?? [];
};

watch(
  () => ui.drawerSkill,
  async (next) => {
    const seq = ++loadSeq;
    skillUpdate.value = null;
    checkingSkillUpdate.value = false;
    updatingSkill.value = false;
    noteMode.value = "preview";
    const keepTab = keepTabOnSibling.value;
    keepTabOnSibling.value = false;
    if (!keepTab) tab.value = "overview";
    editing.value = false;
    content.value = "";
    contentError.value = "";
    versionsSource.value = [];
    if (next && showVaultMeta.value) {
      await Promise.all([loadContent(seq), loadVersions(seq)]);
    }
  },
  { immediate: true },
);

watch(tab, (next) => {
  if (next === "notes") noteMode.value = "preview";
});

const agent = (id: string) => vault.agents.find((a) => a.id === id);
const tagColor = (name: string) => {
  const tags = skill.value?.tags ?? [];
  const index = tags.indexOf(name);
  return TAG_PALETTE[(index < 0 ? 0 : index) % TAG_PALETTE.length];
};

const skillMd = computed(() => content.value);
/** 版本行的人读大小：快照只存 SKILL.md，KB 级就够。 */
const versionSize = (bytes: number) => {
  if (!bytes) return "";
  if (bytes < 1024) return `${bytes} B`;
  return `${(bytes / 1024).toFixed(1)} KB`;
};

const versions = computed(() => {
  const s = skill.value;
  if (!s) return [];
  const rows = versionsSource.value.map((v) => ({
    id: v.id,
    tag: v.createdAt.slice(11, 19),
    time: v.createdAt.slice(0, 10),
    note: t("drawer.snapshot_before_saving"),
    size: versionSize(v.sizeBytes),
    hash: String(v.sizeBytes) + " B",
    current: false,
  }));
  rows.unshift({
    id: "",
    tag: s.version,
    time: s.updated,
    note: t("drawer.current_version"),
    size: "",
    hash: s.hash,
    current: true,
  });
  return rows;
});

const sourceBadgeClass = computed(() => {
  const s = skill.value;
  if (!s) return "badge";
  return s.source === "market" ? "badge info" : s.source === "github" ? "badge" : "badge outline";
});

const toggling = ref(false);
const toggleEnabled = async () => {
  const s = skill.value;
  if (!s || toggling.value) return;
  if (agentContext.value) {
    const next = !s.enabled;
    if (!next && !(await confirmAction(t("drawer.agent_disable_confirm", { agent: agentContext.value.name }), {
      title: t("drawer.disable_agent_skills"),
      confirmText: t("drawer.disable"),
      tone: "danger",
    }))) return;
    toggling.value = true;
    const ok = await vault.setAgentSkillEnabled({
      agentId: agentContext.value.id,
      agentName: agentContext.value.name,
      agentPath: agentContext.value.path,
      slug: s.slug,
      enabled: next,
    });
    toggling.value = false;
    if (ok) s.enabled = next;
    ui.toast(ok ? (next ? t("drawer.agent_enabled_in", { agent: agentContext.value.name }) : t("drawer.agent_disabled_in", { agent: agentContext.value.name })) : t("drawer.failed_to_save_agent_skill_status"), ok ? "ok" : "warn");
    return;
  }
  if (s.enabled && !(await confirmAction(t("drawer.disabling_removes_this_skill_s_distributions_in_agents_and_proje"), {
    title: t("drawer.deactivate_skills"),
    confirmText: t("drawer.deactivate"),
    tone: "danger",
  }))) return;
  const next = !s.enabled;
  toggling.value = true;
  const ok = await vault.saveSkillEnabled(s.id, next);
  toggling.value = false;
  if (ok) {
    // 列表刷新会替换 store 里的对象，抽屉仍持有打开时的引用，必须同步自身。
    s.enabled = next;
    if (!next) s.agents = [];
  }
  ui.toast(ok ? (next ? t("drawer.enabled") : t("drawer.disabled")) : t("drawer.failed_to_save_enabled_status"), ok ? "ok" : "warn");
};

const requestClose = () => {
  ui.closeSkill();
};

const openSource = async () => {
  if (!sourceURL.value) return;
  // SKILL.md 里的 source 可能写成 http://：那会被协议校验拦下，
  // 此时提示要说清是「只允许 https」并给出地址，而不是让用户去查浏览器。
  await openExternalWithToast(
    sourceURL.value,
    (text, tone) => ui.toast(text, tone ?? "warn"),
    t("drawer.unable_to_open_the_source_address_please_check_the_system_browse"),
  );
};

const checkSkillUpdate = async () => {
  const s = skill.value;
  if (!s || checkingSkillUpdate.value || updatingSkill.value) return;
  checkingSkillUpdate.value = true;
  skillUpdate.value = null;
  try {
    const updates = await loadMarketUpdates([s], true);
    if (!updates) {
      // 这次没问成（后端不可用 / 请求失败）：别报「已经最新」误导用户。
      ui.toast(t("drawer.update_check_failed"), "warn");
      return;
    }
    const found = updates.find((entry) => entry.skill.id === s.id || entry.skill.slug === s.slug);
    if (!found) {
      ui.toast(t("drawer.already_up_to_date_or_this_skill_has_no_enabled_market_source"), "info");
      return;
    }
    skillUpdate.value = found;
    const commit = updateCommitLabel(found, "");
    ui.toast(commit ? t("drawer.upstream_update_found", { commit }) : t("library.has_update"), "info");
  } finally {
    checkingSkillUpdate.value = false;
  }
};

/** 更新这条技能：走串行队列，正在更新别的技能时排队而不是没反应。 */
const applySkillUpdate = () => {
  const entry = skillUpdate.value;
  const s = skill.value;
  if (!entry || !s) return;
  const key = s.slug || s.id;
  const stage = `drawer skill=${s.id} slug=${key} repo=${entry.item.repo ?? ""} path=${entry.item.path ?? ""}`;
  void logClientEvent({ scope: "skill-update", message: `stage=click ${stage}` });
  const queued = enqueueSkillUpdate({
    key,
    name: s.name,
    run: async () => {
      void logClientEvent({ scope: "skill-update", message: `stage=run_start ${stage}` });
      updatingSkill.value = true;
      try {
        const ok = await vault.updateMarketItem(entry.item);
        if (!ok) {
          // 把后端返回的真实原因带上（例如「仓库里找不到技能目录」），
          // 否则只剩一句固定文案，用户无从判断是网络、目录还是别的问题。
          const reason = serviceErrorText(t("common.update_failed_unknown_reason"));
          ui.toast(t("common.update_failed_reason", { error: reason }), "warn");
          return false;
        }
        // 真实更新状态来自 skillUpdate（上游提交 SHA 比对），无 latest 字段可清。
        s.updated = t("drawer.just");
        s.updatedAt = 0;
        skillUpdate.value = null;
        ui.toast(t("drawer.updated_from_upstream"), "ok");
        return true;
      } finally {
        void logClientEvent({ scope: "skill-update", message: `stage=run_finally ${stage}` });
        updatingSkill.value = false;
      }
    },
  });
  if (queued && isPendingKey(key)) ui.toast(t("market.update_queued", { name: s.name }), "info");
};

const persistTags = async (next: string[], successMessage: string) => {
  const s = skill.value;
  if (!s) return false;
  const ok = await vault.saveSkillTags(s.id, next);
  if (ok) {
    s.tags = next;
    ui.toast(successMessage, "ok");
  } else {
    ui.toast(t("drawer.tag_save_failed_check_quantity_length_or_backend_status"), "warn");
  }
  return ok;
};

const renameTag = async (name: string) => {
  const s = skill.value;
  if (!s) return;
  const raw = await promptAction({
    title: t("drawer.rename_tag"),
    message: t("drawer.rename_tag_msg", { name }),
    label: t("drawer.tag_name"),
    value: name,
    placeholder: t("drawer.for_example_design"),
    maxLength: 40,
  });
  if (raw === null) return;
  const nextName = raw.trim();
  if (!nextName || nextName === name) return;
  if (s.tags.some((item) => item !== name && item === nextName)) {
    ui.toast(t("drawer.tag_exists", { name: nextName }), "warn");
    return;
  }
  const next = s.tags.map((item) => (item === name ? nextName : item));
  await persistTags(next, t("drawer.tag_renamed", { name: nextName }));
};

const removeTag = async (name: string) => {
  const s = skill.value;
  if (!s) return;
  if (!(await confirmAction(t("drawer.delete_tag_confirm", { name }), {
    title: t("drawer.delete_tag"),
    confirmText: t("drawer.delete"),
    tone: "danger",
  }))) return;
  await persistTags(s.tags.filter((item) => item !== name), t("drawer.tag_deleted", { name }));
};

const editTags = async () => {
  const s = skill.value;
  if (!s) return;
  const raw = await promptAction({
    title: t("drawer.edit_tag"),
    message: t("drawer.multiple_tags_separated_by_commas_up_to_20"),
    label: t("drawer.tag"),
    value: s.tags.join(", "),
    placeholder: "design, frontend",
    maxLength: 200,
  });
  if (raw === null) return;
  const tags = [...new Set(raw.split(/[,，]/).map((t) => t.trim()).filter(Boolean))].slice(0, 20);
  await persistTags(tags, t("drawer.tag_saved"));
};

const startEdit = () => {
  draft.value = content.value;
  editing.value = true;
};
const saveMd = async () => {
  const s = skill.value;
  if (!s) return;
  const result = await vault.saveSkillContent({ skillId: s.id, content: draft.value });
  if (!result) {
    ui.toast(t("drawer.saving_failed_the_backend_is_unavailable_or_the_frontmatter_is_i"), "warn");
    return;
  }
  content.value = result.content;
  s.version = result.version;
  editing.value = false;
  await loadVersions(loadSeq);
  ui.toast(t("drawer.saved_the_old_version_has_entered_the_snapshot"), "ok");
};
const persistNote = async (body: string, successMessage: string) => {
  const s = skill.value;
  if (!s || savingNote.value) return;
  const previous = note.value;
  note.value = body;
  savingNote.value = true;
  const result = await vault.saveSkillNote({ skillId: s.id, body });
  savingNote.value = false;
  if (!result) {
    note.value = previous;
    ui.toast(t("drawer.notes_failed_to_save_please_try_again_later"), "warn");
    return;
  }
  // 后端保留原始文本；徽标只反映已保存内容，草稿不会提前改变状态。
  savedNote.value = body;
  s.note = body.trim().length > 0;
  noteLoaded.value = true;
  ui.toast(successMessage, "ok");
};

const saveNote = () => persistNote(note.value, t("drawer.notes_saved"));

/** 展开的版本 id 与它的正文；同一时间只看一个。 */
const previewId = ref("");
const previewContent = ref("");
const previewLoading = ref(false);
const previewFailed = ref(false);

const previewHtml = computed(() => renderMarkdown(previewContent.value));

const togglePreview = async (version: { id: string }) => {
  if (previewId.value === version.id) {
    previewId.value = "";
    previewContent.value = "";
    return;
  }
  previewId.value = version.id;
  previewContent.value = "";
  previewFailed.value = false;
  const s = skill.value;
  if (!s) return;
  previewLoading.value = true;
  try {
    const result = await getSkillVersionContent({ skillId: s.id, versionId: version.id });
    if (previewId.value !== version.id) return; // 期间又切了别的版本
    if (!result) {
      previewFailed.value = true;
      return;
    }
    previewContent.value = result.content;
  } finally {
    if (previewId.value === version.id) previewLoading.value = false;
  }
};

const restoreVersion = async (version: { id: string; current: boolean }) => {
  if (version.current || !version.id || !skill.value) return;
  // 回滚会直接覆盖当前内容；虽然当前版本会再进快照，仍然先确认一次。
  const ok = await confirmAction(t("drawer.restore_confirm"), {
    title: t("drawer.restore_version"),
    confirmText: t("drawer.select"),
  });
  if (!ok) return;
  const result = await vault.restoreSkillVersion({ skillId: skill.value.id, versionId: version.id });
  if (!result) {
    ui.toast(t("drawer.version_selection_failed_please_check_the_log"), "warn");
    return;
  }
  content.value = result.content;
  if (result.version) skill.value.version = result.version;
  await loadVersions(loadSeq);
  ui.toast(t("drawer.this_version_has_been_selected"), "ok");
};
</script>

<template>
  <template v-if="skill">
    <div class="drawer-scrim" @click="requestClose"></div>
    <aside
      ref="panel"
      class="inspector"
      role="dialog"
      aria-modal="true"
      :aria-label="$t('drawer.skill_details')"
      tabindex="-1"
    >
      <button
        class="ins-collapse"
        type="button"
        :data-tip="$t('drawer.collapse_details_panel')"
        data-tip-side="left"
        :aria-label="$t('drawer.collapse_details_panel')"
        @click="requestClose"
      >
        <AppIcon name="chevronRight" :size="12" />
      </button>
      <div class="ins-head">
        <div class="ins-nav">
          <button class="btn sm ins-nav-btn" type="button" :disabled="!prevSkill" :data-tip="$t('drawer.previous_skill')" @click="goSibling(-1)">
            <AppIcon name="chevronLeft" :size="12" /> {{ $t("drawer.previous") }}
          </button>
          <span class="ins-position">{{ currentIndex >= 0 ? currentIndex + 1 : "—" }} / {{ siblings.length || "—" }}</span>
          <button class="btn sm ins-nav-btn" type="button" :disabled="!nextSkill" :data-tip="$t('drawer.next_skill')" @click="goSibling(1)">
            {{ $t("drawer.next") }} <AppIcon name="chevronRight" :size="12" />
          </button>
        </div>
        <div class="ins-title-row">
          <div class="ins-ico">{{ skill.icon }}</div>
          <div class="ins-title">
            <h2>
              <span class="ins-folder">{{ folderName(skill) }}</span>
              <span
                class="ins-name-tag"
                :data-tip="$t('drawer.skill_md_name', { name: skillName(skill) })"
                data-tip-side="left"
              >{{ skillName(skill) }}</span>
            </h2>
            <div class="slug">v{{ skill.version }}</div>
          </div>
        </div>
        <p
          class="ins-desc"
          :data-tip="skill.desc || undefined"
          data-tip-side="left"
        >{{ skill.desc }}</p>
        <div class="rowflex ins-badges">
          <span v-if="skill.source !== 'scan'" :class="sourceBadgeClass">{{ sourceLabel(skill.source) }}</span>
          <span class="badge dot" :class="skill.enabled ? 'success' : ''">{{ skill.enabled ? $t("drawer.enabled_state") : $t("drawer.disabled_state") }}</span>
          <button
            class="ins-switch"
            :class="{ on: skill.enabled }"
            type="button"
            role="switch"
            :aria-checked="skill.enabled"
            :disabled="toggling"
            :data-tip="toggling ? $t('drawer.saving_state') : skill.enabled ? $t('drawer.disable') : $t('drawer.enable')"
            :aria-label="toggling ? $t('drawer.saving_state') : skill.enabled ? $t('drawer.disable') : $t('drawer.enable')"
            @click="toggleEnabled"
          >
            <span class="ins-switch-knob"></span>
          </button>
          <div class="ins-actions">
            <button
              v-if="!agentContext"
              class="btn sm primary ins-dist-btn"
              type="button"
              :disabled="!inVault || !skill.enabled"
              :data-tip="!inVault ? $t('drawer.install_first') : skill.enabled ? $t('drawer.choose_target') : $t('drawer.disabled_first')"
              @click="inVault && skill.enabled && ui.openDistribute([skill])"
            >
              <AppIcon name="distribute" :size="12" /> {{ $t("drawer.distribute") }}
            </button>
          </div>
        </div>
      </div>

      <div class="tabs ins-tabs" role="tablist" :aria-label="$t('drawer.skill_details_partition')" @keydown="onTablistKeydown">
        <button class="tab" :class="{ active: tab === 'overview' }" type="button" role="tab" :aria-selected="tab === 'overview'" :tabindex="tab === 'overview' ? 0 : -1" @click="tab = 'overview'">
          <AppIcon name="overview" :size="11" /> {{ $t("drawer.overview") }}
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'distribution' }" type="button" role="tab" :aria-selected="tab === 'distribution'" :tabindex="tab === 'distribution' ? 0 : -1" @click="tab = 'distribution'">
          <AppIcon name="distribute" :size="11" /> {{ $t("drawer.distribution_status") }}
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'md' }" type="button" role="tab" :aria-selected="tab === 'md'" :tabindex="tab === 'md' ? 0 : -1" @click="tab = 'md'">
          <AppIcon name="file" :size="11" /> SKILL.md
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'versions' }" type="button" role="tab" :aria-selected="tab === 'versions'" :tabindex="tab === 'versions' ? 0 : -1" @click="tab = 'versions'">
          <AppIcon name="clock" :size="11" /> {{ $t("drawer.version") }}
        </button>
        <button v-if="showVaultMeta" class="tab note-tab" :class="{ active: tab === 'notes' }" type="button" role="tab" :aria-selected="tab === 'notes'" :tabindex="tab === 'notes' ? 0 : -1" @click="tab = 'notes'">
          <AppIcon name="note" :size="11" /> {{ $t("drawer.note") }}
          <span v-if="hasNote" class="tab-dot" :data-tip="$t('drawer.there_are_remarks')" :aria-label="$t('drawer.there_are_remarks')"></span>
        </button>
      </div>

      <div class="ins-body">
        <template v-if="tab === 'overview'">
          <div class="ins-section">
            <h4>{{ $t("drawer.information") }}</h4>
            <dl class="kv">
              <dt>{{ $t("drawer.source") }}</dt><dd>{{ sourceLabel(skill.source) }}<template v-if="skill.author"> · {{ skill.author }}</template></dd>
              <dt>{{ $t("drawer.source_url") }}</dt>
              <dd class="source-url-cell">
                <button
                  v-if="sourceURL"
                  class="source-url"
                  type="button"
                  :data-tip="sourceURL"
                  data-tip-side="left"
                  :aria-label="$t('drawer.open_source', { url: sourceURL })"
                  @click="openSource"
                >
                  <span>{{ sourceURL }}</span><AppIcon name="external" :size="10" />
                </button>
              </dd>
              <dt>{{ $t("drawer.version") }}</dt>
              <dd class="version-cell">
                <span class="version-number mono">{{ skill.version }}</span>
                <button
                  v-if="!agentContext"
                  class="btn sm version-check"
                  type="button"
                  :disabled="!inVault || checkingSkillUpdate || updatingSkill"
                  :data-tip="inVault ? $t('drawer.check_market_update') : $t('drawer.install_first_check')"
                  @click="checkSkillUpdate"
                >
                  <AppIcon name="refresh" :size="11" /> {{ checkingSkillUpdate ? $t("drawer.checking") : $t("drawer.check_updates") }}
                </button>
                <template v-if="skillUpdate">
                  <span class="badge warn version-latest" :data-tip="skillUpdate.message || undefined">{{ updateCommitLabel(skillUpdate) }}</span>
                  <button
                    class="btn sm primary version-update"
                    type="button"
                    :disabled="updatingSkill || isPendingKey(skill.slug || skill.id)"
                    :data-tip="$t('drawer.download_and_update_the_skill')"
                    @click="applySkillUpdate"
                  >
                    <AppIcon name="download" :size="11" />
                    {{
                      updatingSkill
                        ? $t("drawer.updating")
                        : isPendingKey(skill.slug || skill.id)
                          ? $t("library.queued")
                          : $t("drawer.update_now")
                    }}
                  </button>
                </template>
              </dd>
              <dt>{{ $t("drawer.license") }}</dt><dd>{{ skill.license }}</dd>
              <dt>{{ $t("drawer.volume") }}</dt><dd>{{ $t("drawer.size_files", { size: skill.size, files: skill.files }) }}</dd>
              <dt>{{ $t("drawer.last_updated") }}</dt><dd>{{ updatedLabel(skill) }}</dd>
              <dt>{{ $t("drawer.group") }}</dt><dd>{{ skill.group }}</dd>
              <template v-if="skill.requires?.length">
                <dt>{{ $t("drawer.requires") }}</dt>
                <dd class="requires-cell">
                  <button
                    v-for="slug in skill.requires"
                    :key="slug"
                    class="badge requires-chip"
                    :class="skill.missingRequires?.includes(slug) ? 'warn' : 'outline'"
                    type="button"
                    :data-tip="skill.missingRequires?.includes(slug) ? $t('drawer.requires_missing_open') : $t('drawer.requires_open', { slug })"
                    :aria-label="$t('drawer.requires_open', { slug })"
                    @click="openDependency(slug)"
                  >{{ slug }}</button>
                </dd>
              </template>
            </dl>
          </div>

          <div v-if="showVaultMeta" class="ins-section">
            <h4>{{ $t("drawer.tag") }}</h4>
            <div class="rowflex ins-tags">
              <template v-if="!agentContext">
                <span
                  v-for="tag in skill.tags"
                  :key="tag"
                  class="tag-edit"
                  :style="{ '--tag-c': tagColor(tag) }"
                >
                  <button class="tag-edit-name" type="button" :data-tip="$t('drawer.click_rename_label')" @click="renameTag(tag)">{{ tag }}</button>
                  <button
                    class="tag-edit-del"
                    type="button"
                    :data-tip="$t('drawer.delete_tag')"
                    :aria-label="$t('drawer.delete_tag', { tag })"
                    @click.stop="removeTag(tag)"
                  >
                    <AppIcon name="x" :size="8" />
                  </button>
                </span>
                <button class="chip tag-add" type="button" :data-tip="$t('drawer.edit_tags_comma_separated')" @click="editTags">
                  <AppIcon name="plus" :size="10" /> {{ $t("drawer.tag") }}
                </button>
              </template>
              <template v-else>
                <span
                  v-for="tag in skill.tags"
                  :key="tag"
                  class="tag-edit tag-readonly"
                  :style="{ '--tag-c': tagColor(tag) }"
                >{{ tag }}</span>
                <span v-if="!skill.tags.length" class="muted">{{ $t("drawer.no_tags") }}</span>
              </template>
            </div>
          </div>

        </template>

        <template v-else-if="tab === 'distribution'">
          <div class="ins-section dist-section">
            <div class="dist-head">
              <div>
                <h4>{{ $t("drawer.distribution_status") }}</h4>
                <p class="dist-summary">{{ skill.agents.length ? $t("drawer.distributed_to", { count: skill.agents.length }) : $t("drawer.not_distributed") }}</p>
              </div>
              <span class="dist-orb" :class="{ on: skill.agents.length }"><AppIcon name="distribute" :size="14" /></span>
            </div>
            <div class="assign-list">
              <div v-for="a in skill.agents" :key="a" class="assign-row">
                <AgentGlyph
                  :icon="agent(a)?.icon"
                  :short="agent(a)?.short"
                  :color="agent(a)?.color || '#94a3b8'"
                  :size="20"
                />
                <span class="ar-name">{{ agent(a)?.name }}</span>
                <span class="badge success">{{ $t("drawer.links") }}</span>
                <button class="icon-btn sm" type="button" disabled :data-tip="$t('drawer.distribution_mode_is_determined_by_the_agent_directory_settings')" data-tip-side="left" :aria-label="$t('drawer.distribution_mode_is_determined_by_the_agent_directory_settings')">
                  <AppIcon name="refresh" :size="12" />
                </button>
              </div>
              <div v-if="!skill.agents.length" class="muted assign-empty">{{ $t("drawer.there_is_no_distribution_record_yet_the_skill_will_be_linked_or_") }}</div>
            </div>
            <p v-if="!inVault" class="muted dist-hint">{{ $t("drawer.market_skills_need_to_be_installed_in_the_skills_library_before_") }}</p>
          </div>
        </template>

        <template v-else-if="tab === 'md'">
          <div class="ins-section">
            <div class="fv-head">
              <h4 class="fv-title">SKILL.md</h4>
              <span class="badge" :class="editing ? 'warn' : 'outline'">{{ editing ? $t("drawer.editing") : $t("drawer.real_file") }}</span>
            </div>
            <div class="file-viewer">
              <div class="fv-toolbar">
                <button class="btn sm" type="button" :disabled="editing || contentLoading || !!contentError" @click="startEdit">
                  <AppIcon name="note" :size="12" /> {{ $t("drawer.edit") }}
                </button>
                <button class="btn sm primary" type="button" :disabled="!editing" @click="saveMd">
                  <AppIcon name="check" :size="12" /> {{ $t("drawer.save") }}
                </button>
                <button class="btn sm" type="button" :disabled="!editing" @click="editing = false">{{ $t("drawer.recall") }}</button>
                <span class="grow"></span>
                <span class="muted fv-ver">v{{ skill.version }}</span>
              </div>
              <div v-if="contentLoading" class="muted fv-hint">{{ $t("drawer.loading_the_real_skill_md") }}</div>
              <div v-else-if="contentError" class="muted fv-hint">{{ contentError }}</div>
              <textarea v-else-if="editing" v-model="draft" class="fv-editor" spellcheck="false"></textarea>
              <pre v-else class="fv-code">{{ skillMd }}</pre>
            </div>
            <div class="muted fv-hint">{{ $t("drawer.the_current_skill_md_is_written_to_snapshots_before_saving_resto") }}</div>
          </div>
        </template>

        <template v-else-if="tab === 'versions'">
          <div class="ins-section">
            <h4>{{ $t("drawer.version_history") }}</h4>
            <div v-if="!versions.length" class="ver-empty">{{ $t("drawer.version_empty") }}</div>
            <div v-else class="ver-list">
              <div v-for="v in versions" :key="v.id" class="ver-row" :class="{ open: previewId === v.id }">
                <button class="ver-main" type="button" :aria-expanded="previewId === v.id" @click="togglePreview(v)">
                  <span class="ver-no mono">{{ v.tag }}</span>
                  <span v-if="v.current" class="badge success ver-current">{{ $t("drawer.current_version") }}</span>
                  <span v-else class="ver-note">{{ v.note }}</span>
                  <span v-if="v.size" class="ver-size mono">{{ v.size }}</span>
                  <span class="ver-time mono">{{ v.time }}</span>
                  <AppIcon name="chevronDown" :size="11" class="ver-caret" :class="{ flipped: previewId === v.id }" />
                </button>
                <button class="btn sm" type="button" :disabled="v.current" @click="restoreVersion(v)">
                  {{ $t("drawer.select") }}
                </button>
                <div v-if="previewId === v.id" class="ver-preview">
                  <div v-if="previewLoading" class="ver-preview-note">{{ $t("drawer.version_preview_loading") }}</div>
                  <div v-else-if="previewFailed" class="ver-preview-note warn">{{ $t("drawer.version_preview_failed") }}</div>
                  <div v-else class="ver-preview-body" v-html="previewHtml"></div>
                </div>
              </div>
            </div>
          </div>
        </template>

        <template v-else>
          <div class="ins-section">
            <div class="note-head">
              <h4>{{ $t("drawer.note") }}</h4>
              <div v-if="!agentContext" class="note-mode-tabs">
                <button class="btn sm note-mode-btn" :class="{ active: noteMode === 'edit' }" type="button" @click="noteMode = 'edit'">
                  <AppIcon name="edit" :size="11" /> {{ $t("drawer.edit") }}
                </button>
                <button class="btn sm note-mode-btn" :class="{ active: noteMode === 'preview' }" type="button" @click="noteMode = 'preview'">
                  <AppIcon name="eye" :size="11" /> {{ $t("drawer.preview") }}
                </button>
                <button class="btn sm note-mode-btn" type="button" :disabled="savingNote" @click="saveNote">
                  <AppIcon name="check" :size="11" /> {{ $t("drawer.save") }}
                </button>
              </div>
              <span v-else class="badge outline">{{ $t("drawer.read_only") }}</span>
            </div>

            <template v-if="!agentContext && noteMode === 'edit'">
              <textarea
                v-model="note"
                class="fv-editor note-editor"
                spellcheck="false"
                :placeholder="$t('drawer.no_comments_yet_supports_writing_html_directly_such_as_b_key_poi')"
              ></textarea>
            </template>

            <template v-else>
              <!-- 备注按原始 HTML 渲染；编辑区仍保留用户输入的原文。 -->
              <!-- eslint-disable-next-line vue/no-v-html -->
              <div v-if="note.trim()" class="note-preview" v-html="safeNote"></div>
              <div v-else class="muted note-empty">{{ $t("drawer.no_remarks") }}</div>
            </template>
          </div>
        </template>
      </div>
    </aside>
  </template>
</template>

<style scoped src="./SkillDrawer.css"></style>
