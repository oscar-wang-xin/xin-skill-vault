<script setup lang="ts">
import { t } from "@/i18n";

import { computed, ref, watch } from "vue";
import { confirmAction } from "@/lib/confirm";

import AppIcon from "@/components/AppIcon.vue";
import { useFocusTrap } from "@/composables/useFocusTrap";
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
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => true), modalEl);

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
  changed: t("ui.there_are_changes"),
  "vault-only": t("ui.repositories_only"),
  "target-only": t("ui.agent_only"),
  same: t("ui.identical"),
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
    error.value = t("ui.unable_to_read_the_comparison_content_please_confirm_that_the_ag");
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
  if (!(await confirmAction(t("ui.agent_update_confirm", { name: props.finding.name }), {
    title: t("ui.update_skill_library"),
    confirmText: t("ui.update"),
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
    error.value = t("ui.failed_to_update_the_skill_library_please_check_the_log");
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
    error.value = response?.errors?.[0]?.message ?? t("ui.redistribution_failed_please_check_the_log");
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
    <section ref="modalEl" tabindex="-1" class="cmp-panel" role="dialog" aria-modal="true" aria-labelledby="cmp-title" @keydown.esc="close">
      <header class="cmp-head">
        <div class="cmp-title-wrap">
          <span class="cmp-kicker"><AppIcon name="git" :size="13" /> {{ $t("ui.three_way_comparison") }}</span>
          <h2 id="cmp-title">{{ finding.name }}</h2>
          <p>
            {{ $t("ui.compare_header", { agent: agentName, files: files.length }) }}
            <span v-if="result?.truncated" class="badge outline">{{ $t("ui.truncated") }}</span>
          </p>
        </div>
        <button class="cmp-close" type="button" :aria-label="$t('ui.close')" :data-tip="$t('ui.close_comparison')" @click="close">
          <AppIcon name="x" :size="15" />
        </button>
      </header>

      <div v-if="loading" class="cmp-state"><span class="spinner"></span> {{ $t("ui.reading_files_on_both_sides") }}</div>
      <div v-else-if="error" class="cmp-state error">{{ error }}</div>

      <template v-else-if="result">
        <div class="cmp-toolbar">
          <div class="cmp-counts">
            <span><b>{{ result.changed }}</b> {{ $t("ui.difference") }}</span>
            <span><b>{{ result.vaultOnly }}</b> {{ $t("ui.repositories_only") }}</span>
            <span><b>{{ result.targetOnly }}</b> {{ $t("ui.agent_only") }}</span>
            <span><b>{{ result.same }}</b> {{ $t("ui.identical") }}</span>
          </div>
          <div class="cmp-actions">
            <button class="btn sm" type="button" :disabled="busy" :data-tip="$t('ui.copy_the_version_in_the_agent_back_to_the_skill_library_and_put_')" @click="updateVault">
              <AppIcon name="download" :size="12" /> {{ $t("ui.update_warehouse") }}
            </button>
            <button class="btn sm" type="button" :disabled="busy" :data-tip="$t('ui.overwrite_the_agent_target_with_the_version_in_the_skill_library')" @click="redistribute">
              <AppIcon name="distribute" :size="12" /> {{ $t("ui.overwrite_agent") }}
            </button>
          </div>
        </div>

        <div class="cmp-body">
          <nav class="cmp-files" :aria-label="$t('ui.change_file')">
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
            <p v-if="!files.length" class="cmp-empty">{{ $t("ui.there_are_no_readable_files_on_both_sides") }}</p>
          </nav>

          <div v-if="file" class="cmp-code">
            <section class="cmp-pane">
              <header><b>{{ $t("ui.skill_vault") }}</b><span>{{ file.vaultSize }} B</span></header>
              <div v-if="file.binary" class="cmp-note">{{ $t("ui.binary_file_do_not_display_content") }}</div>
              <div v-else-if="file.tooLarge" class="cmp-note">{{ $t("ui.file_exceeds_256_kb_text_preview_skipped") }}</div>
              <div v-else-if="file.status === 'target-only'" class="cmp-note">{{ $t("ui.only_agent_exists_and_the_warehouse_does_not_have_this_file") }}</div>
              <div v-else-if="file.status === 'same'" class="cmp-note">{{ $t("ui.the_content_on_both_sides_is_consistent") }}</div>
              <div v-else-if="!baseLines.length" class="cmp-note">{{ $t("ui.empty_file") }}</div>
              <div v-else class="cmp-lines">
                <div v-for="(line, index) in baseView" :key="`b-${index}`" class="cmp-line">
                  <span>{{ index + 1 }}</span><code>{{ line || " " }}</code>
                </div>
                <p v-if="baseLines.length > maxPreviewLines" class="cmp-more">
                  {{ $t("ui.preview_lines", { shown: maxPreviewLines, total: baseLines.length }) }}
                </p>
              </div>
            </section>

            <section class="cmp-pane">
              <header><b>Agent · {{ agentName }}</b><span>{{ file.targetSize }} B</span></header>
              <div v-if="file.binary" class="cmp-note">{{ $t("ui.binary_file_do_not_display_content") }}</div>
              <div v-else-if="file.tooLarge" class="cmp-note">{{ $t("ui.file_exceeds_256_kb_text_preview_skipped") }}</div>
              <div v-else-if="file.status === 'vault-only'" class="cmp-note">{{ $t("ui.only_the_warehouse_exists_and_the_agent_does_not_have_this_file") }}</div>
              <div v-else-if="file.status === 'same'" class="cmp-note">{{ $t("ui.the_content_on_both_sides_is_consistent") }}</div>
              <div v-else-if="!targetLines.length" class="cmp-note">{{ $t("ui.empty_file") }}</div>
              <div v-else class="cmp-lines">
                <div v-for="(line, index) in targetView" :key="`t-${index}`" class="cmp-line">
                  <span>{{ index + 1 }}</span><code>{{ line || " " }}</code>
                </div>
                <p v-if="targetLines.length > maxPreviewLines" class="cmp-more">
                  {{ $t("ui.preview_lines", { shown: maxPreviewLines, total: targetLines.length }) }}
                </p>
              </div>
            </section>

            <section class="cmp-pane cmp-diff">
              <header><b>{{ $t("ui.differences_warehouse_agent") }}</b><span>{{ $t("ui.diff_lines", { count: diff.length }) }}</span></header>
              <div v-if="file.binary" class="cmp-note">{{ $t("ui.binary_files_row_level_differences_cannot_be_generated") }}</div>
              <div v-else-if="file.tooLarge" class="cmp-note">{{ $t("ui.the_file_exceeds_256_kb_text_comparison_has_been_skipped") }}</div>
              <div v-else-if="!diff.length" class="cmp-note">{{ $t("ui.the_content_on_both_sides_is_consistent") }}</div>
              <div v-else class="cmp-lines">
                <div v-for="(row, index) in diffView" :key="`d-${index}`" class="cmp-line" :class="row.kind">
                  <span>{{ row.kind === "add" ? "+" : row.kind === "remove" ? "−" : " " }}</span>
                  <code>{{ row.text || " " }}</code>
                </div>
                <p v-if="diff.length > maxPreviewLines * 2" class="cmp-more">
                  {{ $t("ui.diff_too_long", { shown: maxPreviewLines * 2 }) }}
                </p>
              </div>
            </section>
          </div>
        </div>
      </template>

      <footer class="cmp-foot">
        <span class="cmp-foot-note">{{ $t("ui.the_difference_view_is_read_only_it_needs_to_be_merged_to_select") }}</span>
        <button class="btn" type="button" :disabled="busy" @click="close">{{ $t("ui.close") }}</button>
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
