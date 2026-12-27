/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.7",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）。 */
  releaseNotes: [
    "可自动扫描的 Agent 目录扩充至 103 个，并改进安装状态识别与「疑似残留」提示。",
    "英文界面下后端错误提示统一显示英文；提示词浮窗支持拖边调整窗口尺寸并记住尺寸。",
    "修复技能更新提示空标签、失效链接重复修复、启动动作重复消费与浮窗语言并发读写等问题。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Expanded the built-in agent catalog to 103 entries and improved installation detection with possible-leftover hints.",
    "Backend error messages now appear in English when the UI language is English; the prompt floating window supports edge resizing with saved size.",
    "Fixed empty update labels, duplicate link repair, repeated startup actions and concurrent language switching in the floating window.",
  ],
} as const;
