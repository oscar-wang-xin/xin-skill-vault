/**
 * 回收站：统计、分页、恢复与彻底删除。
 */
import type {
  PurgeTrashRequest,
  PurgeTrashResult,
  TrashListRequest,
  TrashListResult,
  TrashStats,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 清空回收站；后端不可用时返回 null。 */
export async function emptyTrash(): Promise<number | null> {
  try {
    return await VaultService.EmptyTrash();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取回收站统计；后端不可用时返回 null。 */
export async function getTrashStats(): Promise<TrashStats | null> {
  try {
    return await VaultService.TrashStats();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function restoreTrash(name: string): Promise<boolean> {
  try { await VaultService.RestoreTrash({ name }); return true; } catch (error) { captureServiceError(error); return false; }
}

export async function listTrashPage(req: TrashListRequest): Promise<TrashListResult | null> {
  try { return await VaultService.ListTrashPage(req); } catch (error) { captureServiceError(error); return null; }
}

/** 从磁盘彻底删除回收站条目；后端不可用时返回 null。 */
export async function purgeTrash(names: string[]): Promise<PurgeTrashResult | null> {
  try {
    const req: PurgeTrashRequest = { names };
    return await VaultService.PurgeTrash(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}
