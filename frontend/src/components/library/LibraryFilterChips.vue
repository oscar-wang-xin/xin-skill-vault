<script setup lang="ts">
/**
 * 技能库的状态筛选胶囊（全部 / 已分发 / 未分发 / 有更新 / 已禁用 / 已收藏）。
 *
 * 宽档直接铺在工具栏第二行，窄档放进「筛选与排序」弹层，两处共用这一份，
 * 避免计数与提示语各写一遍。
 */
import type { RepoFilter } from "@/lib/library-filters";

defineProps<{
  items: { id: RepoFilter; label: string; n: number }[];
  active: RepoFilter;
}>();

const emit = defineEmits<{ select: [id: RepoFilter] }>();
</script>

<template>
  <div class="lib-filters">
    <button
      v-for="item in items"
      :key="item.id"
      class="chip"
      :class="{ active: active === item.id }"
      type="button"
      :title="$t('library.filter_only', { label: item.label, count: item.n })"
      :aria-label="$t('library.filter_only', { label: item.label, count: item.n })"
      @click="emit('select', item.id)"
    >{{ item.label }}<span class="chip-count">{{ item.n }}</span></button>
  </div>
</template>