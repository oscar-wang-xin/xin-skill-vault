/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.17",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）；空数组时总览页不显示该面板。 */
  releaseNotes: [
    "提示词浮窗标题行新增主题色选择（跟随主程序，或主程序 10 个主题任选）；「保持打开」改为图钉图标按钮。",
    "提示词浮窗的提示词列表可切换为卡片式展示（两列卡片：标题、分类标签、插入与置顶图标）。",
    "浮标支持右键菜单：隐藏 / 常开。",
    "提示词浮窗面板可按住标题行拖动；再次打开停在上次拖动位置（仅本次运行内有效）。",
    "提示词浮窗的液体玻璃配色改为白色。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "The prompt helper's header now offers a theme picker (follow the app theme or pick any of its 10 themes); Keep open is now a pin icon button.",
    "The prompt helper's list can switch to a card view: two-column cards with title, category tag, insert and pin icons.",
    "Right-clicking the floating icon opens a menu with Hide and Keep open.",
    "The prompt helper panel can be dragged by its header and reopens at the dragged position for this session.",
    "The prompt helper's liquid-glass colors are now white only.",
  ],
} as const;
