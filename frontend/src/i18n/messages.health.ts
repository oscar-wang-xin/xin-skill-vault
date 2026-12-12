/** 技能健康检查：只读体检的界面文案。 */
export const healthMessages = {
  "health.title": { zh: "技能健康检查", en: "Skill health check" },
  "health.short": { zh: "健康检查", en: "Health check" },
  "health.open_hint": {
    zh: "只读检查 frontmatter、简介、依赖与分发目标",
    en: "Read-only check of frontmatter, descriptions, dependencies and distribution targets",
  },
  "health.checking": { zh: "正在检查…", en: "Checking…" },
  "health.failed": { zh: "检查没能完成，请稍后重试", en: "The check could not finish — try again" },
  "health.recheck": { zh: "重新检查", en: "Re-check" },
  "health.all_clear": { zh: "没有发现问题", en: "No issues found" },
  "health.all_clear_hint": {
    zh: "已检查 {count} 个技能目录：frontmatter、简介、依赖与分发目标都正常。",
    en: "Checked {count} skill folders: frontmatter, descriptions, dependencies and distribution targets are all fine.",
  },
  "health.summary": { zh: "{error} 个错误 · {warn} 个警告", en: "{error} errors · {warn} warnings" },
  "health.took": { zh: "耗时 {ms} ms", en: "Took {ms} ms" },
  "health.disabled": { zh: "已停用", en: "Disabled" },
  "health.group_error": { zh: "错误", en: "Errors" },
  "health.group_warn": { zh: "警告", en: "Warnings" },
  "health.group_info": { zh: "提示", en: "Notes" },
  "health.kind_frontmatter": { zh: "frontmatter", en: "frontmatter" },
  "health.kind_missing_description": { zh: "缺简介", en: "No description" },
  "health.kind_name_mismatch": { zh: "名字不一致", en: "Name mismatch" },
  "health.kind_missing_skill_md": { zh: "缺 SKILL.md", en: "No SKILL.md" },
  "health.kind_missing_dependency": { zh: "缺依赖", en: "Missing dependency" },
  "health.kind_broken_link": { zh: "无效链接", en: "Broken link" },
} as const;
