<script setup lang="ts">
/**
 * 分发弹层：Agent / 项目 / 目录 三个目标来源，链接或复制。
 * 选择 Agent / 项目 / 目录，确认后以链接或复制方式写回仓库。
 */
import { computed, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";
import { withBatchProgress } from "@/lib/batch-progress";

import { useFocusTrap } from "@/composables/useFocusTrap";

import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import { pickDirectory, serviceErrorText } from "@/services/vault";
import AppIcon from "@/components/AppIcon.vue";
import AgentGlyph from "@/components/AgentGlyph.vue";

const previewMode = import.meta.env.DEV;
const ui = useUiStore();
const vault = useVault();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(
  computed(() => ui.distributeOpen),
  modalEl,
);

type Tab = "agent" | "project" | "dir";
const tab = ref<Tab>("agent");
const mode = ref<"link" | "copy">("link");
const picked = ref<string[]>([]);
const dirPath = ref("");


const skills = computed<Skill[]>(() => ui.distributeSkills || []);
const agents = computed(() =>
  vault.agentDirs
    .filter((a) => a.detected && a.enabled)
    .map((a) => ({
      id: a.id,
      name: a.name,
      icon: a.icon || "",
      short: a.short || a.name.slice(0, 2),
      color: a.color || "#475569",
      path: a.path,
    })),
);
const projects = computed(() => vault.projects);

watch(
  () => ui.distributeOpen,
  (open) => {
    if (open) {
      tab.value = "agent";
      mode.value = vault.distributeMode;
      picked.value = [];
      dirPath.value = "";
    }
  },
);

const toggle = (id: string) => {
  picked.value = picked.value.includes(id) ? picked.value.filter((x) => x !== id) : [...picked.value, id];
};

const modeLabel = computed(() => (mode.value === "link" ? "链接" : "复制"));

/** 当前 Agent 页签是否全选；只统计已启用且探测到的 Agent。 */
const allAgentsPicked = computed(
  () => agents.value.length > 0 && agents.value.every((a) => picked.value.includes(a.id)),
);

const toggleAllAgents = () => {
  const ids = agents.value.map((a) => a.id);
  if (allAgentsPicked.value) {
    picked.value = picked.value.filter((id) => !ids.includes(id));
    return;
  }
  picked.value = [...new Set([...picked.value, ...ids])];
};

/** 只分发已经入库的技能：市场里没安装的不能直接分发 */
const inVaultSkills = computed(() =>
  skills.value.filter((s) => s.enabled && vault.skills.some((v) => v.id === s.id || v.slug === s.slug)),
);

/** 某个 Agent 目录里已经有多少个本次要分发的技能 */
const distributedCount = (agentId: string) =>
  skills.value.filter((s) => (s.agents || []).includes(agentId)).length;

const pickDir = async () => {
  const selected = await pickDirectory();
  if (selected === null) {
    ui.toast(previewMode ? "浏览器预览无法打开系统目录选择器" : `无法打开目录选择器：${serviceErrorText("请检查目录权限")}`, previewMode ? "info" : "warn");
    return;
  }
  if (selected) dirPath.value = selected;
};

const confirm = async () => {
  if (tab.value === "dir") {
    if (!dirPath.value.trim()) {
      ui.toast("先选择要分发到的目录", "warn");
      return;
    }
    if (!inVaultSkills.value.length) {
      ui.toast("没有可分发技能：请先入库并启用", "warn");
      return;
    }
    const result = await withBatchProgress(
      "分发技能到目录",
      () =>
        vault.distributeToDir(
          inVaultSkills.value.map((s) => s.id),
          dirPath.value,
          mode.value,
        ),
      inVaultSkills.value.length,
      "正在写入目标目录…",
    );
    if (!result) {
      ui.toast(`目录分发失败：${serviceErrorText("后端不可用或目录不合法")}`, "warn");
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(`目录分发完成 ${result.distributed} 个，失败 ${errors.length} 个：${errors[0]?.message ?? "未知错误"}`, "warn");
    } else {
      ui.toast(`已把 ${result.distributed} 个技能以「${modeLabel.value}」写入 ${dirPath.value}`, "ok");
    }
    ui.closeDistribute();
    return;
  }
  if (!picked.value.length) {
    ui.toast("请先选择至少一个目标", "warn");
    return;
  }
  if (!inVaultSkills.value.length) {
    ui.toast("没有可分发技能：请先入库并启用", "warn");
    return;
  }

  const ids = inVaultSkills.value.map((s) => s.id);
  if (tab.value === "agent") {
    const existingPairs = inVaultSkills.value.reduce(
      (count, skill) => count + picked.value.filter((agentId) => (skill.agents || []).includes(agentId)).length,
      0,
    );
    let overwrite = false;
    if (existingPairs > 0) {
      const ok = await confirmAction(
        `本次有 ${existingPairs} 个「技能 × Agent」已经分发过。\n\n` +
          "覆盖/更新会用技能库当前内容重新写入目标；选择“取消”则不进行本次分发。",
        { title: "覆盖已分发技能", confirmText: "覆盖/更新" },
      );
      if (!ok) return;
      overwrite = true;
    }
    const result = await withBatchProgress(
      "分发技能到 Agent",
      () => vault.distributeToAgents(ids, picked.value, mode.value, overwrite),
      ids.length * picked.value.length,
      "正在写入 Agent 目录…",
    );
    if (!result) {
      if (!previewMode) {
        ui.toast(`分发失败：${serviceErrorText("无法写入 Agent 目录")}`, "warn");
        return;
      }
      // 浏览器预览没有文件系统，只更新界面状态。
      vault.distribute(ids, picked.value, "agent");
      ui.toast(`已记录 ${ids.length} 个技能的分发状态（预览模式）`, "info");
      ui.closeDistribute();
      return;
    }
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(`已分发 ${result.distributed} 个，${errors.length} 个失败：${errors[0]?.message ?? "未知错误"}`, "warn");
    } else {
      ui.toast(
        `已把 ${result.distributed} 个技能以「${modeLabel.value}」写入 ${picked.value.length} 个 Agent 目录` +
          (result.skipped ? `，${result.skipped} 个已存在` : "") +
          (result.fallback ? `，${result.fallback} 个链接失败已复制` : ""),
        "ok",
      );
    }
    ui.closeDistribute();
    return;
  }

  if (tab.value === "project") {
    const result = await withBatchProgress(
      "分发技能到项目",
      () => vault.distributeToProjects(picked.value, ids, mode.value),
      ids.length * picked.value.length,
      "正在写入项目目录…",
    );
    const errors = result.errors ?? [];
    if (errors.length) {
      ui.toast(`项目分发完成 ${result.distributed} 个，失败 ${errors.length} 个：${errors[0]?.message ?? "未知错误"}`, "warn");
    } else {
      ui.toast(`已把 ${ids.length} 个技能写入 ${picked.value.length} 个项目`, "ok");
    }
    ui.closeDistribute();
    return;
  }
};
</script>

<template>
  <div v-if="ui.distributeOpen" class="overlay" @click.self="ui.closeDistribute()">
    <div ref="modalEl" class="modal" role="dialog" aria-modal="true" aria-label="分发技能" tabindex="-1">
      <div class="modal-head">
        <div>
          <h3>分发到</h3>
          <p class="muted dm-sub">
            已选 {{ skills.length }} 个技能 · 选择目标后确认分发模式
          </p>
        </div>
        <button class="icon-btn sm" type="button" aria-label="关闭分发" @click="ui.closeDistribute()"><AppIcon name="x" :size="15" /></button>
      </div>

      <div class="modal-body">
        <div class="seg dm-tabs">
          <button :class="{ active: tab === 'agent' }" type="button" @click="tab = 'agent'; picked = []">Agent</button>
          <button :class="{ active: tab === 'project' }" type="button" @click="tab = 'project'; picked = []">项目</button>
          <button :class="{ active: tab === 'dir' }" type="button" data-tip="分发到任意本地目录" @click="tab = 'dir'; picked = []">目录</button>
        </div>

        <div v-if="tab === 'agent'" class="target-list">
          <div class="target-head">
            <span class="muted">已选 {{ picked.length }} / {{ agents.length }}</span>
            <button
              v-if="agents.length"
              class="btn sm target-all"
              type="button"
              :data-tip="allAgentsPicked ? '取消当前列表里的全部 Agent' : '选中当前列表里全部已启用的 Agent'"
              @click="toggleAllAgents"
            >
              {{ allAgentsPicked ? "取消全选" : "全选" }}
            </button>
          </div>
          <button
            v-for="a in agents"
            :key="a.id"
            class="target-row"
            :class="{ on: picked.includes(a.id) }"
            type="button"
            @click="toggle(a.id)"
          >
            <span class="checkbox" :class="{ on: picked.includes(a.id) }"><AppIcon v-if="picked.includes(a.id)" name="check" :size="10" /></span>
            <AgentGlyph :icon="a.icon" :short="a.short" :color="a.color" :size="20" />
            <span class="tr-main">
              <b>{{ a.name }}</b>
              <span class="mono">{{ a.path }}</span>
            </span>
            <span class="muted dm-count">已分发 {{ distributedCount(a.id) }}/{{ skills.length }}</span>
          </button>
        </div>

        <div v-else-if="tab === 'project'" class="target-list">
          <button
            v-for="p in projects"
            :key="p.id"
            class="target-row"
            :class="{ on: picked.includes(p.id) }"
            type="button"
            @click="toggle(p.id)"
          >
            <span class="checkbox" :class="{ on: picked.includes(p.id) }"><AppIcon v-if="picked.includes(p.id)" name="check" :size="10" /></span>
            <span class="tr-main">
              <b>{{ p.name }}</b>
              <span class="mono">{{ p.path }}</span>
            </span>
          </button>
        </div>

        <div v-else class="dir-pane">
          <p class="muted dm-dir-note">选择一个目录，技能会以当前模式写入该目录下的同名技能文件夹。</p>
          <div class="dir-pick-row">
            <input v-model="dirPath" class="input mono" placeholder="选择目录或手动输入路径" />
            <button class="btn sm" type="button" data-tip="打开系统目录选择器" @click="pickDir">
              <AppIcon name="folder" :size="13" /> 选择
            </button>
          </div>
        </div>

        <div class="mode-row">
          <button
            class="mode-card"
            :class="{ on: mode === 'link' }"
            type="button"
            data-tip="链接不复制文件：Junction 不能跨盘符；跨盘符请在设置中改用 Symlink（需要系统授权）"
            @click="mode = 'link'"
          >
            <AppIcon name="link" :size="15" />
            <b>链接（推荐）</b>
            <span>{{ vault.linkMode === "symlink" ? "Symlink" : "Junction" }} 指向仓库，改一处立即生效</span>
          </button>
          <button
            class="mode-card"
            :class="{ on: mode === 'copy' }"
            type="button"
            data-tip="复制不会跨盘符或权限限制，但之后更新技能需要重新分发"
            @click="mode = 'copy'"
          >
            <AppIcon name="copy" :size="15" />
            <b>复制</b>
            <span>独立副本，目标与仓库解耦</span>
          </button>
        </div>

        <p class="dm-link-note" data-tip="Junction 只能在同一个盘符内创建；跨盘符请到设置 → 分发策略切换为 Symlink，Windows 会要求开发者模式或管理员授权">
          Junction 不能跨盘符；跨盘符请在设置中切换为 Symlink（需要系统授权）。
        </p>
      </div>

      <div class="modal-foot">
        <span class="muted dm-picked">已选 {{ picked.length }} 个目标 · {{ modeLabel }}</span>
        <div class="rowflex">
          <button class="btn" type="button" @click="ui.closeDistribute()">取消</button>
          <button
            class="btn primary"
            type="button"
            :disabled="!inVaultSkills.length"
            :title="inVaultSkills.length ? '确认分发' : '没有可分发技能：请先入库并启用'"
            @click="confirm"
          >
            <AppIcon name="distribute" :size="14" /> 确认分发 {{ inVaultSkills.length }} 个技能
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* ── 头部副标题与页签 ────────────────────────────────── */
.dm-sub {
  font-size: 11.5px;
  margin-top: 3px;
}

.target-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  padding: 0 2px;
}

.target-all {
  flex: none;
}

.dm-link-note {
  margin-top: 8px;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.5;
}

.dm-tabs {
  margin-bottom: 12px;
}

/* ── 目标行 / 目录提示 / 底栏计数 ────────────────────── */
.dm-count {
  font-size: 10.5px;
}

.dm-dir-note {
  font-size: 11px;
  margin-top: 8px;
}

.dm-picked {
  font-size: 11px;
}

.target-list {
  display: grid;
  gap: 6px;
  max-height: 300px;
  overflow: auto;
}
.target-row {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
  text-align: left;
}
.target-row.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.tr-main {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.tr-main b {
  font-size: 12px;
  font-weight: 560;
}
.tr-main .mono {
  font-size: 10.5px;
  color: var(--text-3);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mode-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
  margin-top: 12px;
}
.mode-card {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: flex-start;
  padding: 10px 11px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel-2);
  text-align: left;
}
.mode-card.on {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.mode-card b {
  font-size: 12px;
}
.mode-card span {
  font-size: 10.5px;
  color: var(--text-3);
}
.dir-pane {
  padding: 14px;
  border: 1px dashed var(--border);
  border-radius: var(--radius);
}
.dir-pick-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.dir-pick-row .input {
  flex: 1;
  min-width: 0;
}
</style>
