<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";
import { useRouter } from "vue-router";

import { t } from "@/i18n";
import { routes } from "@/router";
import { APP_META } from "@/lib/app-meta";
import { buildNavItems } from "@/lib/nav";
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
    ui.toast(t("palette.preview_pick"), "info");
    return;
  }
  if (!path) return;
  const result = await vault.importArchive(path);
  ui.toast(result ? t("palette.imported", { slug: result.slug }) : t("palette.import_failed", { error: serviceErrorText(t("palette.invalid_archive")) }), result ? "ok" : "warn");
};

const runScan = async () => {
  await vault.refreshFromBackend(true);
  const result = await vault.scanAgentDirs();
  if (!result) {
    ui.toast(t("palette.preview_scan"), "info");
    return;
  }
  ui.toast(t("palette.scan_done", { changes: result.findings?.length ?? 0, same: result.same }), "ok");
};

const items = computed<Item[]>(() => {
  const nav: Item[] = buildNavItems(routes).map((item) => ({
    id: `nav-${item.path}`,
    group: t("palette.group_nav"),
    label: t(item.titleKey),
    sub: item.shortcut,
    icon: item.icon,
    run: () => router.push(item.path),
  }));

  const acts: Item[] = [
    { id: "act-import", group: t("palette.group_action"), label: t("palette.import_skill"), sub: "I", icon: "upload", run: () => { void runImport(); } },
    { id: "act-scan", group: t("palette.group_action"), label: t("palette.scan_agents"), sub: "S", icon: "scan", run: () => { void runScan(); } },
  ];

  const skills: Item[] = vault.skills.slice(0, 6).map((s) => ({
    id: `skill-${s.id}`,
    group: t("palette.group_recent"),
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
    <div class="palette" role="dialog" :aria-label="$t('palette.title')">
      <div class="pal-input">
        <AppIcon name="search" :size="16" />
        <input
          ref="inputEl"
          v-model="query"
          :placeholder="$t('palette.placeholder')"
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
        <div v-if="!flat.length" class="pal-group">{{ $t("palette.no_match") }}</div>
      </div>

      <div class="pal-foot">
        <span class="pf"><span class="kbd">↑</span><span class="kbd">↓</span> {{ $t("palette.select") }}</span>
        <span class="pf"><span class="kbd">↵</span> {{ $t("palette.exec") }}</span>
        <span class="right">SkillVault v{{ APP_META.version }}</span>
      </div>
    </div>
  </div>
</template>
