<script setup lang="ts">
import { t, type MessageKey } from "@/i18n";
import { themeKey } from "@/lib/theme-keys";

import { computed, onMounted, provide, reactive, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { confirmAction } from "@/lib/confirm";
import { openExternalWithToast } from "@/lib/external-link";
import { createSerializedSave } from "@/lib/serialized-save";

import { useFocusTrap } from "@/composables/useFocusTrap";

import AppIcon from "@/components/AppIcon.vue";
import SettingsAppearance from "@/components/settings/SettingsAppearance.vue";
import SettingsDistribute from "@/components/settings/SettingsDistribute.vue";
import SettingsAgents from "@/components/settings/SettingsAgents.vue";
import SettingsData from "@/components/settings/SettingsData.vue";
import SettingsAbout from "@/components/settings/SettingsAbout.vue";
import SettingsGeneral from "@/components/settings/SettingsGeneral.vue";
import SettingsMcp from "@/components/settings/SettingsMcp.vue";
import SettingsHelper from "@/components/settings/SettingsHelper.vue";
import ViewHead from "@/components/ViewHead.vue";
import TrashManager from "@/components/TrashManager.vue";
import { APP_META } from "@/lib/app-meta";
import { brandTile } from "@/lib/icons";
import donateQr from "@/assets/donate-wechat.jpg";
import { APP_DIR_WIN, DB_FILE_WIN, VAULT_ROOT_WIN } from "@/lib/paths";
import { useFeatureStore } from "@/stores/features";
import { useUiStore, type Density, type DialogMode, type FontSize } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { checkUpdate as checkUpdateBackend, downloadUpdate as downloadUpdateBackend, exportBackup as exportBackupBackend, exportDiagnostics as exportDiagnosticsBackend, getAppConfig, getRuntimePlatform, importBackup as importBackupBackend, listTrashPage, openPath, restoreTrash, runUpdate as runUpdateBackend, saveAppConfig, serviceErrorText, type AppConfigDTO, type DownloadedUpdate, type TrashItemDTO, type UpdateInfo } from "@/services/vault";

const ui = useUiStore();
const vault = useVault();
const features = useFeatureStore();

type SectionId = "general" | "appearance" | "distribute" | "agents" | "mcp" | "helper" | "data" | "about";

/** 设置分区与顺序 */
const allSections: { id: SectionId; key: MessageKey; icon: string }[] = [
  { id: "general", key: "settings.general", icon: "settings" },
  { id: "appearance", key: "settings.appearance", icon: "palette" },
  { id: "distribute", key: "settings.distribution_strategy", icon: "distribute" },
  { id: "agents", key: "settings.agent", icon: "plug" },
  { id: "mcp", key: "settings.mcp", icon: "terminal" },
  { id: "helper", key: "settings.helper", icon: "helper" },
  { id: "data", key: "settings.data_and_backup", icon: "database" },
  { id: "about", key: "settings.about", icon: "info" },
];

const active = ref<SectionId>("appearance");

// 浮动栏（xin-helper）只支持 Windows：其它平台把「设置 → 浮动栏」整个藏掉。
const helperSupported = ref(/Windows/i.test(navigator.userAgent));
void getRuntimePlatform().then((p) => {
  if (!p) return;
  helperSupported.value = p === "windows";
  if (!helperSupported.value && active.value === "helper") active.value = "appearance";
});
const sections = computed(() => allSections.filter((s) => s.id !== "helper" || helperSupported.value));

const route = useRoute();
/** 路由上的 ?section=helper 之类的值（托盘「配置」用它直达某个分区） */
const sectionFromRoute = (): SectionId | null => {
  const s = typeof route.query.section === "string" ? route.query.section : "";
  return sections.value.some((x) => x.id === s) ? (s as SectionId) : null;
};
watch(
  () => route.query.section,
  () => {
    const s = sectionFromRoute();
    if (s) active.value = s;
  },
);

/** 设置页没有保存按钮：任何改动都即时写回，并给一条统一的 toast 反馈 */
const configReady = ref(false);

/** 用当前本地状态拼一份完整配置；「跟随系统」时写回用户手动选的主题，不写系统主题。 */
const buildConfig = (): AppConfigDTO => ({
  promptRoot: settings.promptRoot,
  language: settings.language,
  startupBehavior: settings.startup,
  closeBehavior: settings.close,
  autoCheckUpdate: toggles.autoUpdate,
  theme: ui.themeMode === "system" ? ui.manualTheme : ui.theme,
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
  trashRetentionDays: settings.trashRetentionDays,
  backupDir: settings.backupDir.trim(),
  backupKeep: settings.backupKeep,
  autoBackupDaily: settings.autoBackupDaily,
  recommendUrl: settings.recommendUrl,
  promptTipsUrl: settings.promptTipsUrl,
  disableRecommend: settings.disableRecommend,
  disablePromptTips: settings.disablePromptTips,
  mcpAllowWrite: settings.mcpAllowWrite,
});

/** 写一次配置；返回是否成功，失败时给 toast。 */
const writeConfig = async (text: string): Promise<boolean> => {
  const saved = await saveAppConfig(buildConfig());
  if (saved) {
    features.apply(saved);
    vault.setDistributeMode(settings.mode === "copy" ? "copy" : "link");
    vault.setAgentImportMode(settings.agentImportMode);
  }
  ui.toast(saved ? text : t("settings.save_failed", { error: serviceErrorText(t("settings.backend_is_unavailable")) }), saved ? "ok" : "warn");
  return !!saved;
};

// 连续改设置会并发发出多份「整份配置」写：完成顺序不保证，旧快照后落盘就会盖掉新状态。
// 串行化本身收在 lib/serialized-save（可以单测），这里只决定「写什么、怎么写」。
const serializedSave = createSerializedSave<string>(writeConfig);

/** 保存全部设置；返回是否成功，供需要「先落盘再继续」的调用方判断。 */
const save = (text = t("settings.saved")): Promise<boolean> => {
  if (!configReady.value) {
    ui.toast(t("settings.settings_are_still_loading_please_try_again_later"), "warn");
    return Promise.resolve(false);
  }
  return serializedSave.run(text);
};

/* ---------------- 外观：主题 / 密度即时生效 ---------------- */

const densityOptions: { id: Density; key: MessageKey }[] = [
  { id: "compact", key: "settings.compact" },
  { id: "cozy", key: "settings.comfortable" },
  { id: "roomy", key: "settings.loose" },
];

const fontOptions = ["12", "13", "14"];

const pickTheme = (id: string) => {
  // applyTheme 默认按手动处理：点主题卡就是退出「跟随系统」。
  ui.applyTheme(id);
  void save(t("settings.saved_theme", { name: t(themeKey(id)) }));
};

const onThemeMode = (mode: "manual" | "system") => {
  if (mode === ui.themeMode) return;
  ui.setThemeMode(mode);
  void save(
    mode === "system"
      ? t("settings.follow_system_theme_on")
      : t("settings.follow_system_theme_off"),
  );
};

const pickDensity = (id: Density) => {
  ui.applyDensity(id);
  const option = densityOptions.find((item) => item.id === id);
  void save(t("settings.saved_density", { label: option ? t(option.key) : id }));
};

/* ---------------- 通用 ---------------- */

const toggles = reactive({
  autoUpdate: true,
  batchAbort: false,
  marketRefresh: true,
});

const flip = (key: keyof typeof toggles, labelKey: MessageKey) => {
  toggles[key] = !toggles[key];
  void save(
    t("settings.saved_toggle", {
      label: t(labelKey),
      state: t(toggles[key] ? "settings.on" : "settings.off"),
    }),
  );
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
  trashRetentionDays: 0,
  backupDir: "",
  backupKeep: 10,
  autoBackupDaily: false,
  recommendUrl: "",
  promptTipsUrl: "",
  disableRecommend: false,
  disablePromptTips: false,
  mcpAllowWrite: false,
});

const pickLinkMode = async (mode: "junction" | "symlink") => {
  const ok = await vault.setLinkMode(mode);
  void save(ok ? t("settings.saved_link_mode", { mode: mode === "symlink" ? "Symlink" : "Junction" }) : t("settings.failed_to_save_the_link_method_has_not_changed"));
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
    settings.trashRetentionDays = cfg.trashRetentionDays ?? 0;
    settings.backupDir = cfg.backupDir || "";
    settings.backupKeep = cfg.backupKeep || 10;
    settings.autoBackupDaily = Boolean(cfg.autoBackupDaily);
    settings.recommendUrl = cfg.recommendUrl || "";
    settings.promptTipsUrl = cfg.promptTipsUrl || "";
    settings.disableRecommend = Boolean(cfg.disableRecommend);
    settings.disablePromptTips = Boolean(cfg.disablePromptTips);
    settings.mcpAllowWrite = Boolean(cfg.mcpAllowWrite);
    features.apply(cfg);
    ui.applyDialogMode(cfg.dialogMode === "backdrop" ? "backdrop" : "modal");
    vault.linkMode = cfg.linkMode === "symlink" ? "symlink" : "junction";
    loaded = true;
  } finally {
    configReady.value = loaded;
  }
};

onMounted(() => {
  const s0 = sectionFromRoute();
  if (s0) active.value = s0;
  void loadConfig();
  void loadTrashStats();
});

const startupOptions: { id: string; key: MessageKey }[] = [
  { id: "window", key: "settings.open_main_window" },
  { id: "tray", key: "settings.minimize_to_tray" },
];

const closeOptions: { id: string; key: MessageKey }[] = [
  { id: "ask", key: "settings.ask_each_time" },
  { id: "tray", key: "settings.minimize_to_tray" },
  { id: "quit", key: "settings.exit_directly" },
];

/** 字号：走界面 store，即时缩放整个界面 */
const onFontSize = (e: Event) => {
  const size = Number((e.target as HTMLSelectElement).value) as FontSize;
  ui.applyFontSize(size);
  void save(t("settings.saved_font_size", { size }));
};

const onMotion = () => {
  ui.applyMotion(!ui.motion);
  void save(t("settings.saved_motion", { state: t(ui.motion ? "settings.on" : "settings.off") }));
};

/** 弹窗模式：modal 必须显式关闭；backdrop 允许点空白关闭。 */
const dialogModeOptions: { id: DialogMode; key: MessageKey; hintKey: MessageKey }[] = [
  { id: "modal", key: "settings.modal", hintKey: "settings.clicking_outside_does_nothing_close_the_dialog_first" },
  { id: "backdrop", key: "settings.non_modal", hintKey: "settings.clicking_outside_the_dialog_closes_it" },
];

const pickDialogMode = (mode: DialogMode) => {
  if (ui.dialogMode === mode) return;
  ui.applyDialogMode(mode);
  const option = dialogModeOptions.find((item) => item.id === mode);
  void save(t("settings.saved_dialog_mode", { label: option ? t(option.key) : mode }));
};

const openDonate = () => { donateOpen.value = true; };

const shortcuts: { key: MessageKey; keys: string[] }[] = [
  { key: "settings.command_panel", keys: ["Ctrl", "K"] },
  { key: "settings.import_skills", keys: ["Ctrl", "I"] },
  { key: "settings.scan", keys: ["Ctrl", "R"] },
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
  if (!hasUpdateSource.value) return t("settings.no_update_source_is_available");
  if (!lastCheck.value) return t("settings.check_for_a_newer_version_before_deciding_to_update");
  const source = updateInfo.value?.source ? t("settings.update_source_suffix", { source: updateInfo.value.source }) : "";
  if (updateInfo.value?.hasUpdate) return t("settings.update_checked_found", { time: lastCheck.value, version: updateInfo.value.latest ?? "", source });
  return t("settings.update_checked_latest", { time: lastCheck.value ?? "", source });
});

const openGiteeMirror = async () => {
  await openExternalWithToast(
    "https://gitee.com/xin-shu/xin-skill-vault/releases/new",
    (text, tone) => ui.toast(text, tone ?? "warn"),
    t("settings.gitee_failed", { error: serviceErrorText(t("settings.please_check_the_system_browser")) }),
  );
};

const checkUpdate = async () => {
  if (checking.value || !hasUpdateSource.value) return;
  checking.value = true;
  const info = await checkUpdateBackend();
  checking.value = false;
  if (!info) {
    ui.toast(t("settings.update_check_failed", { error: serviceErrorText(t("settings.please_try_again_later")) }), "warn");
    return;
  }
  lastCheck.value = t("settings.just");
  updateInfo.value = info;
  downloaded.value = null;
  if (info.hasUpdate) {
    ui.toast(t("settings.update_found", { version: info.latest ?? "", source: info.source ? ` (${info.source})` : "" }), "info");
    if (!info.downloadUrl && info.url) {
      await openExternalWithToast(
        info.url,
        (text, tone) => ui.toast(text, tone ?? "warn"),
        t("settings.update_page_failed", { error: serviceErrorText(t("settings.please_check_the_system_browser")) }),
      );
    }
    return;
  }
  ui.toast(t("settings.already_latest"), "ok");
};

const downloadUpdate = async () => {
  const info = updateInfo.value;
  if (!info?.downloadUrl || downloading.value) return;
  downloading.value = true;
  const result = await downloadUpdateBackend({ url: info.downloadUrl, name: info.assetName });
  downloading.value = false;
  if (!result) {
    ui.toast(t("settings.download_failed", { error: serviceErrorText(t("settings.please_try_again_later")) }), "warn");
    return;
  }
  downloaded.value = result;
  ui.toast(t("settings.update_downloaded", { name: result.name }), "ok");
};

const runDownloadedUpdate = async () => {
  if (!downloaded.value) return;
  if (!(await confirmAction(t("settings.run_installer_confirm", { name: downloaded.value.name }), {
    title: t("settings.run_the_installer"),
    confirmText: t("settings.run"),
  }))) return;
  const ok = await runUpdateBackend(downloaded.value.path);
  ui.toast(ok ? t("settings.the_installer_has_started") : t("settings.installer_failed", { error: serviceErrorText(t("settings.please_open_the_update_package_manually")) }), ok ? "ok" : "warn");
};

/* ---------------- 数据与备份 ---------------- */

/* 两条路径都是固定值，不提供修改入口 */
const repoPath = VAULT_ROOT_WIN;
const appDir = APP_DIR_WIN;
const dbFile = DB_FILE_WIN;

const rebuildIndex = async () => {
  const result = await vault.rebuildIndex();
  ui.toast(result ? t("settings.index_rebuilt", { count: result.total }) : t("settings.browser_preview_cannot_reindex"), result ? "ok" : "info");
};

const emptyTrash = async () => {
  const removed = await vault.emptyTrash();
  if (removed !== null) {
    trashItems.value = [];
    trashTotal.value = 0;
    await loadTrashStats();
  }
  ui.toast(removed === null ? t("settings.browser_preview_cannot_clear_the_recycle_bin") : t("settings.trash_emptied", { count: removed }), removed === null ? "info" : "ok");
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
  ui.toast(opened ? t("settings.opened_in_the_resource_manager") : t("settings.unable_to_open_directory"), opened ? "ok" : "warn");
};

const importBackup = async () => {
  if (!(await confirmAction(t("settings.importing_a_backup_overwrites_the_current_config_database_and_pr"), {
    title: t("settings.import_backup"),
    confirmText: t("settings.continue_to_import"),
    tone: "danger",
  }))) return;
  const result = await importBackupBackend();
  if (!result) {
    ui.toast(t("settings.import_failed", { error: serviceErrorText(t("settings.make_sure_the_file_is_valid")) }), "warn");
    return;
  }
  if (!result.path) return;
  ui.toast(t("settings.the_backup_has_been_imported_please_restart_xin_skill_vault_to_c"), "ok");
};

const exportBackup = async () => {
  const result = await exportBackupBackend();
  if (!result) {
    ui.toast(t("settings.export_failed", { error: serviceErrorText(t("settings.please_check_the_log")) }), "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(t("settings.backup_saved_at", { path: result.path ?? "" }), "ok");
};

const exportDiagnostics = async () => {
  const result = await exportDiagnosticsBackend();
  if (!result) {
    ui.toast(t("settings.export_failed", { error: serviceErrorText(t("settings.please_check_the_log")) }), "warn");
    return;
  }
  if (result.canceled) return;
  ui.toast(t("settings.diagnostics_saved_at", { path: result.path ?? "" }), "ok");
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
    ui.toast(t("settings.unable_to_read_the_recycle_bin"), "warn");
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
    ui.toast(t("settings.restore_failed", { error: serviceErrorText(t("settings.the_skill_library_already_has_a_skill_with_the_same_name_or_the_")) }), "warn");
    return;
  }
  trashItems.value = trashItems.value.filter((x) => x.name !== item.name);
  trashTotal.value = Math.max(0, trashTotal.value - 1);
  if (!trashItems.value.length && trashTotal.value > 0) await loadTrashPage(0);
  await loadTrashStats();
  await vault.refreshFromBackend(true);
  ui.toast(t("settings.restored", { name: item.displayName || item.slug || item.name }), "ok");
};
provide("settingsCtx", {
  ui, settings, toggles, vault,
  densityOptions, fontOptions, pickTheme, onThemeMode, pickDensity, onFontSize, onMotion,
  dialogModeOptions, pickDialogMode,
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
    <ViewHead>{{ $t("settings.all_configurations_are_saved_locally_modifications_take_effect_i") }}</ViewHead>

    <div class="set-wrap">
      <div class="set-nav">
        <button
          v-for="s in sections"
          :key="s.id"
          class="set-nav-item"
          :class="{ active: active === s.id }"
          type="button"
          :data-tip="$t('settings.section_tip', { label: $t(s.key) })"
          @click="active = s.id"
              :aria-label="$t('settings.section_tip', { label: $t(s.key) })">
          <AppIcon :name="s.icon" :size="14" /> {{ $t(s.key) }}
        </button>
      </div>

      <div class="set-panel">
        <SettingsAppearance v-if="active === 'appearance'" />


        <SettingsDistribute v-else-if="active === 'distribute'" />

        <SettingsAgents v-else-if="active === 'agents'" />

        <SettingsMcp v-else-if="active === 'mcp'" />

        <SettingsHelper v-else-if="active === 'helper'" />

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

    <Teleport to="body">
      <div v-if="donateOpen" class="overlay" @click.self="donateOpen = false">
        <div ref="donateEl" class="modal donate-modal" role="dialog" aria-modal="true" :aria-label="$t('settings.wechat_payment_reward')" tabindex="-1" @keydown.esc="donateOpen = false">
          <div class="modal-head">
            <div>
              <h3>{{ $t("settings.wechat_payment_reward") }}</h3>
              <p>{{ $t("settings.scan_the_qr_code_to_support_the_author_in_continuing_to_polish_t") }}</p>
            </div>
            <button class="icon-btn sm" type="button" :aria-label="$t('settings.close')" @click="donateOpen = false">
              <AppIcon name="x" :size="15" />
            </button>
          </div>
          <div class="modal-body donate-body">
            <img :src="donateQr" class="donate-qr" :alt="$t('settings.wechat_pay_reward_qr_code')" />
            <p class="donate-note">{{ $t("settings.scan_the_wechat_qr_code_to_reward_thank_you_for_your_support") }}</p>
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
