<script setup lang="ts">
/**
 * 全局输入弹窗：替代浏览器原生 prompt，与确认弹窗共用一套视觉语言。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { t } from "@/i18n";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { promptState, resolvePrompt } from "@/lib/prompt";
import AppIcon from "@/components/AppIcon.vue";

const panel = ref<HTMLElement | null>(null);
const input = ref<HTMLInputElement | null>(null);
const draft = ref("");
const error = ref("");

useFocusTrap(
  computed(() => !!promptState.value),
  panel,
);

const cancel = () => resolvePrompt(null);
const submit = () => {
  const value = draft.value.trim();
  if (!value) {
    error.value = t("dialog.content_required");
    input.value?.focus();
    return;
  }
  resolvePrompt(value);
};

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && promptState.value) {
    event.preventDefault();
    cancel();
  }
};

watch(
  promptState,
  async (next) => {
    if (!next) return;
    draft.value = next.value ?? "";
    error.value = "";
    await nextTick();
    input.value?.focus();
    input.value?.select();
  },
  { immediate: true },
);

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <Teleport to="body">
    <div v-if="promptState" class="overlay prompt-overlay" @click.self="cancel">
      <div
        ref="panel"
        class="modal prompt-modal"
        role="dialog"
        aria-modal="true"
        :aria-label="promptState.title"
        tabindex="-1"
      >
        <div class="prompt-head">
          <div class="prompt-ico"><AppIcon name="edit" :size="16" /></div>
          <div class="prompt-copy">
            <h3>{{ promptState.title }}</h3>
            <p v-if="promptState.message">{{ promptState.message }}</p>
          </div>
          <button class="icon-btn sm" type="button" :data-tip="$t('dialog.close')" :aria-label="$t('dialog.close')" @click="cancel">
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="prompt-body">
          <label class="prompt-label" for="prompt-input">{{ promptState.label || $t("dialog.content") }}</label>
          <input
            id="prompt-input"
            ref="input"
            v-model="draft"
            class="input prompt-input"
            type="text"
            :placeholder="promptState.placeholder || ''"
            :maxlength="promptState.maxLength"
            autocomplete="off"
            @keydown.enter.prevent="submit"
          />
          <p v-if="error" class="prompt-error">{{ error }}</p>
        </div>

        <div class="modal-foot prompt-foot">
          <button class="btn" type="button" @click="cancel">{{ promptState.cancelText }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="submit">{{ promptState.confirmText }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.prompt-overlay {
  padding-top: 16vh;
}

.prompt-modal {
  width: min(420px, calc(100vw - 32px));
  margin-top: 0;
  background:
    radial-gradient(360px 160px at 100% 0, color-mix(in oklab, var(--accent) 9%, transparent), transparent 72%),
    linear-gradient(155deg, color-mix(in oklab, var(--panel) 90%, #fff), var(--panel-2));
  box-shadow:
    0 32px 80px -18px rgba(16, 18, 22, .38),
    0 10px 24px -12px rgba(16, 18, 22, .22),
    inset 0 1px 0 rgba(255, 255, 255, .9);
}

.prompt-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px 16px 10px;
}

.prompt-ico {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, .65);
}

.prompt-copy {
  flex: 1;
  min-width: 0;
}

.prompt-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.prompt-copy p {
  margin-top: 3px;
  font-size: 10.5px;
  line-height: 1.5;
  color: var(--text-3);
}

.prompt-body {
  padding: 2px 16px 4px 59px;
}

.prompt-label {
  display: block;
  margin-bottom: 6px;
  font-size: 10.5px;
  font-weight: 550;
  color: var(--text-3);
}

.prompt-input {
  width: 100%;
  height: 34px;
  box-shadow: inset 0 1px 2px rgba(16, 18, 22, .04), 0 1px 0 rgba(255, 255, 255, .7);
}

.prompt-error {
  margin-top: 5px;
  font-size: 10px;
  color: var(--danger);
}

.prompt-foot {
  margin-top: 14px;
}
</style>
