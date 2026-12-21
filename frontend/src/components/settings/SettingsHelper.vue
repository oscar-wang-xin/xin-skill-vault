<script setup lang="ts">
/**
 * 设置 · 浮动栏（xin-helper）。
 *
 * 读写 ~/.xin-skill-vault/hud.json（与主程序 config.json 分开一份）。
 * 启用开关一开，后端会拉起 xin-helper.exe；一关让它退出。
 */
import { onMounted, reactive, ref } from "vue";

import { t } from "@/i18n";
import type { HelperConfigDTO } from "@/services/vault";
import { getHelperConfig, getHelperStatus, saveHelperConfig } from "@/services/vault";
import { useUiStore } from "@/stores/ui";

const ui = useUiStore();

/** 浮窗写下的热键注册错误（hud-status.json）；空串 = 没报错 / 还没跑过浮窗。 */
const hotkeyError = ref("");

async function loadHelperStatus(): Promise<void> {
  const status = await getHelperStatus();
  hotkeyError.value = status?.hotkeyError ?? "";
}

const h = reactive<HelperConfigDTO>({
  enabled: false,
  edge: "right",
  y: 0.5,
  defaultExpanded: false,
  hoverExpand: true,
  toggleHotkey: "Ctrl+Alt+P",
  collectHotkey: "Ctrl+Alt+S",
  collectCategoryMode: "last",
  fixedCategory: "未分类",
  wordHandle: true,
  restoreClipboard: true,
  autoStart: false,
});

async function save(): Promise<void> {
  const out = await saveHelperConfig({ ...h });
  if (!out) {
    ui.toast(t("settings.helper_save_failed"), "warn");
    return;
  }
  Object.assign(h, out);
  ui.toast(t("settings.helper_saved"), "ok");
  // 浮窗每秒看一次 hud.json，发现快捷键变了会重注册并把结果写回 hud-status.json。
  window.setTimeout(() => void loadHelperStatus(), 1300);
}

function flip(key: "enabled" | "hoverExpand" | "wordHandle" | "restoreClipboard" | "autoStart"): void {
  h[key] = !h[key];
  void save();
}

function onText(field: "toggleHotkey" | "collectHotkey" | "fixedCategory", event: Event): void {
  h[field] = (event.target as HTMLInputElement).value.trim();
  void save();
}

onMounted(async () => {
  const cfg = await getHelperConfig();
  if (cfg) Object.assign(h, cfg);
  void loadHelperStatus();
});
</script>

<template>
  <h2>{{ $t("settings.helper") }}</h2>
  <p>{{ $t("settings.helper_desc") }}</p>

  <div class="set-group">
    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_enabled") }}</b><span>{{ $t("settings.helper_enabled_desc") }}</span></div>
      <div class="sr-ctl">
        <button
          class="switch"
          :class="{ on: h.enabled }"
          type="button"
          role="switch"
          :aria-checked="h.enabled"
          :aria-label="$t('settings.helper_enabled')"
          @click="flip('enabled')"
        ></button>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_edge") }}</b><span>{{ $t("settings.helper_edge_desc") }}</span></div>
      <div class="sr-ctl">
        <div class="seg">
          <button type="button" :class="{ active: h.edge === 'right' }" @click="h.edge = 'right'; save()">{{ $t("settings.helper_edge_right") }}</button>
          <button type="button" :class="{ active: h.edge === 'left' }" @click="h.edge = 'left'; save()">{{ $t("settings.helper_edge_left") }}</button>
          <button type="button" :class="{ active: h.edge === 'top' }" @click="h.edge = 'top'; save()">{{ $t("settings.helper_edge_top") }}</button>
          <button type="button" :class="{ active: h.edge === 'bottom' }" @click="h.edge = 'bottom'; save()">{{ $t("settings.helper_edge_bottom") }}</button>
        </div>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_default_state") }}</b><span>{{ $t("settings.helper_default_state_desc") }}</span></div>
      <div class="sr-ctl">
        <div class="seg">
          <button type="button" :class="{ active: !h.defaultExpanded }" @click="h.defaultExpanded = false; save()">{{ $t("settings.helper_default_collapsed") }}</button>
          <button type="button" :class="{ active: h.defaultExpanded }" @click="h.defaultExpanded = true; save()">{{ $t("settings.helper_default_expanded") }}</button>
        </div>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_hover_expand") }}</b><span>{{ $t("settings.helper_hover_expand_desc") }}</span></div>
      <div class="sr-ctl">
        <button
          class="switch"
          :class="{ on: h.hoverExpand }"
          type="button"
          role="switch"
          :aria-checked="h.hoverExpand"
          :aria-label="$t('settings.helper_hover_expand')"
          @click="flip('hoverExpand')"
        ></button>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_toggle_hotkey") }}</b><span>{{ $t("settings.helper_toggle_hotkey_desc") }}</span></div>
      <div class="sr-ctl">
        <input
          class="input helper-key"
          type="text"
          :aria-label="$t('settings.helper_toggle_hotkey')"
          :value="h.toggleHotkey"
          @change="onText('toggleHotkey', $event)"
        >
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_collect_hotkey") }}</b><span>{{ $t("settings.helper_collect_hotkey_desc") }}</span></div>
      <div class="sr-ctl">
        <input
          class="input helper-key"
          type="text"
          :aria-label="$t('settings.helper_collect_hotkey')"
          :value="h.collectHotkey"
          @change="onText('collectHotkey', $event)"
        >
      </div>
    </div>

    <p v-if="hotkeyError" class="helper-hotkey-warn" role="alert">
      {{ $t("settings.helper_hotkey_error", { error: hotkeyError }) }}
    </p>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_collect_category") }}</b><span>{{ $t("settings.helper_collect_category_desc") }}</span></div>
      <div class="sr-ctl">
        <div class="seg">
          <button type="button" :class="{ active: h.collectCategoryMode === 'last' }" @click="h.collectCategoryMode = 'last'; save()">{{ $t("settings.helper_collect_last") }}</button>
          <button type="button" :class="{ active: h.collectCategoryMode === 'fixed' }" @click="h.collectCategoryMode = 'fixed'; save()">{{ $t("settings.helper_collect_fixed") }}</button>
        </div>
        <input
          v-if="h.collectCategoryMode === 'fixed'"
          class="input helper-key"
          type="text"
          :aria-label="$t('settings.helper_collect_fixed')"
          :value="h.fixedCategory"
          @change="onText('fixedCategory', $event)"
        >
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_word_handle") }}</b><span>{{ $t("settings.helper_word_handle_desc") }}</span></div>
      <div class="sr-ctl">
        <button
          class="switch"
          :class="{ on: h.wordHandle }"
          type="button"
          role="switch"
          :aria-checked="h.wordHandle"
          :aria-label="$t('settings.helper_word_handle')"
          @click="flip('wordHandle')"
        ></button>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_restore_clipboard") }}</b><span>{{ $t("settings.helper_restore_clipboard_desc") }}</span></div>
      <div class="sr-ctl">
        <button
          class="switch"
          :class="{ on: h.restoreClipboard }"
          type="button"
          role="switch"
          :aria-checked="h.restoreClipboard"
          :aria-label="$t('settings.helper_restore_clipboard')"
          @click="flip('restoreClipboard')"
        ></button>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_auto_start") }}</b><span>{{ $t("settings.helper_auto_start_desc") }}</span></div>
      <div class="sr-ctl">
        <button
          class="switch"
          :class="{ on: h.autoStart }"
          type="button"
          role="switch"
          :aria-checked="h.autoStart"
          :aria-label="$t('settings.helper_auto_start')"
          @click="flip('autoStart')"
        ></button>
      </div>
    </div>

    <div class="set-row">
      <div class="sr-text"><b>{{ $t("settings.helper_always_on") }}</b><span>{{ $t("settings.helper_always_on_desc") }}</span></div>
      <div class="sr-ctl"></div>
    </div>
  </div>
</template>

<style scoped>
.helper-hotkey-warn {
  margin: 0;
  padding: 8px 10px;
  border-radius: 8px;
  border: 1px solid color-mix(in srgb, var(--warning) 35%, transparent);
  background: color-mix(in srgb, var(--warning) 12%, transparent);
  color: var(--warning);
  font-size: 11.5px;
  line-height: 1.5;
}
</style>
