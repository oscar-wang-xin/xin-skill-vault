/**
 * 仓库状态：技能、Agent、项目共用同一份数据源。
 *
 *   - 市场安装 → 写入 skills
 *   - 分发 → 写回 skill.agents 与 agent.count
 *   - 技能库 / Agent 页只读这里
 *
 * 桌面端启动后从 Go 服务拉取真实技能库；浏览器预览或服务不可用时保留示例数据。
 */
import { defineStore } from "pinia";

import sampleData from "@/lib/sample-data";
import { PRESET_AGENT_DIRS } from "@/lib/agent-scan";
import { EXAMPLE_USER_DIRS } from "@/lib/agent-catalog";
import { mergeAgentDirs, splitLegacyAgentDirs, type AgentDirOverride } from "@/lib/agent-dirs";
import { applyTagColors } from "@/lib/tags";
import { notifyVaultChanged, type VaultChangeScope } from "@/lib/vault-events";
import type { Agent, AgentDir, MarketItem, Project, Skill, SkillGroup } from "@/lib/types";
import {
  detectAgents,
  distributeSkills,
  createProject as createProjectBackend,
  createSkillGroup as createSkillGroupBackend,
  deleteProject as deleteProjectBackend,
  deleteSkill as deleteSkillBackend,
  deleteSkillGroup as deleteSkillGroupBackend,
  distributeProject as distributeProjectBackend,
  emptyTrash as emptyTrashBackend,
  exportSkills as exportSkillsBackend,
  getAgentCatalog,
  getAgentDirState,
  getSkillContent as getSkillContentBackend,
  getSkillNote as getSkillNoteBackend,
  getTrashStats as getTrashStatsBackend,
  compareSkill as compareSkillBackend,
  importAgentSkill as importAgentSkillBackend,
  adoptAgentSkill as adoptAgentSkillBackend,
  importProjectSkill as importProjectSkillBackend,
  compareProjectSkill as compareProjectSkillBackend,
  compareProjectSkills as compareProjectSkillsBackend,
  listSkillVersions as listSkillVersionsBackend,
  saveAgentDirState,
  saveSkillContent as saveSkillContentBackend,
  saveSkillNote as saveSkillNoteBackend,
  setSkillEnabled as setSkillEnabledBackend,
  setAgentSkillEnabled as setAgentSkillEnabledBackend,
  deleteAgentSkill as deleteAgentSkillBackend,
  setSkillsEnabled as setSkillsEnabledBackend,
  setSkillTags as setSkillTagsBackend,
  setSkillFavorite as setSkillFavoriteBackend,
  deleteSkills as deleteSkillsBackend,
  setTagColor as setTagColorBackend,
  scanAgentDirs as scanAgentDirsBackend,
  restoreSkillVersion as restoreSkillVersionBackend,
  getLinkMode,
  installFromURL,
  installSkillsSh as installSkillsShBackend,
  installSiteSkill as installSiteSkillBackend,
  listAudit,
  listProjects,
  listPrompts,
  listSkillGroups as listSkillGroupsBackend,
  listTagColors,
  listSkillsStrict,
  installArchive as installArchiveBackend,
  pingBackend,
  removeDistribution,
  removeProjectDistribution as removeProjectDistributionBackend,
  rebuildIndex as rebuildIndexBackend,
  repairAgentLink as repairAgentLinkBackend,
  linkAgentSkill as linkAgentSkillBackend,
  unlinkAgentSkill as unlinkAgentSkillBackend,
  scanSkills,
  setLinkMode as persistLinkMode,
  setProjectAgents as setProjectAgentsBackend,
  setProjectSkills as setProjectSkillsBackend,
  updateProject as updateProjectBackend,
  updateSkillGroup as updateSkillGroupBackend,
  uninstallSkill as uninstallSkillBackend,
  type DistributeResult,
  type AgentSkillToggleRequest,
  type AgentSkillDeleteRequest,
  type AgentSkillRepairLinkRequest,
  type AgentSkillLinkRequest,
  type AgentSkillUnlinkRequest,
  type ProjectDTO,
  type ImportProjectSkillRequest,
  type ProjectSkillDiffDTO,
  type ProjectSkillDiffRequest,
  type InstallArchiveRequest,
  type InstallResult,
  type InstallURLRequest,
  type SiteSkillInstallRequest,
  type SkillsShInstallRequest,
  type LinkMode,
  type RemoveDistributionResult,
  type AgentCatalogDTO,
  type AgentDirStateDTO,
  type AgentFinding,
  type AuditDTO,
  type AgentSkillRequest,
  type AgentSkillResult,
  type CompareSkillRequest,
  type CompareSkillResult,
  type ExportResult,
  type ExportSkillsRequest,
  type RestoreSkillVersionRequest,
  type SaveSkillContentRequest,
  type SaveSkillNoteRequest,
  type SetSkillEnabledRequest,
  type SetSkillsEnabledRequest,
  type DeleteSkillsRequest,
  type SetSkillTagsRequest,
  type SetTagColorRequest,
  type AgentDirEntry,
  type ScanAgentDirsResult,
  type ScanResult,
  type SkillContent,
  type SkillDTO,
  type SkillGroupDTO,
  type SkillGroupRequest,
  type SkillNote,
  type SkillVersion,
  type TrashStats,
  type UninstallResult,
} from "@/services/vault";

const INSTALLED_KEY = "xsv2-installed-skills";
/** 扫描本机后新增的 Agent；桌面端由后端返回并持久化。 */
const EXTRA_AGENTS_KEY = "xsv2-extra-agents";
/** 上次探测到的 Agent 展示数据；用于总览首屏立即渲染，随后由真实扫描覆盖。 */
const KNOWN_AGENTS_KEY = "xsv2-known-agents";
const KNOWN_AGENTS_MAX_AGE = 24 * 60 * 60 * 1000;
/** Agent 目录清单：系统预置 / 用户自定义 / 对系统项的改动 三层分开存 */
const AGENT_USER_KEY = "xsv2-agent-dirs-user";
const AGENT_OVERRIDES_KEY = "xsv2-agent-dirs-overrides";
/** v2 的扁平存档，迁移后删除 */
const AGENT_LEGACY_KEY = "xsv2-agent-dirs";
const AGENT_DIRS_VERSION_KEY = "xsv2-agent-dirs-version";
const LINK_MODE_KEY = "xsv2-link-mode";
const AGENT_DIRS_VERSION = 3;

let agentScanInFlight: Promise<ScanAgentDirsResult | null> | null = null;

const readJSON = <T>(key: string, fallback: T): T => {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
};

const writeAgentStorage = (user: AgentDir[], overrides: Record<string, AgentDirOverride>) => {
  try {
    localStorage.setItem(AGENT_USER_KEY, JSON.stringify(user));
    localStorage.setItem(AGENT_OVERRIDES_KEY, JSON.stringify(overrides));
    localStorage.setItem(AGENT_DIRS_VERSION_KEY, String(AGENT_DIRS_VERSION));
  } catch {
    /* 存不下也不影响本次使用 */
  }
};

const loadAgentDirs = (): { user: AgentDir[]; overrides: Record<string, AgentDirOverride> } => {
  const hasNew =
    localStorage.getItem(AGENT_USER_KEY) !== null || localStorage.getItem(AGENT_OVERRIDES_KEY) !== null;
  const legacy = readJSON<AgentDir[] | null>(AGENT_LEGACY_KEY, null);

  // v2 → v3：把扁平列表拆成「自定义」+「对系统项的改动」
  if (!hasNew && Array.isArray(legacy) && legacy.length) {
    const split = splitLegacyAgentDirs(legacy, PRESET_AGENT_DIRS);
    writeAgentStorage(split.user, split.overrides);
    localStorage.removeItem(AGENT_LEGACY_KEY);
    return split;
  }

  const storedUser = readJSON<AgentDir[] | null>(AGENT_USER_KEY, null);
  const user = storedUser ?? (import.meta.env.DEV ? EXAMPLE_USER_DIRS.map((d) => ({ ...d })) : []);
  if (storedUser === null) writeAgentStorage(user, readJSON(AGENT_OVERRIDES_KEY, {}));

  return {
    user,
    overrides: readJSON<Record<string, AgentDirOverride>>(AGENT_OVERRIDES_KEY, {}),
  };
};

const initialAgentDirs = loadAgentDirs();
const initialMerged = mergeAgentDirs(PRESET_AGENT_DIRS, initialAgentDirs.user, initialAgentDirs.overrides);

/** 浏览器预览用：后端不可用时记住链接方式。 */
const readLocalLinkMode = (): LinkMode => {
  try {
    return localStorage.getItem(LINK_MODE_KEY) === "symlink" ? "symlink" : "junction";
  } catch {
    return "junction";
  }
};

const seedSkills = (): Skill[] =>
  (sampleData.skills as Skill[]).map((s) => ({ ...s, tags: [...(s.tags || [])], agents: [...(s.agents || [])] }));

const seedAgents = (): Agent[] => (sampleData.agents as Agent[]).map((a) => ({ ...a }));

const seedProjects = (): Project[] => (sampleData.projects as Project[]).map((p) => ({ ...p, agents: [...p.agents], skills: [...(p.skills ?? [])] }));
const seedProjectModes = (): Record<string, Record<string, string>> =>
  JSON.parse(JSON.stringify(sampleData.projectModes ?? {}));

const readExtraAgents = (): Agent[] => {
  try {
    const raw = localStorage.getItem(EXTRA_AGENTS_KEY);
    const list = raw ? (JSON.parse(raw) as Agent[]) : [];
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
};

const readKnownAgents = (): Agent[] => {
  try {
    const raw = localStorage.getItem(KNOWN_AGENTS_KEY);
    const parsed = raw ? (JSON.parse(raw) as Agent[] | { at?: number; agents?: Agent[] }) : null;
    const list = Array.isArray(parsed) ? parsed : parsed?.agents;
    if (!Array.isArray(list)) return [];
    if (!Array.isArray(parsed) && Date.now() - (parsed?.at ?? 0) > KNOWN_AGENTS_MAX_AGE) return [];
    return list.filter((agent) => agent?.id && agent?.name);
  } catch {
    return [];
  }
};

const initialAgents = (): Agent[] => {
  if (import.meta.env.DEV) {
    const seeded = seedAgents();
    return [...seeded, ...readExtraAgents().filter((agent) => !seeded.some((item) => item.id === agent.id))];
  }
  const cached = readKnownAgents();
  return cached.length ? cached : readExtraAgents();
};

const readInstalled = (): Skill[] => {
  try {
    const raw = localStorage.getItem(INSTALLED_KEY);
    const list = raw ? (JSON.parse(raw) as Skill[]) : [];
    // 旧版本把内建技能也写进来了，这里只认市场安装的 sk_mkt_*
    return Array.isArray(list) ? list.filter((s) => typeof s?.id === "string" && s.id.startsWith("sk_mkt_")) : [];
  } catch {
    return [];
  }
};

/** 市场条目 → 本地技能 */
const toSkill = (m: MarketItem, sourceLabel: string): Skill => ({
  id: `sk_mkt_${m.id}`,
  slug: m.name,
  name: m.name,
  icon: m.icon,
  desc: m.desc,
  tags: [...(m.tags || [])],
  version: m.version,
  latest: m.latest,
  source: "market",
  sourceLabel,
  sourceUrl: m.homepage || m.downloadUrl || "",
  marketSource: sourceLabel,
  author: m.author,
  license: "MIT",
  updated: "刚刚",
  updatedAt: 0,
  size: "—",
  files: 1,
  hash: `mkt${m.id}`,
  enabled: true,
  agents: [],
  group: "未分组",
  note: false,
  favorite: false,
});

/** 后端 DTO → 前端视图模型；后端没有的展示字段先给中性默认值。 */
const fromBackend = (dto: SkillDTO): Skill => ({
  id: dto.id,
  slug: dto.slug,
  name: dto.name,
  icon: "📦",
  desc: dto.description,
  tags: [...(dto.tags ?? [])],
  version: dto.version || "—",
  source: dto.source === "market" ? "market" : "scan",
  sourceLabel: dto.source === "market" ? "市场" : "本地",
  sourceUrl: dto.sourceUrl || "",
  updated: relativeTime(dto.updatedAt),
  // 统一用「距今小时数」，与示例数据和排序逻辑保持一致
  updatedAt: dto.updatedAt
    ? Math.max(0, Math.floor((Date.now() - Date.parse(dto.updatedAt)) / 3_600_000))
    : undefined,
  /** 原始 RFC3339 时间 */
  updatedStamp: dto.updatedAt || undefined,
  sourceRepo: dto.sourceRepo || undefined,
  sourcePath: dto.sourcePath || undefined,
  sourceCommit: dto.sourceCommit || undefined,
  size: formatBytes(dto.sizeBytes),
  files: dto.fileCount,
  hash: dto.contentHash || "",
  enabled: dto.enabled,
  agents: [...(dto.agents ?? [])],
  group: "未分组",
  note: dto.note,
  favorite: dto.favorite,
});

const fromProjectDTO = (dto: ProjectDTO): Project => ({
  id: dto.id,
  name: dto.name,
  path: dto.path,
  agents: [...(dto.agents ?? [])],
  skills: (dto.skills ?? []).map((item) => item.skillId),
  skillAgents: Object.fromEntries((dto.skills ?? []).map((item) => [item.skillId, item.agents ?? []])),
  created: dto.createdAt,
});

const formatBytes = (n: number): string => {
  if (!n) return "—";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
};

const relativeTime = (iso?: string): string => {
  if (!iso) return "—";
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return "—";
  const minutes = Math.max(0, Math.floor((Date.now() - ts) / 60000));
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days} 天前`;
  return new Date(ts).toLocaleDateString("zh-CN");
};

export const useVault = defineStore("vault", {
  state: () => ({
    skills: import.meta.env.DEV ? seedSkills() : [],
    agents: initialAgents(),
    projects: import.meta.env.DEV ? seedProjects() : [],
    groups: [] as SkillGroup[],
    findings: [] as AgentFinding[],
    agentEntries: [] as AgentDirEntry[],
    agentEntriesLoaded: false,
    audit: [] as AuditDTO[],
    /** 后端已提供 Agent 目录状态；避免刷新时用示例覆盖 */
    agentDirsBackendLoaded: false,
    projectModes: import.meta.env.DEV ? seedProjectModes() : {},
    projectSkillAgents: {} as Record<string, Record<string, string[]>>,
    /** 常见 Agent 目录：扫描本机按这份清单找 */
    presetDirs: PRESET_AGENT_DIRS.map((d) => ({ ...d })),
    agentDirs: initialMerged.list,
    /** 用户改过的系统项 id */
    agentDirEdited: initialMerged.editedIds,
    agentUserDirs: initialAgentDirs.user,
    agentOverrides: initialAgentDirs.overrides,
    /** 市场里预置的两条演示安装（首次打开就能看到「已入库 / 有更新」） */
    seeded: false,
    /** 是否已经从 Go 服务载入过真实技能库 */
    backendLoaded: false,
    backendLoading: false,
    backendFailed: false,
    promptsCount: 0,
    agentDetectLoading: false,
    /** Windows 链接实现：junction 不支持跨盘符，symlink 需要系统授权 */
    linkMode: readLocalLinkMode(),
    /** 新分发默认方式；设置页与分发弹层共用 */
    distributeMode: (localStorage.getItem("xsv2-distribute-mode") === "copy" ? "copy" : "link") as "link" | "copy",
    agentImportMode: (["keep", "link", "ask"].includes(localStorage.getItem("xsv2-agent-import-mode") || "")
      ? localStorage.getItem("xsv2-agent-import-mode")
      : "ask") as "keep" | "link" | "ask",
  }),

  getters: {
    /** 已分发到至少一个 Agent 的技能数 */
    distributed: (s) => s.skills.filter((x) => x.agents.length > 0).length,
    /** 市场条目是否已在库里 */
    isInstalled: (s) => (slug: string) => s.skills.some((x) => x.slug === slug),
  },

  actions: {
    /** 首次进入时补两条演示安装，保证市场页有「已入库 / 有更新」可看 */
    seedSampleData() {
      if (this.seeded) return;
      this.seeded = true;
      // 示例技能只用于开发/浏览器预览；生产构建必须等真实后端。
      if (!import.meta.env.DEV) return;
      const restored = readInstalled();
      if (restored.length) {
        for (const s of restored) {
          // 旧存档可能没有版本号（当初 sampleData.market 还没写版本），按 slug 回填
          if (!s.version) {
            const m = (sampleData.market as MarketItem[]).find((x) => x.name === s.slug);
            if (m) {
              s.version = m.version;
              s.latest = m.latest;
            }
          }
          this.addSkill(s);
        }
        this.persist(); // 顺手把旧格式的存档洗一遍
        return;
      }
      const demo = (sampleData.market as MarketItem[]).filter((m) => m.id === "m2" || m.id === "m4");
      for (const m of demo) {
        const skill = toSkill(m, m.source);
        if (m.id === "m4") {
          skill.version = "1.1.0";
          skill.latest = "1.2.0";
        }
        this.addSkill(skill);
      }
      this.persist();
    },

    /** 从 Go 服务载入真实技能库；浏览器预览或服务不可用时保持现状。 */
    async refreshFromBackend(forceScan = true) {
      if (this.backendLoaded && !forceScan) return this.skills.length;
      if (this.backendLoading) return this.skills.length;
      this.backendLoading = true;
      try {
        const ping = await pingBackend();
        if (!ping?.ok) {
          if (import.meta.env.PROD) this.backendFailed = true;
          return 0;
        }
        this.backendFailed = false;
        const linkMode = await getLinkMode();
        if (linkMode) this.linkMode = linkMode;
        await this.loadAgentCatalog();
        const dirState = await getAgentDirState();
        if (dirState) {
          const user = (dirState.user ?? []).map((d) => ({ ...d, kind: "user" as const }));
          const overrides = (dirState.overrides ?? {}) as Record<string, AgentDirOverride>;
          if (user.length || Object.keys(overrides).length) {
            this.agentUserDirs = user;
            this.agentOverrides = overrides;
            this.rebuildAgentDirs(false);
            this.agentDirsBackendLoaded = true;
          }
        }
        if (forceScan) await scanSkills();
        const list = await listSkillsStrict({ limit: -1 });
        if (!list) return this.skills.length;
        this.replaceSkills(list);
        await this.refreshAgentDetection();
        // 启动时直接按本机目录扫描，首次进入 Agent 页不再依赖空缓存。
        await this.scanAgentDirs();
        this.persistKnownAgents();
        // 探测完成后再标记 ready，避免 Agent 页在目录状态就绪前发起一次空扫描。
        this.backendLoaded = true;
        await this.refreshProjects();
        await this.refreshGroups();
        await this.refreshAudit();
        await this.refreshTagColors();
        return this.skills.length;
      } finally {
        this.backendLoading = false;
      }
    },

    async refreshAudit() {
      const data = await listAudit(20);
      if (data !== null) this.audit = data;
    },

    /** 只刷新事件对应的可见数据，不扫描文件系统。 */
    async refreshViewData(scope: VaultChangeScope = "all") {
      if (!this.backendLoaded) return;
      if (scope === "projects") {
        await this.refreshProjects();
        return;
      }
      const list = await listSkillsStrict({ limit: -1 });
      this.replaceSkills(list);
      await this.refreshAudit();
      if (scope === "all") {
        await this.refreshProjects();
        await this.refreshGroups();
        await this.refreshPromptCount();
      }
    },

    async refreshTagColors() {
      const data = await listTagColors();
      if (data === null) return;
      applyTagColors(Object.fromEntries(data.map((item) => [item.tag, item.color])));
    },

    async saveTagColor(tag: string, color: string): Promise<boolean> {
      const req: SetTagColorRequest = { tag, color };
      const ok = await setTagColorBackend(req);
      if (ok) {
        await this.refreshTagColors();
        notifyVaultChanged("skills");
      }
      return ok;
    },

    async refreshGroups() {
      const data = await listSkillGroupsBackend();
      if (data !== null) this.groups = data.map((g: SkillGroupDTO): SkillGroup => ({
        id: g.id, name: g.name, desc: g.desc, tags: g.tags ?? [], color: g.color, icon: g.icon,
        preset: g.preset, created: g.created, skills: g.skills ?? [], agents: g.agents ?? [],
      }));
    },

    async saveGroup(req: SkillGroupRequest): Promise<boolean> {
      const result = req.id ? await updateSkillGroupBackend(req) : await createSkillGroupBackend(req);
      if (!result) return false;
      await this.refreshGroups();
      notifyVaultChanged("all");
      return true;
    },

    async removeGroup(id: string): Promise<boolean> {
      const ok = await deleteSkillGroupBackend(id);
      if (ok) {
        await this.refreshGroups();
        notifyVaultChanged("all");
      }
      return ok;
    },

    /** 侧栏提示词角标；后端不可用时保持 0。 */
    async refreshPromptCount() {
      const list = await listPrompts();
      if (list !== null) this.promptsCount = list.length;
    },

    /** 用后端 os.Stat 刷新 Agent 目录的「本机已安装」状态。 */
    async refreshAgentDetection() {
      if (this.agentDetectLoading) return;
      this.agentDetectLoading = true;
      try {
        const statuses = await detectAgents(this.agentDirs.map((d) => d.path));
        if (!statuses.length) return;
        const byPath = new Map(statuses.map((s) => [s.path, s]));
        for (const dir of this.agentDirs) {
          const status = byPath.get(dir.path);
          if (!status) continue;
          dir.detected = status.exists && status.isDir;
          // 系统项按真实探测结果给默认值；用户的显式改动（含自定义项）保留。
          if (dir.kind === "system" && !this.agentDirEdited.includes(dir.id)) {
            dir.enabled = dir.detected;
          }
        }
        // 用真实探测结果重建 Agent 列表，避免示例 Agent 或已移除目录残留。
        // 只在拿到后端探测结果后执行；浏览器预览仍保留示例数据。
        const existingById = new Map(this.agents.map((agent) => [agent.id, agent]));
        this.agents = this.agentDirs
          .filter((dir) => dir.detected)
          .map((dir) => {
            const existing = existingById.get(dir.id);
            return {
              id: dir.id,
              name: dir.name,
              short: dir.short || dir.name.slice(0, 2),
              color: dir.color || "#475569",
              icon: dir.icon,
              path: dir.path,
              detected: true,
              writable: true,
              count: this.skills.filter((skill) => (skill.agents || []).includes(dir.id)).length,
              mode: existing?.mode ?? "symlink",
            } as Agent;
          });
        this.persistKnownAgents();
      } finally {
        this.agentDetectLoading = false;
      }
    },

    /** 把已探测的 Agent 缓存到本地，供下次总览首屏立即渲染。 */
    persistKnownAgents() {
      if (!this.agents.length) return;
      try {
        localStorage.setItem(KNOWN_AGENTS_KEY, JSON.stringify({ at: Date.now(), agents: this.agents }));
      } catch {
        /* 存不下不影响当前会话 */
      }
    },

    /** 分发到 Agent；返回 null 表示后端不可用（浏览器预览）。 */
    async distributeToAgents(
      skillIds: string[],
      agentIds: string[],
      mode: "link" | "copy",
      overwrite = false,
    ): Promise<DistributeResult | null> {
      const targets = agentIds
        .map((id) => this.agentDirs.find((d) => d.id === id))
        .filter((d): d is NonNullable<typeof d> => Boolean(d))
        .map((d) => ({ id: d.id, name: d.name, path: d.path }));
      if (!targets.length) return null;
      const result = await distributeSkills({ skillIds, targets, mode, linkMode: this.linkMode, overwrite });
      if (result) {
        // 关系写进 DB 后，用后端列表刷新 skill.agents，页面计数与后端保持一致。
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从 skills.sh 条目安装：按 owner/repo + skillId 找目录。 */
    async installSkillsSh(req: SkillsShInstallRequest): Promise<InstallResult | null> {
      const result = await installSkillsShBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从 skills.sh 站点托管地址安装。 */
    async installSiteSkill(req: SiteSkillInstallRequest): Promise<InstallResult | null> {
      const result = await installSiteSkillBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从本地 zip 导入技能；成功后刷新技能库。 */
    async importArchive(archivePath: string): Promise<InstallResult | null> {
      const request: InstallArchiveRequest = { archivePath, slug: "", name: "", version: "", sourceUrl: "", source: "import", update: false };
      const result = await installArchiveBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从市场下载 ZIP 安装；成功后刷新技能库。 */
    async installMarket(req: InstallURLRequest): Promise<InstallResult | null> {
      const result = await installFromURL(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 按市场条目更新一个已安装技能；返回是否成功。 */
    async updateMarketItem(item: MarketItem): Promise<boolean> {
      const slug = item.slug || item.name;
      if (item.site) {
        return !!(await this.installSiteSkill({
          url: item.homepage || `https://skills.sh/site/${item.id}`,
          update: true,
        }));
      }
      if (item.repo) {
        return !!(await this.installSkillsSh({
          source: item.repo,
          skillId: slug,
          name: item.name,
          version: item.version === "—" ? "" : item.version,
          update: true,
        }));
      }
      if (item.downloadUrl) {
        return !!(await this.installMarket({
          url: item.downloadUrl,
          slug,
          name: item.name,
          version: item.version,
          sourceUrl: item.homepage || item.source,
          update: true,
        }));
      }
      return false;
    },

    /** 从技能库删除任意技能；成功后刷新列表。 */
    async deleteSkill(skillId: string): Promise<UninstallResult | null> {
      const result = await deleteSkillBackend(skillId);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 批量启停技能；停用会移动目录到 .disabled 并解除分发。 */
    async setSkillsEnabled(ids: string[], enabled: boolean): Promise<UninstallResult | null> {
      const req: SetSkillsEnabledRequest = { skillIds: ids, enabled };
      const result = await setSkillsEnabledBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        if (!enabled) await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 批量删除技能。 */
    async deleteSkills(ids: string[]): Promise<UninstallResult | null> {
      const req: DeleteSkillsRequest = { skillIds: ids };
      const result = await deleteSkillsBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 卸载市场技能；成功后刷新技能库。 */
    async uninstallMarket(skillId: string): Promise<UninstallResult | null> {
      const result = await uninstallSkillBackend(skillId);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 重建技能索引；返回 null 表示后端不可用。 */
    async rebuildIndex(): Promise<ScanResult | null> {
      const result = await rebuildIndexBackend();
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 对比技能库与 Agent 目录；返回 null 表示后端不可用。 */
    async compareSkill(request: CompareSkillRequest): Promise<CompareSkillResult | null> {
      return compareSkillBackend(request);
    },

    /** 读取技能真实 SKILL.md；返回 null 表示后端不可用。 */
    async getSkillContent(skillId: string): Promise<SkillContent | null> {
      return getSkillContentBackend(skillId);
    },

    /** 保存技能 SKILL.md；成功后刷新索引。 */
    async saveSkillContent(request: SaveSkillContentRequest): Promise<SkillContent | null> {
      const result = await saveSkillContentBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("skills");
      }
      return result;
    },

    async getSkillNote(skillId: string): Promise<SkillNote | null> {
      return getSkillNoteBackend(skillId);
    },

    async saveSkillNote(request: SaveSkillNoteRequest): Promise<SkillNote | null> {
      const result = await saveSkillNoteBackend(request);
      if (result) notifyVaultChanged("skills");
      return result;
    },

    async listSkillVersions(skillId: string): Promise<SkillVersion[] | null> {
      return listSkillVersionsBackend(skillId);
    },

    async restoreSkillVersion(request: RestoreSkillVersionRequest): Promise<SkillContent | null> {
      const result = await restoreSkillVersionBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("skills");
      }
      return result;
    },

    async exportSkills(request: ExportSkillsRequest): Promise<ExportResult | null> {
      return exportSkillsBackend(request);
    },

    /** 对比项目副本与技能库副本，返回同步方向。 */
    async compareProjectSkill(request: ProjectSkillDiffRequest): Promise<ProjectSkillDiffDTO | null> {
      return compareProjectSkillBackend(request);
    },

    /** 批量对比一个项目内所有副本。 */
    async compareProjectSkills(projectId: string): Promise<ProjectSkillDiffDTO[] | null> {
      return compareProjectSkillsBackend(projectId);
    },

    /** 接管 Agent 未入库技能：导入技能库并记录当前 Agent。 */
    async adoptAgentSkill(request: AgentSkillRequest): Promise<AgentSkillResult | null> {
      const result = await adoptAgentSkillBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 从项目内 Agent 目录同步技能回技能库。 */
    async importProjectSkill(request: ImportProjectSkillRequest): Promise<AgentSkillResult | null> {
      const result = await importProjectSkillBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 从 Agent 目录导入/更新技能；成功后刷新技能库。 */
    async importAgentSkill(request: AgentSkillRequest): Promise<AgentSkillResult | null> {
      const result = await importAgentSkillBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 用当前技能库的 agent 关系刷新各 Agent 计数。 */
    syncAgentCounts() {
      const counts = new Map<string, number>();
      for (const skill of this.skills) {
        for (const agentID of skill.agents ?? []) {
          counts.set(agentID, (counts.get(agentID) ?? 0) + 1);
        }
      }
      for (const agent of this.agents) {
        agent.count = counts.get(agent.id) ?? 0;
      }
    },

    /** 对比已探测并启用的 Agent 目录；返回 null 表示后端不可用。 */
    async scanAgentDirs(force = false): Promise<ScanAgentDirsResult | null> {
      if (agentScanInFlight) {
        if (!force) return agentScanInFlight;
        await agentScanInFlight.catch(() => null);
      }
      const task = this.scanAgentDirsTask();
      agentScanInFlight = task;
      try {
        return await task;
      } finally {
        if (agentScanInFlight === task) agentScanInFlight = null;
      }
    },

    async scanAgentDirsTask(): Promise<ScanAgentDirsResult | null> {
      const targets = this.agentDirs
        .filter((dir) => dir.enabled && dir.detected && dir.path)
        .map((dir) => ({ id: dir.id, name: dir.name, path: dir.path }));
      if (!targets.length) {
        this.agentEntries = [];
        this.agentEntriesLoaded = true;
        return { findings: [], entries: [], scanned: 0, same: 0, errors: [] };
      }
      const result = await scanAgentDirsBackend({ targets });
      if (result) {
        this.findings = result.findings ?? [];
        this.agentEntries = result.entries ?? [];
        // 扫描会按目录实际内容对账 skill_agents；立即回读，保证分配数量和筛选同步。
        const list = await listSkillsStrict({ limit: -1 });
        if (list) {
          this.replaceSkills(list);
          this.syncAgentCounts();
        }
      }
      this.agentEntriesLoaded = true;
      return result;
    },

    /** 只启用/禁用某个 Agent 目录内的技能。 */
    async setAgentSkillEnabled(req: AgentSkillToggleRequest): Promise<boolean> {
      const ok = await setAgentSkillEnabledBackend(req);
      if (ok) {
        await this.scanAgentDirs();
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
      }
      return ok;
    },

    /** 只删除某个 Agent 目录内的技能副本。 */
    async deleteAgentSkill(req: AgentSkillDeleteRequest, refresh = true): Promise<boolean> {
      const ok = await deleteAgentSkillBackend(req);
      if (ok && refresh) {
        await this.scanAgentDirs();
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
      }
      return ok;
    },

    /** 把目标已缺失的 Agent 链接重新指向技能库同名 Skill。 */
    async repairAgentLink(req: AgentSkillRepairLinkRequest): Promise<boolean> {
      const ok = await repairAgentLinkBackend(req);
      if (ok) {
        await this.scanAgentDirs();
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
      }
      return ok;
    },

    /** 把 Agent 本地技能改为技能库链接。 */
    async linkAgentSkill(req: AgentSkillLinkRequest): Promise<boolean> {
      const ok = await linkAgentSkillBackend(req);
      if (ok) {
        await this.scanAgentDirs();
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
      }
      return ok;
    },

    /** 解除 Agent 技能与技能库的链接。 */
    async unlinkAgentSkill(req: AgentSkillUnlinkRequest): Promise<boolean> {
      const ok = await unlinkAgentSkillBackend(req);
      if (ok) {
        await this.scanAgentDirs();
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
      }
      return ok;
    },

    /** 读取回收站统计；返回 null 表示后端不可用。 */
    async loadTrashStats(): Promise<TrashStats | null> {
      return getTrashStatsBackend();
    },

    /** 清空回收站；返回 null 表示后端不可用。 */
    async emptyTrash(): Promise<number | null> {
      return emptyTrashBackend();
    },


    /** 从后端读取项目与关系；浏览器预览保持示例数据。 */
    async refreshProjects(): Promise<number> {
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

    async createProject(name: string, path: string, agentIDs: string[]): Promise<Project | null> {
      const created = await createProjectBackend({ name, path });
      if (!created) return null;
      if (agentIDs.length) await setProjectAgentsBackend(created.id, agentIDs);
      await this.refreshProjects();
      notifyVaultChanged("projects");
      return this.projects.find((p) => p.id === created.id) ?? null;
    },

    async renameProject(id: string, name: string): Promise<boolean> {
      const updated = await updateProjectBackend({ id, name, path: "" });
      if (!updated) return false;
      await this.refreshProjects();
      notifyVaultChanged("projects");
      return true;
    },

    async deleteProject(id: string): Promise<boolean> {
      const ok = await deleteProjectBackend(id);
      if (ok) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    async saveProjectAgents(id: string, agentIDs: string[]): Promise<boolean> {
      const ok = await setProjectAgentsBackend(id, agentIDs);
      if (ok) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    async distributeProject(
      id: string,
      skillIDs: string[],
      mode: "link" | "copy" = "link",
      modes: Record<string, string> = {},
    ) {
      const result = await distributeProjectBackend({ projectId: id, skillIds: skillIDs, mode, modes });
      if (result) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return result;
    },

    async removeProjectDistribution(id: string, skillIDs: string[]) {
      const result = await removeProjectDistributionBackend({ projectId: id, skillIds: skillIDs });
      if (result) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return result;
    },

    /** 把技能加入项目并写盘：先保存项目-技能关系，再分发到项目内全部 Agent。 */
    async distributeToProjects(projectIDs: string[], skillIDs: string[], mode: "link" | "copy"): Promise<DistributeResult> {
      const errors: NonNullable<DistributeResult["errors"]> = [];
      const aggregate: DistributeResult = { distributed: 0, skipped: 0, fallback: 0, errors };
      for (const projectID of projectIDs) {
        const project = this.projects.find((item) => item.id === projectID);
        if (!project) {
          errors.push({ path: projectID, message: "项目不存在" });
          continue;
        }
        const ids = [...new Set([...(project.skills ?? []), ...skillIDs])];
        const modes: Record<string, string> = { ...(this.projectModes[projectID] ?? {}) };
        const relations: Record<string, string[]> = { ...(this.projectSkillAgents[projectID] ?? {}) };
        for (const skillID of skillIDs) {
          modes[skillID] = mode;
          if (!relations[skillID]) relations[skillID] = [];
        }
        if (!(await this.saveProjectSkills(projectID, ids, modes, relations))) {
          errors.push({ path: projectID, message: "保存项目技能关系失败" });
          continue;
        }
        const result = await this.distributeProject(projectID, skillIDs, mode, modes);
        if (!result) {
          errors.push({ path: projectID, message: "项目分发失败" });
          continue;
        }
        aggregate.distributed += result.distributed;
        aggregate.skipped += result.skipped;
        aggregate.fallback += result.fallback;
        errors.push(...(result.errors ?? []));
      }
      return aggregate;
    },

    async saveProjectSkills(
      id: string,
      skillIDs: string[],
      modes: Record<string, string> = {},
      skillAgents: Record<string, string[]> = {},
    ): Promise<boolean> {
      const ok = await setProjectSkillsBackend(
        id,
        skillIDs.map((skillId) => ({
          skillId,
          mode: modes[skillId] === "copy" ? "copy" : "link",
          agents: skillAgents[skillId] ?? [],
        })),
      );
      if (ok) {
        await this.refreshProjects();
        notifyVaultChanged("projects");
      }
      return ok;
    },

    /** 分发到任意目录；目录目标不写入 Agent 关系。 */
    async distributeToDir(skillIds: string[], path: string, mode: "link" | "copy"): Promise<DistributeResult | null> {
      const trimmed = path.trim();
      if (!trimmed) return null;
      const result = await distributeSkills({
        skillIds,
        targets: [{ id: `dir:${trimmed}`, name: "自定义目录", path: trimmed, kind: "dir" }],
        mode,
        linkMode: this.linkMode,
        overwrite: false,
      });
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 从 Agent 目录移除分发；返回 null 表示后端不可用。 */
    async removeFromAgent(skillIds: string[], agentId: string): Promise<RemoveDistributionResult | null> {
      const result = await removeDistribution({ skillIds, agentId });
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 设置新分发的默认方式；同时写本地，后端由设置页保存。 */
    setDistributeMode(mode: "link" | "copy") {
      this.distributeMode = mode;
      localStorage.setItem("xsv2-distribute-mode", mode);
    },

    setAgentImportMode(mode: "keep" | "link" | "ask") {
      this.agentImportMode = mode;
      localStorage.setItem("xsv2-agent-import-mode", mode);
    },

    /** 保存链接实现；失败时回退到原值。 */
    async setLinkMode(mode: LinkMode) {
      const previous = this.linkMode;
      this.linkMode = mode;
      if (await persistLinkMode(mode)) {
        try {
          localStorage.setItem(LINK_MODE_KEY, mode);
        } catch {
          /* 预览环境的存储不可用不影响当前会话 */
        }
        return true;
      }
      // 浏览器预览没有 Go 服务：保留界面状态，便于查看交互效果。
      if (!this.backendLoaded) {
        try {
          localStorage.setItem(LINK_MODE_KEY, mode);
        } catch {
          /* ignore */
        }
        return true;
      }
      this.linkMode = previous;
      return false;
    },

    /** 原地替换技能数组，保持所有页面持有的数组引用有效。 */
    replaceSkills(list: SkillDTO[] | null) {
      if (!list) return;
      this.skills.splice(0, this.skills.length, ...list.map(fromBackend));
      this.syncAgentCounts();
    },

    addSkill(skill: Skill) {
      if (this.skills.some((s) => s.slug === skill.slug)) return;
      this.skills.push(skill);
    },

    /* ---------- 示例数据辅助（市场页不调用） ---------- */

    /** 仅供示例/单测构造本地技能，不代表真实市场安装。 */
    installFromMarket(item: MarketItem, sourceLabel: string) {
      if (this.isInstalled(item.name)) return null;
      const skill = toSkill(item, sourceLabel);
      skill.agents = [];
      this.skills.unshift(skill);
      this.persist();
      return skill;
    },

    /** 仅供示例/单测模拟版本变化，真实更新走 updateMarketItem。 */
    updateSkill(slug: string) {
      const skill = this.skills.find((s) => s.slug === slug);
      if (!skill || !skill.latest) return null;
      skill.version = skill.latest;
      skill.updated = "刚刚";
      skill.updatedAt = 0;
      this.persist();
      return skill;
    },

    /* ---------- Agent 目录清单 ---------- */

    /** 从 Go 侧加载 Agent 单一清单，替换前端预置 fallback。 */
    async loadAgentCatalog(): Promise<boolean> {
      const data: AgentCatalogDTO[] | null = await getAgentCatalog();
      if (!data?.length) return false;
      this.presetDirs = data.map((d) => ({
        id: d.id,
        name: d.name,
        path: d.path,
        short: d.short,
        icon: d.icon,
        color: "",
        enabled: d.enabled,
        preset: true,
        kind: "system",
        detected: d.detected,
      }));
      this.agentDirsBackendLoaded = true;
      this.rebuildAgentDirs(false);
      return true;
    },

    /** 重新合并三层并落盘；persistBackend 为 false 时只写 localStorage。 */
    rebuildAgentDirs(persistBackend = true) {
      const merged = mergeAgentDirs(this.presetDirs, this.agentUserDirs, this.agentOverrides);
      this.agentDirs = merged.list;
      this.agentDirEdited = merged.editedIds;
      writeAgentStorage(this.agentUserDirs, this.agentOverrides);
      if (persistBackend && this.backendLoaded) void this.saveAgentDirsToBackend();
    },

    /** 把 Agent 目录三层状态写回后端；浏览器预览静默失败。 */
    async saveAgentDirsToBackend(): Promise<boolean> {
      const toDTO = (d: AgentDir) => ({
        id: d.id,
        name: d.name,
        path: d.path,
        short: d.short ?? "",
        icon: d.icon ?? "",
        color: d.color ?? "",
        enabled: !!d.enabled,
        preset: !!d.preset,
        kind: d.kind ?? "user",
        detected: !!d.detected,
      });
      const state: AgentDirStateDTO = {
        user: this.agentUserDirs.map(toDTO),
        overrides: this.agentOverrides as unknown as Record<string, Record<string, unknown>>,
      };
      return saveAgentDirState(state);
    },

    persistAgentDirs() {
      this.rebuildAgentDirs();
    },

    /** 新增或更新：系统项写成 override，自定义项写进 user 列表 */
    upsertAgentDir(dir: AgentDir) {
      const preset = this.presetDirs.find((p) => p.id === dir.id);

      if (!preset || dir.kind === "user") {
        const next: AgentDir = { ...dir, kind: "user" };
        const index = this.agentUserDirs.findIndex((d) => d.id === dir.id);
        if (index >= 0) this.agentUserDirs.splice(index, 1, next);
        else this.agentUserDirs.push(next);
      } else {
        const patch: AgentDirOverride = { ...(this.agentOverrides[dir.id] || {}) };
        for (const key of ["name", "path", "short", "icon", "color", "enabled"] as const) {
          if (dir[key] !== preset[key]) {
            // @ts-expect-error 逐字段赋值，key 是字段联合
            patch[key] = dir[key];
          } else {
            delete patch[key];
          }
        }
        if (Object.keys(patch).length) this.agentOverrides[dir.id] = patch;
        else delete this.agentOverrides[dir.id];
      }
      this.rebuildAgentDirs();
    },

    /** 删除：只允许自定义项；系统预置不可删除（返回 false） */
    removeAgentDir(id: string) {
      if (this.presetDirs.some((p) => p.id === id)) return false;
      this.agentUserDirs = this.agentUserDirs.filter((d) => d.id !== id);
      this.rebuildAgentDirs();
      return true;
    },

    toggleAgentDir(id: string) {
      const dir = this.agentDirs.find((d) => d.id === id);
      if (dir) this.upsertAgentDir({ ...dir, enabled: !dir.enabled });
    },

    /** 恢复某个系统项的默认值 */
    restoreAgentDir(id: string) {
      if (!this.agentOverrides[id]) return false;
      delete this.agentOverrides[id];
      this.rebuildAgentDirs();
      return true;
    },

    /** 恢复全部系统预置（清掉所有改动与墓碑，自定义项保留） */
    resetAgentDirs() {
      const count = Object.keys(this.agentOverrides).length;
      this.agentOverrides = {};
      this.rebuildAgentDirs();
      return count;
    },

    /** 扫描到的新 Agent：去重后加入列表并落盘 */
    addAgents(list: Agent[]) {
      const added: Agent[] = [];
      for (const agent of list) {
        if (this.agents.some((a) => a.id === agent.id || a.path === agent.path)) continue;
        this.agents.push(agent);
        added.push(agent);
      }
      if (added.length) this.persistAgents();
      return added;
    },

    persistAgents() {
      const seeded = new Set(seedAgents().map((a) => a.id));
      const extra = this.agents.filter((a) => !seeded.has(a.id));
      try {
        localStorage.setItem(EXTRA_AGENTS_KEY, JSON.stringify(extra));
      } catch {
        /* 存储失败不阻塞界面 */
      }
    },

    async saveSkillEnabled(id: string, enabled: boolean): Promise<boolean> {
      const req: SetSkillEnabledRequest = { skillId: id, enabled };
      const ok = await setSkillEnabledBackend(req);
      if (ok) {
        const skill = this.skills.find((s) => s.id === id);
        if (skill) {
          skill.enabled = enabled;
          if (!enabled) skill.agents = [];
        }
        if (!enabled) await this.refreshProjects();
        await this.refreshAudit();
        notifyVaultChanged("skills");
      }
      return ok;
    },

    async saveSkillTags(id: string, tags: string[], refresh = true): Promise<boolean> {
      const req: SetSkillTagsRequest = { skillId: id, tags };
      const ok = await setSkillTagsBackend(req);
      if (ok) {
        const skill = this.skills.find((s) => s.id === id);
        if (skill) skill.tags = [...tags];
        if (refresh) {
          await this.refreshAudit();
          notifyVaultChanged("skills");
        }
      }
      return ok;
    },

    /** 收藏或取消收藏；先改本地状态，失败时回滚（浏览器预览只改本地）。 */
    async setSkillFavorite(id: string, favorite: boolean): Promise<boolean> {
      const skill = this.skills.find((s) => s.id === id);
      const previous = skill?.favorite ?? false;
      if (skill) skill.favorite = favorite;
      const ok = await setSkillFavoriteBackend({ skillId: id, favorite });
      if (!ok) {
        if (import.meta.env.DEV) {
          notifyVaultChanged("skills");
          return true;
        }
        if (skill) skill.favorite = previous;
        return false;
      }
      notifyVaultChanged("skills");
      return true;
    },

    setEnabled(id: string, enabled: boolean) {
      const skill = this.skills.find((s) => s.id === id);
      if (skill) skill.enabled = enabled;
    },

    removeSkills(ids: string[]) {
      // 卸载会删技能本身，也要把已分配到 Agent / 项目的记录一起收回来
      const removed = this.skills.filter((s) => ids.includes(s.id));
      for (const skill of removed) {
        for (const agentId of skill.agents || []) {
          const agent = this.agents.find((a) => a.id === agentId);
          if (agent) agent.count = Math.max(0, agent.count - 1);
        }
      }
      for (const project of this.projects) {
        if (project.skills?.length) project.skills = project.skills.filter((id) => !ids.includes(id));
      }
      // 原地删除：页面持有的是这个数组的引用，整体替换会让视图失联
      for (let i = this.skills.length - 1; i >= 0; i -= 1) {
        if (ids.includes(this.skills[i].id)) this.skills.splice(i, 1);
      }
      this.persist();
    },

    /**
     * 分发：把技能挂到目标上。
     * Agent 目标写 skill.agents 并累加该 Agent 的计数；
     * 项目目标写 project.agents（项目维度只记「这个项目用哪些 Agent」）。
     */
    distribute(skillIds: string[], targetIds: string[], kind: "agent" | "project") {
      if (kind === "agent") {
        for (const id of skillIds) {
          const skill = this.skills.find((s) => s.id === id);
          if (!skill) continue;
          for (const agentId of targetIds) {
            if (!skill.agents.includes(agentId)) {
              skill.agents.push(agentId);
              const agent = this.agents.find((a) => a.id === agentId);
              if (agent) agent.count += 1;
            }
          }
        }
      } else {
        for (const pid of targetIds) {
          const project = this.projects.find((p) => p.id === pid);
          if (!project) continue;
          project.skills = project.skills || [];
          for (const id of skillIds) {
            if (!project.skills.includes(id)) project.skills.push(id);
          }
        }
      }
      this.persist();
    },

    persist() {
      // 只存从市场装进来的（sk_mkt_*），内建技能由示例数据提供，不必重复落盘
      const market = this.skills.filter((s) => s.id.startsWith("sk_mkt_"));
      try {
        localStorage.setItem(INSTALLED_KEY, JSON.stringify(market));
      } catch {
        /* 配额满不阻塞界面 */
      }
    },
  },
});
