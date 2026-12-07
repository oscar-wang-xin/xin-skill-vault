/**
 * 技能行与卡片的展示规则。
 *
 * 这些函数同时被 LibraryView、SkillRow、SkillCard 使用；放在一处，
 * 避免三份实现慢慢漂移。
 */
import type { Skill } from "@/lib/types";

const SOURCE_LABEL: Record<string, string> = {
  market: "市场",
  scan: "本地扫描",
  github: "GitHub",
  url: "链接",
  zip: "压缩包",
  ai: "自建",
  new: "导入",
  dir: "目录",
};

/** 页面打开时间：updatedAt 是「距今小时数」，用它换算成绝对日期。 */
const BOOT_AT = new Date();

export const sourceLabel = (source: string) => SOURCE_LABEL[source] || source;
export const sourceCls = (source: string) => (source === "market" || source === "ai" ? "accent" : "outline");

/** SKILL.md 里的 name；目录名见 folderName()。 */
export const skillName = (skill: Skill) => skill.name || skill.slug;

export interface SkillBadge {
  cls: string;
  label: string;
  update?: boolean;
}

/** 状态徽标：禁用 / 有更新 / 启用，三者互斥优先。 */
export const statusBadges = (skill: Skill, hasUpdate: boolean): SkillBadge[] => {
  const out: SkillBadge[] = [];
  if (!skill.enabled) out.push({ cls: "", label: "禁用" });
  if (hasUpdate) out.push({ cls: "warn", label: "有更新", update: true });
  if (!out.length) out.push({ cls: "success dot", label: "启用" });
  return out;
};

/** 列表与卡片统一显示日期，不带时分秒。 */
export const absDate = (skill: Skill) => {
  const date = new Date(BOOT_AT.getTime() - (skill.updatedAt || 0) * 3600000);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
};