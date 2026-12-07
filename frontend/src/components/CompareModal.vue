<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";

import AppIcon from "@/components/AppIcon.vue";
import { findingSlug } from "@/lib/finding";
import type { FindingRow } from "@/lib/sample-data";
import { diffLines, splitLines } from "@/lib/line-diff";
import type { CompareSkillResult } from "@/services/vault";
import { useVault } from "@/stores/vault";

const props = defineProps<{
  finding: FindingRow;
  agentName: string;
  agentPath: string;
}>();

const emit = defineEmits<{ close: []; resolved: [] }>();
const vault = useVault();

const loading = ref(true);
const busy = ref(false);
const error = ref("");
const result = ref<CompareSkillResult | null>(null);
const selected = ref("");
const maxPreviewLines = 900;

const files = computed(() => result.value?.files ?? []);
const file = computed(() => files.value.find((item) => item.path === selected.value) ?? null);
const baseLines = computed(() => splitLines(file.value?.vaultText ?? ""));
const targetLines = computed(() => splitLines(file.value?.targetText ?? ""));
const diff = computed(() => diffLines(file.value?.vaultText ?? "", file.value?.targetText ?? ""));
const baseView = computed(() => baseLines.value.slice(0, maxPreviewLines));
const targetView = computed(() => targetLines.value.slice(0, maxPreviewLines));
const diffView = computed(() => diff.value.slice(0, maxPreviewLines * 2));

const statusLabel: Record<string, string> = {
  changed: "有变更",
  "vault-only": "仅仓库",
  "target-only": "仅 Agent",
  same: "一致",
};

const statusClass = (status: string) => (status === "same" ? "ok" : status === "changed" ? "warn" : "outline");

const load = async () => {
  loading.value = true;
  error.value = "";
  result.value = null;
  selected.value = "";
  const response = await vault.compareSkill({
    agentId: props.finding.agent,
    agentPath: props.agentPath,
    slug: findingSlug(props.finding),
  });
  if (!response) {
    error.value = "无法读取对比内容，请确认 Agent 目录仍存在。";
    loading.value = false;
    return;
  }
  const normalized = response.files ?? [];
  result.value = { ...response, files: normalized };
  selected.value =
    normalized.find((item) => item.status === "changed")?.path ??
    normalized[0]?.path ??
    "";
  loading.value = false;
};

watch(() => [props.finding.id, props.agentPath], load, { immediate: true });

const updateVault = async () => {
  if (busy.value) return;
  if (!(await confirmAction(`用 Agent 目录中的「${props.finding.name}」更新技能库？技能库里的旧版本会进入回收站。`, {
    title: "更新技能库",
    confirmText: "更新",
  }))) return;
  busy.value = true;
  const response = await vault.importAgentSkill({
    agentId: props.finding.agent,
    agentPath: props.agentPath,
    slug: findingSlug(props.finding),
    update: true,
    recordDistribution: true,
  });
  busy.value = false;
  if (!response) {
    error.value = "更新技能库失败，请查看日志。";
    return;
  }
  emit("resolved");
  emit("close");
};

const redistribute = async () => {
  if (busy.value || !result.value) return;
  busy.value = true;
  const response = await vault.distributeToAgents([result.value.skillId], [props.finding.agent], "copy");
  busy.value = false;
  if (!response || (response.errors ?? []).length) {
    error.value = response?.errors?.[0]?.message ?? "重新分发失败，请查看日志。";
    return;
  }
  emit("resolved");
  emit("close");
};

const close = () => {
  if (!busy.value) emit("close");
};
</script>

<template>
  <Teleport to="#library-list-layer">
  <div class="cmp-backdrop" role="presentation" @click.self="close">
    <section class="cmp-panel" role="dialog" aria-modal="true" aria-labelledby="cmp-title" @keydown.esc="close">
      <header class="cmp-head">
        <div class="cmp-title-wrap">
          <span class="cmp-kicker"><AppIcon name="git" :size="13" /> 三方对比</span>
          <h2 id="cmp-title">{{ finding.name }}</h2>
          <p>
            技能库 · {{ agentName }} · {{ files.length }} 个文件
            <span v-if="result?.truncated" class="badge outline">已截断</span>
          </p>
        </div>
        <button class="cmp-close" type="button" aria-label="关闭" data-tip="关闭对比" @click="close">
          <AppIcon name="x" :size="15" />
        </button>
      </header>

      <div v-if="loading" class="cmp-state"><span class="spinner"></span> 正在读取两侧文件…</div>
      <div v-else-if="error" class="cmp-state error">{{ error }}</div>

      <template v-else-if="result">
        <div class="cmp-toolbar">
          <div class="cmp-counts">
            <span><b>{{ result.changed }}</b> 差异</span>
            <span><b>{{ result.vaultOnly }}</b> 仅仓库</span>
            <span><b>{{ result.targetOnly }}</b> 仅 Agent</span>
            <span><b>{{ result.same }}</b> 一致</span>
          </div>
          <div class="cmp-actions">
            <button class="btn sm" type="button" :disabled="busy" data-tip="把 Agent 里的版本复制回技能库，旧版本进回收站" @click="updateVault">
              <AppIcon name="download" :size="12" /> 更新仓库
            </button>
            <button class="btn sm" type="button" :disabled="busy" data-tip="用技能库里的版本覆盖 Agent 目标" @click="redistribute">
              <AppIcon name="distribute" :size="12" /> 覆盖 Agent
            </button>
          </div>
        </div>

        <div class="cmp-body">
          <nav class="cmp-files" aria-label="变更文件">
            <button
              v-for="item in files"
              :key="item.path"
              class="cmp-file"
              :class="{ active: item.path === selected }"
              type="button"
              @click="selected = item.path"
            >
              <span class="cmp-file-icon"><AppIcon :name="item.status === 'same' ? 'check' : 'file'" :size="13" /></span>
              <span class="cmp-file-main">
                <b>{{ item.path }}</b>
                <small>{{ statusLabel[item.status] || item.status }}</small>
              </span>
              <span class="badge dot" :class="statusClass(item.status)"></span>
            </button>
            <p v-if="!files.length" class="cmp-empty">两侧都没有可读文件。</p>
          </nav>

          <div v-if="file" class="cmp-code">
            <section class="cmp-pane">
              <header><b>技能库</b><span>{{ file.vaultSize }} B</span></header>
              <div v-if="file.binary" class="cmp-note">二进制文件，不显示内容。</div>
              <div v-else-if="file.tooLarge" class="cmp-note">文件超过 256 KB，已跳过正文预览。</div>
              <div v-else-if="file.status === 'target-only'" class="cmp-note">仅 Agent 存在，仓库没有这个文件。</div>
              <div v-else-if="file.status === 'same'" class="cmp-note">两侧内容一致。</div>
              <div v-else-if="!baseLines.length" class="cmp-note">空文件。</div>
              <div v-else class="cmp-lines">
                <div v-for="(line, index) in baseView" :key="`b-${index}`" class="cmp-line">
                  <span>{{ index + 1 }}</span><code>{{ line || " " }}</code>
                </div>
                <p v-if="baseLines.length > maxPreviewLines" class="cmp-more">
                  仅显示前 {{ maxPreviewLines }} 行，共 {{ baseLines.length }} 行。
                </p>
              </div>
            </section>

            <section class="cmp-pane">
              <header><b>Agent · {{ agentName }}</b><span>{{ file.targetSize }} B</span></header>
              <div v-if="file.binary" class="cmp-note">二进制文件，不显示内容。</div>
              <div v-else-if="file.tooLarge" class="cmp-note">文件超过 256 KB，已跳过正文预览。</div>
              <div v-else-if="file.status === 'vault-only'" class="cmp-note">仅仓库存在，Agent 没有这个文件。</div>
              <div v-else-if="file.status === 'same'" class="cmp-note">两侧内容一致。</div>
              <div v-else-if="!targetLines.length" class="cmp-note">空文件。</div>
              <div v-else class="cmp-lines">
                <div v-for="(line, index) in targetView" :key="`t-${index}`" class="cmp-line">
                  <span>{{ index + 1 }}</span><code>{{ line || " " }}</code>
                </div>
                <p v-if="targetLines.length > maxPreviewLines" class="cmp-more">
                  仅显示前 {{ maxPreviewLines }} 行，共 {{ targetLines.length }} 行。
                </p>
              </div>
            </section>

            <section class="cmp-pane cmp-diff">
              <header><b>差异 · 仓库 → Agent</b><span>{{ diff.length }} 行</span></header>
              <div v-if="file.binary" class="cmp-note">二进制文件，无法生成行级差异。</div>
              <div v-else-if="file.tooLarge" class="cmp-note">文件超过 256 KB，已跳过正文对比。</div>
              <div v-else-if="!diff.length" class="cmp-note">两侧内容一致。</div>
              <div v-else class="cmp-lines">
                <div v-for="(row, index) in diffView" :key="`d-${index}`" class="cmp-line" :class="row.kind">
                  <span>{{ row.kind === "add" ? "+" : row.kind === "remove" ? "−" : " " }}</span>
                  <code>{{ row.text || " " }}</code>
                </div>
                <p v-if="diff.length > maxPreviewLines * 2" class="cmp-more">
                  差异过长，仅显示前 {{ maxPreviewLines * 2 }} 行。
                </p>
              </div>
            </section>
          </div>
        </div>
      </template>

      <footer class="cmp-foot">
        <span class="cmp-foot-note">差异视图只读；需要合并在底部选择以哪一侧为准。</span>
        <button class="btn" type="button" :disabled="busy" @click="close">关闭</button>
      </footer>
    </section>
  </div>
  </Teleport>
</template>

<style scoped>
.cmp-backdrop {
  position: absolute;
  inset: 0;
  z-index: 80;
  display: grid;
  place-items: start center;
  overflow: auto;
  padding: 24px;
  background: rgba(12, 12, 14, 0.42);
  backdrop-filter: blur(4px);
}

.cmp-panel {
  display: flex;
  flex-direction: column;
  width: min(1180px, 100%);
  min-width: 0;
  max-width: 100%;
  max-height: calc(100% - 48px);
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 16px;
  box-shadow: var(--shadow-lg);
  overflow: hidden;
}

.cmp-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  padding: 18px 20px 14px;
  border-bottom: 1px solid var(--border);
}

.cmp-kicker {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 5px;
  font: 600 10.5px/1.4 var(--mono);
  letter-spacing: 0.08em;
  color: var(--text-4);
  text-transform: uppercase;
}

.cmp-title-wrap h2 {
  margin: 0;
  font-size: 19px;
  letter-spacing: -0.02em;
}

.cmp-title-wrap p {
  margin: 5px 0 0;
  font-size: 11.5px;
  color: var(--text-3);
}

.cmp-close {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--panel);
  color: var(--text-3);
  cursor: pointer;
}

.cmp-toolbar {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 10px 20px;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
}

.cmp-counts {
  display: flex;
  gap: 14px;
  font-size: 11.5px;
  color: var(--text-3);
}

.cmp-counts b {
  color: var(--text);
  font-family: var(--mono);
  font-size: 13px;
}

.cmp-actions {
  display: flex;
  gap: 8px;
  margin-left: auto;
}

.cmp-body {
  display: grid;
  grid-template-columns: 230px minmax(0, 1fr);
  min-height: 0;
  overflow: hidden;
}

.cmp-files {
  min-height: 0;
  overflow: auto;
  padding: 8px;
  border-right: 1px solid var(--border);
  background: var(--panel-2);
}

.cmp-file {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  padding: 8px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--text-3);
  text-align: left;
  cursor: pointer;
}

.cmp-file:hover,
.cmp-file.active {
  background: var(--panel);
  color: var(--text);
}

.cmp-file.active {
  box-shadow: inset 0 0 0 1px var(--border);
}

.cmp-file-icon {
  display: grid;
  place-items: center;
  flex: none;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: var(--panel-2);
}

.cmp-file-main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 2px;
}

.cmp-file-main b {
  overflow: hidden;
  font-size: 11.5px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cmp-file-main small {
  font-size: 10px;
  color: var(--text-4);
}

.cmp-code {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  min-height: 0;
  overflow: hidden;
}

.cmp-pane {
  min-width: 0;
  min-height: 0;
  overflow: auto;
  border-right: 1px solid var(--border);
}

.cmp-pane:last-child {
  border-right: 0;
}

.cmp-pane > header {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--panel-2);
  font-size: 10.5px;
  color: var(--text-3);
}

.cmp-pane > header b {
  overflow: hidden;
  color: var(--text);
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cmp-lines {
  padding: 4px 0 12px;
  font: 11px/1.65 var(--mono);
}

.cmp-line {
  display: grid;
  grid-template-columns: 34px minmax(0, 1fr);
  gap: 6px;
  padding: 0 8px 0 0;
  color: var(--text-2);
}

.cmp-line > span {
  padding-right: 5px;
  color: var(--text-4);
  text-align: right;
  user-select: none;
}

.cmp-line code {
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}

.cmp-line.add {
  background: color-mix(in srgb, var(--success) 11%, transparent);
}

.cmp-line.remove {
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}

.cmp-line.add > span {
  color: var(--success);
}

.cmp-line.remove > span {
  color: var(--danger);
}

.cmp-note,
.cmp-empty {
  margin: 0;
  padding: 14px 12px;
  font-size: 11.5px;
  color: var(--text-3);
}

.cmp-more {
  margin: 8px 12px 0;
  font-size: 10.5px;
  color: var(--text-4);
}

.cmp-state {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 30px 20px;
  font-size: 12px;
  color: var(--text-3);
}

.cmp-state.error {
  color: var(--danger);
}

.cmp-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 20px;
  border-top: 1px solid var(--border);
}

.cmp-foot-note {
  font-size: 10.5px;
  color: var(--text-4);
}

.spinner {
  width: 13px;
  height: 13px;
  border: 1.5px solid var(--border);
  border-top-color: var(--text);
  border-radius: 50%;
  animation: cmp-spin 0.7s linear infinite;
}

@keyframes cmp-spin {
  to {
    transform: rotate(360deg);
  }
}


</style>
