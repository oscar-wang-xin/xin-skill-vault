/**
 * 后端服务的薄适配层（桶文件）。
 *
 * 页面只依赖这里，不直接 import 生成的 bindings；
 * 浏览器单独预览（没有 Wails 运行时）时，调用会抛错，由调用方决定是否降级。
 *
 * 实现按域拆在同目录模块里，这里只负责统一出口，对外导出面与拆分前一致。
 */
export type { AgentDirEntry, MarketDetailDTO, MarketUpdateDTO, AgentSkillRequest, AgentSkillResult, AgentSkillToggleRequest, AgentSkillDeleteRequest, AgentSkillDeleteResult, AgentSkillRepairLinkRequest, AgentSkillLinkRequest, AgentSkillUnlinkRequest, CleanupInfoDTO, CleanupItemDTO, CleanupReportDTO, CleanupResultDTO, CompareSkillRequest, CompareSkillResult, ExportResult, ExportSkillsRequest, ImportProjectSkillRequest, ProjectSkillDiffDTO, ProjectSkillDiffRequest, PurgeTrashResult, RestoreResult, RestoreSkillVersionRequest, SaveSkillContentRequest, SaveSkillNoteRequest, ScanAgentDirsRequest, ScanAgentDirsResult, ScanError, SessionDTO, SessionHitDTO, SessionPartialDTO, SessionSearchResultDTO, SessionsReportDTO, SessionUnsupportedDTO, SkillContent, SkillNote, SkillVersion, TrashItemDTO, TrashStats } from "../../../bindings/xinskillvault/internal/ipc/models.js";

export type { AgentCatalogDTO, AgentDirDTO, DiscoveredAgentDirDTO, AgentDirStateDTO, AgentFinding, AuditDTO, TagColorDTO, SetTagColorRequest, SetSkillEnabledRequest, SetSkillTagsRequest, SetSkillFavoriteRequest, SiteSkillInstallRequest, SkillsShInstallRequest, SkillGroupDTO, SkillGroupRequest, ExportPromptsResult, ImportPromptsResult, StorageUsageDTO } from "../../../bindings/xinskillvault/internal/ipc/models.js";
export type { RecommendFeedDTO, RecommendSkillDTO } from "../../../bindings/xinskillvault/internal/ipc/models.js";
export type { DownloadUpdateRequest, DownloadedUpdate, AppConfigDTO, HelperConfigDTO, HelperStatusDTO, DeleteSkillsRequest, DistributeRequest, DistributeResult, DistributionModeDTO, SetSkillsEnabledRequest, SetDistributionModeRequest, InstallArchiveRequest, InstallResult, InstallURLRequest, ListSkillsRequest, MarketItemDTO, MarketListRequest, MarketListResult, MarketSourceDTO, ProjectDistributeRequest, ProjectDTO, ProjectRemoveRequest, ProjectSkillDTO, PromptCategoryDTO, PromptCategoryRequest, PromptDTO, PromptLabReviewDTO, PromptLabRewriteDTO, PromptLabSuggestionDTO, PromptScoreDTO, PromptTipDTO, PromptTipFeedDTO, AddPromptTipRequest, PathStatus, PingResponse, CreateProjectRequest, CreatePromptRequest, DeletePromptVersionRequest, RemoveDistributionRequest, RemoveDistributionResult, ScanResult, SkillDTO, UninstallResult, UpdateInfo, UpdateProjectRequest, UpdatePromptRequest, PinPromptVersionRequest, PinPromptRequest } from "../../../bindings/xinskillvault/internal/ipc/models.js";

export type { ServiceFailure } from "./shared";
export { lastServiceError, serviceErrors, serviceErrorText } from "./shared";

export {
  pingBackend,
  getRuntimePlatform,
  getStartupAction,
  takePendingOpenSettings,
  getAppConfig,
  saveAppConfig,
  getHelperConfig,
  saveHelperConfig,
  getHelperStatus,
  clearLogs,
  logClientError,
  logClientEvent,
  reportModal,
  resolveClose,
} from "./app-config";

export {
  listSkillsStrict,
  checkSkillsHealth,
  getSkillVersionContent,
  scanSkills,
  rebuildIndex,
  getSkillContent,
  saveSkillContent,
  listSkillVersions,
  restoreSkillVersion,
  exportSkills,
  getSkillNote,
  saveSkillNote,
  deleteSkill,
  setSkillEnabled,
  setSkillTags,
  setSkillFavorite,
  setSkillsEnabled,
  deleteSkills,
  listSkillGroups,
  createSkillGroup,
  updateSkillGroup,
  deleteSkillGroup,
  listTagColors,
  setTagColor,
  listAudit,
} from "./skills";

export type { LinkMode } from "./distribution";
export {
  detectAgents,
  distributeSkills,
  getLinkMode,
  setLinkMode,
  removeDistribution,
  listDistributionModes,
  setDistributionMode,
  openPath,
  openAgentDir,
} from "./distribution";

export {
  scanAgentDirs,
  importAgentSkill,
  setAgentSkillEnabled,
  deleteAgentSkill,
  repairAgentLink,
  linkAgentSkill,
  unlinkAgentSkill,
  compareSkill,
  adoptAgentSkill,
  getAgentCatalog,
  discoverAgentDirs,
  getAgentDirState,
  saveAgentDirState,
} from "./agents";

export {
  installArchive,
  uninstallSkill,
  installFromURL,
  installSkillsSh,
  installSiteSkill,
  listMarket,
  getMarketDetails,
  checkMarketUpdates,
  getMarketSources,
  saveMarketSources,
} from "./market";

export {
  listProjects,
  createProject,
  updateProject,
  deleteProject,
  setProjectAgents,
  setProjectSkills,
  distributeProject,
  removeProjectDistribution,
  importProjectSkill,
  compareProjectSkill,
  compareProjectSkills,
} from "./projects";

export {
  listPrompts,
  listPromptAssets,
  addPromptAsset,
  updatePromptAssetNote,
  deletePromptAsset,
  openPromptAsset,
  promptAssetURL,
  createPrompt,
  updatePrompt,
  pinPromptVersion,
  pinPrompt,
  deletePrompt,
  deletePromptVersion,
  reviewPrompt,
  applyPromptFix,
  applyAllPromptFixes,
  suggestPromptTips,
  applyPromptTemplate,
  listPromptScores,
  listPromptCount,
  listPromptCategories,
  createPromptCategory,
  renamePromptCategory,
  deletePromptCategory,
  getPromptTips,
  addPromptTip,
  exportPrompts,
  importPrompts,
  defaultPromptRoot,
  promptInboxStatus,
  importPromptInbox,
  openPromptInboxDir,
  promptInboxSkillStatus,
  installPromptInboxSkill,
  batchUpdatePrompts,
} from "./prompts";

export { checkUpdate, downloadUpdate, runUpdate } from "./updates";

export { emptyTrash, getTrashStats, restoreTrash, listTrashPage, purgeTrash } from "./trash";

export type { OpenExternalResult } from "./system";
export {
  exportBackup,
  exportDiagnostics,
  exportBackupToFolder,
  cleanupBackups,
  importBackup,
  pickArchive,
  pickDirectory,
  getStorageUsage,
  openExternalURL,
  getRecommendations,
} from "./system";

export {
  listSessions,
  searchSessions,
  deleteSessions,
  scanCleanup,
  runCleanup,
  revealSessionPath,
} from "./sessions";
