<script setup lang="ts">
/**
 * 空状态壳。
 *
 * 之前 6 个页面各写一遍 `.empty > .em-ico + h4 + p (+ 按钮)`，
 * 结构一致但谁都改不动。这里只保留壳，文案与按钮仍由使用方给。
 *
 * - 沿用设计系统的 .empty / .em-ico 类名与层级，避免每页重复写样式
 * - icon / title / desc 为空时不渲染对应节点，好让「只有一行说明」的空态不改结构
 * - 默认插槽放动作按钮（如「清空筛选」「新建项目」）
 */
import AppIcon from "@/components/AppIcon.vue";

withDefaults(
  defineProps<{
    /** AppIcon 的名字；留空则不显示图标块 */
    icon?: string;
    /** 标题，渲染成 h4 */
    title?: string;
    /** 说明文字，渲染成 p */
    desc?: string;
  }>(),
  { icon: "", title: "", desc: "" },
);
</script>

<template>
  <div class="empty">
    <div v-if="icon" class="em-ico"><AppIcon :name="icon" :size="18" /></div>
    <h4 v-if="title">{{ title }}</h4>
    <p v-if="desc">{{ desc }}</p>
    <slot />
  </div>
</template>
