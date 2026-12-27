/**
 * 市场：本机/URL 安装包、skills.sh 与站点安装、索引与详情、上游更新与市场源。
 */
import type {
  InstallArchiveRequest,
  InstallResult,
  InstallURLRequest,
  MarketDetailDTO,
  MarketListRequest,
  MarketListResult,
  MarketSourceDTO,
  MarketUpdateDTO,
  SiteSkillInstallRequest,
  SkillsShInstallRequest,
  UninstallResult,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { logClientEvent } from "./app-config";
import { captureServiceError } from "./shared";

/** 从本地 ZIP 安装市场技能；后端不可用时返回 null。 */
export async function installArchive(req: InstallArchiveRequest): Promise<InstallResult | null> {
  try {
    return await VaultService.InstallArchive(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 卸载市场安装的技能；后端不可用时返回 null。 */
export async function uninstallSkill(skillId: string): Promise<UninstallResult | null> {
  try {
    return await VaultService.UninstallSkill(skillId);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 从 http(s) 下载 ZIP 并安装；后端不可用时返回 null。 */
export async function installFromURL(req: InstallURLRequest): Promise<InstallResult | null> {
  try {
    return await VaultService.InstallFromURL(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function installSkillsSh(req: SkillsShInstallRequest): Promise<InstallResult | null> {
  const stage = `repo=${req.source} skill=${req.skillId} update=${req.update} path=${req.path ?? ""}`;
  void logClientEvent({ scope: "skill-update", message: `stage=binding_call_start ${stage}` });
  try {
    const result = await VaultService.InstallSkillsSh(req);
    void logClientEvent({ scope: "skill-update", message: `stage=binding_call_done ${stage} ok=${!!result}` });
    return result;
  } catch (error) {
    void logClientEvent({ level: "warn", scope: "skill-update", message: `stage=binding_call_error ${stage} error=${String(error)}` });
    captureServiceError(error);
    return null;
  }
}

export async function installSiteSkill(req: SiteSkillInstallRequest): Promise<InstallResult | null> {
  try { return await VaultService.InstallSiteSkill(req); } catch (error) { captureServiceError(error); return null; }
}

/** 拉取静态市场索引；后端不可用时返回 null。 */
export async function listMarket(req: MarketListRequest): Promise<MarketListResult | null> {
  try {
    return await VaultService.ListMarket(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 批量读取 skills.sh 技能详情；后端不可用时返回 null。 */
export async function getMarketDetails(urls: string[]): Promise<MarketDetailDTO[] | null> {
  try {
    const result = await VaultService.GetMarketDetails({ urls });
    return result.items ?? [];
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 检查这些技能在上游仓库是否有新提交；force 跳过后端 6 小时缓存。后端不可用时返回 null。 */
export async function checkMarketUpdates(
  repos: { slug: string; repo: string; path?: string; ref?: string; commit?: string }[],
  force = false,
): Promise<MarketUpdateDTO[] | null> {
  if (!repos.length) return [];
  try {
    const result = await VaultService.CheckMarketUpdates({ repos, force });
    return result.items ?? [];
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取后端保存的市场源；不可用时返回 null。 */
export async function getMarketSources(): Promise<MarketSourceDTO[] | null> {
  try {
    return await VaultService.GetMarketSources();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存市场源；成功返回规范化后的列表。 */
export async function saveMarketSources(sources: MarketSourceDTO[]): Promise<MarketSourceDTO[] | null> {
  try {
    return await VaultService.SetMarketSources(sources);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}
