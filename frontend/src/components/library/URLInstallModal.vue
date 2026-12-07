<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";

export interface URLInstallStatus {
  kind: "success" | "error";
  text: string;
}

// defineProps 必须先声明：焦点陷阱会在 setup 阶段立刻读取 props.open，
// 声明在后面会让打包产物抛 "Cannot access ... before initialization"。
const props = defineProps<{
  open: boolean;
  url: string;
  installing: boolean;
  status: URLInstallStatus | null;
}>();

const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => props.open), modalEl);

const emit = defineEmits<{
  (e: "close"): void;
  (e: "update:url", value: string): void;
  (e: "install"): void;
}>();

const inputEl = ref<HTMLInputElement | null>(null);

watch(
  () => props.open,
  async (open) => {
    if (!open) return;
    await nextTick();
    inputEl.value?.focus();
  },
  { immediate: true },
);

const submit = () => {
  if (!props.url.trim() || props.installing) return;
  emit("install");
};
</script>

<template>
  <div v-if="open" class="overlay" @click.self="emit('close')">
    <section ref="modalEl" tabindex="-1" class="modal url-install" role="dialog" aria-modal="true" aria-labelledby="url-install-title">
      <header class="modal-head">
        <div>
          <h3 id="url-install-title">{{ $t("library.install_from_url") }}</h3>
          <p>{{ $t("library.supports_github_repositories_skill_directories_skill_md_or_zip_d") }}</p>
        </div>
        <button class="icon-btn" type="button" :data-tip="$t('library.close')" :aria-label="$t('library.close')" @click="emit('close')">
          <AppIcon name="x" :size="16" />
        </button>
      </header>

      <form class="url-install-body" @submit.prevent="submit">
        <label class="url-install-label" for="url-install-input">{{ $t("library.skill_url") }}</label>
        <div class="url-install-input">
          <AppIcon name="link" :size="14" />
          <input
            id="url-install-input"
            ref="inputEl"
            :value="url"
            class="input"
            type="text"
            inputmode="url"
            autocomplete="off"
            spellcheck="false"
            placeholder="https://github.com/owner/repo/tree/main/skills/name"
            @input="emit('update:url', ($event.target as HTMLInputElement).value)"
          />
          <button
            v-if="url"
            class="url-install-clear"
            type="button"
            :title="$t('library.clear_url')"
            :aria-label="$t('library.clear_url')"
            @click="emit('update:url', '')"
          >
            <AppIcon name="x" :size="12" />
          </button>
        </div>

        <div v-if="installing" class="url-install-status is-installing" role="status">
          <span class="spin"><AppIcon name="refresh" :size="13" /></span>
          {{ $t("library.downloading_and_installing_closing_the_window_will_not_interrupt") }}
        </div>
        <div v-else-if="status" class="url-install-status" :class="`is-${status.kind}`" role="status">
          <AppIcon :name="status.kind === 'success' ? 'check' : 'alert'" :size="13" />
          {{ status.text }}
        </div>

        <div class="url-install-actions">
          <span class="muted">{{ $t("library.only_added_to_the_skill_library_after_installation_will_not_be_a") }}</span>
          <div class="grow"></div>
          <button class="btn" type="button" @click="emit('close')">{{ $t("library.close") }}</button>
          <button class="btn primary" type="submit" :disabled="installing || !url.trim()">
            <span v-if="installing" class="spin"><AppIcon name="refresh" :size="13" /></span>
            {{ installing ? $t("library.installing") : $t("library.install") }}
          </button>
        </div>
      </form>
    </section>
  </div>
</template>

<style scoped>
.url-install {
  width: min(560px, calc(100vw - 32px));
}
.url-install-body {
  padding: 2px 18px 16px;
}
.url-install-label {
  display: block;
  margin-bottom: 5px;
  color: var(--text-3);
  font-size: 11px;
}
.url-install-input {
  position: relative;
  display: flex;
  align-items: center;
}
.url-install-input > .ico {
  position: absolute;
  left: 10px;
  color: var(--text-3);
  pointer-events: none;
}
.url-install-input .input {
  width: 100%;
  padding-left: 30px;
  padding-right: 32px;
}
.url-install-clear {
  position: absolute;
  right: 6px;
  width: 22px;
  height: 22px;
  display: grid;
  place-items: center;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--text-3);
}
.url-install-clear:hover {
  background: var(--panel-3);
  color: var(--text);
}
.url-install-status {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: 7px;
  font-size: 11.5px;
  line-height: 1.5;
}
.url-install-status.is-installing {
  background: var(--panel-2);
  color: var(--text-3);
}
.url-install-status.is-success {
  background: var(--success-soft);
  color: var(--success);
}
.url-install-status.is-error {
  background: var(--danger-soft);
  color: var(--danger);
}
.url-install-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 14px;
}
.url-install-actions .grow { flex: 1; }
</style>
