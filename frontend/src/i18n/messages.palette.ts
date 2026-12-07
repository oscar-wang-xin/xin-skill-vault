/**
 * 命令面板的 key-based 文案。
 */
import type { Message } from "./types";

export const paletteMessages = {
  "palette.title": { zh: "命令面板", en: "Command palette" },
  "palette.placeholder": { zh: "搜索技能、跳转页面或执行动作…", en: "Search skills, pages, or actions…" },
  "palette.group_nav": { zh: "跳转", en: "Navigate" },
  "palette.group_action": { zh: "动作", en: "Actions" },
  "palette.group_recent": { zh: "最近技能", en: "Recent skills" },
  "palette.import_skill": { zh: "导入技能", en: "Import skills" },
  "palette.scan_agents": { zh: "扫描 Agent 变化", en: "Scan Agent changes" },
  "palette.no_match": { zh: "没有匹配的命令", en: "No matching commands" },
  "palette.select": { zh: "选择", en: "Select" },
  "palette.exec": { zh: "执行", en: "Run" },
  "palette.preview_pick": {
    zh: "浏览器预览无法打开文件选择器",
    en: "The browser preview cannot open a file picker",
  },
  "palette.preview_scan": {
    zh: "浏览器预览无法扫描 Agent 目录",
    en: "The browser preview cannot scan Agent directories",
  },
  "palette.imported": { zh: "已导入 {slug}", en: "Imported {slug}" },
  "palette.import_failed": { zh: "导入失败：{error}", en: "Import failed: {error}" },
  "palette.invalid_archive": { zh: "压缩包无效或后端不可用", en: "Invalid archive or backend unavailable" },
  "palette.scan_done": {
    zh: "扫描完成：{changes} 项差异 · {same} 项一致",
    en: "Scan complete: {changes} differences · {same} unchanged",
  },
} as const satisfies Record<string, Message>;