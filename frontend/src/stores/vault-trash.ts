/**
 * 回收站动作：只做后端转调，不持有状态。
 */
import { emptyTrash as emptyTrashBackend, getTrashStats as getTrashStatsBackend, type TrashStats } from "@/services/vault";

export const trashActions = {
  async loadTrashStats(): Promise<TrashStats | null> {
    return getTrashStatsBackend();
  },

  /** 清空回收站；返回 null 表示后端不可用。 */
  async emptyTrash(): Promise<number | null> {
    return emptyTrashBackend();
  },
};