<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
const { settings, toggles, startupOptions, closeOptions, shortcuts, save, flip } = inject<SettingsContext>("settingsCtx")!;
</script>

<template>
          <h2>通用</h2>
          <p>启动行为、语言与更新。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text"><b>语言</b><span>当前版本仅提供简体中文；多语言在后续版本接入</span></div>
              <div class="sr-ctl"><span class="badge outline">简体中文</span></div>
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
