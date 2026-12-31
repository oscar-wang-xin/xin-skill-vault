/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.14",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）。 */
  releaseNotes: [
    "浮窗进程意外退出后，主程序约 30 秒内自动重新拉起。",
    "市场里技能已在技能库中时，统一显示「卸载」，不再显示「安装」。",
    "修复浮窗「退出」与设置保存导致的「启用浮动栏」状态不一致，以及快速连续修改多个浮动栏设置时丢改动的问题。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The helper process is restarted automatically about 30 seconds after an unexpected exit.",
    "Market skills already in the vault now show Uninstall instead of Install.",
    "Fixed state mismatches for the Enable floating bar switch after quitting from the helper panel or saving settings, and lost changes when several helper settings are changed in quick succession.",
  ],
} as const;
