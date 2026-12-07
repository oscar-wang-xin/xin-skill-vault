<script setup lang="ts">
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
  new: { cls: "accent", label: "新增" },
  changed: { cls: "warn", label: "有变更" },
  missing: { cls: "danger", label: "目标缺失" },
  unmanaged: { cls: "outline", label: "未入库" },
  orphan: { cls: "info", label: "未分发" },
  "source-moved": { cls: "warn", label: "源地址变更" },
};

const findingStatus = (status: string) => FIND_STATUS[status] || { cls: "", label: status };
</script>

<template>
  <div id="library-list-layer" class="discover-pane">
    <div class="discover-tip">
      <span class="discover-tip-ico"><AppIcon name="compass" :size="15" /></span>
      <div>
        <strong>发现</strong>
        <span>对比 Agent 目录和技能库，找出未入库、内容变更、失效链接和移动过的技能；确认后可接管、更新或忽略。</span>
      </div>
    </div>
    <div class="toolbar toolbar-tight">
      <span class="muted scan-meta">
        {{ state.lastScan ? `上次扫描 ${state.lastScan} · ${state.targets} 个目标 · ${state.same} 项一致 · 耗时 ${state.duration.toFixed(1)}s` : "尚未扫描" }} ·
        {{ pending }} 项待处理
      </span>
      <div class="grow"></div>
      <button class="btn ghost" type="button" title="管理按内容指纹记住的忽略规则" @click="emit('openRules')">管理规则</button>
      <button class="btn" type="button" title="把当前所有待处理项标记为忽略" @click="emit('ignoreAll')">全部忽略</button>
      <button class="btn primary" type="button" :disabled="scanning" data-tip="扫描已启用并探测到的 Agent 技能目录" @click="emit('scan')">
        <AppIcon name="refresh" :size="14" /> {{ scanning ? "扫描中…" : "扫描本机" }}
      </button>
    </div>

    <div class="toolbar toolbar-flush">
      <button
        v-for="f in filters"
        :key="f.id"
        class="chip"
        :class="{ active: activeFilter === f.id }"
        type="button"
        :title="`只看${f.label}的技能`"
        :aria-label="`只看${f.label}的技能`"
        @click="emit('filter', f.id)"
      >{{ f.label }}<span class="chip-count">{{ f.n }}</span></button>
      <div class="grow"></div>
      <span class="muted scan-count">{{ findings.length }} 个结果</span>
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
            <template v-if="f.status === 'source-moved'">旧：{{ f.from }} → 新：{{ f.to }}</template>
            <template v-else>{{ findingPath(f) }} · {{ f.size }}</template>
          </div>
        </div>
        <span class="f-hash">{{ f.hash }}</span>
        <div class="f-actions">
          <template v-if="f.status === 'ignored'">
            <button class="btn sm" type="button" @click="emit('action', 'restore', f)">恢复</button>
          </template>
          <template v-else-if="f.status === 'source-moved'">
            <button class="btn sm primary" type="button" @click="emit('action', 'relocate', f)">更新分配</button>
            <button class="btn sm" type="button" @click="emit('action', 'relocate-manual', f)">重新定位…</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">忽略</button>
          </template>
          <template v-else-if="f.status === 'missing'">
            <button class="btn sm" type="button" @click="emit('action', 'redistribute', f)">重新分发</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'remove', f)">取消分配</button>
          </template>
          <template v-else-if="f.status === 'changed'">
            <button class="btn sm" type="button" @click="emit('action', 'diff', f)"><AppIcon name="eye" :size="12" /> 对比</button>
            <button class="btn sm primary" type="button" @click="emit('action', 'update', f)">更新</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">忽略</button>
          </template>
          <template v-else-if="f.status === 'unmanaged'">
            <button class="btn sm primary" type="button" title="导入技能库并记录当前 Agent 分发" @click="emit('action', 'adopt', f)">接管</button>
            <button class="btn sm" type="button" @click="emit('action', 'import', f)">仅导入</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">忽略</button>
          </template>
          <template v-else-if="f.status === 'new'">
            <button class="btn sm primary" type="button" @click="emit('action', 'import', f)">导入</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">忽略</button>
          </template>
          <template v-else-if="f.status === 'orphan'">
            <button class="btn sm" type="button" @click="emit('action', 'remove', f)">解除链接</button>
            <button class="btn ghost sm" type="button" @click="emit('action', 'ignore', f)">忽略</button>
          </template>
        </div>
      </div>
      <EmptyState
        v-if="!findings.length"
        class="empty-compact"
        :icon="pending ? '' : 'compass'"
        :title="pending ? '' : '没有待处理项'"
        :desc="pending ? '没有匹配的记录' : '扫描本机后，未入库、内容变更和失效链接会出现在这里。'"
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