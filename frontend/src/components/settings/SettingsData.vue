<script setup lang="ts">
import { inject, ref } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
import { clearLogs } from "@/services/vault";
const { ui, settings, repoPath, appDir, dbFile, trashStats, formatBytes, openDir, importBackup, exportBackup, exportDiagnostics, rebuildIndex, openTrash, emptyTrash, save } = inject<SettingsContext>("settingsCtx")!;

const clearLogsOpen = ref(false);
const includeErrorLog = ref(false);
const clearingLogs = ref(false);

const saveLogRetention = () => {
  const days = Math.min(30, Math.max(1, Math.round(Number(settings.logRetentionDays) || 3)));
  settings.logRetentionDays = days;
  void save("已保存 · 日志保留天数");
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
