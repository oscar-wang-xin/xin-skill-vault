<script setup lang="ts">

import { inject } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import { t } from "@/i18n";
import { resetNavOrder } from "@/lib/nav-order";
import { themeKey } from "@/lib/theme-keys";
const { ui, densityOptions, fontOptions, pickTheme, onThemeMode, pickDensity, onFontSize, onMotion, dialogModeOptions, pickDialogMode } =
  inject<SettingsContext>("settingsCtx")!;

function resetMenuOrder() {
  resetNavOrder();
  ui.toast(t("settings.menu_order_reset_done"), "ok");
}
</script>

<template>
          <h2>{{ $t("settings.appearance") }}</h2>
          <p>{{ $t("settings.the_default_light_theme_the_accent_color_and_background_will_cha") }}</p>

          <div class="set-group">
            <h3>{{ $t("settings.theme_default") }}</h3>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.follow_system_theme") }}</b>
                <span>{{ $t("settings.follow_system_theme_hint") }}</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: ui.themeMode === 'system' }"
                  type="button"
                  role="switch"
                  :aria-checked="ui.themeMode === 'system'"
                  :aria-label="$t('settings.follow_system_theme')"
                  @click="onThemeMode(ui.themeMode === 'system' ? 'manual' : 'system')"
                ></button>
              </div>
            </div>

            <div class="theme-grid">
              <button
                v-for="theme in ui.themes"
                :key="theme.id"
                class="theme-card"
                :class="{ active: ui.theme === theme.id }"
                type="button"
                :data-tip="$t('settings.switch_theme_tip', { name: $t(themeKey(theme.id)) })"
                @click="pickTheme(theme.id)"
              :aria-label="$t('settings.switch_theme_tip', { name: $t(themeKey(theme.id)) })">
                <div class="theme-swatch">
                  <i v-for="c in theme.colors" :key="c" :style="{ background: c }"></i>
                </div>
                <div class="tc-name">
                  {{ $t(themeKey(theme.id)) }}
                  <AppIcon v-if="ui.theme === theme.id" name="check" :size="12" />
                </div>
              </button>
            </div>
          </div>

          <div class="set-group">
            <h3>{{ $t("settings.layout") }}</h3>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.information_density") }}</b><span>{{ $t("settings.affects_list_row_height_and_inner_margin") }}</span></div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    v-for="d in densityOptions"
                    :key="d.id"
                    type="button"
                    :class="{ active: ui.density === d.id }"
                    :data-tip="$t('settings.density_tip', { label: $t(d.key) })"
                    @click="pickDensity(d.id)"
              :aria-label="$t('settings.density_tip', { label: $t(d.key) })">
                    {{ $t(d.key) }}
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.font_size") }}</b><span>{{ $t("settings.font_size_of_interface_and_content") }}</span></div>
              <div class="sr-ctl">
                <select
                  :value="ui.fontSize"
                  class="input font-size-select"
                  :aria-label="$t('settings.font_size')"
                  @change="onFontSize"
                >
                  <option v-for="size in fontOptions" :key="size" :value="size">{{ size }} px</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.interface_animation") }}</b><span>{{ $t("settings.transition_between_list_drawer_and_pop_up_layer") }}</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: ui.motion }"
                  type="button"
                  role="switch"
                  :aria-checked="ui.motion"
                  :aria-label="$t('settings.interface_animation')"
                  @click="onMotion"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.dialog_mode") }}</b>
                <span>{{ $t("settings.applies_to_every_dialog_details_info_panels_add_dialogs_confirma") }}</span>
              </div>
              <div class="sr-ctl">
                <div class="seg" role="group" :aria-label="$t('settings.dialog_mode')">
                  <button
                    v-for="m in dialogModeOptions"
                    :key="m.id"
                    :class="{ active: ui.dialogMode === m.id }"
                    type="button"
                    :data-tip="$t(m.hintKey)"
                    :aria-pressed="ui.dialogMode === m.id"
                    @click="pickDialogMode(m.id)"
                  >{{ $t(m.key) }}</button>
                </div>
              </div>
            </div>

          </div>

          <div class="set-group">
            <h3>{{ $t("settings.menu_order") }}</h3>
            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.menu_order_reset") }}</b>
                <span>{{ $t("settings.menu_order_reset_hint") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" @click="resetMenuOrder">
                  {{ $t("settings.menu_order_reset_action") }}
                </button>
              </div>
            </div>
          </div>
        
</template>
