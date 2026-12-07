/** 应用元信息：关于页与更新检查共用。版本号与 Go 侧 internal/version 保持一致。 */
export const APP_META = {
  name: "Xin Skill Vault",
  /** 一句话简介 */
  tagline: "把散落在各家 Agent 里的技能，收进一个本地仓库统一管理。",
  version: "0.4.0",
  license: "MIT",
  /** 发布仓库地址；未配置时更新检查与更新日志入口隐藏。 */
  releases: "https://github.com/oscar-wang-xin/xin-skill-vault/releases",
  /** 当前版本的更新说明，显示在总览页。 */
  releaseNotes: [
    "资源推荐与提示词技巧支持搜索、按添加日期或名称排序。",
    "总览、Agent、项目、提示词四页补上首屏占位，冷启动不再先闪空列表。",
    "技能扫描改为并发读取：本机 193 个技能从 734 ms 降到 337 ms。",
    "设置里可以用「备份目录」与「保留份数」自动备份。",
    "修复资源页 setup 阶段的崩溃，以及市场源「上次同步」不更新的问题。",
  ],
} as const;
