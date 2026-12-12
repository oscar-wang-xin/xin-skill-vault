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

import { skillName, sourceLabel, updatedLabel } from "@/lib/skill-view";
import type { Skill } from "@/lib/types";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { renderMarkdown } from "@/lib/markdown";
import { getSkillVersionContent, openExternalURL, type SkillVersion } from "@/services/vault";
import { TAG_PALETTE } from "@/lib/tags";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

const ui = useUiStore();
const vault = useVault();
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
  const ok = await openExternalURL(sourceURL.value);
  if (!ok) ui.toast(t("drawer.unable_to_open_the_source_address_please_check_the_system_browse"), "warn");
};

const checkSkillUpdate = async () => {
  const s = skill.value;
  if (!s || checkingSkillUpdate.value || updatingSkill.value) return;
  checkingSkillUpdate.value = true;
  skillUpdate.value = null;
  try {
    const found = (await loadMarketUpdates([s], true)).find(
      (entry) => entry.skill.id === s.id || entry.skill.slug === s.slug,
    );
    if (!found) {
      ui.toast(t("drawer.already_up_to_date_or_this_skill_has_no_enabled_market_source"), "info");
      return;
    }
    skillUpdate.value = found;
    s.latest = found.item.version;
    ui.toast(t("drawer.new_version", { version: found.item.version }), "info");
  } finally {
    checkingSkillUpdate.value = false;
  }
};

const applySkillUpdate = async () => {
  const entry = skillUpdate.value;
  const s = skill.value;
  if (!entry || !s || updatingSkill.value) return;
  updatingSkill.value = true;
  const ok = await vault.updateMarketItem(entry.item);
  updatingSkill.value = false;
  if (!ok) {
    ui.toast(t("drawer.update_failed_market_source_unavailable_or_installation_package_"), "warn");
    return;
  }
  if (entry.item.version && entry.item.version !== "—") s.version = entry.item.version;
  s.latest = undefined;
  s.updated = t("drawer.just");
  s.updatedAt = 0;
  skillUpdate.value = null;
  ui.toast(t("drawer.updated_to", { version: s.version }), "ok");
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

      <div class="tabs ins-tabs" role="tablist" :aria-label="$t('drawer.skill_details_partition')">
        <button class="tab" :class="{ active: tab === 'overview' }" type="button" role="tab" :aria-selected="tab === 'overview'" @click="tab = 'overview'">
          <AppIcon name="overview" :size="11" /> {{ $t("drawer.overview") }}
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'distribution' }" type="button" role="tab" :aria-selected="tab === 'distribution'" @click="tab = 'distribution'">
          <AppIcon name="distribute" :size="11" /> {{ $t("drawer.distribution_status") }}
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'md' }" type="button" role="tab" :aria-selected="tab === 'md'" @click="tab = 'md'">
          <AppIcon name="file" :size="11" /> SKILL.md
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'versions' }" type="button" role="tab" :aria-selected="tab === 'versions'" @click="tab = 'versions'">
          <AppIcon name="clock" :size="11" /> {{ $t("drawer.version") }}
        </button>
        <button v-if="showVaultMeta" class="tab note-tab" :class="{ active: tab === 'notes' }" type="button" role="tab" :aria-selected="tab === 'notes'" @click="tab = 'notes'">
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
                  <span class="badge warn version-latest">v{{ skillUpdate.item.version }}</span>
                  <button
                    class="btn sm primary version-update"
                    type="button"
                    :disabled="updatingSkill"
                    :data-tip="$t('drawer.download_and_update_the_skill')"
                    @click="applySkillUpdate"
                  >
                    <AppIcon name="download" :size="11" /> {{ updatingSkill ? $t("drawer.updating") : $t("drawer.update_now") }}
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
                    :data-tip="skill.missingRequires?.includes(slug) ? $t('drawer.requires_missing_open') : $t('drawer.requires_open')"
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

<style scoped>
/* ── 抽屉头：简介与徽标行 ────────────────────────────── */
.ins-desc {
  font-size: 11.5px;
  color: var(--text-3);
  margin-top: 10px;
  line-height: 1.55;
  max-height: 200px;
  overflow-y: auto;
  padding: 8px 10px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: color-mix(in oklab, var(--panel-2) 82%, transparent);
  scrollbar-width: thin;
  cursor: help;
}

.ins-badges {
  margin-top: 9px;
  flex-wrap: wrap;
}

/* ── 页签：胶囊轨道 ─────────────────────────────────── */
.ins-tabs.tabs {
  display: flex;
  flex: none;
  gap: 2px;
  margin: 8px 10px 0;
  padding: 3px !important;
  overflow-x: auto;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: var(--panel-3);
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, .05);
  scrollbar-width: none;
}

.ins-tabs.tabs::-webkit-scrollbar {
  display: none;
}

/* ── 标签行 ──────────────────────────────────────────── */
.ins-tags {
  flex-wrap: wrap;
  gap: 7px;
}

.tag-edit {
  position: relative;
  display: inline-flex;
  align-items: center;
  height: 20px;
  padding: 0 7px;
  border: 1px solid color-mix(in oklab, var(--tag-c) 26%, var(--border-soft));
  border-radius: 5px;
  background: color-mix(in oklab, var(--tag-c) 11%, var(--panel));
  color: color-mix(in oklab, var(--tag-c) 72%, #111);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
}

.tag-readonly {
  cursor: default;
}

.tag-edit-name {
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
}

.tag-edit-name:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.tag-edit-del {
  position: absolute;
  top: -5px;
  right: -5px;
  width: 14px;
  height: 14px;
  display: grid;
  place-items: center;
  padding: 0;
  border: 1px solid var(--border-soft);
  border-radius: 50%;
  background: var(--panel);
  color: var(--text-3);
  opacity: .95;
  box-shadow: 0 1px 3px rgba(16, 18, 22, .12);
  cursor: pointer;
  transition: color var(--dur) var(--ease), border-color var(--dur) var(--ease), opacity var(--dur) var(--ease);
}

.tag-edit-del:hover {
  color: var(--danger);
  border-color: color-mix(in oklab, var(--danger) 35%, var(--border));
  opacity: 1;
}

.tag-add {
  height: 20px;
  font-size: 10.5px;
}

.assign-empty {
  font-size: 11.5px;
  padding: 2px 0;
}

/* ── SKILL.md / 备注页 ───────────────────────────────── */
.fv-title {
  margin: 0;
}

.fv-ver {
  font-size: 10px;
}

.fv-hint {
  font-size: 10px;
  margin-top: 6px;
}

.note-editor {
  min-height: 180px;
  margin-top: 8px;
}

.note-preview {
  max-height: 240px;
  overflow: auto;
  margin-bottom: 8px;
  padding: 10px 11px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--panel-2);
  color: var(--text-2);
  font-size: 12px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
}

.note-preview :deep(h1),
.note-preview :deep(h2),
.note-preview :deep(h3) {
  margin: .55em 0 .3em;
  font-size: 1.1em;
  color: var(--text);
}

.note-preview :deep(a) {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
}

.note-preview :deep(img) {
  max-width: 100%;
}

.note-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}

.note-head h4 {
  margin-bottom: 0;
}

.note-mode-tabs {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 4px;
  flex: none;
}

.note-mode-btn {
  height: 23px;
  padding: 0 7px;
  gap: 4px;
  border-radius: 6px;
  font-size: 10px;
  color: var(--text-3);
}

.note-mode-btn.active {
  color: var(--accent);
  border-color: color-mix(in oklab, var(--accent) 24%, var(--border-soft));
  background: var(--accent-soft);
}

.note-empty {
  padding: 14px 12px;
  border: 1px dashed var(--border-soft);
  border-radius: 8px;
  background: var(--panel-2);
  font-size: 11.5px;
  text-align: center;
}

.kv dd.requires-cell {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
  white-space: normal;
}

/* 依赖可点：在库切抽屉，不在库按名称搜技能库。 */
.requires-chip {
  cursor: pointer;
  font-family: var(--mono);
  font-size: 10.5px;
}

.requires-chip:hover {
  border-color: var(--accent);
  color: var(--accent);
}

/* ── 信息行：来源地址与版本更新 ─────────────────────── */
.kv dd.source-url-cell,
.kv dd.version-cell {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
  min-width: 0;
  overflow: visible;
  text-overflow: clip;
  white-space: normal;
}

.source-url {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
  min-width: 0;
  padding: 0;
  border: 0;
  background: none;
  color: var(--accent);
  font: inherit;
  font-family: var(--mono);
  font-size: 10px;
  text-align: left;
  cursor: pointer;
}

.source-url span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.source-url:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}

.version-number {
  font-size: 11px;
  color: var(--text-2);
}

.version-check,
.version-update {
  height: 22px;
  padding: 0 6px;
  gap: 3px;
  border-radius: 5px;
  font-size: 9.5px;
}

.version-latest {
  height: 18px;
  padding: 0 5px;
  font-size: 9px;
}

.ver-empty {
  padding: 18px 10px;
  border: 1px dashed var(--border-soft);
  border-radius: 8px;
  font-size: 11.5px;
  color: var(--text-4);
  text-align: center;
}

/* 一行是「可点的主体 + 选择按钮」，展开的预览另起一行占满。 */
.ver-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 6px;
  padding: 6px 8px;
  border-bottom: 1px solid var(--border-soft);
}

.ver-row.open {
  background: var(--panel-2);
}

.ver-main {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  padding: 0;
  text-align: left;
}

.ver-main:hover .ver-no {
  color: var(--accent);
}

.ver-size {
  font-size: 10px;
  color: var(--text-4);
}

.ver-caret {
  color: var(--text-4);
  transition: transform 140ms ease;
}

.ver-caret.flipped {
  transform: rotate(180deg);
}

.ver-preview {
  grid-column: 1 / -1;
  margin-top: 4px;
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--panel);
  border: 1px solid var(--border-soft);
  max-height: 260px;
  overflow: auto;
}

.ver-preview-note {
  font-size: 11px;
  color: var(--text-4);
}

.ver-preview-note.warn {
  color: var(--warning);
}

.ver-preview-body {
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--text-2);
}

.ver-preview-body :deep(h1),
.ver-preview-body :deep(h2),
.ver-preview-body :deep(h3) {
  font-size: 12.5px;
  margin: 8px 0 4px;
}

.ver-preview-body :deep(pre) {
  overflow: auto;
  padding: 6px 8px;
  border-radius: 6px;
  background: var(--panel-3);
}

.ver-list {
  display: grid;
  gap: 6px;
}
.ver-row {
  display: grid;
  grid-template-columns: 46px minmax(0, 1fr) auto auto;
  gap: 10px;
  align-items: center;
  padding: 7px 9px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--panel-2);
}
.ver-no {
  font-size: 11px;
  color: var(--text);
}
.ver-note {
  font-size: 11.5px;
  color: var(--text-2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ver-current {
  justify-self: start;
  height: 18px;
  padding: 0 6px;
  font-size: 9px;
}

.ver-time {
  font-size: 10px;
  color: var(--text-4);
}

/* ── 现代立体化：抽屉、头部、页签与内容卡片 ───────────── */
.inspector {
  width: min(440px, calc(100vw - var(--sidebar-w)));
  border-left-color: color-mix(in oklab, var(--border) 62%, transparent);
  background:
    radial-gradient(520px 260px at 108% -8%, color-mix(in oklab, var(--accent) 10%, transparent), transparent 68%),
    radial-gradient(420px 300px at -12% 112%, color-mix(in oklab, var(--accent) 6%, transparent), transparent 70%),
    var(--panel);
  box-shadow:
    -24px 0 70px rgba(16, 18, 22, .20),
    -6px 0 18px rgba(16, 18, 22, .06);
  backdrop-filter: blur(18px) saturate(1.12);
}


.ins-collapse {
  position: absolute;
  left: 0;
  top: 50%;
  z-index: 5;
  width: 22px;
  height: 64px;
  padding: 0;
  display: grid;
  place-items: center;
  transform: translate(-100%, -50%);
  border: 1px solid color-mix(in oklab, var(--accent) 24%, var(--border-soft));
  border-right: 0;
  border-radius: 9px 0 0 9px;
  background: linear-gradient(180deg,
    color-mix(in oklab, var(--panel) 78%, #fff),
    color-mix(in oklab, var(--panel-2) 76%, var(--accent-soft)));
  color: var(--accent);
  box-shadow:
    -4px 0 16px -8px rgba(16, 18, 22, .48),
    inset 0 1px 0 rgba(255, 255, 255, .95);
  cursor: pointer;
  transition: width var(--dur) var(--ease), color var(--dur) var(--ease), background var(--dur) var(--ease);
}

.ins-collapse:hover:not(:disabled) {
  width: 26px;
  color: color-mix(in oklab, var(--accent) 82%, #111);
  background: var(--panel);
}

.ins-collapse:disabled {
  opacity: .55;
  cursor: default;
}

.ins-head {
  padding: 12px 16px 14px;
  background: linear-gradient(180deg,
    color-mix(in oklab, var(--panel) 76%, #fff),
    color-mix(in oklab, var(--panel-2) 88%, transparent));
  border-bottom-color: color-mix(in oklab, var(--border) 58%, transparent);
}

.ins-nav {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  margin-bottom: 10px;
}

.ins-nav-btn {
  height: 26px;
  padding: 0 8px;
  gap: 3px;
  font-size: 10.5px;
  background: color-mix(in oklab, var(--panel-2) 78%, #fff);
  box-shadow: 0 2px 6px rgba(16, 18, 22, .06), inset 0 1px 0 rgba(255, 255, 255, .8);
}

.ins-nav-btn:last-child {
  margin-left: auto;
}

.ins-position {
  margin: 0 auto;
  font-family: var(--mono);
  font-size: 9.5px;
  color: var(--text-4);
  letter-spacing: .02em;
}

.ins-title-row {
  align-items: center;
  gap: 10px;
}

.ins-ico {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  font-size: 18px;
  border-color: color-mix(in oklab, var(--border) 70%, #fff);
  background: linear-gradient(145deg,
    color-mix(in oklab, var(--panel-3) 62%, #fff),
    color-mix(in oklab, var(--panel-2) 86%, #e7ebf0));
  box-shadow:
    0 5px 12px -5px rgba(16, 18, 22, .28),
    inset 0 1px 0 rgba(255, 255, 255, .95);
}

.ins-title h2 {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 15px;
  font-weight: 680;
  letter-spacing: -.015em;
}

.ins-folder {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ins-name-tag {
  display: inline-flex;
  align-items: center;
  flex: none;
  max-width: 48%;
  height: 18px;
  padding: 0 6px;
  border: 1px solid var(--border-soft);
  border-radius: 5px;
  background: var(--panel-3);
  color: var(--text-3);
  font-family: var(--mono);
  font-size: 9.5px;
  font-weight: 400;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ins-title .slug {
  margin-top: 2px;
  font-size: 10px;
  color: var(--text-4);
}

.ins-badges {
  gap: 5px;
  margin-top: 10px;
}

.ins-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
  margin-left: auto;
}

.ins-dist-btn {
  height: 27px;
  padding: 0 9px;
  gap: 4px;
  border-radius: 7px;
  font-size: 10.5px;
  font-weight: 650;
  letter-spacing: .01em;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, .18),
    0 4px 12px -7px color-mix(in oklab, var(--accent) 65%, transparent);
}

.ins-switch {
  position: relative;
  width: 34px;
  height: 20px;
  flex: none;
  padding: 0;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: var(--panel-3);
  cursor: pointer;
  transition: background var(--dur) var(--ease), border-color var(--dur) var(--ease);
}

.ins-switch-knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(16, 18, 22, .25);
  transition: transform var(--dur) var(--ease);
}

.ins-switch.on {
  border-color: color-mix(in oklab, var(--accent) 60%, var(--border));
  background: var(--accent);
}

.ins-switch.on .ins-switch-knob {
  transform: translateX(14px);
}

.ins-switch:disabled {
  opacity: .55;
  cursor: default;
}

.ins-tabs .tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  flex: 1 1 auto;
  min-width: 0;
  height: 28px;
  margin: 0;
  padding: 0 5px;
  border: 1px solid transparent;
  border-radius: 12px;
  font-size: 11px;
  font-weight: 500;
  white-space: nowrap;
  transition: background var(--dur) var(--ease), color var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
}

.ins-tabs .tab svg {
  opacity: .62;
  flex: none;
}

.ins-tabs .tab:hover:not(.active) {
  color: var(--text-2);
  background: color-mix(in oklab, var(--panel) 58%, transparent);
}

.ins-tabs .tab.active {
  color: var(--text);
  border-color: var(--border-soft);
  border-bottom-color: var(--border-soft);
  border-radius: 12px;
  background: linear-gradient(180deg, color-mix(in oklab, var(--panel) 88%, #fff), var(--panel));
  box-shadow:
    0 2px 5px -3px rgba(16, 18, 22, .35),
    inset 0 1px 0 rgba(255, 255, 255, .95);
}

.ins-tabs .tab.active svg {
  opacity: 1;
  color: var(--accent);
}

.note-tab {
  position: relative;
}

.tab-dot {
  position: absolute;
  top: 5px;
  right: 4px;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 2px var(--panel);
}

.ins-body {
  padding: 14px 16px 24px;
  background: radial-gradient(520px 280px at 100% 0, color-mix(in oklab, var(--accent) 4%, transparent), transparent 72%);
}

.ins-body > .ins-section {
  margin-bottom: 10px;
  padding: 12px;
  border: 1px solid color-mix(in oklab, var(--border) 74%, transparent);
  border-radius: 11px;
  background: linear-gradient(155deg,
    color-mix(in oklab, var(--panel) 88%, #fff),
    color-mix(in oklab, var(--panel-2) 82%, transparent));
  box-shadow:
    0 5px 16px -12px rgba(16, 18, 22, .5),
    inset 0 1px 0 rgba(255, 255, 255, .7);
  transition: border-color var(--dur) var(--ease), transform var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
}

.ins-body > .ins-section:hover {
  border-color: color-mix(in oklab, var(--accent) 22%, var(--border));
  transform: translateY(-1px);
  box-shadow:
    0 8px 22px -14px rgba(16, 18, 22, .55),
    inset 0 1px 0 rgba(255, 255, 255, .8);
}

.ins-section h4 {
  position: relative;
  padding-left: 9px;
  margin-bottom: 9px;
}

.ins-section h4::before {
  content: "";
  position: absolute;
  left: 0;
  top: 1px;
  bottom: 1px;
  width: 2px;
  border-radius: 2px;
  background: var(--accent);
  opacity: .75;
}

.dist-section {
  background:
    radial-gradient(280px 140px at 100% 0, color-mix(in oklab, var(--accent) 10%, transparent), transparent 72%),
    linear-gradient(155deg, color-mix(in oklab, var(--panel) 90%, #fff), var(--panel-2));
}

.dist-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dist-head h4 {
  margin-bottom: 3px;
}

.dist-summary {
  margin: 0;
  font-size: 10.5px;
  color: var(--text-3);
}

.dist-orb {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  flex: none;
  border-radius: 10px;
  color: var(--text-3);
  background: var(--panel-3);
  border: 1px solid var(--border-soft);
}

.dist-orb.on {
  color: var(--accent);
  background: var(--accent-soft-strong);
  box-shadow: 0 0 0 4px color-mix(in oklab, var(--accent) 7%, transparent);
  animation: distPulse 2.4s ease-in-out infinite;
}

@keyframes distPulse {
  0%, 100% { box-shadow: 0 0 0 4px color-mix(in oklab, var(--accent) 7%, transparent); }
  50% { box-shadow: 0 0 0 8px color-mix(in oklab, var(--accent) 3%, transparent); }
}

.assign-list {
  gap: 4px;
  margin-top: 9px;
}

.assign-row {
  height: 34px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: 7px;
  background: color-mix(in oklab, var(--panel-2) 70%, transparent);
  transition: background var(--dur) var(--ease), transform var(--dur) var(--ease), border-color var(--dur) var(--ease);
}

.assign-row:hover {
  background: var(--panel);
  border-color: var(--border-soft);
  transform: translateX(2px);
}

.ver-row {
  transition: background var(--dur) var(--ease), border-color var(--dur) var(--ease), transform var(--dur) var(--ease);
}

.ver-row:hover {
  background: var(--panel);
  border-color: var(--border);
  transform: translateX(2px);
}

@media (max-width: 560px) {
  .ins-title h2 {
    font-size: 14px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .dist-orb.on {
    animation: none;
    transition: none;
  }
  .ins-body > .ins-section:hover,
  .assign-row:hover,
  .ver-row:hover {
    transform: none;
  }
}
</style>
