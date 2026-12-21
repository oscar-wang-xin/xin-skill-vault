/**
 * 技能库本体：列表、健康检查、正文与快照、分组、标签、审计。
 */
import type {
  AuditDTO,
  DeleteSkillsRequest,
  ExportResult,
  ExportSkillsRequest,
  HealthReport,
  ListSkillsRequest,
  RestoreSkillVersionRequest,
  SaveSkillContentRequest,
  SaveSkillNoteRequest,
  ScanResult,
  SetSkillEnabledRequest,
  SetSkillFavoriteRequest,
  SetSkillsEnabledRequest,
  SetSkillTagsRequest,
  SetTagColorRequest,
  SkillContent,
  SkillDTO,
  SkillGroupDTO,
  SkillGroupRequest,
  SkillNote,
  SkillVersion,
  SkillVersionContentRequest,
  TagColorDTO,
  UninstallResult,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 技能列表；后端不可用时返回空数组。 */
/** 严格版技能列表；失败返回 null，调用方据此保留旧数据。 */
export async function listSkillsStrict(req: Partial<ListSkillsRequest> = {}): Promise<SkillDTO[] | null> {
  try {
    const list = await VaultService.ListSkills({
      query: "",
      status: "all",
      sort: "name",
      dir: 1,
      offset: 0,
      limit: 100,
      ...req,
    });
    return list ?? [];
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 技能健康检查：只读，汇总 SKILL.md、依赖与分发目标的问题。 */
export async function checkSkillsHealth(): Promise<HealthReport | null> {
  try {
    return await VaultService.CheckSkillsHealth();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读某个快照的正文：回滚前先看一眼内容。 */
export async function getSkillVersionContent(
  req: SkillVersionContentRequest,
): Promise<SkillContent | null> {
  try {
    return await VaultService.GetSkillVersionContent(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function scanSkills(): Promise<ScanResult | null> {
  try {
    return await VaultService.ScanSkills();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 重建技能索引；后端不可用时返回 null。 */
export async function rebuildIndex(): Promise<ScanResult | null> {
  try {
    return await VaultService.RebuildIndex();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取技能真实 SKILL.md；后端不可用时返回 null。 */
export async function getSkillContent(skillId: string): Promise<SkillContent | null> {
  try {
    return await VaultService.GetSkillContent(skillId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存技能 SKILL.md；后端不可用时返回 null。 */
export async function saveSkillContent(request: SaveSkillContentRequest): Promise<SkillContent | null> {
  try {
    return await VaultService.SaveSkillContent(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取技能快照列表；后端不可用时返回 null。 */
export async function listSkillVersions(skillId: string): Promise<SkillVersion[] | null> {
  try {
    return await VaultService.ListSkillVersions(skillId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 恢复某个技能快照；后端不可用时返回 null。 */
export async function restoreSkillVersion(request: RestoreSkillVersionRequest): Promise<SkillContent | null> {
  try {
    return await VaultService.RestoreSkillVersion(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 导出真实技能目录；后端不可用时返回 null。 */
export async function exportSkills(request: ExportSkillsRequest): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportSkills(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取技能笔记；后端不可用时返回 null。 */
export async function getSkillNote(skillId: string): Promise<SkillNote | null> {
  try {
    return await VaultService.GetSkillNote(skillId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存技能笔记；后端不可用时返回 null。 */
export async function saveSkillNote(request: SaveSkillNoteRequest): Promise<SkillNote | null> {
  try {
    return await VaultService.SaveSkillNote(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function deleteSkill(skillId: string): Promise<UninstallResult | null> {
  try { return await VaultService.DeleteSkill(skillId); } catch (error) { captureServiceError(error); return null; }
}

export async function setSkillEnabled(req: SetSkillEnabledRequest): Promise<boolean> {
  try { await VaultService.SetSkillEnabled(req); return true; } catch (error) { captureServiceError(error); return false; }
}
export async function setSkillTags(req: SetSkillTagsRequest): Promise<boolean> {
  try { await VaultService.SetSkillTags(req); return true; } catch (error) { captureServiceError(error); return false; }
}
export async function setSkillFavorite(req: SetSkillFavoriteRequest): Promise<boolean> {
  try { await VaultService.SetSkillFavorite(req); return true; } catch (error) { captureServiceError(error); return false; }
}

export async function setSkillsEnabled(req: SetSkillsEnabledRequest): Promise<UninstallResult | null> {
  try { return await VaultService.SetSkillsEnabled(req); } catch (error) { captureServiceError(error); return null; }
}
export async function deleteSkills(req: DeleteSkillsRequest): Promise<UninstallResult | null> {
  try { return await VaultService.DeleteSkills(req); } catch (error) { captureServiceError(error); return null; }
}

export async function listSkillGroups(): Promise<SkillGroupDTO[] | null> {
  try { return await VaultService.ListSkillGroups(); } catch (error) { captureServiceError(error); return null; }
}
export async function createSkillGroup(req: SkillGroupRequest): Promise<SkillGroupDTO | null> {
  try { return await VaultService.CreateSkillGroup(req); } catch (error) { captureServiceError(error); return null; }
}
export async function updateSkillGroup(req: SkillGroupRequest): Promise<SkillGroupDTO | null> {
  try { return await VaultService.UpdateSkillGroup(req); } catch (error) { captureServiceError(error); return null; }
}
export async function deleteSkillGroup(id: string): Promise<boolean> {
  try { await VaultService.DeleteSkillGroup(id); return true; } catch (error) { captureServiceError(error); return false; }
}

export async function listTagColors(): Promise<TagColorDTO[] | null> {
  try { return await VaultService.ListTagColors(); } catch (error) { captureServiceError(error); return null; }
}
export async function setTagColor(req: SetTagColorRequest): Promise<boolean> {
  try { await VaultService.SetTagColor(req); return true; } catch (error) { captureServiceError(error); return false; }
}

export async function listAudit(limit = 50): Promise<AuditDTO[] | null> {
  try { return await VaultService.ListAudit(limit); } catch (error) { captureServiceError(error); return null; }
}
