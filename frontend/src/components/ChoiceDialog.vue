<script setup lang="ts">
/**
 * 全局三选一弹窗：覆盖 / 并存 这类需要三个答案的确认。
 * 页面通过 choiceAction() 调用，结果以 Promise<string | null> 返回。
 */
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { useFocusTrap } from "@/composables/useFocusTrap";
import { choiceState, resolveChoice } from "@/lib/choice";
import AppIcon from "@/components/AppIcon.vue";

const panel = ref<HTMLElement | null>(null);
useFocusTrap(
  computed(() => !!choiceState.value),
  panel,
);

const cancel = () => resolveChoice(null);

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && choiceState.value) {
    event.preventDefault();
    cancel();
  }
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <Teleport to="body">
    <div v-if="choiceState" class="overlay choice-overlay" @click.self="cancel">
      <div
        ref="panel"
        class="modal choice-modal"
        role="alertdialog"
        aria-modal="true"
        :aria-label="choiceState.title"
        tabindex="-1"
      >
        <div class="confirm-head">
          <div class="confirm-ico">
            <AppIcon name="info" :size="17" />
          </div>
          <div class="confirm-copy">
            <h3>{{ choiceState.title }}</h3>
          </div>
          <button class="icon-btn sm" type="button" :data-tip="$t('dialog.close')" :aria-label="$t('dialog.close')" @click="cancel">
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="confirm-message">{{ choiceState.message }}</div>

        <div class="choice-list">
          <button
            v-for="option in choiceState.options"
            :key="option.value"
            class="choice-item"
            :class="option.tone"
            type="button"
            @click="resolveChoice(option.value)"
          >
            <span class="choice-label">{{ option.label }}</span>
            <span v-if="option.hint" class="choice-hint">{{ option.hint }}</span>
          </button>
        </div>

        <div class="modal-foot confirm-foot">
          <button class="btn" type="button" @click="cancel">{{ choiceState.cancelText }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.choice-overlay {
  padding-top: 16vh;
}

.choice-modal {
  width: min(420px, calc(100vw - 32px));
  margin-top: 0;
  background:
    radial-gradient(360px 160px at 100% 0, color-mix(in oklab, var(--accent) 9%, transparent), transparent 72%),
    linear-gradient(155deg, color-mix(in oklab, var(--panel) 90%, #fff), var(--panel-2));
}

.confirm-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 14px 16px 6px;
}

.confirm-ico {
  display: grid;
  width: 26px;
  height: 26px;
  flex: none;
  place-items: center;
  border-radius: 8px;
  background: var(--accent-soft);
  color: var(--accent);
}

.confirm-copy {
  flex: 1;
  min-width: 0;
}

.confirm-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.confirm-message {
  padding: 0 16px 4px 52px;
  font-size: 12px;
  line-height: 1.7;
  color: var(--text-2);
  white-space: pre-line;
}

.choice-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 12px 16px 0 52px;
}

.choice-item {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 9px 12px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  text-align: left;
  cursor: pointer;
  transition: all var(--dur) var(--ease);
}

.choice-item:hover {
  border-color: color-mix(in oklab, var(--text) 24%, var(--border));
  background: var(--panel-2);
}

.choice-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--text);
}

.choice-hint {
  font-size: 10.5px;
  line-height: 1.5;
  color: var(--text-4);
}

.choice-item.danger:hover {
  border-color: color-mix(in oklab, var(--danger) 40%, var(--border));
  background: var(--danger-soft);
}

.choice-item.danger .choice-label {
  color: var(--danger);
}

.confirm-foot {
  margin-top: 12px;
}
</style>
