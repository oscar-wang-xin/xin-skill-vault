/**
 * 标签元信息。
 *
 * 之前 LibraryView / MarketView / PromptsView / SkillDrawer 各写了一份同样的
 * 「查 sampleData.tags，查不到就退成灰蓝色」的逻辑，这里收成唯一实现。
 */
import { reactive } from "vue";

import sampleData from "@/lib/sample-data";
import type { TagMeta } from "@/lib/types";

/** 未知标签的兜底色 */
export const FALLBACK_TAG_COLOR = "#94a3b8";

/** 详情页标签使用的十色预设；按标签顺序轮换，尽量不重复。 */
export const TAG_PALETTE = [
  "#7C3AED",
  "#0891B2",
  "#D97706",
  "#DB2777",
  "#2563EB",
  "#0E9F74",
  "#E11D48",
  "#65A30D",
  "#9333EA",
  "#475569",
] as const;

/** 用户自定义颜色；后端加载后覆盖 sampleData 的默认色。 */
export const customTagColors = reactive<Record<string, string>>({});

export function applyTagColors(colors: Record<string, string>): void {
  for (const key of Object.keys(customTagColors)) delete customTagColors[key];
  Object.assign(customTagColors, colors);
}

export function tagOf(id: string): TagMeta {
  const color = customTagColors[id];
  if (color) return { name: id, color };
  return sampleData.tags[id] || { name: id, color: FALLBACK_TAG_COLOR };
}

export default tagOf;
