<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import { translateText } from "@/lib/i18n";
const { ui, densityOptions, fontOptions, pickTheme, pickDensity, onFontSize, onMotion, dialogModeOptions, pickDialogMode } =
  inject<SettingsContext>("settingsCtx")!;
</script>

<template>
          <h2>外观</h2>
          <p>默认浅色主题，强调色与背景会一起变化。</p>

          <div class="set-group">
            <h3>主题预设</h3>
            <div class="theme-grid">
              <button
                v-for="t in ui.themes"
                :key="t.id"
                class="theme-card"
                :class="{ active: ui.theme === t.id }"
                type="button"
                :data-tip="translateText(`切换到「${translateText(t.name)}」主题`)"
                @click="pickTheme(t.id, t.name)"
              :aria-label="translateText(`切换到「${translateText(t.name)}」主题`)">
                <div class="theme-swatch">
                  <i v-for="c in t.colors" :key="c" :style="{ background: c }"></i>
                </div>
                <div class="tc-name">
                  {{ translateText(t.name) }}
                  <AppIcon v-if="ui.theme === t.id" name="check" :size="12" />
                </div>
              </button>
            </div>
          </div>

          <div class="set-group">
            <h3>布局</h3>

            <div class="set-row">
              <div class="sr-text"><b>信息密度</b><span>影响列表行高与内边距</span></div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    v-for="d in densityOptions"
                    :key="d.id"
                    type="button"
                    :class="{ active: ui.density === d.id }"
                    :data-tip="`信息密度：${d.label}`"
                    @click="pickDensity(d.id)"
              :aria-label="`信息密度：${d.label}`">
                    {{ d.label }}
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>字体大小</b><span>界面和内容的字体大小</span></div>
              <div class="sr-ctl">
                <select
                  :value="ui.fontSize"
                  class="input font-size-select"
                  aria-label="字体大小"
                  @change="onFontSize"
                >
                  <option v-for="size in fontOptions" :key="size" :value="size">{{ size }} px</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>界面动效</b><span>列表、抽屉与弹层的过渡</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: ui.motion }"
                  type="button"
                  role="switch"
                  :aria-checked="ui.motion"
                  aria-label="界面动效"
                  @click="onMotion"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>弹窗模式</b>
                <span>作用于全部弹窗：详情窗、信息窗、添加窗、确认框等</span>
              </div>
              <div class="sr-ctl">
                <div class="seg" role="group" aria-label="弹窗模式">
                  <button
                    v-for="m in dialogModeOptions"
                    :key="m.id"
                    :class="{ active: ui.dialogMode === m.id }"
                    type="button"
                    :data-tip="m.hint"
                    :aria-pressed="ui.dialogMode === m.id"
                    @click="pickDialogMode(m.id)"
                  >{{ m.label }}</button>
                </div>
              </div>
            </div>

          </div>
        
</template>
