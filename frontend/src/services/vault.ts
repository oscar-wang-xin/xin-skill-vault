/**
 * 后端服务的薄适配层。
 *
 * 页面只依赖这里，不直接 import 生成的 bindings；
 * 浏览器单独预览（没有 Wails 运行时）时，调用会抛错，由调用方决定是否降级。
 */
import { ref } from "vue";

import { t } from "@/i18n";

import type {
  AgentCatalogDTO,
  AgentDirStateDTO,
  DiscoveredAgentDirDTO,
  AuditDTO,
  AgentSkillRequest,
  AgentSkillResult,
  AgentSkillToggleRequest,
  AgentSkillDeleteRequest,
  AgentSkillDeleteResult,
  AgentSkillRepairLinkRequest,
  AgentSkillLinkRequest,
  AgentSkillUnlinkRequest,
  AppConfigDTO,
  CleanupDeleteRequest,
  CleanupReportDTO,
  CleanupResultDTO,
  ClearLogsRequest,
  ClearLogsResult,
  RevealPathRequest,
  SessionDeleteRequest,
  SessionSearchResultDTO,
  SessionsReportDTO,
  LogClientErrorRequest,
  CompareSkillRequest,
  CompareSkillResult,
  DistributeRequest,
  DistributeResult,
  DistributionModeDTO,
  SetDistributionModeRequest,
  ExportResult,
  ExportSkillsRequest,
  RestoreResult,
  RestoreSkillVersionRequest,
  SaveSkillContentRequest,
  SaveSkillNoteRequest,
  SetSkillEnabledRequest,
  SetSkillsEnabledRequest,
  SetSkillTagsRequest,
  SetSkillFavoriteRequest,
  DeleteSkillsRequest,
  SetTagColorRequest,
  TagColorDTO,
  SkillContent,
  SkillGroupDTO,
  SkillGroupRequest,
  SkillNote,
  SkillVersion,
  ImportProjectSkillRequest,
  ProjectSkillDiffDTO,
  ProjectSkillDiffRequest,
  InstallArchiveRequest,
  InstallResult,
  InstallURLRequest,
  SkillsShInstallRequest,
  SiteSkillInstallRequest,
  ListSkillsRequest,
  MarketItemDTO,
  MarketDetailDTO,
  MarketUpdateDTO,
  MarketListRequest,
  MarketSourceDTO, ProjectDistributeRequest, ProjectDTO, ProjectRemoveRequest, ProjectSkillDTO, PromptCategoryDTO, PromptCategoryRequest, PromptDTO,
  PromptLabReviewDTO, PromptLabRewriteDTO, PromptLabSuggestionDTO, PromptScoreDTO,
  LocalModelDTO, LocalModelStatusDTO, PromptLabPolishDTO,
  PromptTipDTO, PromptTipFeedDTO, AddPromptTipRequest,
  MarketListResult,
  PathStatus,
  PingResponse,
  CreateProjectRequest,
  CreatePromptRequest,
  DeletePromptVersionRequest,
  RemoveDistributionRequest,
  RemoveDistributionResult,
  ScanAgentDirsRequest,
  ScanAgentDirsResult,
  HealthReport,
  ScanResult,
  SkillVersionContentRequest,
  UninstallResult,
  DownloadUpdateRequest,
  DownloadedUpdate,
  UpdateInfo,
  RecommendFeedDTO,
  UpdateProjectRequest,
  UpdatePromptRequest,
  PinPromptVersionRequest,
  PinPromptRequest,
  SkillDTO,
  PurgeTrashRequest,
  PurgeTrashResult,
  TrashListRequest,
  TrashListResult,
  TrashStats,
  ExportPromptsResult,
  ImportPromptsResult,
  StorageUsageDTO,
} from "../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../bindings/xinskillvault/internal/vault/service.js";

export interface ServiceFailure {
  code: string;
  message: string;
  detail?: string;
  at: number;
}

/** 最近一次后端调用失败；页面可据此显示具体原因，而不是只显示“失败”。 */
export const lastServiceError = ref<ServiceFailure | null>(null);
export const serviceErrors = ref<ServiceFailure[]>([]);

function capture(error: unknown): void {
  const raw = error as { code?: unknown; message?: unknown; detail?: unknown } | null;
  const failure: ServiceFailure = {
    code: typeof raw?.code === "string" ? raw.code : "E_UNKNOWN",
    message: typeof raw?.message === "string" ? raw.message : String(error ?? t("common.backend_call_failed")),
    detail: typeof raw?.detail === "string" ? raw.detail : undefined,
    at: Date.now(),
  };
  lastServiceError.value = failure;
  serviceErrors.value = [failure, ...serviceErrors.value].slice(0, 30);
}

export function serviceErrorText(fallback: string): string {
  const failure = lastServiceError.value;
  // 浏览器预览下 Wails 绑定抛出的错误没有 message，此时直接给兜底文案，
  // 否则界面会显示一个只有冒号的空提示。
  if (!failure || !failure.message) return fallback;
  return failure.detail ? `${failure.message}：${failure.detail}` : failure.message;
}

export type { AgentDirEntry, MarketDetailDTO, MarketUpdateDTO, AgentSkillRequest, AgentSkillResult, AgentSkillToggleRequest, AgentSkillDeleteRequest, AgentSkillDeleteResult, AgentSkillRepairLinkRequest, AgentSkillLinkRequest, AgentSkillUnlinkRequest, CleanupInfoDTO, CleanupItemDTO, CleanupReportDTO, CleanupResultDTO, CompareSkillRequest, CompareSkillResult, ExportResult, ExportSkillsRequest, ImportProjectSkillRequest, ProjectSkillDiffDTO, ProjectSkillDiffRequest, PurgeTrashResult, RestoreResult, RestoreSkillVersionRequest, SaveSkillContentRequest, SaveSkillNoteRequest, ScanAgentDirsRequest, ScanAgentDirsResult, ScanError, SessionDTO, SessionHitDTO, SessionPartialDTO, SessionSearchResultDTO, SessionsReportDTO, SessionUnsupportedDTO, SkillContent, SkillNote, SkillVersion, TrashItemDTO, TrashStats } from "../../bindings/xinskillvault/internal/ipc/models.js";

export type { AgentCatalogDTO, AgentDirDTO, DiscoveredAgentDirDTO, AgentDirStateDTO, AgentFinding, AuditDTO, TagColorDTO, SetTagColorRequest, SetSkillEnabledRequest, SetSkillTagsRequest, SetSkillFavoriteRequest, SiteSkillInstallRequest, SkillsShInstallRequest, SkillGroupDTO, SkillGroupRequest, ExportPromptsResult, ImportPromptsResult, StorageUsageDTO } from "../../bindings/xinskillvault/internal/ipc/models.js";
export type { RecommendFeedDTO, RecommendSkillDTO } from "../../bindings/xinskillvault/internal/ipc/models.js";
export type { DownloadUpdateRequest, DownloadedUpdate, AppConfigDTO, DeleteSkillsRequest, DistributeRequest, DistributeResult, DistributionModeDTO, SetSkillsEnabledRequest, SetDistributionModeRequest, InstallArchiveRequest, InstallResult, InstallURLRequest, ListSkillsRequest, MarketItemDTO, MarketListRequest, MarketListResult, MarketSourceDTO, ProjectDistributeRequest, ProjectDTO, ProjectRemoveRequest, ProjectSkillDTO, PromptCategoryDTO, PromptCategoryRequest, PromptDTO, PromptLabReviewDTO, PromptLabRewriteDTO, PromptLabSuggestionDTO, PromptScoreDTO, LocalModelDTO, LocalModelStatusDTO, PromptLabPolishDTO, PromptTipDTO, PromptTipFeedDTO, AddPromptTipRequest, PathStatus, PingResponse, CreateProjectRequest, CreatePromptRequest, DeletePromptVersionRequest, RemoveDistributionRequest, RemoveDistributionResult, ScanResult, SkillDTO, UninstallResult, UpdateInfo, UpdateProjectRequest, UpdatePromptRequest, PinPromptVersionRequest, PinPromptRequest };

/** 探测后端是否就绪；浏览器预览返回 null。 */
export async function pingBackend(): Promise<PingResponse | null> {
  try {
    return await VaultService.Ping();
  } catch (error) {
    capture(error);
    return null;
  }
}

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
    capture(error);
    return null;
  }
}

/** 技能健康检查：只读，汇总 SKILL.md、依赖与分发目标的问题。 */
export async function checkSkillsHealth(): Promise<HealthReport | null> {
  try {
    return await VaultService.CheckSkillsHealth();
  } catch (error) {
    capture(error);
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
    capture(error);
    return null;
  }
}

export async function scanSkills(): Promise<ScanResult | null> {
  try {
    return await VaultService.ScanSkills();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 只读探测 Agent 目录；后端不可用时返回空数组。 */
export async function detectAgents(paths: string[]): Promise<PathStatus[]> {
  try {
    const list = await VaultService.DetectAgents(paths);
    return list ?? [];
  } catch (error) {
    capture(error);
    return [];
  }
}

/** 把技能写入 Agent 目录；后端不可用时返回 null。 */
export async function distributeSkills(req: DistributeRequest): Promise<DistributeResult | null> {
  try {
    return await VaultService.Distribute(req);
  } catch (error) {
    capture(error);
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
    capture(error);
    return null;
  }
}

/** 保存链接实现；成功返回 true。 */
export async function setLinkMode(mode: LinkMode): Promise<boolean> {
  try {
    await VaultService.SetLinkMode(mode);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 从 Agent 目录移除分发；后端不可用时返回 null。 */
export async function removeDistribution(req: RemoveDistributionRequest): Promise<RemoveDistributionResult | null> {
  try {
    return await VaultService.RemoveDistribution(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 从本地 ZIP 安装市场技能；后端不可用时返回 null。 */
export async function installArchive(req: InstallArchiveRequest): Promise<InstallResult | null> {
  try {
    return await VaultService.InstallArchive(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 卸载市场安装的技能；后端不可用时返回 null。 */
export async function uninstallSkill(skillId: string): Promise<UninstallResult | null> {
  try {
    return await VaultService.UninstallSkill(skillId);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 从 http(s) 下载 ZIP 并安装；后端不可用时返回 null。 */
export async function installFromURL(req: InstallURLRequest): Promise<InstallResult | null> {
  try {
    return await VaultService.InstallFromURL(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 拉取静态市场索引；后端不可用时返回 null。 */
export async function listMarket(req: MarketListRequest): Promise<MarketListResult | null> {
  try {
    return await VaultService.ListMarket(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 批量读取 skills.sh 技能详情；后端不可用时返回 null。 */
export async function getMarketDetails(urls: string[]): Promise<MarketDetailDTO[] | null> {
  try {
    const result = await VaultService.GetMarketDetails({ urls });
    return result.items ?? [];
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 检查这些技能在上游仓库是否有新提交；后端不可用时返回 null。 */
export async function checkMarketUpdates(
  repos: { slug: string; repo: string; path?: string; ref?: string; commit?: string }[],
): Promise<MarketUpdateDTO[] | null> {
  if (!repos.length) return [];
  try {
    const result = await VaultService.CheckMarketUpdates({ repos });
    return result.items ?? [];
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取后端保存的市场源；不可用时返回 null。 */
export async function getMarketSources(): Promise<MarketSourceDTO[] | null> {
  try {
    return await VaultService.GetMarketSources();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 保存市场源；成功返回规范化后的列表。 */
export async function saveMarketSources(sources: MarketSourceDTO[]): Promise<MarketSourceDTO[] | null> {
  try {
    return await VaultService.SetMarketSources(sources);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function listProjects(): Promise<ProjectDTO[] | null> {
  try {
    return await VaultService.ListProjects();
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function createProject(req: CreateProjectRequest): Promise<ProjectDTO | null> {
  try {
    return await VaultService.CreateProject(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function updateProject(req: UpdateProjectRequest): Promise<ProjectDTO | null> {
  try {
    return await VaultService.UpdateProject(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function deleteProject(id: string): Promise<boolean> {
  try {
    await VaultService.DeleteProject(id);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

export async function setProjectAgents(id: string, agents: string[]): Promise<boolean> {
  try {
    await VaultService.SetProjectAgents(id, agents);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

export async function setProjectSkills(id: string, skills: ProjectSkillDTO[]): Promise<boolean> {
  try {
    await VaultService.SetProjectSkills(id, skills);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

export async function distributeProject(req: ProjectDistributeRequest): Promise<DistributeResult | null> {
  try {
    return await VaultService.DistributeProject(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function removeProjectDistribution(req: ProjectRemoveRequest): Promise<RemoveDistributionResult | null> {
  try {
    return await VaultService.RemoveProjectDistribution(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function listPrompts(): Promise<PromptDTO[] | null> {
  try {
    return await VaultService.ListPrompts();
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function createPrompt(req: CreatePromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.CreatePrompt(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function updatePrompt(req: UpdatePromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.UpdatePrompt(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 设置或取消某个版本的置顶；置顶版本是卡片默认展示内容。 */
export async function pinPromptVersion(req: PinPromptVersionRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.PinPromptVersion(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 设置或取消提示词卡片的置顶；同一时间只有一个。 */
export async function pinPrompt(req: PinPromptRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.PinPrompt(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function deletePrompt(id: string): Promise<boolean> {
  try {
    await VaultService.DeletePrompt(id);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

export async function deletePromptVersion(req: DeletePromptVersionRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.DeletePromptVersion(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/**
 * 体检一段提示词（Prompt Lab）。
 *
 * 后端是纯规则引擎：不联网、不调模型、不写磁盘，同样的输入永远同样的分数。
 * 后端不可用（浏览器预览）时返回 null，页面走空态。
 */
export async function reviewPrompt(text: string): Promise<PromptLabReviewDTO | null> {
  try {
    return await VaultService.ReviewPrompt(text);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 采纳某一条 finding：后端在当前文本上重新体检，再应用该 rule 的第 occurrence 条改动。 */
export async function applyPromptFix(
  text: string,
  rule: string,
  occurrence: number,
): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyPromptFix(text, rule, occurrence);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 应用全部安全自动修（不改写作者原话，插入的占位带【待补充：…】）。 */
export async function applyAllPromptFixes(text: string): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyAllPromptFixes(text);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 从技巧清单缓存 + 我的提示词库里找至多 3 条「可借鉴」；后端不可用时返回 null。 */
export async function suggestPromptTips(
  text: string,
  excludePromptId: string,
): Promise<PromptLabSuggestionDTO[] | null> {
  try {
    return await VaultService.SuggestPromptTips(text, excludePromptId);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 把没有分节的提示词按模板重排：只搬原句、补小节标题，不改写内容。 */
export async function applyPromptTemplate(text: string): Promise<PromptLabRewriteDTO | null> {
  try {
    return await VaultService.ApplyPromptTemplate(text);
  } catch (error) {
    capture(error);
    return null;
  }
}

/**
 * 探测本机的模型运行时（Ollama / llama.cpp / LM Studio）。
 *
 * 只连 127.0.0.1，不上传任何数据。没探到不是错误（返回 available=false），
 * 后端不可用（浏览器预览）时返回 null。
 */
export async function localModelStatus(): Promise<LocalModelStatusDTO | null> {
  try {
    return await VaultService.LocalModelStatus();
  } catch (error) {
    capture(error);
    return null;
  }
}

/**
 * 让本地模型按一条 finding 改它所在的那一句。
 *
 * 后端会先过闸门（占位符不丢、不多出 error、分数至少 +2）再决定采不采纳：
 * accepted=false 时返回的 text/review 就是原文，调用方不用自己回滚。
 */
export async function polishPromptFinding(
  text: string,
  rule: string,
  occurrence: number,
  providerId: string,
  model: string,
): Promise<PromptLabPolishDTO | null> {
  try {
    return await VaultService.PolishPromptFinding(text, rule, occurrence, providerId, model);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 用一条极短的对话测试本地模型能不能用；成功返回回复正文（最多 120 字）。 */
export async function testLocalModel(providerId: string, model: string): Promise<string | null> {
  try {
    return await VaultService.TestLocalModel(providerId, model);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 提示词库里每条的体检分数（后端按正文哈希缓存）；后端不可用时返回 null。 */
export async function listPromptScores(): Promise<PromptScoreDTO[] | null> {
  try {
    return await VaultService.ListPromptScores();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取应用配置；后端不可用时返回 null。 */
export async function getAppConfig(): Promise<AppConfigDTO | null> {
  try {
    return await VaultService.GetConfig();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 保存应用配置；成功返回后端规范化结果。 */
export async function saveAppConfig(req: AppConfigDTO): Promise<AppConfigDTO | null> {
  try {
    return await VaultService.SaveConfig(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 清除日志；includeErrors 为 true 时同时删除 error.log。 */
export async function clearLogs(req: ClearLogsRequest): Promise<ClearLogsResult | null> {
  try {
    return await VaultService.ClearLogs(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 将前端未捕获错误写入 error.log；失败时静默，避免日志上报递归。 */
export async function logClientError(req: LogClientErrorRequest): Promise<void> {
  try {
    await VaultService.LogClientError(req);
  } catch {
    /* 日志上报失败不能再次触发上报 */
  }
}

/**
 * 上报当前是否有弹窗挡住界面。
 *
 * 后端窗口关闭钩子据此把「点 × 」理解为「先关弹窗」，避免误退出程序。
 */
export async function reportModal(open: boolean): Promise<void> {
  try {
    await VaultService.ReportModal(open);
  } catch {
    // 上报失败不影响界面，静默忽略。
  }
}

/** 前端关闭确认：收起窗口或退出应用；可选记住本次选择。 */
export async function resolveClose(action: "tray" | "quit", remember: boolean): Promise<boolean> {
  try {
    await VaultService.ResolveClose(action, remember);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 检查 GitHub Releases 最新版本；失败返回 null。 */
export async function checkUpdate(): Promise<UpdateInfo | null> {
  try {
    return await VaultService.CheckUpdate();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 下载更新安装包；失败返回 null。 */
export async function downloadUpdate(payload: DownloadUpdateRequest): Promise<DownloadedUpdate | null> {
  try {
    return await VaultService.DownloadUpdate(payload);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 运行已下载的更新安装包；失败返回 false。 */
export async function runUpdate(path: string): Promise<boolean> {
  try {
    await VaultService.RunUpdate(path);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 重建技能索引；后端不可用时返回 null。 */
export async function rebuildIndex(): Promise<ScanResult | null> {
  try {
    return await VaultService.RebuildIndex();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 清空回收站；后端不可用时返回 null。 */
export async function emptyTrash(): Promise<number | null> {
  try {
    return await VaultService.EmptyTrash();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取回收站统计；后端不可用时返回 null。 */
export async function getTrashStats(): Promise<TrashStats | null> {
  try {
    return await VaultService.TrashStats();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 在资源管理器中打开已知目录；后端不可用时返回 false。 */
export async function openPath(which: "skills" | "data" | "prompts"): Promise<boolean> {
  try {
    await VaultService.OpenPath(which);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 在资源管理器中打开某个 Agent 的技能目录；后端不可用时返回 false。 */
export async function openAgentDir(path: string): Promise<boolean> {
  try {
    await VaultService.OpenAgentDir(path);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 导出备份包；后端不可用时返回 null。 */
export async function exportBackup(): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportBackup();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 导出诊断包；后端不可用时返回 null。 */
export async function exportDiagnostics(): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportDiagnostics();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 对比 Agent 技能目录与技能库；后端不可用时返回 null。 */
export async function scanAgentDirs(request: ScanAgentDirsRequest): Promise<ScanAgentDirsResult | null> {
  try {
    return await VaultService.ScanAgentDirs(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 从 Agent 目录导入或更新技能；后端不可用时返回 null。 */
export async function importAgentSkill(request: AgentSkillRequest): Promise<AgentSkillResult | null> {
  try {
    return await VaultService.ImportAgentSkill(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 启用/禁用指定 Agent 目录中的技能；后端不可用时返回 false。 */
export async function setAgentSkillEnabled(request: AgentSkillToggleRequest): Promise<boolean> {
  try {
    await VaultService.SetAgentSkillEnabled(request);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 删除指定 Agent 目录中的技能副本；后端不可用时返回 false。 */
export async function deleteAgentSkill(request: AgentSkillDeleteRequest): Promise<AgentSkillDeleteResult | null> {
  try {
    return await VaultService.DeleteAgentSkill(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 把无效 Agent 链接重新指向技能库同名 Skill；后端不可用时返回 false。 */
export async function repairAgentLink(request: AgentSkillRepairLinkRequest): Promise<boolean> {
  try {
    await VaultService.RepairAgentLink(request);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 把 Agent 本地技能改为技能库链接；后端不可用时返回 false。 */
export async function linkAgentSkill(request: AgentSkillLinkRequest): Promise<boolean> {
  try {
    await VaultService.LinkAgentSkill(request);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 解除 Agent 技能与技能库的链接；后端不可用时返回 false。 */
export async function unlinkAgentSkill(request: AgentSkillUnlinkRequest): Promise<boolean> {
  try {
    await VaultService.UnlinkAgentSkill(request);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}

/** 对比技能库副本与 Agent 目录；后端不可用时返回 null。 */
export async function compareSkill(request: CompareSkillRequest): Promise<CompareSkillResult | null> {
  try {
    return await VaultService.CompareSkill(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取技能真实 SKILL.md；后端不可用时返回 null。 */
export async function getSkillContent(skillId: string): Promise<SkillContent | null> {
  try {
    return await VaultService.GetSkillContent(skillId);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 保存技能 SKILL.md；后端不可用时返回 null。 */
export async function saveSkillContent(request: SaveSkillContentRequest): Promise<SkillContent | null> {
  try {
    return await VaultService.SaveSkillContent(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取技能快照列表；后端不可用时返回 null。 */
export async function listSkillVersions(skillId: string): Promise<SkillVersion[] | null> {
  try {
    return await VaultService.ListSkillVersions(skillId);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 恢复某个技能快照；后端不可用时返回 null。 */
export async function restoreSkillVersion(request: RestoreSkillVersionRequest): Promise<SkillContent | null> {
  try {
    return await VaultService.RestoreSkillVersion(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 导出真实技能目录；后端不可用时返回 null。 */
export async function exportSkills(request: ExportSkillsRequest): Promise<ExportResult | null> {
  try {
    return await VaultService.ExportSkills(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 读取技能笔记；后端不可用时返回 null。 */
export async function getSkillNote(skillId: string): Promise<SkillNote | null> {
  try {
    return await VaultService.GetSkillNote(skillId);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 保存技能笔记；后端不可用时返回 null。 */
export async function saveSkillNote(request: SaveSkillNoteRequest): Promise<SkillNote | null> {
  try {
    return await VaultService.SaveSkillNote(request);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 选择备份 zip 并放到 pending-restore；下次启动时应用。 */
export async function importBackup(): Promise<RestoreResult | null> {
  try {
    return await VaultService.ImportBackup();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 选择本地技能压缩包；取消返回空字符串，后端不可用返回 null。 */
export async function pickArchive(): Promise<string | null> {
  try {
    return await VaultService.PickArchive();
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function listPromptCategories(): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.ListPromptCategories(); } catch (error) { capture(error); return null; }
}
/** 提示词技巧清单：每次都以线上为准，失败时回退缓存。 */
export async function getPromptTips(refresh = false): Promise<PromptTipFeedDTO | null> {
  try {
    return await VaultService.GetPromptTips({ sourceUrl: "", query: "", limit: 0, refresh });
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 把一条技巧加进「我的提示词」；分类不存在时后端会自动创建。 */
export async function addPromptTip(req: AddPromptTipRequest): Promise<PromptDTO | null> {
  try {
    return await VaultService.AddPromptTip(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function createPromptCategory(name: string): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.CreatePromptCategory(name); } catch (error) { capture(error); return null; }
}
export async function renamePromptCategory(request: PromptCategoryRequest): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.RenamePromptCategory(request); } catch (error) { capture(error); return null; }
}
export async function deletePromptCategory(name: string): Promise<PromptCategoryDTO[] | null> {
  try { return await VaultService.DeletePromptCategory(name); } catch (error) { capture(error); return null; }
}

export async function listSkillGroups(): Promise<SkillGroupDTO[] | null> {
  try { return await VaultService.ListSkillGroups(); } catch (error) { capture(error); return null; }
}
export async function createSkillGroup(req: SkillGroupRequest): Promise<SkillGroupDTO | null> {
  try { return await VaultService.CreateSkillGroup(req); } catch (error) { capture(error); return null; }
}
export async function updateSkillGroup(req: SkillGroupRequest): Promise<SkillGroupDTO | null> {
  try { return await VaultService.UpdateSkillGroup(req); } catch (error) { capture(error); return null; }
}
export async function deleteSkillGroup(id: string): Promise<boolean> {
  try { await VaultService.DeleteSkillGroup(id); return true; } catch (error) { capture(error); return false; }
}

export async function getAgentDirState(): Promise<AgentDirStateDTO | null> {
  try { return await VaultService.GetAgentDirState(); } catch (error) { capture(error); return null; }
}
export async function saveAgentDirState(state: AgentDirStateDTO): Promise<boolean> {
  try { await VaultService.SaveAgentDirState(state); return true; } catch (error) { capture(error); return false; }
}

export async function installSkillsSh(req: SkillsShInstallRequest): Promise<InstallResult | null> {
  try { return await VaultService.InstallSkillsSh(req); } catch (error) { capture(error); return null; }
}

export async function installSiteSkill(req: SiteSkillInstallRequest): Promise<InstallResult | null> {
  try { return await VaultService.InstallSiteSkill(req); } catch (error) { capture(error); return null; }
}

export async function listAudit(limit = 50): Promise<AuditDTO[] | null> {
  try { return await VaultService.ListAudit(limit); } catch (error) { capture(error); return null; }
}

/**
 * 选择系统目录；取消返回空字符串，浏览器预览返回 null。
 * purpose 只影响选择器标题，默认按分发目录处理。
 */
export async function pickDirectory(
  purpose: "distribute" | "backup" | "import" | "prompt" | "prompt-export" | "prompt-import" = "distribute",
): Promise<string | null> {
  try { return await VaultService.PickDirectory({ purpose }); } catch (error) { capture(error); return null; }
}

/** 导出提示词到目录；返回导出的版本文件数，失败/取消返回 null。 */
export async function exportPrompts(req: { dir: string; id?: string; category?: string }): Promise<ExportPromptsResult | null> {
  try {
    return await VaultService.ExportPrompts(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 从目录导入提示词。 */
export async function importPrompts(dir: string): Promise<ImportPromptsResult | null> {
  try {
    return await VaultService.ImportPrompts({ dir });
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 各目录的存储占用；后端不可用返回 null。 */
export async function getStorageUsage(): Promise<StorageUsageDTO | null> {
  try {
    return await VaultService.GetStorageUsage();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 默认提示词目录的绝对路径；后端不可用时返回空串。 */
export async function defaultPromptRoot(): Promise<string> {
  try { return await VaultService.DefaultPromptRoot(); } catch (error) { capture(error); return ""; }
}

export async function setSkillEnabled(req: SetSkillEnabledRequest): Promise<boolean> {
  try { await VaultService.SetSkillEnabled(req); return true; } catch (error) { capture(error); return false; }
}
export async function setSkillTags(req: SetSkillTagsRequest): Promise<boolean> {
  try { await VaultService.SetSkillTags(req); return true; } catch (error) { capture(error); return false; }
}
export async function setSkillFavorite(req: SetSkillFavoriteRequest): Promise<boolean> {
  try { await VaultService.SetSkillFavorite(req); return true; } catch (error) { capture(error); return false; }
}

export async function getAgentCatalog(): Promise<AgentCatalogDTO[] | null> {
  try { return await VaultService.GetAgentCatalog(); } catch (error) { capture(error); return null; }
}

/** 扫描本机，找出所有像技能目录的路径（含清单外的）。 */
export async function discoverAgentDirs(): Promise<DiscoveredAgentDirDTO[] | null> {
  try { return await VaultService.DiscoverAgentDirs(); } catch (error) { capture(error); return null; }
}

export async function listTagColors(): Promise<TagColorDTO[] | null> {
  try { return await VaultService.ListTagColors(); } catch (error) { capture(error); return null; }
}
export async function setTagColor(req: SetTagColorRequest): Promise<boolean> {
  try { await VaultService.SetTagColor(req); return true; } catch (error) { capture(error); return false; }
}

export async function listDistributionModes(agentId: string): Promise<DistributionModeDTO[] | null> {
  try { return await VaultService.ListDistributionModes(agentId); } catch (error) { capture(error); return null; }
}
export async function setDistributionMode(req: SetDistributionModeRequest): Promise<DistributionModeDTO | null> {
  try { return await VaultService.SetDistributionMode(req); } catch (error) { capture(error); return null; }
}

export async function deleteSkill(skillId: string): Promise<UninstallResult | null> {
  try { return await VaultService.DeleteSkill(skillId); } catch (error) { capture(error); return null; }
}

export async function setSkillsEnabled(req: SetSkillsEnabledRequest): Promise<UninstallResult | null> {
  try { return await VaultService.SetSkillsEnabled(req); } catch (error) { capture(error); return null; }
}
export async function deleteSkills(req: DeleteSkillsRequest): Promise<UninstallResult | null> {
  try { return await VaultService.DeleteSkills(req); } catch (error) { capture(error); return null; }
}

export async function restoreTrash(name: string): Promise<boolean> {
  try { await VaultService.RestoreTrash({ name }); return true; } catch (error) { capture(error); return false; }
}

export async function importProjectSkill(req: ImportProjectSkillRequest): Promise<AgentSkillResult | null> {
  try { return await VaultService.ImportProjectSkill(req); } catch (error) { capture(error); return null; }
}

export async function compareProjectSkill(req: ProjectSkillDiffRequest): Promise<ProjectSkillDiffDTO | null> {
  try { return await VaultService.CompareProjectSkill(req); } catch (error) { capture(error); return null; }
}

export async function adoptAgentSkill(req: AgentSkillRequest): Promise<AgentSkillResult | null> {
  try { return await VaultService.AdoptAgentSkill(req); } catch (error) { capture(error); return null; }
}

export async function listTrashPage(req: TrashListRequest): Promise<TrashListResult | null> {
  try { return await VaultService.ListTrashPage(req); } catch (error) { capture(error); return null; }
}

/** 从磁盘彻底删除回收站条目；后端不可用时返回 null。 */
export async function purgeTrash(names: string[]): Promise<PurgeTrashResult | null> {
  try {
    const req: PurgeTrashRequest = { names };
    return await VaultService.PurgeTrash(req);
  } catch (error) {
    capture(error);
    return null;
  }
}

export async function compareProjectSkills(projectId: string): Promise<ProjectSkillDiffDTO[] | null> {
  try { return await VaultService.CompareProjectSkills(projectId); } catch (error) { capture(error); return null; }
}

export async function exportBackupToFolder(dir: string): Promise<ExportResult | null> {
  try { return await VaultService.ExportBackupToFolder(dir); } catch (error) { capture(error); return null; }
}

export async function cleanupBackups(): Promise<number | null> {
  try { return await VaultService.CleanupBackups(); } catch (error) { capture(error); return null; }
}

export async function openExternalURL(url: string): Promise<boolean> {
  try { await VaultService.OpenExternalURL(url); return true; } catch (error) { capture(error); return false; }
}

/** 读取推荐清单；缓存位于 ~/.xin-skill-vault/recommend.json。 */
export async function getRecommendations(refresh = false): Promise<RecommendFeedDTO | null> {
  try {
    return await VaultService.GetRecommendations({ sourceUrl: "", query: "", limit: 0, refresh });
  } catch (error) {
    capture(error);
    return null;
  }
}

/* ---------- 会话模块 ---------- */

/** 会话列表：本机所有已支持的 Agent 的会话记录。 */
export async function listSessions(): Promise<SessionsReportDTO | null> {
  try {
    return await VaultService.ListSessions();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 在全部会话文件里做字面量搜索。 */
export async function searchSessions(query: string, limit = 200): Promise<SessionSearchResultDTO | null> {
  try {
    return await VaultService.SearchSessions({ query, limit });
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 删除会话记录：进系统回收站，不是永久删除。 */
export async function deleteSessions(paths: string[]): Promise<CleanupResultDTO | null> {
  try {
    return await VaultService.DeleteSessions({ paths } satisfies SessionDeleteRequest);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 清理扫描：返回全部可清理项。 */
export async function scanCleanup(): Promise<CleanupReportDTO | null> {
  try {
    return await VaultService.ScanCleanup();
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 清理：把选中的项移进系统回收站。 */
export async function runCleanup(paths: string[]): Promise<CleanupResultDTO | null> {
  try {
    return await VaultService.RunCleanup({ paths } satisfies CleanupDeleteRequest);
  } catch (error) {
    capture(error);
    return null;
  }
}

/** 在文件管理器中显示一个已扫描到的路径。 */
export async function revealSessionPath(path: string): Promise<boolean> {
  try {
    await VaultService.RevealSessionPath({ path } satisfies RevealPathRequest);
    return true;
  } catch (error) {
    capture(error);
    return false;
  }
}
