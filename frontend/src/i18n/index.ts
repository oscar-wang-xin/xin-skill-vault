/**
 * Key-based 文案入口。
 *
 * 文案全部来自 key-based 目录；locale 由 lib/i18n.ts 持久化。
 */
import { locale, type Locale } from "@/lib/i18n";
import { messages, type Message, type MessageKey } from "./messages";

export type { Locale, Message, MessageKey };

/** 英文复数名词 → 单数；为未提供 enOne 的计数文案兜底。 */
const SINGULAR: Record<string, string> = {
  agents: "agent",
  archives: "archive",
  assets: "asset",
  backups: "backup",
  categories: "category",
  characters: "character",
  changes: "change",
  checks: "check",
  copies: "copy",
  days: "day",
  differences: "difference",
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
  hits: "hit",
  hours: "hour",
  installs: "install",
  issues: "issue",
  items: "item",
  lines: "line",
  links: "link",
  logs: "log",
  matches: "match",
  minutes: "minute",
  notes: "note",
  options: "option",
  pairs: "pair",
  parts: "part",
  points: "point",
  processes: "process",
  projects: "project",
  prompts: "prompt",
  records: "record",
  releases: "release",
  repositories: "repository",
  results: "result",
  rows: "row",
  sessions: "session",
  shortcuts: "shortcut",
  skills: "skill",
  snapshots: "snapshot",
  sources: "source",
  stars: "star",
  statuses: "status",
  successes: "success",
  tags: "tag",
  targets: "target",
  tips: "tip",
  tokens: "token",
  updates: "update",
  versions: "version",
  warnings: "warning",
};

const englishPlural = new Intl.PluralRules("en");

/** 1 后最多三个词里的第一个已知复数名词，支持「1 + 形容词 + 复数名词」。 */
const singularize = (text: string) =>
  text.replace(/\b1\s+([A-Za-z]+(?:\s+[A-Za-z]+){0,2})\b/g, (whole, phrase: string) => {
    const words = phrase.split(" ");
    const index = words.findIndex((word) => word.toLowerCase() in SINGULAR);
    if (index < 0) return whole;
    const word = words[index];
    const singular = SINGULAR[word.toLowerCase()];
    words[index] = word[0] === word[0].toUpperCase() ? singular[0].toUpperCase() + singular.slice(1) : singular;
    return `1 ${words.join(" ")}`;
  });

const hasSingularNumber = (params?: Record<string, string | number>): boolean =>
  params !== undefined &&
  Object.values(params).some((v) => typeof v === "number" && englishPlural.select(v) === "one");

/** 取当前语言的文案；缺失的 key 原样返回，便于开发期发现。 */
export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const entry: Message | undefined = messages[key];
  if (!entry) return key;
  // 英文数值为单数时优先取 key 自带的 enOne（可处理动词、代词与整句语法）。
  const singular = locale.value === "en" && hasSingularNumber(params);
  let text: string = singular && entry.enOne ? entry.enOne : entry[locale.value];
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.split(`{${name}}`).join(String(value));
    }
  }
  // 未提供 enOne 的条目仍按名词表单数化 —— 不限于名为 count 的参数（还有 {agents} / {files} / {diffs} 这类）。
  if (singular && !entry.enOne) text = singularize(text);
  return text;
}

export type Translate = typeof t;

export { locale };