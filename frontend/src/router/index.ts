import { createRouter, createWebHashHistory } from "vue-router";

import OverviewView from "@/views/OverviewView.vue";


declare module "vue-router" {
  interface RouteMeta {
    title: string;
    icon: string;
    group: string;
    shortcut?: string;
  }
}

/** 路由与导航元数据：title / icon / group 驱动侧栏。 */
export const routes = [
  { path: "/", redirect: "/overview" },
  {
    path: "/overview",
    name: "overview",
    component: OverviewView,
    meta: { title: "总览", icon: "overview", group: "工作区", shortcut: "G O" },
  },
  {
    path: "/library",
    name: "library",
    component: () => import("@/views/LibraryView.vue"),
    meta: { title: "技能库", icon: "library", group: "工作区", shortcut: "G L" },
  },
  {
    path: "/agent",
    name: "agent",
    component: () => import("@/views/AgentsView.vue"),
    meta: { title: "Agent", icon: "distribute", group: "工作区", shortcut: "G D" },
  },
  {
    path: "/market",
    name: "market",
    component: () => import("@/views/MarketView.vue"),
    meta: { title: "资源", icon: "market", group: "工作区", shortcut: "G M" },
  },
  {
    path: "/projects",
    name: "projects",
    component: () => import("@/views/ProjectsView.vue"),
    meta: { title: "项目", icon: "groups", group: "工作区", shortcut: "G J" },
  },
  {
    path: "/prompts",
    name: "prompts",
    component: () => import("@/views/PromptsView.vue"),
    meta: { title: "提示词", icon: "sparkles", group: "工作区", shortcut: "G P" },
  },
  {
    path: "/settings",
    name: "settings",
    component: () => import("@/views/SettingsView.vue"),
    meta: { title: "设置", icon: "settings", group: "系统", shortcut: "G S" },
  },
  {
    path: "/trash",
    name: "trash",
    component: () => import("@/views/TrashView.vue"),
    meta: { title: "回收站", icon: "trash", group: "系统", shortcut: "G T" },
  },
  // 兜底：手误或旧深链不该白屏
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "页面不存在", icon: "compass", group: "系统", hidden: true },
  },
];

const router = createRouter({
  history: createWebHashHistory(),
  routes,
});

export default router;
