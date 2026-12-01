<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { useRouter } from "vue-router";

import { routes } from "@/router";
import { APP_META } from "@/lib/app-meta";
import { pickArchive, serviceErrorText } from "@/services/vault";
import { useVault } from "@/stores/vault";
import { useUiStore } from "@/stores/ui";
import AppIcon from "@/components/AppIcon.vue";

const ui = useUiStore();
const vault = useVault();
const router = useRouter();

const query = ref("");
const cursor = ref(0);
const inputEl = ref<HTMLInputElement | null>(null);

interface Item {
  id: string;
  group: string;
  label: string;
  sub: string;
  icon: string;
  run: () => void;
}

const runImport = async () => {
  const path = await pickArchive();
  if (path === null) {
    ui.toast("浏览器预览无法打开文件选择器", "info");
    return;
  }
  if (!path) return;
  const result = await vault.importArchive(path);
  ui.toast(result ? `已导入 ${result.slug}` : `导入失败：${serviceErrorText("压缩包无效或后端不可用")}`, result ? "ok" : "warn");
};

const runScan = async () => {
  await vault.refreshFromBackend(true);
  const result = await vault.scanAgentDirs();
  if (!result) {
    ui.toast("浏览器预览无法扫描 Agent 目录", "info");
    return;
  }
  ui.toast(`扫描完成：${result.findings?.length ?? 0} 项差异 · ${result.same} 项一致`, "ok");
};

const items = computed<Item[]>(() => {
  const nav: Item[] = routes
    .filter((r) => r.meta?.title)
    .map((r) => ({
      id: `nav-${r.path}`,
      group: "跳转",
      label: String(r.meta!.title),
      sub: r.meta!.shortcut ? String(r.meta!.shortcut) : "",
      icon: String(r.meta!.icon),
      run: () => router.push(r.path),
    }));

  const acts: Item[] = [
    { id: "act-import", group: "动作", label: "导入技能", sub: "I", icon: "upload", run: () => { void runImport(); } },
    { id: "act-scan", group: "动作", label: "扫描 Agent 变化", sub: "S", icon: "scan", run: () => { void runScan(); } },
    { id: "act-dist", group: "动作", label: "分发所选技能", sub: "D", icon: "distribute", run: () => ui.openDistribute(vault.skills.slice(0, 3)) },
  ];

  const skills: Item[] = vault.skills.slice(0, 6).map((s) => ({
    id: `skill-${s.id}`,
    group: "最近技能",
    label: s.name,
    sub: s.group,
    icon: "library",
    run: () => {
      router.push("/library");
      ui.openSkill(s);
    },
  }));

  return [...acts, ...nav, ...skills];
});

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return items.value;
  return items.value.filter((i) => i.label.toLowerCase().includes(q) || i.sub.toLowerCase().includes(q));
});

const groups = computed(() => {
  const map = new Map<string, Item[]>();
  for (const it of filtered.value) {
    const list = map.get(it.group) ?? [];
    list.push(it);
    map.set(it.group, list);
  }
  return [...map.entries()].map(([name, list]) => ({ name, list }));
});

const flat = computed(() => groups.value.flatMap((g) => g.list));

watch(filtered, () => (cursor.value = 0));

watch(
  () => ui.paletteOpen,
  async (open) => {
    if (open) {
      query.value = "";
      cursor.value = 0;
      await nextTick();
      inputEl.value?.focus();
    }
  },
);

const exec = (item: Item) => {
  item.run();
  ui.paletteOpen = false;
};

const indexOf = (item: Item) => flat.value.indexOf(item);

const onKeydown = (e: KeyboardEvent) => {
  if (e.key === "ArrowDown") {
    e.preventDefault();
    cursor.value = (cursor.value + 1) % Math.max(flat.value.length, 1);
  } else if (e.key === "ArrowUp") {
    e.preventDefault();
    cursor.value = (cursor.value - 1 + flat.value.length) % Math.max(flat.value.length, 1);
  } else if (e.key === "Enter") {
    e.preventDefault();
    const item = flat.value[cursor.value];
    if (item) exec(item);
  }
};
</script>

<template>
  <div v-if="ui.paletteOpen" class="overlay" @click.self="ui.paletteOpen = false">
    <div class="palette" role="dialog" aria-label="命令面板">
      <div class="pal-input">
        <AppIcon name="search" :size="16" />
        <input
          ref="inputEl"
          v-model="query"
          placeholder="搜索技能、跳转页面或执行动作…"
          autocomplete="off"
          spellcheck="false"
          @keydown="onKeydown"
        />
        <span class="kbd">ESC</span>
      </div>

      <div class="pal-list">
        <template v-for="g in groups" :key="g.name">
          <div class="pal-group">{{ g.name }}</div>
          <button
            v-for="item in g.list"
            :key="item.id"
            class="pal-item"
            :class="{ active: indexOf(item) === cursor }"
            type="button"
            @mouseenter="cursor = indexOf(item)"
            @click="exec(item)"
          >
            <AppIcon :name="item.icon" :size="14" />
            {{ item.label }}
            <span class="pi-sub">{{ item.sub }}</span>
          </button>
        </template>
        <div v-if="!flat.length" class="pal-group">没有匹配的命令</div>
      </div>

      <div class="pal-foot">
        <span class="pf"><span class="kbd">↑</span><span class="kbd">↓</span> 选择</span>
        <span class="pf"><span class="kbd">↵</span> 执行</span>
        <span class="right">SkillVault v{{ APP_META.version }}</span>
      </div>
    </div>
  </div>
</template>
