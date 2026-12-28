<script setup lang="ts">
/**
 * 设置 → MCP 独立分区（与「通用」同级）。
 *
 * 只做三件事：探测 exe、复制配置片段、打开客户端配置目录。
 * 配置片段直接来自后端 McpDoctorDTO.ConfigSnippet（便携版含 env.XIN_HOME），
 * 前端不再自行拼 command 或路径。
 */
import { inject, onBeforeUnmount, onMounted, ref } from "vue";

import { t } from "@/i18n";
import type { SettingsContext } from "./context";
import { useUiStore } from "@/stores/ui";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";
import type { McpDoctorDTO } from "../../../bindings/xinskillvault/internal/ipc/models.js";
import AppIcon from "@/components/AppIcon.vue";

const ui = useUiStore();
const { settings, save } = inject<SettingsContext>("settingsCtx")!;
const info = ref<McpDoctorDTO | null>(null);
const isPortable = ref(false);
const checking = ref(false);
const copied = ref(false);
const showSnippet = ref(false);
let copiedTimer: ReturnType<typeof setTimeout> | undefined;
let alive = true;

const snippet = () => info.value?.configSnippet || "";

const maskPath = (path: string) => {
  if (!path) return "";
  const home = import.meta.env.VITE_USER_HOME || "";
  if (home && path.startsWith(home)) return "~" + path.slice(home.length);
  return path;
};

const check = async () => {
  checking.value = true;
  try {
    const [doctor, storage] = await Promise.all([
      VaultService.McpDoctor(),
      VaultService.GetStorageUsage().catch(() => null),
    ]);
    if (!alive) return;
    info.value = doctor;
    // 便携版数据根在 <exe目录>/data，与「打开应用目录」和配置片段里的 env.XIN_HOME 一致。
    isPortable.value = !!storage?.portable;
    if (!doctor.exists) showSnippet.value = false;
  } catch {
    if (alive) ui.toast(t("settings.mcp_check_failed"), "warn");
  } finally {
    if (alive) checking.value = false;
  }
};

const copyConfig = async () => {
  const text = snippet();
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
    if (!alive) return;
    copied.value = true;
    ui.toast(t("settings.mcp_copied"), "ok");
    if (copiedTimer) clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => (copied.value = false), 2000);
  } catch {
    if (alive) ui.toast(t("settings.mcp_copy_failed"), "warn");
  }
};

const toggleWrite = async () => {
  settings.mcpAllowWrite = !settings.mcpAllowWrite;
  if (!(await save(t("settings.saved")))) settings.mcpAllowWrite = !settings.mcpAllowWrite;
};

const openConfigDir = async () => {
  try {
    await VaultService.OpenPath("data");
  } catch {
    ui.toast(t("settings.mcp_open_failed"), "warn");
  }
};

onMounted(() => void check());
onBeforeUnmount(() => {
  alive = false;
  if (copiedTimer) clearTimeout(copiedTimer);
});
</script>

<template>
          <h2>{{ $t("settings.mcp_title") }}</h2>
          <p>{{ $t("settings.mcp_desc") }}</p>

          <div class="set-group">
            <div class="mcp-status">
              <AppIcon name="plug" :size="14" />
              <span v-if="checking" class="muted">{{ $t("settings.mcp_checking") }}</span>
              <span v-else-if="info?.ok" class="mcp-ok">
                {{ $t("settings.mcp_ready", { tools: info.toolCount, skills: info.skillCount, prompts: info.promptCount }) }}
              </span>
              <span v-else-if="info && !info.exists" class="mcp-warn">{{ $t("settings.mcp_missing") }}</span>
              <span v-else-if="info?.error" class="mcp-warn" :data-tip="info.error">{{ info.error }}</span>
              <span v-else class="muted">{{ $t("settings.mcp_unknown") }}</span>

              <button class="btn sm" type="button" :disabled="checking" @click="check">
                {{ $t("settings.mcp_recheck") }}
              </button>
            </div>

            <div class="mcp-write">
              <div class="sr-text">
                <b>{{ $t("settings.mcp_allow_write") }}</b>
                <span>{{ $t("settings.mcp_allow_write_desc") }}</span>
              </div>
              <button
                class="switch"
                :class="{ on: settings.mcpAllowWrite }"
                type="button"
                role="switch"
                :aria-checked="settings.mcpAllowWrite"
                :aria-label="$t('settings.mcp_allow_write')"
                @click="toggleWrite"
              ></button>
            </div>

            <p v-if="info?.exePath" class="mcp-path" :data-tip="info.exePath">
              {{ $t("settings.mcp_exe") }} <code>{{ maskPath(info.exePath) }}</code>
            </p>

            <div class="mcp-actions">
              <button class="btn primary sm" type="button" :disabled="!info?.exists || !snippet()" @click="copyConfig">
                {{ copied ? $t("settings.mcp_copied_btn") : $t("settings.mcp_copy_config") }}
              </button>
              <button class="btn sm" type="button" :disabled="!info?.exists || !snippet()" @click="showSnippet = !showSnippet">
                {{ showSnippet ? $t("settings.mcp_hide_config") : $t("settings.mcp_view_config") }}
              </button>
              <button class="btn sm" type="button" @click="openConfigDir">
                {{ $t("settings.mcp_open_data_dir") }}
              </button>
            </div>

            <p v-if="isPortable" class="mcp-portable">
              <b>{{ $t("settings.portable_mode") }}</b> {{ $t("settings.portable_mode_hint") }}
            </p>

            <pre v-if="showSnippet" class="mcp-snippet">{{ snippet() }}</pre>
          </div>
</template>

<style scoped>
.mcp-status {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  min-height: 28px;
  min-width: 0;
}

.mcp-status .btn {
  margin-left: auto;
}

.mcp-ok {
  color: var(--accent);
  font-weight: 550;
}

.mcp-warn {
  color: var(--danger);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mcp-write {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 6px;
}

.mcp-write .sr-text {
  flex: 1;
  min-width: 0;
  display: grid;
  gap: 2px;
}

.mcp-write .sr-text b {
  font-size: 11px;
  font-weight: 600;
}

.mcp-write .sr-text span {
  font-size: 10px;
  line-height: 1.5;
  color: var(--text-3);
}

.mcp-write .switch {
  flex: none;
}

.mcp-path {
  font-size: 10px;
  color: var(--text-3);
  margin: 6px 0 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mcp-path code {
  font-family: var(--font-mono);
  color: var(--text-2);
}

.mcp-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
  max-width: 100%;
}

.mcp-actions .btn {
  flex: 0 1 auto;
  min-width: 0;
}

.mcp-portable {
  font-size: 10px;
  line-height: 1.5;
  color: var(--text-3);
  margin: 8px 0 0;
}

.mcp-snippet {
  margin: 10px 0 0;
  padding: 10px 12px;
  border-radius: var(--radius);
  background: var(--surface-2);
  border: 1px solid var(--border);
  font-family: var(--font-mono);
  font-size: 10.5px;
  line-height: 1.55;
  overflow-x: auto;
  white-space: pre;
}
</style>
