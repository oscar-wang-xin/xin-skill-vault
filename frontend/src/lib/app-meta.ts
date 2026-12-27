/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.8",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）。 */
  releaseNotes: [
    "会话页补充 Codex TUI 缓存来源；英文界面统一显示会话来源、清理说明与后端错误文案。",
    "会话列表改用唯一 ID 管理勾选与删除，数据库型来源只列不删。",
    "修复会话扫描上限、浮窗保存定时器并发与 MCP 错误 JSON 转义等问题。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Added the Codex TUI cache session source; source notes, cleanup descriptions and backend error messages now follow the UI language.",
    "Session selection and deletion now use unique IDs, keeping database-backed sources list-only.",
    "Fixed session scan limits, floating-window save timer concurrency and MCP error JSON escaping.",
  ],
} as const;
