/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.6.0",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "提示词浮窗（xin-helper，仅 Windows）：Ctrl+Alt+P 展开提示词面板，点一条就插到光标处；Ctrl+Alt+S 收集选中的文字。",
    "浮窗界面改用 NSGo 重写：圆角卡片、柔和阴影、分类胶囊、置顶钉，展开/收起带过渡动画。",
    "浮窗托盘图标：提示词浮窗 / 划词助手 可勾选切换，另有 打开主窗口 / 配置 / 退出。",
    "设置 → 浮动栏：开关、放置位置、快捷键、收集分类、划词把手、开机自启；非 Windows 平台隐藏。",
    "帮助文档新增「提示词浮窗」与「设置 → 浮动栏」，设置分区改为七个。",
    "去掉本地模型支持（设置 → 本地模型、提示词优化的「模型改写」）。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Prompt floating window (xin-helper, Windows only): Ctrl+Alt+P opens the prompt panel and a click inserts the prompt at the cursor; Ctrl+Alt+S collects the selected text.",
    "The floating window was rebuilt on NSGo: rounded card, soft shadow, category chips, pin buttons, and animated expand/collapse.",
    "The window now has its own tray icon: Prompt window and Selection helper toggle with a check mark, plus Open main window, Settings and Quit.",
    "Settings → Floating window: enable, edge, hotkeys, collect category, selection helper, launch at login; hidden on non-Windows platforms.",
    "The user guide gained the Prompt floating window and Settings → Floating window sections; settings now has seven sections.",
    "Removed local model support (Settings → Local model, the model rewrite in prompt polish).",
  ],
} as const;
