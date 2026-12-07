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
  favorite?: boolean;
  /** 上游更新的说明，用于 tooltip */
  updateHint?: string;
  /** 本地备注；有内容时悬停整条显示 */
  note?: string;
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
  (e: "favorite"): void;
  (e: "uninstall"): void;
}>();
</script>

<template>
  <article
    class="mk-card"
    :class="{ busy, installed }"
    :data-tip="note ? `备注：${note}` : null"
    :data-tip-wrap="note ? '' : null"
    data-tip-side="left"
    @click="activate"
  >
    <button
      class="mk-fav"
      :class="{ on: favorite }"
      type="button"
      :aria-pressed="!!favorite"
      :data-tip="favorite ? '取消收藏' : '收藏'"
      :aria-label="favorite ? '取消收藏' : '收藏'"
      @click.stop="emit('favorite')"
    >
      <AppIcon name="star" :size="13" />
    </button>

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
          <span v-if="updatable" class="mk-update-tag" :data-tip="updateHint || '上游有新内容'">有新版本</span>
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
        class="btn sm primary mk-action mk-action-update"
        type="button"
        :data-tip="updateHint || '上游有新内容，更新会替换技能库里的副本'"
        :disabled="busy"
        @click.stop="emit('update')"
      >{{ busy ? "更新中…" : "可更新" }}</button>
      <button
        v-else
        class="btn sm primary mk-action mk-action-uninstall"
        type="button"
        data-tip="从技能库卸载（会删除库内副本）"
        :disabled="busy"
        @click.stop="emit('uninstall')"
      >{{ busy ? "卸载中…" : "卸载" }}</button>
    </footer>
  </article>
</template>

<style scoped>
.mk-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  min-height: 108px;
  padding: 9px 9px 7px;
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

/* 收藏星标：固定卡片右上角，未收藏时淡显、悬停变明显 */
.mk-fav {
  position: absolute;
  top: 6px;
  right: 6px;
  display: grid;
  width: 22px;
  height: 22px;
  flex: none;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-4);
  opacity: 0.55;
  cursor: pointer;
  transition: all var(--dur) var(--ease);
}

.mk-card:hover .mk-fav,
.mk-fav:focus-visible {
  opacity: 1;
}

.mk-fav.on {
  opacity: 1;
  color: var(--accent);
}

.mk-fav.on :deep(svg) {
  fill: currentColor;
}

.mk-fav:hover {
  background: var(--panel-2);
  color: var(--text-2);
}

.mk-fav.on:hover {
  color: var(--accent);
}

.mk-top {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  /* 给右上角星标留出位置，标题不会被压住 */
  padding-right: 22px;
}

.mk-ico {
  display: grid;
  width: 30px;
  height: 30px;
  flex: none;
  place-items: center;
  border-radius: 8px;
  background: var(--panel-2);
  font-size: 17px;
}

.mk-who {
  min-width: 0;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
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

/* 有新版提示：浅色描边，不抢「可更新」按钮的注意力 */
/* 有新版：浅绿底 + 深绿字，与「可更新」按钮同一色系 */
.mk-update-tag {
  flex: none;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--success-soft);
  color: var(--success);
  font-size: 9.5px;
  line-height: 15px;
  white-space: nowrap;
}

.mk-desc {
  margin: 0;
  min-height: 2.8em;
  overflow: hidden;
  color: var(--text-3);
  font-size: 11.5px;
  line-height: 1.4;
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
  min-height: 22px;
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

/* 「可更新」用浅绿底深绿字，和深色的「安装」区分开：
   安装是新增动作，更新是维护动作，不该长成同一个按钮。 */
/* 三个按钮同一形态，只靠底色深浅区分状态：
   可更新最深、安装居中、卸载最浅。 */
.btn.mk-action-update,
html[data-neumorph="off"] .btn.mk-action-update {
  background: color-mix(in oklab, var(--accent) 82%, #000);
  border-color: transparent;
  color: var(--accent-fg);
}

.btn.mk-action-update:hover,
html[data-neumorph="off"] .btn.mk-action-update:hover {
  background: color-mix(in oklab, var(--accent) 66%, #000);
}

.btn.mk-action-uninstall,
html[data-neumorph="off"] .btn.mk-action-uninstall {
  background: color-mix(in oklab, var(--accent) 62%, #fff);
  border-color: transparent;
  color: var(--accent-fg);
}

.btn.mk-action-uninstall:hover,
html[data-neumorph="off"] .btn.mk-action-uninstall:hover {
  background: color-mix(in oklab, var(--accent) 48%, #fff);
}
</style>
