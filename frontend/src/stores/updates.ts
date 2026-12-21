import { computed, ref } from "vue";
import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";

import { t } from "@/i18n";

import {
  checkUpdate as checkUpdateBackend,
  downloadUpdate as downloadUpdateBackend,
  runUpdate as runUpdateBackend,
  serviceErrorText,
  type DownloadedUpdate,
  type UpdateInfo,
} from "@/services/vault";
import { openExternalWithToast } from "@/lib/external-link";
import { useUiStore } from "@/stores/ui";

export type UpdatePhase =
  | "idle"
  | "checking"
  | "available"
  | "downloading"
  | "ready"
  | "installing"
  | "error";

export interface UpdateProgress {
  phase: string;
  downloaded: number;
  total: number;
  percent: number;
  speed: number;
}

const emptyProgress = (): UpdateProgress => ({
  phase: "",
  downloaded: 0,
  total: 0,
  percent: 0,
  speed: 0,
});

/**
 * 全局更新状态：启动检查、右下角提示、总览徽标和更新弹窗共用同一份数据。
 * 下载仍在后端执行，进度通过 update:progress 事件回传。
 */
export const useUpdateStore = defineStore("updates", () => {
  const ui = useUiStore();
  const info = ref<UpdateInfo | null>(null);
  const checking = ref(false);
  const phase = ref<UpdatePhase>("idle");
  const progress = ref<UpdateProgress>(emptyProgress());
  const downloaded = ref<DownloadedUpdate | null>(null);
  const modalOpen = ref(false);
  const noticeDismissed = ref(false);
  const error = ref("");

  const hasUpdate = computed(() => !!info.value?.hasUpdate);
  const busy = computed(
    () => phase.value === "checking" || phase.value === "downloading" || phase.value === "installing",
  );
  const canInstall = computed(
    () => !!info.value?.canInstall && !!info.value.downloadUrl && phase.value !== "installing",
  );

  let unsubscribe: (() => void) | null = null;

  const setProgress = (next: unknown) => {
    const value = next as Partial<UpdateProgress> | null;
    if (!value) return;
    progress.value = {
      phase: typeof value.phase === "string" ? value.phase : "",
      downloaded: Number(value.downloaded) || 0,
      total: Number(value.total) || 0,
      percent: Number(value.percent) || 0,
      speed: Number(value.speed) || 0,
    };
  };

  const init = () => {
    if (unsubscribe) return;
    unsubscribe = Events.On("update:progress", (event: { data?: unknown }) => {
      setProgress(event.data);
    });
  };

  const dispose = () => {
    unsubscribe?.();
    unsubscribe = null;
  };

  const check = async (manual = false): Promise<UpdateInfo | null> => {
    if (checking.value) return info.value;
    checking.value = true;
    phase.value = "checking";
    error.value = "";
    try {
      const next = await checkUpdateBackend();
      if (!next) {
        phase.value = "error";
        error.value = serviceErrorText(t("common.check_update_failed"));
        if (manual) ui.toast(error.value, "warn");
        return null;
      }
      const changed = next.latest !== info.value?.latest;
      info.value = next;
      if (next.hasUpdate) {
        phase.value = "available";
        if (changed) noticeDismissed.value = false;
        if (manual) ui.toast(t("common.new_version_found", { version: (next.latest || "").replace(/^v/i, "") }), "info");
      } else {
        phase.value = "idle";
        if (manual) ui.toast(t("common.up_to_date"), "ok");
      }
      return next;
    } finally {
      checking.value = false;
    }
  };

  const openModal = () => {
    noticeDismissed.value = true;
    if (info.value?.hasUpdate) {
      modalOpen.value = true;
      return;
    }
    void check(true).then((next) => {
      if (next?.hasUpdate) modalOpen.value = true;
    });
  };

  const closeModal = () => {
    if (phase.value === "downloading" || phase.value === "installing") return;
    modalOpen.value = false;
  };

  const dismissNotice = () => {
    noticeDismissed.value = true;
  };

  const download = async () => {
    const current = info.value;
    if (!current?.downloadUrl || phase.value === "downloading") return;
    phase.value = "downloading";
    error.value = "";
    progress.value = emptyProgress();
    const pkg = await downloadUpdateBackend({
      url: current.downloadUrl,
      name: current.assetName,
      checksumUrl: current.checksumUrl,
      sha256: current.sha256,
    });
    if (!pkg) {
      phase.value = "error";
      error.value = serviceErrorText(t("common.download_update_failed"));
      ui.toast(error.value, "warn");
      return;
    }
    downloaded.value = pkg;
    progress.value = {
      phase: "ready",
      downloaded: pkg.size,
      total: pkg.size,
      percent: 100,
      speed: 0,
    };
    phase.value = "ready";
  };

  const install = async () => {
    if (!downloaded.value || phase.value === "installing") return;
    phase.value = "installing";
    error.value = "";
    const started = await runUpdateBackend(downloaded.value.path);
    if (!started) {
      phase.value = "error";
      error.value = serviceErrorText(t("common.start_installer_failed"));
      ui.toast(error.value, "warn");
    }
  };

  /**
   * 打开发布页；失败时自己 toast（被协议拦下 / 系统打不开文案不同）。
   * 返回是否真的交给了系统浏览器——弹窗要靠它决定关不关。
   */
  const openReleasePage = async (): Promise<boolean> => {
    const url = info.value?.url;
    if (!url) return false;
    const result = await openExternalWithToast(url, (text, tone) => ui.toast(text, tone ?? "warn"));
    return result === "ok";
  };

  return {
    info,
    checking,
    phase,
    progress,
    downloaded,
    modalOpen,
    noticeDismissed,
    error,
    hasUpdate,
    busy,
    canInstall,
    init,
    dispose,
    check,
    openModal,
    closeModal,
    dismissNotice,
    download,
    install,
    openReleasePage,
  };
});
