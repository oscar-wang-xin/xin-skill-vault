<script setup lang="ts">
/**
 * 资源页的「推荐」页签：展示远程推荐清单。
 *
 * 每次进入页面或点「刷新」都重新下载清单，缓存只在下载失败时兜底，
 * 因此发布端更新后立刻可见。点「安装」复用技能库的网址安装链路。
 */
import { computed, onMounted, ref } from "vue";

import AppIcon from "@/components/AppIcon.vue";
import CategoryTabs from "@/components/CategoryTabs.vue";
import EmptyState from "@/components/EmptyState.vue";
import { confirmAction } from "@/lib/confirm";
import { ALL_TAB, UNCATEGORIZED } from "@/lib/categories";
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


const activeCategory = ref<string>(ALL_TAB);

/** 交给 CategoryTabs 的原始分类名，分组与计数由组件内部完成。 */
const categoryNames = computed(() => skills.value.map((item) => item.category || ""));

/** 清单刷新后若选中的分类已不存在，自动回到「全部」。 */
const ensureActiveCategory = () => {
  if (activeCategory.value === ALL_TAB) return;
  const exists = categoryNames.value.some((name) => ((name || "").trim() || UNCATEGORIZED) === activeCategory.value);
  if (!exists) activeCategory.value = ALL_TAB;
};

/** 当前页签下要显示的卡片。 */
const visibleSkills = computed(() => {
  if (activeCategory.value === ALL_TAB) return skills.value;
  return skills.value.filter((item) => ((item.category || "").trim() || UNCATEGORIZED) === activeCategory.value);
});

const selectCategory = (name: string) => {
  activeCategory.value = name;
};

/** 清单版本号，例如「清单 v2026-12-04」。 */
const feedVersion = computed(() => {
  const version = (feed.value?.version || "").trim();
  return version ? `清单 v${version}` : "";
});

/** 推荐理由：新版清单写 note，旧版写 reason，两者都认。 */
const reasonOf = (item: RecommendSkillDTO): string => (item.note || item.reason || "").trim();

/** 版本号：清单里可能已经带 v 前缀，避免显示成 vv1.0.0。 */
const versionOf = (item: RecommendSkillDTO): string => {
  const raw = (item.version || "").trim();
  if (!raw) return "";
  return /^v/i.test(raw) ? raw : `v${raw}`;
};

function formatDate(raw?: string): string {
  if (!raw) return "—";
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw;
  const p = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${p(date.getMonth() + 1)}-${p(date.getDate())}`;
}

/** 把 6832 这类数字压成 6.8k，避免卡片被长数字撑开。 */
function compactNumber(value?: number): string {
  if (!value || value <= 0) return "";
  if (value < 1000) return String(value);
  if (value < 1000000) return `${(value / 1000).toFixed(value < 10000 ? 1 : 0)}k`;
  return `${(value / 1000000).toFixed(1)}M`;
}

const installedId = (item: RecommendSkillDTO): string => installedSkillIdFrom(vault.skills, item);
const isInstalled = (item: RecommendSkillDTO): boolean => !!installedId(item);

/** 安装地址：清单里的 install_url 优先，后端已归一化好。 */
const installSource = (item: RecommendSkillDTO): string =>
  (item.installUrl || item.url || "").trim();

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
  ensureActiveCategory();
};

const install = async (item: RecommendSkillDTO) => {
  const url = installSource(item);
  if (!url) {
    ui.toast("这条推荐没有提供下载地址", "warn");
    return;
  }
  const label = item.title || item.name;
  if (!(await confirmAction(`安装「${label}」到技能库？`, { title: "安装推荐技能", confirmText: "安装" }))) return;
  installing.value = label;
  const result = await installFromURL({
    url,
    slug: "",
    name: item.name,
    version: item.version || "",
    sourceUrl: url,
    update: false,
  });
  installing.value = "";
  if (!result) {
    ui.toast(`安装失败：${serviceErrorText("请检查下载地址")}`, "warn");
    return;
  }
  ui.toast(`已安装 ${label}`, "ok");
  await vault.refreshFromBackend(true);
  void load(true);
};

const openHomepage = async (item: RecommendSkillDTO) => {
  const target = item.homepage || item.installUrl || item.url;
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
    <!-- 页签已经表明了「推荐」，这里不再重复标题，只留更新信息与操作。 -->
    <div class="mrec-head">
      <div class="mrec-meta">
        <span v-if="skills.length" class="mrec-chip">{{ skills.length }} 个</span>
        <span v-if="feedVersion" class="mrec-chip">{{ feedVersion }}</span>
        <span v-if="updatedAt !== '—'" class="mrec-sub" data-tip="清单本身的更新时间">更新于 {{ updatedAt }}</span>
        <span v-if="fetchedAt !== '—'" class="mrec-sub" data-tip="本机最近一次获取时间">获取于 {{ fetchedAt }}</span>
        <span v-if="error" class="mrec-chip warn" data-tip="下载失败，正在显示上次缓存的内容">离线 · 显示上次缓存</span>
      </div>
      <button
        class="btn sm primary"
        type="button"
        :disabled="loading"
        data-tip="重新下载推荐清单"
        @click="load(true)"
      >
        <span :class="loading ? 'spin' : ''"><AppIcon name="refresh" :size="12" /></span>
        {{ loading ? "获取中…" : "获取更新" }}
      </button>
    </div>

    <p v-if="error" class="mrec-error">{{ error }}</p>

    <EmptyState
      v-if="loaded && !skills.length && !error"
      icon="sparkles"
      title="还没有推荐内容"
      desc="在「设置 → 市场源」填写推荐清单地址后，这里会显示精选技能。"
    />

    <template v-else>
      <!-- 分类页签：与提示词技巧页共用同一个组件，样式与交互完全一致 -->
      <CategoryTabs
        :categories="categoryNames"
        :active="activeCategory"
        @select="selectCategory"
      />

      <div class="mrec-grid">
        <article v-for="item in visibleSkills" :key="item.id" class="mrec-card">
          <header class="mrec-card-head">
            <div class="mrec-card-title">
              <span class="mrec-ico"><AppIcon name="sparkles" :size="14" /></span>
              <div class="mrec-card-name">
                <b :title="item.title || item.name">{{ item.title || item.name }}</b>
                <small v-if="item.author">by {{ item.author }}</small>
              </div>
            </div>
            <div class="mrec-card-badges">
              <span v-if="item.category" class="mrec-cat">{{ item.category }}</span>
              <span v-if="versionOf(item)" class="badge outline">{{ versionOf(item) }}</span>
            </div>
          </header>

          <p v-if="item.summary" class="mrec-summary">{{ item.summary }}</p>

          <div v-if="item.tags?.length" class="mrec-tags">
            <span
              v-for="tag in item.tags.slice(0, 5)"
              :key="tag"
              class="tag"
              :style="{ '--tag-c': tagOf(tag).color }"
            >{{ tag }}</span>
          </div>

          <!-- 推荐说明固定在卡片下部、等高对齐；没有说明时只留高度，不画底色。 -->
          <div class="mrec-reason" :class="{ empty: !reasonOf(item) }">
            <template v-if="reasonOf(item)">
              <span class="mrec-reason-label">推荐说明</span>
              <p>{{ reasonOf(item) }}</p>
            </template>
          </div>

          <footer class="mrec-card-foot">
            <span class="mrec-stats">
              <span v-if="item.stars" class="mrec-stat" data-tip="GitHub Stars">
                <AppIcon name="star" :size="11" /> {{ compactNumber(item.stars) }}
              </span>
              <span v-if="item.downloads" class="mrec-stat" data-tip="下载量">
                <AppIcon name="download" :size="11" /> {{ compactNumber(item.downloads) }}
              </span>
              <span v-if="item.updatedAt" class="mrec-stat" data-tip="最近更新">{{ formatDate(item.updatedAt) }}</span>
            </span>
            <div class="mrec-actions">
              <button
                v-if="item.homepage || item.installUrl || item.url"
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
                :disabled="!installSource(item) || installing === (item.title || item.name)"
                :data-tip="installSource(item) ? '安装到技能库' : '这条推荐没有下载地址'"
                @click="install(item)"
              ><AppIcon name="download" :size="12" /> {{ installing === (item.title || item.name) ? "安装中…" : "安装" }}</button>
            </div>
          </footer>
        </article>
      </div>
    </template>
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

/* 更新信息与按钮整体靠右，与左侧的页签栏形成视觉分界。 */
.mrec-head {
  display: flex;
  align-items: center;
  justify-content: flex-end;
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

.mrec-error {
  margin: 0;
  font-size: 11px;
  color: var(--warning);
}

.mrec-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 12px;
}

/* 与技能库、技巧卡片同一套材质：浅色面板底 + 细边 + 投影，悬停抬升。
   卡片本身不可点（操作用底部按钮），因此不设 cursor:pointer。 */
.mrec-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--panel);
  box-shadow: var(--shadow-sm);
  min-width: 0;
  transition:
    border-color var(--dur) var(--ease),
    box-shadow var(--dur) var(--ease),
    transform var(--dur) var(--ease);
}

.mrec-card:hover {
  border-color: var(--border-strong);
  box-shadow: var(--shadow-md);
  transform: translateY(-1px);
}

.mrec-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
}

/* 分类与版本并排放在右上角，窄窗时允许换行不撑破标题。 */
.mrec-card-badges {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: none;
  flex-wrap: wrap;
  justify-content: flex-end;
}

/* 分类徽章比版本更醒目：实心强调色底，一眼能分辨归属。
   各主题的 --accent 都是深色，配白字对比度足够。 */
.mrec-cat {
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10px;
  font-weight: 650;
  line-height: 1.5;
  color: #fff;
  background: var(--accent);
  white-space: nowrap;
}

.mrec-card-title {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  min-width: 0;
}

.mrec-ico {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  flex: none;
  border-radius: 7px;
  color: var(--accent);
  background: var(--accent-soft);
}

.mrec-card-name {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.mrec-card-name b {
  font-size: 12.5px;
  font-weight: 650;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mrec-card-name small {
  font-size: 10.5px;
  color: var(--text-4);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.mrec-dot {
  margin: 0 3px;
}

/* 简介吃掉上方剩余空间，把推荐说明压到卡片固定位置。 */
.mrec-summary {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.55;
  color: var(--text-2);
  flex: 1 1 auto;
  display: -webkit-box;
  -webkit-line-clamp: 4;
  line-clamp: 4;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.mrec-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

/* 推荐说明固定三行高并贴底：同排卡片的说明块上下对齐，不随简介长短浮动。 */
.mrec-reason {
  margin-top: auto;
  min-height: 78px;
  padding: 7px 9px;
  border-radius: 7px;
  background: var(--accent-soft);
  box-sizing: border-box;
}

/* 没有推荐说明时只保留占位高度，避免出现空白色块。 */
.mrec-reason.empty {
  background: none;
}

.mrec-reason-label {
  display: block;
  font-size: 10px;
  font-weight: 650;
  color: var(--accent);
  margin-bottom: 2px;
}

.mrec-reason p {
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--text-2);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.mrec-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 4px;
}

.mrec-stats {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.mrec-stat {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 10.5px;
  color: var(--text-4);
  white-space: nowrap;
}

.mrec-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

@media (max-width: 720px) {
  .mrec {
    padding: 4px 12px 22px;
  }

  .mrec-grid {
    grid-template-columns: 1fr;
  }
}
</style>
