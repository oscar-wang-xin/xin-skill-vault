<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { useRouter } from "vue-router";

import AppIcon from "@/components/AppIcon.vue";
import FlowStage from "@/components/FlowStage.vue";
import { APP_META } from "@/lib/app-meta";
import { loadMarketUpdates, type MarketUpdate } from "@/lib/market-updates";
import type { Skill } from "@/lib/types";
import { checkUpdate, downloadUpdate as downloadUpdateBackend, openExternalURL, runUpdate as runUpdateBackend, serviceErrorText, type UpdateInfo } from "@/services/vault";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";

const ui = useUiStore();
const vault = useVault();
const router = useRouter();

const goLibrary = () => {
  void router.push("/library");
};

const skills = computed<Skill[]>(() => vault.skills);

/** "184 KB" → 字节数，用于真实统计仓库体积 */
const bytesOf = (size?: string) => {
  const m = /([\d.]+)\s*(B|KB|MB|GB)/i.exec(size || "");
  if (!m) return 0;
  const n = Number.parseFloat(m[1]);
  const unit = m[2].toUpperCase();
  const base = unit === "GB" ? 1024 ** 3 : unit === "MB" ? 1024 ** 2 : unit === "KB" ? 1024 : 1;
  return Number.isFinite(n) ? n * base : 0;
};

const volumeMB = computed(() => {
  const bytes = skills.value.reduce((sum, s) => sum + bytesOf(s.size), 0);
  return (bytes / 1024 ** 2).toFixed(1);
});

const updates = ref<MarketUpdate[]>([]);
const updatesLoading = ref(false);
const updating = ref("");
const updateInfo = ref<UpdateInfo | null>(null);
const checkingVersion = ref(false);
const applyingUpdate = ref(false);

const updateCount = computed(() => updates.value.length);
const releaseNotes = APP_META.releaseNotes;

const metrics = computed(() => {
  const all = skills.value;
  const distributed = all.filter((s) => (s.agents || []).length > 0).length;
  return [
    { label: "技能库", value: all.length, foot: "唯一原件", icon: "library" },
    { label: "已分发", value: distributed, foot: `${vault.agents.filter((a) => a.detected).length} 个 Agent 接收`, icon: "distribute" },
    {
      label: "可更新",
      value: updatesLoading.value ? "…" : updateCount.value,
      foot: updateCount.value ? "市场有可用版本" : "没有更新",
      icon: "download",
    },
    { label: "仓库体积", value: volumeMB.value, unit: "MB", foot: "上限 512 MB", icon: "database" },
  ];
});

const refreshUpdates = async () => {
  if (!vault.backendLoaded || updatesLoading.value) return;
  updatesLoading.value = true;
  try {
    updates.value = await loadMarketUpdates(skills.value);
  } finally {
    updatesLoading.value = false;
  }
};

const checkVersionUpdate = async () => {
  if (checkingVersion.value) return;
  checkingVersion.value = true;
  const info = await checkUpdate();
  checkingVersion.value = false;
  if (!info) {
    ui.toast(`检查更新失败：${serviceErrorText("请稍后重试")}`, "warn");
    return;
  }
  updateInfo.value = info;
  if (info.hasUpdate) ui.toast(`发现新版本 ${info.latest}`, "info");
  else ui.toast(`当前已是最新版本 v${info.current}`, "ok");
};

const applyUpdate = async (entry: MarketUpdate) => {
  if (updating.value) return;
  updating.value = entry.item.id;
  const ok = await vault.updateMarketItem(entry.item);
  updating.value = "";
  if (!ok) {
    ui.toast(`更新失败：${serviceErrorText(entry.skill.name)}`, "warn");
    return;
  }
  ui.toast(`已更新 ${entry.skill.name}`, "ok");
  await refreshUpdates();
};

const applyVersionUpdate = async () => {
  const info = updateInfo.value;
  if (!info?.hasUpdate || applyingUpdate.value) return;
  if (!info.downloadUrl) {
    if (info.url) {
      const opened = await openExternalURL(info.url);
      ui.toast(opened ? "当前更新源没有直接安装包，已打开下载页" : `无法打开更新页面：${serviceErrorText("请检查系统浏览器")}`, opened ? "info" : "warn");
    } else {
      ui.toast("当前更新源没有提供下载地址", "warn");
    }
    return;
  }
  if (!(await confirmAction(`下载并安装 v${info.latest}？安装完成后应用会重启。`, {
    title: "安装更新",
    confirmText: "下载并安装",
  }))) return;
  applyingUpdate.value = true;
  const pkg = await downloadUpdateBackend({ url: info.downloadUrl, name: info.assetName });
  if (!pkg) {
    applyingUpdate.value = false;
    ui.toast(`下载更新失败：${serviceErrorText("请稍后重试")}`, "warn");
    return;
  }
  const started = await runUpdateBackend(pkg.path);
  applyingUpdate.value = false;
  if (!started) {
    ui.toast(`启动安装程序失败：${serviceErrorText("请手动运行更新包")}`, "warn");
    return;
  }
  ui.toast("安装程序已启动，应用即将重启", "ok");
};

const loadOverview = () => {
  if (!vault.backendLoaded) return;
  void refreshUpdates();
};
onMounted(loadOverview);
watch(() => vault.backendLoaded, (loaded) => {
  if (loaded) loadOverview();
});
watch(
  () => skills.value.map((skill) => `${skill.slug}:${skill.version}`).join("|"),
  () => { if (vault.backendLoaded) void refreshUpdates(); },
);

const scanAgents = async () => {
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  ui.toast("已刷新 Agent 差异与本机探测结果", "ok");
  await router.push("/library");
};
</script>

<template>
  <div class="view">
    <div class="ov-scroll">
    <section class="hero">
      <div class="hero-copy">
        <p class="eyebrow-line">LOCAL-FIRST SKILL VAULT</p>
        <h2 class="hero-title">一份技能，<span>所有 Agent 共用。</span></h2>
        <p class="hero-sub">
          技能库是唯一原件，Agent 目录只接收链接或复制件。改一处、处处生效，删错了还能从回收站拿回来。
        </p>
        <div class="hero-actions">
          <button class="btn primary" type="button" data-tip="打开技能库，选择技能后分发" @click="goLibrary">
            <AppIcon name="distribute" :size="14" /> 分发技能
          </button>
          <button class="btn" type="button" data-tip="扫描本机所有 Agent 的技能目录" @click="scanAgents">
            <AppIcon name="scan" :size="14" /> 扫描本机
          </button>
          <button class="btn" type="button" :disabled="checkingVersion" data-tip="手动检查软件版本更新" @click="checkVersionUpdate">
            <span :class="checkingVersion ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
            {{ checkingVersion ? "检查中…" : "检查更新" }}
          </button>
          <span class="hero-version">v{{ APP_META.version }}</span>
          <button v-if="updateInfo?.hasUpdate" class="btn version-update" type="button" :disabled="applyingUpdate" data-tip="下载并安装新版本，完成后重启应用" @click="applyVersionUpdate">
            {{ applyingUpdate ? "更新中…" : "立即更新" }}
          </button>
        </div>
      </div>
      <div class="hero-figure">
        <FlowStage :skills="vault.skills" :agents="vault.agents" :link-mode="vault.linkMode" />
      </div>
    </section>

    <section class="telemetry">
      <div v-for="m in metrics" :key="m.label" class="metric">
        <div class="metric-label">
          <AppIcon :name="m.icon" :size="13" />{{ m.label }}
        </div>
        <div class="metric-value-row">
          <span class="metric-value">{{ m.value }}</span>
          <span v-if="m.unit" class="metric-unit">{{ m.unit }}</span>
        </div>
        <div class="metric-foot">{{ m.foot }}</div>
      </div>
    </section>

    <div class="lower">
      <section class="panel">
        <div class="panel-head">
          <div>
            <h3>可更新</h3>
            <p>{{ updatesLoading ? "正在检查市场版本…" : "市场里有可用版本的已安装技能" }}</p>
          </div>
          <button class="btn sm" type="button" :disabled="updatesLoading" data-tip="重新检查市场源" @click="refreshUpdates">刷新</button>
        </div>
        <ul class="attn update-list">
          <li v-if="updatesLoading" class="feed-empty">正在检查市场更新…</li>
          <li v-else-if="!updates.length" class="feed-empty">没有可更新的技能</li>
          <li v-for="entry in updates" :key="entry.item.id" class="update-row">
            <span class="attn-dot warn"></span>
            <div class="attn-main">
              <b>{{ entry.skill.name }}</b>
              <small>v{{ entry.skill.version }} → v{{ entry.item.version }}</small>
            </div>
            <button
              class="btn sm"
              type="button"
              :disabled="updating === entry.item.id"
              :data-tip="`更新 ${entry.skill.name}`"
              @click="applyUpdate(entry)"
            >
              {{ updating === entry.item.id ? "更新中…" : "更新" }}
            </button>
          </li>
        </ul>
      </section>

      <section class="panel">
        <div class="panel-head">
          <div>
            <h3>版本说明</h3>
            <p>当前 v{{ APP_META.version }} 的更新内容</p>
          </div>
          <span class="panel-meta">本版本</span>
        </div>
        <ul class="release-notes">
          <li v-for="(note, index) in releaseNotes" :key="note">
            <span>{{ String(index + 1).padStart(2, "0") }}</span>
            <p>{{ note }}</p>
          </li>
        </ul>
      </section>
    </div>
    </div>
  </div>
</template>

<style scoped>
/* 内容区自己滚动，并与顶栏/侧栏留出呼吸位 */
.ov-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 18px 22px 44px;
}

.hero {
  display: flex;
  flex-direction: column;
  margin-bottom: 18px;
}

.hero-copy {
  max-width: 640px;
  margin-bottom: 16px;
}

.hero-figure {
  width: 100%;
}

.vault-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
}

.vault-summary div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.vault-summary span {
  font-size: 10.5px;
  color: var(--text-3);
}

.vault-summary b {
  font: 600 22px/1 var(--mono);
}



.eyebrow-line {
  margin: 0 0 10px;
  font: 600 10.5px/1.4 var(--mono);
  letter-spacing: 0.14em;
  color: var(--text-4);
}

.hero-title {
  margin: 0;
  font-size: 34px;
  line-height: 1.15;
  letter-spacing: -0.035em;
  font-weight: 680;
  color: var(--text);
}

.hero-title span {
  color: var(--text-4);
}

.hero-sub {
  margin: 12px 0 18px;
  max-width: 34em;
  font-size: 13px;
  line-height: 1.65;
  color: var(--text-2);
}

.hero-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.hero-version {
  padding: 0 7px;
  font: 500 10.5px/24px var(--mono);
  color: var(--text-3);
}

.version-update {
  border-color: var(--warning);
  color: var(--warning);
  background: var(--warning-soft);
}

.telemetry {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.metric {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 13px 14px 12px;
}

.metric-label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--text-3);
}

.metric-value-row {
  display: flex;
  align-items: baseline;
  gap: 3px;
  margin-top: 6px;
}

.metric-value {
  font-size: 27px;
  font-weight: 660;
  line-height: 1.1;
  letter-spacing: -0.03em;
}

.metric-unit {
  font-size: 12px;
  color: var(--text-4);
}

.metric-foot {
  margin-top: 5px;
  font-size: 11px;
  color: var(--text-4);
}

.lower {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}

.panel {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 14px 15px 6px;
}

.panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border-soft);
}

.panel-head h3 {
  margin: 0;
  font-size: 12.5px;
  font-weight: 620;
}

.panel-head p {
  margin: 3px 0 0;
  font-size: 11px;
  color: var(--text-4);
}

.panel-meta {
  font-size: 11px;
  color: var(--text-4);
}

.attn,
.feed {
  list-style: none;
  margin: 0;
  padding: 0;
}

.attn li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 2px;
  border-bottom: 1px solid var(--border-soft);
  cursor: pointer;
}

.attn li:last-child,
.feed-empty {
  padding: 16px 12px;
  color: var(--text-4);
  font-size: 11.5px;
  line-height: 1.6;
}

.feed li:last-child {
  border-bottom: 0;
}

.attn-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}

.attn-dot.warn {
  background: var(--warning);
}

.attn-dot.muted {
  background: var(--text-4);
}

.attn-main {
  min-width: 0;
  flex: 1;
}

.attn-main b {
  display: block;
  font-size: 12px;
  font-weight: 560;
  font-family: var(--mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attn-main small {
  display: block;
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--text-4);
}

.attn-go {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  font-size: 10.5px;
  color: var(--text-4);
  flex: none;
}

.feed li {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: baseline;
  padding: 9px 2px;
  border-bottom: 1px solid var(--border-soft);
}

.feed-time {
  font: 500 10.5px/1.5 var(--mono);
  color: var(--text-4);
}

.feed-main b {
  display: block;
  font-size: 12px;
  font-weight: 550;
}

.feed-main small {
  display: block;
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--text-4);
}

.feed-state {
  font-size: 10px;
  padding: 1px 7px;
  border-radius: 999px;
  white-space: nowrap;
}

.feed-state.ok {
  background: var(--success-soft);
  color: var(--success);
}

.feed-state.warn {
  background: var(--warning-soft);
  color: var(--warning);
}



.attn-more {
  margin: 8px 2px 0;
  font-size: 10.5px;
  color: var(--text-3);
}

.update-list .update-row {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: default;
}
.update-list .update-row .btn {
  flex: none;
}
.release-notes {
  list-style: none;
  margin: 0;
  padding: 0;
}
.release-notes li {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  gap: 8px;
  padding: 8px 2px;
  border-bottom: 1px solid var(--border-soft);
}
.release-notes li:last-child { border-bottom: 0; }
.release-notes li > span {
  font: 500 10.5px/1.6 var(--mono);
  color: var(--accent);
}
.release-notes p {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.65;
  color: var(--text-2);
}


@media (max-width: 700px) {
  .telemetry { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .lower { grid-template-columns: minmax(0, 1fr); }
}

</style>
