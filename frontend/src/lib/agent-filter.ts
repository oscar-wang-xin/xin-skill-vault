/**
 * Agent 目录列表的搜索、筛选、排序（纯函数，方便单测）。
 */
import type { AgentDir } from "@/lib/types";

export type AgentStatusFilter = "all" | "on" | "off";
export type AgentSortKey = "name" | "enabled";
export type SortDir = 1 | -1;

export interface AgentListQuery {
  q: string;
  status: AgentStatusFilter;
  sortKey: AgentSortKey;
  sortDir: SortDir;
}

export const sortAgentDirs = (list: AgentDir[], query: AgentListQuery): AgentDir[] => {
  const needle = query.q.trim().toLowerCase();
  const filtered = list.filter((dir) => {
    if (query.status === "on" && !dir.enabled) return false;
    if (query.status === "off" && dir.enabled) return false;
    if (!needle) return true;
    return `${dir.name} ${dir.path}`.toLowerCase().includes(needle);
  });

  return [...filtered].sort((a, b) => {
    // 按状态排：启用组在前（或按方向反转），组内始终按名称 A→Z
    if (query.sortKey === "enabled") {
      const av = a.enabled ? 1 : 0;
      const bv = b.enabled ? 1 : 0;
      if (av !== bv) return (av - bv) * query.sortDir;
      return a.name.localeCompare(b.name, "zh-Hans-CN");
    }
    return a.name.localeCompare(b.name, "zh-Hans-CN") * query.sortDir;
  });
};
