/**
 * 系统杂项：备份与诊断包、目录/文件选择、存储占用、外部链接打开、推荐清单。
 */
import type {
  ExportResult,
  RecommendFeedDTO,
  RestoreResult,
  StorageUsageDTO,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";
import { isSecureRemoteURL } from "@/lib/url";

import { captureServiceError } from "./shared";

/** 导出备份包；后端不可用时返回 null。 */
export async function exportBackup(): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportBackup();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 导出诊断包；后端不可用时返回 null。 */
export async function exportDiagnostics(): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportDiagnostics();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function exportBackupToFolder(dir: string): Promise<ExportResult | null> {
  try { return await VaultService.ExportBackupToFolder(dir); } catch (error) { captureServiceError(error); return null; }
}

export async function cleanupBackups(): Promise<number | null> {
  try { return await VaultService.CleanupBackups(); } catch (error) { captureServiceError(error); return null; }
}

/** 选择备份 zip 并放到 pending-restore；下次启动时应用。 */
export async function importBackup(): Promise<RestoreResult | null> {
  try {
    return await VaultService.ImportBackup();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 选择本地技能压缩包；取消返回空字符串，后端不可用返回 null。 */
export async function pickArchive(): Promise<string | null> {
  try {
    return await VaultService.PickArchive();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/**
 * 选择系统目录；取消返回空字符串，浏览器预览返回 null。
 * purpose 只影响选择器标题，默认按分发目录处理。
 */
export async function pickDirectory(
  purpose: "distribute" | "backup" | "import" | "prompt" | "prompt-export" | "prompt-import" = "distribute",
): Promise<string | null> {
  try { return await VaultService.PickDirectory({ purpose }); } catch (error) { captureServiceError(error); return null; }
}

/** 各目录的存储占用；后端不可用返回 null。 */
export async function getStorageUsage(): Promise<StorageUsageDTO | null> {
  try {
    return await VaultService.GetStorageUsage();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/**
 * 打开外部链接的结果。
 *
 * - `ok`：系统已经接手。
 * - `blocked`：被前端的协议校验拦下（不是 https，或带凭据/非本机的 http）。
 * - `failed`：校验通过但系统没打开（无浏览器、后端不可用等）。
 *
 * 区分 blocked 与 failed 是必要的：两者给用户的提示完全不同，
 * 老仓库里 `homepage: http://…` 的条目被拦时不能写成「请检查系统浏览器」。
 */
export type OpenExternalResult = "ok" | "blocked" | "failed";

/**
 * 用系统默认程序打开外部链接。
 *
 * 集中在这里校验协议：目标来自推荐清单、市场注册表、SKILL.md 元数据等第三方数据，
 * 直接交给 OS 会被 file://、smb://、自定义协议驱动（Windows 上 \\host\share 一类
 * 地址还可能带出 NTLM 凭据）。只放行 https（http 仅本机），其余直接拒绝并回 `blocked`。
 * 调用方（见 lib/external-link）据此 toast 明确文案，并把被拦的 URL 露出来。
 */
export async function openExternalURL(url: string): Promise<OpenExternalResult> {
  const target = String(url || "").trim();
  if (!isSecureRemoteURL(target)) {
    captureServiceError(new Error(`openExternalURL: 拒绝非 https 地址：${target}`));
    return "blocked";
  }
  try {
    await VaultService.OpenExternalURL(target);
    return "ok";
  } catch (error) {
    captureServiceError(error);
    return "failed";
  }
}

/** 读取推荐清单；缓存位于 ~/.xin-skill-vault/recommend.json。 */
export async function getRecommendations(refresh = false): Promise<RecommendFeedDTO | null> {
  try {
    return await VaultService.GetRecommendations({ sourceUrl: "", query: "", limit: 0, refresh });
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}
