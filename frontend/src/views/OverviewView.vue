<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";

import { t } from "@/i18n";
import { locale } from "@/lib/i18n";
import { useRouter } from "vue-router";

import AppIcon from "@/components/AppIcon.vue";
import FlowStage from "@/components/FlowStage.vue";
import OnboardingCard from "@/components/OnboardingCard.vue";
import ViewSkeleton from "@/components/ViewSkeleton.vue";
import { APP_META } from "@/lib/app-meta";
import { loadMarketUpdates, updateCommitLabel, type MarketUpdate } from "@/lib/market-updates";
import { enqueueSkillUpdate, isPendingKey } from "@/lib/skill-update-queue";
import { setUpdatableSkillCount } from "@/lib/updatable-skills";
import { serviceErrorText } from "@/services/vault";
import type { Skill } from "@/lib/types";
import { useUiStore } from "@/stores/ui";
import { useUpdateStore } from "@/stores/updates";
import { useVault } from "@/stores/vault";

const ui = useUiStore();
const vault = useVault();
const updateStore = useUpdateStore();
const latestVersion = computed(() => (updateStore.info?.latest || "").replace(/^v/i, ""));
const router = useRouter();

const goLibrary = () => {
  void router.push("/library");
};

const skills = computed<Skill[]>(() => vault.skills);

/** 首屏统计要等技能库扫描完；这之前显示占位，避免先亮一排 0 再跳数。
 *  浏览器预览没有后端，backendLoaded 永远为假，不能一直占位。 */
const booting = computed(() => !import.meta.env.DEV && !vault.backendLoaded);

/** "184 KB" → 字节数，用于真实统计仓库体积 */
const bytesOf = (size?: string) => {
  const m = /([\d.]+)\s*(B|KB|MB|GB)/i.exec(size || "");
  if (!m) return 0;
  const n = Number.parseFloat(m[1]);
  const unit = m[2].toUpperCase();
  const base = unit === "GB" ? 1024 ** 3 : unit === "MB" ? 1024 ** 2 : unit === "KB" ? 1024 : 1;
  return Number.isFinite(n) ? n * base : 0;
};

const volumeMB = computed(() => {
  const bytes = skills.value.reduce((sum, s) => sum + bytesOf(s.size), 0);
  return (bytes / 1024 ** 2).toFixed(1);
});

const updates = ref<MarketUpdate[]>([]);
const updatesLoading = ref(false);
const updating = ref("");

const updateCount = computed(() => updates.value.length);
const releaseNotes = computed(() =>
  locale.value === "en" ? APP_META.releaseNotesEn : APP_META.releaseNotes,
);

const metrics = computed(() => {
  const all = skills.value;
  const distributed = all.filter((s) => (s.agents || []).length > 0).length;
  return [
    { label: t("overview.stat_library"), value: all.length, foot: t("overview.foot_unique"), icon: "library" },
    { label: t("overview.stat_distributed"), value: distributed, foot: t("overview.foot_agents", { count: vault.agents.filter((a) => a.detected).length }), icon: "distribute" },
    {
      label: t("overview.stat_updatable"),
      value: updatesLoading.value ? "…" : updateCount.value,
      foot: updateCount.value ? t("overview.foot_market") : t("overview.foot_no_updates"),
      icon: "download",
    },
    { label: t("overview.stat_volume"), value: volumeMB.value, unit: "MB", foot: t("overview.foot_limit"), icon: "database" },
  ];
});

const refreshUpdates = async () => {
  if (!vault.backendLoaded || updatesLoading.value) return;
  updatesLoading.value = true;
  try {
    const next = await loadMarketUpdates(skills.value);
    // null = 这次没问成：保留上次结果，别把角标清成 0。
    if (next) {
      updates.value = next;
      setUpdatableSkillCount(next.length); // 侧栏「技能库」的可更新角标
    }
  } finally {
    updatesLoading.value = false;
  }
};

const checkVersionUpdate = async () => {
  await updateStore.check(true);
};

/** 更新一条技能：走串行队列，正在更新时点另一条会排队而不是没反应。 */
const applyUpdate = (entry: MarketUpdate) => {
  const key = entry.skill.slug || entry.skill.id;
  const queued = enqueueSkillUpdate({
    key,
    name: entry.skill.name,
    run: async () => {
      updating.value = entry.item.id;
      try {
        const ok = await vault.updateMarketItem(entry.item);
        if (!ok) {
          ui.toast(t("overview.update_failed", { error: serviceErrorText(t("common.update_failed_unknown_reason")) }), "warn");
          return false;
        }
        ui.toast(t("overview.updated", { name: entry.skill.name }), "ok");
        await refreshUpdates();
        return true;
      } finally {
        updating.value = "";
      }
    },
  });
  if (queued && isPendingKey(key)) ui.toast(t("market.update_queued", { name: entry.skill.name }), "info");
};

const loadOverview = () => {
  if (!vault.backendLoaded) return;
  void refreshUpdates();
};
onMounted(loadOverview);
watch(() => vault.backendLoaded, (loaded) => {
  if (loaded) loadOverview();
});
watch(
  () => skills.value.map((skill) => `${skill.slug}:${skill.version}`).join("|"),
  () => { if (vault.backendLoaded) void refreshUpdates(); },
);

const scanAgents = async () => {
  await vault.refreshAgentDetection();
  await vault.scanAgentDirs();
  ui.toast(t("overview.scan_done"), "ok");
  await router.push("/library");
};
</script>

<template>
  <div class="view">
    <div class="ov-scroll">
    <OnboardingCard />
    <section class="hero">
      <div class="hero-copy">
        <p class="eyebrow-line">LOCAL-FIRST SKILL VAULT</p>
        <h2 class="hero-title">{{ $t("overview.hero_title_a") }}<span>{{ $t("overview.hero_title_b") }}</span></h2>
        <p class="hero-sub">
          {{ $t("overview.hero_sub") }}
        </p>
        <div class="hero-actions">
          <button class="btn primary" type="button" :data-tip="$t('overview.tip_distribute')" @click="goLibrary">
            <AppIcon name="distribute" :size="14" /> {{ $t("overview.distribute") }}
          </button>
          <button class="btn" type="button" :data-tip="$t('overview.tip_scan')" @click="scanAgents">
            <AppIcon name="scan" :size="14" /> {{ $t("overview.scan") }}
          </button>
          <button class="btn" type="button" :disabled="updateStore.checking" :data-tip="$t('overview.tip_check_version')" @click="checkVersionUpdate">
            <span :class="updateStore.checking ? 'spin' : ''"><AppIcon name="refresh" :size="14" /></span>
            {{ updateStore.checking ? $t("overview.checking") : $t("overview.check_updates") }}
          </button>
          <span class="hero-version">v{{ APP_META.version }}</span>
          <button v-if="updateStore.hasUpdate" class="btn version-update" type="button" :disabled="updateStore.busy" :data-tip="$t('overview.tip_view_update')" @click="updateStore.openModal">
            {{ $t("overview.new_version", { version: latestVersion }) }}
          </button>
        </div>
      </div>
      <div class="hero-figure">
        <FlowStage :skills="vault.skills" :agents="vault.agents" :link-mode="vault.linkMode" />
      </div>
    </section>

    <ViewSkeleton v-if="booting" variant="stats" :label="$t('overview.skeleton_stats')" />
    <section v-else class="telemetry">
      <div v-for="m in metrics" :key="m.label" class="metric">
        <div class="metric-label">
          <AppIcon :name="m.icon" :size="13" />{{ m.label }}
        </div>
        <div class="metric-value-row">
          <span class="metric-value">{{ m.value }}</span>
          <span v-if="m.unit" class="metric-unit">{{ m.unit }}</span>
        </div>
        <div class="metric-foot">{{ m.foot }}</div>
      </div>
    </section>

    <div class="lower">
      <section class="panel">
        <div class="panel-head">
          <div>
            <h3>{{ $t("overview.updatable_title") }}</h3>
            <p>{{ updatesLoading ? $t("overview.checking_market") : $t("overview.updatable_sub") }}</p>
          </div>
          <button class="btn sm" type="button" :disabled="updatesLoading" :data-tip="$t('overview.tip_refresh_market')" @click="refreshUpdates">{{ $t("overview.refresh") }}</button>
        </div>
        <ViewSkeleton v-if="booting" variant="rows" :count="3" :label="$t('overview.skeleton_rows')" />
        <ul v-else class="attn update-list">
          <li v-if="updatesLoading" class="feed-empty">{{ $t("overview.checking_market_dots") }}</li>
          <li v-else-if="!updates.length" class="feed-empty">{{ $t("overview.no_updates") }}</li>
          <li v-for="entry in updates" :key="entry.item.id" class="update-row">
            <span class="attn-dot warn"></span>
            <div class="attn-main">
              <b>{{ entry.skill.name }}</b>
              <small :data-tip="entry.message || undefined">{{ updateCommitLabel(entry) }}</small>
            </div>
            <button
              class="btn sm"
              type="button"
              :disabled="updating === entry.item.id || isPendingKey(entry.skill.slug || entry.skill.id)"
              :data-tip="$t('overview.tip_update_skill', { name: entry.skill.name })"
              @click="applyUpdate(entry)"
            >
              {{
                updating === entry.item.id
                  ? $t("overview.updating")
                  : isPendingKey(entry.skill.slug || entry.skill.id)
                    ? $t("overview.queued")
                    : $t("overview.update")
              }}
            </button>
          </li>
        </ul>
      </section>

      <section v-if="releaseNotes.length" class="panel">
        <div class="panel-head">
          <div>
            <h3>{{ $t("overview.release_notes") }}</h3>
            <p>{{ $t("overview.release_notes_sub", { version: APP_META.version }) }}</p>
          </div>
          <span class="panel-meta">{{ $t("overview.this_version") }}</span>
        </div>
        <ul class="release-notes">
          <li v-for="(note, index) in releaseNotes" :key="note">
            <span>{{ String(index + 1).padStart(2, "0") }}</span>
            <p>{{ note }}</p>
          </li>
        </ul>
      </section>
    </div>
    </div>
  </div>
</template>

<style scoped>
/* 内容区自己滚动，并与顶栏/侧栏留出呼吸位 */
.ov-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 18px 22px 44px;
}

.hero {
  display: flex;
  flex-direction: column;
  margin-bottom: 18px;
}

.hero-copy {
  max-width: 640px;
  margin-bottom: 16px;
}

.hero-figure {
  width: 100%;
}

.vault-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
}

.vault-summary div {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.vault-summary span {
  font-size: 10.5px;
  color: var(--text-3);
}

.vault-summary b {
  font: 600 22px/1 var(--mono);
}



.eyebrow-line {
  margin: 0 0 10px;
  font: 600 10.5px/1.4 var(--mono);
  letter-spacing: 0.14em;
  color: var(--text-4);
}

.hero-title {
  margin: 0;
  font-size: 34px;
  line-height: 1.15;
  letter-spacing: -0.035em;
  font-weight: 680;
  color: var(--text);
}

.hero-title span {
  color: var(--text-4);
}

.hero-sub {
  margin: 12px 0 18px;
  max-width: 34em;
  font-size: 13px;
  line-height: 1.65;
  color: var(--text-2);
}

.hero-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.hero-version {
  padding: 0 7px;
  font: 500 10.5px/24px var(--mono);
  color: var(--text-3);
}

.version-update {
  border-color: var(--warning);
  color: var(--warning);
  background: var(--warning-soft);
}

.telemetry {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.metric {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 13px 14px 12px;
}

.metric-label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--text-3);
}

.metric-value-row {
  display: flex;
  align-items: baseline;
  gap: 3px;
  margin-top: 6px;
}

.metric-value {
  font-size: 27px;
  font-weight: 660;
  line-height: 1.1;
  letter-spacing: -0.03em;
}

.metric-unit {
  font-size: 12px;
  color: var(--text-4);
}

.metric-foot {
  margin-top: 5px;
  font-size: 11px;
  color: var(--text-4);
}

.lower {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}

.panel {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 14px 15px 6px;
}

.panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border-soft);
}

.panel-head h3 {
  margin: 0;
  font-size: 12.5px;
  font-weight: 620;
}

.panel-head p {
  margin: 3px 0 0;
  font-size: 11px;
  color: var(--text-4);
}

.panel-meta {
  font-size: 11px;
  color: var(--text-4);
}

.attn,
.feed {
  list-style: none;
  margin: 0;
  padding: 0;
}

.attn li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 2px;
  border-bottom: 1px solid var(--border-soft);
  cursor: pointer;
}

.attn li:last-child,
.feed-empty {
  padding: 16px 12px;
  color: var(--text-4);
  font-size: 11.5px;
  line-height: 1.6;
}

.feed li:last-child {
  border-bottom: 0;
}

.attn-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex: none;
}

.attn-dot.warn {
  background: var(--warning);
}

.attn-dot.muted {
  background: var(--text-4);
}

.attn-main {
  min-width: 0;
  flex: 1;
}

.attn-main b {
  display: block;
  font-size: 12px;
  font-weight: 560;
  font-family: var(--mono);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.attn-main small {
  display: block;
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--text-4);
}

.attn-go {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  font-size: 10.5px;
  color: var(--text-4);
  flex: none;
}

.feed li {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: baseline;
  padding: 9px 2px;
  border-bottom: 1px solid var(--border-soft);
}

.feed-time {
  font: 500 10.5px/1.5 var(--mono);
  color: var(--text-4);
}

.feed-main b {
  display: block;
  font-size: 12px;
  font-weight: 550;
}

.feed-main small {
  display: block;
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--text-4);
}

.feed-state {
  font-size: 10px;
  padding: 1px 7px;
  border-radius: 999px;
  white-space: nowrap;
}

.feed-state.ok {
  background: var(--success-soft);
  color: var(--success);
}

.feed-state.warn {
  background: var(--warning-soft);
  color: var(--warning);
}



.attn-more {
  margin: 8px 2px 0;
  font-size: 10.5px;
  color: var(--text-3);
}

.update-list .update-row {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: default;
}
.update-list .update-row .btn {
  flex: none;
}
.release-notes {
  list-style: none;
  margin: 0;
  padding: 0;
}
.release-notes li {
  display: grid;
  grid-template-columns: 28px minmax(0, 1fr);
  gap: 8px;
  padding: 8px 2px;
  border-bottom: 1px solid var(--border-soft);
}
.release-notes li:last-child { border-bottom: 0; }
.release-notes li > span {
  font: 500 10.5px/1.6 var(--mono);
  color: var(--accent);
}
.release-notes p {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.65;
  color: var(--text-2);
}


@media (max-width: 700px) {
  .telemetry { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .lower { grid-template-columns: minmax(0, 1fr); }
}

</style>
