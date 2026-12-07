<script setup lang="ts">
import { computed } from "vue";

import { icon } from "@/lib/icons";

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 16 });

const svg = computed(() => icon(props.name, props.size));
</script>

<template>
  <span class="ico" v-html="svg" />
</template>

<style scoped>
.ico {
  display: inline-flex;
  flex: none;
}
</style>
