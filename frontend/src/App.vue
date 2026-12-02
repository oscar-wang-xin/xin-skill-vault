<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { useRoute, useRouter } from "vue-router";

import { routes } from "@/router";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { checkUpdate, getAppConfig, openPath, resolveClose, saveAppConfig } from "@/services/vault";
import { marketSources } from "@/lib/market-sources";
import { setLocale } from "@/lib/i18n";
import { VAULT_ROOT } from "@/lib/paths";
import { APP_META } from "@/lib/app-meta";
import { onVaultChanged } from "@/lib/vault-events";
import { brandTile } from "@/lib/icons";
import AppIcon from "@/components/AppIcon.vue";
import CommandPalette from "@/components/CommandPalette.vue";
import DistributeModal from "@/components/DistributeModal.vue";
import ToastStack from "@/components/ToastStack.vue";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import PromptDialog from "@/components/PromptDialog.vue";
import AppTooltip from "@/components/AppTooltip.vue";

const route = useRoute();
const router = useRouter();
const ui = useUiStore();
const vault = useVault();
vault.seedSampleData();

// 详情抽屉是全局选中态；切页后必须清掉，否则下一页会继续渲染上一个页面的技能。
watch(
  () => route.fullPath,
  () => {
    if (ui.drawerOpen) ui.closeSkill();
  },
);

const brand = computed(() => brandTile(27));
const closeAskOpen = ref(false);
const rememberClose = ref(false);
const closeBusy = ref(false);
let offCloseRequest = () => {};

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
  const raw = sideDragW + (e.clientX - sideDragX);
  // 小于 150px 直接折叠成图标列；否则保持连续宽度。
  sidebarWidth.value = raw < SIDEBAR_COMPACT ? SIDEBAR_MIN : Math.min(SIDEBAR_MAX, Math.round(raw));
};

const stopSidebarResize = () => {
  if (!sidebarResizing.value) return;
  sidebarResizing.value = false;
  window.removeEventListener("pointermove", onSidebarPointerMove);
  window.removeEventListener("pointerup", stopSidebarResize);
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
    ui.toast("无法保存关闭选择，请在设置中检查后端连接", "warn");
    return;
  }
  closeAskOpen.value = false;
};

/** 侧栏角标一律取真实数据，不写死 */
const counts = computed<Record<string, string>>(() => ({
  library: String(vault.skills.length),
  market: String(marketSources.value.filter((source) => source.enabled).length),
  agent: String(vault.agents.length),
  projects: String(vault.projects.length),
  prompts: String(vault.promptsCount),
}));

interface NavItem {
  path: string;
  title: string;
  icon: string;
  shortcut: string;
  countKey: string;
}

const navGroups = computed(() => {
  const map = new Map<string, NavItem[]>();
  for (const r of routes) {
    const meta = r.meta;
    if (!meta?.title) continue;
    // 兜底路由只负责渲染，不进导航
    if (meta.hidden) continue;
    const key = String(meta.group ?? "");
    const list = map.get(key) ?? [];
    list.push({
      path: r.path,
      title: String(meta.title),
      icon: String(meta.icon ?? "grid"),
      shortcut: String(meta.shortcut ?? ""),
      countKey: String(r.name ?? ""),
    });
    map.set(key, list);
  }
  return [...map.entries()].map(([name, items]) => ({ name, items }));
});

const repoOpen = ref(false);
const themeOpen = ref(false);

const title = computed(() => {
  if (route.path === "/overview") return "总览";
  return String(route.meta?.title ?? "");
});
const org = computed(() => (route.meta?.group === "系统" ? "系统" : "工作区"));

const applyTopTheme = async (id: string) => {
  themeOpen.value = false;
  ui.applyTheme(id);
  const cfg = await getAppConfig();
  if (cfg) await saveAppConfig({ ...cfg, theme: id });
};

const openRepository = async () => {
  const opened = await openPath("skills");
  ui.toast(opened ? "已在资源管理器中打开技能目录" : "无法打开技能目录", opened ? "ok" : "warn");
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

const onKey = (e: KeyboardEvent) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
    e.preventDefault();
    ui.paletteOpen = true;
  }
  if (e.key === "Escape") {
    if (ui.paletteOpen) ui.paletteOpen = false;
    else if (ui.distributeOpen) ui.closeDistribute();
    else if (ui.drawerOpen) ui.closeSkill();
    else themeOpen.value = false;
  }
};

onMounted(() => {
  offCloseRequest = Events.On("app:close-request", () => {
    if (closeAskOpen.value) return;
    closeAskOpen.value = true;
  });
  window.addEventListener("keydown", onKey);
  document.addEventListener("pointerdown", onDocPointerDown);
  void vault.refreshFromBackend();
  void (async () => {
    const cfg = await getAppConfig();
    if (!cfg) return;
    if (cfg.theme) ui.applyTheme(cfg.theme);
    setLocale(cfg.language || "zh");
    vault.setDistributeMode(cfg.distributeMode === "copy" ? "copy" : "link");
    vault.setAgentImportMode(cfg.agentImportMode === "keep" || cfg.agentImportMode === "link" ? cfg.agentImportMode : "ask");
    if (cfg.density === "compact" || cfg.density === "cozy" || cfg.density === "roomy") ui.applyDensity(cfg.density);
    if (cfg.fontSize === 12 || cfg.fontSize === 13 || cfg.fontSize === 14) ui.applyFontSize(cfg.fontSize);
    ui.applyMotion(cfg.motion);
    void vault.refreshPromptCount();
    if (!cfg.autoCheckUpdate || (!cfg.updateRepo && !cfg.updateMirrors?.length && !cfg.updateManifests?.length && !APP_META.releases)) return;
    const info = await checkUpdate();
    if (info?.hasUpdate) ui.toast(`发现新版本 ${info.latest}，可在设置 → 关于查看`, "info");
  })();
});
let unsubscribeVault = () => {};
onMounted(() => {
  unsubscribeVault = onVaultChanged((scope) => { void vault.refreshViewData(scope); });
});
onBeforeUnmount(() => {
  offCloseRequest();
  window.removeEventListener("keydown", onKey);
  document.removeEventListener("pointerdown", onDocPointerDown);
  window.removeEventListener("pointermove", onSidebarPointerMove);
  window.removeEventListener("pointerup", stopSidebarResize);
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
    <aside class="sidebar" aria-label="主导航">
      <div class="sb-head">
        <button class="brand-mark" type="button" title="Xin Skill Vault" @click="go('/overview')" v-html="brand" />
        <div class="sb-title"><b>Xin Skill Vault</b></div>
      </div>

      <div v-for="group in navGroups" :key="group.name" class="sb-section">
        <div class="sb-label">{{ group.name }}</div>
        <button
          v-for="item in group.items"
          :key="item.path"
          class="nav-item"
          :class="{ active: route.path === item.path }"
          type="button"
          :data-tip="item.shortcut ? `${item.title}（${item.shortcut}）` : item.title"
          @click="go(item.path)"
        >
          <AppIcon :name="item.icon" />
          <span>{{ item.title }}</span>
          <span v-if="counts[item.countKey]" class="count">{{ counts[item.countKey] }}</span>
        </button>
      </div>

      <div class="sb-spacer"></div>

      <div class="sb-repo" :class="{ open: repoOpen }">
        <button
          class="sb-repo-head"
          type="button"
          :data-tip="repoOpen ? '收起仓库信息' : '展开仓库信息：路径、技能数、占用'"
          @click="repoOpen = !repoOpen"
        >
          <span class="sb-repo-ico"><AppIcon name="folder" :size="14" /></span>
          <span class="sb-repo-name">本地仓库</span>
          <em class="sb-repo-count">{{ vault.skills.length }}</em>
          <span class="sb-repo-chev"><AppIcon name="chevronDown" :size="12" /></span>
        </button>
        <div v-if="repoOpen" class="sb-repo-body">
          <button class="sb-repo-path mono" type="button" @click="openRepository">
            <AppIcon name="folder" :size="11" /><span>{{ VAULT_ROOT }}</span>
          </button>
          <div class="sb-repo-meta"><span>{{ vault.skills.length }} 个技能</span><span>{{ repoSize }}</span></div>
          <div class="meter-bar"><i class="meter-fill"></i></div>
        </div>
      </div>

      <div class="sb-version">
        <span class="sv-app">v{{ APP_META.version }}</span>
        <span class="sv-latest">本地</span>
      </div>
      <div
        class="sb-resizer"
        data-tip="拖动调整侧栏宽度，双击复位"
        @pointerdown.prevent="startSidebarResize"
        @dblclick="resetSidebarWidth"
      ></div>
    </aside>

    <div class="main">
      <header class="topbar">
        <button
          class="icon-btn top-collapse"
          type="button"
          :data-tip="sideIconOnly ? '展开侧边栏' : '折叠侧边栏'"
          :aria-label="sideIconOnly ? '展开侧边栏' : '折叠侧边栏'"
          @click="toggleSidebar"
        >
          <AppIcon :name="sideIconOnly ? 'chevronRight' : 'chevronLeft'" :size="16" />
        </button>
        <nav class="crumbs" aria-label="当前位置">
          <span class="c-brand">Xin Skill Vault</span>
          <AppIcon name="chevronRight" :size="11" />
          <span class="c-dim">{{ org }}</span>
          <AppIcon name="chevronRight" :size="11" />
          <b>{{ title }}</b>
        </nav>

        <div class="top-actions">
          <div class="theme-wrap">
            <button class="icon-btn" type="button" data-tip="选择主题（6 套预设）" @click="themeOpen = !themeOpen" aria-label="选择主题（6 套预设）">
              <AppIcon name="palette" :size="15" />
            </button>
            <div v-if="themeOpen" class="theme-pop" role="menu">
              <button
                v-for="t in ui.themes"
                :key="t.id"
                class="theme-item"
                :class="{ active: ui.theme === t.id }"
                type="button"
                @click="applyTopTheme(t.id)"
              >
                <span class="theme-swatch" :style="{ background: t.colors[0] }"></span>
                <span>{{ t.name }}</span>
                <span class="theme-check"><AppIcon name="check" :size="12" /></span>
              </button>
            </div>
          </div>

          <button class="icon-btn" type="button" data-tip="通知" @click="ui.toast('暂无系统通知', 'info')" aria-label="通知">
            <AppIcon name="bell" :size="15" />
          </button>
        </div>
      </header>

      <div class="content">
        <div v-if="vault.backendFailed" class="backend-alert" role="alert">
          <AppIcon name="alert" :size="14" />
          <span>后端服务不可用，当前数据可能不是最新；修改不会被保存。</span>
          <button class="btn sm" type="button" :disabled="vault.backendLoading" @click="vault.refreshFromBackend(true)">重试</button>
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
    <ConfirmDialog />
    <PromptDialog />

    <Teleport to="body">
      <div v-if="closeAskOpen" class="overlay close-overlay" @click.self="closeAskOpen = false">
        <div class="modal close-modal" role="dialog" aria-modal="true" aria-label="关闭 Xin Skill Vault">
          <div class="modal-head">
            <div>
              <h3>关闭 Xin Skill Vault</h3>
              <p>关闭主窗口后要最小化到托盘，还是直接退出？</p>
            </div>
          </div>
          <div class="modal-body close-body">
            <label class="close-remember">
              <input v-model="rememberClose" type="checkbox" />
              <span>记住我的选择</span>
            </label>
            <p class="close-hint">之后可以在「设置 → 通用 → 关闭行为」中修改或取消。</p>
          </div>
          <div class="modal-foot">
            <button class="btn" type="button" :disabled="closeBusy" @click="chooseClose('tray')">最小化到托盘</button>
            <div class="grow"></div>
            <button class="btn primary" type="button" :disabled="closeBusy" @click="chooseClose('quit')">直接退出</button>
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

.close-modal { width: 380px; }
.close-body { display: flex; flex-direction: column; gap: 10px; }
.close-remember {
  display: flex; align-items: center; gap: 8px;
  font-size: 12px; color: var(--text-2); cursor: pointer;
}
.close-hint { margin: 0; font-size: 10.5px; line-height: 1.6; color: var(--text-4); }

</style>
