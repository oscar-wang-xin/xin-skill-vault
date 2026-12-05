<script setup lang="ts">
/**
 * 资源页的「推荐」页签：展示远程推荐清单（~/.xin-skill-vault/recommend.json 缓存）。
 * 清单位于用户配置的地址；点「安装」复用技能库的网址安装链路。
 */
import { computed, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import EmptyState from "@/components/EmptyState.vue";
import { confirmAction } from "@/lib/confirm";
import { tagOf } from "@/lib/tags";
import { installedSkillIdFrom } from "@/lib/recommend";
import { getRecommendations, installFromURL, openExternalURL, serviceErrorText } from "@/services/vault";
import type { RecommendFeedDTO, RecommendSkillDTO } from "@/services/vault";
import { useUiStore } from "@/stores/ui";
import { useVault } from "@/stores/vault";

const ui = useUiStore();
const vault = useVault();

const feed = ref<RecommendFeedDTO | null>(null);
const loading = ref(false);
const error = ref("");
const installing = ref("");
const loaded = ref(false);

const skills = computed(() => feed.value?.skills ?? []);
const updatedAt = computed(() => formatDate(feed.value?.updatedAt));
const fetchedAt = computed(() => formatDate(feed.value?.fetchedAt));

function formatDate(raw?: string): string {
  if (!raw) return "—";
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}`;
}

const installedId = (item: RecommendSkillDTO): string => installedSkillIdFrom(vault.skills, item);
const isInstalled = (item: RecommendSkillDTO): boolean => !!installedId(item);

const load = async (refresh = false) => {
  if (loading.value) return;
  loading.value = true;
  error.value = "";
  const result = await getRecommendations(refresh);
  loading.value = false;
  loaded.value = true;
  if (!result) {
    error.value = serviceErrorText("读取推荐清单失败");
    return;
  }
  feed.value = result;
  if (result.error) error.value = result.error;
};

const install = async (item: RecommendSkillDTO) => {
  const url = (item.url || "").trim();
  if (!url) {
    ui.toast("这条推荐没有提供下载地址", "warn");
    return;
  }
  const label = item.title || item.name;
  if (!(await confirmAction(`安装「${label}」到技能库？`, { title: "安装推荐技能", confirmText: "安装" }))) return;
  installing.value = label;
  const result = await installFromURL({ url, slug: "", name: item.name, version: item.version || "", sourceUrl: url, update: false });
  installing.value = "";
  if (!result) {
    ui.toast(`安装失败：${serviceErrorText("请检查下载地址")}`, "warn");
    return;
  }
  ui.toast(`已安装 ${label}`, "ok");
  await vault.refreshFromBackend(true);
  void load();
};

const openHomepage = async (item: RecommendSkillDTO) => {
  const target = item.homepage || item.url;
  if (!target) return;
  const opened = await openExternalURL(target);
  if (!opened) ui.toast(`无法打开链接：${serviceErrorText("请检查系统浏览器")}`, "warn");
};

const openInstalled = (item: RecommendSkillDTO) => {
  const skill = vault.skills.find((s) => s.id === installedId(item));
  if (skill) ui.openSkill(skill);
};

onMounted(() => {
  void load();
});

defineExpose({ load, loading });
</script>

<template>
  <div class="mrec">
    <div class="mrec-head">
      <div class="mrec-meta">
        <span class="mrec-title">{{ feed?.title || "推荐清单" }}</span>
        <span v-if="feed?.version" class="mrec-chip">清单 v{{ feed.version }}</span>
        <span v-if="updatedAt !== '—'" class="mrec-sub">更新于 {{ updatedAt }}</span>
        <span v-if="fetchedAt !== '—' && !feed?.fromCache" class="mrec-sub">· 本地缓存 {{ fetchedAt }}</span>
        <span v-if="feed?.stale" class="mrec-chip warn">离线 · 显示上次缓存</span>
      </div>
      <span v-if="loading" class="mrec-sub mrec-loading-chip">
        <span class="mrec-spinner"></span> 正在刷新…
      </span>
    </div>

    <p v-if="feed?.description" class="mrec-desc">{{ feed.description }}</p>
    <p v-if="error" class="mrec-error">{{ error }}</p>

    <div v-if="loading && !skills.length" class="mrec-loading" aria-busy="true">
      <span class="mrec-spinner"></span> 正在读取推荐清单…
    </div>

    <EmptyState
      v-else-if="loaded && !skills.length"
      icon="sparkles"
      title="还没有推荐内容"
      desc="在「设置 → 市场源」填写推荐清单地址后，这里会显示精选技能。"
    />

    <div v-else class="mrec-grid">
      <article v-for="item in skills" :key="item.id" class="mrec-card">
        <header class="mrec-card-head">
          <div class="mrec-card-title">
            <span class="mrec-ico"><AppIcon name="sparkles" :size="14" /></span>
            <div>
              <b :title="item.name">{{ item.title || item.name }}</b>
              <small v-if="item.author">by {{ item.author }}</small>
            </div>
          </div>
          <span v-if="item.version" class="badge outline">v{{ item.version }}</span>
        </header>

        <p v-if="item.summary" class="mrec-summary">{{ item.summary }}</p>

        <div v-if="item.reason" class="mrec-reason">
          <span class="mrec-reason-label">推荐理由</span>
          <p>{{ item.reason }}</p>
        </div>

        <div v-if="item.tags?.length" class="mrec-tags">
          <span
            v-for="tag in item.tags.slice(0, 5)"
            :key="tag"
            class="tag"
            :style="{ '--tag-c': tagOf(tag).color }"
          >{{ tag }}</span>
        </div>

        <footer class="mrec-card-foot">
          <span v-if="item.updatedAt" class="mrec-date">{{ formatDate(item.updatedAt) }}</span>
          <div class="mrec-actions">
            <button
              v-if="item.homepage || item.url"
              class="btn sm"
              type="button"
              data-tip="在浏览器中打开来源"
              @click="openHomepage(item)"
            ><AppIcon name="external" :size="12" /> 来源</button>
            <button
              v-if="isInstalled(item)"
              class="btn sm"
              type="button"
              @click="openInstalled(item)"
            ><AppIcon name="check" :size="12" /> 已安装</button>
            <button
              v-else
              class="btn sm primary"
              type="button"
              :disabled="!item.url || installing === (item.title || item.name)"
              :data-tip="item.url ? '安装到技能库' : '这条推荐没有下载地址'"
              @click="install(item)"
            ><AppIcon name="download" :size="12" /> {{ installing === (item.title || item.name) ? "安装中…" : "安装" }}</button>
          </div>
        </footer>
      </article>
    </div>
  </div>
</template>

<style scoped>
.mrec {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 4px 20px 28px;
  overflow: auto;
  flex: 1;
  min-height: 0;
}

.mrec-head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.mrec-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}

.mrec-title {
  font-size: 12.5px;
  font-weight: 650;
}

.mrec-chip {
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 10px;
  color: var(--text-3);
  background: var(--accent-soft);
}

.mrec-chip.warn {
  color: var(--warning);
  background: var(--warning-soft);
}

.mrec-sub {
  font-size: 10.5px;
  color: var(--text-4);
}

.mrec-desc {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--text-3);
}

.mrec-error {
  margin: 0;
  padding: 7px 10px;
  border-radius: 6px;
  font-size: 11px;
  color: var(--warning);
  background: var(--warning-soft);
}

.mrec-loading {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 28px 4px;
  font-size: 11.5px;
  color: var(--text-3);
}

.mrec-spinner {
  width: 13px;
  height: 13px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: mrec-spin 700ms linear infinite;
}

@keyframes mrec-spin {
  to { transform: rotate(360deg); }
}

.mrec-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(268px, 1fr));
  gap: 10px;
}

.mrec-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 13px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--panel);
  transition: border-color 120ms var(--ease), box-shadow 120ms var(--ease);
}

.mrec-card:hover {
  border-color: var(--border-strong);
  box-shadow: var(--shadow-sm);
}

.mrec-card-head {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.mrec-card-title {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
  flex: 1;
}

.mrec-card-title b {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12.5px;
}

.mrec-card-title small {
  display: block;
  font-size: 10px;
  color: var(--text-4);
}

.mrec-ico {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  flex: 0 0 26px;
  border-radius: 7px;
  color: var(--accent);
  background: var(--accent-soft);
}

.mrec-summary {
  margin: 0;
  font-size: 11px;
  line-height: 1.55;
  color: var(--text-3);
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.mrec-reason {
  padding: 8px 9px;
  border-radius: 7px;
  background: var(--panel-2);
}

.mrec-reason-label {
  font-size: 9.5px;
  font-weight: 650;
  letter-spacing: 0.04em;
  color: var(--accent);
}

.mrec-reason p {
  margin: 2px 0 0;
  font-size: 10.5px;
  line-height: 1.55;
  color: var(--text-3);
}

.mrec-tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}

.mrec-card-foot {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: auto;
  padding-top: 8px;
  border-top: 1px solid var(--border-soft);
}

.mrec-date {
  font-size: 10px;
  color: var(--text-4);
}

.mrec-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

@media (max-width: 640px) {
  .mrec {
    padding: 4px 12px 24px;
  }

  .mrec-grid {
    grid-template-columns: 1fr;
  }
}
</style>
