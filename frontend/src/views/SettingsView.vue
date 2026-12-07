<script setup lang="ts">
import { computed, onMounted, provide, reactive, ref } from "vue";
import { confirmAction } from "@/lib/confirm";

import { useFocusTrap } from "@/composables/useFocusTrap";

import AppIcon from "@/components/AppIcon.vue";
import SettingsAppearance from "@/components/settings/SettingsAppearance.vue";
import SettingsMarkets from "@/components/settings/SettingsMarkets.vue";
import SettingsDistribute from "@/components/settings/SettingsDistribute.vue";
import SettingsAgents from "@/components/settings/SettingsAgents.vue";
import SettingsData from "@/components/settings/SettingsData.vue";
import SettingsAbout from "@/components/settings/SettingsAbout.vue";
import SettingsGeneral from "@/components/settings/SettingsGeneral.vue";
import ViewHead from "@/components/ViewHead.vue";
import MarketSources, { type MarketSource } from "@/components/MarketSources.vue";
import TrashManager from "@/components/TrashManager.vue";
import { APP_META } from "@/lib/app-meta";
import { brandTile } from "@/lib/icons";
import donateQr from "@/assets/donate-wechat.jpg";
import { APP_DIR_WIN, DB_FILE_WIN, VAULT_ROOT_WIN } from "@/lib/paths";
import { useUiStore, type Density, type DialogMode, type FontSize } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { loadMarketSources, marketSources, persistMarketSources } from "@/lib/market-sources";
import { checkUpdate as checkUpdateBackend, downloadUpdate as downloadUpdateBackend, exportBackup as exportBackupBackend, exportDiagnostics as exportDiagnosticsBackend, getAppConfig, importBackup as importBackupBackend, listTrashPage, openExternalURL, openPath, restoreTrash, runUpdate as runUpdateBackend, saveAppConfig, serviceErrorText, type AppConfigDTO, type DownloadedUpdate, type TrashItemDTO, type UpdateInfo } from "@/services/vault";

const ui = useUiStore();
const vault = useVault();

type SectionId = "general" | "appearance" | "markets" | "distribute" | "agents" | "data" | "about";

/** 设置分区与顺序 */
const sections: { id: SectionId; label: string; icon: string }[] = [
  { id: "general", label: "通用", icon: "settings" },
  { id: "appearance", label: "外观", icon: "palette" },
  { id: "markets", label: "市场源", icon: "market" },
  { id: "distribute", label: "分发策略", icon: "distribute" },
  { id: "agents", label: "Agent", icon: "plug" },
  { id: "data", label: "数据与备份", icon: "database" },
  { id: "about", label: "关于", icon: "info" },
];

const active = ref<SectionId>("appearance");

/** 设置页没有保存按钮：任何改动都即时写回，并给一条统一的 toast 反馈 */
const configReady = ref(false);

/** 保存全部设置；返回是否成功，供需要「先落盘再继续」的调用方判断。 */
const save = async (text = "已保存"): Promise<boolean> => {
  if (!configReady.value) {
    ui.toast("设置还在加载，请稍后再试", "warn");
    return false;
  }
  const cfg: AppConfigDTO = {
    promptRoot: settings.promptRoot,
    language: settings.language,
    startupBehavior: settings.startup,
    closeBehavior: settings.close,
    autoCheckUpdate: toggles.autoUpdate,
    theme: ui.theme,
    fontSize: ui.fontSize,
    density: ui.density,
    motion: ui.motion,
    dialogMode: ui.dialogMode,
    linkMode: vault.linkMode,
    distributeMode: settings.mode,
    conflictBehavior: settings.conflict,
    driftBehavior: settings.drift,
    ignoreRules: settings.ignore,
    batchAbort: toggles.batchAbort,
    agentImportMode: settings.agentImportMode,
    updateRepo: settings.updateRepo,
    updateMirrors: splitLines(settings.updateMirrors),
    updateManifests: splitLines(settings.updateManifests),
    marketAutoRefresh: toggles.marketRefresh,
    marketRefreshMinutes: settings.marketRefreshMinutes,
    logRetentionDays: settings.logRetentionDays,
    backupDir: settings.backupDir.trim(),
    backupKeep: settings.backupKeep,
    recommendUrl: settings.recommendUrl,
    promptTipsUrl: settings.promptTipsUrl,
  };
  const saved = await saveAppConfig(cfg);
  if (saved) {
    vault.setDistributeMode(settings.mode === "copy" ? "copy" : "link");
    vault.setAgentImportMode(settings.agentImportMode);
  }
  ui.toast(saved ? text : `保存失败：${serviceErrorText("后端不可用")}`, saved ? "ok" : "warn");
  return !!saved;
};

/* ---------------- 外观：主题 / 密度即时生效 ---------------- */

const densityOptions: { id: Density; label: string }[] = [
  { id: "compact", label: "紧凑" },
  { id: "cozy", label: "舒适" },
  { id: "roomy", label: "宽松" },
];

const fontOptions = ["12", "13", "14"];

const pickTheme = (id: string, name: string) => {
  ui.applyTheme(id);
  save(`已保存 · 主题：${name}`);
};

const pickDensity = (id: Density) => {
  ui.applyDensity(id);
  save(`已保存 · 信息密度：${densityOptions.find((d) => d.id === id)?.label ?? ""}`);
};

/* ---------------- 通用 ---------------- */

const toggles = reactive({
  autoUpdate: true,
  batchAbort: false,
  marketRefresh: true,
});

const flip = (key: keyof typeof toggles, label: string) => {
  toggles[key] = !toggles[key];
  save(`已保存 · ${label}：${toggles[key] ? "开" : "关"}`);
};

const settings = reactive({
  language: "zh",
  startup: "window",
  close: "ask",
  mode: "link",
  conflict: "ask",
  drift: "diff",
  ignore: ".git, node_modules, .DS_Store, .disabled-*",
  promptRoot: "~/.xin/prompts",
  agentImportMode: "ask" as "keep" | "link" | "ask",
  updateRepo: "",
  updateMirrors: "",
  updateManifests: "",
  marketRefreshMinutes: 30,
  logRetentionDays: 3,
  backupDir: "",
  backupKeep: 10,
  recommendUrl: "",
  promptTipsUrl: "",
});

const pickLinkMode = async (mode: "junction" | "symlink") => {
  const ok = await vault.setLinkMode(mode);
  save(ok ? `已保存 · 链接方式：${mode === "symlink" ? "Symlink" : "Junction"}` : "保存失败，链接方式未改变");
};

const loadConfig = async () => {
  let loaded = false;
  try {
    const cfg = await getAppConfig();
    if (!cfg) return;
    settings.language = cfg.language === "en" ? "en" : "zh";
    settings.startup = cfg.startupBehavior === "tray" ? "tray" : "window";
    settings.close = cfg.closeBehavior || "ask";
    settings.mode = cfg.distributeMode === "copy" ? "copy" : "link";
    vault.setDistributeMode(settings.mode === "copy" ? "copy" : "link");
    settings.conflict = cfg.conflictBehavior || "ask";
    settings.drift = cfg.driftBehavior || "diff";
    settings.ignore = cfg.ignoreRules || settings.ignore;
    settings.promptRoot = cfg.promptRoot || settings.promptRoot;
    settings.agentImportMode = cfg.agentImportMode === "keep" || cfg.agentImportMode === "link" ? cfg.agentImportMode : "ask";
    settings.updateRepo = cfg.updateRepo || "";
    settings.updateMirrors = (cfg.updateMirrors ?? []).join("\n");
    settings.updateManifests = (cfg.updateManifests ?? []).join("\n");
    vault.setAgentImportMode(settings.agentImportMode);
    toggles.autoUpdate = cfg.autoCheckUpdate;
    toggles.batchAbort = cfg.batchAbort;
    toggles.marketRefresh = cfg.marketAutoRefresh;
    settings.marketRefreshMinutes = cfg.marketRefreshMinutes || 30;
    settings.logRetentionDays = cfg.logRetentionDays || 3;
    settings.backupDir = cfg.backupDir || "";
    settings.backupKeep = cfg.backupKeep || 10;
    settings.recommendUrl = cfg.recommendUrl || "";
    settings.promptTipsUrl = cfg.promptTipsUrl || "";
    ui.applyDialogMode(cfg.dialogMode === "backdrop" ? "backdrop" : "modal");
    vault.linkMode = cfg.linkMode === "symlink" ? "symlink" : "junction";
    loaded = true;
  } finally {
    configReady.value = loaded;
  }
};

onMounted(() => {
  void loadConfig();
  void loadTrashStats();
});

const startupOptions = [
  { id: "window", label: "打开主窗口" },
  { id: "tray", label: "最小化到托盘" },
];

const closeOptions = [
  { id: "ask", label: "每次询问" },
  { id: "tray", label: "最小化到托盘" },
  { id: "quit", label: "直接退出" },
];

/** 字号：走界面 store，即时缩放整个界面 */
const onFontSize = (e: Event) => {
  const size = Number((e.target as HTMLSelectElement).value) as FontSize;
  ui.applyFontSize(size);
  save(`已保存 · 字体大小：${size} px`);
};

const onMotion = () => {
  ui.applyMotion(!ui.motion);
  save(`已保存 · 界面动效：${ui.motion ? "开" : "关"}`);
};

/** 弹窗模式：modal 必须显式关闭；backdrop 允许点空白关闭。 */
const dialogModeOptions = [
  { id: "modal" as DialogMode, label: "模态窗口", hint: "点击空白不关闭，必须先关掉弹窗" },
  { id: "backdrop" as DialogMode, label: "非模态窗口", hint: "点击窗口外空白即关闭弹窗" },
];

const pickDialogMode = (mode: DialogMode) => {
  if (ui.dialogMode === mode) return;
  ui.applyDialogMode(mode);
  save(`已保存 · 弹窗模式：${dialogModeOptions.find((o) => o.id === mode)?.label ?? mode}`);
};

const openDonate = () => { donateOpen.value = true; };

const shortcuts = [
  { action: "命令面板", keys: ["Ctrl", "K"] },
  { action: "导入技能", keys: ["Ctrl", "I"] },
  { action: "扫描", keys: ["Ctrl", "R"] },
];

/* ---------------- 关于 ---------------- */

const brand = brandTile(64);
const donateOpen = ref(false);
const donateEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => donateOpen.value), donateEl);

const checking = ref(false);
const downloading = ref(false);
const lastCheck = ref("");
const updateInfo = ref<UpdateInfo | null>(null);
const downloaded = ref<DownloadedUpdate | null>(null);

const splitLines = (value: string) =>
  value.split(/\r?\n/).map((item) => item.trim()).filter(Boolean);

const releaseURL = computed(() =>
  settings.updateRepo.trim() ? `https://github.com/${settings.updateRepo.trim()}/releases` : APP_META.releases,
);
const hasUpdateSource = computed(() =>
  !!releaseURL.value || splitLines(settings.updateMirrors).length > 0 || splitLines(settings.updateManifests).length > 0,
);

const updateNote = computed(() => {
  if (!hasUpdateSource.value) return "先填写更新仓库、加速前缀或自定义更新清单";
  if (!lastCheck.value) return "先检查是否存在新版本，再决定是否更新";
  const source = updateInfo.value?.source ? ` · 来源 ${updateInfo.value.source}` : "";
  if (updateInfo.value?.hasUpdate) return `上次检查：${lastCheck.value} · 发现 ${updateInfo.value.latest}${source}`;
  return `上次检查：${lastCheck.value} · 已经最新版${source}`;
});

const openGiteeMirror = async () => {
  const ok = await openExternalURL("https://gitee.com/xin-shu/xin-skill-vault/releases/new");
  if (!ok) ui.toast(`无法打开 Gitee：${serviceErrorText("请检查系统浏览器")}`, "warn");
};

const checkUpdate = async () => {
  if (checking.value || !hasUpdateSource.value) return;
  checking.value = true;
  const info = await checkUpdateBackend();
  checking.value = false;
  if (!info) {
    ui.toast(`检查更新失败：${serviceErrorText("请稍后重试")}`, "warn");
    return;
  }
  lastCheck.value = "刚刚";
  updateInfo.value = info;
  downloaded.value = null;
  if (info.hasUpdate) {
    ui.toast(`发现新版本 ${info.latest}${info.source ? `（${info.source}）` : ""}`, "info");
    if (!info.downloadUrl && info.url) {
      const opened = await openExternalURL(info.url);
      if (!opened) ui.toast(`无法打开更新页面：${serviceErrorText("请检查系统浏览器")}`, "warn");
    }
    return;
  }
  ui.toast(`已经最新版`, "ok");
};

const downloadUpdate = async () => {
  const info = updateInfo.value;
  if (!info?.downloadUrl || downloading.value) return;
  downloading.value = true;
  const result = await downloadUpdateBackend({ url: info.downloadUrl, name: info.assetName });
  downloading.value = false;
  if (!result) {
    ui.toast(`下载更新失败：${serviceErrorText("请稍后重试")}`, "warn");
    return;
  }
  downloaded.value = result;
  ui.toast(`更新包已下载：${result.name}`, "ok");
};

const runDownloadedUpdate = async () => {
  if (!downloaded.value) return;
  if (!(await confirmAction(`运行 ${downloaded.value.name}？安装程序会启动，应用随后退出。`, {
    title: "运行安装程序",
    confirmText: "运行",
  }))) return;
  const ok = await runUpdateBackend(downloaded.value.path);
  ui.toast(ok ? "安装程序已启动" : `无法启动安装程序：${serviceErrorText("请手动打开更新包")}`, ok ? "ok" : "warn");
};

/* ---------------- 市场源 ---------------- */

const sourcesOpen = ref(false);

const toggleSource = async (source: (typeof marketSources.value)[number]) => {
  const next = marketSources.value.map((s) => (s.id === source.id ? { ...s, enabled: !s.enabled } : s));
  await persistMarketSources(next);
  save(`已保存 · ${source.enabled ? "已停用" : "已启用"} ${source.name}`);
};

const onSourcesChange = async (next: MarketSource[]) => {
  await persistMarketSources(next);
  save("已保存 · 市场源");
};

const sourceKindLabel = (kind: string) => (kind === "skills.sh" ? "skills.sh" : "静态 JSON");

onMounted(() => { void loadMarketSources(); });


/* ---------------- 数据与备份 ---------------- */

/* 两条路径都是固定值，不提供修改入口 */
const repoPath = VAULT_ROOT_WIN;
const appDir = APP_DIR_WIN;
const dbFile = DB_FILE_WIN;

const rebuildIndex = async () => {
  const result = await vault.rebuildIndex();
  ui.toast(result ? `索引已重建 · ${result.total} 个技能` : "浏览器预览无法重建索引", result ? "ok" : "info");
};

const emptyTrash = async () => {
  const removed = await vault.emptyTrash();
  if (removed !== null) {
    trashItems.value = [];
    trashTotal.value = 0;
    await loadTrashStats();
  }
  ui.toast(removed === null ? "浏览器预览无法清空回收站" : `已清空回收站（${removed} 项）`, removed === null ? "info" : "ok");
};
const trashStats = ref({ count: 0, bytes: 0 });
const trashOpen = ref(false);
const trashItems = ref<TrashItemDTO[]>([]);
const trashTotal = ref(0);
const trashLoading = ref(false);
const trashPageSize = 20;

const formatBytes = (bytes: number) => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${(bytes / 1024 ** 3).toFixed(1)} GB`;
};

const openDir = async (which: "skills" | "data" | "prompts") => {
  const opened = await openPath(which);
  ui.toast(opened ? "已在资源管理器中打开" : "无法打开目录", opened ? "ok" : "warn");
};

const importBackup = async () => {
  if (!(await confirmAction("导入备份会覆盖当前配置、数据库与提示词文件；应用需要在重启后完成恢复。继续？", {
    title: "导入备份",
    confirmText: "继续导入",
    tone: "danger",
  }))) return;
  const result = await importBackupBackend();
  if (!result) {
    ui.toast(`无法导入备份：${serviceErrorText("请确认文件有效")}`, "warn");
    return;
  }
  if (!result.path) return;
  ui.toast("备份已导入，请重启 Xin Skill Vault 完成恢复", "ok");
};

const exportBackup = async () => {
  const result = await exportBackupBackend();
  if (!result) {
    ui.toast(`导出失败：${serviceErrorText("请查看日志")}`, "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(`备份已保存：${result.path}`, "ok");
};

const exportDiagnostics = async () => {
  const result = await exportDiagnosticsBackend();
  if (!result) {
    ui.toast(`导出失败：${serviceErrorText("请查看日志")}`, "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(`诊断包已保存：${result.path}`, "ok");
};

const loadTrashStats = async () => {
  const stats = await vault.loadTrashStats();
  if (stats) trashStats.value = stats;
};

const loadTrashPage = async (offset = 0, append = false) => {
  trashLoading.value = true;
  const page = await listTrashPage({ offset, limit: trashPageSize });
  trashLoading.value = false;
  if (!page) {
    ui.toast("无法读取回收站", "warn");
    return false;
  }
  const items = page.items ?? [];
  trashItems.value = append ? [...trashItems.value, ...items] : [...items];
  trashTotal.value = page.total;
  return true;
};

const openTrash = async () => {
  if (!(await loadTrashPage(0))) return;
  trashOpen.value = true;
};

const loadMoreTrash = async () => {
  if (trashLoading.value || trashItems.value.length >= trashTotal.value) return;
  await loadTrashPage(trashItems.value.length, true);
};

const restoreTrashItem = async (item: TrashItemDTO) => {
  const ok = await restoreTrash(item.name);
  if (!ok) {
    ui.toast(`恢复失败：${serviceErrorText("技能库已有同名技能或条目不可恢复")}`, "warn");
    return;
  }
  trashItems.value = trashItems.value.filter((x) => x.name !== item.name);
  trashTotal.value = Math.max(0, trashTotal.value - 1);
  if (!trashItems.value.length && trashTotal.value > 0) await loadTrashPage(0);
  await loadTrashStats();
  await vault.refreshFromBackend(true);
  ui.toast(`已恢复：${item.displayName || item.slug || item.name}`, "ok");
};
provide("settingsCtx", {
  ui, settings, toggles, vault, marketSources,
  densityOptions, fontOptions, pickTheme, pickDensity, onFontSize, onMotion,
  dialogModeOptions, pickDialogMode,
  sourceKindLabel, toggleSource,
  pickLinkMode, flip,
  repoPath, appDir, dbFile, trashStats, formatBytes, openDir,
  importBackup, exportBackup, exportDiagnostics, rebuildIndex,
  openTrash, emptyTrash, serviceErrorText,
  APP_META, brand, releaseURL, updateNote, hasUpdateSource, checking, updateInfo, downloading, downloaded, checkUpdate, downloadUpdate, runDownloadedUpdate, openGiteeMirror, openDonate,
  startupOptions, closeOptions, shortcuts, save,
});

</script>

<template>
  <div class="view settings-page">
    <ViewHead>所有配置保存在本地 · 修改即时生效</ViewHead>

    <div class="set-wrap">
      <div class="set-nav">
        <button
          v-for="s in sections"
          :key="s.id"
          class="set-nav-item"
          :class="{ active: active === s.id }"
          type="button"
          :data-tip="`${s.label}设置`"
          @click="active = s.id"
              :aria-label="`${s.label}设置`">
          <AppIcon :name="s.icon" :size="14" /> {{ s.label }}
        </button>
      </div>

      <div class="set-panel">
        <SettingsAppearance v-if="active === 'appearance'" />

        <SettingsMarkets v-else-if="active === 'markets'" />

        <SettingsDistribute v-else-if="active === 'distribute'" />

        <SettingsAgents v-else-if="active === 'agents'" />

        <SettingsData v-else-if="active === 'data'" />

        <SettingsAbout v-else-if="active === 'about'" />

        <SettingsGeneral v-else />
      </div>
    </div>

    <TrashManager
      :open="trashOpen"
      :items="trashItems"
      :total="trashTotal"
      :loading="trashLoading"
      @close="trashOpen = false"
      @restore="restoreTrashItem"
      @load-more="loadMoreTrash"
    />

    <MarketSources
      :open="sourcesOpen"
      :sources="marketSources"
      @close="sourcesOpen = false"
      @change="onSourcesChange"
    />

    <Teleport to="body">
      <div v-if="donateOpen" class="overlay" @click.self="donateOpen = false">
        <div ref="donateEl" class="modal donate-modal" role="dialog" aria-modal="true" aria-label="微信支付打赏" tabindex="-1" @keydown.esc="donateOpen = false">
          <div class="modal-head">
            <div>
              <h3>微信支付打赏</h3>
              <p>扫码支持作者继续打磨这个工具。</p>
            </div>
            <button class="icon-btn sm" type="button" aria-label="关闭" @click="donateOpen = false">
              <AppIcon name="x" :size="15" />
            </button>
          </div>
          <div class="modal-body donate-body">
            <img :src="donateQr" class="donate-qr" alt="微信支付打赏二维码" />
            <p class="donate-note">微信扫码打赏 · 感谢支持</p>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style>
/* 设置页的控件宽度都写在具名类里：.set-row .input 会统一给 260px，
   这里的两级选择器（.sr-ctl 内）保证能压过它。 */
.settings-page .sr-ctl .font-size-select {
  width: 120px;
}

.settings-page .sr-ctl .mode-select {
  width: 160px;
}

.settings-page .sr-ctl .prompt-root {
  width: 260px;
  font-size: 10.5px;
}

/* 这一行右边还要摆「选择」「清空」两个按钮，输入框让出空间并允许继续压缩 */
.settings-page .sr-ctl .backup-dir {
  width: 200px;
  min-width: 90px;
  flex: 0 1 auto;
  font-size: 10.5px;
}

.settings-page .sr-ctl .backup-keep {
  width: 72px;
  text-align: center;
}

.settings-page .sr-ctl .lang-select {
  width: 140px;
}

/* 路径与 URL 用等宽小字 */
.settings-page .path-mono {
  font-size: 10.5px;
}

.settings-page .add-market {
  margin-top: 10px;
}

.settings-page .path-note {
  display: block;
  font-size: 10.5px;
  color: var(--text-3);
}


/* ---------- 关于 ---------- */
.settings-page .about-hero {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 16px;
  margin-bottom: 20px;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: linear-gradient(135deg, var(--panel), var(--panel-2));
}

.settings-page .about-logo {
  flex: none;
  display: inline-grid;
}

.settings-page .about-copy {
  min-width: 0;
}

.settings-page .about-name {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.settings-page .about-tagline {
  margin: 3px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-2);
}

.settings-page .about-badges {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 8px;
}

.settings-page .about-link {
  text-decoration: none;
}

.settings-page .about-spin {
  display: inline-grid;
  animation: aboutSpin 0.9s linear infinite;
}

@keyframes aboutSpin {
  to {
    transform: rotate(360deg);
  }
}

.donate-modal {
  width: 360px;
}

.donate-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 16px;
}

/* 收款码按「能扫出来」的尺寸显示，不铺满原图；高度跟着视口收，保持比例 */
.donate-qr {
  width: min(300px, 42vh, calc(100vw - 96px));
  height: auto;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: #fff;
}

.donate-note {
  margin: 0;
  font-size: 10.5px;
  line-height: 1.6;
  color: var(--text-3);
  text-align: center;
}

.settings-page .update-repo { width: 190px; }
.settings-page .sr-ctl-textarea { align-items: stretch; }
.settings-page .update-lines { width: 280px; min-height: 62px; resize: vertical; line-height: 1.5; }
</style>
