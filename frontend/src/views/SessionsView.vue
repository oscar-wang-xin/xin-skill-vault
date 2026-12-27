<script setup lang="ts">
/**
 * 会话模块：两个 tab 的壳。
 *
 * 「会话」只读，用来找回以前聊过什么；「清理」删的是 AI 工具留下的中间
 * 文件。两边删除都走系统回收站，文案不写「已删除」。
 *
 * 布局与 Agent 页共用 agent-layout / agent-side / ag-item / agent-main，
 * 列表用 ag-table + ag-row，勾选用自定义 checkbox，保证主题、拟态和
 * 窄窗规则跟其他页一致。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import AgentGlyph from "@/components/AgentGlyph.vue";
import AppIcon from "@/components/AppIcon.vue";
import ViewHead from "@/components/ViewHead.vue";
import { t } from "@/i18n";
import { copyText } from "@/lib/clipboard";
import { confirmAction } from "@/lib/confirm";
import { useTablistKeys } from "@/composables/useTablistKeys";
import {
  deleteSessions,
  listSessions,
  revealSessionPath,
  runCleanup,
  scanCleanup,
  searchSessions,
  serviceErrorText,
  type CleanupInfoDTO,
  type CleanupItemDTO,
  type SessionDTO,
  type SessionHitDTO,
  type SessionPartialDTO,
  type SessionUnsupportedDTO,
} from "@/services/vault";
import { useUiStore } from "@/stores/ui";

const ui = useUiStore();
const { onTablistKeydown } = useTablistKeys();

type Tab = "sessions" | "cleanup";
const tab = ref<Tab>("sessions");
// 两个 tab 各扫各的，共用一个 loading 会让「清理中」错误地压在会话列表上。
const loadingSessions = ref(false);
const loadingCleanup = ref(false);
const loading = computed(() => (tab.value === "sessions" ? loadingSessions.value : loadingCleanup.value));

/* ---------- 会话 ---------- */

const sessions = ref<SessionDTO[]>([]);
const missingSources = ref<string[]>([]);
const unsupported = ref<SessionUnsupportedDTO[]>([]);
const partial = ref<SessionPartialDTO[]>([]);
const totalSize = ref(0);
const activeSource = ref("");
const query = ref("");
const searching = ref(false);
const hits = ref<SessionHitDTO[]>([]);
const searchInfo = ref({ query: "", files: 0, scanned: 0, ms: 0, truncated: false });
const selected = ref<Set<string>>(new Set());

// 会话来源的图标与配色在这里固定；新来源补一行即可。
const SRC_STYLE: Record<string, { short: string; color: string }> = {
  claude: { short: "CC", color: "#d97757" },
  codex: { short: "CX", color: "#10a37f" },
  pi: { short: "PI", color: "#7c6cf0" },
  workbuddy: { short: "WB", color: "#3b82f6" },
  alma: { short: "AL", color: "#7c3aed" },
  cherry: { short: "CS", color: "#e05a4f" },
  cursor: { short: "CU", color: "#111827" },
  "codex-tui": { short: "CT", color: "#0f766e" },
  opencode: { short: "OC", color: "#0891b2" },
  dsh: { short: "DS", color: "#4f46e5" },
  doubao: { short: "DB", color: "#2563eb" },
};

const sources = computed(() => {
  const map = new Map<string, { id: string; label: string; count: number; size: number }>();
  for (const s of sessions.value) {
    const row = map.get(s.sourceId) ?? { id: s.sourceId, label: s.source, count: 0, size: 0 };
    row.count += 1;
    row.size += s.size;
    map.set(s.sourceId, row);
  }
  return [...map.values()].sort((a, b) => b.count - a.count);
});

const shown = computed(() =>
  activeSource.value ? sessions.value.filter((s) => s.sourceId === activeSource.value) : sessions.value,
);

// 数据库索引型来源没有独立文件（Path 为空），不可勾选删除。
const deletableShown = computed(() => shown.value.filter((s) => !!s.path));
const allChecked = computed(
  () => deletableShown.value.length > 0 && deletableShown.value.every((s) => selected.value.has(s.id)),
);

async function loadSessions() {
  loadingSessions.value = true;
  const rep = await listSessions();
  loadingSessions.value = false;
  if (!rep) {
    ui.toast(t("sessions.load_failed", { error: serviceErrorText(t("sessions.backend_unavailable")) }), "warn");
    return;
  }
  sessions.value = rep.sessions ?? [];
  missingSources.value = rep.missing ?? [];
  unsupported.value = rep.unsupported ?? [];
  partial.value = rep.partial ?? [];
  totalSize.value = rep.totalSize ?? 0;
  selected.value = new Set();
}

// Claude 的会话文件名就是会话 id，可以直接拼出继续命令。
// 其它来源的 id 与 CLI 参数没有实测过，不猜。
function resumeCommand(s: SessionDTO): string {
  if (s.sourceId !== "claude") return "";
  const base = s.path.split(/[\\/]/).pop() ?? "";
  if (!base.endsWith(".jsonl")) return "";
  return `claude --resume ${base.slice(0, -".jsonl".length)}`;
}

async function copyResume(s: SessionDTO) {
  const cmd = resumeCommand(s);
  if (!cmd) return;
  const ok = await copyText(cmd);
  ui.toast(
    ok ? t("sessions.resume_copied", { cmd }) : t("sessions.copy_failed"),
    ok ? "ok" : "warn",
  );
}

// 切换来源时清空勾选：否则批量删除会把看不见的其他来源会话一起删掉。
function pickSource(id: string) {
  if (activeSource.value === id) return;
  activeSource.value = id;
  selected.value = new Set();
}

function toggleOne(id: string) {
  const row = sessions.value.find((s) => s.id === id);
  if (!row?.path) return;
  const next = new Set(selected.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  selected.value = next;
}

function toggleAll() {
  selected.value = allChecked.value ? new Set() : new Set(deletableShown.value.map((s) => s.id));
}

/** 搜索扫描全部会话原文，很贵：输入防抖 320ms，回车立刻搜。 */
const SEARCH_DEBOUNCE_MS = 320;
let searchTimer: number | undefined;
// 先搜 foo 再搜 foobar，若 foo 后返回就会覆盖新结果与命中统计，所以每次都带序号。
let searchSeq = 0;

const resetSearch = () => {
  hits.value = [];
  searching.value = false;
  searchInfo.value = { query: "", files: 0, scanned: 0, ms: 0, truncated: false };
};

async function doSearch() {
  const q = query.value.trim();
  if (q.length < 2) return;
  const seq = ++searchSeq;
  searching.value = true;
  const res = await searchSessions(q);
  // 过期结果直接丢掉：但「正在搜」的开关只能由最新那次请求来关，
  // 否则会把仍在跑的新搜索的转圈提前灭掉（以前这里提前 return，searching 就永远卡在 true）。
  if (seq !== searchSeq) return;
  searching.value = false;
  // 词已经改了、只是防抖还没发下一次：留着旧结果没意义，等下一次搜索覆盖。
  if (query.value.trim() !== q) return;
  if (!res) {
    ui.toast(t("sessions.search_failed", { error: serviceErrorText(t("sessions.backend_unavailable")) }), "warn");
    return;
  }
  hits.value = res.hits ?? [];
  searchInfo.value = { query: q, files: res.files, scanned: res.scanned, ms: res.tookMs, truncated: res.truncated };
}

/** 回车立即搜，并取消还在排队的防抖搜索。 */
function searchNow() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = undefined;
  void doSearch();
}

function clearSearch() {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = undefined;
  query.value = "";
  resetSearch();
}

watch(query, (value) => {
  if (searchTimer) window.clearTimeout(searchTimer);
  searchTimer = undefined;
  if (value.trim().length < 2) {
    // 查询词不到两个字：退出搜索态，但不动用户正在输入的字符。
    if (searchInfo.value.query) resetSearch();
    return;
  }
  searchTimer = window.setTimeout(() => {
    searchTimer = undefined;
    void doSearch();
  }, SEARCH_DEBOUNCE_MS);
});

onBeforeUnmount(() => {
  if (searchTimer) window.clearTimeout(searchTimer);
});

async function removeSessions(ids: string[]) {
  if (!ids.length) return;
  // 按会话 ID 定位，避免数据库索引型来源（Path 为空）互相串扰或把空路径送进删除接口。
  const byId = new Map(sessions.value.map((s) => [s.id, s]));
  const list = ids
    .map((id) => byId.get(id))
    .filter((s): s is SessionDTO => !!s && !!s.path);
  const paths = [...new Set(list.map((s) => s.path))];
  if (!paths.length) return;
  // 确认框里列出具体删什么、共多少，而不是只给一句「确定吗」。
  const details = list.slice(0, 5).map((s) => `${s.title || t("sessions.untitled")} · ${fmtSize(s.size)}`);
  if (list.length > 5) details.push(t("sessions.more_items", { count: list.length - 5 }));
  const total = list.reduce((sum, s) => sum + s.size, 0);
  details.push(t("sessions.delete_total", { size: fmtSize(total) }));

  const ok = await confirmAction(t("sessions.delete_confirm", { count: list.length }), {
    tone: "danger",
    details,
  });
  if (!ok) return;
  const res = await deleteSessions(paths);
  if (!res) {
    ui.toast(t("sessions.delete_request_failed", { error: serviceErrorText(t("sessions.backend_unavailable")) }), "warn");
    return;
  }
  const moved = res.moved ?? [];
  const failed = res.failed ?? [];
  if (moved.length) ui.toast(t("sessions.deleted"), "ok");
  if (failed.length) ui.toast(t("sessions.delete_failed", { count: failed.length }), "warn");
  await loadSessions();
  if (searchInfo.value.query) await doSearch();
}

async function reveal(path: string) {
  await revealSessionPath(path);
}

/* ---------- 清理 ---------- */

const items = ref<CleanupItemDTO[]>([]);
const infos = ref<CleanupInfoDTO[]>([]);
const reclaim = ref(0);
const totalBytes = ref(0);
const cleanupLoaded = ref(false);
const picked = ref<Set<string>>(new Set());

// 保留项与运行中的进程都不可清理：前者是策略，后者挪走会留下半坏的工具。
const cleanable = computed(() => items.value.filter((i) => !i.keep && !i.blocked));
const pickedSize = computed(() =>
  items.value.filter((i) => picked.value.has(i.path)).reduce((sum, i) => sum + i.size, 0),
);
const allPicked = computed(
  () => cleanable.value.length > 0 && cleanable.value.every((i) => picked.value.has(i.path)),
);

async function loadCleanup() {
  if (cleanupLoaded.value) return;
  loadingCleanup.value = true;
  const rep = await scanCleanup();
  loadingCleanup.value = false;
  cleanupLoaded.value = true;
  if (!rep) {
    ui.toast(t("sessions.cleanup_scan_failed", { error: serviceErrorText(t("sessions.backend_unavailable")) }), "warn");
    return;
  }
  items.value = rep.items ?? [];
  infos.value = rep.infos ?? [];
  reclaim.value = rep.reclaim ?? 0;
  totalBytes.value = rep.total ?? 0;
}

function toggle(item: CleanupItemDTO) {
  if (item.keep || item.blocked) return;
  const next = new Set(picked.value);
  if (next.has(item.path)) next.delete(item.path);
  else next.add(item.path);
  picked.value = next;
}

function toggleAllClean() {
  picked.value = allPicked.value ? new Set() : new Set(cleanable.value.map((i) => i.path));
}

async function cleanPicked() {
  const paths = [...picked.value];
  if (!paths.length) return;
  const pathSet = new Set(paths);
  const chosen = items.value.filter((i) => pathSet.has(i.path));
  const details = chosen
    .slice(0, 6)
    .map((i) => `${i.label}${i.version ? " " + i.version : ""} · ${fmtSize(i.size)}`);
  if (chosen.length > 6) details.push(t("sessions.more_items", { count: chosen.length - 6 }));
  details.push(t("sessions.clean_total", { size: fmtSize(pickedSize.value) }));

  const ok = await confirmAction(t("sessions.clean_confirm", { count: paths.length }), {
    tone: "danger",
    details,
  });
  if (!ok) return;
  const res = await runCleanup(paths);
  if (!res) {
    ui.toast(t("sessions.cleanup_run_failed", { error: serviceErrorText(t("sessions.backend_unavailable")) }), "warn");
    return;
  }
  const moved = res.moved ?? [];
  const failed = res.failed ?? [];
  if (moved.length) ui.toast(t("sessions.clean_done"), "ok");
  if (failed.length) ui.toast(t("sessions.delete_failed", { count: failed.length }), "warn");
  cleanupLoaded.value = false;
  picked.value = new Set();
  await loadCleanup();
}

/* ---------- 展示辅助 ---------- */

function fmtSize(n: number): string {
  if (!n) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i += 1;
  }
  const digits = v >= 100 || i === 0 ? 0 : 1;
  return `${v.toFixed(digits)} ${units[i]}`;
}

function fmtDate(iso: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function categoryLabel(c: string): string {
  const key = `sessions.category_${c}` as const;
  return t(key as Parameters<typeof t>[0]);
}

const sourceGlyph = (id: string) => SRC_STYLE[id] ?? { short: "", color: "#475569" };

watch(tab, (next) => {
  if (next === "cleanup") void loadCleanup();
});

onMounted(loadSessions);
</script>

<template>
  <div class="view">
    <ViewHead>
      {{
        tab === "sessions"
          ? $t("sessions.page_summary", { count: sessions.length, size: fmtSize(totalSize) })
          : $t("sessions.cleanup_summary", { size: fmtSize(reclaim), count: cleanable.length })
      }}
      <template #actions>
        <button
          class="btn"
          type="button"
          :disabled="loading"
          @click="tab === 'sessions' ? loadSessions() : ((cleanupLoaded = false), loadCleanup())"
        >
          <span :class="loading ? 'spin' : ''"><AppIcon name="refresh" :size="15" /></span>
          {{ loading ? $t("sessions.scanning") : $t("sessions.refresh") }}
        </button>
      </template>
    </ViewHead>

    <div class="res-tabbar">
      <div class="res-tabs" role="tablist" :aria-label="$t('sessions.tabs_aria')" @keydown="onTablistKeydown">
        <button
          class="res-tab"
          :class="{ active: tab === 'sessions' }"
          type="button"
          role="tab"
          :aria-selected="tab === 'sessions'" :tabindex="tab === 'sessions' ? 0 : -1"
          @click="tab = 'sessions'"
        >
          <AppIcon name="sessions" :size="13" /> {{ $t("sessions.tab_sessions") }}
        </button>
        <button
          class="res-tab"
          :class="{ active: tab === 'cleanup' }"
          type="button"
          role="tab"
          :aria-selected="tab === 'cleanup'" :tabindex="tab === 'cleanup' ? 0 : -1"
          @click="tab = 'cleanup'"
        >
          <AppIcon name="trash" :size="13" /> {{ $t("sessions.tab_cleanup") }}
        </button>
      </div>
    </div>

    <!-- 会话 -->
    <div v-if="tab === 'sessions'" class="agent-layout">
      <aside class="agent-side">
        <div class="agent-side-label">{{ $t("ui.all") }}</div>
        <button class="ag-item" :class="{ active: activeSource === '' }" type="button" @click="pickSource('')">
          <AgentGlyph short="AI" color="#475569" :size="24" />
          <span class="ag-meta"><b>{{ $t("ui.all") }}</b><span>{{ fmtSize(totalSize) }}</span></span>
          <span class="ag-count">{{ sessions.length }}</span>
        </button>
        <button
          v-for="src in sources"
          :key="src.id"
          class="ag-item"
          :class="{ active: activeSource === src.id }"
          type="button"
          :data-tip="src.label"
          @click="pickSource(src.id)"
        >
          <AgentGlyph :short="sourceGlyph(src.id).short" :color="sourceGlyph(src.id).color" :size="24" />
          <span class="ag-meta"><b>{{ src.label }}</b><span>{{ fmtSize(src.size) }}</span></span>
          <span class="ag-count">{{ src.count }}</span>
        </button>
      </aside>

      <section class="agent-main">
        <div class="ag-head ss-head">
          <div class="input-wrap lib-search ss-search">
            <AppIcon name="search" :size="14" />
            <input
              v-model="query"
              class="input"
              :placeholder="$t('sessions.search_placeholder')"
              :data-tip="$t('sessions.search_tip')"
              @keydown.enter.prevent="searchNow"
            />
          </div>
          <button v-if="query" class="btn sm ghost" type="button" @click="clearSearch">
            {{ $t("sessions.search_clear") }}
          </button>
          <!-- 搜索是全量扫原文，很慢：给个进行中的反馈，别让用户以为点了没反应 -->
          <span v-if="searching" class="muted ss-searching" role="status">{{ $t("sessions.searching") }}</span>
          <span class="grow" />

          <template v-if="!searchInfo.query">
            <span class="sel-count" :class="{ zero: !shown.length }">{{ shown.length }}</span>
            <button class="btn sm ghost ss-select" type="button" @click="toggleAll">
              <span class="checkbox" :class="{ on: allChecked }"><AppIcon name="check" :size="10" /></span>
              {{ $t("sessions.select_all") }}
            </button>
            <button
              v-if="selected.size"
              class="btn sm danger"
              type="button"
              @click="removeSessions([...selected])"
            >
              <AppIcon name="trash" :size="13" /> {{ $t("sessions.delete") }} {{ selected.size }}
            </button>
          </template>
        </div>

        <div class="ag-list">
          <!-- 搜索结果 -->
          <template v-if="searchInfo.query">
            <div class="ss-hit-head">
              <span v-if="hits.length" class="ss-hit-count">
                {{ $t("sessions.search_hits", { count: hits.length, query: searchInfo.query }) }}
              </span>
              <span v-else class="muted">{{ $t("sessions.search_empty") }}</span>
              <span class="muted ss-hit-meta">
                {{ $t("sessions.search_meta", { files: searchInfo.files, size: fmtSize(searchInfo.scanned), ms: searchInfo.ms }) }}
                <template v-if="searchInfo.truncated"> · {{ $t("sessions.search_truncated") }}</template>
              </span>
            </div>
            <div v-for="h in hits" :key="h.path + '#' + h.line" class="ss-hit">
              <div class="ss-hit-meta">
                <span class="badge outline">{{ h.source }}</span>
                <span class="mono">{{ h.project }}</span>
                <span class="ss-dot">·</span>
                <span>{{ fmtDate(h.updated) }}</span>
                <button
                  class="icon-btn sm"
                  type="button"
                  :data-tip="$t('sessions.open_dir')"
                  :aria-label="$t('sessions.open_dir')"
                  @click="reveal(h.path)"
                >
                  <AppIcon name="folder" :size="13" />
                </button>
              </div>
              <div class="ss-hit-text">{{ h.excerpt }}</div>
            </div>
          </template>

          <!-- 会话列表 -->
          <template v-else>
            <!-- 首次扫描时先给骨架，别让空状态一闪而过 -->
            <div v-if="loadingSessions && !sessions.length" class="ag-table ss-table">
              <div class="ag-row ag-row-head ss-row">
                <span></span>
                <span>{{ $t("sessions.col_title") }}</span>
                <span>{{ $t("sessions.col_project") }}</span>
                <span>{{ $t("sessions.col_size") }}</span>
                <span>{{ $t("sessions.col_updated") }}</span>
                <span></span>
              </div>
              <div v-for="i in 6" :key="'sk' + i" class="ag-row ss-row">
                <span></span>
                <div class="r-main">
                  <span class="sk-line" style="width: 52%"></span>
                  <span class="sk-line" style="width: 30%; margin-top: 5px"></span>
                </div>
                <span class="sk-line" style="width: 72%"></span>
                <span class="sk-line" style="width: 36px; justify-self: end"></span>
                <span class="sk-line" style="width: 52px; justify-self: end"></span>
                <span></span>
              </div>
            </div>
            <div v-else-if="!sessions.length" class="ss-empty">
              <b>{{ $t("sessions.empty") }}</b>
              <span>{{ $t("sessions.empty_hint") }}</span>
            </div>
            <div v-else class="ag-table ss-table">
              <div class="ag-row ag-row-head ss-row">
                <span></span>
                <span>{{ $t("sessions.col_title") }}</span>
                <span>{{ $t("sessions.col_project") }}</span>
                <span>{{ $t("sessions.col_size") }}</span>
                <span>{{ $t("sessions.col_updated") }}</span>
                <span></span>
              </div>
              <div
                v-for="s in shown"
                :key="s.id"
                class="ag-row ss-row"
                :class="{ on: selected.has(s.id) }"
                @click="toggleOne(s.id)"
              >
                <button
                  class="checkbox"
                  :class="{ on: selected.has(s.id) }"
                  type="button"
                  :disabled="!s.path"
                  :aria-label="s.title || $t('sessions.untitled')"
                  @click.stop="toggleOne(s.id)"
                >
                  <AppIcon name="check" :size="10" />
                </button>
                <div class="r-main">
                  <div class="r-name ss-title" :data-tip="s.title">{{ s.title || $t("sessions.untitled") }}</div>
                  <div class="r-desc mono ss-project" :data-tip="s.project">{{ s.project }}</div>
                </div>
                <span class="ss-project ss-project-col mono" :data-tip="s.project">{{ s.project }}</span>
                <span class="ss-size">{{ fmtSize(s.size) }}</span>
                <span class="ss-time">{{ fmtDate(s.updated) }}</span>
                <div class="ss-actions">
                  <template v-if="s.path">
                    <button
                      v-if="resumeCommand(s)"
                      class="icon-btn sm"
                      type="button"
                      :data-tip="$t('sessions.copy_resume')"
                      :aria-label="$t('sessions.copy_resume')"
                      @click.stop="copyResume(s)"
                    >
                      <AppIcon name="terminal" :size="13" />
                    </button>
                    <button
                      class="icon-btn sm"
                      type="button"
                      :data-tip="$t('sessions.open_dir')"
                      :aria-label="$t('sessions.open_dir')"
                      @click.stop="reveal(s.path)"
                    >
                      <AppIcon name="folder" :size="13" />
                    </button>
                    <button
                      class="icon-btn sm ss-danger"
                      type="button"
                      :data-tip="$t('sessions.delete')"
                      :aria-label="$t('sessions.delete')"
                      @click.stop="removeSessions([s.id])"
                    >
                      <AppIcon name="trash" :size="13" />
                    </button>
                  </template>
                  <span v-else class="ss-nofile" :data-tip="$t('sessions.no_file_tip')">
                    {{ $t("sessions.no_file") }}
                  </span>
                </div>
              </div>
            </div>
            <div v-if="missingSources.length" class="ss-note">
              {{ $t("sessions.missing_sources", { list: missingSources.join(", ") }) }}
            </div>
            <div v-if="partial.length" class="ss-unsupported">
              <div class="ss-unsupported-head">{{ $t("sessions.partial_head") }}</div>
              <div v-for="p in partial" :key="p.id" class="ss-unsupported-row">
                <span class="badge outline">{{ p.label }}</span>
                <span class="ss-unsupported-reason">{{ p.note }}</span>
              </div>
            </div>
            <div v-if="unsupported.length" class="ss-unsupported">
              <div class="ss-unsupported-head">{{ $t("sessions.unsupported_head") }}</div>
              <div v-for="u in unsupported" :key="u.id" class="ss-unsupported-row">
                <span class="badge outline">{{ u.label }}</span>
                <span class="ss-unsupported-reason">{{ u.reason }}</span>
              </div>
            </div>
          </template>
        </div>
      </section>
    </div>

    <!-- 清理 -->
    <div v-else class="agent-main cleanup-pane">
      <div class="ag-head cln-bar">
        <button class="btn sm ghost ss-select" type="button" @click="toggleAllClean">
          <span class="checkbox" :class="{ on: allPicked }"><AppIcon name="check" :size="10" /></span>
          {{ $t("sessions.select_all") }}
        </button>
        <span v-if="picked.size" class="sel-count">
          {{ $t("sessions.cleanup_summary", { size: fmtSize(pickedSize), count: picked.size }) }}
        </span>
        <span class="grow" />
        <button class="btn sm danger" type="button" :disabled="!picked.size" @click="cleanPicked">
          <AppIcon name="trash" :size="13" /> {{ $t("sessions.clean_now") }}
        </button>
      </div>

      <div class="ag-list">
        <div class="ag-table ss-table">
          <div class="ag-row ag-row-head ss-cln-row">
            <span></span>
            <span>{{ $t("sessions.col_objects") }}</span>
            <span>{{ $t("sessions.col_size") }}</span>
            <span>{{ $t("sessions.col_reclaim") }}</span>
            <span></span>
          </div>
          <!-- 扫描中：保留表头，表体走骨架 -->
          <template v-if="loadingCleanup && !items.length">
            <div v-for="i in 4" :key="'sk' + i" class="ag-row ss-cln-row">
              <span></span>
              <div class="r-main">
                <span class="sk-line" style="width: 34%"></span>
                <span class="sk-line" style="width: 58%; margin-top: 5px"></span>
              </div>
              <span class="sk-line" style="width: 40px; justify-self: end"></span>
              <span class="sk-line" style="width: 46px; justify-self: end"></span>
              <span></span>
            </div>
          </template>
          <div
            v-for="item in items"
            :key="item.path"
            class="ag-row ss-cln-row"
            :class="{ on: picked.has(item.path), dim: item.keep || !!item.blocked }"
            @click="toggle(item)"
          >
            <button
              class="checkbox"
              :class="{ on: picked.has(item.path) }"
              type="button"
              :disabled="item.keep || !!item.blocked"
              :aria-label="item.label"
              @click.stop="toggle(item)"
            >
              <AppIcon name="check" :size="10" />
            </button>
            <div class="r-main">
              <div class="r-name">
                {{ item.label }}
                <span v-if="item.version" class="badge outline mono">{{ item.version }}</span>
                <span class="badge">{{ categoryLabel(item.category) }}</span>
                <span v-if="item.keep" class="badge accent">{{ $t("sessions.keep") }}</span>
                <span v-else-if="item.blocked" class="badge warn">
                  {{ $t("sessions.blocked_hint", { name: item.blocked }) }}
                </span>
              </div>
              <div class="r-desc mono" :data-tip="item.path">{{ item.path }}</div>
            </div>
            <span class="ss-size">{{ fmtSize(item.size) }}</span>
            <span class="ss-files">{{ $t("sessions.items_count", { count: item.files }) }}</span>
            <div class="ss-actions">
              <button class="icon-btn sm" type="button" :data-tip="item.evidence" :aria-label="item.evidence" @click.stop>
                <AppIcon name="eye" :size="13" />
              </button>
              <button
                class="icon-btn sm"
                type="button"
                :data-tip="$t('sessions.open_dir')"
                :aria-label="$t('sessions.open_dir')"
                @click.stop="reveal(item.path)"
              >
                <AppIcon name="folder" :size="13" />
              </button>
            </div>
          </div>
        </div>

        <div v-if="!loadingCleanup && !cleanable.length" class="ss-empty">
          <b>{{ $t("sessions.cleanup_empty") }}</b>
        </div>

        <!-- 只读清单：仅展示占用，不提供删除 -->
        <div v-if="infos.length" class="ag-table ss-table ss-info">
          <div class="ag-row ag-row-head ss-info-row">
            <span></span>
            <span>{{ $t("sessions.not_included") }}</span>
            <span>{{ $t("sessions.col_size") }}</span>
            <span>{{ $t("sessions.col_reason") }}</span>
            <span></span>
          </div>
          <div v-for="info in infos" :key="info.path" class="ag-row ss-info-row">
            <span class="ss-lock"><AppIcon name="lock" :size="12" /></span>
            <div class="r-main">
              <div class="r-name">{{ info.label }}</div>
              <div class="r-desc mono" :data-tip="info.path">{{ info.path }}</div>
            </div>
            <span class="ss-size muted">{{ info.size ? fmtSize(info.size) : $t("sessions.size_unknown") }}</span>
            <span class="r-desc ss-reason">{{ info.reason }}</span>
            <div class="ss-actions">
              <button
                class="icon-btn sm"
                type="button"
                :data-tip="$t('sessions.open_dir')"
                :aria-label="$t('sessions.open_dir')"
                @click="reveal(info.path)"
              >
                <AppIcon name="folder" :size="13" />
              </button>
            </div>
          </div>
          <div class="ss-note">{{ $t("sessions.not_included_hint") }}</div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 页签：与资源页同一套值 */
.res-tabbar {
  flex: none;
  padding: 10px 20px 0;
}

.res-tabs {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  background: var(--panel-2);
  border: 1px solid var(--border);
  border-radius: 13px;
}

.res-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  padding: 0 14px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--text-3);
  font-size: 11.5px;
  transition: background 140ms var(--ease), color 140ms var(--ease), border-color 140ms var(--ease);
}

.res-tab:hover {
  color: var(--text);
}

.res-tab.active {
  background: var(--panel);
  border-color: var(--border);
  color: var(--text);
  box-shadow: var(--shadow-sm);
}

.res-tab :deep(svg) {
  opacity: 0.62;
  flex: none;
}

/* 工具栏 */
.ss-head {
  gap: 8px;
}

.ss-search {
  width: 320px;
  flex: none;
}

.ss-select {
  gap: 6px;
}

/* 搜索中提示：占位固定，别让工具栏在出现/消失时抖一下 */
.ss-searching {
  font-size: 12px;
  white-space: nowrap;
}

.ss-select .checkbox {
  width: 14px;
  height: 14px;
}

/* 会话表 */
.ss-row {
  grid-template-columns: 20px minmax(0, 1fr) 150px 62px 78px 56px;
}

.ss-row.on {
  background: var(--accent-soft);
}

/* 标题在窄列时省略；项目列单独展示，行内副行留给窄窗 */
.ss-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ss-project {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-4);
}

.ss-project-col {
  font-size: 10.5px;
}

.ss-size {
  font-size: 11.5px;
  color: var(--text-2);
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.ss-time {
  font-size: 11px;
  color: var(--text-4);
  font-variant-numeric: tabular-nums;
}

.ss-actions {
  display: flex;
  gap: 2px;
  justify-content: flex-end;
  opacity: 0;
  transition: opacity 120ms var(--ease);
}

.ag-row:hover .ss-actions {
  opacity: 1;
}

.ss-danger:hover {
  color: var(--danger);
}

.ss-nofile {
  font-size: 9.5px;
  color: var(--text-4);
  border: 1px solid var(--border);
  border-radius: 99px;
  padding: 0 6px;
  white-space: nowrap;
}

/* 窄窗：项目列收起（行内副行仍在） */
@media (max-width: 980px) {
  .ss-row {
    grid-template-columns: 20px minmax(0, 1fr) 62px 78px 56px;
  }

  .ss-row > :nth-child(3) {
    display: none;
  }

  .ss-search {
    width: 220px;
  }
}

/* 搜索结果 */
.ss-hit-head {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border-soft);
}

.ss-hit-count {
  font-size: 12.5px;
  font-weight: 550;
  color: var(--text);
}

.ss-hit-meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 9.5px;
  color: var(--text-4);
}

.ss-dot {
  color: var(--text-4);
}

.ss-hit {
  padding: 10px 14px;
  border-bottom: 1px solid var(--border-soft);
  transition: background 120ms var(--ease);
}

.ss-hit:hover {
  background: var(--panel-2);
}

.ss-hit-text {
  margin-top: 4px;
  font-size: 12.5px;
  line-height: 1.65;
  color: var(--text-2);
}

/* 空状态 */
.ss-empty {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: center;
  padding: 48px 20px;
  color: var(--text-3);
  font-size: 12px;
}

.ss-empty b {
  font-size: 13px;
  color: var(--text);
}

.ss-note {
  padding: 10px 14px;
  font-size: 10px;
  color: var(--text-4);
}

.ss-unsupported {
  border-top: 1px solid var(--border-soft);
  background: var(--panel-2);
  padding: 8px 14px 10px;
}

.ss-unsupported-head {
  font-size: 10px;
  font-weight: 650;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-4);
  margin-bottom: 4px;
}

.ss-unsupported-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  padding: 3px 0;
}

.ss-unsupported-reason {
  font-size: 10.5px;
  color: var(--text-4);
  line-height: 1.5;
}

/* 清理 */
.cleanup-pane {
  margin: 10px 20px 18px;
}

.cln-bar {
  gap: 10px;
}

.ss-cln-row {
  grid-template-columns: 20px minmax(0, 1fr) 62px 76px 56px;
}

.ss-cln-row.on {
  background: var(--accent-soft);
}

.ss-cln-row.dim {
  opacity: 0.55;
}

.ss-cln-row.dim:hover {
  background: transparent;
}

.ss-files {
  font-size: 11px;
  color: var(--text-4);
  font-variant-numeric: tabular-nums;
}

/* 只读清单 */
.ss-info {
  border-top: 1px solid var(--border);
  margin-top: 4px;
}

.ss-info-row {
  grid-template-columns: 20px minmax(0, 1fr) 62px minmax(120px, 1.4fr) 40px;
  background: var(--panel-2);
}

.ss-lock {
  display: grid;
  place-items: center;
  color: var(--text-4);
}

.ss-reason {
  font-size: 10.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.muted {
  color: var(--text-4);
}

.grow {
  flex: 1;
}
</style>
