import type { Skill } from "@/lib/types";
import type { RecommendSkillDTO } from "@/services/vault";

/**
 * 推荐条目是否已在技能库中。
 * 后端会先按标题/名称匹配；这里兜底用 slug 比对，返回命中的技能 ID。
 */
export function installedSkillIdFrom(skills: Skill[], item: RecommendSkillDTO): string {
  const wanted = [item.name, item.title]
    .map((value) => (value || "").trim().toLowerCase())
    .filter(Boolean);
  if (!wanted.length) return item.installedId || "";
  const hit = skills.find(
    (skill) => wanted.includes(skill.slug.toLowerCase()) || wanted.includes(skill.name.toLowerCase()),
  );
  return hit?.id || item.installedId || "";
}
