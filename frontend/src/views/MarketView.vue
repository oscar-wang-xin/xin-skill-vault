<script setup lang="ts">
/**
 * 资源页：市场与推荐两个页签。
 *
 * 这里只负责切换。市场面板持有来源、筛选、安装与详情弹窗；推荐面板
 * 读取远程精选清单。两边都用 KeepAlive 缓存，切回来时筛选、滚动位置
 * 和已加载的列表都还在，不会重新拉一遍。
 */
import { ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import MarketPanel from "@/components/market/MarketPanel.vue";
import MarketRecommend from "@/components/market/MarketRecommend.vue";
import { useTablistKeys } from "@/composables/useTablistKeys";
import { useFeatureStore } from "@/stores/features";

/** 资源页的两个顶级页签：市场（来源列表）与推荐（远程清单）。 */
type ResourceTab = "market" | "recommend";
const resourceTab = ref<ResourceTab>("market");
const features = useFeatureStore();
const { onTablistKeydown } = useTablistKeys();

// 设置里关闭推荐后，正在推荐页也回到市场，避免留下一个不可见页签的内容。
watch(
  () => features.disableRecommend,
  (disabled) => {
    if (disabled && resourceTab.value === "recommend") resourceTab.value = "market";
  },
  { immediate: true },
);
</script>

<template>
  <div class="view">
    <!-- 资源页顶级分类：市场 / 推荐，固定在页面最顶部 -->
    <div class="res-tabbar">
      <div class="res-tabs" role="tablist" :aria-label="$t('market.resource_categories')" @keydown="onTablistKeydown">
        <button
          class="res-tab"
          :class="{ active: resourceTab === 'market' }"
          type="button"
          role="tab"
          :aria-selected="resourceTab === 'market'" :tabindex="resourceTab === 'market' ? 0 : -1"
          @click="resourceTab = 'market'"
        >
          <AppIcon name="market" :size="13" /> {{ $t("market.market") }}
        </button>
        <button
          v-if="!features.disableRecommend"
          class="res-tab"
          :class="{ active: resourceTab === 'recommend' }"
          type="button"
          role="tab"
          :aria-selected="resourceTab === 'recommend'" :tabindex="resourceTab === 'recommend' ? 0 : -1"
          @click="resourceTab = 'recommend'"
        >
          <AppIcon name="sparkles" :size="13" /> {{ $t("market.recommended") }}
        </button>
      </div>
    </div>

    <!-- 市场面板缓存起来：切到推荐再回来时，筛选、滚动位置和列表都还在 -->
    <KeepAlive>
      <MarketPanel v-if="resourceTab === 'market'" />
    </KeepAlive>

    <div v-if="resourceTab === 'recommend' && !features.disableRecommend" class="res-panel" role="tabpanel" :aria-label="$t('market.recommended')">
      <MarketRecommend />
    </div>
  </div>
</template>

<style scoped>
/* 资源页顶级分类：胶囊轨道固定在页面最顶部 */
.res-tabbar {
  flex: none;
  padding: 10px 20px 0;
}

.res-tabs {
  display: inline-flex;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: var(--panel-3);
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, 0.05);
}

.res-tab {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  height: 28px;
  padding: 0 14px;
  border: 1px solid transparent;
  border-radius: 12px;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 500;
  white-space: nowrap;
  transition: background var(--dur) var(--ease), color var(--dur) var(--ease), box-shadow var(--dur) var(--ease);
}

.res-tab :deep(svg) {
  opacity: 0.62;
  flex: none;
}

.res-tab:hover:not(.active) {
  color: var(--text-2);
  background: color-mix(in oklab, var(--panel) 58%, transparent);
}

.res-tab.active {
  color: var(--text);
  border-color: var(--border-soft);
  background: linear-gradient(180deg, color-mix(in oklab, var(--panel) 88%, #fff), var(--panel));
  box-shadow:
    0 2px 5px -3px rgba(16, 18, 22, 0.35),
    inset 0 1px 0 rgba(255, 255, 255, 0.95);
}

.res-tab.active :deep(svg) {
  opacity: 1;
  color: var(--accent);
}

/* 每个页签的内容独立成区，占满剩余高度 */
.res-panel {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

@media (max-width: 640px) {
  .res-tabbar {
    padding: 8px 12px 0;
  }

  .res-tab {
    padding: 0 11px;
    font-size: 11px;
  }
}
</style>