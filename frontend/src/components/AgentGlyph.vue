<script setup lang="ts">
/**
 * Agent 图标：优先品牌图标，其次 emoji，最后两个字母的缩写。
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

const iconKey = computed(() => (props.icon || "").trim());
const brand = computed(() => (iconKey.value ? BRAND_ICONS[iconKey.value] : undefined));
const baseColor = computed(() => props.color || "#475569");
const background = computed(() =>
  brand.value
    ? `color-mix(in oklab, ${brand.value.hex} 5%, var(--panel))`
    : `color-mix(in oklab, ${baseColor.value} 7%, var(--panel))`,
);
const ink = computed(() =>
  brand.value ? brand.value.hex : `color-mix(in oklab, ${baseColor.value} 72%, #111827)`,
);
/** 单个 emoji（含 ZWJ 组合）或短符号；排除品牌 key */
const glyph = computed(() => {
  const icon = iconKey.value;
  if (brand.value || !icon) return "";
  if (/\p{Extended_Pictographic}|\p{Emoji_Presentation}/u.test(icon)) return icon;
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
      background,
      color: ink,
      fontSize: Math.round(size * 0.5) + 'px',
    }"
  >
    <svg v-if="brand" :viewBox="brand.viewBox || '0 0 24 24'" :fill="brand.hex" aria-hidden="true">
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
  border: 1px solid color-mix(in oklab, currentColor 16%, transparent);
}

.aglyph svg {
  width: 54%;
  height: 54%;
  opacity: 0.68;
}
</style>
