/**
 * 技能组合的动作：列表、创建/更新、删除。
 *
 * 以对象形式导出，由 stores/vault.ts 展开进 Pinia actions；方法用显式的
 * `this` 上下文约束，避免把整个 Store 类型引进来造成循环依赖。
 */
import { notifyVaultChanged } from "@/lib/vault-events";
import type { SkillGroup } from "@/lib/types";
import {
  createSkillGroup as createSkillGroupBackend,
  deleteSkillGroup as deleteSkillGroupBackend,
  listSkillGroups as listSkillGroupsBackend,
  updateSkillGroup as updateSkillGroupBackend,
  type SkillGroupDTO,
  type SkillGroupRequest,
} from "@/services/vault";

export interface VaultGroupsContext {
  groups: SkillGroup[];
  refreshGroups(): Promise<void>;
}

export const groupActions = {
  async refreshGroups(this: VaultGroupsContext) {
    const data = await listSkillGroupsBackend();
    if (data !== null) {
      this.groups = data.map((g: SkillGroupDTO): SkillGroup => ({
        id: g.id,
        name: g.name,
        desc: g.desc,
        tags: g.tags ?? [],
        color: g.color,
        icon: g.icon,
        preset: g.preset,
        created: g.created,
        skills: g.skills ?? [],
        agents: g.agents ?? [],
      }));
    }
  },

  async saveGroup(this: VaultGroupsContext, req: SkillGroupRequest): Promise<boolean> {
    const result = req.id ? await updateSkillGroupBackend(req) : await createSkillGroupBackend(req);
    if (!result) return false;
    await this.refreshGroups();
    notifyVaultChanged("all");
    return true;
  },

  async removeGroup(this: VaultGroupsContext, id: string): Promise<boolean> {
    const ok = await deleteSkillGroupBackend(id);
    if (ok) {
      await this.refreshGroups();
      notifyVaultChanged("all");
    }
    return ok;
  },
};