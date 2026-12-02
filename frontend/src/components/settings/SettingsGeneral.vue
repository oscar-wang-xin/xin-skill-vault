<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
import { setLocale } from "@/lib/i18n";
const { settings, toggles, startupOptions, closeOptions, shortcuts, save, flip } = inject<SettingsContext>("settingsCtx")!;

const applyLanguage = () => {
  setLocale(settings.language);
  save("已保存 · 语言");
};
</script>

<template>
          <h2>通用</h2>
          <p>启动行为、语言与更新。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text"><b>语言</b><span>界面支持简体中文和英文，切换后立即生效</span></div>
              <div class="sr-ctl">
                <select
                  v-model="settings.language"
                  class="input language-select"
                  data-i18n-skip
                  aria-label="界面语言"
                  @change="applyLanguage"
                >
                  <option value="zh">简体中文</option>
                  <option value="en">English</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>启动行为</b><span>打开程序时如何出现</span></div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    v-for="opt in startupOptions"
                    :key="opt.id"
                    type="button"
                    :class="{ active: settings.startup === opt.id }"
                    @click="settings.startup = opt.id; save('已保存 · 启动行为')"
                  >{{ opt.label }}</button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>关闭行为</b>
                <span>点窗口关闭按钮时；选择「每次询问」可重新弹出关闭确认</span>
              </div>
              <div class="sr-ctl">
                <select
                  v-model="settings.close"
                  class="input close-select"
                  aria-label="关闭行为"
                  @change="save('已保存 · 关闭行为')"
                >
                  <option v-for="opt in closeOptions" :key="opt.id" :value="opt.id">{{ opt.label }}</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>自动检查更新</b><span>仅提示，不自动安装</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: toggles.autoUpdate }"
                  type="button"
                  role="switch"
                  :aria-checked="toggles.autoUpdate"
                  aria-label="自动检查更新"
                  @click="flip('autoUpdate', '自动检查更新')"
                ></button>
              </div>
            </div>

          </div>

          <div class="set-group">
            <h3>快捷键</h3>
            <div v-for="row in shortcuts" :key="row.action" class="set-row">
              <div class="sr-text"><b>{{ row.action }}</b></div>
              <div class="sr-ctl">
                <span v-for="key in row.keys" :key="key" class="kbd">{{ key }}</span>
              </div>
            </div>
          </div>
        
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
