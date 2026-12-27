/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.9",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）。 */
  releaseNotes: [
    "修复开启划词后拖选影响系统速度与剪贴板内容的问题。",
    "修复技能更新停留在「更新中」并阻塞后续技能写操作的问题。",
    "修复市场详情缓存并发访问崩溃、总览页错误提示与英文单复数问题。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Fixed text selection interfering with system performance and clipboard contents when word capture is enabled.",
    "Fixed skill updates stalling in the Updating state and blocking subsequent skill writes.",
    "Fixed a market detail cache race, the overview error message and an English pluralization issue.",
  ],
} as const;
