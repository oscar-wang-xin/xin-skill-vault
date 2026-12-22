/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.6.2",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "主程序托盘菜单改为勾选式（提示词浮窗 / 划词助手 / 打开主窗口 / 配置 / 退出），文案跟随语言设置。",
    "浮窗：鼠标悬停提示词显示正文，正文取「提示词管理」里置顶的版本；提示词库变化后已展开的列表自动刷新。",
    "浮窗：从主程序托盘切换的显示 / 隐藏会被记住，下次启动沿用。",
    "划词工具条：淡边框与柔和阴影、拟物按钮、按钮平分宽度；点别处立刻收起。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The tray menu now uses checkable items (Prompt window / Selection helper / Open main window / Settings / Quit) and follows the language setting.",
    "Floating window: hover a prompt to preview its body, taken from the version pinned in Prompt Manager; an open list refreshes automatically when the prompt library changes.",
    "Floating window: the show/hide state toggled from the main app's tray is remembered across restarts.",
    "Selection toolbar: subtle border and soft shadow, skeuomorphic buttons sharing the width; hides immediately when you click elsewhere.",
  ],
} as const;
