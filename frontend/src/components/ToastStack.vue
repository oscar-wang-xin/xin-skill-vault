<script setup lang="ts">
import { useUiStore } from "@/stores/ui";
import AppIcon from "@/components/AppIcon.vue";

const ui = useUiStore();

const iconFor = (tone: string) =>
  tone === "danger" || tone === "warn" ? "alert" : tone === "info" ? "inbox" : "checkCircle";
</script>

<template>
  <div class="toasts" aria-live="polite">
    <div v-for="t in ui.toasts" :key="t.id" class="toast" :class="t.tone">
      <AppIcon :name="iconFor(t.tone)" :size="14" />
      <span>{{ t.text }}</span>
    </div>
  </div>
</template>
