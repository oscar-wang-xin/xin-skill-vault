<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 分类页签：列表页共用的胶囊轨道。
 *
 * 资源推荐页与提示词技巧页用同一份实现，避免两处样式和交互随改动漂移。
 * 只有一种分类时不出页签（多一个「全部」没有意义），分类多了横向滚动不换行。
 */
import { computed } from "vue";

import { useTablistKeys } from "@/composables/useTablistKeys";
import { ALL_TAB, UNCATEGORIZED } from "@/lib/categories";

const { onTablistKeydown } = useTablistKeys();

const props = defineProps<{
  /** 每条记录的分类名，空串或空白视为未分类。 */
  categories: string[];
  /** 当前选中的分类名（ALL_TAB 表示全部）。 */
  active: string;
}>();

const emit = defineEmits<{ select: [name: string] }>();

/** 页签列表：顺序按分类首次出现，未分类固定排最后。 */
const tabs = computed(() => {
  const counts = new Map<string, number>();
  for (const raw of props.categories) {
    const key = (raw || "").trim() || UNCATEGORIZED;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const list = [...counts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => {
      if (a.name === UNCATEGORIZED) return 1;
      if (b.name === UNCATEGORIZED) return -1;
      return 0;
    });
  if (list.length <= 1) return [];
  return [
    { name: ALL_TAB, label: t("ui.all"), count: props.categories.length },
    // 内置的「未分类」是规范值，显示时按当前语言翻译。
    ...list.map((c) => ({
      name: c.name,
      label: c.name === UNCATEGORIZED ? t("prompts.uncategorized") : c.name,
      count: c.count,
    })),
  ];
});
</script>

<template>
  <div v-if="tabs.length" class="cat-tabs" role="tablist" :aria-label="$t('ui.category')" @keydown="onTablistKeydown">
    <button
      v-for="tab in tabs"
      :key="tab.name"
      class="cat-tab"
      :class="{ on: active === tab.name }"
      type="button"
      role="tab"
      :aria-selected="active === tab.name" :tabindex="active === tab.name ? 0 : -1"
      @click="emit('select', tab.name)"
    >
      {{ tab.label }}<span class="cat-tab-count">{{ tab.count }}</span>
    </button>
  </div>
</template>

<style scoped>
/* 胶囊轨道：底色淡、圆角大，分类多了单行横向滚动 */
.cat-tabs {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: nowrap;
  overflow-x: auto;
  overflow-y: hidden;
  padding: 3px;
  border-radius: 10px;
  background: var(--accent-soft);
  max-width: 100%;
  /* min-width:0 让它在 flex 容器里能真正收缩，否则内容撑宽后滚动条不生效 */
  min-width: 0;
  /* 两个使用方都把它放进纵向 flex 容器。默认 flex-shrink:1，
     卡片内容一多就先压它，一路缩到只露半行字。锁住不参与伸缩。
     横向仍靠 max-width + overflow-x 处理：分类再多也是滚动，不撑破容器。 */
  flex: none;
  scroll-padding-inline: 10px;
  scrollbar-width: thin;
  scrollbar-color: var(--border) transparent;
}

.cat-tabs::-webkit-scrollbar {
  height: 4px;
}

.cat-tabs::-webkit-scrollbar-track {
  background: transparent;
}

.cat-tabs::-webkit-scrollbar-thumb {
  border-radius: 999px;
  background: var(--border);
}

.cat-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 10px;
  border: none;
  border-radius: 7px;
  background: transparent;
  color: var(--text-3);
  font-size: 11.5px;
  font-weight: 550;
  line-height: 1.5;
  cursor: pointer;
  white-space: nowrap;
  /* 横向滚动时不被压缩，宽度按内容走 */
  flex: 0 0 auto;
  transition: background 140ms ease, color 140ms ease;
}

.cat-tab:hover {
  color: var(--text-2);
}

.cat-tab.on {
  background: var(--panel);
  color: var(--text);
  font-weight: 650;
  box-shadow: 0 1px 2px rgb(0 0 0 / 8%);
}

.cat-tab-count {
  padding: 0 5px;
  border-radius: 999px;
  font-size: 9.5px;
  font-weight: 600;
  color: var(--text-4);
  background: var(--accent-soft);
}

.cat-tab.on .cat-tab-count {
  color: var(--accent);
}
</style>
