/**
 * 会话模块：会话记录列表/搜索/删除，以及磁盘清理扫描与执行。
 */
import type {
  CleanupDeleteRequest,
  CleanupReportDTO,
  CleanupResultDTO,
  RevealPathRequest,
  SessionDeleteRequest,
  SessionSearchResultDTO,
  SessionsReportDTO,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 会话列表：本机所有已支持的 Agent 的会话记录。 */
export async function listSessions(): Promise<SessionsReportDTO | null> {
  try {
    return await VaultService.ListSessions();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 在全部会话文件里做字面量搜索。 */
export async function searchSessions(query: string, limit = 200): Promise<SessionSearchResultDTO | null> {
  try {
    return await VaultService.SearchSessions({ query, limit });
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 删除会话记录：进系统回收站，不是永久删除。 */
export async function deleteSessions(paths: string[]): Promise<CleanupResultDTO | null> {
  try {
    return await VaultService.DeleteSessions({ paths } satisfies SessionDeleteRequest);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 清理扫描：返回全部可清理项。 */
export async function scanCleanup(): Promise<CleanupReportDTO | null> {
  try {
    return await VaultService.ScanCleanup();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 清理：把选中的项移进系统回收站。 */
export async function runCleanup(paths: string[]): Promise<CleanupResultDTO | null> {
  try {
    return await VaultService.RunCleanup({ paths } satisfies CleanupDeleteRequest);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 在文件管理器中显示一个已扫描到的路径。 */
export async function revealSessionPath(path: string): Promise<boolean> {
  try {
    await VaultService.RevealSessionPath({ path } satisfies RevealPathRequest);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}
