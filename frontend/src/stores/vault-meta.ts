/**
 * 技能库的附属数据：变更审计、标签色板、提示词角标。
 *
 * 以对象形式导出，由 stores/vault.ts 展开进 Pinia actions；方法用显式的
 * `this` 上下文约束，避免把整个 Store 类型引进来造成循环依赖。
 */
import { notifyVaultChanged } from "@/lib/vault-events";
import { applyTagColors } from "@/lib/tags";
import {
  listAudit,
  listPromptCount,
  listTagColors,
  setTagColor as setTagColorBackend,
  type AuditDTO,
  type SetTagColorRequest,
} from "@/services/vault";

export interface VaultMetaContext {
  audit: AuditDTO[];
  promptsCount: number;
  refreshTagColors(): Promise<void>;
}

export const metaActions = {
  /** 最近的变更记录；后端不可用时保持原值。 */
  async refreshAudit(this: VaultMetaContext) {
    const data = await listAudit(20);
    if (data !== null) this.audit = data;
  },

  /** 标签色板：从后端读回后应用到全局标签样式。 */
  async refreshTagColors(this: VaultMetaContext) {
    const data = await listTagColors();
    if (data === null) return;
    applyTagColors(Object.fromEntries(data.map((item) => [item.tag, item.color])));
  },

  async saveTagColor(this: VaultMetaContext, tag: string, color: string): Promise<boolean> {
    const req: SetTagColorRequest = { tag, color };
    const ok = await setTagColorBackend(req);
    if (ok) {
      await this.refreshTagColors();
      notifyVaultChanged("skills");
    }
    return ok;
  },

  /** 侧栏提示词角标；只取条数，不拉提示词正文。后端不可用时保持原值。 */
  async refreshPromptCount(this: VaultMetaContext) {
    const count = await listPromptCount();
    if (count !== null) this.promptsCount = count;
  },
};
