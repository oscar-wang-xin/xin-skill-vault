<script setup lang="ts">
/**
 * 全局提示气泡。
 *
 * Teleport 到 body 是必要的：弹窗都用 Teleport 追加到 body 末尾，
 * 如果提示留在 #app 内部，会排在那些弹窗之前，即使 z-index 更高
 * 也无法越过后出现的兄弟节点——表现就是「提示被弹窗盖住」。
 */
import { useUiStore } from "@/stores/ui";
import AppIcon from "@/components/AppIcon.vue";

const ui = useUiStore();

const iconFor = (tone: string) =>
  tone === "danger" || tone === "warn" ? "alert" : tone === "info" ? "inbox" : "checkCircle";
</script>

<template>
  <Teleport to="body">
    <div class="toasts" aria-live="polite">
      <div v-for="t in ui.toasts" :key="t.id" class="toast" :class="t.tone">
        <AppIcon :name="iconFor(t.tone)" :size="14" />
        <span>{{ t.text }}</span>
      </div>
    </div>
  </Teleport>
</template>
