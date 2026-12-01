<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
import AppIcon from "@/components/AppIcon.vue";
const { settings, repoPath, appDir, dbFile, trashStats, formatBytes, openDir, importBackup, exportBackup, exportDiagnostics, rebuildIndex, openTrash, emptyTrash, save } = inject<SettingsContext>("settingsCtx")!;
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
        
</template>
