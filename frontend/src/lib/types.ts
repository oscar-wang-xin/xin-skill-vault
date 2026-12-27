/**
 * 前端视图模型。示例数据按这里的形状组织，
 * 接 Go 侧之后只需要把数据来源换掉，字段名保持一致。
 */

export type SkillSource = "market" | "scan" | "github" | "url" | "zip" | "ai" | "new" | "dir";

export type RiskLevel = "low" | "medium" | "high";

export interface Skill {
  id: string;
  slug: string;
  name: string;
  icon: string;
  desc: string;
  tags: string[];
  version: string;
  /** 源上有更新时的新版本号 */
  latest?: string;
  source: SkillSource | string;
  sourceLabel: string;
  /** 技能官网或下载地址；留空表示没有可用地址 */
  sourceUrl?: string;
  author?: string;
  license?: string;
  /** 人类可读的「2 小时前」 */
  updated: string;
  /** 小时数，用于排序 */
  updatedAt?: number;
  /** 原始 RFC3339 时间 */
  updatedStamp?: string;
  /** 上游仓库 owner/repo */
  sourceRepo?: string;
  /** 技能在仓库里的目录 */
  sourcePath?: string;
  /** 安装时该目录的提交 SHA */
  sourceCommit?: string;
  size: string;
  files: number;
  hash: string;
  enabled: boolean;
  /** 已分发到的 Agent id */
  agents: string[];
  /** 当前详情来自 Agent 目录中的技能库链接 */
  vaultLinked?: boolean;
  origin?: string;
  group: string;
  note: boolean;
  /** 已收藏；收藏列表与列表图标共用 */
  favorite?: boolean;
  /** 来自市场时的源 id（用于「来源已移除」判断） */
  marketSource?: string;
  /** frontmatter 里声明的依赖技能 slug */
  requires?: string[];
  /** 依赖里当前不在技能库中的那些 */
  missingRequires?: string[];
}

export interface Agent {
  id: string;
  name: string;
  short: string;
  color: string;
  path: string;
  detected: boolean;
  writable: boolean;
  /** 该目录下已有技能数 */
  count: number;
  /** 品牌图标 key（见 lib/agent-icons）或 emoji */
  icon?: string;
  mode: "symlink" | "copy" | "junction" | string;
}

export interface Finding {
  id: string;
  agent: string;
  name: string;
  slug?: string;
  path: string;
  status: "missing" | "changed" | "source-moved" | "ok";
  hash: string;
  size: string;
  time: string;
  diff?: string;
  from?: string;
  to?: string;
}

export interface Project {
  id: string;
  name: string;
  path: string;
  agents: string[];
  /** 分发给这个项目的技能 id */
  skills?: string[];
  /** 每个技能实际分发到哪些项目内 Agent；旧数据没有时按全部 Agent 处理 */
  skillAgents?: Record<string, string[]>;
  created: string;
}

export interface Prompt {
  id: string;
  title: string;
  category: string;
  created: string;
  body: string;
  tags?: string[];
  uses?: number;
  updated?: string;
  versions?: number;
}

export interface SkillGroup {
  id: string;
  name: string;
  desc: string;
  tags?: string[];
  skills: string[];
  agents: string[];
  color: string;
  icon: string;
  preset: boolean;
  created: string;
}

export interface TagMeta {
  name: string;
  color: string;
}

export interface MarketItem {
  id: string;
  name: string;
  desc: string;
  author: string;
  source: string;
  installs: string;
  tags: string[];
  icon: string;
  installed: boolean;
  version: string;
  latest: string;
  /** 后端市场条目的稳定 slug；没有时用 name 兼容示例数据 */
  slug?: string;
  /** 后端市场条目的下载地址 */
  downloadUrl?: string;
  /** skills.sh 条目的 GitHub 仓库 owner/repo */
  repo?: string;
  /** 技能在仓库里的目录（空串 = 仓库根）；更新已装技能时按它定位 */
  path?: string;
  /** skills.sh 站点托管技能（/site/<domain>/<skill>） */
  site?: boolean;
  description?: string;
  homepage?: string;
  /** skills.sh 官方条目 */
  official?: boolean;
  /** skills.sh 详情页的 GitHub Stars，作为好评数展示 */
  stars?: number;
}

/** 设置页里可编辑的「常见 Agent 目录」，扫描本机按它来检查 */
export interface AgentDir {
  id: string;
  name: string;
  path: string;
  /** 两个字母的缩写，缺省时从名字推导 */
  short?: string;
  /** 品牌图标 key（见 lib/agent-icons）或 emoji；空则显示缩写字母 */
  icon?: string;
  color?: string;
  enabled: boolean;
  /** 内置预置项 */
  preset?: boolean;
  /** 合并时标注：系统预置还是用户自建 */
  kind?: "system" | "user";
  /** 本机是否探测到该目录（只影响默认启用状态与提示，不落盘） */
  detected?: boolean;
  /** 只留下技能或运行残留目录，未检测到工具本体 */
  residual?: boolean;
}

export interface MarketSource {
  id: string;
  name: string;
  url: string;
  kind: "skills.sh" | "json";
  enabled: boolean;
  priority: number;
  lastSync: string;
  note?: string;
}

export interface ActivityItem {
  id: string;
  kind: string;
  text: string;
  time: string;
}
