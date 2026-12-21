/**
 * 分发：把技能写入 Agent 目录、链接实现（junction/symlink）、分发模式与目录打开。
 */
import type {
  DistributionModeDTO,
  DistributeRequest,
  DistributeResult,
  PathStatus,
  RemoveDistributionRequest,
  RemoveDistributionResult,
  SetDistributionModeRequest,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 只读探测 Agent 目录；后端不可用时返回空数组。 */
export async function detectAgents(paths: string[]): Promise<PathStatus[]> {
  try {
    const list = await VaultService.DetectAgents(paths);
    return list ?? [];
  } catch (error) {
    captureServiceError(error);
    return [];
  }
}

/** 把技能写入 Agent 目录；后端不可用时返回 null。 */
export async function distributeSkills(req: DistributeRequest): Promise<DistributeResult | null> {
  try {
    return await VaultService.Distribute(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export type LinkMode = "junction" | "symlink";

/** 读取当前链接实现；后端不可用时返回 null。 */
export async function getLinkMode(): Promise<LinkMode | null> {
  try {
    const mode = await VaultService.GetLinkMode();
    return mode === "symlink" ? "symlink" : "junction";
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存链接实现；成功返回 true。 */
export async function setLinkMode(mode: LinkMode): Promise<boolean> {
  try {
    await VaultService.SetLinkMode(mode);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 从 Agent 目录移除分发；后端不可用时返回 null。 */
export async function removeDistribution(req: RemoveDistributionRequest): Promise<RemoveDistributionResult | null> {
  try {
    return await VaultService.RemoveDistribution(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function listDistributionModes(agentId: string): Promise<DistributionModeDTO[] | null> {
  try { return await VaultService.ListDistributionModes(agentId); } catch (error) { captureServiceError(error); return null; }
}
export async function setDistributionMode(req: SetDistributionModeRequest): Promise<DistributionModeDTO | null> {
  try { return await VaultService.SetDistributionMode(req); } catch (error) { captureServiceError(error); return null; }
}

/** 在资源管理器中打开已知目录；后端不可用时返回 false。 */
export async function openPath(which: "skills" | "data" | "prompts"): Promise<boolean> {
  try {
    await VaultService.OpenPath(which);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 在资源管理器中打开某个 Agent 的技能目录；后端不可用时返回 false。 */
export async function openAgentDir(path: string): Promise<boolean> {
  try {
    await VaultService.OpenAgentDir(path);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}
