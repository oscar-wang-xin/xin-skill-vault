/**
 * 项目域动作：列表、增删改、Agent 关系、分发与移除。
 *
 * 由 stores/vault.ts 展开进 Pinia actions；方法通过显式的 this 上下文
 * 拿到状态与同域动作，不依赖整个 Store 类型。
 */
import { notifyVaultChanged } from "@/lib/vault-events";
import { t } from "@/i18n";
import type { Project } from "@/lib/types";
import {
  createProject as createProjectBackend,
  deleteProject as deleteProjectBackend,
  distributeProject as distributeProjectBackend,
  listProjects,
  removeProjectDistribution as removeProjectDistributionBackend,
  setProjectAgents as setProjectAgentsBackend,
  setProjectSkills as setProjectSkillsBackend,
  updateProject as updateProjectBackend,
  type DistributeResult,
} from "@/services/vault";
import { fromProjectDTO } from "@/stores/vault-support";

export interface VaultProjectsContext {
  projects: Project[];
  projectModes: Record<string, Record<string, string>>;
  projectSkillAgents: Record<string, Record<string, string[]>>;
  refreshProjects(): Promise<number>;
  distributeProject(id: string, skillIDs: string[], mode?: "link" | "copy", modes?: Record<string, string>, refresh?: boolean): Promise<DistributeResult | null>;
  saveProjectSkills(id: string, skillIDs: string[], modes?: Record<string, string>, skillAgents?: Record<string, string[]>, refresh?: boolean): Promise<boolean>;
}

export const projectActions = {
    /** 从后端读取项目与关系；浏览器预览保持示例数据。 */
    async refreshProjects(this: VaultProjectsContext): Promise<number> {
      const list = await listProjects();
      if (list === null) return 0;
      this.projects = list.map(fromProjectDTO);
      const modes: Record<string, Record<string, string>> = {};
      const relations: Record<string, Record<string, string[]>> = {};
      for (const project of list) {
        modes[project.id] = {};
        relations[project.id] = {};
        for (const item of project.skills ?? []) {
          modes[project.id][item.skillId] = item.mode;
          relations[project.id][item.skillId] = [...(item.agents ?? [])];
        }
      }
      this.projectModes = modes;
      this.projectSkillAgents = relations;
      return this.projects.length;
    },

    async createProject(this: VaultProjectsContext, name: string, path: string, agentIDs: string[]): Promise<Project | null> {
      const created = await createProjectBackend({ name, path });
      if (!created) return null;
      if (agentIDs.length) await setProjectAgentsBackend(created.id, agentIDs);
      await this.refreshProjects();
      notifyVaultChanged("projects");
      return this.projects.find((p) => p.id === created.id) ?? null;
    },

    async renameProject(this: VaultProjectsContext, id: string, name: string): Promise<boolean> {
      const updated = await updateProjectBackend({ id, name, path: "" });
      if (!updated) return false;
      await this.refreshProjects();
      notifyVaultChanged("projects");
      return true;
    },

    async deleteProject(this: VaultProjectsContext, id: string): Promise<boolean> {
      const ok = await deleteProjectBackend(id);
      if (ok) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    async saveProjectAgents(this: VaultProjectsContext, id: string, agentIDs: string[]): Promise<boolean> {
      const ok = await setProjectAgentsBackend(id, agentIDs);
      if (ok) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    /** 分发到项目；批量循环传 refresh=false，循环结束后统一刷新一次。 */
    async distributeProject(this: VaultProjectsContext,
      id: string,
      skillIDs: string[],
      mode: "link" | "copy" = "link",
      modes: Record<string, string> = {},
      refresh = true,
    ) {
      const result = await distributeProjectBackend({ projectId: id, skillIds: skillIDs, mode, modes });
      if (result && refresh) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return result;
    },

    async removeProjectDistribution(this: VaultProjectsContext, id: string, skillIDs: string[]) {
      const result = await removeProjectDistributionBackend({ projectId: id, skillIds: skillIDs });
      if (result) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return result;
    },

    /** 把技能加入项目并写盘：先保存项目-技能关系，再分发到项目内全部 Agent。 */
    async distributeToProjects(this: VaultProjectsContext, projectIDs: string[], skillIDs: string[], mode: "link" | "copy"): Promise<DistributeResult> {
      const errors: NonNullable<DistributeResult["errors"]> = [];
      const aggregate: DistributeResult = { distributed: 0, skipped: 0, fallback: 0, errors };
      for (const projectID of projectIDs) {
        const project = this.projects.find((item) => item.id === projectID);
        if (!project) {
          errors.push({ path: projectID, message: t("common.project_missing") });
          continue;
        }
        const ids = [...new Set([...(project.skills ?? []), ...skillIDs])];
        const modes: Record<string, string> = { ...(this.projectModes[projectID] ?? {}) };
        const relations: Record<string, string[]> = { ...(this.projectSkillAgents[projectID] ?? {}) };
        for (const skillID of skillIDs) {
          modes[skillID] = mode;
          if (!relations[skillID]) relations[skillID] = [];
        }
        if (!(await this.saveProjectSkills(projectID, ids, modes, relations, false))) {
          errors.push({ path: projectID, message: t("common.project_skills_save_failed") });
          continue;
        }
        const result = await this.distributeProject(projectID, skillIDs, mode, modes, false);
        if (!result) {
          errors.push({ path: projectID, message: t("common.project_distribute_failed") });
          continue;
        }
        aggregate.distributed += result.distributed;
        aggregate.skipped += result.skipped;
        aggregate.fallback += result.fallback;
        errors.push(...(result.errors ?? []));
      }
      // 循环里每条都重拉项目关系 + 广播事件，是 O(N) 次全量刷新的来源；收尾统一刷一次。
      if (projectIDs.length) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return aggregate;
    },

    async saveProjectSkills(this: VaultProjectsContext,
      id: string,
      skillIDs: string[],
      modes: Record<string, string> = {},
      skillAgents: Record<string, string[]> = {},
      refresh = true,
    ): Promise<boolean> {
      const ok = await setProjectSkillsBackend(
        id,
        skillIDs.map((skillId) => ({
          skillId,
          mode: modes[skillId] === "copy" ? "copy" : "link",
          agents: skillAgents[skillId] ?? [],
        })),
      );
      if (ok && refresh) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    /** 分发到任意目录；目录目标不写入 Agent 关系。 */
};
