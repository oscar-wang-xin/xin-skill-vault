<script setup lang="ts">
/**
 * 技能健康检查结果。
 *
 * 只读：后端只汇报现状，这里也只提供「打开技能」与「重新检查」两个动作，
 * 修复仍然走各页原有的入口（重新扫描、修复无效链接、补 frontmatter）。
 */
import { computed, ref, watch } from "vue";

import { t } from "@/i18n";
import { useFocusTrap } from "@/composables/useFocusTrap";
import { checkSkillsHealth } from "@/services/vault";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";
import AppIcon from "@/components/AppIcon.vue";
import type { HealthIssue, HealthReport } from "../../bindings/xinskillvault/internal/ipc/models.js";

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ close: [] }>();

const ui = useUiStore();
const vault = useVault();
const panel = ref<HTMLElement | null>(null);
const report = ref<HealthReport | null>(null);
const loading = ref(false);
const failed = ref(false);

useFocusTrap(
  computed(() => props.open),
  panel,
);

const issues = computed<HealthIssue[]>(() => report.value?.issues ?? []);
const groups = computed(() => {
  const out: Array<{ severity: "error" | "warn" | "info"; label: string; items: HealthIssue[] }> = [
    { severity: "error", label: t("health.group_error"), items: [] },
    { severity: "warn", label: t("health.group_warn"), items: [] },
    { severity: "info", label: t("health.group_info"), items: [] },
  ];
  for (const issue of issues.value) {
    const group = out.find((item) => item.severity === issue.severity) ?? out[2];
    group.items.push(issue);
  }
  return out.filter((group) => group.items.length > 0);
});

/** 问题类别的显示名：静态映射，避免动态拼 key 逃过类型检查。 */
const KIND_LABELS = {
  frontmatter: "health.kind_frontmatter",
  "missing-description": "health.kind_missing_description",
  "name-mismatch": "health.kind_name_mismatch",
  "missing-skill-md": "health.kind_missing_skill_md",
  "missing-dependency": "health.kind_missing_dependency",
  "broken-link": "health.kind_broken_link",
} as const;

const kindLabel = (kind: string) => {
  const key = KIND_LABELS[kind as keyof typeof KIND_LABELS];
  return key ? t(key) : kind;
};

const load = async () => {
  if (loading.value) return;
  loading.value = true;
  failed.value = false;
  try {
    const result = await checkSkillsHealth();
    report.value = result;
    failed.value = !result;
  } finally {
    loading.value = false;
  }
};

/** 点条目：库里有这个技能就打开抽屉，顺便关掉面板。 */
const openSkill = (issue: HealthIssue) => {
  const target = vault.skills.find((item) => item.slug === issue.slug);
  if (!target) return;
  emit("close");
  ui.openSkill(target);
};

watch(
  () => props.open,
  (open) => {
    if (open) void load();
  },
  { immediate: true },
);
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="overlay health-overlay" @click.self="emit('close')">
      <div
        ref="panel"
        class="modal health-modal"
        role="dialog"
        aria-modal="true"
        tabindex="-1"
        :aria-label="$t('health.title')"
      >
        <div class="modal-head">
          <div class="hm-head">
            <AppIcon name="shield" :size="15" />
            <b>{{ $t("health.title") }}</b>
            <span v-if="report" class="badge" :class="report.healthy ? 'ok' : report.counts.error ? 'danger' : 'warn'">
              {{
                report.healthy
                  ? $t("health.all_clear")
                  : $t("health.summary", { error: report.counts.error, warn: report.counts.warn })
              }}
            </span>
          </div>
          <button class="btn sm icon-only" type="button" :aria-label="$t('ui.close')" @click="emit('close')">
            <AppIcon name="x" :size="13" />
          </button>
        </div>

        <div class="modal-body hm-body">
          <div v-if="loading" class="hm-empty">{{ $t("health.checking") }}</div>
          <div v-else-if="failed" class="hm-empty">{{ $t("health.failed") }}</div>
          <div v-else-if="!issues.length" class="hm-empty">
            <AppIcon name="check" :size="18" />
            <b>{{ $t("health.all_clear") }}</b>
            <span>{{ $t("health.all_clear_hint", { count: report?.checked ?? 0 }) }}</span>
          </div>

          <template v-else>
            <section v-for="group in groups" :key="group.severity" class="hm-group">
              <h4 class="hm-group-head" :class="group.severity">
                {{ group.label }}
                <span class="hm-count">{{ group.items.length }}</span>
              </h4>
              <button
                v-for="issue in group.items"
                :key="issue.kind + issue.slug + issue.target"
                class="hm-item"
                :class="{ linked: vault.skills.some((item) => item.slug === issue.slug) }"
                type="button"
                @click="openSkill(issue)"
              >
                <span class="hm-kind">{{ kindLabel(issue.kind) }}</span>
                <span class="hm-slug">{{ issue.slug }}</span>
                <span v-if="issue.disabled" class="badge outline hm-disabled">{{ $t("health.disabled") }}</span>
                <span class="hm-detail">{{ issue.detail }}</span>
                <code v-if="issue.target" class="hm-target">{{ issue.target }}</code>
              </button>
            </section>
            <p class="hm-took">{{ $t("health.took", { ms: report?.tookMs ?? 0 }) }}</p>
          </template>
        </div>

        <div class="modal-foot">
          <button class="btn sm" type="button" :disabled="loading" @click="load()">
            <AppIcon name="refresh" :size="13" /> {{ $t("health.recheck") }}
          </button>
          <span class="grow"></span>
          <button class="btn sm primary" type="button" @click="emit('close')">{{ $t("ui.close") }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.health-modal {
  width: min(680px, calc(100vw - 48px));
}

/* 关闭按钮贴右：.modal-head 的 .icon-btn 规则对 .btn 不生效。 */
.health-modal .modal-head {
  justify-content: space-between;
  align-items: center;
}

.hm-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.hm-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-height: min(58vh, 520px);
}

.hm-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 34px 12px;
  color: var(--text-3);
  font-size: 12px;
  text-align: center;
}

.hm-empty b {
  color: var(--text);
  font-size: 13px;
}

.hm-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.hm-group-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--text-3);
  margin: 0 0 2px;
}

.hm-group-head.error {
  color: var(--danger);
}

.hm-group-head.warn {
  color: var(--warning);
}

.hm-count {
  padding: 0 5px;
  border-radius: 999px;
  background: var(--panel-3);
  color: var(--text-3);
  font-size: 10px;
}

.hm-item {
  display: grid;
  grid-template-columns: auto auto auto minmax(0, 1fr);
  align-items: baseline;
  column-gap: 8px;
  row-gap: 2px;
  padding: 7px 9px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--panel-2);
  text-align: left;
  color: inherit;
}

.hm-item.linked {
  cursor: pointer;
}

.hm-item.linked:hover {
  border-color: var(--accent);
  background: var(--panel-3);
}

.hm-kind {
  padding: 0 5px;
  border-radius: 4px;
  background: var(--accent-soft);
  color: var(--accent);
  font-size: 9.5px;
  line-height: 1.7;
  white-space: nowrap;
}

.hm-slug {
  font-family: var(--mono);
  font-size: 11px;
  color: var(--text);
  white-space: nowrap;
}

.hm-disabled {
  font-size: 9.5px;
}

.hm-detail {
  font-size: 11px;
  color: var(--text-3);
  min-width: 0;
}

.hm-target {
  grid-column: 2 / -1;
  font-family: var(--mono);
  font-size: 10px;
  color: var(--text-4);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hm-took {
  margin: 0;
  font-size: 10.5px;
  color: var(--text-4);
  text-align: right;
}
</style>
