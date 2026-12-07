<script setup lang="ts">
import { inject } from "vue";
import type { SettingsContext } from "./context";
const { settings, toggles, save, vault, pickLinkMode, flip } = inject<SettingsContext>("settingsCtx")!;

const toggleImportLink = () => {
  settings.agentImportMode = settings.agentImportMode === "link" ? "keep" : "link";
  save(settings.agentImportMode === "link" ? "已保存 · 导入后指向仓库" : "已保存 · 保留原 Skill");
};
</script>

<template>
          <h2>分发策略</h2>
          <p>默认行为可以按目标单独覆盖。</p>

          <div class="set-group">
            <div class="set-row">
              <div class="sr-text">
                <b>默认分发模式</b><span>推荐链接方式，更省空间；复制会生成独立副本，可能产生不同副本</span>
              </div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    type="button"
                    :class="{ active: settings.mode === 'link' }"
                    data-tip="链接优先：同盘符用 Junction，跨盘符请在下方切换 Symlink"
                    @click="settings.mode = 'link'; save('已保存 · 链接优先')"
                  >
                    链接
                  </button>
                  <button
                    type="button"
                    :class="{ active: settings.mode === 'copy' }"
                    data-tip="强制复制：不创建链接，适合目标目录不支持链接或需要独立副本"
                    @click="settings.mode = 'copy'; save('已保存 · 强制复制')"
                  >
                    复制
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>导入后指向仓库</b>
                <span>导入 Agent 技能成功后，把原 Skill 目录替换为指向技能库的链接；关闭则保留原目录</span>
              </div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: settings.agentImportMode === 'link' }"
                  type="button"
                  role="switch"
                  :aria-checked="settings.agentImportMode === 'link'"
                  aria-label="导入后指向仓库"
                  @click="toggleImportLink"
                ></button>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text">
                <b>链接方式</b>
                <span v-if="settings.mode === 'copy'" class="muted">当前为复制模式，链接方式不可用</span>
                <span v-else>Junction 仅支持同盘符；跨盘符请用 Symlink（需要系统授权）</span>
              </div>
              <div class="sr-ctl">
                <div class="seg">
                  <button
                    type="button"
                    :class="{ active: vault.linkMode === 'junction' }"
                    :disabled="settings.mode === 'copy'"
                    :data-tip="settings.mode === 'copy' ? '当前为复制模式，链接方式不适用；切回链接后可配置' : 'Windows Junction：同盘符内可用，无需管理员权限；不能跨盘符'"
                    @click="pickLinkMode('junction')"
                  >
                    Junction
                  </button>
                  <button
                    type="button"
                    :class="{ active: vault.linkMode === 'symlink' }"
                    :disabled="settings.mode === 'copy'"
                    :data-tip="settings.mode === 'copy' ? '当前为复制模式，链接方式不适用；切回链接后可配置' : '符号链接：可跨盘符；Windows 需要开发者模式或管理员授权，失败会回落复制'"
                    @click="pickLinkMode('symlink')"
                  >
                    Symlink
                  </button>
                </div>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>同名冲突</b><span>目标已存在同名技能时</span></div>
              <div class="sr-ctl">
                <select
                  v-model="settings.conflict"
                  class="input mode-select"
                  aria-label="同名冲突"
                  @change="save('已保存 · 同名冲突')"
                >
                  <option value="ask">询问</option>
                  <option value="skip">跳过</option>
                  <option value="overwrite">覆盖并备份</option>
                  <option value="rename">重命名</option>
                </select>
              </div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>目标被本地修改</b><span>修复时先备份目标，再以仓库副本覆盖；差异可在 Agent 页面查看</span></div>
              <div class="sr-ctl"><span class="badge outline">以仓库为准</span></div>
            </div>

            <div class="set-row">
              <div class="sr-text"><b>分发/移除失败时</b><span>单个目标失败是否中断后续目标</span></div>
              <div class="sr-ctl">
                <button
                  class="switch"
                  :class="{ on: toggles.batchAbort }"
                  type="button"
                  role="switch"
                  :aria-checked="toggles.batchAbort"
                  aria-label="批量操作失败时中断整批"
                  @click="flip('batchAbort', '失败即中断')"
                ></button>
              </div>
            </div>
          </div>

          <div class="set-group">
            <h3>忽略规则</h3>
            <div class="set-row">
              <div class="sr-text"><b>扫描忽略</b><span>用逗号、中文逗号或空格分隔多个通配符规则</span></div>
              <div class="sr-ctl">
                <input
                  v-model="settings.ignore"
                  class="input"
                  aria-label="扫描忽略规则"
                  @change="save('已保存 · 忽略规则')"
                />
              </div>
            </div>
          </div>
        
</template>
