/**
 * 本机常见 Agent 目录：既是「扫描本机」的默认清单，也是设置页里可编辑的初始值。
 *
 * 桌面端由 Go 服务读取文件系统并返回检测结果；当前前端保留一份开发用清单，
 * 已经存在的（按 id 或路径判断）不会重复加入。
 */
import type { Agent, AgentDir } from "@/lib/types";
import { AGENT_CATALOG } from "@/lib/agent-catalog";
import { isDetectedPath } from "@/lib/local-detect";

/** 新建 Agent 时轮换使用的颜色 */
export const AGENT_COLORS = [
  "#111827",
  "#0E9F74",
  "#2563EB",
  "#7C3AED",
  "#DB2777",
  "#B45309",
  "#0EA5E9",
  "#475569",
];

/** 内置预置：来自 agent-catalog，设置页可以改、可以删，删了不会自动回来 */
export const PRESET_AGENT_DIRS: AgentDir[] = AGENT_CATALOG.map((d) => ({ ...d }));

/** 从名字推导两个字母的缩写 */
export const shortOf = (name: string) =>
  name.replace(/[^A-Za-z0-9]/g, "").slice(0, 2).toUpperCase() || name.slice(0, 1).toUpperCase() || "AG";

/** 扫描结果：配置里启用、且还没被纳管的那些 */
export function findNewAgents(
  existing: Agent[],
  dirs: AgentDir[],
  probe: (path: string) => boolean = isDetectedPath,
): Agent[] {
  return dirs
    .filter((d) => d.enabled && probe(d.path) && d.name.trim() && d.path.trim())
    .filter((d) => !existing.some((a) => a.id === d.id || a.path === d.path))
    .map((d, i) => ({
      id: d.id,
      name: d.name,
      short: d.short || shortOf(d.name),
      icon: d.icon,
      color: d.color || AGENT_COLORS[i % AGENT_COLORS.length],
      path: d.path,
      detected: true,
      writable: true,
      count: 0,
      mode: "symlink",
    }));
}
