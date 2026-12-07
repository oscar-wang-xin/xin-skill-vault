<script setup lang="ts">
import { inject, ref } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import { cleanupBackups, clearLogs, exportBackupToFolder, pickDirectory, serviceErrorText } from "@/services/vault";
const { ui, settings, repoPath, appDir, dbFile, trashStats, formatBytes, openDir, importBackup, exportBackup, exportDiagnostics, rebuildIndex, openTrash, emptyTrash, save } = inject<SettingsContext>("settingsCtx")!;

const clearLogsOpen = ref(false);
const includeErrorLog = ref(false);
const clearingLogs = ref(false);

const saveLogRetention = () => {
  const days = Math.min(30, Math.max(1, Math.round(Number(settings.logRetentionDays) || 3)));
  settings.logRetentionDays = days;
  void save("已保存 · 日志保留天数");
};

/** 目录与份数都走同一次保存；份数先夹回 1-100，避免留空写出 0。 */
const saveBackup = () => {
  const keep = Math.min(100, Math.max(1, Math.round(Number(settings.backupKeep) || 10)));
  settings.backupKeep = keep;
  void save("已保存 · 备份设置");
};

/** 打开系统目录选择器；取消时选择器返回空串，保持原值不变。 */
const chooseBackupDir = async () => {
  const picked = await pickDirectory("backup");
  if (picked === null) {
    ui.toast(`无法打开目录选择器：${serviceErrorText("仅桌面端可用")}`, "warn");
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

const backingUp = ref(false);

/** 立刻往「备份目录」写一份，并按保留份数清理旧包。 */
const runAutoBackup = async () => {
  if (backingUp.value) return;
  const dir = settings.backupDir.trim();
  if (!dir) {
    ui.toast("请先填写备份目录", "warn");
    return;
  }
  backingUp.value = true;
  try {
    // 先落盘：cleanupBackups 读的是已保存的配置，没存上就直接停，
    // 否则会出现「保存失败」和「备份已保存」两条互相矛盾的提示。
    if (!(await save("已保存 · 备份设置"))) return;
    const result = await exportBackupToFolder(dir);
    if (!result) {
      ui.toast(`备份失败：${serviceErrorText("请检查目录权限")}`, "warn");
      return;
    }
    if (result.canceled) return;
    const cleaned = await cleanupBackups();
    ui.toast(
      cleaned ? `备份已保存，清理了 ${cleaned} 份旧包` : "备份已保存",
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

const confirmClearLogs = async () => {
  if (clearingLogs.value) return;
  clearingLogs.value = true;
  try {
    const result = await clearLogs({ includeErrors: includeErrorLog.value });
    if (!result) {
      ui.toast("清除日志失败：后端不可用", "warn");
      return;
    }
    const failed = result.failed?.length ?? 0;
    ui.toast(
      failed ? `已清除 ${result.removed} 个日志，${failed} 个失败` : `已清除 ${result.removed} 个日志`,
      failed ? "warn" : "ok",
    );
    clearLogsOpen.value = false;
  } finally {
    clearingLogs.value = false;
  }
};
</script>

<template>
          <h2>数据与备份</h2>
          <p>文件系统是唯一事实来源，数据库可随时重建。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>技能目录</b>
                <span class="mono path-mono">{{ repoPath }}</span>
                <span class="path-note">固定路径 · 只存放技能本体</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="在资源管理器中打开技能目录" @click="openDir('skills')">
                  打开目录
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>应用数据目录</b>
                <span class="mono path-mono">{{ appDir }}</span>
                <span class="path-note">配置、数据库、缓存、日志、回收站与快照都在这里</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="在资源管理器中打开应用数据目录" @click="openDir('data')">
                  打开目录
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>数据库</b>
                <span class="mono path-mono">{{ dbFile }}</span>
                <span class="path-note">SQLite · schema 11 · 可随时删除重建</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="重建索引会重新扫描技能目录并回填数据库" @click="rebuildIndex">
                  <AppIcon name="refresh" :size="13" /> 重建
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>提示词根目录</b><span>新分类在此目录下按分类名建目录 · 默认 ~/.xin/prompts</span></div>
              <div class="sr-ctl">
                <input
                  v-model="settings.promptRoot"
                  class="input mono prompt-root"
                  aria-label="提示词分类根目录"
                  @change="save('已保存 · 提示词根目录')"
                />
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>回收站</b><span>不会自动删除 · 当前 {{ trashStats.count }} 项 · {{ formatBytes(trashStats.bytes) }}</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="查看并恢复回收站条目" @click="openTrash">管理</button>
                <button class="btn sm" type="button" @click="emptyTrash">清空</button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>备份</b><span>导出配置、标签、笔记与清单（不含技能正文）</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="导入备份；重启应用后生效" @click="importBackup">导入备份</button>
                <button class="btn sm" type="button" data-tip="导出一份不含技能正文的备份包" @click="exportBackup">
                  <AppIcon name="download" :size="13" /> 导出
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>备份目录</b>
                <span>填写后每次备份写到该目录；留空则只用上面的手动导出</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model="settings.backupDir"
                  class="input mono backup-dir"
                  type="text"
                  placeholder="未设置"
                  spellcheck="false"
                  data-tip="放在应用数据或技能库内的目录会被拒绝"
                  @change="saveBackup"
                />
                <button class="btn sm" type="button" data-tip="从系统目录选择器挑一个位置" @click="chooseBackupDir">
                  <AppIcon name="folder" :size="13" /> 选择
                </button>
                <button
                  class="btn sm"
                  type="button"
                  :disabled="!settings.backupDir"
                  data-tip="清空后不再自动备份，手动导出不受影响"
                  @click="clearBackupDir"
                >
                  清空
                </button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>保留份数</b>
                <span>目录里的备份超过这个数量时，从最旧的开始清理</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model.number="settings.backupKeep"
                  class="input mono backup-keep"
                  type="number"
                  min="1"
                  max="100"
                  data-tip="1 - 100 份"
                  @change="saveBackup"
                />
                <button class="btn sm" type="button" data-tip="备份到上面的目录，并清理超出保留份数的旧包" @click="runAutoBackup">
                  <AppIcon name="download" :size="13" /> 立即备份
                </button>
              </div>
            </div>

          </div>

          <div class="set-group">
            <h3>日志</h3>

            <div class="set-row">
              <div class="sr-text">
                <b>日志保留</b>
                <span>下次启动时清理超过该天数的日志 · 默认 3 天，最多 30 天</span>
              </div>
              <div class="sr-ctl">
                <input
                  v-model.number="settings.logRetentionDays"
                  class="input log-days"
                  type="number"
                  min="1"
                  max="30"
                  aria-label="日志保留天数"
                  @change="saveLogRetention"
                />
                <span class="muted">天</span>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>清除日志</b>
                <span>删除应用日志；可选择是否同时删除错误日志</span>
              </div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="清除日志文件" @click="openClearLogs">
                  <AppIcon name="trash" :size="13" /> 清除日志
                </button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>诊断</h3>

            <div class="set-row">
              <div class="sr-text"><b>导出诊断包</b><span>日志、系统信息与最近操作，用于提交 Issue</span></div>
              <div class="sr-ctl">
                <button class="btn sm" type="button" data-tip="导出脱敏配置、日志、环境与数据库统计" @click="exportDiagnostics">
                  <AppIcon name="package" :size="13" /> 导出
                </button>
              </div>
            </div>
          </div>

          <Teleport to="body">
            <div v-if="clearLogsOpen" class="overlay" role="presentation">
              <section class="modal log-clear-modal" role="alertdialog" aria-modal="true" aria-labelledby="clear-logs-title">
                <div class="modal-head">
                  <div>
                    <h3 id="clear-logs-title">清除日志</h3>
                    <p>删除日志目录中的现有日志文件。</p>
                  </div>
                  <button class="icon-btn" type="button" :disabled="clearingLogs" aria-label="关闭" @click="clearLogsOpen = false">
                    <AppIcon name="x" :size="16" />
                  </button>
                </div>
                <div class="modal-body modal-body-tight">
                  <label class="log-clear-check">
                    <input v-model="includeErrorLog" type="checkbox" :disabled="clearingLogs" />
                    <span>同时删除错误日志 <code>error.log</code></span>
                  </label>
                  <p class="hint">
                    {{ includeErrorLog ? "会删除所有日志，包括错误日志。" : "默认保留错误日志，只清理普通应用日志。" }}
                  </p>
                </div>
                <div class="modal-foot">
                  <div class="grow"></div>
                  <button class="btn" type="button" :disabled="clearingLogs" @click="clearLogsOpen = false">取消</button>
                  <button class="btn danger" type="button" :disabled="clearingLogs" @click="confirmClearLogs">
                    {{ clearingLogs ? "清除中…" : "清除" }}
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
</style>
