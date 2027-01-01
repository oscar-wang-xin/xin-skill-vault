/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.16",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）；空数组时总览页不显示该面板。 */
  releaseNotes: [
    "提示词浮窗「新增提示词」的分类栏支持下拉选择已有分类，也可直接输入新分类名。",
    "提示词浮窗面板改为液体玻璃外观，展开与收起带缩放淡入的过渡动画。",
    "提示词浮窗悬停显示的正文浮层改为液体玻璃外观，并带浮起淡入的入场动画。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The prompt helper's New prompt form now offers a dropdown of existing categories and still accepts a new category name typed in.",
    "The prompt helper panel now has a liquid-glass look and a scale-and-fade transition when it opens and closes.",
    "The prompt preview shown on hover now uses the liquid-glass look and fades in with a slight rise.",
  ],
} as const;
