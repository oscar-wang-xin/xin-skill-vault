<script setup lang="ts">
/**
 * 提示词收件箱：外部工具把 .md 写进固定目录，这里一键导入。
 *
 * 三件事：看有多少待导入、一键全导入、装配套技能（教 AI 工具怎么写文件）。
 * 目录路径过长时省略，完整路径放在悬停提示里。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { t } from "@/i18n";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { useUiStore } from "@/stores/ui";
import {
  importPromptInbox,
  installPromptInboxSkill,
  openPromptInboxDir,
  promptInboxSkillStatus,
  promptInboxStatus,
} from "@/services/vault";
import type { PromptInboxStatusDTO } from "../../../bindings/xinskillvault/internal/ipc/models.js";
import AppIcon from "@/components/AppIcon.vue";

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: []; imported: [] }>();

const ui = useUiStore();
const panel = ref<HTMLElement | null>(null);
const status = ref<PromptInboxStatusDTO | null>(null);
const skillInstalled = ref(false);
const loading = ref(false);
const importing = ref(false);
const installing = ref(false);

useFocusTrap(computed(() => props.open), panel, "#prompt-list-layer");

const pending = computed(() => status.value?.count ?? 0);
const inboxDir = computed(() => status.value?.dir ?? "");

const refresh = async () => {
  loading.value = true;
  try {
    const [next, skill] = await Promise.all([promptInboxStatus(), promptInboxSkillStatus()]);
    status.value = next;
    skillInstalled.value = !!skill?.installed;
  } finally {
    loading.value = false;
  }
};

watch(
  () => props.open,
  (open) => {
    if (open) void refresh();
  },
  { immediate: true },
);

const close = () => emit("close");

const runImport = async () => {
  if (importing.value || pending.value === 0) return;
  importing.value = true;
  try {
    const res = await importPromptInbox();
    if (!res) {
      ui.toast(t("prompts.import_failed"), "warn");
      return;
    }
    const failed = res.failed?.length ?? 0;
    ui.toast(
      t("prompts.inbox_imported", { imported: res.imported, skipped: res.skipped, failed }),
      failed > 0 ? "warn" : "ok",
    );
    emit("imported");
    await refresh();
  } finally {
    importing.value = false;
  }
};

const openDir = async () => {
  if (!(await openPromptInboxDir())) ui.toast(t("prompts.inbox_open_failed"), "warn");
};

const installSkill = async () => {
  if (installing.value || skillInstalled.value) return;
  installing.value = true;
  try {
    const res = await installPromptInboxSkill();
    if (!res) {
      ui.toast(t("prompts.inbox_skill_failed"), "warn");
      return;
    }
    skillInstalled.value = res.installed;
    ui.toast(t("prompts.inbox_skill_installed_toast", { slug: res.slug }), "ok");
  } finally {
    installing.value = false;
  }
};

const onKey = (event: KeyboardEvent) => {
  if (event.key === "Escape" && props.open) {
    // 捕获阶段截断：只关本弹窗，不让抽屉的全局 Escape 监听连带关闭抽屉。
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
  }
};

onMounted(() => window.addEventListener("keydown", onKey, true));
onBeforeUnmount(() => window.removeEventListener("keydown", onKey, true));
</script>

<template>
  <Teleport v-if="open" to="#prompt-list-layer">
    <div class="overlay prompt-overlay inbox-overlay" role="presentation" @click.self="close">
      <div
        ref="panel"
        class="modal inbox-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="inbox-title"
        tabindex="-1"
      >
        <div class="inbox-head">
          <div class="inbox-ico"><AppIcon name="inbox" :size="16" /></div>
          <div class="inbox-copy">
            <h3 id="inbox-title">{{ $t("prompts.inbox_title") }}</h3>
            <p>{{ $t("prompts.inbox_desc") }}</p>
          </div>
          <button
            class="icon-btn sm"
            type="button"
            :data-tip="$t('dialog.cancel')"
            :aria-label="$t('dialog.cancel')"
            @click="close"
          >
            <AppIcon name="x" :size="14" />
          </button>
        </div>

        <div class="inbox-body">
          <div class="inbox-path">
            <span class="inbox-path-label">{{ $t("prompts.inbox_path") }}</span>
            <code :data-tip="inboxDir">{{ inboxDir }}</code>
            <button
              class="icon-btn sm"
              type="button"
              :data-tip="$t('prompts.inbox_open')"
              :aria-label="$t('prompts.inbox_open')"
              @click="openDir"
            >
              <AppIcon name="folder" :size="14" />
            </button>
          </div>

          <div class="inbox-state">
            <span v-if="loading" class="muted">…</span>
            <span v-else-if="pending > 0" class="inbox-badge">
              {{ $t("prompts.inbox_pending", { count: pending }) }}
            </span>
            <span v-else-if="status?.exists" class="muted">{{ $t("prompts.inbox_empty") }}</span>
            <span v-else class="muted">{{ $t("prompts.inbox_missing") }}</span>
          </div>

          <p class="inbox-format">{{ $t("prompts.inbox_format_hint") }}</p>

          <div class="inbox-skill">
            <div class="inbox-skill-main">
              <div class="inbox-skill-title">{{ $t("prompts.inbox_skill") }}</div>
              <p class="inbox-skill-desc">{{ $t("prompts.inbox_skill_desc") }}</p>
            </div>
            <span v-if="skillInstalled" class="inbox-done">
              <AppIcon name="check" :size="12" />
              {{ $t("prompts.inbox_skill_installed") }}
            </span>
            <button v-else class="btn sm" type="button" :disabled="installing" @click="installSkill">
              {{ $t("prompts.inbox_skill_install") }}
            </button>
          </div>
        </div>

        <div class="modal-foot inbox-foot">
          <button class="btn" type="button" @click="close">{{ $t("dialog.cancel") }}</button>
          <button
            class="btn primary"
            type="button"
            :disabled="importing || pending === 0"
            @click="runImport"
          >
            {{ $t("prompts.inbox_import") }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* 局部 z-index 阶梯：收件箱 40 < 批量修改 50（高于多选提示） */
.inbox-overlay {
  z-index: 40;
}

.inbox-modal {
  width: min(520px, 100%);
  max-width: 100%;
  max-height: calc(100% - 24px);
  margin-top: 0;
}

.inbox-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px 16px 10px;
}

.inbox-ico {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--accent);
  background: var(--accent-soft);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.65);
}

.inbox-copy {
  flex: 1;
  min-width: 0;
}

.inbox-copy h3 {
  font-size: 13.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.inbox-copy p {
  margin-top: 3px;
  font-size: 10.5px;
  line-height: 1.55;
  color: var(--text-3);
}

.inbox-body {
  padding: 4px 16px 6px;
  display: grid;
  gap: 12px;
}

.inbox-path {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 8px 10px;
  border-radius: var(--radius);
  background: var(--surface-2);
  border: 1px solid var(--border);
}

.inbox-path-label {
  flex: none;
  font-size: 10px;
  font-weight: 550;
  color: var(--text-3);
}

.inbox-path code {
  flex: 1;
  min-width: 0;
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: var(--text-2);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inbox-state {
  font-size: 11px;
  min-height: 18px;
}

.inbox-badge {
  display: inline-flex;
  align-items: center;
  height: 21px;
  padding: 0 8px;
  border-radius: 6px;
  font-weight: 550;
  color: var(--accent);
  background: var(--accent-soft);
}

.inbox-format {
  font-size: 10px;
  line-height: 1.6;
  color: var(--text-3);
}

.inbox-skill {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius);
  border: 1px dashed var(--border);
}

.inbox-skill-main {
  flex: 1;
  min-width: 0;
}

.inbox-skill-title {
  font-size: 11.5px;
  font-weight: 600;
}

.inbox-skill-desc {
  margin-top: 3px;
  font-size: 10px;
  line-height: 1.5;
  color: var(--text-3);
}

.inbox-done {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  font-size: 10.5px;
  font-weight: 550;
  color: var(--text-3);
}

.inbox-foot {
  margin-top: 14px;
}
</style>
