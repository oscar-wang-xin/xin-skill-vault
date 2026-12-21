<script setup lang="ts">
/**
 * Agent 页「目录里的 Skill」列表：列表行与卡片两种形态。
 *
 * 选中、启停、链接、导入、删除都由页面处理；这里只渲染与抛事件。
 */
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import {
  entryDisabled,
  entryLinkClass,
  entryLinkLabel,
  entrySize,
  entryVaultClass,
  entryVaultLabel,
  showEntrySlug,
} from "@/lib/agent-entry-list";
import type { AgentDirEntry } from "@/services/vault";

defineProps<{
  entries: AgentDirEntry[];
  viewMode: "list" | "card";
  compactListMode: boolean;
  isChecked: (id: string) => boolean;
  isBusy: (id: string) => boolean;
}>();

const emit = defineEmits<{
  open: [entry: AgentDirEntry];
  check: [id: string];
  toggle: [entry: AgentDirEntry];
  link: [entry: AgentDirEntry];
  unlink: [entry: AgentDirEntry];
  syncEntry: [entry: AgentDirEntry];
  importEntry: [entry: AgentDirEntry];
  remove: [entry: AgentDirEntry];
}>();
</script>

<template>
  <div class="ag-unmanaged-list" :class="{ 'ag-compact-list': compactListMode }">
    <EmptyState
      v-if="!entries.length"
      class="empty-compact"
      icon="search"
      :title="$t('agents.no_matching_skill')"
      :desc="$t('agents.dir_empty_desc')"
    />
    <template v-else-if="viewMode === 'list'">
      <div class="ag-unmanaged-cols">
        <span></span>
        <span>#</span>
        <span>{{ $t("agents.entry") }}</span>
        <span>{{ $t("agents.information") }}</span>
        <span>{{ $t("agents.actions") }}</span>
      </div>
      <div
        v-for="(entry, i) in entries"
        :key="entry.id"
        class="ag-unmanaged-row"
        :class="{ checked: isChecked(entry.id), disabled: entryDisabled(entry) }"
        @click="emit('open', entry)"
      >
        <button
          class="checkbox"
          :class="{ on: isChecked(entry.id) }"
          type="button"
          :aria-pressed="isChecked(entry.id)"
          :data-tip="$t('agents.select_this_scanned_entry')"
          :aria-label="$t('agents.select_entry', { name: entry.name })"
          @click.stop="emit('check', entry.id)"
        ></button>
        <span class="ag-unmanaged-idx">{{ i + 1 }}</span>
        <div class="ag-skill">
          <div class="skill-ico">{{ entry.name.slice(0, 1).toUpperCase() }}</div>
          <div class="r-main">
            <div class="r-name">{{ entry.name }}<span v-if="showEntrySlug(entry)" class="slug">{{ entry.slug }}</span><span v-if="entryDisabled(entry)" class="badge warn ag-disabled-badge">{{ $t("agents.disabled") }}</span></div>
            <div class="r-desc">{{ entry.detail }}</div>
          </div>
        </div>
        <div class="ag-skill-meta">
          <span class="badge outline">{{ entry.kind === "link" ? $t("agents.kind_link") : $t("agents.kind_dir") }}</span>
          <span class="badge" :class="entryVaultClass(entry)">{{ entryVaultLabel(entry) }}</span>
          <span class="badge dot" :class="entryLinkClass(entry)">{{ entryLinkLabel(entry) }}</span>
        </div>
        <div class="ag-entry-actions" @click.stop>
          <button
            class="skill-switch"
            :class="{ on: !entryDisabled(entry) }"
            type="button"
            role="switch"
            :aria-checked="!entryDisabled(entry)"
            :disabled="isBusy(entry.id)"
            :data-tip="entryDisabled(entry) ? $t('agents.enable_hint') : $t('agents.disable_hint')"
            @click="emit('toggle', entry)"
          ><span></span></button>
          <button
            v-if="entry.status === 'changed'"
            class="icon-btn sm"
            type="button"
            :data-tip="$t('agents.overwrite_with_vault')"
            :aria-label="$t('agents.overwrite_with_vault')"
            :disabled="isBusy(entry.id)"
            @click="emit('syncEntry', entry)"
          >
            <AppIcon name="refresh" :size="12" />
          </button>
          <button
            v-if="!entry.linked && entry.status !== 'invalid'"
            class="icon-btn sm"
            type="button"
            :data-tip="$t('agents.associated_skill_library')"
            :aria-label="$t('agents.associated_skill_library')"
            :disabled="isBusy(entry.id)"
            @click="emit('link', entry)"
          >
            <AppIcon name="link" :size="12" />
          </button>
          <button
            v-if="entry.linked"
            class="icon-btn sm"
            type="button"
            :data-tip="$t('agents.unlink')"
            :aria-label="$t('agents.unlink')"
            :disabled="isBusy(entry.id)"
            @click="emit('unlink', entry)"
          >
            <AppIcon name="unlink" :size="12" />
          </button>
          <button v-if="!entry.linked" class="btn sm" type="button" :data-tip="$t('agents.import_skill_library')" :disabled="isBusy(entry.id)" @click="emit('importEntry', entry)">
            <AppIcon name="download" :size="12" /> {{ $t("agents.import") }}
          </button>
          <button class="icon-btn sm danger-hover" type="button" :data-tip="$t('agents.delete_the_copy_from_this_agent')" :aria-label="$t('agents.delete_the_copy_from_this_agent')" :disabled="isBusy(entry.id)" @click="emit('remove', entry)">
            <AppIcon name="trash" :size="12" />
          </button>
        </div>
      </div>
    </template>
    <div v-else class="ag-scan-cards">
      <article
        v-for="(entry, i) in entries"
        :key="entry.id"
        class="ag-scan-card"
        :class="{ checked: isChecked(entry.id), disabled: entryDisabled(entry), busy: isBusy(entry.id) }"
        :data-tip="$t('agents.click_to_view_skill_details')"
        @click="emit('open', entry)"
      >
        <header class="ag-scan-card-top">
          <span class="ag-unmanaged-idx">{{ i + 1 }}</span>
          <div class="skill-ico">{{ entry.name.slice(0, 1).toUpperCase() }}</div>
          <span v-if="entryDisabled(entry)" class="badge warn ag-scan-state">{{ $t("agents.disabled") }}</span>
          <button
            class="checkbox"
            :class="{ on: isChecked(entry.id) }"
            type="button"
            :aria-pressed="isChecked(entry.id)"
            :data-tip="$t('agents.select_this_skill')"
            :aria-label="$t('agents.select_entry', { name: entry.name })"
            @click.stop="emit('check', entry.id)"
          ></button>
        </header>

        <div class="ag-scan-title-row">
          <div class="r-name">{{ entry.name }}</div>
          <div class="mono ag-scan-path">{{ showEntrySlug(entry) ? `${entry.slug} · ` : "" }}{{ entry.path }}</div>
        </div>

        <div class="ag-scan-card-body">
          <p class="ag-scan-detail">{{ entry.detail || $t("agents.detail_default") }}</p>
          <div class="ag-scan-card-meta">
            <span class="badge" :class="entryVaultClass(entry)">{{ entryVaultLabel(entry) }}</span>
            <span class="badge dot" :class="entryLinkClass(entry)">{{ entryLinkLabel(entry) }}</span>
            <span class="ag-scan-size">{{ entrySize(entry.sizeBytes) }}</span>
          </div>
        </div>

        <footer class="ag-scan-card-foot" @click.stop>
          <span class="ag-scan-mode">{{ entry.kind === "link" ? $t("agents.mode_link") : $t("agents.mode_copy") }}</span>
          <div class="ag-entry-actions">
            <button
              class="skill-switch"
              :class="{ on: !entryDisabled(entry) }"
              type="button"
              role="switch"
              :aria-checked="!entryDisabled(entry)"
              :disabled="isBusy(entry.id)"
              :data-tip="entryDisabled(entry) ? $t('agents.enable_hint') : $t('agents.disable_hint')"
              @click="emit('toggle', entry)"
            ><span></span></button>
            <button
              v-if="entry.status === 'changed'"
              class="icon-btn sm"
              type="button"
              :data-tip="$t('agents.overwrite_with_vault')"
              :aria-label="$t('agents.overwrite_with_vault')"
              :disabled="isBusy(entry.id)"
              @click="emit('syncEntry', entry)"
            >
              <AppIcon name="refresh" :size="12" />
            </button>
            <button
              v-if="!entry.linked && entry.status !== 'invalid'"
              class="icon-btn sm"
              type="button"
              :data-tip="$t('agents.associated_skill_library')"
              :aria-label="$t('agents.associated_skill_library')"
              :disabled="isBusy(entry.id)"
              @click="emit('link', entry)"
            >
              <AppIcon name="link" :size="12" />
            </button>
            <button
              v-if="entry.linked"
              class="icon-btn sm"
              type="button"
              :data-tip="$t('agents.unlink')"
              :aria-label="$t('agents.unlink')"
              :disabled="isBusy(entry.id)"
              @click="emit('unlink', entry)"
            >
              <AppIcon name="unlink" :size="12" />
            </button>
            <button v-if="!entry.linked" class="btn sm" type="button" :data-tip="$t('agents.import_skill_library')" :disabled="isBusy(entry.id)" @click="emit('importEntry', entry)">
              <AppIcon name="download" :size="12" /> {{ $t("agents.import") }}
            </button>
            <button class="icon-btn sm danger-hover" type="button" :data-tip="$t('agents.delete_the_copy_from_this_agent')" :aria-label="$t('agents.delete_the_copy_from_this_agent')" :disabled="isBusy(entry.id)" @click="emit('remove', entry)">
              <AppIcon name="trash" :size="12" />
            </button>
          </div>
        </footer>
      </article>
    </div>
  </div>
</template>

<style scoped>
.ag-unmanaged-list {
  flex: 1 1 auto;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.ag-scan-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  align-content: start;
  gap: 10px;
  padding: 11px;
}

.ag-scan-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  border: 1px solid color-mix(in oklab, var(--border) 82%, transparent);
  border-radius: 10px;
  background:
    linear-gradient(155deg,
      color-mix(in oklab, var(--panel) 92%, #fff),
      color-mix(in oklab, var(--panel-2) 72%, transparent));
  box-shadow:
    0 6px 18px -14px rgba(16, 18, 22, .55),
    inset 0 1px 0 rgba(255, 255, 255, .8);
  cursor: pointer;
  transition:
    transform var(--dur) var(--ease),
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease);
}

.ag-scan-card::before {
  content: "";
  position: absolute;
  inset: 0 0 auto;
  height: 1px;
  background: linear-gradient(90deg, transparent, color-mix(in oklab, var(--accent) 32%, transparent), transparent);
  opacity: .55;
}

.ag-scan-card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in oklab, var(--accent) 26%, var(--border));
  box-shadow:
    0 14px 28px -18px rgba(16, 18, 22, .58),
    0 4px 10px -8px rgba(16, 18, 22, .28),
    inset 0 1px 0 rgba(255, 255, 255, .9);
}

.ag-scan-card.checked {
  border-color: color-mix(in oklab, var(--accent) 42%, var(--border));
  background:
    linear-gradient(155deg,
      color-mix(in oklab, var(--accent) 8%, var(--panel)),
      color-mix(in oklab, var(--accent) 4%, var(--panel-2)));
}

.ag-scan-card.disabled { opacity: .7; }
.ag-scan-card.busy { pointer-events: none; opacity: .55; }

.ag-scan-card-top {
  position: relative;
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  padding: 9px 34px 6px 10px;
}

.ag-scan-card-top .skill-ico { flex: none; }

.ag-scan-card-top .checkbox {
  position: absolute;
  top: 8px;
  right: 8px;
}

.ag-scan-title-row {
  margin: 0 8px 8px;
  padding: 7px 9px 7px 10px;
  overflow: hidden;
  border-left: 2px solid color-mix(in oklab, var(--accent) 62%, transparent);
  border-radius: 0 7px 7px 0;
  background: linear-gradient(90deg,
    color-mix(in oklab, var(--accent) 9%, transparent),
    transparent 82%);
}

.ag-scan-title-row .r-name {
  overflow: hidden;
  color: var(--text);
  font-size: 13px;
  font-weight: 700;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-scan-path {
  margin-top: 0;
  color: var(--text-4);
  font-size: 9px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ag-scan-state {
  flex: none;
  margin-left: auto;
  height: 17px;
  font-size: 9px;
}

.ag-disabled-badge {
  height: 16px;
  margin-left: 4px;
  padding: 0 5px;
  font-size: 8.5px;
  vertical-align: middle;
}

.ag-scan-card-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  padding: 0 10px 10px;
}

.ag-scan-detail {
  display: -webkit-box;
  overflow: hidden;
  margin: 0;
  color: var(--text-3);
  font-size: 10.5px;
  line-height: 1.55;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.ag-scan-card-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.ag-scan-size {
  margin-left: auto;
  color: var(--text-4);
  font-family: var(--mono);
  font-size: 9px;
}

.ag-scan-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding: 7px 9px;
  border-top: 1px solid color-mix(in oklab, var(--border-soft) 70%, transparent);
  background: color-mix(in oklab, var(--panel-2) 68%, transparent);
}

.ag-scan-mode { flex: none; color: var(--text-4); font-size: 9.5px; }
.ag-skill-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.ag-entry-actions { display: flex; align-items: center; gap: 4px; }
/* 启用开关固定在删除按钮左侧，其余操作保持原顺序。 */
.ag-entry-actions .skill-switch { order: 10; }
.ag-entry-actions .danger-hover { order: 20; }

.ag-compact-list .ag-unmanaged-cols {
  display: none;
}

.ag-compact-list .ag-unmanaged-row {
  grid-template-columns: 18px minmax(0, 1fr) auto;
  grid-template-areas:
    "check main actions"
    "check meta actions";
  min-width: 0;
  gap: 4px 10px;
  padding: 9px 12px;
}

.ag-compact-list .ag-unmanaged-row > .checkbox {
  grid-area: check;
  align-self: start;
  margin-top: 3px;
}

.ag-compact-list .ag-unmanaged-idx {
  display: none;
}

.ag-compact-list .ag-unmanaged-row > .ag-skill {
  grid-area: main;
  min-width: 0;
}

.ag-compact-list .ag-unmanaged-row > .ag-skill-meta {
  grid-area: meta;
}

.ag-compact-list .ag-unmanaged-row > .ag-entry-actions {
  grid-area: actions;
  align-self: center;
}

.ag-compact-list .ag-skill .r-desc {
  display: none;
}

.ag-compact-list .ag-import-label {
  display: none;
}

.ag-compact-list .ag-entry-actions .btn.sm {
  padding: 0 7px;
}

.skill-switch {
  position: relative;
  flex: none;
  width: 30px;
  height: 17px;
  padding: 0;
  border: 1px solid var(--border-strong);
  border-radius: 99px;
  background: var(--panel-2);
  cursor: pointer;
  transition: background var(--dur) var(--ease), border-color var(--dur) var(--ease);
}

.skill-switch span {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 11px;
  height: 11px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(16, 18, 22, .25);
  transition: transform var(--dur) var(--ease);
}

.skill-switch.on {
  border-color: var(--accent);
  background: var(--accent);
}

.skill-switch.on span {
  transform: translateX(13px);
}

.skill-switch:disabled {
  opacity: .45;
  cursor: default;
}

.ag-unmanaged-row {
  display: grid;
  grid-template-columns: 18px 26px minmax(260px, 1fr) auto auto;
  align-items: center;
  gap: 10px;
  min-width: 870px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--border);
  transition: background var(--dur) var(--ease);
}
.ag-unmanaged-row:last-child { border-bottom: 0; }
.ag-unmanaged-row.checked { background: var(--row-selected); }
.ag-unmanaged-row:hover { background: color-mix(in oklab, var(--panel-2) 72%, transparent); }
.ag-unmanaged-row.disabled { opacity: .62; }
.ag-unmanaged-idx {
  font-size: 10px;
  color: var(--text-4);
  font-variant-numeric: tabular-nums;
  text-align: center;
}
.ag-unmanaged-row .r-desc { max-width: 520px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ag-unmanaged-row .badge { white-space: nowrap; }
</style>