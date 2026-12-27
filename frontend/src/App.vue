<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { useRoute, useRouter } from "vue-router";

import { routes } from "@/router";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { getAppConfig, getStartupAction, openPath, reportModal, resolveClose, saveAppConfig, takePendingOpenSettings } from "@/services/vault";
import { marketSkillCount } from "@/lib/market-count";
import { updatableSkillCount } from "@/lib/updatable-skills";
import { buildNavGroups } from "@/lib/nav";
import { applyNavOrder, navOrder, reorderNav, setNavOrder } from "@/lib/nav-order";
import { t } from "@/i18n";
import { setLocale } from "@/lib/i18n";
import { themeKey } from "@/lib/theme-keys";
import { VAULT_ROOT } from "@/lib/paths";
import { APP_META } from "@/lib/app-meta";
import { createVaultChangeQueue, onVaultChanged } from "@/lib/vault-events";
import { installDialogGuard } from "@/lib/dialog-guard";
import { useFeatureStore } from "@/stores/features";
import { useUpdateStore } from "@/stores/updates";
import { brandTile, rocket } from "@/lib/icons";
import AppIcon from "@/components/AppIcon.vue";
import CommandPalette from "@/components/CommandPalette.vue";
import DistributeModal from "@/components/DistributeModal.vue";
import ToastStack from "@/components/ToastStack.vue";
import ConfirmDialog from "@/components/ConfirmDialog.vue"
import TemplateFillDialog from "@/components/TemplateFillDialog.vue"
import ChoiceDialog from "@/components/ChoiceDialog.vue";
import BatchProgressModal from "@/components/BatchProgressModal.vue";
import PromptDialog from "@/components/PromptDialog.vue";
import AppTooltip from "@/components/AppTooltip.vue";
import UpdateModal from "@/components/UpdateModal.vue";
import HelpModal from "@/components/HelpModal.vue";
import UpdateNotice from "@/components/UpdateNotice.vue";

const route = useRoute();
const router = useRouter();
const ui = useUiStore();
const vault = useVault();
const updates = useUpdateStore();
const features = useFeatureStore();
vault.seedSampleData();

// 详情抽屉是全局选中态；切页后必须清掉，否则下一页会继续渲染上一个页面的技能。
watch(
  () => route.fullPath,
  () => {
    if (ui.drawerOpen) ui.closeSkill();
  },
);

const brand = computed(() => brandTile(27));
const brandMarkEl = ref<HTMLButtonElement | null>(null);
const eggRocketEl = ref<HTMLElement | null>(null);
const eggRocketFlying = ref(false);
const eggExplosion = ref<{
  x: number;
  y: number;
  particles: { dx: number; dy: number; size: number; delay: number; duration: number; color: string }[];
  smoke: { dx: number; dy: number; size: number; delay: number; duration: number }[];
} | null>(null);
let eggExplosionTimer: number | null = null;

const clearEgg = () => {
  if (eggExplosionTimer !== null) {
    window.clearTimeout(eggExplosionTimer);
    eggExplosionTimer = null;
  }
  eggRocketFlying.value = false;
  eggExplosion.value = null;
};

const explodeEgg = (x: number, y: number) => {
  const colors = ["#FFF3B0", "#FFD166", "#FF9E3D", "#F45B12", "#FFE9A8"];
  const particles = Array.from({ length: 28 }, (_, index) => {
    const angle = (Math.PI * 2 * index) / 28 + Math.random() * 0.35;
    const distance = 52 + Math.random() * 126;
    return {
      dx: Math.cos(angle) * distance,
      dy: Math.sin(angle) * distance * 0.72,
      size: 3 + Math.random() * 6,
      delay: Math.random() * 90,
      duration: 480 + Math.random() * 420,
      color: colors[index % colors.length],
    };
  });
  const smoke = Array.from({ length: 11 }, (_, index) => {
    const angle = (Math.PI * 2 * index) / 11 + Math.random() * 0.6;
    const distance = 18 + Math.random() * 62;
    return {
      dx: Math.cos(angle) * distance,
      dy: -24 - Math.random() * 48,
      size: 16 + Math.random() * 34,
      delay: 60 + Math.random() * 180,
      duration: 720 + Math.random() * 500,
    };
  });
  eggExplosion.value = { x, y, particles, smoke };
  eggExplosionTimer = window.setTimeout(() => {
    eggExplosion.value = null;
    eggExplosionTimer = null;
  }, 1300);
};

const launchEgg = async () => {
  if (eggRocketFlying.value || eggExplosion.value || !brandMarkEl.value) return;
  const rect = brandMarkEl.value.getBoundingClientRect();
  const startX = rect.left + rect.width / 2;
  const startY = rect.top + rect.height / 2;
  const marginX = Math.min(64, window.innerWidth * 0.12);
  const marginY = Math.min(64, window.innerHeight * 0.12);
  const endX = marginX + Math.random() * Math.max(1, window.innerWidth - marginX * 2);
  const endY = marginY + Math.random() * Math.max(1, window.innerHeight - marginY * 2);
  const dx = endX - startX;
  const dy = endY - startY;
  const distance = Math.max(1, Math.hypot(dx, dy));
  const normalX = -dy / distance;
  const normalY = dx / distance;
  const bend = (0.14 + Math.random() * 0.16) * distance * (Math.random() < 0.5 ? -1 : 1);
  const c1 = {
    x: startX + dx * 0.28 + normalX * bend,
    y: startY + dy * 0.28 + normalY * bend,
  };
  const c2 = {
    x: startX + dx * 0.72 + normalX * bend * 0.35,
    y: startY + dy * 0.72 + normalY * bend * 0.35,
  };
  const pointAt = (t: number) => {
    const mt = 1 - t;
    return {
      x: mt * mt * mt * startX + 3 * mt * mt * t * c1.x + 3 * mt * t * t * c2.x + t * t * t * endX,
      y: mt * mt * mt * startY + 3 * mt * mt * t * c1.y + 3 * mt * t * t * c2.y + t * t * t * endY,
    };
  };
  const angleAt = (t: number) => {
    const current = pointAt(t);
    const next = pointAt(Math.min(1, t + 0.01));
    return (Math.atan2(next.y - current.y, next.x - current.x) * 180) / Math.PI + 90;
  };
  const size = 32;
  const frames = Array.from({ length: 29 }, (_, index) => {
    const t = index / 28;
    const point = pointAt(t);
    const angle = angleAt(t);
    const scale = 0.55 + Math.min(t / 0.72, 1) * 0.45 + Math.max(0, (t - 0.72) / 0.28) * 1.0;
    return {
      offset: t,
      opacity: index === 0 ? 0.35 : 1,
      transform: `translate3d(${point.x - size / 2}px, ${point.y - size / 2}px, 0) rotate(${angle}deg) scale(${scale.toFixed(3)})`,
    };
  });
  eggRocketFlying.value = true;
  await nextTick();
  const node = eggRocketEl.value;
  if (!node) {
    eggRocketFlying.value = false;
    return;
  }
  node.style.transform = frames[0].transform;
  const animation = node.animate(frames, {
    duration: 1100,
    easing: "cubic-bezier(.18,.7,.22,1)",
    fill: "forwards",
  });
  await animation.finished.catch(() => undefined);
  eggRocketFlying.value = false;
  // 先让火箭从页面移除，再在落点爆炸，避免爆炸盖住火箭。
  await nextTick();
  explodeEgg(endX, endY);
};

const launchEggAndGo = () => {
  void launchEgg();
  go("/overview");
};

const closeAskOpen = ref(false);
const rememberClose = ref(false);
const closeBusy = ref(false);
let offCloseRequest = () => {};
let offOpenSettings = () => {};
let offCloseModal = () => {};

/* ---------- 侧栏宽度 ---------- */
const SIDEBAR_WIDTH_KEY = "xsv2-sidebar-w";
const SIDEBAR_MIN = 60;
const SIDEBAR_MAX = 420;
const SIDEBAR_COMPACT = 150;
const readSidebarWidth = () => {
  const saved = Number(localStorage.getItem(SIDEBAR_WIDTH_KEY));
  if (!Number.isFinite(saved) || saved < SIDEBAR_MIN) return 228;
  return saved < SIDEBAR_COMPACT ? SIDEBAR_MIN : Math.min(SIDEBAR_MAX, Math.round(saved));
};
const sidebarWidth = ref(readSidebarWidth());
const lastExpandedWidth = ref(sidebarWidth.value >= SIDEBAR_COMPACT ? sidebarWidth.value : 228);
const sidebarResizing = ref(false);
const sideCompact = computed(() => !ui.collapsed && sidebarWidth.value < SIDEBAR_COMPACT);
const sideIconOnly = computed(() => ui.collapsed || sideCompact.value);
let sideDragX = 0;
let sideDragW = 0;

const saveSidebarWidth = () => {
  localStorage.setItem(SIDEBAR_WIDTH_KEY, String(sidebarWidth.value));
  if (sidebarWidth.value >= SIDEBAR_COMPACT) lastExpandedWidth.value = sidebarWidth.value;
};

const onSidebarPointerMove = (e: PointerEvent) => {
  if (!sidebarResizing.value) return;
  applySidebarWidth(sideDragW + (e.clientX - sideDragX));
};

/** 小于 SIDEBAR_COMPACT 直接折叠成图标列；否则保持连续宽度。 */
const applySidebarWidth = (raw: number) => {
  sidebarWidth.value = raw < SIDEBAR_COMPACT ? SIDEBAR_MIN : Math.min(SIDEBAR_MAX, Math.round(raw));
};

/** 分隔条的键盘操作：方向键 ±16px（Shift ±48），Home/End 到两端。 */
const onSidebarResizerKey = (e: KeyboardEvent) => {
  if (ui.collapsed) return;
  const step = e.shiftKey ? 48 : 16;
  if (e.key === "ArrowLeft" || e.key === "ArrowDown") applySidebarWidth(sidebarWidth.value - step);
  else if (e.key === "ArrowRight" || e.key === "ArrowUp") applySidebarWidth(sidebarWidth.value + step);
  else if (e.key === "Home") applySidebarWidth(SIDEBAR_MIN);
  else if (e.key === "End") applySidebarWidth(SIDEBAR_MAX);
  else return;
  e.preventDefault();
  saveSidebarWidth();
};

const stopSidebarResize = () => {
  if (!sidebarResizing.value) return;
  sidebarResizing.value = false;
  window.removeEventListener("pointermove", onSidebarPointerMove);
  window.removeEventListener("pointerup", stopSidebarResize);
  // 触屏/触控笔被系统抢走指针时只会来 pointercancel，不处理就会一直卡在拖拽态。
  window.removeEventListener("pointercancel", stopSidebarResize);
  saveSidebarWidth();
};

const startSidebarResize = (e: PointerEvent) => {
  if (ui.collapsed) return;
  e.preventDefault();
  sidebarResizing.value = true;
  sideDragX = e.clientX;
  sideDragW = sidebarWidth.value;
  window.addEventListener("pointermove", onSidebarPointerMove);
  window.addEventListener("pointerup", stopSidebarResize);
  window.addEventListener("pointercancel", stopSidebarResize);
};

const resetSidebarWidth = () => {
  sidebarWidth.value = 228;
  lastExpandedWidth.value = 228;
  saveSidebarWidth();
};

const toggleSidebar = () => {
  if (sideIconOnly.value) {
    ui.setCollapsed(false);
    sidebarWidth.value = Math.max(SIDEBAR_COMPACT, lastExpandedWidth.value);
    return;
  }
  lastExpandedWidth.value = sidebarWidth.value;
  ui.setCollapsed(true);
};

const chooseClose = async (action: "tray" | "quit") => {
  if (closeBusy.value) return;
  closeBusy.value = true;
  const ok = await resolveClose(action, rememberClose.value);
  closeBusy.value = false;
  if (!ok) {
    ui.toast(t("app.close_save_failed"), "warn");
    return;
  }
  closeAskOpen.value = false;
};

/** 侧栏角标一律取真实数据，不写死 */
const counts = computed<Record<string, string>>(() => ({
  library: String(vault.skills.length),
  market: String(marketSkillCount.value),
  agent: String(vault.agents.length),
  projects: String(vault.projects.length),
  prompts: String(vault.promptsCount),
}));

const rawNavGroups = computed(() => buildNavGroups(routes));
const navGroups = computed(() => applyNavOrder(rawNavGroups.value, navOrder.value));

// 侧栏菜单：同组内拖拽重排，顺序存 localStorage。
const draggingNav = ref<{ group: string; path: string } | null>(null);

function onNavDragStart(event: DragEvent, group: string, path: string) {
  draggingNav.value = { group, path };
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", path);
  }
}

function onNavDragOver(event: DragEvent, group: string, path: string) {
  const d = draggingNav.value;
  if (!d || d.group !== group || d.path === path) return;
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
}

function onNavDrop(event: DragEvent, group: string, path: string) {
  event.preventDefault();
  const d = draggingNav.value;
  draggingNav.value = null;
  if (!d || d.group !== group || d.path === path) return;
  const target = navGroups.value.find((g) => g.key === group);
  if (!target) return;
  const ids = reorderNav(target.items, d.path, path);
  setNavOrder({ ...navOrder.value, [group]: ids });
}

function onNavDragEnd() {
  draggingNav.value = null;
}

const repoOpen = ref(false);
const themeOpen = ref(false);
const helpOpen = ref(false);

const title = computed(() => {
  if (route.path === "/overview") return t("app.nav_overview");
  const key = route.meta?.titleKey;
  return key ? t(key) : "";
});
const org = computed(() => (route.meta?.groupKey ? t(route.meta.groupKey) : ""));

const applyTopTheme = async (id: string) => {
  themeOpen.value = false;
  ui.applyTheme(id);
  const cfg = await getAppConfig();
  if (cfg) await saveAppConfig({ ...cfg, theme: id });
};

const openRepository = async () => {
  const opened = await openPath("skills");
  ui.toast(opened ? t("app.open_skills_ok") : t("app.open_skills_failed"), opened ? "ok" : "warn");
};

/** 仓库体积按后端返回的技能大小累加，未知大小按 0 处理。 */
const repoSize = computed(() => {
  const bytes = vault.skills.reduce((sum, skill) => {
    const match = /([\d.]+)\s*(B|KB|MB|GB)/i.exec(skill.size || "");
    if (!match) return sum;
    const n = Number.parseFloat(match[1]);
    const unit = match[2].toUpperCase();
    const base = unit === "GB" ? 1024 ** 3 : unit === "MB" ? 1024 ** 2 : unit === "KB" ? 1024 : 1;
    return sum + (Number.isFinite(n) ? n * base : 0);
  }, 0);
  return bytes >= 1024 ** 2 ? `${(bytes / 1024 ** 2).toFixed(1)} MB` : `${Math.round(bytes / 1024)} KB`;
});

const go = (path: string) => {
  themeOpen.value = false;
  router.push(path);
};

const onDocPointerDown = (e: PointerEvent) => {
  const target = e.target as Element | null;
  if (!target?.closest(".theme-wrap")) themeOpen.value = false;
};

/**
 * 导航快捷键：路由 meta 里写着「G O」「G L」这类两段式组合，
 * 这里是它唯一的实现——sidebar 的 tooltip 直接读同一份 meta，
 * 两边不会出现「提示了但按不动」的不一致。
 */
const navShortcuts = computed(() => {
  const map = new Map<string, string>();
  for (const r of routes) {
    const shortcut = String(r.meta?.shortcut ?? "").trim().toLowerCase();
    if (shortcut.startsWith("g ") && shortcut.length === 3) {
      map.set(shortcut.slice(2), r.path);
    }
  }
  return map;
});

/** 「G」按下后等待第二键的时间窗；超时或按键不匹配就作废。 */
const NAV_SEQ_WINDOW = 1200;
let navSeqAt = 0;

/** 输入框里打字时不触发，否则输入 g 再按 o 会跳页。 */
const isTypingTarget = (target: EventTarget | null): boolean => {
  const el = target as HTMLElement | null;
  if (!el) return false;
  const tag = el.tagName;
  return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable;
};

const onKey = (e: KeyboardEvent) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    ui.paletteOpen = true;
    return;
  }
  if (e.key === "Escape") {
    if (ui.paletteOpen) ui.paletteOpen = false;
    else if (ui.distributeOpen) ui.closeDistribute();
    else if (ui.drawerOpen) ui.closeSkill();
    else themeOpen.value = false;
    return;
  }

  // 有弹窗或正在输入时，导航快捷键让位
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  if (isTypingTarget(e.target) || ui.paletteOpen || ui.drawerOpen || ui.distributeOpen) return;

  const key = e.key.toLowerCase();
  if (key === "g") {
    navSeqAt = Date.now();
    return;
  }
  // 第二键必须紧跟在 G 之后；超时或按了无关键都作废整个序列
  if (!navSeqAt || Date.now() - navSeqAt > NAV_SEQ_WINDOW) {
    navSeqAt = 0;
    return;
  }
  const path = navShortcuts.value.get(key);
  navSeqAt = 0;
  if (!path) return;

  e.preventDefault();
  if (route.path !== path) void router.push(path);
};

/**
 * 判断当前是否有弹窗挡在界面最前面。
 *
 * 弹窗状态分散在各自组件里，逐个接线容易漏，这里直接看 DOM：
 * 只要存在可见的遮罩或抽屉，就认为有弹窗。上报给后端后，
 * 用户误点窗口的 × 只会关掉弹窗，而不是退出整个程序。
 */
const MODAL_SELECTORS = ".overlay, .cmp-backdrop, .prompt-drawer, .inspector, .tip-zoom";
const hasOpenModal = (): boolean => !!document.querySelector(MODAL_SELECTORS);

let modalReportTimer = 0;
let lastModalState = false;
const reportModalState = () => {
  const open = hasOpenModal();
  if (open === lastModalState) return;
  lastModalState = open;
  void reportModal(open);
};

/** 弹窗遮罩本身不在 .view 里，用 MutationObserver 盯 body 的增删即可。 */
const modalObserver = new MutationObserver(() => {
  // 合并同一轮 DOM 变更，避免连续多次上报
  window.clearTimeout(modalReportTimer);
  modalReportTimer = window.setTimeout(reportModalState, 30);
});

let removeDialogGuard = () => {};
onMounted(() => {
  updates.init();
  removeDialogGuard = installDialogGuard();
  offCloseRequest = Events.On("app:close-request", () => {
    if (closeAskOpen.value) return;
    closeAskOpen.value = true;
  });
  // 托盘「配置」：打开主窗口并进入设置页的「浮动栏」分区
  offOpenSettings = Events.On("app:open-settings", () => {
    void router.push({ path: "/settings", query: { section: "helper" } });
  });
  // 浮窗托盘「配置」拉起主程序（--settings）：首屏直接进「设置 → 浮动栏」
  void getStartupAction().then((act) => {
    if (act === "settings") void router.push({ path: "/settings", query: { section: "helper" } });
  });
  // 事件快速路径没赶上（前端还没注册监听时就发了 app:open-settings）→ 这里兜底
  void takePendingOpenSettings().then((pending) => {
    if (pending) void router.push({ path: "/settings", query: { section: "helper" } });
  });
  // 窗口 × 在有弹窗时的行为：先关弹窗，不退出程序
  offCloseModal = Events.On("app:close-modal", () => {
    if (ui.paletteOpen) ui.paletteOpen = false;
    else if (ui.distributeOpen) ui.closeDistribute();
    else if (ui.drawerOpen) ui.closeSkill();
    else {
      // 剩余弹窗（明细窗、预览图等）用 Esc 的默认处理
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    }
    // 状态可能同步变化，立刻重算一次
    window.clearTimeout(modalReportTimer);
    modalReportTimer = window.setTimeout(reportModalState, 30);
  });
  modalObserver.observe(document.body, { childList: true, subtree: true });
  reportModalState();
  window.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onDocPointerDown);
  void vault.refreshFromBackend();
  void (async () => {
    const cfg = await getAppConfig();
    if (!cfg) return;
    features.apply(cfg);
    // 只同步后端记录的主题：跟随系统时主题由系统决定，
    // 这里若按「手动选择」处理，会在每次启动把用户的跟随开关关掉。
    if (cfg.theme && ui.themeMode === "manual") ui.applyTheme(cfg.theme, { manual: false });
    setLocale(cfg.language || "zh");
    vault.setDistributeMode(cfg.distributeMode === "copy" ? "copy" : "link");
    vault.setAgentImportMode(cfg.agentImportMode === "keep" || cfg.agentImportMode === "link" ? cfg.agentImportMode : "ask");
    if (cfg.density === "compact" || cfg.density === "cozy" || cfg.density === "roomy") ui.applyDensity(cfg.density);
    if (cfg.fontSize === 12 || cfg.fontSize === 13 || cfg.fontSize === 14) ui.applyFontSize(cfg.fontSize);
    ui.applyMotion(cfg.motion);
    ui.applyDialogMode(cfg.dialogMode === "backdrop" ? "backdrop" : "modal");
    void vault.refreshPromptCount();
    if (!cfg.autoCheckUpdate || (!cfg.updateRepo && !cfg.updateMirrors?.length && !cfg.updateManifests?.length && !APP_META.releases)) return;
    void updates.check();
  })();
});
let unsubscribeVault = () => {};
/** 变更事件先过一层合并窗口：批量操作连发上百个事件也只刷新一次。 */
const vaultChangeQueue = createVaultChangeQueue((scope) => { void vault.refreshViewData(scope); });
onMounted(() => {
  unsubscribeVault = onVaultChanged((scope) => vaultChangeQueue.push(scope));
});
onBeforeUnmount(() => {
  offCloseRequest();
  offOpenSettings();
  offCloseModal();
  window.clearTimeout(modalReportTimer);
  modalObserver.disconnect();
  window.removeEventListener("keydown", onKey);
  document.removeEventListener("pointerdown", onDocPointerDown);
  window.removeEventListener("pointermove", onSidebarPointerMove);
  window.removeEventListener("pointerup", stopSidebarResize);
  window.removeEventListener("pointercancel", stopSidebarResize);
  clearEgg();
  removeDialogGuard();
  updates.dispose();
  vaultChangeQueue.cancel();
  unsubscribeVault();
});
</script>

<template>
  <div
    class="app"
    :class="{ resizing: sidebarResizing }"
    :data-collapsed="String(ui.collapsed)"
    :data-side-compact="String(sideCompact)"
    :style="{ '--sb-custom': `${sidebarWidth}px` }"
  >
    <aside class="sidebar" :aria-label="$t('app.main_nav')">
      <div class="sb-head">
        <button ref="brandMarkEl" class="brand-mark" type="button" title="Xin Skill Vault" @click="launchEggAndGo" v-html="brand" />
        <div class="sb-title"><b>Xin Skill Vault</b></div>
      </div>

      <div v-for="group in navGroups" :key="group.key" class="sb-section">
        <div class="sb-label">{{ $t(group.key) }}</div>
        <button
          v-for="item in group.items"
          :key="item.path"
          class="nav-item"
          :class="{ active: route.path === item.path, dragging: draggingNav?.path === item.path }"
          type="button"
          draggable="true"
          :data-tip="item.shortcut ? $t('app.nav_tip', { title: $t(item.titleKey), shortcut: item.shortcut }) : $t(item.titleKey)"
          @click="go(item.path)"
          @dragstart="onNavDragStart($event, group.key, item.path)"
          @dragover="onNavDragOver($event, group.key, item.path)"
          @drop="onNavDrop($event, group.key, item.path)"
          @dragend="onNavDragEnd"
        >
          <AppIcon :name="item.icon" />
          <span>{{ $t(item.titleKey) }}</span>
          <span v-if="counts[item.countKey]" class="count">{{ counts[item.countKey] }}</span>
          <span
            v-if="item.countKey === 'library' && updatableSkillCount"
            class="dot-badge"
            :data-tip="$t('app.updatable_skills_tip', { count: updatableSkillCount })"
          >{{ updatableSkillCount }}</span>
        </button>
      </div>

      <div class="sb-spacer"></div>

      <div class="sb-repo" :class="{ open: repoOpen }">
        <button
          class="sb-repo-head"
          type="button"
          :data-tip="repoOpen ? $t('app.repo_toggle_open') : $t('app.repo_toggle_closed')"
          @click="repoOpen = !repoOpen"
        >
          <span class="sb-repo-ico"><AppIcon name="folder" :size="14" /></span>
          <span class="sb-repo-name">{{ $t("app.local_vault") }}</span>
          <em class="sb-repo-count">{{ vault.skills.length }}</em>
          <span class="sb-repo-chev"><AppIcon name="chevronDown" :size="12" /></span>
        </button>
        <div v-if="repoOpen" class="sb-repo-body">
          <button class="sb-repo-path mono" type="button" @click="openRepository">
            <AppIcon name="folder" :size="11" /><span>{{ VAULT_ROOT }}</span>
          </button>
          <div class="sb-repo-meta"><span>{{ $t("app.skill_count", { count: vault.skills.length }) }}</span><span>{{ repoSize }}</span></div>
          <div class="meter-bar"><i class="meter-fill"></i></div>
        </div>
      </div>

      <div class="sb-version">
        <button
          class="sv-app"
          type="button"
          :disabled="updates.busy"
          :data-tip="$t('app.check_update_tip')"
          :aria-label="$t('app.check_update_tip')"
          @click="updates.openModal()"
        >v{{ APP_META.version }}</button>
        <span class="sv-latest">{{ $t("app.local") }}</span>
      </div>
      <div
        class="sb-resizer"
        role="separator"
        aria-orientation="vertical"
        tabindex="0"
        :aria-label="$t('app.resize_sidebar')"
        aria-valuemin="60"
        aria-valuemax="420"
        :aria-valuenow="sidebarWidth"
        :data-tip="$t('app.resize_sidebar')"
        @pointerdown.prevent="startSidebarResize"
        @keydown="onSidebarResizerKey"
        @dblclick="resetSidebarWidth"
      ></div>
    </aside>

    <div class="main">
      <header class="topbar">
        <button
          class="icon-btn top-collapse"
          type="button"
          :data-tip="sideIconOnly ? $t('app.expand_sidebar') : $t('app.collapse_sidebar')"
          :aria-label="sideIconOnly ? $t('app.expand_sidebar') : $t('app.collapse_sidebar')"
          @click="toggleSidebar"
        >
          <AppIcon :name="sideIconOnly ? 'chevronRight' : 'chevronLeft'" :size="16" />
        </button>
        <nav class="crumbs" :aria-label="$t('app.current_location')">
          <span class="c-brand">Xin Skill Vault</span>
          <AppIcon name="chevronRight" :size="11" />
          <span class="c-dim">{{ org }}</span>
          <AppIcon name="chevronRight" :size="11" />
          <b>{{ title }}</b>
        </nav>

        <div class="top-actions">
          <div class="theme-wrap">
            <button class="icon-btn" type="button" :data-tip="$t('app.choose_theme')" @click="themeOpen = !themeOpen" :aria-label="$t('app.choose_theme')">
              <AppIcon name="palette" :size="15" />
            </button>
            <div v-if="themeOpen" class="theme-pop" role="menu">
              <button
                v-for="theme in ui.themes"
                :key="theme.id"
                class="theme-item"
                :class="{ active: ui.theme === theme.id }"
                type="button"
                @click="applyTopTheme(theme.id)"
              >
                <span class="theme-swatch" :style="{ background: theme.colors[0] }"></span>
                <span>{{ $t(themeKey(theme.id)) }}</span>
                <span class="theme-check"><AppIcon name="check" :size="12" /></span>
              </button>
            </div>
          </div>

          <button class="icon-btn" type="button" :data-tip="$t('app.notifications')" @click="ui.toast($t('app.no_notifications'), 'info')" :aria-label="$t('app.notifications')">
            <AppIcon name="bell" :size="15" />
          </button>
          <button class="icon-btn" type="button" :data-tip="$t('help.title')" @click="helpOpen = true" :aria-label="$t('help.title')">
            <AppIcon name="help" :size="15" />
          </button>
        </div>
      </header>

      <div class="content">
        <div v-if="vault.backendFailed" class="backend-alert" role="alert">
          <AppIcon name="alert" :size="14" />
          <span>{{ $t("app.backend_unavailable") }}</span>
          <button class="btn sm" type="button" :disabled="vault.backendLoading" @click="vault.refreshFromBackend(true)">{{ $t("app.retry") }}</button>
        </div>
        <RouterView v-slot="{ Component }">
          <component :is="Component" />
        </RouterView>
      </div>
    </div>

    <CommandPalette />
    <AppTooltip />
    <DistributeModal />
    <ToastStack />
    <UpdateNotice />
    <UpdateModal />
    <HelpModal :open="helpOpen" @close="helpOpen = false" />
    <ConfirmDialog />
    <ChoiceDialog />
    <BatchProgressModal />
    <PromptDialog />
    <TemplateFillDialog />

    <Teleport to="body">
      <div v-if="eggRocketFlying" ref="eggRocketEl" class="egg-rocket" aria-hidden="true" v-html="rocket"></div>
      <div
        v-if="eggExplosion"
        class="egg-explosion"
        :style="{ left: `${eggExplosion.x}px`, top: `${eggExplosion.y}px` }"
        aria-hidden="true"
      >
        <span class="egg-flash"></span>
        <span class="egg-ring"></span>
        <span
          v-for="(p, i) in eggExplosion.particles"
          :key="`p-${i}`"
          class="egg-particle"
          :style="{
            '--dx': `${p.dx}px`,
            '--dy': `${p.dy}px`,
            '--size': `${p.size}px`,
            '--delay': `${p.delay}ms`,
            '--duration': `${p.duration}ms`,
            '--color': p.color,
          }"
        ></span>
        <span
          v-for="(s, i) in eggExplosion.smoke"
          :key="`s-${i}`"
          class="egg-smoke"
          :style="{
            '--dx': `${s.dx}px`,
            '--dy': `${s.dy}px`,
            '--size': `${s.size}px`,
            '--delay': `${s.delay}ms`,
            '--duration': `${s.duration}ms`,
          }"
        ></span>
      </div>
    </Teleport>

    <Teleport to="body">
      <div v-if="closeAskOpen" class="overlay close-overlay" @click.self="closeAskOpen = false">
        <div class="modal close-modal" role="dialog" aria-modal="true" :aria-label="$t('app.close_title')">
          <div class="modal-head">
            <div>
              <h3>{{ $t("app.close_title") }}</h3>
              <p>{{ $t("app.close_question") }}</p>
            </div>
          </div>
          <div class="modal-body close-body">
            <label class="close-remember">
              <input v-model="rememberClose" type="checkbox" />
              <span>{{ $t("app.remember_choice") }}</span>
            </label>
            <p class="close-hint">{{ $t("app.close_hint") }}</p>
          </div>
          <div class="modal-foot">
            <button class="btn" type="button" :disabled="closeBusy" @click="chooseClose('tray')">{{ $t("app.minimize_to_tray") }}</button>
            <div class="grow"></div>
            <button class="btn primary" type="button" :disabled="closeBusy" @click="chooseClose('quit')">{{ $t("app.quit") }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.backend-alert {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 20px 0;
  padding: 8px 10px;
  border: 1px solid color-mix(in oklab, var(--danger) 28%, var(--border));
  border-radius: 7px;
  background: color-mix(in oklab, var(--danger) 7%, var(--panel));
  color: var(--text-2);
  font-size: 11.5px;
}
.backend-alert span { flex: 1; min-width: 0; }
/* 一行面包屑：品牌 › 分区 › 页面 */
.crumbs {
  margin-right: auto;
  white-space: nowrap;
  overflow: hidden;
}

.crumbs .c-brand {
  color: var(--text-2);
}

.crumbs b {
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
}

.meter-fill {
  width: 21%;
}

/* 左上角 logo 彩蛋：火箭、火焰拖尾与爆炸 */
.egg-rocket {
  position: fixed;
  top: 0;
  left: 0;
  z-index: 600;
  width: 32px;
  height: 32px;
  pointer-events: none;
  transform-origin: center;
  will-change: transform;
  filter: drop-shadow(0 0 7px rgba(255, 130, 35, 0.7));
}

.egg-rocket :deep(svg) {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.egg-rocket::after {
  content: "";
  position: absolute;
  top: 72%;
  left: 50%;
  z-index: -1;
  width: 11px;
  height: 42px;
  border-radius: 50% 50% 55% 55%;
  background: radial-gradient(ellipse at 50% 0%, #fff7c7 0%, #ffd166 24%, #ff9a35 54%, #f15a0b 78%, transparent 82%);
  filter: blur(1.5px);
  transform: translateX(-50%);
  transform-origin: top center;
  animation: egg-flame 110ms ease-in-out infinite alternate;
}

.egg-explosion {
  position: fixed;
  z-index: 601;
  width: 0;
  height: 0;
  pointer-events: none;
}

.egg-flash,
.egg-ring,
.egg-particle,
.egg-smoke {
  position: absolute;
  left: 0;
  top: 0;
  pointer-events: none;
}

.egg-flash {
  width: 150px;
  height: 150px;
  margin: -75px;
  border-radius: 50%;
  background: radial-gradient(circle, #fffde8 0%, #ffd166 24%, #ff8f2d 48%, rgba(241, 90, 11, 0) 72%);
  animation: egg-flash 520ms ease-out forwards;
}

.egg-ring {
  width: 250px;
  height: 250px;
  margin: -125px;
  border: 5px solid rgba(255, 166, 62, 0.8);
  border-radius: 50%;
  animation: egg-ring 700ms ease-out forwards;
}

.egg-particle {
  width: var(--size);
  height: var(--size);
  margin: calc(var(--size) / -2);
  border-radius: 50%;
  background: var(--color);
  box-shadow: 0 0 8px var(--color);
  animation: egg-particle var(--duration) ease-out var(--delay) forwards;
}

.egg-smoke {
  width: var(--size);
  height: var(--size);
  margin: calc(var(--size) / -2);
  border-radius: 50%;
  background: radial-gradient(circle, rgba(44, 46, 50, 0.88) 0%, rgba(72, 74, 78, 0.55) 48%, rgba(20, 21, 23, 0) 72%);
  filter: blur(2.5px);
  animation: egg-smoke var(--duration) ease-out var(--delay) forwards;
}

@keyframes egg-flame {
  from {
    opacity: 0.72;
    transform: translateX(-50%) scaleX(0.82) scaleY(0.78);
  }
  to {
    opacity: 1;
    transform: translateX(-50%) scaleX(1.08) scaleY(1.12);
  }
}

@keyframes egg-flash {
  0% {
    opacity: 0.95;
    transform: scale(0.25);
  }
  100% {
    opacity: 0;
    transform: scale(1.45);
  }
}

@keyframes egg-ring {
  0% {
    opacity: 0.95;
    transform: scale(0.18);
  }
  100% {
    opacity: 0;
    transform: scale(1.2);
  }
}

@keyframes egg-particle {
  0% {
    opacity: 1;
    transform: translate(-50%, -50%) scale(1);
  }
  100% {
    opacity: 0;
    transform: translate(calc(-50% + var(--dx)), calc(-50% + var(--dy))) scale(0.25);
  }
}

@keyframes egg-smoke {
  0% {
    opacity: 0;
    transform: translate(-50%, -50%) scale(0.35);
  }
  18% {
    opacity: 0.8;
  }
  100% {
    opacity: 0;
    transform: translate(calc(-50% + var(--dx)), calc(-50% + var(--dy))) scale(1.8);
  }
}

.close-modal { width: 380px; }
.close-body { display: flex; flex-direction: column; gap: 10px; }
.close-remember {
  display: flex; align-items: center; gap: 8px;
  font-size: 12px; color: var(--text-2); cursor: pointer;
}
.close-hint { margin: 0; font-size: 10.5px; line-height: 1.6; color: var(--text-4); }

</style>
