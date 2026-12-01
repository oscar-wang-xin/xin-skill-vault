<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "@/components/AppIcon.vue";
import type { MarketItem } from "@/lib/types";

const props = defineProps<{
  item: MarketItem;
  installed: boolean;
  version: string;
  updatable: boolean;
  busy?: boolean;
}>();

const starText = computed(() => {
  const value = props.item.stars || 0;
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, "")}M`;
  if (value >= 1_000) return `${(value / 1_000).toFixed(1).replace(/\.0$/, "")}K`;
  return String(value);
});

const sourceLabel = computed(() => props.item.repo || props.item.source);

const activate = () => {
  if (props.busy) return;
  emit("open");
};

const emit = defineEmits<{
  (e: "install"): void;
  (e: "update"): void;
  (e: "open"): void;
}>();
</script>

<template>
  <div class="mk-row" :class="{ busy, installed }" @click="activate">
    <span class="mk-ico">{{ item.icon }}</span>

    <div class="mk-main">
      <div class="mk-name">
        <span class="mk-title">{{ item.name }}</span>
        <span v-if="item.official" class="mk-official" data-tip="官方">
          <AppIcon name="check" :size="9" />
        </span>
        <span class="mk-source">{{ sourceLabel }}</span>
        <span v-if="version && version !== '—'" class="mk-version">v{{ version }}</span>
      </div>
      <div class="mk-desc" :class="{ wait: !item.desc }">{{ item.desc || "正在获取简介…" }}</div>
    </div>

    <div class="mk-side">
      <div class="mk-stats">
        <span class="mk-installs" data-tip="安装量">
          <AppIcon name="download" :size="11" /> {{ item.installs }}
        </span>
        <span v-if="item.stars" class="mk-stars" data-tip="GitHub Stars（好评数）">★ {{ starText }}</span>
      </div>
      <button
        v-if="!installed"
        class="btn sm primary mk-action"
        type="button"
        data-tip="先安装到技能库（不会直接分发到 Agent）"
        :disabled="busy"
        @click.stop="emit('install')"
      >{{ busy ? "安装中…" : "安装" }}</button>
      <button
        v-else-if="updatable"
        class="btn sm primary mk-action"
        type="button"
        data-tip="更新已安装的技能"
        :disabled="busy"
        @click.stop="emit('update')"
      >{{ busy ? "更新中…" : "更新" }}</button>
      <span v-else class="mk-have" data-tip="已在技能库中">
        <AppIcon name="check" :size="11" /> 已添加
      </span>
    </div>
  </div>
</template>

<style scoped>
.mk-row {
  display: grid;
  grid-template-columns: 38px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 11px 14px;
  border-bottom: 1px solid var(--border-soft);
  cursor: pointer;
  transition: background var(--dur) var(--ease);
}

.mk-row:last-child {
  border-bottom: 0;
}

.mk-row:hover {
  background: var(--panel-2);
}

.mk-row.installed {
  background: color-mix(in oklab, var(--accent) 2.5%, transparent);
}

.mk-row.busy {
  cursor: progress;
}

.mk-ico {
  display: grid;
  width: 38px;
  height: 38px;
  place-items: center;
  border-radius: 10px;
  background: var(--panel-2);
  font-size: 20px;
}

.mk-main {
  min-width: 0;
}

.mk-name {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.mk-title {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
  font-weight: 600;
}

.mk-official {
  display: inline-grid;
  width: 14px;
  height: 14px;
  flex: none;
  place-items: center;
  border-radius: 50%;
  color: var(--accent);
  background: var(--accent-soft);
}

.mk-source {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--text-4);
  font-size: 10.5px;
  font-weight: 400;
}

.mk-version {
  flex: none;
  color: var(--text-4);
  font-size: 10px;
  font-weight: 400;
  font-variant-numeric: tabular-nums;
}

.mk-desc {
  min-height: 0;
  margin-top: 3px;
  overflow: hidden;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.45;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.mk-desc.wait {
  color: var(--text-4);
}

.mk-side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 6px;
  min-width: 122px;
}

.mk-stats {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-4);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.mk-installs,
.mk-stars {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}

.mk-stars {
  color: var(--text-4);
}

.mk-action {
  min-width: 52px;
}

.mk-have {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 24px;
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
}
</style>
