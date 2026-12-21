<script setup lang="ts">
import { t } from "@/i18n";

import { computed, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import { renderMarkdown } from "@/lib/markdown";
import { onMarkdownLinkClick } from "@/lib/markdown-links";
import { useUiStore } from "@/stores/ui";
import { useUpdateStore } from "@/stores/updates";
import { useFocusTrap } from "@/composables/useFocusTrap";

const updates = useUpdateStore();
const ui = useUiStore();

/** 更新说明来自远程 release notes：链接拦下默认导航，https 交给系统浏览器。 */
const onMdLinkClick = (event: MouseEvent) => {
  onMarkdownLinkClick(event, { toast: (text, tone) => ui.toast(text, tone ?? "warn") });
};
const modalEl = ref<HTMLElement | null>(null);
useFocusTrap(computed(() => updates.modalOpen), modalEl);

const info = computed(() => updates.info);
const currentVersion = computed(() => (info.value?.current || "").replace(/^v/i, ""));
const latestVersion = computed(() => (info.value?.latest || "").replace(/^v/i, ""));
const notes = computed(() => renderMarkdown(info.value?.notes || t("ui.no_release_notes_available")));
const percent = computed(() => {
  if (updates.progress.total <= 0) return 0;
  return Math.min(100, Math.max(0, updates.progress.percent));
});
const indeterminate = computed(() => updates.phase === "downloading" && updates.progress.total <= 0);
const downloadedText = computed(() => formatBytes(updates.progress.downloaded));
const totalText = computed(() => formatBytes(updates.progress.total));

function formatBytes(bytes: number): string {
  if (!bytes || bytes < 0) return "0 B";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
}

const openRelease = async () => {
  const opened = await updates.openReleasePage();
  if (!opened) return;
  updates.closeModal();
};
</script>

<template>
  <Teleport to="body">
    <Transition name="update-modal">
      <div
        v-if="updates.modalOpen"
        class="overlay update-overlay"
        role="presentation"
        @click.self="updates.closeModal"
      >
        <section
          ref="modalEl"
          tabindex="-1"
          class="modal update-modal"
          role="dialog"
          aria-modal="true"
          aria-labelledby="update-title"
        >
          <header class="update-head">
            <div class="update-head-mark">
              <AppIcon name="download" :size="18" />
            </div>
            <div>
              <span class="update-eyebrow">XIN SKILL VAULT</span>
              <h2 id="update-title">{{ $t("ui.software_update") }}</h2>
            </div>
            <button
              class="icon-btn update-close"
              type="button"
              :aria-label="$t('ui.close')"
              :disabled="updates.phase === 'downloading' || updates.phase === 'installing'"
              @click="updates.closeModal"
            >
              ×
            </button>
          </header>

          <div class="update-version">
            <div>
              <span class="update-label">{{ $t("ui.current_version") }}</span>
              <strong>v{{ currentVersion || "—" }}</strong>
            </div>
            <span class="update-arrow">→</span>
            <div>
              <span class="update-label">{{ $t("ui.latest_version") }}</span>
              <strong class="update-latest">v{{ latestVersion || "—" }}</strong>
            </div>
          </div>

          <div class="update-notes" v-html="notes" @click="onMdLinkClick"></div>

          <div v-if="updates.phase === 'downloading'" class="update-progress">
            <div class="update-progress-line">
              <span>{{ $t("ui.downloading_update") }}</span>
              <span>{{ indeterminate ? downloadedText : `${downloadedText} / ${totalText}` }}</span>
            </div>
            <div class="update-progress-track" :class="{ indeterminate }">
              <span :style="{ width: indeterminate ? '35%' : `${percent}%` }"></span>
            </div>
            <p>{{ $t("ui.you_will_be_asked_whether_to_restart_and_install_after_the_downl") }}</p>
          </div>

          <div v-else-if="updates.phase === 'ready'" class="update-ready">
            <span class="update-ready-dot"></span>
            <div>
              <b>{{ $t("ui.update_downloaded") }}</b>
              <p>{{ $t("ui.close_the_app_and_restart_to_install_now") }}</p>
            </div>
          </div>

          <div v-else-if="updates.phase === 'installing'" class="update-installing">
            <span class="update-spinner"></span>
            {{ $t("ui.closing_and_starting_the_installer") }}
          </div>

          <p v-else-if="updates.phase === 'error'" class="update-error">{{ updates.error }}</p>

          <footer class="update-actions">
            <template v-if="updates.phase === 'ready'">
              <button class="btn" type="button" @click="updates.closeModal">{{ $t("ui.install_later") }}</button>
              <button class="btn primary" type="button" @click="updates.install">{{ $t("ui.restart_and_install") }}</button>
            </template>
            <template v-else-if="updates.phase === 'downloading' || updates.phase === 'installing'">
              <button class="btn" type="button" disabled>{{ $t("ui.processing") }}</button>
            </template>
            <template v-else-if="info?.hasUpdate && !info.canInstall">
              <button class="btn" type="button" @click="updates.closeModal">{{ $t("ui.later") }}</button>
              <button class="btn primary" type="button" @click="openRelease">{{ $t("ui.open_download_page") }}</button>
            </template>
            <template v-else-if="info?.hasUpdate">
              <button class="btn" type="button" @click="updates.closeModal">{{ $t("ui.later") }}</button>
              <button class="btn primary" type="button" @click="updates.download">
                {{ updates.phase === 'error' ? $t("ui.retry_download") : $t("ui.update_now") }}
              </button>
            </template>
            <template v-else>
              <button class="btn primary" type="button" @click="updates.closeModal">{{ $t("ui.close") }}</button>
            </template>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.update-overlay {
  z-index: 300;
}

.update-modal {
  width: min(620px, calc(100vw - 36px));
  max-height: min(760px, calc(100vh - 36px));
  overflow: auto;
  padding: 0;
}

.update-head {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 17px 18px 14px;
  border-bottom: 1px solid var(--border);
}

.update-head-mark {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  color: var(--accent);
  background: var(--accent-soft);
}

.update-head h2 {
  margin: 1px 0 0;
  font-size: 16px;
  letter-spacing: -0.01em;
}

.update-eyebrow {
  font: 600 9px/1.3 var(--mono);
  letter-spacing: 0.08em;
  color: var(--text-4);
}

.update-close {
  margin-left: auto;
  font-size: 20px;
  line-height: 1;
}

.update-version {
  display: flex;
  align-items: center;
  gap: 16px;
  margin: 16px 18px 0;
  padding: 12px 14px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel-2);
}

.update-version > div {
  display: grid;
  gap: 1px;
}

.update-label {
  font-size: 10px;
  color: var(--text-4);
}

.update-version strong {
  font: 600 16px/1.2 var(--mono);
}

.update-latest {
  color: var(--accent);
}

.update-arrow {
  color: var(--text-4);
}

.update-notes {
  margin: 16px 18px 0;
  max-height: 280px;
  overflow: auto;
  padding: 14px 15px;
  border: 1px solid var(--border);
  border-radius: 10px;
  font-size: 12px;
  line-height: 1.65;
  color: var(--text-2);
}

.update-notes :deep(h1),
.update-notes :deep(h2),
.update-notes :deep(h3) {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--text);
}

.update-notes :deep(p) {
  margin: 0 0 8px;
}

.update-notes :deep(ul),
.update-notes :deep(ol) {
  margin: 0 0 8px;
  padding-left: 18px;
}

.update-notes :deep(code) {
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--panel-2);
}

.update-progress,
.update-ready,
.update-installing,
.update-error {
  margin: 14px 18px 0;
}

.update-progress-line {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 11px;
  color: var(--text-3);
}

.update-progress-track {
  height: 7px;
  margin-top: 7px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--panel-2);
}

.update-progress-track > span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
  transition: width 180ms ease;
}

.update-progress-track.indeterminate > span {
  animation: update-indeterminate 1.1s ease-in-out infinite;
}

@keyframes update-indeterminate {
  0% { transform: translateX(-120%); }
  100% { transform: translateX(320%); }
}

.update-progress p,
.update-ready p {
  margin: 7px 0 0;
  font-size: 10.5px;
  color: var(--text-4);
}

.update-ready {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 11px 12px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: var(--accent-soft);
}

.update-ready b {
  font-size: 12px;
}

.update-ready-dot {
  width: 7px;
  height: 7px;
  margin-top: 5px;
  flex: 0 0 7px;
  border-radius: 50%;
  background: var(--success);
}

.update-installing {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--text-3);
}

.update-spinner {
  width: 13px;
  height: 13px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: update-spin 700ms linear infinite;
}

@keyframes update-spin {
  to { transform: rotate(360deg); }
}

.update-error {
  padding: 9px 11px;
  border-radius: 8px;
  color: var(--warning);
  background: var(--warning-soft);
  font-size: 11.5px;
}

.update-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 16px 18px 18px;
}

.update-modal-enter-active,
.update-modal-leave-active {
  transition: opacity 160ms ease;
}

.update-modal-enter-active .update-modal,
.update-modal-leave-active .update-modal {
  transition: transform 160ms ease;
}

.update-modal-enter-from,
.update-modal-leave-to {
  opacity: 0;
}

.update-modal-enter-from .update-modal,
.update-modal-leave-to .update-modal {
  transform: translateY(8px) scale(0.985);
}

@media (max-width: 560px) {
  .update-modal {
    width: calc(100vw - 20px);
  }

  .update-notes {
    max-height: 220px;
  }
}
</style>
