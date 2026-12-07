/**
 * Key-based 文案入口。
 *
 * 文案全部来自 key-based 目录；locale 由 lib/i18n.ts 持久化。
 */
import { locale, type Locale } from "@/lib/i18n";
import { messages, type MessageKey } from "./messages";

export type { Locale, MessageKey };

/** 英文单复数只需要处理「1 + 复数名词」这一种情况，避免在每个计数文案里各写一份。 */
const SINGULAR: Record<string, string> = {
  agents: "agent",
  assets: "asset",
  backups: "backup",
  categories: "category",
  changes: "change",
  checks: "check",
  copies: "copy",
  days: "day",
  directories: "directory",
  downloads: "download",
  duplicates: "duplicate",
  entries: "entry",
  errors: "error",
  failures: "failure",
  favorites: "favorite",
  files: "file",
  findings: "finding",
  folders: "folder",
  groups: "group",
  hours: "hour",
  installs: "install",
  items: "item",
  lines: "line",
  links: "link",
  logs: "log",
  matches: "match",
  minutes: "minute",
  notes: "note",
  options: "option",
  parts: "part",
  processes: "process",
  projects: "project",
  prompts: "prompt",
  records: "record",
  releases: "release",
  repositories: "repository",
  results: "result",
  rows: "row",
  skills: "skill",
  snapshots: "snapshot",
  sources: "source",
  stars: "star",
  statuses: "status",
  successes: "success",
  tags: "tag",
  targets: "target",
  updates: "update",
  versions: "version",
  warnings: "warning",
};

const englishPlural = new Intl.PluralRules("en");

const singularize = (text: string) =>
  text.replace(/\b1\s+([A-Za-z]+)\b/g, (whole, noun: string) => {
    const singular = SINGULAR[noun.toLowerCase()];
    if (!singular) return whole;
    return `1 ${noun[0] === noun[0].toUpperCase() ? singular[0].toUpperCase() + singular.slice(1) : singular}`;
  });

/** 取当前语言的文案；缺失的 key 原样返回，便于开发期发现。 */
export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const entry = messages[key];
  if (!entry) return key;
  let text: string = entry[locale.value];
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.split(`{${name}}`).join(String(value));
    }
  }
  if (
    locale.value === "en" &&
    params?.count !== undefined &&
    englishPlural.select(Number(params.count)) === "one"
  ) {
    text = singularize(text);
  }
  return text;
}

export type Translate = typeof t;

export { locale };