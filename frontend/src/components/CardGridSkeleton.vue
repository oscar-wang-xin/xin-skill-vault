<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 卡片网格的加载占位。
 *
 * 资源推荐页与提示词技巧页都要先拉远程清单；清单回来之前正文是空的，
 * 用户看到的就是一片白。这里按真实卡片的骨架撑出结构，配合已有的
 * skShimmer 动画，让加载过程有反馈而不是白屏。
 */
withDefaults(
  defineProps<{
    /** 占位卡片数量。 */
    count?: number;
    /** 给读屏软件的说明。 */
    label?: string;
  }>(),
  { count: 6, label: t("ui.loading_content") },
);
</script>

<template>
  <div class="card-skeleton" role="status" aria-busy="true" :aria-label="label">
    <div v-for="n in count" :key="n" class="sk-card">
      <div class="sk-line sk-card-title" />
      <div class="sk-line sk-card-tag" />
      <div class="sk-line sk-card-body" />
      <div class="sk-line sk-card-body short" />
      <div class="sk-card-foot">
        <div class="sk-pill" />
        <div class="sk-pill wide" />
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 与 .mrec-grid / .ptips-grid 保持同一套列宽，骨架和真实内容不会跳动 */
.card-skeleton {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

.sk-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px;
  border: 1px solid var(--border-soft);
  border-radius: 10px;
  background: var(--panel);
}

/* 复用 base.css 里的 .sk-line / .sk-pill 与 skShimmer 动画，只补尺寸 */
.sk-card-title {
  width: 62%;
  height: 12px;
}

.sk-card-tag {
  width: 30%;
  height: 9px;
}

.sk-card-body {
  width: 100%;
  height: 9px;
  margin-top: 6px;
}

.sk-card-body.short {
  width: 74%;
}

.sk-card-foot {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  margin-top: 10px;
}

.sk-pill.wide {
  width: 76px;
}

/* 窄窗改为单列，与真实网格的断点一致；
   此时卡片被拉宽，把占位条收窄，避免骨架显得空旷 */
@media (max-width: 780px) {
  .card-skeleton {
    grid-template-columns: 1fr;
  }

  .sk-card-title {
    width: 46%;
  }

  .sk-card-body {
    width: 82%;
  }

  .sk-card-body.short {
    width: 58%;
  }
}
</style>
