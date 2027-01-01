/**
 * 提示词页的「效果附件」：按版本挂在提示词上的图片 / 视频 / PDF 等效果样例。
 *
 * 文件本体在磁盘（~/.xin/prompts-assets/<promptId>/），元数据在 vault.db 的 prompt_assets；
 * 预览走内嵌资源服务的 /__prompt-assets/<id>（缩略图加 ?thumb=1）。
 */
import { ref } from "vue";

import { t } from "@/i18n";
import { confirmAction } from "@/lib/confirm";
import { useUiStore } from "@/stores/ui";
import {
  addPromptAsset,
  deletePromptAsset,
  listPromptAssets,
  openPromptAsset,
  promptAssetURL,
  serviceErrorText,
  updatePromptAssetNote,
} from "@/services/vault";

/** 单个效果附件的大小上限（与后端 maxPromptAssetSize 一致）。 */
export const MAX_PROMPT_ASSET_SIZE = 50 * 1024 * 1024;
/** 每个提示词最多的效果附件数量（与后端 maxPromptAssetsPerPrompt 一致）。 */
export const MAX_PROMPT_ASSETS = 20;

/** 效果附件（与后端 ipc.PromptAssetDTO 同构）。 */
export interface PromptAsset {
  id: string;
  promptId: string;
  tag: string;
  fileName: string;
  mime: string;
  kind: string; // image | video | pdf | other
  size: number;
  note: string;
  createdAt: string;
  hasThumb?: boolean;
}

/** 文件 → base64（去掉 data URL 前缀）。 */
function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : "");
    };
    reader.onerror = () => reject(reader.error ?? new Error("read failed"));
    reader.readAsDataURL(file);
  });
}

/** 字节数 → 人类可读（用于提示文字）。 */
export function formatAssetSize(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${bytes} B`;
}

export function usePromptAssets() {
  const ui = useUiStore();
  /** 当前打开的提示词的全部效果附件（所有版本）。 */
  const assets = ref<PromptAsset[]>([]);
  /** 正在预览的附件；null = 没开预览。 */
  const previewAsset = ref<PromptAsset | null>(null);
  /** 有附件正在上传。 */
  const uploading = ref(false);

  const err = () => serviceErrorText(t("prompts.backend_is_unavailable"));

  /** 读取某个提示词的效果附件；promptId 为空时清空。 */
  async function loadAssets(promptId: string | null): Promise<void> {
    if (!promptId) {
      assets.value = [];
      return;
    }
    const list = await listPromptAssets(promptId);
    assets.value = (list ?? []) as PromptAsset[];
  }

  function reset(): void {
    assets.value = [];
    previewAsset.value = null;
    uploading.value = false;
  }

  /** 逐个上传文件；返回成功添加的个数。 */
  async function addFiles(files: File[], promptId: string, tag: string): Promise<number> {
    if (!promptId || !tag) {
      ui.toast(t("prompts.asset_need_save_first"), "warn");
      return 0;
    }
    let added = 0;
    uploading.value = true;
    try {
      for (const file of files) {
        if (assets.value.length >= MAX_PROMPT_ASSETS) {
          ui.toast(t("prompts.asset_limit_count", { max: MAX_PROMPT_ASSETS }), "warn");
          break;
        }
        if (file.size > MAX_PROMPT_ASSET_SIZE) {
          ui.toast(t("prompts.asset_too_large", { name: file.name }), "warn");
          continue;
        }
        let b64 = "";
        try {
          b64 = await fileToBase64(file);
        } catch {
          ui.toast(t("prompts.asset_add_failed", { error: file.name }), "warn");
          continue;
        }
        const saved = await addPromptAsset({
          promptId,
          tag,
          fileName: file.name || "screenshot.png",
          dataBase64: b64,
        });
        if (!saved) {
          ui.toast(t("prompts.asset_add_failed", { error: err() }), "warn");
          continue;
        }
        assets.value = [...assets.value, saved as PromptAsset];
        added += 1;
      }
    } finally {
      uploading.value = false;
    }
    if (added > 0) ui.toast(t("prompts.asset_added", { count: added }), "ok");
    return added;
  }

  /** 从剪贴板贴图（Ctrl+V）：有图片文件就添加。返回 true 表示已消费这次粘贴。 */
  function handlePaste(event: ClipboardEvent, promptId: string, tag: string): boolean {
    const files: File[] = [];
    const items = event.clipboardData?.items;
    if (items) {
      for (const item of Array.from(items)) {
        if (item.kind !== "file") continue;
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (!files.length) return false;
    event.preventDefault();
    void addFiles(files, promptId, tag);
    return true;
  }

  /** 拖入文件。 */
  function handleDrop(event: DragEvent, promptId: string, tag: string): void {
    const files = Array.from(event.dataTransfer?.files ?? []);
    if (files.length) void addFiles(files, promptId, tag);
  }

  /** 打开系统文件选择框选附件。 */
  function pickFiles(promptId: string, tag: string): void {
    const input = document.createElement("input");
    input.type = "file";
    input.multiple = true;
    input.onchange = () => {
      const files = Array.from(input.files ?? []);
      if (files.length) void addFiles(files, promptId, tag);
    };
    input.click();
  }

  /** 删除一条附件（先确认）。 */
  async function removeAsset(a: PromptAsset): Promise<void> {
    const ok = await confirmAction(t("prompts.asset_delete_confirm", { name: a.fileName }), {
      title: t("prompts.asset_delete_title"),
      confirmText: t("prompts.asset_delete_confirm_btn"),
      tone: "danger",
    });
    if (!ok) return;
    const done = await deletePromptAsset(a.id);
    if (!done) {
      ui.toast(t("prompts.asset_delete_failed", { error: err() }), "warn");
      return;
    }
    assets.value = assets.value.filter((x) => x.id !== a.id);
    if (previewAsset.value?.id === a.id) previewAsset.value = null;
  }

  /** 保存备注（失焦时调用；内容没变不发请求）。 */
  async function saveNote(a: PromptAsset, note: string): Promise<void> {
    const next = note.trim().slice(0, 500);
    if (next === a.note) return;
    const prev = a.note;
    a.note = next;
    const ok = await updatePromptAssetNote({ id: a.id, note: next });
    if (!ok) {
      a.note = prev;
      ui.toast(t("prompts.asset_note_failed", { error: err() }), "warn");
      return;
    }
    ui.toast(t("prompts.asset_note_saved"), "ok");
  }

  function openPreview(a: PromptAsset): void {
    previewAsset.value = a;
  }

  function closePreview(): void {
    previewAsset.value = null;
  }

  /** 用系统默认程序打开原件（视频 / PDF / 其他格式的兜底）。 */
  async function openWithSystem(a: PromptAsset): Promise<void> {
    await openPromptAsset(a.id);
  }

  /** 原件地址（图片放大 / 视频 / PDF 用）。 */
  function assetURL(a: PromptAsset): string {
    return promptAssetURL(a.id);
  }

  /** 图片缩略图地址（列表格用）。 */
  function assetThumbURL(a: PromptAsset): string {
    return promptAssetURL(a.id, true);
  }

  return {
    assets,
    previewAsset,
    uploading,
    loadAssets,
    reset,
    addFiles,
    handlePaste,
    handleDrop,
    pickFiles,
    removeAsset,
    saveNote,
    openPreview,
    closePreview,
    openWithSystem,
    assetURL,
    assetThumbURL,
  };
}
