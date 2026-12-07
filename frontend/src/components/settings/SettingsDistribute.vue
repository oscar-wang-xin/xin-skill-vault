<script setup lang="ts">
import { t } from "@/i18n";

import { inject } from "vue";
import type { SettingsContext } from "./context";
const { settings, toggles, save, vault, pickLinkMode, flip } = inject<SettingsContext>("settingsCtx")!;

const toggleImportLink = () => {
  settings.agentImportMode = settings.agentImportMode === "link" ? "keep" : "link";
  save(settings.agentImportMode === "link" ? t("settings.saved_point_to_the_warehouse_after_import") : t("settings.saved_keep_the_original_skill"));
};
</script>

<template>
          <h2>{{ $t("settings.distribution_strategy") }}</h2>
          <p>{{ $t("settings.default_behavior_can_be_overridden_on_a_per_target_basis") }}</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.default_distribution_mode") }}</b><span>{{ $t("settings.the_recommended_link_method_saves_space_copying_will_generate_an") }}</span>
              </div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    type="button"
                    :class="{ active: settings.mode === 'link' }"
                    :data-tip="$t('settings.link_priority_use_junction_for_the_same_drive_letter_please_swit')"
                    @click="settings.mode = 'link'; save($t('settings.saved_link_prefer'))"
                  >
                    {{ $t("settings.links") }}
                  </button>
                  <button
                    type="button"
                    :class="{ active: settings.mode === 'copy' }"
                    :data-tip="$t('settings.forced_copy_no_link_is_created_suitable_for_target_directories_t')"
                    @click="settings.mode = 'copy'; save($t('settings.saved_copy_mode'))"
                  >
                    {{ $t("settings.copy") }}
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.point_to_the_warehouse_after_importing") }}</b>
                <span>{{ $t("settings.after_importing_an_agent_skill_successfully_replace_the_original") }}</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: settings.agentImportMode === 'link' }"
                  type="button"
                  role="switch"
                  :aria-checked="settings.agentImportMode === 'link'"
                  :aria-label="$t('settings.point_to_the_warehouse_after_importing')"
                  @click="toggleImportLink"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.link_mode") }}</b>
                <span v-if="settings.mode === 'copy'" class="muted">{{ $t("settings.currently_in_copy_mode_the_link_method_is_not_available") }}</span>
                <span v-else>{{ $t("settings.junction_only_supports_the_same_drive_letter_please_use_symlink_") }}</span>
              </div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    type="button"
                    :class="{ active: vault.linkMode === 'junction' }"
                    :disabled="settings.mode === 'copy'"
                    :data-tip="settings.mode === 'copy' ? $t('settings.link_tip_copy') : $t('settings.link_tip_junction')"
                    @click="pickLinkMode('junction')"
                  >
                    Junction
                  </button>
                  <button
                    type="button"
                    :class="{ active: vault.linkMode === 'symlink' }"
                    :disabled="settings.mode === 'copy'"
                    :data-tip="settings.mode === 'copy' ? $t('settings.link_tip_copy') : $t('settings.link_tip_symlink')"
                    @click="pickLinkMode('symlink')"
                  >
                    Symlink
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.same_name_conflict") }}</b><span>{{ $t("settings.when_the_target_already_has_a_skill_with_the_same_name") }}</span></div>
              <div class="sr-ctl">
                <select
                  v-model="settings.conflict"
                  class="input mode-select"
                  :aria-label="$t('settings.same_name_conflict')"
                  @change="save($t('settings.saved_conflict'))"
                >
                  <option value="ask">{{ $t("settings.ask") }}</option>
                  <option value="skip">{{ $t("settings.skip") }}</option>
                  <option value="overwrite">{{ $t("settings.overwrite_and_backup") }}</option>
                  <option value="rename">{{ $t("settings.rename") }}</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.target_modified_locally") }}</b><span>{{ $t("settings.when_repairing_first_back_up_the_target_and_then_overwrite_it_wi") }}</span></div>
              <div class="sr-ctl"><span class="badge outline">{{ $t("settings.subject_to_warehouse") }}</span></div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.stop_batch_distribution_on_failure") }}</b><span>{{ $t("settings.skip_remaining_targets_after_a_failure") }}</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: toggles.batchAbort }"
                  type="button"
                  role="switch"
                  :aria-checked="toggles.batchAbort"
                  :aria-label="$t('settings.stop_batch_distribution_on_failure')"
                  @click="flip('batchAbort', 'settings.batch_abort_label')"
                ></button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>{{ $t("settings.ignore_rules") }}</h3>
            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.scan_exclusions") }}</b><span>{{ $t("settings.separate_multiple_glob_patterns_with_commas_or_spaces") }}</span></div>
              <div class="sr-ctl">
                <input
                  v-model="settings.ignore"
                  class="input"
                  :aria-label="$t('settings.scan_exclusion_rules')"
                  @change="save($t('settings.saved_ignore_rules'))"
                />
              </div>
            </div>
          </div>
        
</template>
