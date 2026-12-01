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
  <article class="mk-card" :class="{ busy, installed }" @click="activate">
    <header class="mk-top">
      <span class="mk-ico">{{ item.icon }}</span>
      <div class="mk-who">
        <div class="mk-name">
          <span class="mk-title">{{ item.name }}</span>
          <span v-if="item.official" class="mk-official" data-tip="官方">
            <AppIcon name="check" :size="9" />
          </span>
        </div>
        <div class="mk-meta">
          <span class="mk-source">{{ sourceLabel }}</span>
          <span v-if="version && version !== '—'" class="mk-version">v{{ version }}</span>
        </div>
      </div>
    </header>

    <p class="mk-desc" :class="{ wait: !item.desc }">{{ item.desc || "正在获取简介…" }}</p>

    <footer class="mk-foot">
      <span class="mk-installs" data-tip="安装量">
        <AppIcon name="download" :size="11" /> {{ item.installs }}
      </span>
      <span v-if="item.stars" class="mk-stars" data-tip="GitHub Stars（好评数）">★ {{ starText }}</span>
      <span class="grow"></span>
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
    </footer>
  </article>
</template>

<style scoped>
.mk-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 9px;
  min-width: 0;
  min-height: 168px;
  padding: 12px 12px 10px;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 12px;
  background: var(--panel);
  box-shadow: 0 1px 1px color-mix(in oklab, #000 3%, transparent);
  cursor: pointer;
  transition:
    transform var(--dur) var(--ease),
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease);
  animation: mk-in 0.24s var(--ease) backwards;
}

@keyframes mk-in {
  from { opacity: 0; transform: translateY(4px); }
  to { opacity: 1; transform: translateY(0); }
}

.mk-card:hover {
  transform: translateY(-1px);
  border-color: color-mix(in oklab, var(--text) 22%, var(--border));
  box-shadow: 0 8px 20px -10px rgba(16, 18, 22, 0.22);
}

.mk-card.busy {
  cursor: progress;
}

.mk-top {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.mk-ico {
  display: grid;
  width: 38px;
  height: 38px;
  flex: none;
  place-items: center;
  border-radius: 10px;
  background: var(--panel-2);
  font-size: 20px;
}

.mk-who {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.mk-name {
  display: flex;
  align-items: center;
  gap: 5px;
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

.mk-meta {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--text-4);
  font-size: 10.5px;
}

.mk-source {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mk-version {
  flex: none;
  font-variant-numeric: tabular-nums;
}

.mk-desc {
  margin: 0;
  min-height: 2.9em;
  overflow: hidden;
  color: var(--text-3);
  font-size: 12px;
  line-height: 1.45;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.mk-desc.wait {
  color: var(--text-4);
}

.mk-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 26px;
  margin-top: auto;
}

.mk-installs,
.mk-stars {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--text-4);
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.mk-stars {
  color: var(--text-4);
}

.grow {
  flex: 1;
}

.mk-action {
  flex: none;
}

.mk-have {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--text-4);
  font-size: 10.5px;
  white-space: nowrap;
}
</style>
