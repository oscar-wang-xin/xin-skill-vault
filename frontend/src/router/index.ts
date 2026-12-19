import { createRouter, createWebHashHistory, type RouteRecordRaw } from "vue-router";

import type { MessageKey } from "@/i18n";

import OverviewView from "@/views/OverviewView.vue";


declare module "vue-router" {
  interface RouteMeta {
    titleKey: MessageKey;
    icon: string;
    groupKey: MessageKey;
    shortcut?: string;
    hidden?: boolean;
  }
}

/** 路由与导航元数据：titleKey / icon / groupKey 驱动侧栏。 */
export const routes: RouteRecordRaw[] = [
  { path: "/", redirect: "/overview" },
  {
    path: "/overview",
    name: "overview",
    component: OverviewView,
    meta: { titleKey: "app.nav_overview", icon: "overview", groupKey: "app.group_workspace", shortcut: "G O" },
  },
  {
    path: "/library",
    name: "library",
    component: () => import("@/views/LibraryView.vue"),
    meta: { titleKey: "app.nav_library", icon: "library", groupKey: "app.group_workspace", shortcut: "G L" },
  },
  {
    path: "/agent",
    name: "agent",
    component: () => import("@/views/AgentsView.vue"),
    meta: { titleKey: "app.nav_agent", icon: "distribute", groupKey: "app.group_workspace", shortcut: "G D" },
  },
  {
    path: "/market",
    name: "market",
    component: () => import("@/views/MarketView.vue"),
    meta: { titleKey: "app.nav_market", icon: "market", groupKey: "app.group_workspace", shortcut: "G M" },
  },
  {
    path: "/projects",
    name: "projects",
    component: () => import("@/views/ProjectsView.vue"),
    meta: { titleKey: "app.nav_projects", icon: "groups", groupKey: "app.group_workspace", shortcut: "G J" },
  },
  {
    path: "/prompts",
    name: "prompts",
    component: () => import("@/views/PromptsView.vue"),
    meta: { titleKey: "app.nav_prompts", icon: "sparkles", groupKey: "app.group_workspace", shortcut: "G P" },
  },
  {
    path: "/sessions",
    name: "sessions",
    component: () => import("@/views/SessionsView.vue"),
    meta: { titleKey: "app.nav_sessions", icon: "sessions", groupKey: "app.group_lab", shortcut: "G C" },
  },
  {
    path: "/prompt-lab",
    name: "prompt-lab",
    component: () => import("@/views/PromptLabView.vue"),
    meta: { titleKey: "app.nav_promptlab", icon: "sparkles", groupKey: "app.group_lab", shortcut: "G R" },
  },
  {
    path: "/settings",
    name: "settings",
    component: () => import("@/views/SettingsView.vue"),
    meta: { titleKey: "app.nav_settings", icon: "settings", groupKey: "app.group_system", shortcut: "G S" },
  },
  {
    path: "/trash",
    name: "trash",
    component: () => import("@/views/TrashView.vue"),
    meta: { titleKey: "app.nav_trash", icon: "trash", groupKey: "app.group_system", shortcut: "G T" },
  },
  // 兜底：手误或旧深链不该白屏
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { titleKey: "app.nav_not_found", icon: "compass", groupKey: "app.group_system", hidden: true },
  },
];

const router = createRouter({
  history: createWebHashHistory(),
  routes,
});

export default router;
