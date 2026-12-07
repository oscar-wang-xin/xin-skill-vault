<script setup lang="ts">
import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { batchProgress } from "@/lib/batch-progress";
import { useFocusTrap } from "@/composables/useFocusTrap";

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => batchProgress.open), modalEl);

const percent = computed(() =>
  batchProgress.total > 0
    ? Math.min(100, Math.round((batchProgress.done / batchProgress.total) * 100))
    : 0,
);
</script>

<template>
  <Teleport to="body">
    <div v-if="batchProgress.open" class="overlay batch-progress-overlay" role="presentation">
      <section
        ref="modalEl"
        tabindex="-1"
        class="modal batch-progress-modal"
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="batch-progress-title"
        aria-busy="true"
      >
        <div class="batch-progress-head">
          <span class="batch-progress-icon"><AppIcon name="refresh" :size="18" /></span>
          <div class="batch-progress-copy">
            <h3 id="batch-progress-title">{{ batchProgress.title }}</h3>
            <p>{{ batchProgress.label }}</p>
          </div>
        </div>

        <div
          class="batch-progress-track"
          :class="{ indeterminate: !batchProgress.total }"
          role="progressbar"
          :aria-valuemin="0"
          :aria-valuemax="batchProgress.total || undefined"
          :aria-valuenow="batchProgress.total ? batchProgress.done : undefined"
        >
          <div
            v-if="batchProgress.total"
            class="batch-progress-fill"
            :style="{ width: `${percent}%` }"
          ></div>
          <div v-else class="batch-progress-fill indeterminate-fill"></div>
        </div>

        <div class="batch-progress-meta">
          <span v-if="batchProgress.total">{{ batchProgress.done }} / {{ batchProgress.total }}</span>
          <span v-else>{{ $t("batch.processing") }}</span>
          <span>{{ $t("batch.do_not_close") }}</span>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.batch-progress-overlay {
  align-items: center;
  padding: 24px;
}

.batch-progress-modal {
  width: min(420px, 100%);
  padding: 20px;
  cursor: default;
}

.batch-progress-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
}

.batch-progress-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  flex: none;
  border-radius: 10px;
  background: var(--accent-soft);
  color: var(--accent);
}

.batch-progress-icon :deep(svg) {
  animation: batch-progress-spin 0.9s linear infinite;
}

.batch-progress-copy {
  min-width: 0;
}

.batch-progress-head h3 {
  margin: 1px 0 3px;
  font-size: 14px;
}

.batch-progress-head p {
  margin: 0;
  overflow: hidden;
  color: var(--text-3);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.batch-progress-track {
  height: 7px;
  margin-top: 18px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--panel-2);
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, 0.08);
}

.batch-progress-fill {
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--accent), var(--accent-hover));
  transition: width 160ms ease;
}

.batch-progress-track.indeterminate .indeterminate-fill {
  width: 38%;
  animation: batch-progress-slide 1.1s ease-in-out infinite;
}

.batch-progress-meta {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin-top: 8px;
  color: var(--text-4);
  font-family: var(--mono);
  font-size: 9.5px;
}

@keyframes batch-progress-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes batch-progress-slide {
  0% {
    transform: translateX(-110%);
  }
  100% {
    transform: translateX(290%);
  }
}
</style>
