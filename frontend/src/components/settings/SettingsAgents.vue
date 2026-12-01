<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
import AgentDirsPanel from "@/components/AgentDirsPanel.vue";
const { settings, save } = inject<SettingsContext>("settingsCtx")!;
</script>

<template>
          <h2>Agent</h2>
          <p>预置常见的 Agent 与技能目录；「扫描本机」按这份清单检查是否已安装。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>Agent 技能导入方式</b>
                <span>把 Agent 目录里的技能导入技能库时，处理原目录的方式</span>
              </div>
              <div class="sr-ctl">
                <select
                  v-model="settings.agentImportMode"
                  class="input mode-select"
                  aria-label="Agent 技能导入方式"
                  @change="save('已保存 · Agent 导入方式')"
                >
                  <option value="ask">每次询问</option>
                  <option value="keep">保留原 Skill</option>
                  <option value="link">替换成资源库链接</option>
                </select>
              </div>
            </div>
          </div>

          <AgentDirsPanel />
        
</template>
