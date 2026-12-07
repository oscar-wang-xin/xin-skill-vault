/**
 * 技能内容、备注、版本与对比相关动作。
 *
 * 由 stores/vault.ts 展开进 Pinia actions；只有保存类动作需要
 * 通过 this 取到 replaceSkills 刷新列表。
 */
import { notifyVaultChanged } from "@/lib/vault-events";
import type { SkillDTO } from "@/services/vault";
import {
  compareProjectSkill as compareProjectSkillBackend,
  compareProjectSkills as compareProjectSkillsBackend,
  compareSkill as compareSkillBackend,
  exportSkills as exportSkillsBackend,
  getSkillContent as getSkillContentBackend,
  getSkillNote as getSkillNoteBackend,
  listSkillVersions as listSkillVersionsBackend,
  listSkillsStrict,
  restoreSkillVersion as restoreSkillVersionBackend,
  saveSkillContent as saveSkillContentBackend,
  saveSkillNote as saveSkillNoteBackend,
  type CompareSkillRequest,
  type CompareSkillResult,
  type ExportResult,
  type ExportSkillsRequest,
  type ProjectSkillDiffDTO,
  type ProjectSkillDiffRequest,
  type RestoreSkillVersionRequest,
  type SaveSkillContentRequest,
  type SaveSkillNoteRequest,
  type SkillContent,
  type SkillNote,
  type SkillVersion,
} from "@/services/vault";

export interface VaultContentContext {
  replaceSkills(list: SkillDTO[] | null): void;
}

export const contentActions = {
    /** 对比技能库与 Agent 目录；返回 null 表示后端不可用。 */
    async compareSkill(this: VaultContentContext, request: CompareSkillRequest): Promise<CompareSkillResult | null> {
      return compareSkillBackend(request);
    },

    /** 读取技能真实 SKILL.md；返回 null 表示后端不可用。 */
    async getSkillContent(this: VaultContentContext, skillId: string): Promise<SkillContent | null> {
      return getSkillContentBackend(skillId);
    },

    /** 保存技能 SKILL.md；成功后刷新索引。 */
    async saveSkillContent(this: VaultContentContext, request: SaveSkillContentRequest): Promise<SkillContent | null> {
      const result = await saveSkillContentBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("skills");
      }
      return result;
    },

    async getSkillNote(this: VaultContentContext, skillId: string): Promise<SkillNote | null> {
      return getSkillNoteBackend(skillId);
    },

    async saveSkillNote(this: VaultContentContext, request: SaveSkillNoteRequest): Promise<SkillNote | null> {
      const result = await saveSkillNoteBackend(request);
      if (result) notifyVaultChanged("skills");
      return result;
    },

    async listSkillVersions(this: VaultContentContext, skillId: string): Promise<SkillVersion[] | null> {
      return listSkillVersionsBackend(skillId);
    },

    async restoreSkillVersion(this: VaultContentContext, request: RestoreSkillVersionRequest): Promise<SkillContent | null> {
      const result = await restoreSkillVersionBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("skills");
      }
      return result;
    },

    async exportSkills(this: VaultContentContext, request: ExportSkillsRequest): Promise<ExportResult | null> {
      return exportSkillsBackend(request);
    },

    /** 对比项目副本与技能库副本，返回同步方向。 */
    async compareProjectSkill(this: VaultContentContext, request: ProjectSkillDiffRequest): Promise<ProjectSkillDiffDTO | null> {
      return compareProjectSkillBackend(request);
    },

    /** 批量对比一个项目内所有副本。 */
    async compareProjectSkills(this: VaultContentContext, projectId: string): Promise<ProjectSkillDiffDTO[] | null> {
      return compareProjectSkillsBackend(projectId);
    },
};
