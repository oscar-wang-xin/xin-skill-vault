<script setup lang="ts">
/**
 * 模板变量填值框：复制提示词前把 {{name}} 这类占位符填好。
 *
 * 和确认框一样是全局单例，由 fillTemplateAction() 触发。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useFocusTrap } from "@/composables/useFocusTrap";
import { resolveTemplateFill, templateFillState } from "@/lib/template-fill";
import AppIcon from "@/components/AppIcon.vue";
const panel = ref<HTMLElement | null>(null);
const firstInput = ref<HTMLInputElement | null>(null);
useFocusTrap(computed(() => !!templateFillState.value), panel);

const values = ref<Record<string, string>>({});

watch(templateFillState, (state) => {
  values.value = state ? { ...state.values } : {};
  if (state) void nextTick(() => firstInput.value?.focus());
});

const cancel = () => resolveTemplateFill(null);
const apply = () => {
  const state = templateFillState.value;
  if (!state) return;
  resolveTemplateFill({ ...values.value });
};

const onKey = (event: KeyboardEvent) => {
  if (!templateFillState.value) return;
  if (event.key === "Escape") {
    event.preventDefault();
    cancel();
  }
};

onMounted(() => window.addEventListener("keydown", onKey));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey));
</script>

<template>
  <Teleport to="body">
    <div v-if="templateFillState" class="overlay template-fill-overlay" @click.self="cancel">
      <div
        ref="panel"
        class="modal template-fill-modal"
        role="dialog"
        aria-modal="true"
        :aria-label="templateFillState.title"
        tabindex="-1"
      >
        <div class="tf-head">
          <div class="tf-ico"><AppIcon name="braces" :size="17" /></div>
          <div class="tf-copy">
            <h3>{{ templateFillState.title }}</h3>
            <p v-if="templateFillState.hint">{{ templateFillState.hint }}</p>
          </div>
          <button class="icon-btn sm" type="button" :data-tip="$t('dialog.close')" :aria-label="$t('dialog.close')" @click="cancel">
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="tf-body">
          <label v-for="(name, index) in templateFillState.vars" :key="name" class="tf-field">
            <span class="tf-name">{{ name }}</span>
            <input
              :ref="(el) => { if (index === 0) firstInput = el as HTMLInputElement | null; }"
              v-model="values[name]"
              class="input"
              type="text"
              :placeholder="$t('prompts.template_value_placeholder', { name })"
              @keydown.enter.prevent="apply"
            />
          </label>
        </div>

        <div class="modal-foot tf-foot">
          <button class="btn" type="button" @click="cancel">{{ $t("dialog.cancel") }}</button>
          <div class="grow"></div>
          <button class="btn primary" type="button" @click="apply">
            <AppIcon name="copy" :size="13" /> {{ $t("prompts.fill_and_copy") }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.template-fill-overlay {
  padding-top: 14vh;
}

.template-fill-modal {
  width: min(430px, calc(100vw - 32px));
  margin-top: 0;
}

.tf-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px 16px 10px;
}

.tf-ico {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
}

.tf-copy {
  flex: 1;
  min-width: 0;
}

.tf-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.tf-copy p {
  margin-top: 2px;
  font-size: 11px;
  color: var(--text-3);
  line-height: 1.6;
}

.tf-body {
  display: grid;
  gap: 8px;
  padding: 2px 16px 4px;
  max-height: 46vh;
  overflow-y: auto;
}

.tf-field {
  display: grid;
  gap: 4px;
}

.tf-name {
  font-family: var(--mono);
  font-size: 11px;
  color: var(--text-3);
}

.tf-foot {
  margin-top: 12px;
}
</style>
