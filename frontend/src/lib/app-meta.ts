/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.6.5",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "技能库按上游仓库的提交检查更新，侧栏「技能库」旁显示可更新数量；工具栏刷新会强制重新检查。",
    "更新检查不再占用 GitHub API 额度，手动刷新不受每小时 60 次限制。",
    "技能更新改为排队执行：正在更新时点其他技能会入队并显示「排队中」，依次自动完成。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The vault checks installed skills against their upstream commits and shows the pending update count beside Library in the sidebar; the toolbar refresh forces a re-check.",
    "Update checks no longer consume the GitHub API quota, so manual refreshes are not limited to 60 per hour.",
    "Skill updates now run in a queue: clicking another skill while one is updating queues it and shows Queued, then it starts automatically.",
  ],
} as const;
