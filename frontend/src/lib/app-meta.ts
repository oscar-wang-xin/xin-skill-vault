/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
// App.vue 引入本模块；借此在应用启动时装配一次技能写操作守卫（见 skill-update-queue.ts）。
import "@/lib/skill-update-queue";

export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介（界面展示统一走 settings.tagline 的 i18n key）。 */
  tagline: "Bring the skills scattered across Agents into one local vault.",
  version: "0.6.18",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页（随版本发布的中英文内容，非 UI 兜底文案）；空数组时总览页不显示该面板。 */
  releaseNotes: [
    "提示词新增「效果附件」：按版本给提示词挂图片、视频、PDF 等效果样例，可拖入文件、Ctrl+V 粘贴截图并逐条填写备注；支持图片放大、视频播放、PDF 内嵌预览。",
    "提示词浮窗改为新拟物风格：面板、搜索框、分类胶囊、图标按钮、卡片与正文 tip 都使用亚光白底，靠左上高光与右下暗影勾出浮起的软边；卡片带亮白描边，悬停时显示高亮白色边框与白色荧光，初始第一张只显示高亮边框，选中的卡片为按下效果。",
    "提示词浮窗面板四边加主题色荧光光晕点缀，四边阴影保留；面板背景改为亚光白底，不再使用玻璃效果。",
    "提示词浮窗卡片视图：悬停显示提示词正文 tip，分类标签与「插入」按钮固定在卡片底部，「插入」按钮带高亮背景。",
    "提示词浮窗拖动面板后自动打开「保持打开」，鼠标移开不再收起。",
    "设置里的备份说明注明「备份不包括附件类资源」。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Prompts now support effect attachments: attach images, videos or PDFs to each prompt version, drop files or paste a screenshot with Ctrl+V, and add a note to each; preview images, play videos and read PDFs inline.",
    "The prompt helper now uses a neumorphic style: the panel, search box, category chips, icon buttons, cards and body tooltip share a matte-white surface with a top-left highlight and a bottom-right shadow; cards get a bright-white border, hover shows a bright-white border and glow, the first card starts with only the border, and a selected card looks pressed in.",
    "The prompt helper panel gains a themed glow around its four edges while keeping the edge shadows, and now uses a solid matte-white background instead of a glass effect.",
    "In the prompt helper's card view, hovering shows the prompt body as a tooltip; the category tag and Insert button stay pinned to the bottom with the Insert button highlighted.",
    "Dragging the prompt helper panel now turns on Keep open automatically, so it no longer collapses when the pointer moves away.",
    "The backup description in Settings now notes that backups do not include attachment files.",
  ],
} as const;
