/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.6.1",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "浮窗：浮标按住拖动已修复，松手时离屏幕边缘 8px 以内自动吸附。",
    "浮窗：悬停展开的停留时间由 0.5 秒延长到 1 秒。",
  ],
  /** 与 releaseNotes 一一对应的英文版本。 */
  releaseNotesEn: [
    "Floating window: dragging the rocket icon works again, and it snaps to a screen edge when released within 8 px.",
    "Floating window: the hover delay before the panel opens is now 1 second (was 0.5 s).",
  ],
} as const;
