<script setup lang="ts">
/**
 * 技能详情抽屉：概览 / 分发状态 / SKILL.md / 版本 / 备注五段式。
 */
import { computed, ref, watch } from "vue";
import DOMPurify from "dompurify";
import { confirmAction } from "@/lib/confirm";
import { promptAction } from "@/lib/prompt";

import { useFocusTrap } from "@/composables/useFocusTrap";

import type { Skill } from "@/lib/types";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import { openExternalURL, type SkillVersion } from "@/services/vault";
import { TAG_PALETTE } from "@/lib/tags";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

const ui = useUiStore();
const vault = useVault();
const skill = computed<Skill | null>(() => ui.drawerSkill);
const agentContext = computed(() => ui.drawerAgent);
/** Agent 详情中只有指向技能库的链接才展示技能库标签和备注。 */
const showVaultMeta = computed(() => !agentContext.value || !!skill.value?.vaultLinked);

const folderName = (s: Skill) => s.slug || s.name;
const skillName = (s: Skill) => s.name || s.slug;
const showSkillNameTag = (s: Skill) => !!s.name && s.name !== folderName(s);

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
    contentError.value = "无法读取真实 SKILL.md，请确认技能仍存在于技能库。";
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
const versions = computed(() => {
  const s = skill.value;
  if (!s) return [];
  const rows = versionsSource.value.map((v) => ({
    id: v.id,
    tag: v.createdAt.slice(11, 19),
    time: v.createdAt.slice(0, 10),
    note: "保存前快照",
    hash: String(v.sizeBytes) + " B",
    current: false,
  }));
  rows.unshift({
    id: "",
    tag: s.version,
    time: s.updated,
    note: "当前版本",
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
    if (!next && !(await confirmAction(`禁用会把这个技能移到 ${agentContext.value.name} 自己的 .disabled/ 目录，只影响当前 Agent。继续？`, {
      title: "禁用 Agent 技能",
      confirmText: "禁用",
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
    ui.toast(ok ? (next ? `已在 ${agentContext.value.name} 启用` : `已在 ${agentContext.value.name} 禁用`) : "保存 Agent 技能状态失败", ok ? "ok" : "warn");
    return;
  }
  if (s.enabled && !(await confirmAction("停用会解除该技能在 Agent / 项目中的分发，并移动到 .disabled/。继续？", {
    title: "停用技能",
    confirmText: "停用",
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
  ui.toast(ok ? (next ? "已启用" : "已禁用") : "保存启用状态失败", ok ? "ok" : "warn");
};

const requestClose = () => {
  ui.closeSkill();
};

const openSource = async () => {
  if (!sourceURL.value) return;
  const ok = await openExternalURL(sourceURL.value);
  if (!ok) ui.toast("无法打开来源地址，请检查系统浏览器", "warn");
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
      ui.toast("已是最新版本，或该技能没有启用的市场源", "info");
      return;
    }
    skillUpdate.value = found;
    s.latest = found.item.version;
    ui.toast(`发现新版本 v${found.item.version}`, "info");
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
    ui.toast("更新失败：市场源不可用或安装包无法读取", "warn");
    return;
  }
  if (entry.item.version && entry.item.version !== "—") s.version = entry.item.version;
  s.latest = undefined;
  s.updated = "刚刚";
  s.updatedAt = 0;
  skillUpdate.value = null;
  ui.toast(`已更新到 v${s.version}`, "ok");
};

const persistTags = async (next: string[], successMessage: string) => {
  const s = skill.value;
  if (!s) return false;
  const ok = await vault.saveSkillTags(s.id, next);
  if (ok) {
    s.tags = next;
    ui.toast(successMessage, "ok");
  } else {
    ui.toast("标签保存失败：检查数量、长度或后端状态", "warn");
  }
  return ok;
};

const renameTag = async (name: string) => {
  const s = skill.value;
  if (!s) return;
  const raw = await promptAction({
    title: "重命名标签",
    message: `修改「${name}」的名称`,
    label: "标签名称",
    value: name,
    placeholder: "例如 design",
    maxLength: 40,
  });
  if (raw === null) return;
  const nextName = raw.trim();
  if (!nextName || nextName === name) return;
  if (s.tags.some((item) => item !== name && item === nextName)) {
    ui.toast(`标签「${nextName}」已存在`, "warn");
    return;
  }
  const next = s.tags.map((item) => (item === name ? nextName : item));
  await persistTags(next, `标签已重命名为「${nextName}」`);
};

const removeTag = async (name: string) => {
  const s = skill.value;
  if (!s) return;
  if (!(await confirmAction(`删除标签「${name}」？`, {
    title: "删除标签",
    confirmText: "删除",
    tone: "danger",
  }))) return;
  await persistTags(s.tags.filter((item) => item !== name), `已删除标签「${name}」`);
};

const editTags = async () => {
  const s = skill.value;
  if (!s) return;
  const raw = await promptAction({
    title: "编辑标签",
    message: "多个标签用逗号分隔，最多 20 个",
    label: "标签",
    value: s.tags.join(", "),
    placeholder: "design, frontend",
    maxLength: 200,
  });
  if (raw === null) return;
  const tags = [...new Set(raw.split(/[,，]/).map((t) => t.trim()).filter(Boolean))].slice(0, 20);
  await persistTags(tags, "标签已保存");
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
    ui.toast("保存失败：后端不可用或 frontmatter 不合法", "warn");
    return;
  }
  content.value = result.content;
  s.version = result.version;
  editing.value = false;
  await loadVersions(loadSeq);
  ui.toast("已保存；旧版本已进入快照", "ok");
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
    ui.toast("备注保存失败，请稍后重试", "warn");
    return;
  }
  // 后端保留原始文本；徽标只反映已保存内容，草稿不会提前改变状态。
  savedNote.value = body;
  s.note = body.trim().length > 0;
  noteLoaded.value = true;
  ui.toast(successMessage, "ok");
};

const saveNote = () => persistNote(note.value, "备注已保存");

const restoreVersion = async (version: { id: string; current: boolean }) => {
  if (version.current || !version.id || !skill.value) return;
  const result = await vault.restoreSkillVersion({ skillId: skill.value.id, versionId: version.id });
  if (!result) {
    ui.toast("选用版本失败，请查看日志", "warn");
    return;
  }
  content.value = result.content;
  if (result.version) skill.value.version = result.version;
  await loadVersions(loadSeq);
  ui.toast("已选用该版本", "ok");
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
      aria-label="技能详情"
      tabindex="-1"
    >
      <button
        class="ins-collapse"
        type="button"
        data-tip="收起详情面板"
        data-tip-side="left"
        aria-label="收起详情面板"
        @click="requestClose"
      >
        <AppIcon name="chevronRight" :size="12" />
      </button>
      <div class="ins-head">
        <div class="ins-nav">
          <button class="btn sm ins-nav-btn" type="button" :disabled="!prevSkill" data-tip="上一个技能" @click="goSibling(-1)">
            <AppIcon name="chevronLeft" :size="12" /> 上一个
          </button>
          <span class="ins-position">{{ currentIndex >= 0 ? currentIndex + 1 : "—" }} / {{ siblings.length || "—" }}</span>
          <button class="btn sm ins-nav-btn" type="button" :disabled="!nextSkill" data-tip="下一个技能" @click="goSibling(1)">
            下一个 <AppIcon name="chevronRight" :size="12" />
          </button>
        </div>
        <div class="ins-title-row">
          <div class="ins-ico">{{ skill.icon }}</div>
          <div class="ins-title">
            <h2>
              <span class="ins-folder">{{ folderName(skill) }}</span>
              <span
                v-if="showSkillNameTag(skill)"
                class="ins-name-tag"
                :data-tip="`SKILL.md 名称：${skillName(skill)}`"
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
          <span v-if="skill.sourceLabel !== '本地'" :class="sourceBadgeClass">{{ skill.sourceLabel }}</span>
          <span class="badge dot" :class="skill.enabled ? 'success' : ''">{{ skill.enabled ? "启用中" : "已禁用" }}</span>
          <button
            class="ins-switch"
            :class="{ on: skill.enabled }"
            type="button"
            role="switch"
            :aria-checked="skill.enabled"
            :disabled="toggling"
            :data-tip="toggling ? '正在保存启用状态' : skill.enabled ? '禁用技能' : '启用技能'"
            :aria-label="toggling ? '正在保存启用状态' : skill.enabled ? '禁用技能' : '启用技能'"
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
              :data-tip="!inVault ? '先安装到技能库，再分发' : skill.enabled ? '选择 Agent 或项目作为分发目标' : '技能已禁用，先启用再分发'"
              @click="inVault && skill.enabled && ui.openDistribute([skill])"
            >
              <AppIcon name="distribute" :size="12" /> 分发
            </button>
          </div>
        </div>
      </div>

      <div class="tabs ins-tabs" role="tablist" aria-label="技能详情分区">
        <button class="tab" :class="{ active: tab === 'overview' }" type="button" role="tab" :aria-selected="tab === 'overview'" @click="tab = 'overview'">
          <AppIcon name="overview" :size="11" /> 概览
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'distribution' }" type="button" role="tab" :aria-selected="tab === 'distribution'" @click="tab = 'distribution'">
          <AppIcon name="distribute" :size="11" /> 分发状态
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'md' }" type="button" role="tab" :aria-selected="tab === 'md'" @click="tab = 'md'">
          <AppIcon name="file" :size="11" /> SKILL.md
        </button>
        <button v-if="!agentContext" class="tab" :class="{ active: tab === 'versions' }" type="button" role="tab" :aria-selected="tab === 'versions'" @click="tab = 'versions'">
          <AppIcon name="clock" :size="11" /> 版本
        </button>
        <button v-if="showVaultMeta" class="tab note-tab" :class="{ active: tab === 'notes' }" type="button" role="tab" :aria-selected="tab === 'notes'" @click="tab = 'notes'">
          <AppIcon name="note" :size="11" /> 备注
          <span v-if="hasNote" class="tab-dot" data-tip="有备注" aria-label="有备注"></span>
        </button>
      </div>

      <div class="ins-body">
        <template v-if="tab === 'overview'">
          <div class="ins-section">
            <h4>信息</h4>
            <dl class="kv">
              <dt>来源</dt><dd>{{ skill.sourceLabel }}<template v-if="skill.author"> · {{ skill.author }}</template></dd>
              <dt>来源地址</dt>
              <dd class="source-url-cell">
                <button
                  v-if="sourceURL"
                  class="source-url"
                  type="button"
                  :data-tip="sourceURL"
                  data-tip-side="left"
                  :aria-label="`打开来源地址：${sourceURL}`"
                  @click="openSource"
                >
                  <span>{{ sourceURL }}</span><AppIcon name="external" :size="10" />
                </button>
              </dd>
              <dt>版本</dt>
              <dd class="version-cell">
                <span class="version-number mono">{{ skill.version }}</span>
                <button
                  v-if="!agentContext"
                  class="btn sm version-check"
                  type="button"
                  :disabled="!inVault || checkingSkillUpdate || updatingSkill"
                  :data-tip="inVault ? '从已启用的市场源检查该技能的新版本' : '先安装到技能库，再检查更新'"
                  @click="checkSkillUpdate"
                >
                  <AppIcon name="refresh" :size="11" /> {{ checkingSkillUpdate ? "检查中…" : "检查更新" }}
                </button>
                <template v-if="skillUpdate">
                  <span class="badge warn version-latest">v{{ skillUpdate.item.version }}</span>
                  <button
                    class="btn sm primary version-update"
                    type="button"
                    :disabled="updatingSkill"
                    data-tip="下载并更新该技能"
                    @click="applySkillUpdate"
                  >
                    <AppIcon name="download" :size="11" /> {{ updatingSkill ? "更新中…" : "立即更新" }}
                  </button>
                </template>
              </dd>
              <dt>许可证</dt><dd>{{ skill.license }}</dd>
              <dt>体积</dt><dd>{{ skill.size }} · {{ skill.files }} 个文件</dd>
              <dt>最近更新</dt><dd>{{ skill.updated }}</dd>
              <dt>分组</dt><dd>{{ skill.group }}</dd>
            </dl>
          </div>

          <div v-if="showVaultMeta" class="ins-section">
            <h4>标签</h4>
            <div class="rowflex ins-tags">
              <template v-if="!agentContext">
                <span
                  v-for="t in skill.tags"
                  :key="t"
                  class="tag-edit"
                  :style="{ '--tag-c': tagColor(t) }"
                >
                  <button class="tag-edit-name" type="button" data-tip="点击重命名标签" @click="renameTag(t)">{{ t }}</button>
                  <button
                    class="tag-edit-del"
                    type="button"
                    data-tip="删除标签"
                    :aria-label="`删除标签 ${t}`"
                    @click.stop="removeTag(t)"
                  >
                    <AppIcon name="x" :size="8" />
                  </button>
                </span>
                <button class="chip tag-add" type="button" data-tip="编辑标签（逗号分隔）" @click="editTags">
                  <AppIcon name="plus" :size="10" /> 标签
                </button>
              </template>
              <template v-else>
                <span
                  v-for="t in skill.tags"
                  :key="t"
                  class="tag-edit tag-readonly"
                  :style="{ '--tag-c': tagColor(t) }"
                >{{ t }}</span>
                <span v-if="!skill.tags.length" class="muted">没有标签</span>
              </template>
            </div>
          </div>

        </template>

        <template v-else-if="tab === 'distribution'">
          <div class="ins-section dist-section">
            <div class="dist-head">
              <div>
                <h4>分发状态</h4>
                <p class="dist-summary">{{ skill.agents.length ? `已分发到 ${skill.agents.length} 个 Agent` : "尚未分发到任何 Agent" }}</p>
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
                <span class="badge success">链接</span>
                <button class="icon-btn sm" type="button" disabled data-tip="分发模式由 Agent 目录设置决定" data-tip-side="left" aria-label="分发模式由 Agent 目录设置决定">
                  <AppIcon name="refresh" :size="12" />
                </button>
              </div>
              <div v-if="!skill.agents.length" class="muted assign-empty">尚无分发记录；选择目标后会把技能链接或复制过去。</div>
            </div>
            <p v-if="!inVault" class="muted dist-hint">市场技能需先「安装到技能库」，再分发。</p>
          </div>
        </template>

        <template v-else-if="tab === 'md'">
          <div class="ins-section">
            <div class="fv-head">
              <h4 class="fv-title">SKILL.md</h4>
              <span class="badge" :class="editing ? 'warn' : 'outline'">{{ editing ? "编辑中" : "真实文件" }}</span>
            </div>
            <div class="file-viewer">
              <div class="fv-toolbar">
                <button class="btn sm" type="button" :disabled="editing || contentLoading || !!contentError" @click="startEdit">
                  <AppIcon name="note" :size="12" /> 编辑
                </button>
                <button class="btn sm primary" type="button" :disabled="!editing" @click="saveMd">
                  <AppIcon name="check" :size="12" /> 保存
                </button>
                <button class="btn sm" type="button" :disabled="!editing" @click="editing = false">撤回</button>
                <span class="grow"></span>
                <span class="muted fv-ver">v{{ skill.version }}</span>
              </div>
              <div v-if="contentLoading" class="muted fv-hint">正在读取真实 SKILL.md…</div>
              <div v-else-if="contentError" class="muted fv-hint">{{ contentError }}</div>
              <textarea v-else-if="editing" v-model="draft" class="fv-editor" spellcheck="false"></textarea>
              <pre v-else class="fv-code">{{ skillMd }}</pre>
            </div>
            <div class="muted fv-hint">保存前会把当前 SKILL.md 写入 snapshots，可在「版本」页恢复。</div>
          </div>
        </template>

        <template v-else-if="tab === 'versions'">
          <div class="ins-section">
            <h4>版本历史</h4>
            <div class="ver-list">
              <div v-for="v in versions" :key="v.tag + v.hash" class="ver-row">
                <span class="ver-no mono">{{ v.tag }}</span>
                <span v-if="v.current" class="badge success ver-current">当前版本</span>
                <span v-else class="ver-note">{{ v.note }}</span>
                <span class="ver-time mono">{{ v.time }}</span>
                <button class="btn sm" type="button" :disabled="v.current" @click="restoreVersion(v)">
                  选用
                </button>
              </div>
            </div>
          </div>
        </template>

        <template v-else>
          <div class="ins-section">
            <div class="note-head">
              <h4>备注</h4>
              <div v-if="!agentContext" class="note-mode-tabs">
                <button class="btn sm note-mode-btn" :class="{ active: noteMode === 'edit' }" type="button" @click="noteMode = 'edit'">
                  <AppIcon name="edit" :size="11" /> 编辑
                </button>
                <button class="btn sm note-mode-btn" :class="{ active: noteMode === 'preview' }" type="button" @click="noteMode = 'preview'">
                  <AppIcon name="eye" :size="11" /> 预览
                </button>
                <button class="btn sm note-mode-btn" type="button" :disabled="savingNote" @click="saveNote">
                  <AppIcon name="check" :size="11" /> 保存
                </button>
              </div>
              <span v-else class="badge outline">只读</span>
            </div>

            <template v-if="!agentContext && noteMode === 'edit'">
              <textarea
                v-model="note"
                class="fv-editor note-editor"
                spellcheck="false"
                placeholder="（还没有备注）&#10;&#10;支持直接写 HTML，例如 &lt;b&gt;重点&lt;/b&gt;。"
              ></textarea>
            </template>

            <template v-else>
              <!-- 备注按原始 HTML 渲染；编辑区仍保留用户输入的原文。 -->
              <!-- eslint-disable-next-line vue/no-v-html -->
              <div v-if="note.trim()" class="note-preview" v-html="safeNote"></div>
              <div v-else class="muted note-empty">暂无备注</div>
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
