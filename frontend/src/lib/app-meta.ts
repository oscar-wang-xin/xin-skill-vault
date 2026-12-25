/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.6",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）。 */
  releaseNotes: [
    "提示词页新增「批量生成」与「提示词中转站」，支持外部工具写入后一键导入；内置配套技能 xin-prompt-inbox。",
    "新增本地 MCP server 与可选写工具（默认关闭），支持复制客户端配置与连接检测。",
    "提示词支持多选批量修改分类与标签；修复技能更新、弹窗遮罩与英文单复数等多项问题。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Added Batch generate and the Prompt relay on the Prompts page for one-click import from external tools, along with the bundled xin-prompt-inbox companion skill.",
    "Added a local MCP server with optional write tools (disabled by default), client configuration copy and a connection check.",
    "Added multi-select batch editing of prompt categories and tags, plus fixes for skill updates, scoped dialog overlays and English pluralization.",
  ],
} as const;
