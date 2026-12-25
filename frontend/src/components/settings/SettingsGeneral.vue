<script setup lang="ts">
import { t } from "@/i18n";

import { inject } from "vue";
import type { SettingsContext } from "./context";
import { setLocale } from "@/lib/i18n";
import SettingsMcp from "./SettingsMcp.vue";
const { settings, toggles, startupOptions, closeOptions, shortcuts, save, flip } = inject<SettingsContext>("settingsCtx")!;

const applyLanguage = () => {
  setLocale(settings.language);
  save(t("settings.saved_language"));
};
</script>

<template>
          <h2>{{ $t("settings.general") }}</h2>
          <p>{{ $t("settings.startup_behavior_language_and_update") }}</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.language") }}</b><span>{{ $t("settings.the_interface_supports_simplified_chinese_and_english_changes_ap") }}</span></div>
              <div class="sr-ctl">
                <select
                  v-model="settings.language"
                  class="input language-select"
                  data-i18n-skip
                  :aria-label="$t('settings.interface_language')"
                  @change="applyLanguage"
                >
                  <option value="zh">{{ $t("settings.simplified_chinese") }}</option>
                  <option value="en">English</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.startup_behavior") }}</b><span>{{ $t("settings.how_it_appears_when_opening_the_program") }}</span></div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    v-for="opt in startupOptions"
                    :key="opt.id"
                    type="button"
                    :class="{ active: settings.startup === opt.id }"
                    @click="settings.startup = opt.id; save($t('settings.saved_startup'))"
                  >{{ $t(opt.key) }}</button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.close_behavior") }}</b>
                <span>{{ $t("settings.when_clicking_the_window_close_button_select_ask_each_time_to_re") }}</span>
              </div>
              <div class="sr-ctl">
                <select
                  v-model="settings.close"
                  class="input close-select"
                  :aria-label="$t('settings.close_behavior')"
                  @change="save($t('settings.saved_close'))"
                >
                  <option v-for="opt in closeOptions" :key="opt.id" :value="opt.id">{{ $t(opt.key) }}</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.automatically_check_for_updates") }}</b><span>{{ $t("settings.only_prompt_not_automatically_installed") }}</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: toggles.autoUpdate }"
                  type="button"
                  role="switch"
                  :aria-checked="toggles.autoUpdate"
                  :aria-label="$t('settings.automatically_check_for_updates')"
                  @click="flip('autoUpdate', 'settings.auto_check_updates_label')"
                ></button>
              </div>
            </div>

          </div>

          <div class="set-group">
            <h3>{{ $t("settings.shortcut_key") }}</h3>
            <div v-for="row in shortcuts" :key="row.key" class="set-row">
              <div class="sr-text"><b>{{ $t(row.key) }}</b></div>
              <div class="sr-ctl">
                <span v-for="key in row.keys" :key="key" class="kbd">{{ key }}</span>
              </div>
            </div>
          </div>

          <SettingsMcp />
</template>

<style scoped>
.language-select {
  min-width: 138px;
  text-transform: none;
}
.language-select option {
  text-transform: none;
}
</style>
