/**
 * 仓库 Store 的本地支撑：键名、示例数据、Agent 目录存档、DTO → 模型映射。
 *
 * 这些函数不依赖 Pinia 实例，单独放在这里便于复用与测试；
 * 真正的状态与动作仍在 stores/vault.ts。
 */
import sampleData from "@/lib/sample-data";
import { t } from "@/i18n";
import { PRESET_AGENT_DIRS } from "@/lib/agent-scan";
import { EXAMPLE_USER_DIRS } from "@/lib/agent-catalog";
import { mergeAgentDirs, splitLegacyAgentDirs, type AgentDirOverride } from "@/lib/agent-dirs";
import type { Agent, AgentDir, MarketItem, Project, Skill } from "@/lib/types";
import type { LinkMode, ProjectDTO, SkillDTO } from "@/services/vault";

export const INSTALLED_KEY = "xsv2-installed-skills";
/** 扫描本机后新增的 Agent；桌面端由后端返回并持久化。 */
export const EXTRA_AGENTS_KEY = "xsv2-extra-agents";
/** 上次探测到的 Agent 展示数据；用于总览首屏立即渲染，随后由真实扫描覆盖。 */
export const KNOWN_AGENTS_KEY = "xsv2-known-agents";
export const KNOWN_AGENTS_MAX_AGE = 24 * 60 * 60 * 1000;
/** Agent 目录清单：系统预置 / 用户自定义 / 对系统项的改动 三层分开存 */
export const AGENT_USER_KEY = "xsv2-agent-dirs-user";
export const AGENT_OVERRIDES_KEY = "xsv2-agent-dirs-overrides";
/** v2 的扁平存档，迁移后删除 */
export const AGENT_LEGACY_KEY = "xsv2-agent-dirs";
export const AGENT_DIRS_VERSION_KEY = "xsv2-agent-dirs-version";
export const LINK_MODE_KEY = "xsv2-link-mode";
export const AGENT_DIRS_VERSION = 3;


export const readJSON = <T>(key: string, fallback: T): T => {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
};

export const writeAgentStorage = (user: AgentDir[], overrides: Record<string, AgentDirOverride>) => {
  try {
    localStorage.setItem(AGENT_USER_KEY, JSON.stringify(user));
    localStorage.setItem(AGENT_OVERRIDES_KEY, JSON.stringify(overrides));
    localStorage.setItem(AGENT_DIRS_VERSION_KEY, String(AGENT_DIRS_VERSION));
  } catch {
    /* 存不下也不影响本次使用 */
  }
};

export const loadAgentDirs = (): { user: AgentDir[]; overrides: Record<string, AgentDirOverride> } => {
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

export const initialAgentDirs = loadAgentDirs();
export const initialMerged = mergeAgentDirs(PRESET_AGENT_DIRS, initialAgentDirs.user, initialAgentDirs.overrides);

/** 浏览器预览用：后端不可用时记住链接方式。 */
export const readLocalLinkMode = (): LinkMode => {
  try {
    return localStorage.getItem(LINK_MODE_KEY) === "symlink" ? "symlink" : "junction";
  } catch {
    return "junction";
  }
};

export const seedSkills = (): Skill[] =>
  (sampleData.skills as Skill[]).map((s) => ({ ...s, tags: [...(s.tags || [])], agents: [...(s.agents || [])] }));

export const seedAgents = (): Agent[] => (sampleData.agents as Agent[]).map((a) => ({ ...a }));

export const seedProjects = (): Project[] => (sampleData.projects as Project[]).map((p) => ({ ...p, agents: [...p.agents], skills: [...(p.skills ?? [])] }));
export const seedProjectModes = (): Record<string, Record<string, string>> =>
  JSON.parse(JSON.stringify(sampleData.projectModes ?? {}));

export const readExtraAgents = (): Agent[] => {
  try {
    const raw = localStorage.getItem(EXTRA_AGENTS_KEY);
    const list = raw ? (JSON.parse(raw) as Agent[]) : [];
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
};

export const readKnownAgents = (): Agent[] => {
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

export const initialAgents = (): Agent[] => {
  if (import.meta.env.DEV) {
    const seeded = seedAgents();
    return [...seeded, ...readExtraAgents().filter((agent) => !seeded.some((item) => item.id === agent.id))];
  }
  const cached = readKnownAgents();
  return cached.length ? cached : readExtraAgents();
};

export const readInstalled = (): Skill[] => {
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
export const toSkill = (m: MarketItem, sourceLabel: string): Skill => ({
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
  updated: t("common.just_now"),
  updatedAt: 0,
  size: "—",
  files: 1,
  hash: `mkt${m.id}`,
  enabled: true,
  agents: [],
  group: t("common.ungrouped"),
  note: false,
  favorite: false,
});

/** 后端 DTO → 前端视图模型；后端没有的展示字段先给中性默认值。 */
export const fromBackend = (dto: SkillDTO): Skill => ({
  id: dto.id,
  slug: dto.slug,
  name: dto.name,
  icon: "📦",
  desc: dto.description,
  tags: [...(dto.tags ?? [])],
  version: dto.version || "—",
  source: dto.source === "market" ? "market" : "scan",
  sourceLabel: dto.source,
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
  group: t("common.ungrouped"),
  note: dto.note,
  favorite: dto.favorite,
  requires: dto.requires?.length ? [...dto.requires] : undefined,
  missingRequires: dto.missingRequires?.length ? [...dto.missingRequires] : undefined,
});

export const fromProjectDTO = (dto: ProjectDTO): Project => ({
  id: dto.id,
  name: dto.name,
  path: dto.path,
  agents: [...(dto.agents ?? [])],
  skills: (dto.skills ?? []).map((item) => item.skillId),
  skillAgents: Object.fromEntries((dto.skills ?? []).map((item) => [item.skillId, item.agents ?? []])),
  created: dto.createdAt,
});

export const formatBytes = (n: number): string => {
  if (!n) return "—";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
};

export const relativeTime = (iso?: string): string => {
  if (!iso) return "—";
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return "—";
  const minutes = Math.max(0, Math.floor((Date.now() - ts) / 60000));
  if (minutes < 1) return t("common.just_now");
  if (minutes < 60) return t("common.minutes_ago", { count: minutes });
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t("common.hours_ago", { count: hours });
  const days = Math.floor(hours / 24);
  if (days < 30) return t("common.days_ago", { count: days });
  return new Date(ts).toLocaleDateString("zh-CN");
};
