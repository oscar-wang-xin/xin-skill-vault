/**
 * Agent 目录清单的合并规则：系统预置 + 用户自定义 + 用户对系统项的改动。
 *
 * 为什么要拆三层：
 * 程序升级时会更新「系统预置」，如果用户改过同一项（改路径、改图标、停用、删掉），
 * 直接覆盖会把用户的配置冲掉。所以：
 *   - 系统预置：随版本更新，不入用户存档
 *   - overrides：只存用户改过的字段（按 id）
 *   - 系统项不可删除（只能停用），旧存档里的 deleted 墓碑一律忽略
 *   - user：用户自己新增的项，独立存放
 */
import type { AgentDir } from "@/lib/types";
import { isDetectedPath } from "@/lib/local-detect";

export type AgentDirKind = "system" | "user";

export interface AgentDirOverride extends Partial<Omit<AgentDir, "id" | "kind">> {
  /** 旧版本用来隐藏系统项，现已不支持删除；读到就忽略 */
  deleted?: boolean;
}

export interface AgentDirState {
  /** 合并后的完整列表：系统项在前，自定义在后 */
  list: AgentDir[];
  /** 用户改过的系统项 id */
  editedIds: string[];
}

export function mergeAgentDirs(
  catalog: AgentDir[],
  user: AgentDir[],
  overrides: Record<string, AgentDirOverride>,
): AgentDirState {
  const list: AgentDir[] = [];
  const editedIds: string[] = [];

  for (const item of catalog) {
    const patch = overrides[item.id];
    if (!patch) {
      list.push({ ...item, kind: "system", detected: item.detected ?? isDetectedPath(item.path) });
      continue;
    }
    const merged: AgentDir = { ...item, ...patch, kind: "system" };
    delete (merged as { deleted?: boolean }).deleted;
    // 改过路径后，旧路径的探测态不再成立，先清除再由后端重探。
    if (typeof patch.path === "string" && patch.path !== item.path) {
      delete merged.detected;
      delete merged.residual;
    }
    merged.detected = merged.detected ?? isDetectedPath(merged.path);

    // 只把真正改变字段的项算作「已改」；只剩 deleted 的旧存档不算
    if (Object.keys(patch).some((key) => key !== "deleted")) editedIds.push(item.id);
    list.push(merged);
  }

  for (const item of user) {
    list.push({ ...item, kind: "user", detected: item.detected ?? isDetectedPath(item.path) });
  }

  return { list, editedIds };
}

/** 旧版本存档（一份扁平列表）→ 三层结构 */
export function splitLegacyAgentDirs(
  legacy: AgentDir[],
  catalog: AgentDir[],
): { user: AgentDir[]; overrides: Record<string, AgentDirOverride> } {
  const byId = new Map(catalog.map((c) => [c.id, c]));
  const user: AgentDir[] = [];
  const overrides: Record<string, AgentDirOverride> = {};

  for (const item of legacy) {
    const preset = byId.get(item.id);
    if (!preset) {
      user.push({ ...item, kind: "user" });
      continue;
    }
    const patch: AgentDirOverride = {};
    for (const key of ["name", "path", "short", "icon", "color", "enabled"] as const) {
      if (item[key] !== undefined && item[key] !== preset[key]) {
        // @ts-expect-error 逐字段比较，类型由 key 联合保证
        patch[key] = item[key];
      }
    }
    if (Object.keys(patch).length) overrides[item.id] = patch;
  }

  return { user, overrides };
}
