/**
 * 应用更新：检查 GitHub Releases、下载安装包、运行安装包。
 */
import type {
  DownloadedUpdate,
  DownloadUpdateRequest,
  UpdateInfo,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 检查 GitHub Releases 最新版本；失败返回 null。 */
export async function checkUpdate(): Promise<UpdateInfo | null> {
  try {
    return await VaultService.CheckUpdate();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 下载更新安装包；失败返回 null。 */
export async function downloadUpdate(payload: DownloadUpdateRequest): Promise<DownloadedUpdate | null> {
  try {
    return await VaultService.DownloadUpdate(payload);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 运行已下载的更新安装包；失败返回 false。 */
export async function runUpdate(path: string): Promise<boolean> {
  try {
    await VaultService.RunUpdate(path);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}
