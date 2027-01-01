<script setup lang="ts">
import { t } from "@/i18n";

import { computed, inject, onMounted, ref } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
import {
  cleanupBackups,
  clearLogs,
  defaultPromptRoot,
  exportBackupToFolder,
  getStorageUsage,
  pickDirectory,
  serviceErrorText,
  type StorageUsageDTO,
} from "@/services/vault";
const { ui, settings, repoPath, appDir, dbFile, trashStats, formatBytes, openDir, importBackup, exportBackup, exportDiagnostics, rebuildIndex, openTrash, emptyTrash, save } = inject<SettingsContext>("settingsCtx")!;

const clearLogsOpen = ref(false);
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => clearLogsOpen.value), modalEl);
const includeErrorLog = ref(false);
const clearingLogs = ref(false);

const saveLogRetention = () => {
  const days = Math.min(30, Math.max(1, Math.round(Number(settings.logRetentionDays) || 3)));
  settings.logRetentionDays = days;
  void save(t("settings.saved_log_retention_days"));
};

/** 回收站保留天数：0 表示永久保留，上限一年。 */
const saveTrashRetention = () => {
  const days = Math.min(365, Math.max(0, Math.round(Number(settings.trashRetentionDays) || 0)));
  settings.trashRetentionDays = days;
  void save(t("settings.saved_trash_retention_days"));
};

/** 每天首次启动自动备份：没有备份目录时开关不可用。 */
const toggleAutoBackup = () => {
  if (!settings.backupDir) {
    ui.toast(t("settings.set_the_backup_directory_first"), "warn");
    return;
  }
  settings.autoBackupDaily = !settings.autoBackupDaily;
  void save(t(settings.autoBackupDaily ? "settings.auto_backup_on" : "settings.auto_backup_off"));
};

/* ---------- 存储占用 ---------- */
const storage = ref<StorageUsageDTO | null>(null);
const storageLoading = ref(false);
const loadStorage = async () => {
  if (storageLoading.value) return;
  storageLoading.value = true;
  try {
    storage.value = await getStorageUsage();
  } finally {
    storageLoading.value = false;
  }
};
onMounted(loadStorage);

/** 目录与份数都走同一次保存；份数先夹回 1-100，避免留空写出 0。 */
const saveBackup = () => {
  const keep = Math.min(100, Math.max(1, Math.round(Number(settings.backupKeep) || 10)));
  settings.backupKeep = keep;
  void save(t("settings.saved_backup_settings"));
};

/** 打开系统目录选择器；取消时选择器返回空串，保持原值不变。 */
const chooseBackupDir = async () => {
  const picked = await pickDirectory("backup");
  if (picked === null) {
    ui.toast(t("settings.picker_failed", { error: serviceErrorText(t("settings.desktop_app_only")) }), "warn");
    return;
  }
  if (!picked) return;
  settings.backupDir = picked;
  saveBackup();
};

const clearBackupDir = () => {
  if (!settings.backupDir) return;
  settings.backupDir = "";
  saveBackup();
};

const pickPromptRoot = async () => {
  const picked = await pickDirectory("prompt");
  if (picked === null) {
    ui.toast(t("settings.picker_failed", { error: serviceErrorText(t("settings.desktop_app_only")) }), "warn");
    return;
  }
  if (!picked) return;
  settings.promptRoot = picked;
  void save(t("settings.saved_prompt_directory"));
};

const resetPromptRoot = async () => {
  const root = await defaultPromptRoot();
  if (!root) {
    ui.toast(t("settings.default_dir_failed", { error: serviceErrorText(t("settings.desktop_app_only")) }), "warn");
    return;
  }
  if (root === settings.promptRoot) return;
  settings.promptRoot = root;
  void save(t("settings.saved_prompt_directory"));
};

const backingUp = ref(false);

/** 立刻往「备份目录」写一份，并按保留份数清理旧包。 */
const runAutoBackup = async () => {
  if (backingUp.value) return;
  const dir = settings.backupDir.trim();
  if (!dir) {
    ui.toast(t("settings.set_the_backup_directory_first"), "warn");
    return;
  }
  backingUp.value = true;
  try {
    // 先落盘：cleanupBackups 读的是已保存的配置，没存上就直接停，
    // 否则会出现「保存失败」和「备份已保存」两条互相矛盾的提示。
    if (!(await save(t("settings.saved_backup_settings")))) return;
    const result = await exportBackupToFolder(dir);
    if (!result) {
      ui.toast(t("settings.backup_failed", { error: serviceErrorText(t("settings.check_directory_permissions")) }), "warn");
      return;
    }
    if (result.canceled) return;
    const cleaned = await cleanupBackups();
    ui.toast(
      cleaned ? t("settings.backup_saved_cleaned", { count: cleaned }) : t("settings.backup_saved"),
      "ok",
    );
  } finally {
    backingUp.value = false;
  }
};

const openClearLogs = () => {
  includeErrorLog.value = false;
  clearLogsOpen.value = true;
};

const toggleModule = (key: "disableRecommend" | "disablePromptTips") => {
  settings[key] = !settings[key];
  void save();
};

const confirmClearLogs = async () => {
  if (clearingLogs.value) return;
  clearingLogs.value = true;
  try {
    const result = await clearLogs({ includeErrors: includeErrorLog.value });
    if (!result) {
      ui.toast(t("settings.failed_to_clear_logs_backend_unavailable"), "warn");
      return;
    }
    const failed = result.failed?.length ?? 0;
    ui.toast(
      failed ? t("settings.logs_cleared_partial", { cleared: result.removed, failed }) : t("settings.logs_cleared", { count: result.removed }),
      failed ? "warn" : "ok",
    );
    clearLogsOpen.value = false;
  } finally {
    clearingLogs.value = false;
  }
};
</script>

<template>
          <h2>{{ $t("settings.data_and_backup") }}</h2>
          <p>{{ $t("settings.the_file_system_is_the_only_source_of_truth_and_the_database_can") }}</p>

          <div class="set-group">
            <h3>{{ $t("settings.module_visibility") }}</h3>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.disable_skill_recommendations") }}</b>
                <span>{{ $t("settings.hide_resource_recommend") }}</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: settings.disableRecommend }"
                  type="button"
                  role="switch"
                  :aria-checked="settings.disableRecommend"
                  :aria-label="$t('settings.disable_skill_recommendations')"
                  @click="toggleModule('disableRecommend')"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.disable_prompt_tips") }}</b>
                <span>{{ $t("settings.hide_prompt_tips") }}</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: settings.disablePromptTips }"
                  type="button"
                  role="switch"
                  :aria-checked="settings.disablePromptTips"
                  :aria-label="$t('settings.disable_prompt_tips')"
                  @click="toggleModule('disablePromptTips')"
                ></button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.skill_catalog") }}</b>
                <span class="mono path-mono">{{ repoPath }}</span>
                <span class="path-note">{{ $t("settings.fixed_path_only_store_the_skill_itself") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.open_the_skill_directory_in_the_resource_manager')" @click="openDir('skills')">
                  {{ $t("settings.open_directory") }}
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.application_data_directory") }}</b>
                <span class="mono path-mono">{{ appDir }}</span>
                <span class="path-note">{{ $t("settings.configuration_database_cache_logs_recycle_bin_and_snapshots_are_") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.open_the_application_data_directory_in_the_resource_manager')" @click="openDir('data')">
                  {{ $t("settings.open_directory") }}
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.database") }}</b>
                <span class="mono path-mono">{{ dbFile }}</span>
                <span class="path-note">{{ $t("settings.sqlite_schema_11_can_be_deleted_and_rebuilt_at_any_time") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.rebuilding_the_index_will_rescan_the_skill_directory_and_backfil')" @click="rebuildIndex">
                  <AppIcon name="refresh" :size="13" /> {{ $t("settings.rebuild") }}
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.storage_usage") }}</b>
                <span>{{ $t("settings.storage_usage_hint") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :disabled="storageLoading" @click="loadStorage">
                  <AppIcon name="refresh" :size="13" /> {{ $t("settings.refresh") }}
                </button>
              </div>
            </div>

            <div v-if="storage?.portable" class="storage-portable">
              <AppIcon name="folder" :size="12" />
              <b>{{ $t("settings.portable_mode") }}</b>
              <span>{{ $t("settings.portable_mode_hint") }}</span>
            </div>

            <div v-if="storage" class="storage-grid">
              <div class="storage-item"><span>{{ $t("settings.skill_catalog") }}</span><b>{{ formatBytes(storage.skills) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.prompt_directory") }}</span><b>{{ formatBytes(storage.prompts) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.trash") }}</span><b>{{ formatBytes(storage.trash) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.storage_cache") }}</span><b>{{ formatBytes(storage.cache) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.logs") }}</span><b>{{ formatBytes(storage.logs) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.storage_backups") }}</span><b>{{ formatBytes(storage.backups) }}</b></div>
              <div class="storage-item"><span>{{ $t("settings.database") }}</span><b>{{ formatBytes(storage.database) }}</b></div>
              <div class="storage-item total"><span>{{ $t("settings.storage_total") }}</span><b>{{ formatBytes(storage.total) }}</b></div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.prompt_directory") }}</b><span>{{ $t("settings.create_a_new_category_in_this_directory_according_to_the_categor") }}</span></div>
              <div class="sr-ctl">
                <input
                  v-model="settings.promptRoot"
                  class="input mono prompt-root"
                  :aria-label="$t('settings.prompt_directory')"
                  @change="save(t('settings.saved_prompt_directory'))"
                />
                <button class="btn sm" type="button" :data-tip="$t('settings.choose_prompt_directory')" @click="pickPromptRoot">{{ $t("settings.select") }}</button>
                <button class="btn sm" type="button" :data-tip="$t('settings.restore_default_prompt_directory')" @click="resetPromptRoot">{{ $t("settings.default") }}</button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.trash") }}</b><span>{{ $t("settings.trash_summary", { count: trashStats.count, size: formatBytes(trashStats.bytes) }) }}</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.view_and_restore_recycle_bin_entries')" @click="openTrash">{{ $t("settings.administration") }}</button>
                <button class="btn sm" type="button" @click="emptyTrash">{{ $t("settings.clear") }}</button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.trash_retention") }}</b>
                <span>{{ $t("settings.trash_retention_hint") }}</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model.number="settings.trashRetentionDays"
                  class="input log-days"
                  type="number"
                  min="0"
                  max="365"
                  :aria-label="$t('settings.trash_retention_days')"
                  @change="saveTrashRetention"
                />
                <span class="muted">{{ $t("settings.days") }}</span>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.backup") }}</b>
                <span>{{ $t("settings.export_configurations_tags_notes_and_lists_without_skill_text") }}</span>
                <span class="sr-note">{{ $t("settings.backup_excludes_attachments") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.import_backup_it_will_take_effect_after_restarting_the_applicati')" @click="importBackup">{{ $t("settings.import_backup") }}</button>
                <button class="btn sm" type="button" :data-tip="$t('settings.export_a_backup_package_without_the_skill_body')" @click="exportBackup">
                  <AppIcon name="download" :size="13" /> {{ $t("settings.export") }}
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.backup_directory") }}</b>
                <span>{{ $t("settings.when_set_each_backup_is_written_to_this_directory_leave_it_empty") }}</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model="settings.backupDir"
                  class="input mono backup-dir"
                  type="text"
                  :placeholder="$t('settings.not_set')"
                  spellcheck="false"
                  :data-tip="$t('settings.a_directory_inside_the_app_data_or_the_skill_vault_is_rejected')"
                  @change="saveBackup"
                />
                <button class="btn sm" type="button" :data-tip="$t('settings.pick_a_location_with_the_system_folder_picker')" @click="chooseBackupDir">
                  <AppIcon name="folder" :size="13" /> {{ $t("settings.select") }}
                </button>
                <button
                  class="btn sm"
                  type="button"
                  :disabled="!settings.backupDir"
                  :data-tip="$t('settings.clearing_this_disables_automatic_backups_manual_export_is_unaffe')"
                  @click="clearBackupDir"
                >
                  {{ $t("settings.clear") }}
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.auto_backup_daily") }}</b>
                <span>{{ $t("settings.auto_backup_daily_hint") }}</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: settings.autoBackupDaily }"
                  type="button"
                  role="switch"
                  :aria-checked="settings.autoBackupDaily"
                  :aria-label="$t('settings.auto_backup_daily')"
                  :disabled="!settings.backupDir"
                  :data-tip="settings.backupDir ? $t('settings.auto_backup_daily') : $t('settings.set_the_backup_directory_first')"
                  @click="toggleAutoBackup"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.copies_to_keep") }}</b>
                <span>{{ $t("settings.when_the_directory_holds_more_backups_than_this_the_oldest_ones_") }}</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model.number="settings.backupKeep"
                  class="input mono backup-keep"
                  type="number"
                  min="1"
                  max="100"
                  :data-tip="$t('settings.1_100_copies')"
                  @change="saveBackup"
                />
                <button class="btn sm" type="button" :data-tip="$t('settings.back_up_to_the_directory_above_and_remove_copies_beyond_the_keep')" @click="runAutoBackup">
                  <AppIcon name="download" :size="13" /> {{ $t("settings.back_up_now") }}
                </button>
              </div>
            </div>

          </div>

          <div class="set-group">
            <h3>{{ $t("settings.logs") }}</h3>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.log_retention") }}</b>
                <span>{{ $t("settings.remove_logs_older_than_this_many_days_on_next_startup_default_3_") }}</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model.number="settings.logRetentionDays"
                  class="input log-days"
                  type="number"
                  min="1"
                  max="30"
                  :aria-label="$t('settings.log_retention_days')"
                  @change="saveLogRetention"
                />
                <span class="muted">{{ $t("settings.days") }}</span>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>{{ $t("settings.clear_logs") }}</b>
                <span>{{ $t("settings.delete_application_logs_optionally_delete_the_error_log_as_well") }}</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.clear_log_files')" @click="openClearLogs">
                  <AppIcon name="trash" :size="13" /> {{ $t("settings.clear_logs") }}
                </button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>{{ $t("settings.diagnosis") }}</h3>

            <div class="set-row">
              <div class="sr-text"><b>{{ $t("settings.export_diagnostic_package") }}</b><span>{{ $t("settings.logs_system_information_and_recent_operations_used_to_submit_iss") }}</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" :data-tip="$t('settings.export_desensitization_configuration_logs_environment_and_databa')" @click="exportDiagnostics">
                  <AppIcon name="package" :size="13" /> {{ $t("settings.export") }}
                </button>
              </div>
            </div>
          </div>

          <Teleport to="body">
            <div v-if="clearLogsOpen" class="overlay" role="presentation">
              <section ref="modalEl" tabindex="-1" class="modal log-clear-modal" role="alertdialog" aria-modal="true" aria-labelledby="clear-logs-title">
                <div class="modal-head">
                  <div>
                    <h3 id="clear-logs-title">{{ $t("settings.clear_logs") }}</h3>
                    <p>{{ $t("settings.delete_existing_log_files_in_the_log_directory") }}</p>
                  </div>
                  <button class="icon-btn" type="button" :disabled="clearingLogs" :aria-label="$t('settings.close')" @click="clearLogsOpen = false">
                    <AppIcon name="x" :size="16" />
                  </button>
                </div>
                <div class="modal-body modal-body-tight">
                  <label class="log-clear-check">
                    <input v-model="includeErrorLog" type="checkbox" :disabled="clearingLogs" />
                    <span>{{ $t("settings.also_delete_the_error_log") }} <code>error.log</code></span>
                  </label>
                  <p class="hint">
                    {{ includeErrorLog ? $t("settings.clear_logs_with_errors") : $t("settings.clear_logs_default") }}
                  </p>
                </div>
                <div class="modal-foot">
                  <div class="grow"></div>
                  <button class="btn" type="button" :disabled="clearingLogs" @click="clearLogsOpen = false">{{ $t("settings.cancel") }}</button>
                  <button class="btn danger" type="button" :disabled="clearingLogs" @click="confirmClearLogs">
                    {{ clearingLogs ? $t("settings.clearing") : $t("settings.clear") }}
                  </button>
                </div>
              </section>
            </div>
          </Teleport>
        
</template>

<style scoped>
.log-days {
  width: 68px;
  text-align: center;
}

.sr-ctl .muted {
  font-size: 11px;
}

/* 备份说明的第二行：备份不包括附件类资源 */
.sr-note {
  display: block;
  font-size: 11px;
  color: var(--text-3);
  margin-top: 1px;
}

.log-clear-check {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--text-2);
  font-size: 12px;
  cursor: pointer;
}

.log-clear-check code {
  font-family: var(--mono);
  font-size: 11px;
}

/* 便携模式说明：只有 portable.txt 存在时才出现。 */
.storage-portable {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 10px;
  padding: 7px 10px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--accent-soft);
  font-size: 11px;
  color: var(--text-2);
}

.storage-portable b {
  color: var(--accent);
}

.storage-portable span {
  color: var(--text-3);
}

/* 存储占用：两列紧凑网格，合计一行加粗。 */
.storage-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 6px 18px;
  padding: 10px 14px 12px;
  border-top: 1px dashed var(--border-soft);
}

.storage-item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  font-size: 12px;
  color: var(--text-2);
}

.storage-item b {
  font-family: var(--mono);
  font-size: 11.5px;
  color: var(--text);
  font-weight: 650;
}

.storage-item.total {
  border-top: 1px solid var(--border-soft);
  padding-top: 6px;
  color: var(--text);
}

.storage-item.total b {
  color: var(--accent);
}
</style>
