<script setup lang="ts">
import AppIcon from "@/components/AppIcon.vue";

defineProps<{ count: number; distributableCount?: number }>();
const emit = defineEmits<{
  (e: "distribute"): void;
  (e: "enable"): void;
  (e: "disable"): void;
  (e: "delete"): void;
  (e: "export"): void;
  (e: "tag"): void;
  (e: "clear"): void;
}>();
</script>

<template>
  <div class="bulkbar">
    <span>已选 {{ count }} 个技能</span>
    <button
      class="btn sm"
      type="button"
      :disabled="distributableCount === 0"
      :title="distributableCount === 0 ? '选中的技能都已被禁用，先启用再分发' : '分发已选技能'"
      @click="emit('distribute')"
    >
      <AppIcon name="distribute" :size="13" /> 分发
    </button>
    <button class="btn sm" type="button" title="启用已选技能" @click="emit('enable')">
      <AppIcon name="checkCircle" :size="13" /> 启用
    </button>
    <button class="btn sm" type="button" title="停用已选技能并移动到 .disabled/" @click="emit('disable')">
      <AppIcon name="x" :size="13" /> 停用
    </button>
    <button class="btn sm danger-hover" type="button" title="删除已选技能" @click="emit('delete')">
      <AppIcon name="trash" :size="13" /> 删除
    </button>
    <button class="btn sm" type="button" title="把已选技能打包成 zip" @click="emit('export')">
      <AppIcon name="package" :size="13" /> 打包
    </button>
    <button class="btn sm" type="button" title="批量编辑标签" @click="emit('tag')">
      <AppIcon name="tag" :size="13" /> 打标签
    </button>
    <div class="grow"></div>
    <button class="btn sm ghost" type="button" @click="emit('clear')">取消选择</button>
  </div>
</template>

<style scoped>
.grow { flex: 1; }
</style>
