/**
 * 技能行与卡片的展示规则。
 *
 * 这些函数同时被 LibraryView、SkillRow、SkillCard 使用；放在一处，
 * 避免三份实现慢慢漂移。
 */
import { t, type MessageKey } from "@/i18n";
import type { Skill } from "@/lib/types";

const SOURCE_KEY: Record<string, MessageKey> = {
  market: "library.source_market",
  scan: "library.source_scan",
  github: "library.source_github",
  url: "library.source_url",
  zip: "library.source_zip",
  ai: "library.source_ai",
  new: "library.source_new",
  dir: "library.source_dir",
};

/** 页面打开时间：updatedAt 是「距今小时数」，用它换算成绝对日期。 */
const BOOT_AT = new Date();

export const sourceLabel = (source: string) => (SOURCE_KEY[source] ? t(SOURCE_KEY[source]) : source);
export const sourceCls = (source: string) => (source === "market" || source === "ai" ? "accent" : "outline");

/**
 * SKILL.md 里的 name；目录名见 folderName()。
 *
 * 所有技能列表统一口径：目录名作主标题，`skillName()` 始终作为后面的名称标签显示。
 */
export const skillName = (skill: Skill) => skill.name || skill.slug;

export interface SkillBadge {
  cls: string;
  label: string;
  update?: boolean;
}

/** 状态徽标：禁用 / 有更新 / 启用，三者互斥优先。 */
export const statusBadges = (skill: Skill, hasUpdate: boolean): SkillBadge[] => {
  const out: SkillBadge[] = [];
  if (!skill.enabled) out.push({ cls: "", label: t("library.status_disabled") });
  if (hasUpdate) out.push({ cls: "warn", label: t("library.status_update"), update: true });
  if (!out.length) out.push({ cls: "success dot", label: t("library.status_enabled") });
  return out;
};

/** 相对更新时间：按 updatedAt（距今小时数）在渲染时计算，切换语言会跟着变。 */
export const updatedLabel = (skill: Skill) => {
  const hours = skill.updatedAt;
  if (typeof hours !== "number" || hours < 0) return skill.updated;
  if (hours < 1) return t("common.just_now");
  if (hours < 24) return t("common.hours_ago", { count: Math.max(1, Math.round(hours)) });
  return t("common.days_ago", { count: Math.max(1, Math.floor(hours / 24)) });
};

/** 列表与卡片统一显示日期，不带时分秒。 */
export const absDate = (skill: Skill) => {
  const date = new Date(BOOT_AT.getTime() - (skill.updatedAt || 0) * 3600000);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
};