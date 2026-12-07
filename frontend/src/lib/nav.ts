/**
 * 侧栏与命令面板共用的导航模型。
 *
 * 导航只认 `titleKey` / `groupKey`；中文 `title` 是可选兜底，
 * 不能再拿它当「是否进入导航」的判据，否则去掉兜底字段后菜单会整块消失。
 */
import type { RouteRecordRaw } from "vue-router";

import type { MessageKey } from "@/i18n";

export interface NavItem {
  path: string;
  titleKey: MessageKey;
  groupKey: MessageKey;
  icon: string;
  shortcut: string;
  countKey: string;
}

export interface NavGroup {
  key: MessageKey;
  items: NavItem[];
}

export function buildNavItems(routes: readonly RouteRecordRaw[]): NavItem[] {
  const items: NavItem[] = [];
  for (const route of routes) {
    const meta = route.meta;
    if (!meta?.titleKey || meta.hidden) continue;
    items.push({
      path: route.path,
      titleKey: meta.titleKey,
      groupKey: (meta.groupKey ?? "app.group_workspace") as MessageKey,
      icon: String(meta.icon ?? "grid"),
      shortcut: String(meta.shortcut ?? ""),
      countKey: String(route.name ?? ""),
    });
  }
  return items;
}

export function buildNavGroups(routes: readonly RouteRecordRaw[]): NavGroup[] {
  const map = new Map<MessageKey, NavItem[]>();
  for (const item of buildNavItems(routes)) {
    const list = map.get(item.groupKey) ?? [];
    list.push(item);
    map.set(item.groupKey, list);
  }
  return [...map.entries()].map(([key, items]) => ({ key, items }));
}