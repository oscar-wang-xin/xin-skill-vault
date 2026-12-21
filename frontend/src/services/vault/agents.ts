/**
 * Agent 侧：目录巡检、本地技能导入/删除/开关、链接修复与目录状态记忆。
 */
import type {
  AgentCatalogDTO,
  AgentDirStateDTO,
  AgentSkillDeleteRequest,
  AgentSkillDeleteResult,
  AgentSkillLinkRequest,
  AgentSkillRepairLinkRequest,
  AgentSkillRequest,
  AgentSkillResult,
  AgentSkillToggleRequest,
  AgentSkillUnlinkRequest,
  CompareSkillRequest,
  CompareSkillResult,
  DiscoveredAgentDirDTO,
  ScanAgentDirsRequest,
  ScanAgentDirsResult,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 对比 Agent 技能目录与技能库；后端不可用时返回 null。 */
export async function scanAgentDirs(request: ScanAgentDirsRequest): Promise<ScanAgentDirsResult | null> {
  try {
    return await VaultService.ScanAgentDirs(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 从 Agent 目录导入或更新技能；后端不可用时返回 null。 */
export async function importAgentSkill(request: AgentSkillRequest): Promise<AgentSkillResult | null> {
  try {
    return await VaultService.ImportAgentSkill(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 启用/禁用指定 Agent 目录中的技能；后端不可用时返回 false。 */
export async function setAgentSkillEnabled(request: AgentSkillToggleRequest): Promise<boolean> {
  try {
    await VaultService.SetAgentSkillEnabled(request);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 删除指定 Agent 目录中的技能副本；后端不可用时返回 false。 */
export async function deleteAgentSkill(request: AgentSkillDeleteRequest): Promise<AgentSkillDeleteResult | null> {
  try {
    return await VaultService.DeleteAgentSkill(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 把无效 Agent 链接重新指向技能库同名 Skill；后端不可用时返回 false。 */
export async function repairAgentLink(request: AgentSkillRepairLinkRequest): Promise<boolean> {
  try {
    await VaultService.RepairAgentLink(request);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 把 Agent 本地技能改为技能库链接；后端不可用时返回 false。 */
export async function linkAgentSkill(request: AgentSkillLinkRequest): Promise<boolean> {
  try {
    await VaultService.LinkAgentSkill(request);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 解除 Agent 技能与技能库的链接；后端不可用时返回 false。 */
export async function unlinkAgentSkill(request: AgentSkillUnlinkRequest): Promise<boolean> {
  try {
    await VaultService.UnlinkAgentSkill(request);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 对比技能库副本与 Agent 目录；后端不可用时返回 null。 */
export async function compareSkill(request: CompareSkillRequest): Promise<CompareSkillResult | null> {
  try {
    return await VaultService.CompareSkill(request);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function adoptAgentSkill(req: AgentSkillRequest): Promise<AgentSkillResult | null> {
  try { return await VaultService.AdoptAgentSkill(req); } catch (error) { captureServiceError(error); return null; }
}

export async function getAgentCatalog(): Promise<AgentCatalogDTO[] | null> {
  try { return await VaultService.GetAgentCatalog(); } catch (error) { captureServiceError(error); return null; }
}

/** 扫描本机，找出所有像技能目录的路径（含清单外的）。 */
export async function discoverAgentDirs(): Promise<DiscoveredAgentDirDTO[] | null> {
  try { return await VaultService.DiscoverAgentDirs(); } catch (error) { captureServiceError(error); return null; }
}

export async function getAgentDirState(): Promise<AgentDirStateDTO | null> {
  try { return await VaultService.GetAgentDirState(); } catch (error) { captureServiceError(error); return null; }
}
export async function saveAgentDirState(state: AgentDirStateDTO): Promise<boolean> {
  try { await VaultService.SaveAgentDirState(state); return true; } catch (error) { captureServiceError(error); return false; }
}
