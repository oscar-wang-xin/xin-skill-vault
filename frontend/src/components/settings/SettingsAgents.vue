<script setup lang="ts">

import { inject } from "vue";
import type { SettingsContext } from "./context";
import AgentDirsPanel from "@/components/AgentDirsPanel.vue";
const { settings, save } = inject<SettingsContext>("settingsCtx")!;
</script>

<template>
          <h2>Agent</h2>
          <p>{{ $t("settings.preset_common_agent_and_skill_directories_scan_this_machine_chec") }}</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.agent_skill_import_method") }}</b>
                <span>{{ $t("settings.how_to_process_the_original_directory_when_importing_skills_in_t") }}</span>
              </div>
              <div class="sr-ctl">
                <select
                  v-model="settings.agentImportMode"
                  class="input mode-select"
                  :aria-label="$t('settings.agent_skill_import_method')"
                  @change="void save($t('settings.saved_agent_import'))"
                >
                  <option value="ask">{{ $t("settings.ask_each_time") }}</option>
                  <option value="keep">{{ $t("settings.keep_the_original_skill") }}</option>
                  <option value="link">{{ $t("settings.replace_with_resource_library_link") }}</option>
                </select>
              </div>
            </div>
          </div>

          <AgentDirsPanel />
        
</template>
