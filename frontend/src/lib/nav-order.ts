/**
 * 侧栏菜单的自定义顺序。
 *
 * 只在同一分组内重排：分组本身有语义（工作区 / 实验 / 系统），
 * 不通过拖拽把设置拖进工作区。顺序按分组 key 存成 path 列表。
 */
import { ref } from "vue";

const STORAGE_KEY = "xsv2-nav-order";

export type NavOrder = Record<string, string[]>;

export function loadNavOrder(): NavOrder {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") return {};
    const out: NavOrder = {};
    for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (Array.isArray(value) && value.every((v) => typeof v === "string")) {
        out[key] = value as string[];
      }
    }
    return out;
  } catch {
    return {};
  }
}

export function saveNavOrder(order: NavOrder): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(order));
  } catch {
    /* localStorage 不可用时只影响下一次启动。 */
  }
}

/** 全局共享的菜单顺序：侧栏与设置页读写同一份。 */
export const navOrder = ref<NavOrder>(loadNavOrder());

/** 应用一份新顺序并落盘。 */
export function setNavOrder(next: NavOrder): void {
  navOrder.value = next;
  saveNavOrder(next);
}

/** 清掉自定义顺序，恢复默认。 */
export function resetNavOrder(): void {
  navOrder.value = {};
  try {
    localStorage.removeItem(STORAGE_KEY);
  } catch {
    /* 忽略 */
  }
}

/**
 * 按保存的顺序重排每个分组。
 * 没记录过的新项按原顺序接在末尾，不会因为加了新页面就消失。
 */
export function applyNavOrder<K extends string, T extends { path: string }>(
  groups: readonly { key: K; items: readonly T[] }[],
  order: NavOrder,
): { key: K; items: T[] }[] {
  return groups.map((group) => {
    const saved = order[group.key];
    if (!saved?.length) return { key: group.key, items: [...group.items] };
    const rank = new Map(saved.map((id, index) => [id, index]));
    const items = [...group.items].sort((a, b) => {
      const ra = rank.get(a.path) ?? Number.MAX_SAFE_INTEGER;
      const rb = rank.get(b.path) ?? Number.MAX_SAFE_INTEGER;
      return ra - rb;
    });
    return { key: group.key, items };
  });
}

/** 把 from 移到 to 的位置，返回新的 path 顺序；任一端不存在时原样返回。 */
export function reorderNav(items: readonly { path: string }[], from: string, to: string): string[] {
  const ids = items.map((item) => item.path);
  const fi = ids.indexOf(from);
  const ti = ids.indexOf(to);
  if (fi < 0 || ti < 0 || fi === ti) return ids;
  const [moved] = ids.splice(fi, 1);
  ids.splice(ti, 0, moved);
  return ids;
}
