/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.2.1",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "本地优先技能库：集中管理技能正文，Agent 目录按需链接或复制。",
    "市场增强：网址安装、后台刷新、详情缓存与安装/更新/卸载闭环。",
    "Agent 管理：目录探测、未纳管导入、链接修复与状态筛选。",
    "提示词与项目：Markdown 预览、版本历史、项目对比与批量同步。",
    "数据安全：备份恢复、诊断导出、回收站和版本快照。",
  ],
} as const;
