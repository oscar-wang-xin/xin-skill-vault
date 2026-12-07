<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 技能库的「发现」页签：扫描结果列表与按状态分类的操作。
 *
 * 扫描、忽略规则与接力动作仍由页面处理（它们会改技能库并触发重新扫描），
 * 这里只负责渲染与把动作抛出去。
 */
import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import type { ScanFilter } from "@/lib/library-filters";
import type { FindingRow } from "@/lib/sample-data";
import type { Agent } from "@/lib/types";

const props = defineProps<{
  state: { lastScan: string; targets: number; same: number; duration: number; errors: number };
  scanning: boolean;
  pending: number;
  filters: { id: ScanFilter; label: string; n: number }[];
  activeFilter: ScanFilter;
  findings: FindingRow[];
  agents: Agent[];
}>();

const emit = defineEmits<{
  filter: [id: ScanFilter];
  scan: [];
  ignoreAll: [];
  openRules: [];
  action: [kind: string, finding: FindingRow];
}>();

const agentPath = (id: string) => props.agents.find((agent) => agent.id === id)?.path ?? "";
const agentName = (id: string) => props.agents.find((agent) => agent.id === id)?.name ?? id;

/** 扫描结果可能是绝对路径，也可能只是相对 Agent 目录的路径。 */
const findingPath = (finding: FindingRow) => {
  const raw = (finding.path || "").trim();
  if (!raw) return agentPath(finding.agent);
  if (/^[a-zA-Z]:[\\/]/.test(raw) || raw.startsWith("\\\\") || raw.startsWith("/") || raw.startsWith("~")) {
    return raw;
  }
  const relative = raw.replace(/^skills[\\/]/i, "");
  const base = agentPath(finding.agent).replace(/[\\/]+$/, "");
  return base ? `${base}/${relative}` : relative;
};

const statusIconName = (status: string) =>
  ({
    new: "plus",
    changed: "refresh",
    missing: "alert",
    unmanaged: "inbox",
    orphan: "layers",
    "source-moved": "git",
  })[status] || "file";

const FIND_STATUS: Record<string, { cls: string; label: string }> = {
  new: { cls: "accent", label: t("library.new") },
  changed: { cls: "warn", label: t("library.there_are_changes") },
  missing: { cls: "danger", label: t("library.missing_target") },
  unmanaged: { cls: "outline", label: t("library.not_in_vault") },
  orphan: { cls: "info", label: t("library.not_distributed") },
  "source-moved": { cls: "warn", label: t("library.source_address_changes") },
};

const findingStatus = (status: string) => FIND_STATUS[status] || { cls: "", label: status };
</script>

<template>
  <div id="library-list-layer" class="discover-pane">
    <div class="discover-tip">
      <span class="discover-tip-ico"><AppIcon name="compass" :size="15" /></span>
      <div>
        <strong>{{ $t("library.discover") }}</strong>
        <span>{{ $t("library.compare_the_agent_directory_and_the_skills_library_to_find_out_s") }}</span>
      </div>
    </div>
    <div class="toolbar toolbar-tight">
      <span class="muted scan-meta">
        {{ state.lastScan ? $t("library.scan_summary", { time: state.lastScan, targets: state.targets, same: state.same, duration: state.duration.toFixed(1) }) : $t("library.never_scanned") }} ·
        {{ $t("library.pending_items", { count: pending }) }}
      </span>
      <div class="grow"></div>
      <button class="btn ghost" type="button" :title="$t('library.manage_ignore_rules_remembered_by_content_fingerprint')" @click="emit('openRules')">{{ $t("library.manage_rules") }}</button>
      <button class="btn" type="button" :title="$t('library.mark_all_currently_pending_items_as_ignored')" @click="emit('ignoreAll')">{{ $t("library.ignore_all") }}</button>
      <button class="btn primary" type="button" :disabled="scanning" :data-tip="$t('library.scan_enabled_and_detected_agent_skill_directories')" @click="emit('scan')">
        <AppIcon name="refresh" :size="14" /> {{ scanning ? $t("library.scanning") : $t("library.scan_machine") }}
      </button>
    </div>

    <div class="toolbar toolbar-flush">
      <button
        v-for="f in filters"
        :key="f.id"
        class="chip"
        :class="{ active: activeFilter === f.id }"
        type="button"
        :title="$t('library.scan_only', { label: f.label })"
        :aria-label="$t('library.scan_only', { label: f.label })"
        @click="emit('filter', f.id)"
      >{{ f.label }}<span class="chip-count">{{ f.n }}</span></button>
      <div class="grow"></div>
      <span class="muted scan-count">{{ $t("library.scan_results", { count: findings.length }) }}</span>
    </div>

    <div class="find-flat">
      <div v-for="f in findings" :key="f.id" class="find-row">
        <div class="f-ico"><AppIcon :name="statusIconName(f.status)" :size="14" /></div>
        <div class="f-main">
          <div class="f-name">
            {{ f.name }}
            <span class="badge dot" :class="findingStatus(f.status).cls">{{ findingStatus(f.status).label }}</span>
            <span v-if="f.diff" class="badge diff-badge">{{ f.diff }}</span>
          </div>
          <div class="f-sub" :title="`${agentName(f.agent)} · ${findingPath(f)} · ${f.size}`">
            {{ agentName(f.agent) }} ·
            <template v-if="f.status === 'source-moved'">{{ $t("library.source_moved", { from: f.from ?? "", to: f.to ?? "" }) }}</template>
            <template v-else>{{ findingPath(f) }} · {{ f.size }}</template>
          </div>
        </div>
        <span class="f-hash">{{ f.hash }}</span>
        <div class="f-actions">
          <template v-if="f.status === 'ignored'">
            <button class="btn sm" type="button" @click="emit('action', 'restore', f)">{{ $t("library.recovery") }}</button>
          </template>
          <template v-else-if="f.status === 'source-moved'">
            <button class="btn sm primary" type="button" @click="emit('action', 'relocate', f)">{{ $t("library.update_distribution") }}</button>
            <button class="btn sm" type="button" @click="emit('action', 'relocate-manual', f)">{{ $t("library.reposition") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">{{ $t("library.ignore") }}</button>
          </template>
          <template v-else-if="f.status === 'missing'">
            <button class="btn sm" type="button" @click="emit('action', 'redistribute', f)">{{ $t("library.redistribute") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'remove', f)">{{ $t("library.cancel_assignment") }}</button>
          </template>
          <template v-else-if="f.status === 'changed'">
            <button class="btn sm" type="button" @click="emit('action', 'diff', f)"><AppIcon name="eye" :size="12" /> {{ $t("library.comparison") }}</button>
            <button class="btn sm primary" type="button" @click="emit('action', 'update', f)">{{ $t("library.update") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">{{ $t("library.ignore") }}</button>
          </template>
          <template v-else-if="f.status === 'unmanaged'">
            <button class="btn sm primary" type="button" :title="$t('library.import_the_skills_library_and_record_the_current_agent_distribut')" @click="emit('action', 'adopt', f)">{{ $t("library.takeover") }}</button>
            <button class="btn sm" type="button" @click="emit('action', 'import', f)">{{ $t("library.import_only") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">{{ $t("library.ignore") }}</button>
          </template>
          <template v-else-if="f.status === 'new'">
            <button class="btn sm primary" type="button" @click="emit('action', 'import', f)">{{ $t("library.import") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">{{ $t("library.ignore") }}</button>
          </template>
          <template v-else-if="f.status === 'orphan'">
            <button class="btn sm" type="button" @click="emit('action', 'remove', f)">{{ $t("library.unlink") }}</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">{{ $t("library.ignore") }}</button>
          </template>
        </div>
      </div>
      <EmptyState
        v-if="!findings.length"
        class="empty-compact"
        :icon="pending ? '' : 'compass'"
        :title="pending ? '' : $t('library.no_pending')"
        :desc="pending ? $t('library.no_match') : $t('library.scan_empty_desc')"
      />
    </div>
  </div>
</template>

<style scoped>
.discover-pane {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
}

.discover-tip {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin: 0 20px;
  padding: 9px 12px;
  border: 1px solid var(--border-soft);
  border-radius: var(--radius-sm);
  background: var(--panel-2);
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.55;
}

.discover-tip-ico {
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  margin-top: 1px;
}

.discover-tip strong {
  margin-right: 7px;
  color: var(--text);
  font-weight: 600;
}

.discover-pane .find-flat {
  flex: 1;
  min-height: 0;
  overflow: auto;
}

.scan-meta,
.scan-count {
  font-size: 10.5px;
}

.diff-badge {
  font-family: var(--mono);
}

.discover-pane .find-flat > .empty-compact {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  height: 100%;
}
</style>