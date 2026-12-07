import type { Finding } from "./types";

/** 扫描结果里的 slug 是后端匹配技能的唯一键，不能再拿展示路径代替。 */
export function findingSlug(finding: Pick<Finding, "slug" | "path" | "name">): string {
  const slug = (finding.slug || "").trim();
  if (slug) return slug;
  const path = (finding.path || "").trim();
  const leaf = path.split(/[\\/]/).filter(Boolean).pop();
  return leaf || finding.name;
}
