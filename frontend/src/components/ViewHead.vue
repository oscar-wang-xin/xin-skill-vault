<script setup lang="ts">
/**
 * 页头壳：`.view-head > .vh-text > p` + `.vh-actions`。
 *
 * 五个页面的页头结构完全一样，只差一句说明和右侧按钮。
 * 默认插槽写说明文字，具名插槽 `actions` 放右侧动作；
 * 不给 `actions` 时整个 `.vh-actions` 不渲染（设置页就是这种）。
 */
</script>

<template>
  <div class="view-head">
    <div class="vh-text">
      <p><slot /></p>
    </div>
    <div v-if="$slots.actions" class="vh-actions">
      <slot name="actions" />
    </div>
  </div>
</template>
