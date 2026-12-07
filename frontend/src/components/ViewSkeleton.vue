<script setup lang="ts">
import { t } from "@/i18n";

/**
 * 页面首屏的加载占位。
 *
 * 技能库、Agent、项目、提示词的正文都来自后端，冷启动要等扫描完成。
 * 这段空窗里如果直接渲染空列表，用户会先看到「还没有项目」或「0 个技能」，
 * 数据回来后又突然填满——看起来像丢过一次数据。
 *
 * 四种形态对应四类布局，尺寸与真实内容的网格一致，加载前后不跳动：
 * - stats：总览页的指标条
 * - panes：双栏页面（Agent / 项目）的侧栏 + 主区
 * - rows：单列条目（提示词分类、列表）
 * - cards：卡片网格（提示词正文）
 *
 * 占位不含可聚焦元素；role="status" 让读屏软件知道在加载。
 */
withDefaults(
  defineProps<{
    variant?: "stats" | "panes" | "rows" | "cards";
    /** 占位条目数；panes 与 stats 按各自布局取默认值。 */
    count?: number;
    /** 给读屏软件的说明。 */
    label?: string;
  }>(),
  { variant: "rows", count: 0, label: t("ui.loading_content") },
);
</script>

<template>
  <div
    class="view-skeleton"
    :class="`vs-${variant}`"
    role="status"
    aria-busy="true"
    :aria-label="label"
  >
    <!-- 指标条：与 .telemetry 的四列网格一致 -->
    <template v-if="variant === 'stats'">
      <div v-for="n in count || 4" :key="n" class="vs-stat">
        <div class="sk-line vs-stat-label" />
        <div class="sk-line vs-stat-value" />
        <div class="sk-line vs-stat-foot" />
      </div>
    </template>

    <!-- 双栏：左侧一列条目，右侧一段内容 -->
    <template v-else-if="variant === 'panes'">
      <div class="vs-side">
        <div v-for="n in count || 5" :key="n" class="sk-line vs-side-row" />
      </div>
      <div class="vs-main">
        <div class="sk-line vs-main-head" />
        <div v-for="n in (count || 5) + 1" :key="n" class="sk-line vs-main-row" />
      </div>
    </template>

    <!-- 卡片网格：与 .prompt-grid 同列宽、间距 -->
    <template v-else-if="variant === 'cards'">
      <div v-for="n in count || 6" :key="n" class="vs-card">
        <div class="sk-line vs-card-title" />
        <div class="sk-line vs-card-body" />
        <div class="sk-line vs-card-body short" />
        <div class="vs-card-foot">
          <div class="sk-pill" />
          <div class="sk-pill wide" />
        </div>
      </div>
    </template>

    <!-- 单列条目 -->
    <template v-else>
      <div v-for="n in count || 5" :key="n" class="vs-row">
        <div class="sk-line vs-row-title" />
        <div class="sk-line vs-row-meta" />
      </div>
    </template>
  </div>
</template>

<style scoped>
/* 复用 base.css 的 .sk-line / .sk-pill 与 skShimmer 动画，这里只定尺寸与布局 */

.vs-stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}

.vs-stat {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 13px 14px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  background: var(--panel);
}

.vs-stat-label {
  width: 52%;
  height: 8px;
}

.vs-stat-value {
  width: 38%;
  height: 18px;
}

.vs-stat-foot {
  width: 68%;
  height: 8px;
}

/* 双栏默认按 Agent 页的侧栏宽度；项目页通过 --vs-side-w 覆盖 */
.vs-panes {
  display: grid;
  grid-template-columns: var(--vs-side-w, 240px) minmax(0, 1fr);
  gap: 14px;
}

.vs-side,
.vs-main {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  box-shadow: var(--shadow-sm);
}

.vs-side-row {
  width: 100%;
  height: 34px;
  border-radius: 8px;
}

.vs-main-head {
  width: 30%;
  height: 10px;
  margin-bottom: 4px;
}

.vs-main-row {
  width: 100%;
  height: 26px;
  border-radius: 8px;
}

.vs-main-row:nth-child(even) {
  width: 88%;
}

.vs-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(272px, 1fr));
  gap: 10px;
  align-content: start;
}

.vs-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 13px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
}

.vs-card-title {
  width: 62%;
  height: 12px;
}

.vs-card-body {
  width: 100%;
  height: 9px;
  margin-top: 4px;
}

.vs-card-body.short {
  width: 74%;
}

.vs-card-foot {
  display: flex;
  gap: 6px;
  margin-top: 8px;
}

.sk-pill.wide {
  width: 64px;
}

.vs-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.vs-row {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 11px 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
}

.vs-row-title {
  width: 44%;
  height: 10px;
}

.vs-row-meta {
  width: 66%;
  height: 8px;
}

/* 指标条与总览页 .telemetry 同步在 700px 收成两列。
   panes 的收窄断点各页不同（Agent 780 / 项目 900），由使用页各自覆盖，
   不在这里写死，否则加载前后列数会对不上。 */
@media (max-width: 700px) {
  .vs-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>