<script setup lang="ts">
import { computed } from "vue";
import AppIcon from "@/components/AppIcon.vue";
import type { MarketItem } from "@/lib/types";

const props = defineProps<{
  item: MarketItem;
  /** 技能库里已有同 slug 的条目（不管来源）：不再显示「安装」，改为「卸载」。 */
  inVault?: boolean;
  version: string;
  updatable: boolean;
  busy?: boolean;
  /** 已排入更新队列，等待前一条完成 */
  queued?: boolean;
  favorite?: boolean;
  /** 上游更新的说明，用于 tooltip */
  updateHint?: string;
  /** 本地备注；有内容时悬停整条显示 */
  note?: string;
}>();

// 宏放在最前：setup 里先读 emit 再声明，打包后可能变成 TDZ 报错。
const emit = defineEmits<{
  (e: "install"): void;
  (e: "update"): void;
  (e: "open"): void;
  (e: "favorite"): void;
  (e: "uninstall"): void;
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
</script>

<template>
  <div
    class="mk-row"
    :class="{ busy, queued, installed: inVault }"
    :data-tip="note ? $t('market.note_tip', { note }) : null"
    :data-tip-wrap="note ? '' : null"
    data-tip-side="left"
    @click="activate"
  >
    <span class="mk-ico">{{ item.icon }}</span>

    <div class="mk-main">
      <div class="mk-name">
        <span class="mk-title">{{ item.name }}</span>
        <button
          class="mk-fav"
          :class="{ on: favorite }"
          type="button"
          :aria-pressed="!!favorite"
          :data-tip="favorite ? $t('market.unfavorite') : $t('market.favorite')"
          :aria-label="favorite ? $t('market.unfavorite') : $t('market.favorite')"
          @click.stop="emit('favorite')"
        >
          <AppIcon name="star" :size="11" />
        </button>
        <span v-if="item.official" class="mk-official" :data-tip="$t('market.official')">
          <AppIcon name="check" :size="9" />
        </span>
      </div>
      <div class="mk-sub">
        <span class="mk-source">{{ sourceLabel }}</span>
        <span v-if="version && version !== '—'" class="mk-version">v{{ version }}</span>
        <span v-if="updatable" class="mk-update-tag" :data-tip="updateHint || $t('market.upstream_new')">{{ $t("market.new_version_available") }}</span>
      </div>
      <div class="mk-desc" :class="{ wait: !item.desc }">{{ item.desc || $t("market.fetching_desc") }}</div>
    </div>

    <div class="mk-side">
      <div class="mk-stats">
        <span class="mk-installs" :data-tip="$t('market.installation_volume')">
          <AppIcon name="download" :size="11" /> {{ item.installs }}
        </span>
        <span v-if="item.stars" class="mk-stars" :data-tip="$t('market.github_stars_positive_reviews')">★ {{ starText }}</span>
      </div>
      <button
        v-if="!inVault"
        class="btn sm primary mk-action"
        type="button"
        :data-tip="$t('market.install_into_the_skill_library_first_will_not_be_distributed_dir')"
        :disabled="busy"
        @click.stop="emit('install')"
      >{{ busy ? $t("market.installing") : $t("market.install") }}</button>
      <button
        v-else-if="updatable"
        class="btn sm primary mk-action mk-action-update"
        type="button"
        :data-tip="queued ? $t('market.update_queued_label') : updateHint || $t('market.upstream_new_replace')"
        :disabled="busy || queued"
        @click.stop="emit('update')"
      >{{ busy ? $t("market.updating") : queued ? $t("market.update_queued_label") : $t("market.updatable") }}</button>
      <button
        v-else
        class="btn sm primary mk-action mk-action-uninstall"
        type="button"
        :data-tip="$t('market.uninstall_from_the_vault_deletes_the_vault_copy')"
        :disabled="busy"
        @click.stop="emit('uninstall')"
      >{{ busy ? $t("market.uninstalling") : $t("market.uninstall") }}</button>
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

/* 收藏星标：紧跟标题之后，未收藏时淡显、悬停才明显 */
.mk-fav {
  display: inline-grid;
  width: 16px;
  height: 16px;
  flex: none;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--text-4);
  opacity: 0.55;
  cursor: pointer;
  transition: all var(--dur) var(--ease);
}

.mk-row:hover .mk-fav,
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

/* 库名与版本另起一行，排在标题下方 */
.mk-sub {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin-top: 1px;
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

/* 有新版提示：淡底小标签，和卡片的形态保持一致 */
/* 有新版：浅绿底 + 深绿字，与「可更新」按钮同一色系 */
.mk-update-tag {
  flex: none;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--success-soft);
  color: var(--success);
  font-size: 9.5px;
  line-height: 14px;
  white-space: nowrap;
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

/* 与卡片一致：更新是维护动作，用浅绿区分于「安装」 */
.btn.mk-action-update,
html[data-neumorph="off"] .btn.mk-action-update {
  background: color-mix(in oklab, var(--success) 12%, var(--panel));
  border-color: color-mix(in oklab, var(--success) 30%, transparent);
  color: var(--success);
  box-shadow: none;
}

.btn.mk-action-update:hover,
html[data-neumorph="off"] .btn.mk-action-update:hover {
  background: color-mix(in oklab, var(--success) 20%, var(--panel));
  border-color: color-mix(in oklab, var(--success) 44%, transparent);
}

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
