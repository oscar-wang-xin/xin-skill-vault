<script setup lang="ts">
/**
 * Agent 图标：优先品牌图标（simple-icons），其次 emoji，最后两个字母的缩写。
 */
import { computed } from "vue";

import { BRAND_ICONS } from "@/lib/agent-icons";

const props = withDefaults(
  defineProps<{
    icon?: string;
    short?: string;
    color?: string;
    size?: number;
  }>(),
  { icon: "", short: "", color: "#475569", size: 20 },
);

const brand = computed(() => (props.icon ? BRAND_ICONS[props.icon] : undefined));
/** 单个 emoji 或短符号；排除品牌 key */
const glyph = computed(() => {
  const icon = props.icon || "";
  if (brand.value) return "";
  return [...icon].length <= 2 ? icon : "";
});
</script>

<template>
  <span
    class="aglyph"
    :class="{ brand: !!brand }"
    :style="{
      width: size + 'px',
      height: size + 'px',
      borderRadius: Math.max(4, Math.round(size * 0.26)) + 'px',
      background: brand ? `color-mix(in oklab, ${brand.hex} 14%, transparent)` : color,
      color: brand ? brand.hex : '#fff',
      fontSize: Math.round(size * 0.5) + 'px',
    }"
  >
    <svg v-if="brand" viewBox="0 0 24 24" :fill="brand.hex" aria-hidden="true">
      <path :d="brand.path" />
    </svg>
    <span v-else>{{ glyph || short }}</span>
  </span>
</template>

<style scoped>
.aglyph {
  display: inline-grid;
  place-items: center;
  flex: none;
  font-weight: 600;
  font-size: 9px;
  letter-spacing: 0.2px;
  line-height: 1;
  overflow: hidden;
}

.aglyph svg {
  width: 62%;
  height: 62%;
}

.aglyph.brand {
  border: 1px solid color-mix(in oklab, currentColor 18%, transparent);
}
</style>
