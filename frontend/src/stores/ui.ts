import { defineStore } from "pinia";
import { computed, ref } from "vue";

import sampleData from "@/lib/sample-data";
import type { Skill } from "@/lib/types";

export interface ToastItem {
  id: number;
  text: string;
  tone: "ok" | "warn" | "danger" | "info";
}

export type Density = "compact" | "cozy" | "roomy";
/** 弹窗模式：modal 必须显式关闭，backdrop 允许点空白关闭。 */
export type DialogMode = "modal" | "backdrop";
export type FontSize = 12 | 13 | 14;

export interface DrawerAgentContext {
  id: string;
  name: string;
  path: string;
}

let toastSeq = 0;

const root = document.documentElement;

export const useUiStore = defineStore("ui", () => {
  /* 主题 / 密度默认值；拟态已废弃，固定使用扁平风格 */
  const theme = ref<string>(localStorage.getItem("xsv2-theme") || "mech-gray");
  /**
   * 用户手动选的主题。
   *
   * 「跟随系统」会把生效主题换成 night/mech-gray，这里单独记一份用户的选择，
   * 退出跟随时还原；否则用户选的主题会被系统模式永久覆盖。
   */
  const manualTheme = ref<string>(
    localStorage.getItem("xsv2-theme-manual") || localStorage.getItem("xsv2-theme") || "mech-gray",
  );
  /** 主题来源：manual = 用户选定；system = 跟随系统深浅色。 */
  const themeMode = ref<"manual" | "system">(
    localStorage.getItem("xsv2-theme-mode") === "system" ? "system" : "manual",
  );
  // jsdom（测试环境）没有 matchMedia，拿不到就当作浅色，不影响其它逻辑。
  const darkQuery = typeof window.matchMedia === "function"
    ? window.matchMedia("(prefers-color-scheme: dark)")
    : null;
  const systemDark = ref(darkQuery?.matches ?? false);
  const density = ref<Density>((localStorage.getItem("xsv2-density") as Density) || "cozy");
  const collapsed = ref<boolean>(localStorage.getItem("xsv2-collapsed") === "true");
  const fontSize = ref<FontSize>((Number(localStorage.getItem("xsv2-font-size")) as FontSize) || 13);
  const motion = ref<boolean>(localStorage.getItem("xsv2-motion") !== "off");

  /**
   * 应用主题。
   *
   * manual=false 用于「跟随系统」：只切当前生效的主题，不覆盖用户手动选的那一个；
   * 默认 true，用户点主题卡时同时把手动选择记下来并退出跟随模式。
   */
  const applyTheme = (id: string, opts: { manual?: boolean } = {}) => {
    theme.value = id;
    root.dataset.theme = id;
    if (opts.manual !== false) {
      manualTheme.value = id;
      localStorage.setItem("xsv2-theme", id);
      localStorage.setItem("xsv2-theme-manual", id);
      themeMode.value = "manual";
      localStorage.setItem("xsv2-theme-mode", "manual");
    }
  };

  /** 跟随系统：深色用 night，浅色用 mech-gray；用户手动选的主题另存一份，退出跟随时还原。 */
  const setThemeMode = (mode: "manual" | "system") => {
    themeMode.value = mode;
    localStorage.setItem("xsv2-theme-mode", mode);
    if (mode === "system") {
      applyTheme(systemDark.value ? "night" : "mech-gray", { manual: false });
      return;
    }
    // 退出跟随：回到用户手动选的那个主题（没有被系统分支覆盖过）。
    applyTheme(manualTheme.value || theme.value, { manual: false });
  };
  const applyDensity = (d: Density) => {
    density.value = d;
    root.dataset.density = d;
    localStorage.setItem("xsv2-density", d);
  };
  /**
   * 字号：整体缩放界面（12/13/14 对应 0.92/1/1.08）。
   * 用 transform 而不是 zoom：zoom 会改布局尺寸、把 100dvh 撑出滚动条。
   * 扁平样式层里配了 100%/zoom 的反向宽高，所以视觉填满、布局不溢出。
   */
  const FONT_ZOOM: Record<FontSize, number> = { 12: 0.92, 13: 1, 14: 1.08 };
  const applyFontSize = (size: FontSize) => {
    fontSize.value = size;
    root.style.setProperty("--ui-zoom", String(FONT_ZOOM[size]));
    root.dataset.fontSize = String(size);
    localStorage.setItem("xsv2-font-size", String(size));
  };
  const applyMotion = (on: boolean) => {
    motion.value = on;
    root.dataset.motion = on ? "on" : "off";
    localStorage.setItem("xsv2-motion", on ? "on" : "off");
  };

  /**
   * 弹窗模式（全局）：
   * - modal：点击窗口外空白不关闭，必须先关掉弹窗；
   * - backdrop：点击空白处关闭。
   * 只写 dataset，由 App 的遮罩拦截器统一处理。
   */
  const dialogMode = ref<DialogMode>(localStorage.getItem("xsv2-dialog-mode") === "backdrop" ? "backdrop" : "modal");
  const applyDialogMode = (mode: DialogMode) => {
    dialogMode.value = mode === "backdrop" ? "backdrop" : "modal";
    root.dataset.dialogMode = dialogMode.value;
    localStorage.setItem("xsv2-dialog-mode", dialogMode.value);
  };

  const setCollapsed = (value: boolean) => {
    collapsed.value = value;
    localStorage.setItem("xsv2-collapsed", String(value));
  };

  const toggleCollapsed = () => setCollapsed(!collapsed.value);

  // 初始化不写回 manual：跟随系统时 localStorage 里要保留用户上次手动选的主题。
  if (themeMode.value === "system") {
    applyTheme(systemDark.value ? "night" : "mech-gray", { manual: false });
  } else {
    applyTheme(manualTheme.value, { manual: false });
  }
  // 系统深浅色变化时立刻切；只在跟随模式下生效。
  darkQuery?.addEventListener?.("change", (event: MediaQueryListEvent) => {
    systemDark.value = event.matches;
    if (themeMode.value === "system") {
      applyTheme(event.matches ? "night" : "mech-gray", { manual: false });
    }
  });
  applyDensity(density.value);
  applyFontSize(fontSize.value);
  applyMotion(motion.value);
  root.dataset.neumorph = "off";

  const themes = computed(() => sampleData.themes);

  /* 右侧 Inspector */
  const drawerSkill = ref<Skill | null>(null);
  const drawerQueue = ref<Skill[]>([]);
  const drawerAgent = ref<DrawerAgentContext | null>(null);
  const drawerOpen = computed(() => drawerSkill.value !== null);
  const openSkill = (skill: Skill, queue: Skill[] = [], agent: DrawerAgentContext | null = null) => {
    drawerSkill.value = skill;
    drawerQueue.value = [...queue];
    drawerAgent.value = agent;
  };
  const closeSkill = () => {
    drawerSkill.value = null;
    drawerQueue.value = [];
    drawerAgent.value = null;
  };

  /* 分发弹层 */
  const distributeOpen = ref(false);
  const distributeSkills = ref<Skill[]>([]);
  const openDistribute = (list: Skill[]) => {
    distributeSkills.value = list;
    distributeOpen.value = true;
  };
  const closeDistribute = () => (distributeOpen.value = false);

  /* 命令面板 */
  const paletteOpen = ref(false);

  /* Toast */
  const toasts = ref<ToastItem[]>([]);
  const toast = (text: string, tone: ToastItem["tone"] = "ok") => {
    if (toasts.value.some((item) => item.text === text && item.tone === tone)) return;
    const id = ++toastSeq;
    toasts.value.push({ id, text, tone });
    window.setTimeout(() => {
      toasts.value = toasts.value.filter((t) => t.id !== id);
    }, 2400);
  };

  return {
    theme,
    /** 用户手动选的主题（跟随时也保留，设置页保存配置时写这个值）。 */
    manualTheme,
    themeMode,
    setThemeMode,
    themes,
    applyTheme,
    density,
    applyDensity,
    fontSize,
    applyFontSize,
    motion,
    applyMotion,
    dialogMode,
    applyDialogMode,
    collapsed,
    setCollapsed,
    toggleCollapsed,
    drawerSkill,
    drawerQueue,
    drawerAgent,
    drawerOpen,
    openSkill,
    closeSkill,
    distributeOpen,
    distributeSkills,
    openDistribute,
    closeDistribute,
    paletteOpen,
    toasts,
    toast,
  };
});
