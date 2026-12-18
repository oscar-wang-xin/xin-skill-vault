/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.5.10",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "英文界面全部改为 key-based 目录，切换语言即时生效，运行时 DOM 词典已移除。",
    "17 个弹窗全部接入焦点陷阱，嵌套弹窗按栈处理，关闭后焦点回到触发按钮。",
    "修复侧栏与命令面板导航整块消失的回归。",
    "英文计数支持单复数（1 skill / 2 skills），相对更新时间随语言实时变化。",
    "网址安装只接受 HTTPS，本机测试地址除外，重定向同样校验。",
    "设置 → 数据与备份 → 模块显示可分别关闭 Skill 推荐和提示词技巧。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The English UI now reads from key-based catalogs, switching instantly with no runtime DOM dictionary.",
    "All 17 dialogs trap focus; stacked dialogs share a focus stack and return focus to the trigger on close.",
    "Fixed the regression that removed the sidebar and command-palette navigation.",
    "English counts handle singular and plural forms, and relative update times follow the active language.",
    "URL installs require HTTPS except for local test addresses, including redirects.",
    "Settings → Data & Backup → Module visibility can hide Skill recommendations and prompt tips independently.",
  ],
} as const;
