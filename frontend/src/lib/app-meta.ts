/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.6.4",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "提示词优化页：从提示词库载入的提示词底部新增「保存」按钮（主按钮），直接覆盖当前显示的版本。",
    "英文界面的计数文案在数量为 1 时使用单数形式；浮窗的收集卡 / 添加卡在正文为空或保存失败时给出提示。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Prompt Lab: a new primary Save button on prompts loaded from the library overwrites the displayed version in place.",
    "English count labels now use singular forms for a count of one; the floating window's collect / new-prompt cards show a hint when the body is empty or saving fails.",
  ],
} as const;
